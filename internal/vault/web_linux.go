//go:build linux

package vault

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/xgbackup/xgbackup/internal/access"
	"github.com/xgbackup/xgbackup/internal/config"
	"github.com/xgbackup/xgbackup/internal/i18n"
	"golang.org/x/crypto/bcrypt"
)

const (
	deviceCookie  = "xgbackup_device"
	sessionCookie = "xgbackup_session"
	devicePath    = "/var/lib/xgbackup/web-devices.json"
	approvePath   = "/var/lib/xgbackup/web-approve.json"
)

type webServer struct {
	cfg      config.Config
	web      config.WebConfig
	mu       sync.Mutex
	sessions map[string]string
	email    map[string]emailCode
}

type emailCode struct {
	Code string
	Exp  time.Time
}

func Web() error {
	if err := requireRoot(); err != nil {
		return err
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	s := &webServer{
		cfg:      cfg,
		web:      cfg.EffectiveWeb(),
		sessions: map[string]string{},
		email:    map[string]emailCode{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.serve)
	cert, key := webCertPaths(s.web)
	if err := ensureWebCert(cert, key); err != nil {
		return err
	}
	fmt.Printf("web listening on https://%s/\n", s.web.Listen)
	server := &http.Server{
		Addr:              s.web.Listen,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	return server.ListenAndServeTLS(cert, key)
}

func ApproveWeb() error {
	if err := requireRoot(); err != nil {
		return err
	}
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return err
	}
	code := hex.EncodeToString(buf)
	body, err := json.Marshal(map[string]any{"code": code, "exp": time.Now().Add(10 * time.Minute).Unix()})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(approvePath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(approvePath, append(body, '\n'), 0o600); err != nil {
		return err
	}
	fmt.Printf("approval code %s\n", code)
	fmt.Println("Enter it on the web UI within 10 minutes. That approves the browser cookie.")
	return nil
}

func (s *webServer) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		http.Redirect(w, r, "/"+i18n.Match(r.Header.Get("Accept-Language"))+"/", http.StatusSeeOther)
		return
	}
	lang, rest, ok := i18n.Split(r.URL.Path)
	if !ok {
		http.Redirect(w, r, "/en"+r.URL.Path, http.StatusSeeOther)
		return
	}
	r = r.WithContext(i18n.With(r.Context(), lang))
	r.URL.Path = rest
	if !s.allowIP(r) {
		http.Error(w, "address not allowed", http.StatusForbidden)
		return
	}
	if rest == "/approve" {
		s.approve(w, r)
		return
	}
	if s.needs("cookie") && !s.deviceOK(r) {
		s.page(w, r, "Approve this browser", `<p>This browser needs a cookie approved from the vault console.</p>
<form method="post" action="`+html.EscapeString(s.href(r, "/approve"))+`"><label>Approval code <input name="code"></label>
<button type="submit">Approve</button></form>`)
		return
	}
	if rest == "/login" {
		s.login(w, r)
		return
	}
	user, ok := s.sessionUser(r)
	if !ok {
		http.Redirect(w, r, s.href(r, "/login"), http.StatusSeeOther)
		return
	}
	switch {
	case rest == "/logout":
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})
		http.Redirect(w, r, s.href(r, "/login"), http.StatusSeeOther)
	case rest == "/" || rest == "":
		s.home(w, r)
	case rest == "/filters":
		s.filters(w, r)
	case rest == "/vpn" || strings.HasPrefix(rest, "/vpn/"):
		s.vpnPage(w, r)
	case rest == "/accounts" || strings.HasPrefix(rest, "/accounts/"):
		s.drops(w, r)
	case rest == "/cloud" || strings.HasPrefix(rest, "/cloud/"):
		if !access.AllowSetup(s.cfg.SetupUsers, user) {
			http.Error(w, "setup permission is required", http.StatusForbidden)
			return
		}
		s.cloudPage(w, r)
	case rest == "/snapshots":
		s.snapshots(w, r)
	case rest == "/browse":
		s.browse(w, r)
	case rest == "/access" || strings.HasPrefix(rest, "/access/"):
		s.accessPage(w, r)
	case rest == "/upgrade":
		s.upgrade(w, r)
	case rest == "/network":
		s.networkPage(w, r)
	case rest == "/password":
		s.password(w, r)
	case rest == "/monitor":
		s.monitor(w, r)
	case rest == "/disks":
		s.disksPage(w, r)
	case rest == "/copy":
		if !access.AllowSetup(s.cfg.SetupUsers, user) {
			http.Error(w, "setup permission is required", http.StatusForbidden)
			return
		}
		s.copyPage(w, r)
	case rest == "/timezone":
		s.timezone(w, r)
	case rest == "/security":
		s.securityPage(w, r)
	case rest == "/reboot":
		s.powerPage(w, r, "reboot")
	case rest == "/poweroff":
		s.powerPage(w, r, "poweroff")
	case rest == "/time":
		s.clockJSON(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *webServer) allowIP(r *http.Request) bool {
	if s.web.AllowMode == "disable" {
		return false
	}
	if s.web.AllowMode == "any" || (s.web.AllowMode == "" && len(s.web.AllowCIDR) == 0) {
		return true
	}
	if len(s.web.AllowCIDR) == 0 {
		return true
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	for _, cidr := range s.web.AllowCIDR {
		if allowsAny(cidr) {
			return true
		}
		prefix, err := netip.ParsePrefix(cidr)
		if err != nil {
			continue
		}
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func (s *webServer) needs(name string) bool {
	for _, item := range s.web.Required {
		if item == name {
			return true
		}
	}
	return false
}

func (s *webServer) deviceOK(r *http.Request) bool {
	c, err := r.Cookie(deviceCookie)
	if err != nil || c.Value == "" {
		return false
	}
	tokens, err := loadStringMap(devicePath)
	if err != nil {
		return false
	}
	_, ok := tokens[c.Value]
	return ok
}

func (s *webServer) approve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	data, err := os.ReadFile(approvePath)
	if err != nil {
		http.Error(w, "no approval is waiting", http.StatusForbidden)
		return
	}
	var pending struct {
		Code string `json:"code"`
		Exp  int64  `json:"exp"`
	}
	if err := json.Unmarshal(data, &pending); err != nil || pending.Code == "" || time.Now().Unix() > pending.Exp || r.FormValue("code") != pending.Code {
		http.Error(w, "approval code was not accepted", http.StatusForbidden)
		return
	}
	token, err := randomToken()
	if err != nil {
		http.Error(w, "token", http.StatusInternalServerError)
		return
	}
	tokens, _ := loadStringMap(devicePath)
	if tokens == nil {
		tokens = map[string]string{}
	}
	tokens[token] = "approved"
	if err := saveStringMap(devicePath, tokens); err != nil {
		http.Error(w, "save", http.StatusInternalServerError)
		return
	}
	_ = os.Remove(approvePath)
	http.SetCookie(w, &http.Cookie{Name: deviceCookie, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: true})
	http.Redirect(w, r, s.href(r, "/login"), http.StatusSeeOther)
}

func checkUnixPassword(user, password string) bool {
	if password == "" || strings.ContainsAny(password, "\x00\n") {
		return false
	}
	// pam_unix's helper takes the user and "nonull", and reads one
	// password from stdin ending in a NUL. Any other invocation sleeps
	// 10 seconds and fails.
	cmd := exec.Command("/usr/sbin/unix_chkpwd", user, "nonull")
	cmd.Stdin = strings.NewReader(password + "\x00")
	return cmd.Run() == nil
}

func (s *webServer) checkLogin(name, password, totp, email string) (string, error) {
	if checkUnixPassword("admin", password) {
		return "admin", nil
	}
	users, err := loadWebUsers()
	if err != nil {
		return "", err
	}
	var match *webUser
	for i := range users {
		if users[i].Name == name {
			match = &users[i]
		}
	}
	if match == nil || bcrypt.CompareHashAndPassword([]byte(match.Password), []byte(password)) != nil {
		return "", fmt.Errorf("user or password was not accepted")
	}
	if !access.AllowSetup(s.cfg.SetupUsers, name) && !s.restoreUser(name) {
		return "", fmt.Errorf("user has no setup or restore permission")
	}
	if s.needs("totp") && !access.VerifyTOTP(match.TOTP, totp, time.Now()) {
		return "", fmt.Errorf("authenticator code was not accepted")
	}
	if s.needs("email") {
		if err := s.checkEmail(match, email); err != nil {
			return "", err
		}
	}
	return name, nil
}

func (s *webServer) restoreUser(name string) bool {
	for _, rule := range s.cfg.Restore {
		if rule.User == name {
			return true
		}
	}
	return false
}

func (s *webServer) checkEmail(user *webUser, code string) error {
	s.mu.Lock()
	pending, ok := s.email[user.Name]
	s.mu.Unlock()
	if code != "" && ok && time.Now().Before(pending.Exp) && code == pending.Code {
		return nil
	}
	if user.Email == "" {
		return fmt.Errorf("user has no email address")
	}
	next, err := randomToken()
	if err != nil {
		return err
	}
	next = next[:6]
	s.mu.Lock()
	s.email[user.Name] = emailCode{Code: next, Exp: time.Now().Add(10 * time.Minute)}
	s.mu.Unlock()
	msg := "To: " + user.Email + "\nSubject: xgbackup code\n\n" + next + "\n"
	cmd := exec.Command("/usr/sbin/sendmail", "-t")
	cmd.Stdin = strings.NewReader(msg)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("could not send email: %w", err)
	}
	return fmt.Errorf("email code sent")
}

func (s *webServer) sessionUser(r *http.Request) (string, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.sessions[c.Value]
	return user, ok
}

func (s *webServer) browse(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	snap := q.Get("snapshot")
	client := q.Get("client")
	rel := q.Get("path")
	names, err := Entries(s.cfg.Pool, snap, client, rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if snap == "" {
		s.snapshotTable(w, r)
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<p><a href="%s">%s</a>`, html.EscapeString(s.href(r, "/browse")), html.EscapeString(s.tr(r, "btn.view")))
	if snap != "" {
		fmt.Fprintf(&b, ` / <a href="%s">%s</a>`, html.EscapeString(s.href(r, "/browse?snapshot="+snap)), html.EscapeString(snap))
	}
	if client != "" {
		fmt.Fprintf(&b, ` / <a href="%s">%s</a>`, html.EscapeString(s.href(r, "/browse?snapshot="+snap+"&client="+client)), html.EscapeString(client))
	}
	b.WriteString(`</p><ul>`)
	if len(names) == 0 {
		fmt.Fprintf(&b, `<li>%s</li>`, html.EscapeString(s.tr(r, "view.empty")))
	}
	for _, name := range names {
		nextPath := rel
		if snap == "" {
			fmt.Fprintf(&b, `<li><a href="%s">%s</a></li>`, html.EscapeString(s.href(r, "/browse?snapshot="+name)), html.EscapeString(name))
			continue
		}
		if client == "" {
			fmt.Fprintf(&b, `<li><a href="%s">%s</a></li>`, html.EscapeString(s.href(r, "/browse?snapshot="+snap+"&client="+name)), html.EscapeString(name))
			continue
		}
		if strings.HasSuffix(name, "/") {
			dir := strings.TrimSuffix(name, "/")
			if nextPath == "" || nextPath == "." {
				nextPath = dir
			} else {
				nextPath = nextPath + "/" + dir
			}
			fmt.Fprintf(&b, `<li><a href="%s">%s</a></li>`, html.EscapeString(s.href(r, "/browse?snapshot="+snap+"&client="+client+"&path="+nextPath)), html.EscapeString(name))
			continue
		}
		fmt.Fprintf(&b, `<li>%s</li>`, html.EscapeString(name))
	}
	b.WriteString(`</ul>`)
	b.WriteString(s.back(r, "/"))
	s.page(w, r, s.tr(r, "btn.view"), b.String())
}

func randomToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func loadStringMap(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	var out map[string]string
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func saveStringMap(path string, values map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}
