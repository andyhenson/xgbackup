//go:build linux

package vault

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strings"

	"github.com/xgbackup/xgbackup/internal/config"
	"github.com/xgbackup/xgbackup/internal/retain"
)

func loadCfg() (config.Config, error) {
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		if os.IsNotExist(err) {
			return config.Default(""), nil
		}
		return config.Config{}, err
	}
	return cfg, nil
}

func saveCfg(cfg config.Config) error {
	return config.Save(config.ConfigPath, cfg)
}

// EnsureGroup creates the btrfs subvolume for a folder group and records it.
func EnsureGroup(pool, name string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if err := validateClient(name); err != nil {
		return err
	}
	vol := groupVol(pool, name)
	if _, err := os.Stat(vol); os.IsNotExist(err) {
		if err := run("btrfs", "subvolume", "create", vol); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if err := os.Chmod(vol, 0o711); err != nil {
		return err
	}
	if err := mkdirRoot(groupSnapRoot(pool, name), 0o750); err != nil {
		return err
	}
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	for _, g := range cfg.Groups {
		if g.Name == name {
			return saveCfg(cfg)
		}
	}
	cfg.Groups = append(cfg.Groups, config.FolderGroup{Name: name, Policy: config.DefaultPolicy()})
	return saveCfg(cfg)
}

func RemoveGroup(pool, name string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if name == "main" {
		return fmt.Errorf("the main folder group stays")
	}
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	for _, f := range cfg.Folders {
		if f.Group == name {
			return fmt.Errorf("folder group %s still has folders", name)
		}
	}
	next := cfg.Groups[:0]
	found := false
	for _, g := range cfg.Groups {
		if g.Name == name {
			found = true
			continue
		}
		next = append(next, g)
	}
	if !found {
		return fmt.Errorf("no folder group %s", name)
	}
	cfg.Groups = next
	if err := saveCfg(cfg); err != nil {
		return err
	}
	_ = deleteSnapshot(groupVol(pool, name))
	return nil
}

func SetGroupPolicy(name string, pol config.GroupPolicy) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if pol.Frequency != "daily" && pol.Frequency != "hourly" {
		return fmt.Errorf("frequency must be daily or hourly")
	}
	for _, n := range []int{pol.Hourly, pol.Daily, pol.Weekly, pol.Monthly, pol.Yearly} {
		if n < 1 {
			return fmt.Errorf("keep counts must be at least 1")
		}
	}
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	found := false
	for i, g := range cfg.Groups {
		if g.Name == name {
			cfg.Groups[i].Policy = pol
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("no folder group %s", name)
	}
	return saveCfg(cfg)
}

func rememberFolder(group, folder, account string) error {
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	for i, f := range cfg.Folders {
		if f.Group == group && f.Name == folder {
			cfg.Folders[i].DropAccount = account
			return saveCfg(cfg)
		}
	}
	cfg.Folders = append(cfg.Folders, config.VaultFolder{Group: group, Name: folder, DropAccount: account})
	return saveCfg(cfg)
}

// AddFolder creates a drop folder in a group and gives it one drop account.
func AddFolder(pool, group, folder, account, kind string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if group == "" {
		group = "main"
	}
	if account == "" {
		account = folder
	}
	if kind == "" {
		kind = dropSSH
	}
	if err := validateClient(folder); err != nil {
		return err
	}
	if err := validateClient(account); err != nil {
		return err
	}
	if err := EnsureGroup(pool, group); err != nil {
		return err
	}
	for _, f := range mustFolders() {
		if f.Group == group && f.Name == folder && f.DropAccount != "" && f.DropAccount != account {
			return fmt.Errorf("folder %s already belongs to %s", folder, f.DropAccount)
		}
	}
	if _, err := user.Lookup(account); err != nil {
		if err := run("useradd", "--create-home", "--shell", sshShell, "--comment", "xgbackup drop", account); err != nil {
			return err
		}
	}
	dir := filepath.Join(groupVol(pool, group), folder)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	u, err := user.Lookup(account)
	if err != nil {
		return err
	}
	if err := run("chown", u.Uid+":"+u.Gid, dir); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	if kind == dropSSH || kind == dropSMB {
		if err := prepareAccount(pool, account); err != nil && account == folder && group == "main" {
			return err
		}
		_ = setupJail(pool, account, dir)
	}
	file, err := loadDropFile()
	if err != nil {
		return err
	}
	if _, ok := findDrop(file, account); !ok {
		file.Accounts = append(file.Accounts, DropAccount{Name: account, Type: kind, Enabled: true, Group: group, Folder: folder})
		if err := saveDropFile(file); err != nil {
			return err
		}
	}
	return rememberFolder(group, folder, account)
}

func mustFolders() []config.VaultFolder {
	cfg, err := loadCfg()
	if err != nil {
		return nil
	}
	return cfg.Folders
}

func RemoveFolder(pool, group, folder string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if group == "" {
		group = "main"
	}
	dir := filepath.Join(groupVol(pool, group), folder)
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return forgetFolder(group, folder)
}

func forgetFolder(group, folder string) error {
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	next := cfg.Folders[:0]
	for _, f := range cfg.Folders {
		if f.Group == group && f.Name == folder {
			continue
		}
		next = append(next, f)
	}
	cfg.Folders = next
	return saveCfg(cfg)
}

func policyOf(cfg config.Config, group string) config.GroupPolicy {
	for _, g := range cfg.Groups {
		if g.Name == group {
			if g.Policy.Frequency == "" {
				g.Policy.Frequency = "daily"
			}
			return g.Policy
		}
	}
	return config.DefaultPolicy()
}

func retainPolicy(pol config.GroupPolicy) retain.Policy {
	if pol.Daily < 1 {
		pol = config.DefaultPolicy()
	}
	return retain.Policy{
		DailyOn: true, DailyKeep: pol.Daily,
		WeeklyOn: true, WeeklyKeep: pol.Weekly,
		MonthlyOn: true, MonthlyKeep: pol.Monthly,
		YearlyOn: true, YearlyKeep: pol.Yearly,
		HourlyOn: pol.Frequency == "hourly", HourlyKeep: pol.Hourly,
	}
}

func listGroupSnapshots(pool, group string) ([]string, error) {
	entries, err := os.ReadDir(groupSnapRoot(pool, group))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "snap-") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}

func listAllSnapshots(pool string) ([]string, error) {
	seen := map[string]bool{}
	var names []string
	for _, g := range knownGroupNames(pool) {
		one, err := listGroupSnapshots(pool, g)
		if err != nil {
			return nil, err
		}
		for _, name := range one {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	sort.Strings(names)
	return names, nil
}
