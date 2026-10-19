//go:build linux

package vault

import (
	"fmt"
	"html"
	"net/http"
	"strings"
)

func (s *webServer) cloudPage(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/cloud/rclone/") || r.URL.Path == "/cloud/rclone" {
		if err := StartRcloneGUI(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if r.URL.Path == "/cloud/rclone" {
			http.Redirect(w, r, "/cloud/rclone/", http.StatusSeeOther)
			return
		}
		RcloneGUIProxy().ServeHTTP(w, r)
		return
	}
	if r.Method == http.MethodPost {
		s.cloudRun(w, r)
		return
	}
	text, err := CloudText()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.page(w, "Cloud sources", `<p><a href="/">snapshots</a></p>
<pre>`+html.EscapeString(text)+`</pre>
<p><a href="/cloud/rclone/">Set up rclone</a></p>
<h2>Add a git mirror</h2>
<form method="post" action="/cloud">
<input type="hidden" name="kind" value="git">
<p>Name <input name="name"></p>
<p>URL <input name="url" size="64" placeholder="https://github.com/andyhenson/xgbackup.git"></p>
<p>SSH key under /etc/xgbackup <input name="key" size="48"></p>
<button type="submit">Add git mirror</button>
</form>
<h2>Add an rclone backup</h2>
<form method="post" action="/cloud">
<input type="hidden" name="kind" value="rclone">
<p>Name <input name="name"></p>
<p>Device <input name="device" placeholder="onedrive"></p>
<p>Path <input name="path" size="48"></p>
<button type="submit">Add rclone backup</button>
</form>
<h2>Run now</h2>
<form method="post" action="/cloud">
<input type="hidden" name="kind" value="run">
<p>Source name, or empty for every source <input name="name"></p>
<button type="submit">Run</button>
</form>
<h2>Daily time</h2>
<form method="post" action="/cloud">
<input type="hidden" name="kind" value="schedule">
<p>HH:MM or off <input name="daily" value="21:00"></p>
<button type="submit">Save</button>
</form>
<h2>Remove</h2>
<form method="post" action="/cloud">
<input type="hidden" name="kind" value="remove">
<p>Name <input name="name"></p>
<button type="submit">Remove</button>
</form>`)
}

func (s *webServer) cloudRun(w http.ResponseWriter, r *http.Request) error {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return nil
	}
	var err error
	switch r.FormValue("kind") {
	case "git":
		err = AddCloudSource(CloudSource{
			Name: r.FormValue("name"),
			Kind: "git",
			URL:  r.FormValue("url"),
			Key:  r.FormValue("key"),
		})
	case "rclone":
		err = AddCloudSource(CloudSource{
			Name:   r.FormValue("name"),
			Kind:   "rclone",
			Device: r.FormValue("device"),
			Path:   r.FormValue("path"),
		})
	case "run":
		err = RunCloud(s.cfg.Pool, strings.TrimSpace(r.FormValue("name")))
	case "schedule":
		err = SetCloudSchedule(r.FormValue("daily"))
	case "remove":
		err = RemoveCloudSource(strings.TrimSpace(r.FormValue("name")))
	default:
		err = fmt.Errorf("unknown cloud action")
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return nil
	}
	http.Redirect(w, r, "/cloud", http.StatusSeeOther)
	return nil
}
