//go:build linux

package vault

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"

	"github.com/xgbackup/xgbackup/internal/config"
)

func menuCopy(cfg config.Config) error {
	choice, err := whiptail("Copy a vault", "Where are the current files?", []string{
		"local", "Local disk",
		"remote", "Remote vault",
	})
	if err != nil || choice == "" {
		return err
	}
	body := copyBody{Port: 22}
	switch choice {
	case "local":
		from, err := whiptailInput("Pool path, the directory that contains clients/")
		if err != nil || from == "" {
			return err
		}
		body.From = from
	case "remote":
		host, err := whiptailInput("Remote vault address")
		if err != nil || host == "" {
			return err
		}
		user, err := whiptailInput("SSH user that can read the pool")
		if err != nil || user == "" {
			return err
		}
		key, err := whiptailInput("Private key file on this vault")
		if err != nil || key == "" {
			return err
		}
		pool, err := whiptailInput("Pool path on the remote vault")
		if err != nil || pool == "" {
			return err
		}
		body.Host = host
		body.User = user
		body.Key = key
		body.RemotePool = pool
	default:
		return nil
	}
	preview, err := postCopyPreview(body)
	if err != nil {
		return err
	}
	if preview.NeedAccept {
		ok, err := whiptailYes("Host key fingerprint:\n\n" + preview.HostKey + "\n\nAccept this host key?")
		if err != nil || !ok {
			return err
		}
		body.AcceptHost = true
		preview, err = postCopyPreview(body)
		if err != nil {
			return err
		}
	}
	if len(preview.Clients) == 0 {
		return fmt.Errorf("no clients in that pool")
	}
	ok, err := whiptailYes("Replace live drops for:\n\n" + strings.Join(preview.Clients, "\n") + "\n\nSnapshots are not copied.")
	if err != nil || !ok {
		return err
	}
	body.Yes = true
	text, err := postCopy(body)
	if err != nil {
		return err
	}
	whiptailMsg("Copy", text)
	_ = cfg
	return nil
}

func postCopyPreview(body copyBody) (CopyPreview, error) {
	var preview CopyPreview
	if err := queryJSONLong("POST", "/copy/preview", body, &preview); err != nil {
		return CopyPreview{}, err
	}
	return preview, nil
}

func postCopy(body copyBody) (string, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, "http://xgbackup/copy", bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	resp, err := copyClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("cannot reach the vault query service")
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = resp.Status
		}
		return "", fmt.Errorf("%s", msg)
	}
	return strings.TrimSpace(string(out)), nil
}

func queryJSONLong(method, path string, body any, dest any) error {
	var r io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, "http://xgbackup"+path, r)
	if err != nil {
		return err
	}
	resp, err := copyClient().Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach the vault query service")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(data))
		if msg == "" {
			msg = resp.Status
		}
		return fmt.Errorf("%s", msg)
	}
	if dest == nil {
		return nil
	}
	return json.Unmarshal(data, dest)
}

func copyClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", querySock)
		},
	}}
}

func whiptailYes(prompt string) (bool, error) {
	cmd := exec.Command("whiptail", "--title", "XG Backup", "--yesno", prompt, "18", "76")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return false, nil
	}
	return true, nil
}
