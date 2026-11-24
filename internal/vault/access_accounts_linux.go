//go:build linux

package vault

import (
	"encoding/json"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strings"

	"github.com/xgbackup/xgbackup/internal/config"
)

const (
	accessGroup = "xgbackup-access"
	accessPath  = "/etc/xgbackup/access-accounts.json"
	fstabBegin  = "# BEGIN xgbackup-access\n"
	fstabEnd    = "# END xgbackup-access\n"
)

// AccessAccount may read snapshots for the named drop accounts, or all of them.
type AccessAccount struct {
	Name    string   `json:"name"`
	Enabled bool     `json:"enabled"`
	All     bool     `json:"all"`
	Clients []string `json:"clients,omitempty"`
}

type accessFile struct {
	Accounts []AccessAccount `json:"accounts"`
}

func loadAccessFile() (accessFile, error) {
	data, err := os.ReadFile(accessPath)
	if err != nil {
		if os.IsNotExist(err) {
			return accessFile{}, nil
		}
		return accessFile{}, err
	}
	var file accessFile
	if err := json.Unmarshal(data, &file); err != nil {
		return accessFile{}, err
	}
	return file, nil
}

func saveAccessFile(file accessFile) error {
	if file.Accounts == nil {
		file.Accounts = []AccessAccount{}
	}
	if err := os.MkdirAll(filepath.Dir(accessPath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := accessPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, accessPath)
}

func ListAccessAccounts() ([]AccessAccount, error) {
	file, err := loadAccessFile()
	if err != nil {
		return nil, err
	}
	sort.Slice(file.Accounts, func(i, j int) bool { return file.Accounts[i].Name < file.Accounts[j].Name })
	return file.Accounts, nil
}

func AccessByName(name string) (AccessAccount, error) {
	file, err := loadAccessFile()
	if err != nil {
		return AccessAccount{}, err
	}
	for _, acct := range file.Accounts {
		if acct.Name == name {
			return acct, nil
		}
	}
	return AccessAccount{}, fmt.Errorf("no access account %s", name)
}

// AddAccess creates a disabled-until-edited account and opens it for the
// operator to choose which drops it may read. New accounts start enabled
// with no drops selected, so they cannot see anything until the list is saved.
func AddAccess(pool, name string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if err := validateClient(name); err != nil {
		return err
	}
	drops, err := ListDrops(pool)
	if err != nil {
		return err
	}
	for _, drop := range drops {
		if drop.Name == name {
			return fmt.Errorf("account name %s is a drop account", name)
		}
	}
	file, err := loadAccessFile()
	if err != nil {
		return err
	}
	for _, acct := range file.Accounts {
		if acct.Name == name {
			return fmt.Errorf("access account %s already exists", name)
		}
	}
	if err := run("groupadd", "-f", accessGroup); err != nil {
		return err
	}
	if _, err := user.Lookup(name); err != nil {
		if err := run("useradd", "--create-home", "--shell", "/usr/sbin/nologin", "--comment", "xgbackup access", name); err != nil {
			return err
		}
	}
	if err := run("usermod", "-aG", accessGroup, name); err != nil {
		return err
	}
	file.Accounts = append(file.Accounts, AccessAccount{Name: name, Enabled: true})
	if err := saveAccessFile(file); err != nil {
		return err
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	if err := installSSHD(cfg.Pool); err != nil {
		return err
	}
	if err := RebuildAccessViews(pool); err != nil {
		return err
	}
	return SyncSamba()
}

// SaveAccess replaces the drop list an access account may read.
func SaveAccess(pool, name string, all bool, clients []string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	file, err := loadAccessFile()
	if err != nil {
		return err
	}
	clean := []string{}
	seen := map[string]bool{}
	if !all {
		drops, err := ListDrops(pool)
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, drop := range drops {
			known[drop.Name] = true
		}
		for _, client := range clients {
			client = strings.TrimSpace(client)
			if client == "" || seen[client] {
				continue
			}
			if !known[client] {
				return fmt.Errorf("no drop account %s", client)
			}
			seen[client] = true
			clean = append(clean, client)
		}
	}
	found := false
	for i, acct := range file.Accounts {
		if acct.Name != name {
			continue
		}
		file.Accounts[i].All = all
		file.Accounts[i].Clients = clean
		found = true
		break
	}
	if !found {
		return fmt.Errorf("no access account %s", name)
	}
	if err := saveAccessFile(file); err != nil {
		return err
	}
	if err := RebuildAccessViews(pool); err != nil {
		return err
	}
	return SyncSamba()
}

func SetAccessEnabled(pool, name string, enabled bool) error {
	if err := requireRoot(); err != nil {
		return err
	}
	file, err := loadAccessFile()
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
		return fmt.Errorf("no access account %s", name)
	}
	if err := saveAccessFile(file); err != nil {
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
		_ = run("smbpasswd", "-e", name)
	} else {
		if _, err := os.Stat(auth); err == nil {
			if err := os.Rename(auth, off); err != nil {
				return err
			}
		}
		_ = run("smbpasswd", "-d", name)
	}
	if err := RebuildAccessViews(pool); err != nil {
		return err
	}
	return SyncSamba()
}

func DeleteAccess(pool, name string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	file, err := loadAccessFile()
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
		return fmt.Errorf("no access account %s", name)
	}
	file.Accounts = next
	if err := saveAccessFile(file); err != nil {
		return err
	}
	view := accessView(pool, name)
	if err := unmountUnder(view); err != nil {
		return err
	}
	_ = os.RemoveAll(view)
	if u, err := user.Lookup(name); err == nil {
		home := u.HomeDir
		if err := run("userdel", name); err != nil {
			return err
		}
		if home == "/home/"+name {
			_ = os.RemoveAll(home)
		}
	}
	if err := RebuildAccessViews(pool); err != nil {
		return err
	}
	return SyncSamba()
}

func accessView(pool, name string) string {
	return filepath.Join(pool, "access", name)
}

// RebuildAccessViews refreshes the read-only snapshot trees access accounts see.
func RebuildAccessViews(pool string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	file, err := loadAccessFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(pool, "access"), 0o755); err != nil {
		return err
	}
	snaps, err := snapshotNames(snapsRoot(pool))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	drops, err := ListClients(pool)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var lines []string
	kept := map[string]bool{}
	for _, acct := range file.Accounts {
		view := accessView(pool, acct.Name)
		kept[acct.Name] = true
		if err := unmountUnder(view); err != nil {
			return err
		}
		if !acct.Enabled {
			continue
		}
		if err := mkdirRoot(view, 0o755); err != nil {
			return err
		}
		snapRoot := filepath.Join(view, "snap")
		if err := mkdirRoot(snapRoot, 0o755); err != nil {
			return err
		}
		allowed := acct.Clients
		if acct.All {
			allowed = drops
		}
		for _, snap := range snaps {
			for _, client := range allowed {
				src := clientSnapDir(pool, snap, client)
				if st, err := os.Stat(src); err != nil || !st.IsDir() {
					continue
				}
				dest := filepath.Join(snapRoot, snap, client)
				if err := os.MkdirAll(dest, 0o755); err != nil {
					return err
				}
				if err := os.Chown(dest, 0, 0); err != nil {
					return err
				}
				if err := run("mount", "--bind", src, dest); err != nil {
					return err
				}
				if err := run("mount", "-o", "remount,bind,ro", dest); err != nil {
					return err
				}
				lines = append(lines, fmt.Sprintf("%s %s none bind,ro 0 0", src, dest))
			}
		}
	}
	entries, err := os.ReadDir(filepath.Join(pool, "access"))
	if err == nil {
		for _, e := range entries {
			if kept[e.Name()] {
				continue
			}
			stale := accessView(pool, e.Name())
			_ = unmountUnder(stale)
			_ = os.RemoveAll(stale)
		}
	}
	return writeFstabBlock(lines)
}

func writeFstabBlock(lines []string) error {
	data, err := os.ReadFile("/etc/fstab")
	if err != nil {
		return err
	}
	content := string(data)
	var block string
	if len(lines) > 0 {
		block = fstabBegin + strings.Join(lines, "\n") + "\n" + fstabEnd
	}
	if i := strings.Index(content, fstabBegin); i >= 0 {
		j := strings.Index(content[i:], fstabEnd)
		if j < 0 {
			return fmt.Errorf("fstab has BEGIN xgbackup-access without END")
		}
		j = i + j + len(fstabEnd)
		content = content[:i] + block + content[j:]
	} else if block != "" {
		if !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += block
	}
	return os.WriteFile("/etc/fstab", []byte(content), 0o644)
}

func AccessSummary(acct AccessAccount) string {
	if acct.All {
		return "ALL"
	}
	if len(acct.Clients) == 0 {
		return "—"
	}
	return strings.Join(acct.Clients, ", ")
}
