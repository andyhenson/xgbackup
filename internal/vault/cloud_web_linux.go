//go:build linux

package vault

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
)

func (s *webServer) cloudPage(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/cloud/rclone/") || r.URL.Path == "/cloud/rclone" {
		if err := StartRcloneGUI(); err != nil {
			s.page(w, r, s.tr(r, "btn.cloud"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/cloud"))
			return
		}
		if r.URL.Path == "/cloud/rclone" {
			http.Redirect(w, r, s.href(r, "/cloud/rclone/"), http.StatusSeeOther)
			return
		}
		RcloneGUIProxy().ServeHTTP(w, r)
		return
	}
	if err := r.ParseForm(); err != nil && r.Method == http.MethodPost {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	edit := r.URL.Query().Get("edit")
	if edit == "" {
		edit = r.FormValue("edit")
	}
	if edit != "" {
		s.cloudEdit(w, r, edit)
		return
	}
	msg := ""
	if r.Method == http.MethodPost {
		switch r.FormValue("action") {
		case "add":
			name := strings.TrimSpace(r.FormValue("name"))
			kind := r.FormValue("type")
			if err := EnsureDrop(s.cfg.Pool, name, dropCloud); err != nil {
				msg = err.Error()
				break
			}
			if err := noteCloudKind(name, kind); err != nil {
				msg = err.Error()
				break
			}
			http.Redirect(w, r, s.href(r, "/cloud")+"?edit="+url.QueryEscape(name), http.StatusSeeOther)
			return
		case "run":
			if err := RunCloud(s.cfg.Pool, strings.TrimSpace(r.FormValue("name"))); err != nil {
				msg = err.Error()
			} else {
				msg = s.tr(r, "drop.saved")
			}
		case "schedule":
			if err := SetCloudSchedule(r.FormValue("daily")); err != nil {
				msg = err.Error()
			} else {
				msg = s.tr(r, "drop.saved")
			}
		}
	}
	drops, err := ListDrops(s.cfg.Pool)
	if err != nil && msg == "" {
		msg = err.Error()
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<h2>%s</h2>`, html.EscapeString(s.tr(r, "btn.cloud")))
	if msg != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(msg))
	}
	fmt.Fprintf(&b, `<p><a href="%s">%s</a></p>`, html.EscapeString(s.href(r, "/cloud/rclone/")), html.EscapeString(s.tr(r, "cloud.gui")))
	n := 0
	b.WriteString(`<table class="list"><tr><th>` + html.EscapeString(s.tr(r, "acct.name")) + `</th><th>` + html.EscapeString(s.tr(r, "drop.type")) + `</th><th>` + html.EscapeString(s.tr(r, "drop.state")) + `</th><th></th></tr>`)
	for _, acct := range drops {
		if acct.Type != dropCloud {
			continue
		}
		n++
		state := s.tr(r, "drop.on")
		if !acct.Enabled {
			state = s.tr(r, "drop.off")
		}
		fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td>%s</td><td><a href="%s">%s</a></td></tr>`,
			html.EscapeString(acct.Name), html.EscapeString(DropTechnologies(s.cfg.Pool, acct)), html.EscapeString(state),
			html.EscapeString(s.href(r, "/cloud")+"?edit="+url.QueryEscape(acct.Name)), html.EscapeString(s.tr(r, "drop.edit")))
	}
	b.WriteString(`</table>`)
	if n == 0 {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(s.tr(r, "cloud.empty")))
	}
	fmt.Fprintf(&b, `<div class="box"><form method="post" action="%s"><input type="hidden" name="action" value="add"><p>%s <input name="name" size="24"> %s <select name="type">`, html.EscapeString(s.href(r, "/cloud")), html.EscapeString(s.tr(r, "acct.name")), html.EscapeString(s.tr(r, "drop.type")))
	fmt.Fprintf(&b, `<option value="git">Git</option><option value="scp">Scp/Rsync</option>`)
	for _, backend := range RcloneBackends() {
		fmt.Fprintf(&b, `<option value="%s">%s</option>`, html.EscapeString(backend), html.EscapeString(backend))
	}
	fmt.Fprintf(&b, `</select> <button type="submit">%s</button></p></form></div>`, html.EscapeString(s.tr(r, "cloud.add")))
	cloud, _ := loadCloud()
	fmt.Fprintf(&b, `<div class="box"><form method="post" action="%s"><input type="hidden" name="action" value="run"><p>%s <input name="name"> <button type="submit">%s</button></p></form>`,
		html.EscapeString(s.href(r, "/cloud")), html.EscapeString(s.tr(r, "cloud.run")), html.EscapeString(s.tr(r, "cloud.runbtn")))
	fmt.Fprintf(&b, `<form method="post" action="%s"><input type="hidden" name="action" value="schedule"><p>%s <input name="daily" value="%s"> <button type="submit">%s</button></p></form></div>`,
		html.EscapeString(s.href(r, "/cloud")), html.EscapeString(s.tr(r, "cloud.daily")), html.EscapeString(cloud.Daily), html.EscapeString(s.tr(r, "filter.save")))
	b.WriteString(s.back(r, "/"))
	s.page(w, r, s.tr(r, "btn.cloud"), b.String())
}

func (s *webServer) cloudEdit(w http.ResponseWriter, r *http.Request, name string) {
	acct, err := DropByName(s.cfg.Pool, name)
	if err != nil {
		s.page(w, r, s.tr(r, "btn.cloud"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/cloud"))
		return
	}
	msg := ""
	if r.Method == http.MethodPost {
		switch r.FormValue("action") {
		case "enable":
			err = SetDropEnabled(s.cfg.Pool, name, true)
		case "disable":
			err = SetDropEnabled(s.cfg.Pool, name, false)
		case "kind":
			err = noteCloudKind(name, r.FormValue("type"))
		case "save":
			err = s.saveCloudAccount(r, acct)
		}
		if err != nil {
			msg = err.Error()
		} else {
			msg = s.tr(r, "drop.saved")
		}
		if again, loadErr := DropByName(s.cfg.Pool, name); loadErr == nil {
			acct = again
		}
	}
	sources := sourcesForAccount(name)
	var b strings.Builder
	fmt.Fprintf(&b, `<h2>%s</h2>`, html.EscapeString(name))
	if msg != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(msg))
	}
	action := html.EscapeString(s.href(r, "/cloud") + "?edit=" + url.QueryEscape(name))
	if acct.Enabled {
		fmt.Fprintf(&b, `<form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="disable"><button type="submit">%s</button></form>`, action, html.EscapeString(name), html.EscapeString(s.tr(r, "drop.disable")))
	} else {
		fmt.Fprintf(&b, `<form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="enable"><button type="submit">%s</button></form>`, action, html.EscapeString(name), html.EscapeString(s.tr(r, "drop.enable")))
	}
	if acct.CloudKind == "" && len(sources) == 0 {
		fmt.Fprintf(&b, `<div class="box"><form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="kind"><p>%s <select name="type"><option value="git">Git</option><option value="scp">Scp/Rsync</option>`, action, html.EscapeString(name), html.EscapeString(s.tr(r, "drop.type")))
		for _, backend := range RcloneBackends() {
			fmt.Fprintf(&b, `<option value="%s">%s</option>`, html.EscapeString(backend), html.EscapeString(backend))
		}
		fmt.Fprintf(&b, `</select> <button type="submit">%s</button></p></form></div>`, html.EscapeString(s.tr(r, "filter.save")))
	}
	if len(sources) > 1 {
		fmt.Fprintf(&b, `<p>%s</p><ul>`, html.EscapeString(s.tr(r, "cloud.many")))
		for _, src := range sources {
			fmt.Fprintf(&b, `<li>%s (%s)</li>`, html.EscapeString(src.Name), html.EscapeString(src.Kind))
		}
		b.WriteString(`</ul>`)
	} else {
		var src CloudSource
		if len(sources) == 1 {
			src = sources[0]
		}
		s.cloudForm(&b, r, action, name, acct.CloudKind, src)
	}
	fmt.Fprintf(&b, `<p><a href="%s">%s</a></p>`, html.EscapeString(s.href(r, "/cloud/rclone/")), html.EscapeString(s.tr(r, "cloud.gui")))
	b.WriteString(s.back(r, "/cloud"))
	s.page(w, r, s.tr(r, "btn.cloud"), b.String())
}

func (s *webServer) cloudForm(b *strings.Builder, r *http.Request, action, name, kind string, src CloudSource) {
	if kind == "" {
		kind = src.Kind
		if src.Kind == "rclone" && src.Backend != "" {
			kind = src.Backend
		}
	}
	fmt.Fprintf(b, `<div class="box"><form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="save"><input type="hidden" name="kind" value="%s">`, action, html.EscapeString(name), html.EscapeString(kind))
	switch kind {
	case "git":
		fmt.Fprintf(b, `<p>%s <input name="url" value="%s" size="64"></p>`, html.EscapeString(s.tr(r, "cloud.url")), html.EscapeString(src.URL))
		fmt.Fprintf(b, `<p>%s <input name="key" value="%s" size="48"></p>`, html.EscapeString(s.tr(r, "cloud.key")), html.EscapeString(src.Key))
	case "scp":
		fmt.Fprintf(b, `<p>%s <input name="host" value="%s"></p>`, html.EscapeString(s.tr(r, "cloud.host")), html.EscapeString(src.Host))
		fmt.Fprintf(b, `<p>%s <input name="user" value="%s"></p>`, html.EscapeString(s.tr(r, "cloud.user")), html.EscapeString(src.User))
		fmt.Fprintf(b, `<p>%s <input name="path" value="%s" size="48"></p>`, html.EscapeString(s.tr(r, "cloud.path")), html.EscapeString(src.Path))
		fmt.Fprintf(b, `<p>%s <input name="key" value="%s" size="48"></p>`, html.EscapeString(s.tr(r, "cloud.key")), html.EscapeString(src.Key))
	default:
		if kind == "" {
			b.WriteString(`</form></div>`)
			return
		}
		fmt.Fprintf(b, `<p>%s <input name="path" value="%s" size="48"></p>`, html.EscapeString(s.tr(r, "cloud.path")), html.EscapeString(src.Path))
		fmt.Fprintf(b, `<p>%s</p><p><textarea name="params" rows="6" cols="60"></textarea></p>`, html.EscapeString(s.tr(r, "cloud.params")))
	}
	fmt.Fprintf(b, `<p><button type="submit">%s</button></p></form></div>`, html.EscapeString(s.tr(r, "filter.save")))
}

func (s *webServer) saveCloudAccount(r *http.Request, acct DropAccount) error {
	kind := r.FormValue("kind")
	if kind == "" {
		kind = acct.CloudKind
	}
	src := CloudSource{Name: acct.Name, Client: acct.Name}
	existing := sourcesForAccount(acct.Name)
	if len(existing) == 1 {
		src.Name = existing[0].Name
	}
	switch kind {
	case "git":
		src.Kind = "git"
		src.URL = r.FormValue("url")
		src.Key = r.FormValue("key")
	case "scp":
		src.Kind = "scp"
		src.Host = r.FormValue("host")
		src.User = r.FormValue("user")
		src.Path = r.FormValue("path")
		src.Key = r.FormValue("key")
	default:
		src.Kind = "rclone"
		src.Backend = kind
		src.Device = acct.Name
		src.Path = r.FormValue("path")
		if text := strings.TrimSpace(r.FormValue("params")); text != "" {
			params, err := ParseRcloneParams(text)
			if err != nil {
				return err
			}
			if err := ConfigureRclone(acct.Name, kind, params); err != nil {
				return err
			}
		}
	}
	return UpsertCloudSource(src)
}

func sourcesForAccount(name string) []CloudSource {
	cfg, err := loadCloud()
	if err != nil {
		return nil
	}
	var out []CloudSource
	for _, src := range cfg.Sources {
		if clientOf(cfg, src) == name {
			out = append(out, src)
		}
	}
	return out
}
