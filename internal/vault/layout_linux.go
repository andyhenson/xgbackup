//go:build linux

package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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

func dropRoot(pool string) string {
	return filepath.Join(pool, "drop")
}

func dropDir(pool, name string) string {
	return filepath.Join(dropRoot(pool), name)
}

func jailDir(pool, name string) string {
	return filepath.Join(pool, "jail", name)
}

func snapsRoot(pool string) string {
	return filepath.Join(pool, "snap")
}

func snapshotTree(pool, snap string) string {
	return filepath.Join(snapsRoot(pool), snap)
}

func clientSnapDir(pool, snap, client string) string {
	return filepath.Join(snapshotTree(pool, snap), client)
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
