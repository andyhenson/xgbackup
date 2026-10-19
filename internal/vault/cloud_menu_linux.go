//go:build linux

package vault

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

func menuCloud() error {
	for {
		choice, err := whiptail("Cloud sources", "Choose", []string{
			"list", "List sources",
			"git", "Add a git mirror",
			"rclone", "Add an rclone backup",
			"run", "Run now",
			"daily", "Daily time",
			"back", "Back",
		})
		if err != nil || choice == "" || choice == "back" {
			return nil
		}
		if err := menuCloudAct(choice); err != nil {
			return err
		}
	}
}

func menuCloudAct(choice string) error {
	switch choice {
	case "list":
		text, err := cloudQueryText()
		if err != nil {
			return err
		}
		whiptailMsg("Cloud sources", text)
		return nil
	case "git":
		return menuCloudGit()
	case "rclone":
		return menuCloudRclone()
	case "run":
		name, err := whiptailInputDefault("Source name. Leave empty to pull every source.", "")
		if err != nil {
			return err
		}
		if err := queryJSONLong(http.MethodPost, "/cloud", cloudBody{Action: "run", Name: strings.TrimSpace(name)}, nil); err != nil {
			return err
		}
		whiptailMsg("Cloud sources", "Pull finished.")
		return nil
	case "daily":
		daily, err := whiptailInputDefault("Daily time, HH:MM, or off. The snapshot stays at midnight.", defaultCloudDaily)
		if err != nil || strings.TrimSpace(daily) == "" {
			return err
		}
		if err := queryJSON(http.MethodPost, "/cloud", cloudBody{Action: "schedule", Daily: strings.TrimSpace(daily)}, nil); err != nil {
			return err
		}
		whiptailMsg("Cloud sources", "Daily pull is "+strings.TrimSpace(daily)+".")
		return nil
	default:
		return nil
	}
}

func menuCloudGit() error {
	name, err := whiptailInput("Short name, for example xgbackup")
	if err != nil || name == "" {
		return err
	}
	raw, err := whiptailInput("Git URL, for example https://github.com/andyhenson/xgbackup.git")
	if err != nil || raw == "" {
		return err
	}
	key, err := whiptailInputDefault("SSH key under /etc/xgbackup. Leave empty for a public URL.", "")
	if err != nil {
		return err
	}
	body := cloudBody{Action: "add", Source: CloudSource{Name: name, Kind: "git", URL: raw, Key: key}}
	if err := queryJSON(http.MethodPost, "/cloud", body, nil); err != nil {
		return err
	}
	whiptailMsg("Cloud sources", "Saved "+name+". It lands in the xgb-cloud drop at the daily time.")
	return nil
}

func menuCloudRclone() error {
	name, err := whiptailInput("Short name, for example docs")
	if err != nil || name == "" {
		return err
	}
	device, err := whiptailInput("rclone device name, for example onedrive or s3")
	if err != nil || device == "" {
		return err
	}
	path, err := whiptailInputDefault("Path on that device. Leave empty for the whole device.", "")
	if err != nil {
		return err
	}
	body := cloudBody{Action: "add", Source: CloudSource{Name: name, Kind: "rclone", Device: device, Path: path}}
	if err := queryJSON(http.MethodPost, "/cloud", body, nil); err != nil {
		return err
	}
	whiptailMsg("Cloud sources", "Saved "+name+". Create the device in the web UI with Set up rclone if it is not configured yet.")
	return nil
}

func cloudQueryText() (string, error) {
	req, err := http.NewRequest(http.MethodGet, "http://xgbackup/cloud", nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", querySock)
		},
	}}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("cannot reach the vault query service")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s", strings.TrimSpace(string(data)))
	}
	return string(data), nil
}
