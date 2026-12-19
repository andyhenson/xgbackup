//go:build linux

package vault

import (
	"encoding/json"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/xgbackup/xgbackup/internal/config"
)

const (
	dropSSH   = "ssh"
	dropSMB   = "smb"
	dropCloud = "cloud"
	dropsPath = "/etc/xgbackup/drops.json"
)

var pubKeyLine = regexp.MustCompile(`^(ssh-ed25519|ssh-rsa|ssh-dss|ecdsa-sha2-nistp256|ecdsa-sha2-nistp384|ecdsa-sha2-nistp521|sk-ssh-ed25519@openssh.com|sk-ecdsa-sha2-nistp256@openssh.com) [A-Za-z0-9+/]+=*$`)

// DropAccount is one vault drop. Type is ssh, smb, or cloud.
type DropAccount struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Enabled   bool   `json:"enabled"`
	CloudKind string `json:"cloud_kind,omitempty"`
	Group     string `json:"group,omitempty"`
	Folder    string `json:"folder,omitempty"`
}

type dropFile struct {
	Accounts []DropAccount `json:"accounts"`
}

func loadDropFile() (dropFile, error) {
	data, err := os.ReadFile(dropsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return dropFile{}, nil
		}
		return dropFile{}, err
	}
	var file dropFile
	if err := json.Unmarshal(data, &file); err != nil {
		return dropFile{}, err
	}
	return file, nil
}

func saveDropFile(file dropFile) error {
	if file.Accounts == nil {
		file.Accounts = []DropAccount{}
	}
	if err := os.MkdirAll(filepath.Dir(dropsPath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := dropsPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dropsPath)
}

func findDrop(file dropFile, name string) (DropAccount, bool) {
	for _, acct := range file.Accounts {
		if acct.Name == name {
			return acct, true
		}
	}
	return DropAccount{}, false
}

// ListDrops returns every drop account. A directory that has no record yet is
// recorded as SSH, or as cloud when a cloud source already fills it.
func ListDrops(pool string) ([]DropAccount, error) {
	names, err := ListClients(pool)
	if err != nil {
		return nil, err
	}
	file, err := loadDropFile()
	if err != nil {
		return nil, err
	}
	cloud, err := loadCloud()
	if err != nil {
		return nil, err
	}
	byName := map[string]DropAccount{}
	for _, acct := range file.Accounts {
		byName[acct.Name] = acct
	}
	changed := false
	var out []DropAccount
	seen := map[string]bool{}
	for _, name := range names {
		seen[name] = true
		acct, ok := byName[name]
		if !ok {
			acct = DropAccount{Name: name, Type: dropSSH, Enabled: true}
			if cloudClient(cloud, name) {
				acct.Type = dropCloud
				acct.CloudKind = cloudKindFor(cloud, name)
			}
			file.Accounts = append(file.Accounts, acct)
			changed = true
		}
		out = append(out, acct)
	}
	for _, acct := range file.Accounts {
		if !seen[acct.Name] {
			out = append(out, acct)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if changed && os.Geteuid() == 0 {
		if err := saveDropFile(file); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func cloudClient(cfg CloudConfig, name string) bool {
	for _, src := range cfg.Sources {
		if clientOf(cfg, src) == name {
			return true
		}
	}
	return false
}

func cloudKindFor(cfg CloudConfig, name string) string {
	for _, src := range cfg.Sources {
		if clientOf(cfg, src) != name {
			continue
		}
		switch src.Kind {
		case "git":
			return "git"
		case "scp":
			return "scp"
		case "rclone":
			if src.Backend != "" {
				return src.Backend
			}
			return "rclone"
		default:
			return src.Kind
		}
	}
	return ""
}

func DropByName(pool, name string) (DropAccount, error) {
	list, err := ListDrops(pool)
	if err != nil {
		return DropAccount{}, err
	}
	for _, acct := range list {
		if acct.Name == name {
			return acct, nil
		}
	}
	return DropAccount{}, fmt.Errorf("no drop account %s", name)
}

func dropIsDisabled(name string) (bool, error) {
	file, err := loadDropFile()
	if err != nil {
		return false, err
	}
	acct, ok := findDrop(file, name)
	if !ok {
		return false, nil
	}
	return !acct.Enabled, nil
}

func noteCloudKind(name, kind string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	file, err := loadDropFile()
	if err != nil {
		return err
	}
	found := false
	for i, acct := range file.Accounts {
		if acct.Name == name {
			file.Accounts[i].Type = dropCloud
			file.Accounts[i].CloudKind = kind
			found = true
			break
		}
	}
	if !found {
		return nil
	}
	return saveDropFile(file)
}

// EnsureDrop creates the Linux user, the drop directory, and the record.
// An existing account of the same type is left in place.
func EnsureDrop(pool, name, kind string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if kind != dropSSH && kind != dropSMB && kind != dropCloud {
		return fmt.Errorf("unknown drop type %s", kind)
	}
	if err := validateClient(name); err != nil {
		return err
	}
	if taken, err := accessNameTaken(name); err != nil {
		return err
	} else if taken {
		return fmt.Errorf("account name %s is an access account", name)
	}
	if _, err := os.Stat(pool); err != nil {
		return fmt.Errorf("pool %s is not available: %w", pool, err)
	}
	file, err := loadDropFile()
	if err != nil {
		return err
	}
	if acct, ok := findDrop(file, name); ok && acct.Type != kind {
		return fmt.Errorf("account %s is already a %s drop", name, acct.Type)
	}
	if _, err := user.Lookup(name); err != nil {
		if err := run("useradd", "--create-home", "--shell", sshShell, "--comment", "xgbackup drop", name); err != nil {
			return err
		}
	}
	if err := EnsureGroup(pool, "main"); err != nil {
		return err
	}
	if err := os.MkdirAll(dropDir(pool, name), 0o755); err != nil {
		return err
	}
	if err := prepareAccount(pool, name); err != nil {
		return err
	}
	if err := rememberFolder("main", name, name); err != nil {
		return err
	}
	if _, ok := findDrop(file, name); !ok {
		file.Accounts = append(file.Accounts, DropAccount{Name: name, Type: kind, Enabled: true})
		if err := saveDropFile(file); err != nil {
			return err
		}
	}
	return SyncSamba()
}

// SetDropEnabled pauses or resumes a drop without deleting its files.
func SetDropEnabled(pool, name string, enabled bool) error {
	if err := requireRoot(); err != nil {
		return err
	}
	file, err := loadDropFile()
	if err != nil {
		return err
	}
	found := false
	for i, acct := range file.Accounts {
		if acct.Name != name {
			continue
		}
		file.Accounts[i].Enabled = enabled
		found = true
		break
	}
	if !found {
		return fmt.Errorf("no drop account %s", name)
	}
	if err := saveDropFile(file); err != nil {
		return err
	}
	u, err := user.Lookup(name)
	if err != nil {
		return err
	}
	auth := filepath.Join(u.HomeDir, ".ssh", "authorized_keys")
	off := auth + ".off"
	if enabled {
		if _, err := os.Stat(off); err == nil {
			if err := os.Rename(off, auth); err != nil {
				return err
			}
		}
		if err := run("usermod", "-s", sshShell, name); err != nil {
			return err
		}
		_ = run("smbpasswd", "-e", name)
	} else {
		if _, err := os.Stat(auth); err == nil {
			if err := os.Rename(auth, off); err != nil {
				return err
			}
		}
		if err := run("usermod", "-s", "/usr/sbin/nologin", name); err != nil {
			return err
		}
		_ = run("smbpasswd", "-d", name)
	}
	if err := SyncSamba(); err != nil {
		return err
	}
	return RebuildAccessViews(pool)
}

// DeleteDrop removes the live drop, the user, and a cloud source that fills it.
// Snapshots are left in place.
func DeleteDrop(pool, name string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if err := validateClient(name); err != nil {
		return err
	}
	file, err := loadDropFile()
	if err != nil {
		return err
	}
	next := file.Accounts[:0]
	found := false
	for _, acct := range file.Accounts {
		if acct.Name == name {
			found = true
			continue
		}
		next = append(next, acct)
	}
	if !found {
		if _, err := os.Stat(dropDir(pool, name)); err != nil {
			return fmt.Errorf("no drop account %s", name)
		}
	}
	file.Accounts = next
	if err := saveDropFile(file); err != nil {
		return err
	}
	cloud, err := loadCloud()
	if err != nil {
		return err
	}
	kept := cloud.Sources[:0]
	for _, src := range cloud.Sources {
		if clientOf(cloud, src) == name {
			continue
		}
		kept = append(kept, src)
	}
	cloud.Sources = kept
	if err := saveCloud(cloud); err != nil {
		return err
	}
	if err := unmountUnder(jailDir(pool, name)); err != nil {
		return err
	}
	if err := forgetFstabUnder(jailDir(pool, name)); err != nil {
		return err
	}
	_ = os.RemoveAll(jailDir(pool, name))
	_ = os.RemoveAll(dropDir(pool, name))
	_ = forgetFolder("main", name)
	_ = os.Remove(keyFile(name))
	_ = os.Remove(keyFile(name) + ".pub")
	_ = os.RemoveAll(filepath.Join(config.KeysDir, name))
	if u, err := user.Lookup(name); err == nil {
		home := u.HomeDir
		if err := run("userdel", name); err != nil {
			return err
		}
		if home == "/home/"+name {
			_ = os.RemoveAll(home)
		}
	}
	if err := SyncSamba(); err != nil {
		return err
	}
	return RebuildAccessViews(pool)
}

// SetDropKey replaces the account's authorized keys with the pasted public keys.
func SetDropKey(name, text string) ([]string, error) {
	if err := requireRoot(); err != nil {
		return nil, err
	}
	keys, err := parsePublicKeys(text)
	if err != nil {
		return nil, err
	}
	if err := writeAuthorizedKeys(name, keys); err != nil {
		return nil, err
	}
	return fingerprints(keys)
}

func KeyFingerprints(name string) ([]string, error) {
	text, err := readAuthorizedKeys(name)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	keys, err := parsePublicKeys(text)
	if err != nil {
		return nil, err
	}
	return fingerprints(keys)
}

func parsePublicKeys(text string) ([]string, error) {
	var keys []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || !pubKeyLine.MatchString(fields[0]+" "+fields[1]) {
			return nil, fmt.Errorf("not an SSH public key: %s", line)
		}
		keys = append(keys, fields[0]+" "+fields[1])
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("paste an SSH public key")
	}
	return keys, nil
}

func writeAuthorizedKeys(name string, keys []string) error {
	u, err := user.Lookup(name)
	if err != nil {
		return err
	}
	sshDir := filepath.Join(u.HomeDir, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		return err
	}
	body := strings.Join(keys, "\n") + "\n"
	auth := filepath.Join(sshDir, "authorized_keys")
	if err := os.WriteFile(auth, []byte(body), 0o600); err != nil {
		return err
	}
	if err := run("chown", "-R", u.Uid+":"+u.Gid, sshDir); err != nil {
		return err
	}
	return os.Chmod(u.HomeDir, 0o755)
}

func readAuthorizedKeys(name string) (string, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(u.HomeDir, ".ssh", "authorized_keys"))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func fingerprints(keys []string) ([]string, error) {
	var out []string
	for _, key := range keys {
		f, err := os.CreateTemp("", "xg-pub-*")
		if err != nil {
			return nil, err
		}
		name := f.Name()
		_, werr := f.WriteString(key + "\n")
		cerr := f.Close()
		if werr != nil {
			os.Remove(name)
			return nil, werr
		}
		if cerr != nil {
			os.Remove(name)
			return nil, cerr
		}
		text, err := output("ssh-keygen", "-l", "-f", name)
		os.Remove(name)
		if err != nil {
			return nil, err
		}
		out = append(out, text)
	}
	return out, nil
}

func unmountUnder(root string) error {
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return err
	}
	var mps []string
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		mp := unescapeMount(fields[1])
		if mp == root || strings.HasPrefix(mp, root+"/") {
			mps = append(mps, mp)
		}
	}
	sort.Slice(mps, func(i, j int) bool { return len(mps[i]) > len(mps[j]) })
	for _, mp := range mps {
		if err := run("umount", mp); err != nil {
			return err
		}
	}
	return nil
}

func forgetFstabUnder(root string) error {
	data, err := os.ReadFile("/etc/fstab")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var kept []string
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			mp := fields[1]
			if mp == root || strings.HasPrefix(mp, root+"/") {
				continue
			}
		}
		kept = append(kept, line)
	}
	body := strings.Join(kept, "\n")
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return os.WriteFile("/etc/fstab", []byte(body), 0o644)
}

// DropTechnologies is the short list shown next to a drop account.
func DropTechnologies(pool string, acct DropAccount) string {
	var parts []string
	if acct.Type == dropSSH {
		parts = append(parts, "SSH")
	}
	if acct.Type == dropSMB {
		parts = append(parts, "Windows share")
	}
	if acct.Type == dropCloud {
		kind := acct.CloudKind
		if kind == "" {
			if cloud, err := loadCloud(); err == nil {
				kind = cloudKindFor(cloud, acct.Name)
			}
		}
		switch kind {
		case "git":
			parts = append(parts, "Git")
		case "scp":
			parts = append(parts, "Scp/Rsync")
		case "", "rclone":
			parts = append(parts, "Cloud")
		default:
			parts = append(parts, "rclone "+kind)
		}
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, ", ")
}

func accessNameTaken(name string) (bool, error) {
	file, err := loadAccessFile()
	if err != nil {
		return false, err
	}
	for _, acct := range file.Accounts {
		if acct.Name == name {
			return true, nil
		}
	}
	return false, nil
}
