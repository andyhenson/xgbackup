//go:build linux

package vault

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/xgbackup/xgbackup/internal/config"
)

const (
	defaultCloudClient = "xgb-cloud"
	defaultCloudDaily  = "21:00"
	rcloneGUIAddr      = "127.0.0.1:5572"
)

var (
	cloudConfigPath  = "/etc/xgbackup/cloud.json"
	rcloneConfigPath = "/etc/xgbackup/rclone.conf"
	cloudKeyRoot     = "/etc/xgbackup"
	sourceName       = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)
	rcloneDeviceName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,31}$`)
	clockTime        = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
)

// CloudSource is one daily pull. Kind is git or rclone.
type CloudSource struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	URL     string `json:"url,omitempty"`
	Device  string `json:"device,omitempty"`
	Backend string `json:"backend,omitempty"`
	Path    string `json:"path,omitempty"`
	Client  string `json:"client,omitempty"`
	Key     string `json:"key,omitempty"`
	Host    string `json:"host,omitempty"`
	User    string `json:"user,omitempty"`
}

// CloudConfig is /etc/xgbackup/cloud.json. Secrets are not stored here.
type CloudConfig struct {
	Client  string        `json:"client"`
	Daily   string        `json:"daily"`
	Sources []CloudSource `json:"sources"`
}

// CloudState is the last pull of one source.
type CloudState struct {
	Time  string `json:"time"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

func loadCloud() (CloudConfig, error) {
	data, err := os.ReadFile(cloudConfigPath)
	if err != nil {
		if os.IsNotExist(err) {
			return CloudConfig{Client: defaultCloudClient, Daily: defaultCloudDaily, Sources: []CloudSource{}}, nil
		}
		return CloudConfig{}, err
	}
	var cfg CloudConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return CloudConfig{}, err
	}
	if cfg.Client == "" {
		cfg.Client = defaultCloudClient
	}
	if cfg.Daily == "" {
		cfg.Daily = defaultCloudDaily
	}
	if cfg.Sources == nil {
		cfg.Sources = []CloudSource{}
	}
	return cfg, nil
}

func saveCloud(cfg CloudConfig) error {
	if cfg.Client == "" {
		cfg.Client = defaultCloudClient
	}
	if cfg.Sources == nil {
		cfg.Sources = []CloudSource{}
	}
	if err := os.MkdirAll(filepath.Dir(cloudConfigPath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := cloudConfigPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, cloudConfigPath)
}

func (c CloudConfig) source(name string) (CloudSource, bool) {
	for _, src := range c.Sources {
		if src.Name == name {
			return src, true
		}
	}
	return CloudSource{}, false
}

func clientOf(cfg CloudConfig, src CloudSource) string {
	if src.Client != "" {
		return src.Client
	}
	if cfg.Client != "" {
		return cfg.Client
	}
	return defaultCloudClient
}

// AddCloudSource saves a git mirror or an rclone device pull.
func AddCloudSource(src CloudSource) error {
	if err := requireRoot(); err != nil {
		return err
	}
	clean, err := normalizeSource(src)
	if err != nil {
		return err
	}
	cfg, err := loadCloud()
	if err != nil {
		return err
	}
	if _, ok := cfg.source(clean.Name); ok {
		return fmt.Errorf("cloud source %s already exists", clean.Name)
	}
	client := clientOf(cfg, clean)
	if client != defaultCloudClient {
		for _, have := range cfg.Sources {
			if clientOf(cfg, have) == client {
				return fmt.Errorf("drop account %s already has a cloud source", client)
			}
		}
	}
	cfg.Sources = append(cfg.Sources, clean)
	if err := saveCloud(cfg); err != nil {
		return err
	}
	kind := clean.Kind
	if clean.Kind == "rclone" && clean.Backend != "" {
		kind = clean.Backend
	}
	return noteCloudKind(client, kind)
}

// RemoveCloudSource drops a source from the daily list. Files already in the drop stay there.
func RemoveCloudSource(name string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if !sourceName.MatchString(name) {
		return fmt.Errorf("source name must be a short lowercase label")
	}
	cfg, err := loadCloud()
	if err != nil {
		return err
	}
	next := cfg.Sources[:0]
	found := false
	for _, src := range cfg.Sources {
		if src.Name == name {
			found = true
			continue
		}
		next = append(next, src)
	}
	if !found {
		return fmt.Errorf("no cloud source %s", name)
	}
	cfg.Sources = next
	return saveCloud(cfg)
}

// CloudText is the source list for the menu and the CLI.
func CloudText() (string, error) {
	cfg, err := loadCloud()
	if err != nil {
		return "", err
	}
	state, err := loadState()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "client %s\n", cfg.Client)
	fmt.Fprintf(&b, "daily %s\n", cfg.Daily)
	if len(cfg.Sources) == 0 {
		fmt.Fprintf(&b, "sources none\n")
		return b.String(), nil
	}
	for _, src := range cfg.Sources {
		run := state.Cloud[src.Name]
		ok := "never"
		if run.Time != "" {
			if run.OK {
				ok = "ok"
			} else {
				ok = "failed"
			}
		}
		fmt.Fprintf(&b, "source %s %s client=%s %s", src.Name, src.Kind, clientOf(cfg, src), ok)
		if run.Error != "" {
			fmt.Fprintf(&b, " error=%s", run.Error)
		}
		fmt.Fprintf(&b, "\n")
	}
	return b.String(), nil
}

// RunCloud pulls every source, or one named source. A missing git or rclone
// binary is reported and that drop is left unchanged.
func RunCloud(pool, only string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	cfg, err := loadCloud()
	if err != nil {
		return err
	}
	if only != "" && !sourceName.MatchString(only) {
		return fmt.Errorf("source name must be a short lowercase label")
	}
	var failed []string
	ran := false
	for _, src := range cfg.Sources {
		if only != "" && src.Name != only {
			continue
		}
		client := clientOf(cfg, src)
		if off, err := dropIsDisabled(client); err != nil {
			return err
		} else if off {
			if only != "" {
				return fmt.Errorf("drop account %s is disabled", client)
			}
			continue
		}
		ran = true
		if err := pullSource(pool, cfg, src); err != nil {
			_ = rememberCloud(src.Name, false, err.Error())
			failed = append(failed, src.Name+": "+err.Error())
			continue
		}
		if err := rememberCloud(src.Name, true, ""); err != nil {
			failed = append(failed, src.Name+": "+err.Error())
		}
	}
	if only != "" && !ran {
		return fmt.Errorf("no cloud source %s", only)
	}
	if vaultCfg, err := config.Load(config.ConfigPath); err == nil {
		_ = WriteStatus(vaultCfg)
	}
	if len(failed) > 0 {
		return fmt.Errorf("%s", strings.Join(failed, "; "))
	}
	return nil
}

func pullSource(pool string, cfg CloudConfig, src CloudSource) error {
	clean, err := normalizeSource(src)
	if err != nil {
		return err
	}
	tool := "git"
	switch clean.Kind {
	case "rclone":
		tool = "rclone"
	case "scp":
		tool = "rsync"
	}
	if _, err := exec.LookPath(tool); err != nil {
		return fmt.Errorf("%s is not installed", tool)
	}
	client := clientOf(cfg, clean)
	if err := validateClient(client); err != nil {
		return err
	}
	if _, err := os.Stat(dropDir(pool, client)); err != nil {
		if err := EnsureDrop(pool, client, dropCloud); err != nil {
			return err
		}
	}
	drop := dropDir(pool, client)
	switch clean.Kind {
	case "git":
		return mirrorGit(drop, clean)
	case "rclone":
		return syncRclone(drop, clean)
	case "scp":
		return syncScp(drop, clean)
	default:
		return fmt.Errorf("unknown cloud kind %s", clean.Kind)
	}
}

func mirrorGit(drop string, src CloudSource) error {
	dest := filepath.Join(drop, src.Name+".git")
	if err := stayIn(drop, dest); err != nil {
		return err
	}
	env := os.Environ()
	if src.Key != "" {
		env = append(env, "GIT_SSH_COMMAND="+gitSSHCommand(src.Key))
	}
	if st, err := os.Stat(dest); err == nil {
		if !st.IsDir() {
			return fmt.Errorf("%s is not a git mirror", dest)
		}
		if err := git(env, "-C", dest, "remote", "set-url", "origin", src.URL); err != nil {
			return err
		}
		return git(env, "-C", dest, "remote", "update", "--prune")
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := git(env, "clone", "--mirror", "--", src.URL, dest); err != nil {
		return err
	}
	return git(env, "-C", dest, "remote", "set-url", "origin", src.URL)
}

func git(env []string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return nil
}

func gitSSHCommand(key string) string {
	return "ssh -i '" + key + "' -o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new"
}

func syncRclone(drop string, src CloudSource) error {
	dest := filepath.Join(drop, src.Name)
	if err := stayIn(drop, dest); err != nil {
		return err
	}
	names, err := rcloneRemotes()
	if err != nil {
		return err
	}
	found := false
	for _, name := range names {
		if name == src.Device {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("rclone device %s is not configured", src.Device)
	}
	remote := src.Device + ":" + src.Path
	cmd := exec.Command("rclone", "sync", remote, dest)
	cmd.Env = append(os.Environ(), "RCLONE_CONFIG="+rcloneConfigPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("rclone sync %s: %s", remote, msg)
	}
	return nil
}

func rcloneRemotes() ([]string, error) {
	cmd := exec.Command("rclone", "listremotes")
	cmd.Env = append(os.Environ(), "RCLONE_CONFIG="+rcloneConfigPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("rclone listremotes: %s", msg)
	}
	var names []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, ":"))
		if line != "" {
			names = append(names, line)
		}
	}
	return names, nil
}

func syncScp(drop string, src CloudSource) error {
	if _, err := exec.LookPath("rsync"); err != nil {
		return fmt.Errorf("rsync is not installed")
	}
	ssh := "ssh -o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new"
	if src.Key != "" {
		ssh += " -i '" + src.Key + "'"
	}
	remote := src.User + "@" + src.Host + ":" + src.Path
	cmd := exec.Command("rsync", "-a", "-e", ssh, remote, drop+"/")
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("rsync %s: %s", remote, msg)
	}
	return nil
}

func rememberCloud(name string, ok bool, msg string) error {
	state, err := loadState()
	if err != nil {
		return err
	}
	if state.Cloud == nil {
		state.Cloud = map[string]CloudState{}
	}
	state.Cloud[name] = CloudState{Time: time.Now().UTC().Format(time.RFC3339), OK: ok, Error: msg}
	return saveState(state)
}

// SetCloudSchedule turns the daily pull on at HH:MM local time, or off.
func SetCloudSchedule(daily string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	daily = strings.TrimSpace(daily)
	if daily != "off" && !clockTime.MatchString(daily) {
		return fmt.Errorf("daily time must be HH:MM or off")
	}
	cfg, err := loadCloud()
	if err != nil {
		return err
	}
	cfg.Daily = daily
	if err := saveCloud(cfg); err != nil {
		return err
	}
	unit := "/usr/lib/systemd/system/xgbackup-cloud.timer"
	if _, err := os.Stat(unit); err != nil {
		return fmt.Errorf("missing %s (install the xgbackup package or run make install)", unit)
	}
	if daily == "off" {
		if out, err := exec.Command("systemctl", "disable", "--now", "xgbackup-cloud.timer").CombinedOutput(); err != nil {
			return fmt.Errorf("disable cloud timer: %s", strings.TrimSpace(string(out)))
		}
		return nil
	}
	dir := "/etc/systemd/system/xgbackup-cloud.timer.d"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	body := "[Timer]\nOnCalendar=\nOnCalendar=*-*-* " + daily + ":00\n"
	if err := os.WriteFile(filepath.Join(dir, "time.conf"), []byte(body), 0o644); err != nil {
		return err
	}
	if out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("daemon-reload: %s", strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command("systemctl", "enable", "xgbackup-cloud.timer").CombinedOutput(); err != nil {
		return fmt.Errorf("enable cloud timer: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func normalizeSource(src CloudSource) (CloudSource, error) {
	src.Name = strings.TrimSpace(src.Name)
	src.Kind = strings.TrimSpace(src.Kind)
	src.URL = strings.TrimSpace(src.URL)
	src.Device = strings.TrimSpace(src.Device)
	src.Path = strings.TrimSpace(src.Path)
	src.Client = strings.TrimSpace(src.Client)
	src.Key = strings.TrimSpace(src.Key)
	src.Host = strings.TrimSpace(src.Host)
	src.User = strings.TrimSpace(src.User)
	src.Backend = strings.TrimSpace(src.Backend)
	if !sourceName.MatchString(src.Name) {
		return CloudSource{}, fmt.Errorf("source name must be a short lowercase label")
	}
	if src.Client != "" {
		if err := validateClient(src.Client); err != nil {
			return CloudSource{}, err
		}
	}
	switch src.Kind {
	case "git":
		clean, err := publicGitURL(src.URL)
		if err != nil {
			return CloudSource{}, err
		}
		src.URL = clean
		src.Device = ""
		src.Path = ""
		if src.Key != "" {
			key, err := checkCloudKey(src.Key)
			if err != nil {
				return CloudSource{}, err
			}
			src.Key = key
		}
	case "rclone":
		if !rcloneDeviceName.MatchString(src.Device) {
			return CloudSource{}, fmt.Errorf("rclone device name must look like onedrive or s3")
		}
		if strings.ContainsAny(src.Path, "\r\n") || strings.HasPrefix(src.Path, "-") {
			return CloudSource{}, fmt.Errorf("rclone path is not valid")
		}
		src.URL = ""
		src.Key = ""
		src.Host = ""
		src.User = ""
	case "scp":
		if err := checkScpTarget(src.Host, src.User, src.Path); err != nil {
			return CloudSource{}, err
		}
		if src.Key != "" {
			key, err := checkCloudKey(src.Key)
			if err != nil {
				return CloudSource{}, err
			}
			src.Key = key
		}
		src.URL = ""
		src.Device = ""
		src.Backend = ""
	default:
		return CloudSource{}, fmt.Errorf("cloud kind must be git, scp, or rclone")
	}
	return src, nil
}

func checkScpTarget(host, userName, path string) error {
	hostOK := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,253}$`)
	userOK := regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)
	if !hostOK.MatchString(host) {
		return fmt.Errorf("scp host is not valid")
	}
	if !userOK.MatchString(userName) {
		return fmt.Errorf("scp user is not valid")
	}
	if path == "" || strings.ContainsAny(path, "\r\n'\" ") || strings.HasPrefix(path, "-") {
		return fmt.Errorf("scp path is not valid")
	}
	return nil
}

// UpsertCloudSource adds a source or replaces one with the same name.
// A dedicated drop account (anything other than xgb-cloud) can hold one source.
func UpsertCloudSource(src CloudSource) error {
	if err := requireRoot(); err != nil {
		return err
	}
	clean, err := normalizeSource(src)
	if err != nil {
		return err
	}
	cfg, err := loadCloud()
	if err != nil {
		return err
	}
	client := clientOf(cfg, clean)
	if client != defaultCloudClient {
		for _, have := range cfg.Sources {
			if have.Name == clean.Name {
				continue
			}
			if clientOf(cfg, have) == client {
				return fmt.Errorf("drop account %s already has a cloud source", client)
			}
		}
	}
	replaced := false
	for i, have := range cfg.Sources {
		if have.Name == clean.Name {
			cfg.Sources[i] = clean
			replaced = true
			break
		}
	}
	if !replaced {
		cfg.Sources = append(cfg.Sources, clean)
	}
	if err := saveCloud(cfg); err != nil {
		return err
	}
	kind := clean.Kind
	if clean.Kind == "rclone" && clean.Backend != "" {
		kind = clean.Backend
	}
	return noteCloudKind(client, kind)
}

func publicGitURL(raw string) (string, error) {
	if raw == "" || strings.ContainsAny(raw, " \t\r\n") || strings.HasPrefix(raw, "-") {
		return "", fmt.Errorf("git url is not valid")
	}
	if strings.Contains(raw, "..") {
		return "", fmt.Errorf("git url is not valid")
	}
	if strings.HasPrefix(raw, "git@") {
		if strings.Contains(raw, "://") {
			return "", fmt.Errorf("git url is not valid")
		}
		return raw, nil
	}
	if strings.HasPrefix(raw, "/") {
		clean := filepath.Clean(raw)
		if clean != raw {
			return "", fmt.Errorf("git url is not valid")
		}
		return clean, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("git url is not valid")
	}
	switch u.Scheme {
	case "https", "http", "ssh":
	default:
		return "", fmt.Errorf("git url is not valid")
	}
	if u.User != nil {
		if _, ok := u.User.Password(); ok {
			return "", fmt.Errorf("git url must not contain a token; use an SSH key")
		}
		if u.Scheme == "http" || u.Scheme == "https" {
			return "", fmt.Errorf("git url must not contain a token; use an SSH key")
		}
	}
	return raw, nil
}

func checkCloudKey(path string) (string, error) {
	if strings.Contains(path, "'") || !filepath.IsAbs(path) {
		return "", fmt.Errorf("git key must be a file under /etc/xgbackup")
	}
	root, err := filepath.Abs(cloudKeyRoot)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("git key must be a file under /etc/xgbackup")
	}
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("git key must be a file under /etc/xgbackup")
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("git key must be a file under /etc/xgbackup")
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("git key must be mode 600")
	}
	return real, nil
}

func stayIn(root, path string) error {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("destination leaves the drop")
	}
	return nil
}

var rcloneBackendName = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
var rcloneParamName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// RcloneBackends is the type list for the cloud page. A short built-in list
// is used when rclone is not installed.
func RcloneBackends() []string {
	fallback := []string{"s3", "b2", "drive", "onedrive", "dropbox", "sftp", "webdav", "azureblob", "ftp", "smb"}
	if _, err := exec.LookPath("rclone"); err != nil {
		return fallback
	}
	cmd := exec.Command("rclone", "help", "backends")
	out, err := cmd.Output()
	if err != nil {
		return fallback
	}
	var names []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if rcloneBackendName.MatchString(line) {
			names = append(names, line)
		}
	}
	if len(names) == 0 {
		return fallback
	}
	sort.Strings(names)
	return names
}

// ParseRcloneParams reads "key = value" lines from the cloud form.
func ParseRcloneParams(text string) (map[string]string, error) {
	params := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("rclone parameter must look like key = value")
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if !rcloneParamName.MatchString(key) || val == "" || strings.ContainsAny(val, "\r\n") || strings.HasPrefix(val, "-") {
			return nil, fmt.Errorf("rclone parameter %s is not valid", key)
		}
		params[key] = val
	}
	return params, nil
}

// ConfigureRclone writes one remote into /etc/xgbackup/rclone.conf.
func ConfigureRclone(name, backend string, params map[string]string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if !rcloneDeviceName.MatchString(name) {
		return fmt.Errorf("rclone device name must look like onedrive or s3")
	}
	if !rcloneBackendName.MatchString(backend) {
		return fmt.Errorf("unknown rclone backend %s", backend)
	}
	if err := ensureRcloneConfig(); err != nil {
		return err
	}
	env := append(os.Environ(), "RCLONE_CONFIG="+rcloneConfigPath)
	del := exec.Command("rclone", "config", "delete", name)
	del.Env = env
	_ = del.Run()
	args := []string{"config", "create", name, backend}
	for key, val := range params {
		if !rcloneParamName.MatchString(key) || strings.ContainsAny(val, "\r\n") || strings.HasPrefix(val, "-") {
			return fmt.Errorf("rclone parameter %s is not valid", key)
		}
		args = append(args, key, val)
	}
	cmd := exec.Command("rclone", args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("rclone config create: %s", msg)
	}
	return nil
}
