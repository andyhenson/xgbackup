//go:build linux

package vault

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/xgbackup/xgbackup/internal/config"
	"github.com/xgbackup/xgbackup/internal/i18n"
	"github.com/xgbackup/xgbackup/internal/monitor"
)

const pageCSS = `
body { font-family: sans-serif; background: #f2f2f2; color: #222; margin: 0; }
h1.brand { text-align: center; color: #1a4f8b; font-weight: 600; letter-spacing: 0.02em; }
.wrap { max-width: 920px; margin: 0 auto 2em; background: #fff; border: 1px solid #ccc; padding: 1.2em 1.4em 1.6em; }
h2.menu { text-align: center; letter-spacing: 0.04em; }
.status { background: #f3f3f3; border: 1px solid #e2e2e2; padding: 0.8em 1em; margin: 0 0 1em; }
.app { display: flex; align-items: flex-start; gap: 1em; padding: 1em; }
nav.side { width: 230px; flex: 0 0 230px; background: #fff; border: 1px solid #ccc; padding: 0.6em 0.8em 1em; }
nav.side a { display: block; margin: 0.25em 0; color: #1a4f8b; text-decoration: none; }
nav.side a.top { margin-top: 0.8em; font-weight: 600; color: #111; }
nav.side a.sub { margin-left: 0.7em; font-size: 0.92em; }
label.testing { color: #fff; }
label.testing.on { color: #222; }
.grid { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
.grid a { display: block; background: #e8e8e8; border: 1px solid #ccc; padding: 0.75em; text-align: center; text-decoration: none; color: #111; }
.grid a:hover { background: #dedede; }
.lang { text-align: center; margin-top: 1.2em; }
.login { text-align: center; padding: 1em 1em 0.4em; }
.login input[type=password] { border: 1px solid #333; padding: 0.45em 0.6em; font-size: 1em; }
.login button, button { padding: 0.4em 0.8em; }
label.choice { display: block; margin: 0.25em 0; }
.back, .foot { text-align: center; margin-top: 1.2em; }
.back a, .foot a { display: inline-block; font-size: 0.85em; padding: 0.2em 0.7em; background: #e8e8e8; border: 1px solid #ccc; text-decoration: none; color: #111; }
.zone { background: #f3f3f3; border: 1px solid #e2e2e2; padding: 0.8em 1em; margin: 1em 0 0; }
pre.key { background: #f6f6f6; border: 1px solid #ddd; padding: 0.6em; overflow: auto; }
table.list { border-collapse: collapse; width: 100%; margin: 0.6em 0 1em; }
table.list th, table.list td { border: 1px solid #ddd; padding: 0.35em 0.5em; text-align: left; }
tr.grey { color: #888; }
.box { background: #f3f3f3; border: 1px solid #e2e2e2; padding: 0.8em 1em; margin: 1em 0; }
button:disabled, button[disabled] { color: #888; }
`

func (s *webServer) href(r *http.Request, path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return "/" + i18n.From(r.Context()) + path
}

func (s *webServer) tr(r *http.Request, key string) string {
	return i18n.T(i18n.From(r.Context()), key)
}

func (s *webServer) shell(w http.ResponseWriter, r *http.Request, title, body string, langMenu bool) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	lang := i18n.From(r.Context())
	var b strings.Builder
	fmt.Fprintf(&b, "<!doctype html><html lang=\"%s\"><head><meta charset=\"utf-8\"><title>%s</title><style>%s</style></head><body>", html.EscapeString(lang), html.EscapeString(title), pageCSS)
	b.WriteString(body)
	if langMenu {
		b.WriteString(`<p class="lang"><select onchange="var p=location.pathname.replace(/^\/(en|fr)/,''); if(p===''){p='/';} location.pathname='/'+this.value+p;">`)
		for _, choice := range i18n.Choices {
			sel := ""
			if choice.Code == lang {
				sel = " selected"
			}
			fmt.Fprintf(&b, `<option value="%s"%s>%s</option>`, choice.Code, sel, html.EscapeString(choice.Label))
		}
		b.WriteString(`</select></p>`)
	}
	b.WriteString("</body></html>")
	_, _ = w.Write([]byte(b.String()))
}

func (s *webServer) page(w http.ResponseWriter, r *http.Request, title, body string) {
	frame := `<div class="app">` + s.nav(r) + `<div class="wrap"><h1 class="brand">` + html.EscapeString(s.tr(r, "title.vault")) + `</h1>` + body + `</div></div>`
	s.shell(w, r, title, frame, false)
}

func (s *webServer) nav(r *http.Request) string {
	type item struct{ key, path, class string }
	system := []item{
		{"btn.network", "/network", "sub"},
		{"btn.filters", "/filters", "sub"},
		{"nav.timezone", "/timezone", "sub"},
		{"btn.disks", "/disks", "sub"},
		{"nav.security", "/security", "sub"},
		{"btn.password", "/password", "sub"},
		{"nav.reboot", "/reboot", "sub"},
		{"nav.poweroff", "/poweroff", "sub"},
	}
	main := []item{
		{"btn.accounts", "/accounts", "top"},
		{"btn.cloud", "/cloud", "top"},
		{"btn.monitor", "/monitor", "top"},
		{"btn.upgrade", "/upgrade", "top"},
		{"btn.copy", "/copy", "top"},
		{"btn.view", "/browse", "top"},
	}
	var b strings.Builder
	b.WriteString(`<nav class="side">`)
	fmt.Fprintf(&b, `<a class="top" href="%s">%s</a>`, html.EscapeString(s.href(r, "/")), html.EscapeString(s.tr(r, "nav.system")))
	for _, item := range system {
		fmt.Fprintf(&b, `<a class="%s" href="%s">%s</a>`, item.class, html.EscapeString(s.href(r, item.path)), html.EscapeString(s.tr(r, item.key)))
	}
	for _, item := range main {
		fmt.Fprintf(&b, `<a class="%s" href="%s">%s</a>`, item.class, html.EscapeString(s.href(r, item.path)), html.EscapeString(s.tr(r, item.key)))
	}
	fmt.Fprintf(&b, `<a class="top" href="%s">%s</a></nav>`, html.EscapeString(s.href(r, "/logout")), html.EscapeString(s.tr(r, "btn.logout")))
	return b.String()
}

func (s *webServer) back(r *http.Request, path string) string {
	return `<p class="back"><a href="` + html.EscapeString(s.href(r, path)) + `">` + html.EscapeString(s.tr(r, "nav.back")) + `</a></p>`
}

func (s *webServer) stub(w http.ResponseWriter, r *http.Request, titleKey, bodyKey string) {
	body := `<p>` + html.EscapeString(s.tr(r, bodyKey)) + `</p>` + s.back(r, "/")
	s.page(w, r, s.tr(r, titleKey), body)
}

func (s *webServer) login(w http.ResponseWriter, r *http.Request) {
	msg := ""
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		user, err := s.checkLogin(r.FormValue("user"), r.FormValue("password"), r.FormValue("totp"), r.FormValue("email"))
		if err != nil {
			msg = s.tr(r, "login.bad")
		} else {
			token, err := randomToken()
			if err != nil {
				http.Error(w, "token", http.StatusInternalServerError)
				return
			}
			s.mu.Lock()
			s.sessions[token] = user
			s.mu.Unlock()
			http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: true})
			http.Redirect(w, r, s.href(r, "/"), http.StatusSeeOther)
			return
		}
	}
	note := ""
	if msg != "" {
		note = `<p>` + html.EscapeString(msg) + `</p>`
	}
	body := `<div class="wrap"><div class="login"><h1 class="brand">` + html.EscapeString(s.tr(r, "title.vault")) + `</h1>` +
		`<h2 class="menu">` + html.EscapeString(s.tr(r, "login.title")) + `</h2>` + note + `
<form method="post" action="` + html.EscapeString(s.href(r, "/login")) + `">
<p><label>` + html.EscapeString(s.tr(r, "login.user")) + `:</label> admin</p>
<p><label for="password">` + html.EscapeString(s.tr(r, "login.password")) + `:</label> <input id="password" name="password" type="password"></p>
<p><button type="submit">` + html.EscapeString(s.tr(r, "login.submit")) + `</button></p>
</form></div></div>`
	s.shell(w, r, s.tr(r, "login.title"), body, true)
}

func (s *webServer) home(w http.ResponseWriter, r *http.Request) {
	st, err := BuildStatus(s.cfg)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	_ = WriteStatus(s.cfg)
	snap := st.LatestSnapshot
	if snap == "" {
		snap = s.tr(r, "status.none")
	}
	backup := st.BackupStatus
	disk := st.DiskStatus
	if backup == "good" {
		backup = s.tr(r, "status.good")
	}
	if disk == "good" {
		disk = s.tr(r, "status.good")
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<h2 class="menu">%s</h2>`, html.EscapeString(s.tr(r, "menu.main")))
	fmt.Fprintf(&b, `<div class="status"><div>%s: %s</div><div>%s: %s</div><div>%s: %s</div><div>%s: %s</div><div>%s: %d%% %s</div></div>`,
		html.EscapeString(s.tr(r, "status.version")), html.EscapeString(st.Version),
		html.EscapeString(s.tr(r, "status.snap")), html.EscapeString(snap),
		html.EscapeString(s.tr(r, "status.backup")), html.EscapeString(backup),
		html.EscapeString(s.tr(r, "status.disk")), html.EscapeString(disk),
		html.EscapeString(s.tr(r, "status.space")), st.DiskUsedPercent, html.EscapeString(s.tr(r, "status.used")))
	s.page(w, r, s.tr(r, "title.vault"), b.String())
}

func (s *webServer) filters(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		s.filtersSave(w, r)
		return
	}
	webMode := s.cfg.UI.WebFilter
	if webMode == "" {
		webMode = s.web.AllowMode
	}
	if webMode == "" {
		webMode = "any"
	}
	smbMode := s.cfg.UI.SMBFilter
	if smbMode == "" {
		smbMode = s.cfg.SMBAllowMode
	}
	if smbMode == "" {
		smbMode = "any"
	}
	body := `<h2>` + html.EscapeString(s.tr(r, "btn.filters")) + `</h2>` +
		s.filterForm(r, "web", s.tr(r, "filter.web"), webMode, strings.Join(s.web.AllowCIDR, "\n")) +
		s.filterForm(r, "smb", s.tr(r, "filter.smb"), smbMode, strings.Join(s.cfg.SMBAllow, "\n")) +
		s.back(r, "/")
	s.page(w, r, s.tr(r, "btn.filters"), body)
}

func (s *webServer) filterForm(r *http.Request, kind, title, mode, custom string) string {
	vpn, _ := vpnNets()
	var b strings.Builder
	fmt.Fprintf(&b, `<form method="post" action="%s"><h3>%s</h3><input type="hidden" name="kind" value="%s">`, html.EscapeString(s.href(r, "/filters")), html.EscapeString(title), kind)
	for _, item := range []struct{ value, key string }{
		{"disable", "mode.disable"},
		{"localhost", "mode.local"},
		{"localhost_vpn", "mode.localvpn"},
		{"lan_vpn", "mode.lanvpn"},
		{"any", "mode.any"},
		{"custom", "mode.custom"},
	} {
		sel := ""
		if mode == item.value {
			sel = " checked"
		}
		label := s.tr(r, item.key)
		if len(vpn) == 0 && (item.value == "localhost_vpn" || item.value == "lan_vpn") {
			label += " (" + s.tr(r, "filter.vpnmiss") + ")"
		}
		fmt.Fprintf(&b, `<label class="choice"><input type="radio" name="mode" value="%s"%s> %s</label>`, item.value, sel, html.EscapeString(label))
	}
	fmt.Fprintf(&b, `<p>%s<br><textarea name="custom" rows="4" cols="40">%s</textarea></p>`, html.EscapeString(s.tr(r, "filter.custom")), html.EscapeString(custom))
	fmt.Fprintf(&b, `<p><button type="submit">%s</button></p></form>`, html.EscapeString(s.tr(r, "filter.save")))
	return b.String()
}

func (s *webServer) filtersSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	mode := r.FormValue("mode")
	custom := strings.FieldsFunc(r.FormValue("custom"), func(c rune) bool {
		return c == '\n' || c == '\r' || c == ','
	})
	cidrs, err := filterNets(mode, custom)
	if err != nil {
		s.page(w, r, s.tr(r, "btn.filters"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/filters"))
		return
	}
	host := clientHost(r.RemoteAddr)
	if r.FormValue("kind") == "web" && r.FormValue("confirm") != "yes" {
		blocked := mode == "disable" || (mode != "any" && !ipAllowed(cidrs, host))
		if blocked {
			body := `<p>` + html.EscapeString(s.tr(r, "filter.confirm")) + `</p><form method="post" action="` + html.EscapeString(s.href(r, "/filters")) + `">`
			body += `<input type="hidden" name="kind" value="web"><input type="hidden" name="mode" value="` + html.EscapeString(mode) + `">`
			body += `<input type="hidden" name="custom" value="` + html.EscapeString(r.FormValue("custom")) + `">`
			body += `<input type="hidden" name="confirm" value="yes"><button type="submit">` + html.EscapeString(s.tr(r, "filter.save")) + `</button></form>`
			body += s.back(r, "/filters")
			s.page(w, r, s.tr(r, "btn.filters"), body)
			return
		}
	}
	if r.FormValue("kind") == "smb" {
		err = s.saveSMBFilter(mode, cidrs)
	} else {
		err = s.saveWebFilter(mode, cidrs)
	}
	if err != nil {
		s.page(w, r, s.tr(r, "btn.filters"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/filters"))
		return
	}
	http.Redirect(w, r, s.href(r, "/filters"), http.StatusSeeOther)
}

func (s *webServer) snapshots(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		mode := r.FormValue("mode")
		when := r.FormValue("time")
		if err := applySnapshotSchedule(mode, when); err != nil {
			s.page(w, r, s.tr(r, "btn.snapshots"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/snapshots"))
			return
		}
		if err := s.saveUI(func(cfg *config.Config) {
			cfg.UI.SnapshotMode = mode
			cfg.UI.SnapshotTime = when
		}); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, s.href(r, "/snapshots"), http.StatusSeeOther)
		return
	}
	mode := s.cfg.UI.SnapshotMode
	when := s.cfg.UI.SnapshotTime
	if mode == "" {
		mode = "nightly"
	}
	if when == "" {
		when = "06:00"
	}
	s.page(w, r, s.tr(r, "btn.snapshots"), s.modeForm(r, "/snapshots", mode, []struct{ value, key string }{
		{"off", "snap.disable"},
		{"nightly", "snap.nightly"},
		{"hourly", "snap.hourly"},
	}, when, s.tr(r, "snap.time"), "")+s.zoneBox(r)+s.back(r, "/"))
}

func (s *webServer) upgrade(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		mode := r.FormValue("mode")
		when := r.FormValue("time")
		day := r.FormValue("day")
		if day == "" {
			day = "Sun"
		}
		if err := SetTestingRepo(r.FormValue("testing") == "yes"); err != nil {
			s.page(w, r, s.tr(r, "btn.upgrade"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/upgrade"))
			return
		}
		if r.FormValue("action") == "now" {
			if err := UpgradeNow(); err != nil {
				s.page(w, r, s.tr(r, "btn.upgrade"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/upgrade"))
				return
			}
		}
		if err := applyUpgradeSchedule(mode, when, day); err != nil {
			s.page(w, r, s.tr(r, "btn.upgrade"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/upgrade"))
			return
		}
		if err := s.saveUI(func(cfg *config.Config) {
			cfg.UI.UpgradeMode = mode
			cfg.UI.UpgradeTime = when
			cfg.UI.UpgradeDay = day
		}); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, s.href(r, "/upgrade"), http.StatusSeeOther)
		return
	}
	mode := s.cfg.UI.UpgradeMode
	when := s.cfg.UI.UpgradeTime
	day := s.cfg.UI.UpgradeDay
	if mode == "" {
		mode = "nightly"
	}
	if when == "" {
		when = "18:00"
	}
	if day == "" {
		day = "Sun"
	}
	extra := `<p>` + html.EscapeString(s.tr(r, "up.day")) + ` <select name="day">`
	for _, name := range []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"} {
		sel := ""
		if name == day {
			sel = " selected"
		}
		extra += `<option value="` + name + `"` + sel + `>` + name + `</option>`
	}
	testClass := "testing"
	testChecked := ""
	if s.cfg.UI.TestingRepo {
		testClass = "testing on"
		testChecked = " checked"
	}
	extra += `</select></p><p>` + html.EscapeString(when) + ` - ` + html.EscapeString(windowEnd(when)) + `</p>`
	extra += `<p><label class="` + testClass + `"><input type="checkbox" name="testing" value="yes"` + testChecked + ` onchange="this.parentNode.className=this.checked?'testing on':'testing'"> Use testing repository</label></p>`
	extra += `<p><button type="submit" name="action" value="now">Upgrade now</button></p>`
	s.page(w, r, s.tr(r, "btn.upgrade"), s.modeForm(r, "/upgrade", mode, []struct{ value, key string }{
		{"off", "up.disable"},
		{"nightly", "up.nightly"},
		{"weekly", "up.weekly"},
	}, when, s.tr(r, "up.time"), extra)+s.zoneBox(r)+s.back(r, "/"))
}

func (s *webServer) modeForm(r *http.Request, action, mode string, choices []struct{ value, key string }, when, timeLabel, extra string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<form method="post" action="%s">`, html.EscapeString(s.href(r, action)))
	for _, item := range choices {
		sel := ""
		if mode == item.value {
			sel = " checked"
		}
		fmt.Fprintf(&b, `<label class="choice"><input type="radio" name="mode" value="%s"%s> %s</label>`, item.value, sel, html.EscapeString(s.tr(r, item.key)))
	}
	fmt.Fprintf(&b, `<p>%s <input name="time" value="%s" size="6"></p>`, html.EscapeString(timeLabel), html.EscapeString(when))
	b.WriteString(extra)
	fmt.Fprintf(&b, `<p><button type="submit">%s</button></p></form>`, html.EscapeString(s.tr(r, "filter.save")))
	return b.String()
}

func (s *webServer) timezone(w http.ResponseWriter, r *http.Request) {
	back := r.URL.Query().Get("from")
	if back != "/" && back != "/snapshots" && back != "/upgrade" {
		back = "/"
	}
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		var err error
		switch r.FormValue("action") {
		case "zone":
			err = setZone(strings.TrimSpace(r.FormValue("zone")))
		case "ntp", "sync":
			enabled := r.FormValue("ntp_on") == "yes"
			server := strings.TrimSpace(r.FormValue("ntp"))
			if server == "" {
				server = "pool.ntp.org"
			}
			_ = s.saveUI(func(cfg *config.Config) { cfg.UI.NTPEnabled = enabled })
			if !enabled {
				err = run("timedatectl", "set-ntp", "false")
			} else {
				err = saveNTP(server)
				if err == nil && r.FormValue("action") == "sync" {
					err = run("systemctl", "restart", "systemd-timesyncd")
				}
			}
		default:
			err = fmt.Errorf("unknown action")
		}
		if err != nil {
			s.page(w, r, s.tr(r, "nav.timezone"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, back))
			return
		}
		http.Redirect(w, r, s.href(r, "/timezone")+"?from="+back, http.StatusSeeOther)
		return
	}
	zone, err := currentZone()
	if err != nil {
		zone = "UTC"
	}
	zones, _ := listZones()
	var zoneBox strings.Builder
	zoneBox.WriteString(`<select name="zone">`)
	found := false
	for _, name := range zones {
		sel := ""
		if name == zone {
			sel = " selected"
			found = true
		}
		fmt.Fprintf(&zoneBox, `<option value="%s"%s>%s</option>`, html.EscapeString(name), sel, html.EscapeString(name))
	}
	if !found && zone != "" {
		fmt.Fprintf(&zoneBox, `<option value="%s" selected>%s</option>`, html.EscapeString(zone), html.EscapeString(zone))
	}
	zoneBox.WriteString(`</select>`)
	server := ntpServer()
	if server == "" {
		server = "pool.ntp.org"
	}
	ntpOn := ""
	if s.cfg.UI.NTPEnabled || ntpServer() != "" {
		ntpOn = " checked"
	}
	body := s.clockBlock(r) + `<form method="post" action="` + html.EscapeString(s.href(r, "/timezone")) + `?from=` + html.EscapeString(back) + `">
<p>` + html.EscapeString(s.tr(r, "tz.current")) + ` ` + zoneBox.String() + `</p>
<input type="hidden" name="action" value="zone">
<p><button type="submit">` + html.EscapeString(s.tr(r, "tz.set")) + `</button></p></form>
<form method="post" action="` + html.EscapeString(s.href(r, "/timezone")) + `?from=` + html.EscapeString(back) + `">
<p><label class="choice"><input type="checkbox" name="ntp_on" value="yes"` + ntpOn + `> Enable</label></p>
<p>` + html.EscapeString(s.tr(r, "ntp.server")) + ` <input name="ntp" value="` + html.EscapeString(server) + `" size="32"></p>
<p><button type="submit" name="action" value="ntp">` + html.EscapeString(s.tr(r, "ntp.save")) + `</button>
<button type="submit" name="action" value="sync">` + html.EscapeString(s.tr(r, "ntp.sync")) + `</button></p></form>` + s.back(r, back)
	s.page(w, r, s.tr(r, "nav.timezone"), body)
}

func (s *webServer) clockJSON(w http.ResponseWriter, r *http.Request) {
	zone, text := clockNow()
	w.Header().Set("Content-Type", "application/json")
	body, err := json.Marshal(struct {
		Unix int64  `json:"unix"`
		Zone string `json:"zone"`
		Text string `json:"text"`
	}{Unix: time.Now().Unix(), Zone: zone, Text: text})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(body)
}

func clockNow() (zone, text string) {
	zone, err := currentZone()
	if err != nil || zone == "" {
		zone = "UTC"
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	return zone, time.Now().In(loc).Format("2006-01-02 15:04:05")
}

func (s *webServer) clockBlock(r *http.Request) string {
	zone, text := clockNow()
	return fmt.Sprintf(`<p>%s: %s</p><p>%s: <span id="clock" data-unix="%d" data-zone="%s" data-server="%s">%s</span></p>
<script>
(function(){
  var el=document.getElementById("clock");
  var unix=parseInt(el.getAttribute("data-unix"),10);
  var zone=el.getAttribute("data-zone");
  function render(){
    try { el.textContent=new Date(unix*1000).toLocaleString("sv-SE",{timeZone:zone,hour12:false}).replace("T"," "); }
    catch(e) { el.textContent=el.getAttribute("data-server"); }
  }
  setInterval(function(){
    unix++;
    var secs=unix%%60;
    if(secs===0){
      fetch("%s").then(function(r){return r.json()}).then(function(j){
        unix=j.unix; zone=j.zone; el.setAttribute("data-zone", zone); el.setAttribute("data-server", j.text); el.textContent=j.text;
      });
      return;
    }
    render();
  },1000);
})();
</script>`, html.EscapeString(s.tr(r, "tz.current")), html.EscapeString(zone), html.EscapeString(s.tr(r, "time.now")), time.Now().Unix(), html.EscapeString(zone), html.EscapeString(text), html.EscapeString(text), html.EscapeString(s.href(r, "/time")))
}

func (s *webServer) zoneBox(r *http.Request) string {
	return `<div class="zone">` + s.clockBlock(r) + s.zoneButton(r) + `</div>`
}

func (s *webServer) zoneButton(r *http.Request) string {
	from := r.URL.Path
	if from == "" {
		from = "/"
	}
	return `<form method="get" action="` + html.EscapeString(s.href(r, "/timezone")) + `"><input type="hidden" name="from" value="` + html.EscapeString(from) + `"><p><button type="submit">` + html.EscapeString(s.tr(r, "nav.timezone")) + `</button></p></form>`
}

func (s *webServer) password(w http.ResponseWriter, r *http.Request) {
	msg := ""
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		first := r.FormValue("password")
		again := r.FormValue("again")
		switch {
		case first != again:
			msg = s.tr(r, "pass.mismatch")
		case strings.ContainsAny(first, " \t\r\n"):
			msg = s.tr(r, "pass.space")
		case len(first) < 8:
			msg = s.tr(r, "pass.short")
		default:
			if err := SetAdminPassword(first); err != nil {
				msg = err.Error()
			} else {
				msg = s.tr(r, "pass.ok")
			}
		}
	}
	note := ""
	if msg != "" {
		note = `<p>` + html.EscapeString(msg) + `</p>`
	}
	body := `<h2>` + html.EscapeString(s.tr(r, "btn.password")) + `</h2>` + note +
		`<form method="post" action="` + html.EscapeString(s.href(r, "/password")) + `">` +
		`<p><label>` + html.EscapeString(s.tr(r, "pass.new")) + `</label><br><input name="password" type="password"></p>` +
		`<p><label>` + html.EscapeString(s.tr(r, "pass.again")) + `</label><br><input name="again" type="password"></p>` +
		`<p><button type="submit">` + html.EscapeString(s.tr(r, "filter.save")) + `</button></p></form>` +
		s.back(r, "/")
	s.page(w, r, s.tr(r, "btn.password"), body)
}

func (s *webServer) monitor(w http.ResponseWriter, r *http.Request) {
	tags, err := config.LoadMonitors()
	if r.Method == http.MethodPost {
		if err != nil {
			s.page(w, r, s.tr(r, "btn.monitor"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/monitor"))
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		if r.FormValue("action") == "check" {
			msg, err := MonitorCheck()
			text := msg
			if err != nil {
				text = msg + ": " + err.Error()
			}
			s.page(w, r, s.tr(r, "btn.monitor"), `<p>`+html.EscapeString(text)+`</p>`+s.back(r, "/monitor"))
			return
		}
		tag := r.FormValue("tag")
		if _, ok := tags[tag]; !ok {
			s.page(w, r, s.tr(r, "btn.monitor"), `<p>`+html.EscapeString(s.tr(r, "mon.bad"))+`</p>`+s.back(r, "/monitor"))
			return
		}
		upload := r.FormValue("upload") == "yes"
		if err := s.saveUI(func(cfg *config.Config) {
			cfg.UI.MonitorUpload = upload
			cfg.UI.MonitorTag = tag
		}); err != nil {
			s.page(w, r, s.tr(r, "btn.monitor"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/monitor"))
			return
		}
		auth, err := monitor.LoadAuth(config.MonitorAuthPath)
		if err != nil {
			s.page(w, r, s.tr(r, "btn.monitor"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/monitor"))
			return
		}
		password := r.FormValue("password")
		if password == "" {
			password = auth.Password
		}
		if err := monitor.SaveAuth(config.MonitorAuthPath, monitor.Auth{
			Account:  strings.TrimSpace(r.FormValue("account")),
			Name:     strings.TrimSpace(r.FormValue("name")),
			Password: password,
		}); err != nil {
			s.page(w, r, s.tr(r, "btn.monitor"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/monitor"))
			return
		}
		http.Redirect(w, r, s.href(r, "/monitor"), http.StatusSeeOther)
		return
	}
	var b strings.Builder
	b.WriteString(`<h2>` + html.EscapeString(s.tr(r, "btn.monitor")) + `</h2>`)
	b.WriteString(`<p>` + html.EscapeString(s.tr(r, "mon.note")) + `</p>`)
	b.WriteString(s.monitorResultLine(r))
	names := make([]string, 0, len(tags))
	if err == nil {
		for name := range tags {
			names = append(names, name)
		}
		sort.Strings(names)
	}
	if err != nil || len(names) == 0 {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(s.tr(r, "mon.missing")))
		b.WriteString(s.back(r, "/"))
		s.page(w, r, s.tr(r, "btn.monitor"), b.String())
		return
	}
	checked := ""
	if s.cfg.UI.MonitorUpload {
		checked = " checked"
	}
	fmt.Fprintf(&b, `<form method="post" action="%s">`, html.EscapeString(s.href(r, "/monitor")))
	fmt.Fprintf(&b, `<label class="choice"><input type="checkbox" name="upload" value="yes"%s> %s</label>`, checked, html.EscapeString(s.tr(r, "mon.enable")))
	auth, _ := monitor.LoadAuth(config.MonitorAuthPath)
	host, _ := os.Hostname()
	fmt.Fprintf(&b, `<p><label>%s<br><input name="account" value="%s"></label></p>`, html.EscapeString(s.tr(r, "mon.account")), html.EscapeString(auth.Account))
	fmt.Fprintf(&b, `<p><label>%s<br><input name="name" value="%s" placeholder="%s"></label></p>`, html.EscapeString(s.tr(r, "mon.machine")), html.EscapeString(auth.Name), html.EscapeString(host))
	fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(s.tr(r, "mon.namehint")))
	fmt.Fprintf(&b, `<p><label>%s<br><input name="password" type="password" autocomplete="new-password"></label></p>`, html.EscapeString(s.tr(r, "mon.password")))
	if auth.Password != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(s.tr(r, "mon.keep")))
	}
	fmt.Fprintf(&b, `<p>%s <select name="tag">`, html.EscapeString(s.tr(r, "mon.device")))
	for _, name := range names {
		sel := ""
		if name == s.cfg.UI.MonitorTag {
			sel = " selected"
		}
		fmt.Fprintf(&b, `<option value="%s"%s>%s</option>`, html.EscapeString(name), sel, html.EscapeString(name))
	}
	fmt.Fprintf(&b, `</select></p><p><button type="submit">%s</button></p></form>`, html.EscapeString(s.tr(r, "filter.save")))
	fmt.Fprintf(&b, `<form method="post" action="%s"><p><button type="submit" name="action" value="check">Check connection</button></p></form>`, html.EscapeString(s.href(r, "/monitor")))
	b.WriteString(s.back(r, "/"))
	s.page(w, r, s.tr(r, "btn.monitor"), b.String())
}

func (s *webServer) monitorResultLine(r *http.Request) string {
	res, err := monitor.LoadResult(config.MonitorResultPath)
	if err != nil || res.Time == "" {
		return ""
	}
	state := res.Error
	if res.OK {
		state = s.tr(r, "mon.ok")
	}
	return `<p>` + html.EscapeString(s.tr(r, "mon.last")+" "+res.Time+" "+state) + `</p>`
}
