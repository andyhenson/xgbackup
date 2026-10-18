package syncer

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const taskName = "XG Backup"

var dailyRe = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// ParseDaily accepts HH:MM.
func ParseDaily(s string) (int, int, error) {
	s = strings.TrimSpace(s)
	if !dailyRe.MatchString(s) {
		return 0, 0, fmt.Errorf("time must be HH:MM, for example 02:30")
	}
	hour, _ := strconv.Atoi(s[:2])
	minute, _ := strconv.Atoi(s[3:])
	return hour, minute, nil
}

// ApplySchedule stores a daily backup at hhmm, or clears it when hhmm is empty.
func ApplySchedule(dir, hhmm string) error {
	prof, err := LoadProfile(dir)
	if err != nil {
		return err
	}
	if strings.TrimSpace(hhmm) == "" {
		if err := ClearDaily(); err != nil {
			return err
		}
		prof.Schedule = ""
		return SaveProfile(dir, prof)
	}
	if _, _, err := ParseDaily(hhmm); err != nil {
		return err
	}
	if prof.Host == "" || prof.User == "" || prof.Key == "" || len(prof.Srcs) == 0 {
		return fmt.Errorf("set the vault connection and at least one source folder first")
	}
	if err := SetDaily(hhmm); err != nil {
		return err
	}
	prof.Schedule = hhmm
	return SaveProfile(dir, prof)
}

func exePath() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		return p, nil
	}
	return resolved, nil
}

func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// LaunchdPlist is the per-user Mac schedule.
func LaunchdPlist(exe string, hour, minute int) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.xgbackup.sync</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>run</string>
  </array>
  <key>StartCalendarInterval</key>
  <dict>
    <key>Hour</key>
    <integer>%d</integer>
    <key>Minute</key>
    <integer>%d</integer>
  </dict>
</dict>
</plist>
`, xmlEscape(exe), hour, minute)
}

// SystemdServiceText is the per-user Linux backup service.
func SystemdServiceText(exe string) string {
	return fmt.Sprintf(`[Unit]
Description=XG Backup sync

[Service]
Type=oneshot
ExecStart="%s" run
`, exe)
}

// SystemdTimerText is the per-user Linux daily timer.
func SystemdTimerText(hour, minute int) string {
	return fmt.Sprintf(`[Unit]
Description=XG Backup daily sync

[Timer]
OnCalendar=*-*-* %02d:%02d:00
Persistent=true

[Install]
WantedBy=timers.target
`, hour, minute)
}

// WindowsTaskArgs is the Task Scheduler command that runs a daily backup.
func WindowsTaskArgs(exe, hhmm string) []string {
	tr := fmt.Sprintf(`"%s" run`, exe)
	return []string{"/Create", "/F", "/SC", "DAILY", "/ST", hhmm, "/RL", "LIMITED", "/TN", taskName, "/TR", tr}
}
