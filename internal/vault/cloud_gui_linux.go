//go:build linux

package vault

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const rcloneGUIFile = "/run/xgbackup/rclone-gui.json"

type rcloneGUIAuth struct {
	User string `json:"user"`
	Pass string `json:"pass"`
	Pid  int    `json:"pid"`
}

// StartRcloneGUI runs rclone's own web GUI on localhost for a setup user.
// The vault web UI proxies it. It is not a second open port.
func StartRcloneGUI() error {
	if err := requireRoot(); err != nil {
		return err
	}
	if _, err := exec.LookPath("rclone"); err != nil {
		return fmt.Errorf("rclone is not installed")
	}
	if err := ensureRcloneConfig(); err != nil {
		return err
	}
	if auth, err := readRcloneGUI(); err == nil && processAlive(auth.Pid) {
		return nil
	}
	pass, err := randomHex(16)
	if err != nil {
		return err
	}
	if err := os.MkdirAll("/run/xgbackup", 0o755); err != nil {
		return err
	}
	cmd := exec.Command("rclone", "rcd",
		"--rc-web-gui",
		"--rc-web-gui-no-open-browser",
		"--rc-addr", rcloneGUIAddr,
		"--rc-user", "xgbackup",
		"--rc-pass", pass,
	)
	cmd.Env = append(os.Environ(), "RCLONE_CONFIG="+rcloneConfigPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	auth := rcloneGUIAuth{User: "xgbackup", Pass: pass, Pid: cmd.Process.Pid}
	data, err := json.Marshal(auth)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(rcloneGUIFile, data, 0o600)
}

func ensureRcloneConfig() error {
	if err := os.MkdirAll(filepath.Dir(rcloneConfigPath), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(rcloneConfigPath); err == nil {
		return os.Chmod(rcloneConfigPath, 0o600)
	}
	return os.WriteFile(rcloneConfigPath, []byte{}, 0o600)
}

func readRcloneGUI() (rcloneGUIAuth, error) {
	data, err := os.ReadFile(rcloneGUIFile)
	if err != nil {
		return rcloneGUIAuth{}, err
	}
	var auth rcloneGUIAuth
	if err := json.Unmarshal(data, &auth); err != nil {
		return rcloneGUIAuth{}, err
	}
	return auth, nil
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// RcloneGUIProxy forwards /cloud/rclone/ to the localhost rclone GUI.
func RcloneGUIProxy() http.Handler {
	target, err := url.Parse("http://" + rcloneGUIAddr)
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, err.Error(), http.StatusBadGateway)
		})
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Director = func(req *http.Request) {
		req.URL.Scheme = target.Scheme
		req.URL.Host = target.Host
		req.Host = target.Host
		req.URL.Path = strings.TrimPrefix(req.URL.Path, "/cloud/rclone")
		if req.URL.Path == "" {
			req.URL.Path = "/"
		}
		if auth, err := readRcloneGUI(); err == nil {
			req.SetBasicAuth(auth.User, auth.Pass)
		}
	}
	proxy.ModifyResponse = injectRcloneBase
	return proxy
}

func injectRcloneBase(resp *http.Response) error {
	if resp.Body == nil || !strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
		return nil
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return err
	}
	html := string(body)
	if !strings.Contains(html, "<base ") {
		html = strings.Replace(html, "<head>", `<head><base href="/cloud/rclone/">`, 1)
	}
	resp.Body = io.NopCloser(strings.NewReader(html))
	resp.ContentLength = int64(len(html))
	resp.Header.Del("Content-Length")
	return nil
}
