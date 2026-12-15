//go:build linux

package vault

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/xgbackup/xgbackup/internal/config"
)

func (s *webServer) drops(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil && r.Method == http.MethodPost {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	edit := r.FormValue("edit")
	if edit == "" {
		edit = r.URL.Query().Get("edit")
	}
	if edit != "" {
		s.dropEdit(w, r, edit)
		return
	}
	msg := ""
	if r.Method == http.MethodPost {
		switch r.FormValue("action") {
		case "group-add":
			if err := EnsureGroup(s.cfg.Pool, strings.TrimSpace(r.FormValue("group"))); err != nil {
				msg = err.Error()
			}
		case "group-remove":
			if err := RemoveGroup(s.cfg.Pool, strings.TrimSpace(r.FormValue("group"))); err != nil {
				msg = err.Error()
			}
		case "group-policy":
			pol := config.DefaultPolicy()
			pol.Frequency = r.FormValue("frequency")
			pol.Hourly = atoiDefault(r.FormValue("hourly"), 23)
			pol.Daily = atoiDefault(r.FormValue("daily"), 6)
			pol.Weekly = atoiDefault(r.FormValue("weekly"), 3)
			pol.Monthly = atoiDefault(r.FormValue("monthly"), 11)
			pol.Yearly = atoiDefault(r.FormValue("yearly"), 10)
			if err := SetGroupPolicy(strings.TrimSpace(r.FormValue("group")), pol); err != nil {
				msg = err.Error()
			}
		case "folder-add":
			if err := AddFolder(s.cfg.Pool, strings.TrimSpace(r.FormValue("group")), strings.TrimSpace(r.FormValue("folder")), strings.TrimSpace(r.FormValue("account")), r.FormValue("kind")); err != nil {
				msg = err.Error()
			}
		case "folder-remove":
			if err := RemoveFolder(s.cfg.Pool, strings.TrimSpace(r.FormValue("group")), strings.TrimSpace(r.FormValue("folder"))); err != nil {
				msg = err.Error()
			}
		case "add":
			name := strings.TrimSpace(r.FormValue("name"))
			kind := r.FormValue("type")
			if kind != dropSSH && kind != dropSMB && kind != dropCloud {
				msg = s.tr(r, "drop.typebad")
				break
			}
			if err := EnsureDrop(s.cfg.Pool, name, kind); err != nil {
				msg = err.Error()
				break
			}
			if kind == dropCloud {
				http.Redirect(w, r, s.href(r, "/cloud")+"?edit="+url.QueryEscape(name), http.StatusSeeOther)
				return
			}
			http.Redirect(w, r, s.href(r, "/accounts")+"?edit="+url.QueryEscape(name), http.StatusSeeOther)
			return
		case "delete":
			names := r.Form["pick"]
			if len(names) == 0 {
				msg = s.tr(r, "drop.none")
				break
			}
			var failed []string
			for _, name := range names {
				if err := DeleteDrop(s.cfg.Pool, name); err != nil {
					failed = append(failed, err.Error())
				}
			}
			if len(failed) > 0 {
				msg = strings.Join(failed, "; ")
			} else {
				http.Redirect(w, r, s.href(r, "/accounts"), http.StatusSeeOther)
				return
			}
		}
	}
	list, err := ListDrops(s.cfg.Pool)
	if err != nil && msg == "" {
		msg = err.Error()
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<h2>%s</h2>`, html.EscapeString(s.tr(r, "btn.accounts")))
	b.WriteString(s.accountHub(r))
	if msg != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(msg))
	}
	if len(list) == 0 {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(s.tr(r, "drop.empty")))
	} else {
		fmt.Fprintf(&b, `<form method="post" action="%s" onsubmit="return confirm('%s')">`, html.EscapeString(s.href(r, "/accounts")), html.EscapeString(s.tr(r, "drop.confirm")))
		b.WriteString(`<input type="hidden" name="action" value="delete">`)
		b.WriteString(`<table class="list"><tr><th></th><th>` + html.EscapeString(s.tr(r, "acct.name")) + `</th><th>` + html.EscapeString(s.tr(r, "drop.type")) + `</th><th>` + html.EscapeString(s.tr(r, "drop.tech")) + `</th><th>` + html.EscapeString(s.tr(r, "drop.state")) + `</th><th></th></tr>`)
		for _, acct := range list {
			state := s.tr(r, "drop.on")
			if !acct.Enabled {
				state = s.tr(r, "drop.off")
			}
			editURL := s.href(r, "/accounts") + "?edit=" + url.QueryEscape(acct.Name)
			if acct.Type == dropCloud {
				editURL = s.href(r, "/cloud") + "?edit=" + url.QueryEscape(acct.Name)
			}
			fmt.Fprintf(&b, `<tr><td><input type="checkbox" name="pick" value="%s"></td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td><a href="%s">%s</a></td></tr>`,
				html.EscapeString(acct.Name), html.EscapeString(acct.Name), html.EscapeString(s.dropTypeLabel(r, acct.Type)),
				html.EscapeString(DropTechnologies(s.cfg.Pool, acct)), html.EscapeString(state),
				html.EscapeString(editURL), html.EscapeString(s.tr(r, "drop.edit")))
		}
		b.WriteString(`</table>`)
		fmt.Fprintf(&b, `<p><button type="submit">%s</button></p></form>`, html.EscapeString(s.tr(r, "drop.delete")))
	}
	fmt.Fprintf(&b, `<div class="box"><form method="post" action="%s"><input type="hidden" name="action" value="add"><p>%s <input name="name" size="24"> %s <select name="type"><option value="ssh">%s</option><option value="smb">%s</option><option value="cloud">%s</option></select> <button type="submit">%s</button></p></form></div>`,
		html.EscapeString(s.href(r, "/accounts")), html.EscapeString(s.tr(r, "acct.name")), html.EscapeString(s.tr(r, "drop.type")),
		html.EscapeString(s.tr(r, "drop.ssh")), html.EscapeString(s.tr(r, "drop.smb")), html.EscapeString(s.tr(r, "drop.cloud")),
		html.EscapeString(s.tr(r, "acct.add")))
	b.WriteString(s.back(r, "/"))
	s.page(w, r, s.tr(r, "btn.accounts"), b.String())
}

func (s *webServer) dropTypeLabel(r *http.Request, kind string) string {
	switch kind {
	case dropSMB:
		return s.tr(r, "drop.smb")
	case dropCloud:
		return s.tr(r, "drop.cloud")
	default:
		return s.tr(r, "drop.ssh")
	}
}

func (s *webServer) dropEdit(w http.ResponseWriter, r *http.Request, name string) {
	acct, err := DropByName(s.cfg.Pool, name)
	if err != nil {
		s.page(w, r, s.tr(r, "btn.accounts"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/accounts"))
		return
	}
	if acct.Type == dropCloud {
		http.Redirect(w, r, s.href(r, "/cloud")+"?edit="+url.QueryEscape(name), http.StatusSeeOther)
		return
	}
	msg := ""
	if r.Method == http.MethodPost {
		switch r.FormValue("action") {
		case "key":
			if _, err := SetDropKey(name, r.FormValue("key")); err != nil {
				msg = err.Error()
			} else {
				msg = s.tr(r, "drop.saved")
			}
		case "enable":
			if err := SetDropEnabled(s.cfg.Pool, name, true); err != nil {
				msg = err.Error()
			} else {
				acct.Enabled = true
				msg = s.tr(r, "drop.saved")
			}
		case "disable":
			if err := SetDropEnabled(s.cfg.Pool, name, false); err != nil {
				msg = err.Error()
			} else {
				acct.Enabled = false
				msg = s.tr(r, "drop.saved")
			}
		case "password":
			if r.FormValue("password") != r.FormValue("again") {
				msg = s.tr(r, "pass.mismatch")
			} else if len(r.FormValue("password")) < 8 || strings.ContainsAny(r.FormValue("password"), " \t\r\n") {
				msg = s.tr(r, "pass.short")
			} else if err := SetSambaPassword(name, r.FormValue("password")); err != nil {
				msg = err.Error()
			} else {
				msg = s.tr(r, "drop.saved")
			}
		}
		if again, err := DropByName(s.cfg.Pool, name); err == nil {
			acct = again
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<h2>%s</h2>`, html.EscapeString(name))
	if msg != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(msg))
	}
	state := s.tr(r, "drop.on")
	if !acct.Enabled {
		state = s.tr(r, "drop.off")
	}
	fmt.Fprintf(&b, `<p>%s: %s. %s: %s.</p>`, html.EscapeString(s.tr(r, "drop.type")), html.EscapeString(s.dropTypeLabel(r, acct.Type)), html.EscapeString(s.tr(r, "drop.state")), html.EscapeString(state))
	action := html.EscapeString(s.href(r, "/accounts") + "?edit=" + url.QueryEscape(name))
	if acct.Enabled {
		fmt.Fprintf(&b, `<form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="disable"><button type="submit">%s</button></form>`, action, html.EscapeString(name), html.EscapeString(s.tr(r, "drop.disable")))
	} else {
		fmt.Fprintf(&b, `<form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="enable"><button type="submit">%s</button></form>`, action, html.EscapeString(name), html.EscapeString(s.tr(r, "drop.enable")))
	}
	if acct.Type == dropSSH {
		prints, err := KeyFingerprints(name)
		if err != nil {
			fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(err.Error()))
		} else if len(prints) > 0 {
			fmt.Fprintf(&b, `<h3>%s</h3><pre class="key">%s</pre>`, html.EscapeString(s.tr(r, "drop.finger")), html.EscapeString(strings.Join(prints, "\n")))
		}
		fmt.Fprintf(&b, `<div class="box"><form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="key"><p>%s</p><p><textarea name="key" rows="4" cols="70"></textarea></p><p><button type="submit">%s</button></p></form></div>`,
			action, html.EscapeString(name), html.EscapeString(s.tr(r, "drop.key")), html.EscapeString(s.tr(r, "drop.keysave")))
	}
	if acct.Type == dropSMB {
		fmt.Fprintf(&b, `<div class="box"><form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="password"><p>%s<br><input name="password" type="password"></p><p>%s<br><input name="again" type="password"></p><p><button type="submit">%s</button></p></form></div>`,
			action, html.EscapeString(name), html.EscapeString(s.tr(r, "pass.new")), html.EscapeString(s.tr(r, "pass.again")), html.EscapeString(s.tr(r, "smb.save")))
	}
	b.WriteString(s.back(r, "/accounts"))
	s.page(w, r, s.tr(r, "btn.accounts"), b.String())
}

func atoiDefault(s string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 {
		return fallback
	}
	return n
}

func (s *webServer) accountHub(r *http.Request) string {
	cfg, err := loadCfg()
	if err != nil {
		return `<p>` + html.EscapeString(err.Error()) + `</p>`
	}
	var b strings.Builder
	b.WriteString(`<h3>Folder groups</h3><table class="list"><tr><th>Name</th><th>Frequency</th><th>Hourly</th><th>Daily</th><th>Weekly</th><th>Monthly</th><th>Yearly</th></tr>`)
	for _, g := range cfg.Groups {
		pol := g.Policy
		if pol.Frequency == "" {
			pol = config.DefaultPolicy()
		}
		fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td></tr>`,
			html.EscapeString(g.Name), html.EscapeString(pol.Frequency), pol.Hourly, pol.Daily, pol.Weekly, pol.Monthly, pol.Yearly)
	}
	b.WriteString(`</table>`)
	action := html.EscapeString(s.href(r, "/accounts"))
	b.WriteString(`<form method="post" action="` + action + `"><input type="hidden" name="action" value="group-add"><p>New group <input name="group"> <button type="submit">Add</button></p></form>`)
	b.WriteString(`<form method="post" action="` + action + `"><input type="hidden" name="action" value="group-policy"><p>Group <input name="group" value="main" size="12">`)
	b.WriteString(` <select name="frequency"><option value="daily">daily</option><option value="hourly">hourly</option></select>`)
	b.WriteString(` hourly <input name="hourly" value="23" size="3"> daily <input name="daily" value="6" size="3"> weekly <input name="weekly" value="3" size="3"> monthly <input name="monthly" value="11" size="3"> yearly <input name="yearly" value="10" size="3">`)
	b.WriteString(` <button type="submit">Save schedule</button></p></form>`)
	b.WriteString(`<form method="post" action="` + action + `"><input type="hidden" name="action" value="group-remove"><p>Remove group <input name="group"> <button type="submit">Remove</button></p></form>`)
	b.WriteString(`<h3>Folders</h3><table class="list"><tr><th>Group</th><th>Folder</th><th>Drop account</th></tr>`)
	for _, f := range cfg.Folders {
		fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td>%s</td></tr>`, html.EscapeString(f.Group), html.EscapeString(f.Name), html.EscapeString(f.DropAccount))
	}
	b.WriteString(`</table>`)
	b.WriteString(`<form method="post" action="` + action + `"><input type="hidden" name="action" value="folder-add"><p>Group <input name="group" value="main" size="12"> Folder <input name="folder" size="16"> Drop account <input name="account" size="16"> <select name="kind"><option value="ssh">SCP/rsync</option><option value="smb">Windows share</option><option value="cloud">Cloud</option></select> <button type="submit">Add folder</button></p></form>`)
	b.WriteString(`<form method="post" action="` + action + `"><input type="hidden" name="action" value="folder-remove"><p>Remove folder group <input name="group" value="main" size="12"> name <input name="folder"> <button type="submit">Remove</button></p></form>`)
	fmt.Fprintf(&b, `<p><a href="%s">Access accounts</a> · <a href="%s">VPNs</a></p>`, html.EscapeString(s.href(r, "/access")), html.EscapeString(s.href(r, "/vpn")))
	b.WriteString(`<h3>Drop accounts</h3>`)
	return b.String()
}
