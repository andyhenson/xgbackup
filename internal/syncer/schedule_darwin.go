//go:build darwin

package syncer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func launchdPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", "com.xgbackup.sync.plist"), nil
}

// SetDaily writes a LaunchAgent and loads it for this user.
func SetDaily(hhmm string) error {
	hour, minute, err := ParseDaily(hhmm)
	if err != nil {
		return err
	}
	exe, err := exePath()
	if err != nil {
		return err
	}
	path, err := launchdPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(LaunchdPlist(exe, hour, minute)), 0o644); err != nil {
		return err
	}
	domain := fmt.Sprintf("gui/%d", os.Getuid())
	_ = exec.Command("launchctl", "bootout", domain, path).Run()
	out, err := exec.Command("launchctl", "bootstrap", domain, path).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("schedule: %s", msg)
	}
	return nil
}

// ClearDaily unloads and removes the LaunchAgent.
func ClearDaily() error {
	path, err := launchdPath()
	if err != nil {
		return err
	}
	domain := fmt.Sprintf("gui/%d", os.Getuid())
	_ = exec.Command("launchctl", "bootout", domain, path).Run()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
