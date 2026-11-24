//go:build linux

package vault

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
)

func (s *webServer) accessPage(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil && r.Method == http.MethodPost {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	edit := r.FormValue("edit")
	if edit == "" {
		edit = r.URL.Query().Get("edit")
	}
	if edit != "" {
		s.accessEdit(w, r, edit)
		return
	}
	msg := ""
	if r.Method == http.MethodPost {
		switch r.FormValue("action") {
		case "add":
			name := strings.TrimSpace(r.FormValue("name"))
			if err := AddAccess(s.cfg.Pool, name); err != nil {
				msg = err.Error()
			} else {
				http.Redirect(w, r, s.href(r, "/access")+"?edit="+url.QueryEscape(name), http.StatusSeeOther)
				return
			}
		case "delete":
			name := r.FormValue("name")
			if err := DeleteAccess(s.cfg.Pool, name); err != nil {
				msg = err.Error()
			} else {
				http.Redirect(w, r, s.href(r, "/access"), http.StatusSeeOther)
				return
			}
		}
	}
	list, err := ListAccessAccounts()
	if err != nil && msg == "" {
		msg = err.Error()
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<h2>%s</h2>`, html.EscapeString(s.tr(r, "btn.access")))
	if msg != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(msg))
	}
	if len(list) == 0 {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(s.tr(r, "access.empty")))
	}
	for _, acct := range list {
		fmt.Fprintf(&b, `<p>%s — %s <a href="%s">%s</a></p>`, html.EscapeString(acct.Name), html.EscapeString(AccessSummary(acct)),
			html.EscapeString(s.href(r, "/access")+"?edit="+url.QueryEscape(acct.Name)), html.EscapeString(s.tr(r, "drop.edit")))
		fmt.Fprintf(&b, `<form method="post" action="%s" onsubmit="return confirm('%s')"><input type="hidden" name="action" value="delete"><input type="hidden" name="name" value="%s"><button type="submit">%s</button></form>`,
			html.EscapeString(s.href(r, "/access")), html.EscapeString(s.tr(r, "access.confirm")), html.EscapeString(acct.Name), html.EscapeString(s.tr(r, "drop.delete")))
	}
	fmt.Fprintf(&b, `<div class="box"><form method="post" action="%s"><input type="hidden" name="action" value="add"><p>%s <input name="name" size="24"> <button type="submit">%s</button></p></form></div>`,
		html.EscapeString(s.href(r, "/access")), html.EscapeString(s.tr(r, "acct.name")), html.EscapeString(s.tr(r, "acct.add")))
	b.WriteString(s.back(r, "/"))
	s.page(w, r, s.tr(r, "btn.access"), b.String())
}

func (s *webServer) accessEdit(w http.ResponseWriter, r *http.Request, name string) {
	acct, err := AccessByName(name)
	if err != nil {
		s.page(w, r, s.tr(r, "btn.access"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/access"))
		return
	}
	msg := ""
	if r.Method == http.MethodPost {
		switch r.FormValue("action") {
		case "save":
			all := r.FormValue("all") == "yes"
			if err := SaveAccess(s.cfg.Pool, name, all, r.Form["client"]); err != nil {
				msg = err.Error()
			} else {
				msg = s.tr(r, "drop.saved")
			}
		case "key":
			if _, err := SetDropKey(name, r.FormValue("key")); err != nil {
				msg = err.Error()
			} else {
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
		case "enable":
			if err := SetAccessEnabled(s.cfg.Pool, name, true); err != nil {
				msg = err.Error()
			} else {
				msg = s.tr(r, "drop.saved")
			}
		case "disable":
			if err := SetAccessEnabled(s.cfg.Pool, name, false); err != nil {
				msg = err.Error()
			} else {
				msg = s.tr(r, "drop.saved")
			}
		}
		if again, err := AccessByName(name); err == nil {
			acct = again
		}
	}
	drops, err := ListDrops(s.cfg.Pool)
	if err != nil && msg == "" {
		msg = err.Error()
	}
	allowed := map[string]bool{}
	for _, client := range acct.Clients {
		allowed[client] = true
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<h2>%s</h2>`, html.EscapeString(name))
	if msg != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(msg))
	}
	action := html.EscapeString(s.href(r, "/access") + "?edit=" + url.QueryEscape(name))
	if acct.Enabled {
		fmt.Fprintf(&b, `<form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="disable"><button type="submit">%s</button></form>`, action, html.EscapeString(name), html.EscapeString(s.tr(r, "drop.disable")))
	} else {
		fmt.Fprintf(&b, `<form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="enable"><button type="submit">%s</button></form>`, action, html.EscapeString(name), html.EscapeString(s.tr(r, "drop.enable")))
	}
	fmt.Fprintf(&b, `<div class="box"><form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="save"><p><label class="choice"><input type="checkbox" name="all" value="yes"%s> ALL</label></p>`,
		action, html.EscapeString(name), checked(acct.All))
	for _, drop := range drops {
		mark := ""
		if allowed[drop.Name] {
			mark = " checked"
		}
		fmt.Fprintf(&b, `<label class="choice"><input type="checkbox" name="client" value="%s"%s> %s</label>`, html.EscapeString(drop.Name), mark, html.EscapeString(drop.Name))
	}
	fmt.Fprintf(&b, `<p><button type="submit">%s</button></p></form></div>`, html.EscapeString(s.tr(r, "filter.save")))
	prints, err := KeyFingerprints(name)
	if err == nil && len(prints) > 0 {
		fmt.Fprintf(&b, `<h3>%s</h3><pre class="key">%s</pre>`, html.EscapeString(s.tr(r, "drop.finger")), html.EscapeString(strings.Join(prints, "\n")))
	}
	fmt.Fprintf(&b, `<div class="box"><form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="key"><p>%s</p><p><textarea name="key" rows="4" cols="70"></textarea></p><p><button type="submit">%s</button></p></form></div>`,
		action, html.EscapeString(name), html.EscapeString(s.tr(r, "drop.key")), html.EscapeString(s.tr(r, "drop.keysave")))
	fmt.Fprintf(&b, `<div class="box"><form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="password"><p>%s<br><input name="password" type="password"></p><p>%s<br><input name="again" type="password"></p><p><button type="submit">%s</button></p></form></div>`,
		action, html.EscapeString(name), html.EscapeString(s.tr(r, "pass.new")), html.EscapeString(s.tr(r, "pass.again")), html.EscapeString(s.tr(r, "smb.save")))
	b.WriteString(s.back(r, "/access"))
	s.page(w, r, s.tr(r, "btn.access"), b.String())
}

func checked(on bool) string {
	if on {
		return " checked"
	}
	return ""
}
