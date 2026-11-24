//go:build linux

package vault

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/xgbackup/xgbackup/internal/i18n"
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
	if err := os.WriteFile(rcloneGUIFile, data, 0o600); err != nil {
		return err
	}
	deadline := time.Now().Add(8 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", rcloneGUIAddr, 200*time.Millisecond)
		if err == nil {
			conn.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("rclone web GUI did not start")
		}
		time.Sleep(200 * time.Millisecond)
	}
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
	proxy.FlushInterval = -1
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
	proxy.ModifyResponse = rewriteRclone
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "rclone: "+err.Error(), http.StatusBadGateway)
	}
	return proxy
}

func rcloneBase(r *http.Request) string {
	lang := "en"
	if r != nil {
		lang = i18n.From(r.Context())
	}
	return "/" + lang + "/cloud/rclone/"
}

func rewriteRclone(resp *http.Response) error {
	base := "/en/cloud/rclone/"
	if resp.Request != nil {
		base = rcloneBase(resp.Request)
	}
	if loc := resp.Header.Get("Location"); strings.HasPrefix(loc, "/") {
		resp.Header.Set("Location", strings.TrimRight(base, "/")+loc)
	}
	ctype := resp.Header.Get("Content-Type")
	if resp.Body == nil || (!strings.Contains(ctype, "text/html") && !strings.Contains(ctype, "javascript") && !strings.Contains(ctype, "json") && !strings.Contains(ctype, "text/css")) {
		return nil
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return err
	}
	htmlBody := string(body)
	rooted := strings.TrimRight(base, "/") + "/"
	htmlBody = strings.ReplaceAll(htmlBody, `="/`, `="@@XG@@`)
	htmlBody = strings.ReplaceAll(htmlBody, `='/`, `='@@XG@@`)
	htmlBody = strings.ReplaceAll(htmlBody, `"/`, `"@@XG@@`)
	htmlBody = strings.ReplaceAll(htmlBody, `@@XG@@`, rooted)
	if strings.Contains(ctype, "text/html") && !strings.Contains(htmlBody, "<base ") {
		htmlBody = strings.Replace(htmlBody, "<head>", `<head><base href="`+base+`">`, 1)
	}
	resp.Body = io.NopCloser(strings.NewReader(htmlBody))
	resp.ContentLength = int64(len(htmlBody))
	resp.Header.Del("Content-Length")
	return nil
}
