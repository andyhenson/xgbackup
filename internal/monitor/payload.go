package monitor

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const MaxBody = 999

// Disk is one pool member in the upload. A single disk is left off the body.
type Disk struct {
	Name  string `json:"Name"`
	State string `json:"State"`
}

// ClientBackup is one drop account in the local status.
type ClientBackup struct {
	Name  string
	OK    bool
	Error string
}

// Input is the vault status turned into a monitor upload.
type Input struct {
	When           time.Time
	Account        string
	Name           string
	Password       string
	DiskStatus     string
	DiskUsage      int
	LatestSnapshot string
	MissingDisk    bool
	Disks          []Disk
	Clients        []ClientBackup
}

type uploadBody struct {
	Date           string            `json:"Date"`
	Name           string            `json:"Name"`
	Account        string            `json:"Account"`
	Password       string            `json:"Password"`
	ServerStatus   string            `json:"ServerStatus"`
	DiskStatus     string            `json:"DiskStatus"`
	DiskUsage      int               `json:"DiskUsage"`
	BackupStatus   string            `json:"BackupStatus"`
	LatestSnapshot string            `json:"LatestSnapshot,omitempty"`
	Disks          []Disk            `json:"Disks,omitempty"`
	Backups        map[string]string `json:"Backups,omitempty"`
}

// ScheduleUploads reports whether this snapshot schedule should phone the monitor.
func ScheduleUploads(schedule string) bool {
	return schedule == "daily" || schedule == "hourly"
}

// BackupWord maps one account to the monitor's OK, Warn, or Fail.
func BackupWord(ok bool, lastError string) string {
	if ok {
		return "OK"
	}
	if lastError == "no snapshot yet" {
		return "Warn"
	}
	return "Fail"
}

// OverallBackup is Fail if any account failed, otherwise Warn if any is only missing a snapshot.
func OverallBackup(words []string) string {
	warn := false
	for _, word := range words {
		switch word {
		case "Fail":
			return "Fail"
		case "Warn":
			warn = true
		}
	}
	if warn {
		return "Warn"
	}
	return "OK"
}

// DiskWord maps the local pool check. An unreadable pool is Fail. A missing btrfs member is Warn.
func DiskWord(local string, missing bool) string {
	if local != "" && local != "good" && local != "OK" {
		return "Fail"
	}
	if missing {
		return "Warn"
	}
	return "OK"
}

// ParsePoolShow reads `btrfs filesystem show` text. Disks are returned only when
// more than one member is listed. A missing member sets missing.
func ParsePoolShow(text string) (disks []Disk, missing bool) {
	for _, line := range strings.Split(text, "\n") {
		if !strings.Contains(line, "devid") || !strings.Contains(line, "path") {
			continue
		}
		fields := strings.Fields(line)
		path := ""
		for i, field := range fields {
			if field == "path" && i+1 < len(fields) {
				path = fields[i+1]
				break
			}
		}
		if path == "" {
			continue
		}
		state := "OK"
		name := filepath.Base(path)
		if strings.EqualFold(path, "MISSING") || strings.Contains(strings.ToLower(line), "missing") {
			state = "Fail"
			missing = true
			name = "missing"
		}
		disks = append(disks, Disk{Name: name, State: state})
	}
	if strings.Contains(strings.ToLower(text), "some devices missing") {
		missing = true
	}
	if len(disks) < 2 {
		return nil, missing
	}
	return disks, missing
}

// BuildBody returns compact JSON of at most MaxBody bytes. Backups are dropped
// first, then Disks, when the password makes the body too long.
func BuildBody(in Input) ([]byte, error) {
	account := strings.TrimSpace(in.Account)
	name := strings.TrimSpace(in.Name)
	if account == "" || name == "" || in.Password == "" {
		return nil, fmt.Errorf("monitor account, name, or password is missing")
	}
	words := make([]string, 0, len(in.Clients))
	backups := make(map[string]string, len(in.Clients))
	for _, client := range in.Clients {
		clientName := strings.TrimSpace(client.Name)
		if clientName == "" {
			continue
		}
		word := BackupWord(client.OK, client.Error)
		backups[clientName] = word
		words = append(words, word)
	}
	if len(backups) == 0 {
		backups = nil
	}
	disks := in.Disks
	if len(disks) < 2 {
		disks = nil
	}
	when := in.When.UTC()
	base := uploadBody{
		Date:           when.Format("20060102T15"),
		Name:           name,
		Account:        account,
		Password:       in.Password,
		ServerStatus:   "OK",
		DiskStatus:     DiskWord(in.DiskStatus, in.MissingDisk),
		DiskUsage:      in.DiskUsage,
		BackupStatus:   OverallBackup(words),
		LatestSnapshot: strings.TrimSpace(in.LatestSnapshot),
	}
	raw, err := marshalBody(base, disks, backups)
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxBody && backups != nil {
		raw, err = marshalBody(base, disks, nil)
		if err != nil {
			return nil, err
		}
	}
	if len(raw) > MaxBody && disks != nil {
		raw, err = marshalBody(base, nil, nil)
		if err != nil {
			return nil, err
		}
	}
	if len(raw) > MaxBody {
		return nil, fmt.Errorf("JSON body is longer than 999 characters")
	}
	return raw, nil
}

func marshalBody(base uploadBody, disks []Disk, backups map[string]string) ([]byte, error) {
	base.Disks = disks
	base.Backups = backups
	return json.Marshal(base)
}
