package syncer

import (
	"strings"
	"testing"
)

func TestParseDaily(t *testing.T) {
	hour, minute, err := ParseDaily("02:30")
	if err != nil || hour != 2 || minute != 30 {
		t.Fatalf("%d %d %v", hour, minute, err)
	}
	if _, _, err := ParseDaily("25:00"); err == nil {
		t.Fatal("expected bad hour")
	}
	if _, _, err := ParseDaily("2:30"); err == nil {
		t.Fatal("expected two-digit hour")
	}
}

func TestScheduleText(t *testing.T) {
	plist := LaunchdPlist(`/Users/me/xgbackup-sync`, 2, 5)
	if !strings.Contains(plist, "<integer>2</integer>") || !strings.Contains(plist, "<string>run</string>") {
		t.Fatalf("plist %s", plist)
	}
	timer := SystemdTimerText(2, 5)
	if !strings.Contains(timer, "02:05:00") {
		t.Fatal(timer)
	}
	args := WindowsTaskArgs(`C:\Users\me\xgbackup-sync.exe`, "02:05")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "DAILY") || !strings.Contains(joined, "02:05") || !strings.Contains(joined, "XG Backup") {
		t.Fatal(joined)
	}
}
