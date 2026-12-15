//go:build linux

package vault

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/xgbackup/xgbackup/internal/config"
	"github.com/xgbackup/xgbackup/internal/monitor"
)

func noteMonitorUpload(cfg config.Config) {
	if !cfg.UI.MonitorUpload {
		return
	}
	if _, _, _, err := prepareMonitor(cfg); err != nil {
		recordMonitor(err.Error(), 0)
		fmt.Printf("monitor upload not started: %s\n", err)
		return
	}
	if err := run("systemctl", "start", "--no-block", "xgbackup-monitor-upload.service"); err != nil {
		recordMonitor(err.Error(), 0)
		fmt.Printf("monitor upload not started: %s\n", err)
		return
	}
	fmt.Println("monitor upload started")
}

// MonitorUpload is `xgbackup monitor upload`. It waits, posts, and retries.
func MonitorUpload() error {
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	url, auth, name, err := prepareMonitor(cfg)
	if err != nil {
		recordMonitor(err.Error(), 0)
		return err
	}
	res := monitor.Runner{
		URL:        url,
		ResultPath: config.MonitorResultPath,
		Client:     monitor.NewClient(),
		Build: func() ([]byte, error) {
			return buildUploadBody(cfg, auth, name, time.Now())
		},
	}.Run()
	if !res.OK {
		if res.Error == "" {
			return fmt.Errorf("monitor upload failed")
		}
		return fmt.Errorf("%s", res.Error)
	}
	return nil
}

func prepareMonitor(cfg config.Config) (string, monitor.Auth, string, error) {
	if !cfg.UI.MonitorUpload {
		return "", monitor.Auth{}, "", fmt.Errorf("monitor upload is disabled")
	}
	tags, err := config.LoadMonitors()
	if err != nil {
		return "", monitor.Auth{}, "", err
	}
	url := strings.TrimSpace(tags[cfg.UI.MonitorTag])
	if url == "" {
		return "", monitor.Auth{}, "", fmt.Errorf("monitor url is missing")
	}
	auth, err := monitor.LoadAuth(config.MonitorAuthPath)
	if err != nil {
		return "", monitor.Auth{}, "", err
	}
	name := strings.TrimSpace(auth.Name)
	if name == "" {
		host, herr := os.Hostname()
		if herr != nil || strings.TrimSpace(host) == "" {
			return "", auth, "", fmt.Errorf("monitor account, name, or password is missing")
		}
		name = strings.TrimSpace(host)
	}
	if strings.TrimSpace(auth.Account) == "" || auth.Password == "" {
		return "", auth, "", fmt.Errorf("monitor account, name, or password is missing")
	}
	return url, auth, name, nil
}

func buildUploadBody(cfg config.Config, auth monitor.Auth, name string, when time.Time) ([]byte, error) {
	st, err := BuildStatus(cfg)
	if err != nil {
		return nil, err
	}
	missing := false
	var disks []monitor.Disk
	if st.DiskStatus == "good" || st.DiskStatus == "OK" || st.DiskStatus == "" {
		text, showErr := output("btrfs", "filesystem", "show", cfg.Pool)
		if showErr == nil {
			disks, missing = monitor.ParsePoolShow(text)
		}
	}
	clients := make([]monitor.ClientBackup, 0, len(st.Clients))
	for _, client := range st.Clients {
		clients = append(clients, monitor.ClientBackup{
			Name:  client.Name,
			OK:    client.LastSnapshotOK,
			Error: client.LastError,
		})
	}
	return monitor.BuildBody(monitor.Input{
		When:           when,
		Account:        auth.Account,
		Name:           name,
		Password:       auth.Password,
		DiskStatus:     st.DiskStatus,
		DiskUsage:      st.DiskUsedPercent,
		LatestSnapshot: st.LatestSnapshot,
		MissingDisk:    missing,
		Disks:          disks,
		Clients:        clients,
	})
}

// MonitorCheck uploads the last snapshot details once and classifies the result.
func MonitorCheck() (string, error) {
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return "", err
	}
	tags, err := config.LoadMonitors()
	if err != nil {
		return "", err
	}
	url := strings.TrimSpace(tags[cfg.UI.MonitorTag])
	if url == "" {
		return "some other issue", fmt.Errorf("monitor url is missing")
	}
	auth, err := monitor.LoadAuth(config.MonitorAuthPath)
	if err != nil {
		return "some other issue", err
	}
	if auth.Password == "" || strings.TrimSpace(auth.Account) == "" {
		return "password failure", fmt.Errorf("monitor password is missing")
	}
	name := strings.TrimSpace(auth.Name)
	if name == "" {
		name, _ = os.Hostname()
	}
	body, err := buildUploadBody(cfg, auth, name, time.Now())
	if err != nil {
		return "some other issue", err
	}
	err = monitor.PostOnce(url, body)
	if err == nil {
		record := monitor.Result{Time: time.Now().UTC().Format(time.RFC3339), OK: true, Attempts: 1}
		_ = monitor.SaveResult(config.MonitorResultPath, record)
		return "connection ok", nil
	}
	switch monitor.Classify(err) {
	case monitor.FailConnection:
		recordMonitor("connection failure: "+err.Error(), 1)
		return "connection failure", err
	case monitor.FailPassword:
		recordMonitor("password failure: "+err.Error(), 1)
		return "password failure", err
	default:
		recordMonitor("some other issue: "+err.Error(), 1)
		return "some other issue", err
	}
}

func recordMonitor(msg string, attempts int) {
	_ = monitor.SaveResult(config.MonitorResultPath, monitor.Result{
		Time:     time.Now().UTC().Format(time.RFC3339),
		OK:       false,
		Error:    msg,
		Attempts: attempts,
	})
}
