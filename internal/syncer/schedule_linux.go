//go:build linux

package syncer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func systemdUserDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "systemd", "user"), nil
}

// SetDaily writes a systemd user timer and enables it.
func SetDaily(hhmm string) error {
	hour, minute, err := ParseDaily(hhmm)
	if err != nil {
		return err
	}
	exe, err := exePath()
	if err != nil {
		return err
	}
	dir, err := systemdUserDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "xgbackup-sync.service"), []byte(SystemdServiceText(exe)), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "xgbackup-sync.timer"), []byte(SystemdTimerText(hour, minute)), 0o644); err != nil {
		return err
	}
	if out, err := exec.Command("systemctl", "--user", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("schedule: %s", strings.TrimSpace(string(out)))
	}
	out, err := exec.Command("systemctl", "--user", "enable", "--now", "xgbackup-sync.timer").CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("schedule: %s", msg)
	}
	return nil
}

// ClearDaily disables the user timer and removes its unit files.
func ClearDaily() error {
	_ = exec.Command("systemctl", "--user", "disable", "--now", "xgbackup-sync.timer").Run()
	dir, err := systemdUserDir()
	if err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(dir, "xgbackup-sync.timer"))
	_ = os.Remove(filepath.Join(dir, "xgbackup-sync.service"))
	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	return nil
}
