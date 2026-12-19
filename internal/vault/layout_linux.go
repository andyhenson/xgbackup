//go:build linux

package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/xgbackup/xgbackup/internal/config"
)

// Account names are Linux user names. xgb-demo and other short lowercase names both fit.
var clientName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,30}[a-z0-9])?$`)

func validateClient(name string) error {
	if !clientName.MatchString(name) {
		return fmt.Errorf("account name must be lowercase, for example xgb-demo")
	}
	switch name {
	case "root", "admin", "menu", "xgbackup":
		return fmt.Errorf("account name %s is reserved", name)
	}
	return nil
}

func groupVol(pool, group string) string {
	if group == "" {
		group = "main"
	}
	return filepath.Join(pool, group)
}

func dropRoot(pool string) string {
	return groupVol(pool, "main")
}

// dropDir is the live folder. A name may be "folder" or "group/folder".
func dropDir(pool, name string) string {
	if group, folder, ok := splitFolder(name); ok {
		return filepath.Join(pool, group, folder)
	}
	for _, g := range knownGroupNames(pool) {
		p := filepath.Join(pool, g, name)
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	return filepath.Join(pool, "main", name)
}

func splitFolder(name string) (group, folder string, ok bool) {
	group, folder, ok = strings.Cut(name, "/")
	if !ok || group == "" || folder == "" || strings.Contains(folder, "/") {
		return "", "", false
	}
	return group, folder, true
}

func knownGroupNames(pool string) []string {
	cfg, err := config.Load(config.ConfigPath)
	if err == nil && len(cfg.Groups) > 0 {
		names := make([]string, 0, len(cfg.Groups))
		for _, g := range cfg.Groups {
			if g.Name != "" {
				names = append(names, g.Name)
			}
		}
		if len(names) > 0 {
			return names
		}
	}
	return []string{"main"}
}

func jailDir(pool, name string) string {
	return filepath.Join(pool, "jail", name)
}

func snapsRoot(pool string) string {
	return filepath.Join(pool, "snap")
}

func groupSnapRoot(pool, group string) string {
	return filepath.Join(snapsRoot(pool), group)
}

func groupSnapshot(pool, group, snap string) string {
	return filepath.Join(groupSnapRoot(pool, group), snap)
}

// snapshotTree finds the group that already has this snapshot, or main.
func snapshotTree(pool, snap string) string {
	for _, g := range knownGroupNames(pool) {
		p := groupSnapshot(pool, g, snap)
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	return groupSnapshot(pool, "main", snap)
}

func clientSnapDir(pool, snap, client string) string {
	group := "main"
	if g, folder, ok := splitFolder(client); ok {
		return filepath.Join(groupSnapshot(pool, g, snap), folder)
	}
	for _, g := range knownGroupNames(pool) {
		p := filepath.Join(pool, g, client)
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			group = g
			break
		}
	}
	return filepath.Join(groupSnapshot(pool, group, snap), client)
}

func restoreDir(pool string) string {
	return filepath.Join(pool, "restore")
}

func mkdirRoot(path string, mode os.FileMode) error {
	if err := os.MkdirAll(path, mode); err != nil {
		return err
	}
	if err := os.Chown(path, 0, 0); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}
