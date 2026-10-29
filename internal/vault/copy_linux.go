//go:build linux

package vault

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"github.com/xgbackup/xgbackup/internal/config"
	"github.com/xgbackup/xgbackup/internal/syncer"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

const vaultKnownHosts = "/etc/xgbackup/known_hosts"

// CopySource is a mounted pool, or another vault reached over SSH.
type CopySource struct {
	From       string
	Host       string
	Port       int
	User       string
	Key        string
	RemotePool string
	AcceptHost bool
}

// CopyPreview is the client list shown before a live drop is replaced.
type CopyPreview struct {
	Clients    []string
	HostKey    string
	NeedAccept bool
}

// CopyResult is what a copy changed.
type CopyResult struct {
	Clients []string
	Notes   []string
}

type pull struct {
	local  string
	remote string
	client *ssh.Client
	sftp   *sftp.Client
}

func (p *pull) close() {
	if p == nil {
		return
	}
	if p.sftp != nil {
		p.sftp.Close()
	}
	if p.client != nil {
		p.client.Close()
	}
}

// PreviewCopy lists source clients. It does not change the destination.
// NeedAccept is set when a remote host key has not been saved yet.
func PreviewCopy(destPool string, src CopySource) (CopyPreview, error) {
	if err := requireRoot(); err != nil {
		return CopyPreview{}, err
	}
	if err := checkCopySource(destPool, src); err != nil {
		return CopyPreview{}, err
	}
	if src.Host != "" {
		fp, need, err := remoteHostKey(src)
		if err != nil {
			return CopyPreview{}, err
		}
		if need {
			return CopyPreview{HostKey: fp, NeedAccept: true}, nil
		}
	}
	p, err := openPull(src)
	if err != nil {
		return CopyPreview{}, err
	}
	defer p.close()
	names, err := p.clients()
	if err != nil {
		return CopyPreview{}, err
	}
	if len(names) == 0 {
		return CopyPreview{}, fmt.Errorf("no clients in that pool")
	}
	return CopyPreview{Clients: names}, nil
}

// Copy pulls current client drops into destPool. Snapshots are left alone.
func Copy(destPool string, src CopySource) (CopyResult, error) {
	if err := requireRoot(); err != nil {
		return CopyResult{}, err
	}
	if err := checkCopySource(destPool, src); err != nil {
		return CopyResult{}, err
	}
	p, err := openPull(src)
	if err != nil {
		return CopyResult{}, err
	}
	defer p.close()
	names, err := p.clients()
	if err != nil {
		return CopyResult{}, err
	}
	if len(names) == 0 {
		return CopyResult{}, fmt.Errorf("no clients in that pool")
	}
	pubs := map[string][]byte{}
	existed := map[string]bool{}
	var missing []string
	for _, name := range names {
		pub, err := p.publicKey(name)
		if err != nil {
			return CopyResult{}, err
		}
		pubs[name] = pub
		ready := clientReady(destPool, name)
		existed[name] = ready
		if !ready && len(bytes.TrimSpace(pub)) == 0 {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return CopyResult{}, fmt.Errorf("no public key for new client %s", strings.Join(missing, ", "))
	}
	var notes []string
	for _, name := range names {
		if err := ensureClient(destPool, name, pubs[name]); err != nil {
			return CopyResult{}, err
		}
		if err := p.mirror(name, dropDir(destPool, name)); err != nil {
			return CopyResult{}, err
		}
		u, err := user.Lookup(name)
		if err != nil {
			return CopyResult{}, err
		}
		if err := run("chown", "-R", u.Uid+":"+u.Gid, dropDir(destPool, name)); err != nil {
			return CopyResult{}, err
		}
		if len(bytes.TrimSpace(pubs[name])) > 0 {
			notes = append(notes, name+": public key installed")
		} else if existed[name] {
			notes = append(notes, name+": kept the existing key")
		}
	}
	return CopyResult{Clients: names, Notes: notes}, nil
}

func checkCopySource(destPool string, src CopySource) error {
	local := strings.TrimSpace(src.From) != ""
	remote := strings.TrimSpace(src.Host) != ""
	if local == remote {
		return fmt.Errorf("copy needs a local pool path or a remote vault")
	}
	if local && filepath.Clean(src.From) == filepath.Clean(destPool) {
		return fmt.Errorf("source and destination are the same pool")
	}
	if remote {
		if src.User == "" || src.Key == "" || src.RemotePool == "" {
			return fmt.Errorf("a remote vault needs a user, a key, and a pool path")
		}
	}
	return nil
}

func remoteHostKey(src CopySource) (fingerprint string, needAccept bool, err error) {
	port := src.Port
	if port == 0 {
		port = 22
	}
	key, err := syncer.CaptureHostKey(src.Host, port)
	if err != nil {
		return "", false, err
	}
	known, mismatch, err := syncer.HostKeyStatus(vaultKnownHosts, src.Host, port, key)
	if err != nil {
		return "", false, err
	}
	if mismatch {
		return "", false, fmt.Errorf("host key for %s has changed; remove it from %s and accept the new key", src.Host, vaultKnownHosts)
	}
	if known {
		return syncer.Fingerprint(key), false, nil
	}
	if !src.AcceptHost {
		return syncer.Fingerprint(key), true, nil
	}
	if err := syncer.SaveHostKey(vaultKnownHosts, src.Host, port, key); err != nil {
		return "", false, err
	}
	return syncer.Fingerprint(key), false, nil
}

func openPull(src CopySource) (*pull, error) {
	if strings.TrimSpace(src.From) != "" {
		if !isDir(filepath.Join(src.From, "drop")) && !isDir(filepath.Join(src.From, "clients")) {
			return nil, fmt.Errorf("pool %s has no drop or clients directory", src.From)
		}
		return &pull{local: src.From}, nil
	}
	if _, need, err := remoteHostKey(src); err != nil {
		return nil, err
	} else if need {
		fp, _, _ := remoteHostKey(src)
		return nil, fmt.Errorf("unknown host key %s; pass --accept-host to save it", fp)
	}
	port := src.Port
	if port == 0 {
		port = 22
	}
	signer, err := syncer.SignerFromFile(src.Key)
	if err != nil {
		return nil, err
	}
	kh, err := knownhosts.New(vaultKnownHosts)
	if err != nil {
		return nil, fmt.Errorf("known hosts: %w", err)
	}
	cfg := &ssh.ClientConfig{
		User:            src.User,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: kh,
		Timeout:         15 * time.Second,
	}
	addr := net.JoinHostPort(src.Host, fmt.Sprintf("%d", port))
	client, err := ssh.Dial("tcp", addr, cfg)
	if err != nil {
		return nil, syncer.Classify(err)
	}
	sc, err := sftp.NewClient(client)
	if err != nil {
		client.Close()
		return nil, err
	}
	return &pull{remote: path.Clean(src.RemotePool), client: client, sftp: sc}, nil
}

func (p *pull) clients() ([]string, error) {
	var names []string
	if p.local != "" {
		found, err := localAccountNames(p.local)
		if err != nil {
			return nil, err
		}
		names = found
	} else {
		found, err := remoteAccountNames(p)
		if err != nil {
			return nil, err
		}
		names = found
	}
	sort.Strings(names)
	return names, nil
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func localAccountNames(root string) ([]string, error) {
	if isDir(filepath.Join(root, "drop")) {
		return accountNamesIn(filepath.Join(root, "drop"), func(name string) bool {
			return isDir(filepath.Join(root, "drop", name))
		})
	}
	return accountNamesIn(filepath.Join(root, "clients"), func(name string) bool {
		return isDir(filepath.Join(root, "clients", name, "jail", "drop"))
	})
}

func accountNamesIn(dir string, ok func(string) bool) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if err := validateClient(name); err != nil || !ok(name) {
			continue
		}
		names = append(names, name)
	}
	return names, nil
}

func remoteAccountNames(p *pull) ([]string, error) {
	drop := path.Join(p.remote, "drop")
	if st, err := p.sftp.Stat(drop); err == nil && st.IsDir() {
		entries, err := p.sftp.ReadDir(drop)
		if err != nil {
			return nil, err
		}
		var names []string
		for _, e := range entries {
			if e.IsDir() && validateClient(e.Name()) == nil {
				names = append(names, e.Name())
			}
		}
		return names, nil
	}
	entries, err := p.sftp.ReadDir(path.Join(p.remote, "clients"))
	if err != nil {
		return nil, fmt.Errorf("remote clients: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() || validateClient(e.Name()) != nil {
			continue
		}
		st, err := p.sftp.Stat(path.Join(p.remote, "clients", e.Name(), "jail", "drop"))
		if err == nil && st.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

func (p *pull) publicKey(name string) ([]byte, error) {
	var candidates []string
	if p.local != "" {
		candidates = localPubCandidates(p.local, name)
		for _, item := range candidates {
			data, err := os.ReadFile(item)
			if err == nil && len(bytes.TrimSpace(data)) > 0 {
				return data, nil
			}
			if err != nil && !os.IsNotExist(err) {
				return nil, err
			}
		}
		return nil, nil
	}
	candidates = remotePubCandidates(p.remote, name)
	for _, item := range candidates {
		f, err := p.sftp.Open(item)
		if err != nil {
			continue
		}
		data, readErr := io.ReadAll(f)
		f.Close()
		if readErr != nil {
			return nil, readErr
		}
		if len(bytes.TrimSpace(data)) > 0 {
			return data, nil
		}
	}
	return nil, nil
}

func localPubCandidates(pool, name string) []string {
	out := []string{
		filepath.Join(pool, "clients", name, "key.pub"),
		filepath.Join(pool, "drop", name, "key.pub"),
	}
	clean := filepath.Clean(pool)
	for _, suffix := range []string{string(filepath.Separator) + "xgback", filepath.Join("var", "lib", "xgbackup", "pool")} {
		if strings.HasSuffix(clean, suffix) {
			root := strings.TrimSuffix(clean, suffix)
			out = append(out, filepath.Join(root, "etc", "xgbackup", "clients", name+".key.pub"))
		}
	}
	return out
}

func remotePubCandidates(pool, name string) []string {
	pool = path.Clean(pool)
	out := []string{
		path.Join(pool, "clients", name, "key.pub"),
		path.Join(pool, "drop", name, "key.pub"),
	}
	for _, suffix := range []string{"/xgback", "/var/lib/xgbackup/pool"} {
		if strings.HasSuffix(pool, suffix) {
			root := strings.TrimSuffix(pool, suffix)
			if root == "" {
				root = "/"
			}
			out = append(out, path.Join(root, "etc/xgbackup/clients", name+".key.pub"))
		}
	}
	return out
}

func (p *pull) mirror(name, destDrop string) error {
	if p.local != "" {
		src := filepath.Join(p.local, "drop", name)
		if !isDir(src) {
			src = filepath.Join(p.local, "clients", name, "jail", "drop")
		}
		return mirrorTree(src, destDrop)
	}
	src := path.Join(p.remote, "drop", name)
	if st, err := p.sftp.Stat(src); err != nil || !st.IsDir() {
		src = path.Join(p.remote, "clients", name, "jail", "drop")
	}
	return mirrorRemote(p.sftp, src, destDrop)
}

func clientReady(pool, name string) bool {
	st, err := os.Stat(dropDir(pool, name))
	return err == nil && st.IsDir()
}

func ensureClient(pool, name string, pub []byte) error {
	if err := validateClient(name); err != nil {
		return err
	}
	if _, err := os.Stat(pool); err != nil {
		return fmt.Errorf("pool %s is not available: %w", pool, err)
	}
	if _, err := user.Lookup(name); err != nil {
		if err := run("useradd", "--create-home", "--shell", "/usr/sbin/nologin", "--comment", "xgbackup client", name); err != nil {
			return err
		}
	}
	if err := prepareAccount(pool, name); err != nil {
		return err
	}
	u, err := user.Lookup(name)
	if err != nil {
		return err
	}
	pub = bytes.TrimSpace(pub)
	if len(pub) == 0 {
		return nil
	}
	if _, _, _, _, err := ssh.ParseAuthorizedKey(pub); err != nil {
		return fmt.Errorf("public key for %s: %w", name, err)
	}
	pub = append(pub, '\n')
	if err := os.MkdirAll(config.KeysDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(keyFile(name)+".pub", pub, 0o644); err != nil {
		return err
	}
	sshDir := filepath.Join(u.HomeDir, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(sshDir, "authorized_keys"), pub, 0o600); err != nil {
		return err
	}
	if err := run("chown", "-R", u.Uid+":"+u.Gid, sshDir); err != nil {
		return err
	}
	return os.Chmod(u.HomeDir, 0o755)
}

func mirrorTree(src, dst string) error {
	src = filepath.Clean(src)
	dst = filepath.Clean(dst)
	info, err := os.Stat(src)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("drop %s is not available", src)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	wantFiles := map[string]struct{}{}
	wantDirs := map[string]struct{}{}
	err = filepath.WalkDir(src, func(local string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, local)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, filepath.FromSlash(rel))
		if d.IsDir() {
			wantDirs[rel] = struct{}{}
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		wantFiles[rel] = struct{}{}
		rememberParents(wantDirs, rel)
		return copyRegular(local, target)
	})
	if err != nil {
		return err
	}
	return deleteLocalExtras(dst, wantFiles, wantDirs)
}

func mirrorRemote(c *sftp.Client, src, dst string) error {
	src = path.Clean(src)
	info, err := c.Stat(src)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("remote drop %s is not available", src)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	wantFiles := map[string]struct{}{}
	wantDirs := map[string]struct{}{}
	walker := c.Walk(src)
	for walker.Step() {
		if err := walker.Err(); err != nil {
			return err
		}
		full := path.Clean(walker.Path())
		rel := strings.TrimPrefix(full, src)
		rel = strings.TrimPrefix(rel, "/")
		if rel == "" || rel == "." {
			continue
		}
		if strings.Contains(rel, "..") {
			return fmt.Errorf("remote path %s leaves the drop", full)
		}
		st := walker.Stat()
		if st.Mode()&os.ModeSymlink != 0 {
			if st.IsDir() {
				walker.SkipDir()
			}
			continue
		}
		target := filepath.Join(dst, filepath.FromSlash(rel))
		if st.IsDir() {
			wantDirs[rel] = struct{}{}
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if !st.Mode().IsRegular() {
			continue
		}
		wantFiles[rel] = struct{}{}
		rememberParents(wantDirs, rel)
		rf, err := c.Open(full)
		if err != nil {
			return err
		}
		if err := writeTo(target, rf); err != nil {
			rf.Close()
			return err
		}
		rf.Close()
	}
	return deleteLocalExtras(dst, wantFiles, wantDirs)
}

func rememberParents(dirs map[string]struct{}, rel string) {
	parent := path.Dir(rel)
	for parent != "." && parent != "" && parent != "/" {
		dirs[parent] = struct{}{}
		parent = path.Dir(parent)
	}
}

func copyRegular(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	return writeTo(dst, in)
}

func writeTo(dst string, in io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func deleteLocalExtras(dst string, files, dirs map[string]struct{}) error {
	var fileList []string
	var dirList []string
	err := filepath.WalkDir(dst, func(local string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(dst, local)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			dirList = append(dirList, rel)
			return nil
		}
		fileList = append(fileList, rel)
		return nil
	})
	if err != nil {
		return err
	}
	for _, rel := range fileList {
		if _, ok := files[rel]; ok {
			continue
		}
		if err := os.Remove(filepath.Join(dst, filepath.FromSlash(rel))); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	sort.Slice(dirList, func(i, j int) bool { return len(dirList[i]) > len(dirList[j]) })
	for _, rel := range dirList {
		if _, ok := dirs[rel]; ok {
			continue
		}
		if err := os.Remove(filepath.Join(dst, filepath.FromSlash(rel))); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
