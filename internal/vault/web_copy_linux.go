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
	job, err := loadCopyJob()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		msg := ""
		switch r.FormValue("action") {
		case "attach":
			kind := r.FormValue("kind")
			_, err = AttachCopy(kind, strings.TrimSpace(r.FormValue("path")), strings.TrimSpace(r.FormValue("host")), strings.TrimSpace(r.FormValue("user")), strings.TrimSpace(r.FormValue("share")))
		case "all":
			err = QueueAllFolders(strings.TrimSpace(r.FormValue("group")), r.FormValue("which"), r.FormValue("current"), r.FormValue("snaps") == "yes")
		case "add-folder":
			err = QueueFolder(strings.TrimSpace(r.FormValue("name")), strings.TrimSpace(r.FormValue("from")), strings.TrimSpace(r.FormValue("group")), r.FormValue("which"), r.FormValue("current"), r.FormValue("snaps") == "yes")
		case "add-group":
			err = QueueAllFolders(strings.TrimSpace(r.FormValue("group")), r.FormValue("which"), r.FormValue("current"), r.FormValue("snaps") == "yes")
		case "remove":
			n, _ := strconv.Atoi(r.FormValue("index"))
			err = RemoveCopyItem(n)
		case "start":
			err = StartCopyJob()
		}
		if err != nil {
			msg = err.Error()
		}
		job, _ = loadCopyJob()
		if msg != "" {
			job.Message = msg
		}
	}
	s.page(w, r, s.tr(r, "btn.copy"), s.copyBody(r, job))
}

func (s *webServer) copyBody(r *http.Request, job copyJob) string {
	action := html.EscapeString(s.href(r, "/copy"))
	var b strings.Builder
	fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(job.Message))
	if !job.Seen {
		b.WriteString(`<form method="post" action="` + action + `"><input type="hidden" name="action" value="attach">`)
		b.WriteString(`<p><label><input type="radio" name="kind" value="disk" checked> Local disk</label> <label><input type="radio" name="kind" value="net"> Network host</label></p>`)
		b.WriteString(`<p>Disk path <input name="path" size="48"></p>`)
		b.WriteString(`<p>Host <input name="host"> User <input name="user"> Share <input name="share" placeholder="xgback"></p>`)
		b.WriteString(`<p><button type="submit">Attach</button></p></form>`)
		return b.String()
	}
	fmt.Fprintf(&b, `<p>Source: %s %s %s</p>`, html.EscapeString(job.Kind), html.EscapeString(job.Path), html.EscapeString(job.Host))
	choices := `<p>Which snaps <select name="which"><option value="current">Current only</option><option value="yearly">Current and Yearly snaps</option><option value="monthly">Current, Monthly and Yearly snaps</option></select></p>`
	choices += `<p>Current from <input name="current" value="latest"></p>`
	choices += `<p><label class="choice"><input type="checkbox" name="snaps" value="yes"> Copy snapshots</label></p>`
	if job.IsVault {
		b.WriteString(`<form method="post" action="` + action + `"><input type="hidden" name="action" value="all"><p>Local group <input name="group" value="main"></p>` + choices + `<p><button type="submit">Copy all folders</button></p></form>`)
		b.WriteString(`<form method="post" action="` + action + `"><input type="hidden" name="action" value="add-group"><p>Add folder group <input name="group" value="main"></p>` + choices + `<p><button type="submit">Add folder group</button></p></form>`)
	}
	b.WriteString(`<form method="post" action="` + action + `"><input type="hidden" name="action" value="add-folder"><p>Local name <input name="name"> From path <input name="from"> Group <input name="group" value="main"></p>` + choices + `<p><button type="submit">Add folder</button></p></form>`)
	if len(job.Items) > 0 && !job.Started {
		b.WriteString(`<form method="post" action="` + action + `"><input type="hidden" name="action" value="start"><p><button type="submit">Start Copy</button></p></form>`)
	}
	b.WriteString(`<table class="list"><tr><th>Name</th><th>From path</th><th>Which snaps</th><th>Current from</th><th>Progress</th><th></th></tr>`)
	for i, item := range job.Items {
		state := "Copying not started yet"
		if item.Finished != "" {
			state = item.Finished
		} else if job.Started {
			state = fmt.Sprintf("%d%%", item.Percent)
		}
		fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td><form method="post" action="%s"><input type="hidden" name="action" value="remove"><input type="hidden" name="index" value="%d"><button type="submit">Remove</button></form></td></tr>`,
			html.EscapeString(item.Name), html.EscapeString(item.From), html.EscapeString(item.Which), html.EscapeString(item.CurrentFrom), html.EscapeString(state), action, i)
	}
	b.WriteString(`</table>`)
	if job.Done {
		b.WriteString(`<p>Copy completed ok</p>`)
	} else if !job.Started {
		b.WriteString(`<p>Copying not started yet; click Start Copy to start</p>`)
	}
	return b.String()
}
