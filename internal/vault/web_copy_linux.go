//go:build linux

package vault

import (
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
)

func (s *webServer) copyPage(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		s.copyRun(w, r)
		return
	}
	action := html.EscapeString(s.href(r, "/copy"))
	body := `<p><a href="` + html.EscapeString(s.href(r, "/")) + `">` + html.EscapeString(s.tr(r, "nav.back")) + `</a></p>` +
		`<form method="post" action="` + action + `">` +
		`<p><label><input type="radio" name="source" value="local" checked> Local disk</label> <label><input type="radio" name="source" value="remote"> Remote vault</label></p>` +
		`<p>Pool path on this machine <input name="from" size="48"></p>` +
		`<p>Remote address <input name="host"></p>` +
		`<p>SSH user <input name="user"></p>` +
		`<p>Private key file on this vault <input name="key" size="48"></p>` +
		`<p>Pool path on the remote vault <input name="remote_pool" size="48"></p>` +
		`<p>SSH port <input name="port" value="22" size="6"></p>` +
		`<p><label><input type="checkbox" name="accept_host"> Accept the remote host key</label></p>` +
		`<p><label><input type="checkbox" name="yes"> Replace live drops. Snapshots are not copied.</label></p>` +
		`<button type="submit">Copy</button></form>`
	s.page(w, r, "Copy a vault", body)
}

func (s *webServer) copyRun(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	if r.FormValue("yes") != "on" {
		http.Error(w, "confirmation is required", http.StatusBadRequest)
		return
	}
	port, _ := strconv.Atoi(r.FormValue("port"))
	src := CopySource{Port: port, AcceptHost: r.FormValue("accept_host") == "on"}
	if r.FormValue("source") == "remote" {
		src.Host = strings.TrimSpace(r.FormValue("host"))
		src.User = strings.TrimSpace(r.FormValue("user"))
		src.Key = strings.TrimSpace(r.FormValue("key"))
		src.RemotePool = strings.TrimSpace(r.FormValue("remote_pool"))
	} else {
		src.From = strings.TrimSpace(r.FormValue("from"))
	}
	preview, err := PreviewCopy(s.cfg.Pool, src)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if preview.NeedAccept {
		http.Error(w, "unknown host key "+preview.HostKey+"; tick accept and submit again", http.StatusBadRequest)
		return
	}
	result, err := Copy(s.cfg.Pool, src)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<p>Copied %s.</p><ul>", html.EscapeString(strings.Join(result.Clients, ", ")))
	for _, note := range result.Notes {
		fmt.Fprintf(&b, "<li>%s</li>", html.EscapeString(note))
	}
	b.WriteString(`</ul><p><a href="` + s.href(r, "/") + `">` + html.EscapeString(s.tr(r, "nav.back")) + `</a></p>`)
	s.page(w, r, "Vault copied", b.String())
}
