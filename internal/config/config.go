package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const (
	ConfigPath        = "/etc/xgbackup/config.json"
	StatePath         = "/var/lib/xgbackup/state.json"
	StatusPath        = "/var/lib/xgbackup/status.json"
	MonitorsPath      = "/etc/xgbackup/monitors.json"
	MonitorAuthPath   = "/etc/xgbackup/monitor-auth.json"
	MonitorResultPath = "/var/lib/xgbackup/monitor-upload.json"
	CopyJobPath       = "/var/lib/xgbackup/copy-job.json"
	DefaultPool       = "/xgback"
	KeysDir           = "/etc/xgbackup/clients"
	SecurityUser      = "user"
	SecuritySecure    = "secure"
)

var ScheduleNames = []string{"hourly", "daily", "weekly", "monthly", "yearly"}

type Schedule struct {
	Enabled bool `json:"enabled"`
	Keep    int  `json:"keep"`
}

// GroupPolicy is the snapshot frequency and retention for one folder group.
// Frequency is "daily" or "hourly". Hourly keep applies only when frequency is hourly.
type GroupPolicy struct {
	Frequency string `json:"frequency"`
	Hourly    int    `json:"hourly"`
	Daily     int    `json:"daily"`
	Weekly    int    `json:"weekly"`
	Monthly   int    `json:"monthly"`
	Yearly    int    `json:"yearly"`
}

// FolderGroup is one btrfs subvolume and the folders inside it.
type FolderGroup struct {
	Name   string      `json:"name"`
	Policy GroupPolicy `json:"policy"`
}

// VaultFolder is a drop folder. It has one drop account.
type VaultFolder struct {
	Group       string `json:"group"`
	Name        string `json:"name"`
	DropAccount string `json:"drop_account"`
}

// AccessAccount reads live folders and the same path in snapshots.
// Folders is "all" or group/name entries.
type AccessAccount struct {
	Name    string   `json:"name"`
	Folders []string `json:"folders"`
}

type RestoreRule struct {
	User   string `json:"user"`
	Client string `json:"client"`
	Prefix string `json:"prefix"`
}

type WebConfig struct {
	Listen    string   `json:"listen,omitempty"`
	Required  []string `json:"required,omitempty"`
	AllowMode string   `json:"allow_mode,omitempty"`
	AllowCIDR []string `json:"allow_cidr,omitempty"`
	Cert      string   `json:"cert,omitempty"`
	Key       string   `json:"key,omitempty"`
}

// UIConfig is what the web menu last saved for schedules and filters.
type UIConfig struct {
	SnapshotMode  string `json:"snapshot_mode,omitempty"`
	SnapshotTime  string `json:"snapshot_time,omitempty"`
	UpgradeMode   string `json:"upgrade_mode,omitempty"`
	UpgradeTime   string `json:"upgrade_time,omitempty"`
	UpgradeDay    string `json:"upgrade_day,omitempty"`
	WebFilter     string `json:"web_filter,omitempty"`
	SMBFilter     string `json:"smb_filter,omitempty"`
	MonitorUpload bool   `json:"monitor_upload,omitempty"`
	MonitorTag    string `json:"monitor_tag,omitempty"`
	TestingRepo   bool   `json:"testing_repo,omitempty"`
	NTPEnabled    bool   `json:"ntp_enabled,omitempty"`
}

type Config struct {
	Pool           string              `json:"pool"`
	VaultID        string              `json:"vault_id"`
	Schedules      map[string]Schedule `json:"schedules"`
	SetupUsers     []string            `json:"setup_users,omitempty"`
	Restore        []RestoreRule       `json:"restore,omitempty"`
	Web            WebConfig           `json:"web,omitempty"`
	SMBAllow       []string            `json:"smb_allow,omitempty"`
	SMBAllowMode   string              `json:"smb_allow_mode,omitempty"`
	UI             UIConfig            `json:"ui,omitempty"`
	Groups         []FolderGroup       `json:"groups,omitempty"`
	Folders        []VaultFolder       `json:"folders,omitempty"`
	AccessAccounts []AccessAccount     `json:"access_accounts,omitempty"`
	Security       string              `json:"security,omitempty"`
}

func (c Config) EffectiveWeb() WebConfig {
	w := c.Web
	if w.Listen == "" {
		w.Listen = "0.0.0.0:443"
	}
	if len(w.Required) == 0 {
		w.Required = []string{"password"}
	}
	return w
}

func DefaultPolicy() GroupPolicy {
	return GroupPolicy{Frequency: "daily", Hourly: 23, Daily: 6, Weekly: 3, Monthly: 11, Yearly: 10}
}

func Default(vaultID string) Config {
	pol := DefaultPolicy()
	return Config{
		Pool:    DefaultPool,
		VaultID: vaultID,
		Schedules: map[string]Schedule{
			"hourly":  {Enabled: false, Keep: pol.Hourly},
			"daily":   {Enabled: true, Keep: pol.Daily},
			"weekly":  {Enabled: true, Keep: pol.Weekly},
			"monthly": {Enabled: true, Keep: pol.Monthly},
			"yearly":  {Enabled: true, Keep: pol.Yearly},
		},
		SetupUsers: []string{"admin"},
		Groups:     []FolderGroup{{Name: "main", Policy: pol}},
		Security:   SecurityUser,
		UI:         UIConfig{NTPEnabled: true},
	}
}

// LoadMonitors reads tag-to-URL entries. The web UI stores the tag, not the URL.
func LoadMonitors() (map[string]string, error) {
	data, err := os.ReadFile(MonitorsPath)
	if err != nil {
		return nil, err
	}
	var tags map[string]string
	if err := json.Unmarshal(data, &tags); err != nil {
		return nil, err
	}
	if tags == nil {
		tags = map[string]string{}
	}
	return tags, nil
}

func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	if cfg.Pool == "" {
		cfg.Pool = DefaultPool
	}
	if cfg.Schedules == nil {
		cfg.Schedules = Default("").Schedules
	}
	if len(cfg.Groups) == 0 {
		cfg.Groups = Default("").Groups
	}
	if cfg.Security == "" {
		cfg.Security = SecurityUser
	}
	return cfg, nil
}

func Save(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func (c Config) Schedule(name string) (Schedule, error) {
	known := false
	for _, n := range ScheduleNames {
		if n == name {
			known = true
			break
		}
	}
	if !known {
		return Schedule{}, errUnknownSchedule(name)
	}
	s, ok := c.Schedules[name]
	if !ok {
		return Schedule{}, errUnknownSchedule(name)
	}
	return s, nil
}

type unknownSchedule string

func errUnknownSchedule(name string) error { return unknownSchedule(name) }

func (e unknownSchedule) Error() string { return "unknown schedule " + string(e) }
