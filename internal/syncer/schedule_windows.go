//go:build windows

package syncer

import (
	"fmt"
	"os/exec"
	"strings"
)

// SetDaily registers a Task Scheduler task named XG Backup.
func SetDaily(hhmm string) error {
	if _, _, err := ParseDaily(hhmm); err != nil {
		return err
	}
	exe, err := exePath()
	if err != nil {
		return err
	}
	out, err := exec.Command("schtasks", WindowsTaskArgs(exe, hhmm)...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("schedule: %s", msg)
	}
	return nil
}

// ClearDaily removes the XG Backup task. A missing task is already clear.
func ClearDaily() error {
	out, err := exec.Command("schtasks", "/Delete", "/F", "/TN", taskName).CombinedOutput()
	if err != nil {
		msg := strings.ToLower(string(out))
		if strings.Contains(msg, "cannot find") {
			return nil
		}
		text := strings.TrimSpace(string(out))
		if text == "" {
			text = err.Error()
		}
		return fmt.Errorf("clear schedule: %s", text)
	}
	return nil
}
