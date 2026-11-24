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
	DefaultPool       = "/xgback"
	KeysDir           = "/etc/xgbackup/clients"
)

var ScheduleNames = []string{"hourly", "daily", "weekly", "monthly", "yearly"}

type Schedule struct {
	Enabled bool `json:"enabled"`
	Keep    int  `json:"keep"`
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
}

type Config struct {
	Pool         string              `json:"pool"`
	VaultID      string              `json:"vault_id"`
	Schedules    map[string]Schedule `json:"schedules"`
	SetupUsers   []string            `json:"setup_users,omitempty"`
	Restore      []RestoreRule       `json:"restore,omitempty"`
	Web          WebConfig           `json:"web,omitempty"`
	SMBAllow     []string            `json:"smb_allow,omitempty"`
	SMBAllowMode string              `json:"smb_allow_mode,omitempty"`
	UI           UIConfig            `json:"ui,omitempty"`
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

func Default(vaultID string) Config {
	return Config{
		Pool:    DefaultPool,
		VaultID: vaultID,
		Schedules: map[string]Schedule{
			"hourly":  {Enabled: false, Keep: 48},
			"daily":   {Enabled: true, Keep: 30},
			"weekly":  {Enabled: true, Keep: 12},
			"monthly": {Enabled: true, Keep: 24},
			"yearly":  {Enabled: true, Keep: 0},
		},
		SetupUsers: []string{"admin"},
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
