//go:build linux

package vault

import (
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"

	"github.com/xgbackup/xgbackup/internal/config"
	"github.com/xgbackup/xgbackup/internal/retain"
)

func (s *webServer) snapshotTable(w http.ResponseWriter, r *http.Request) {
	cfg, err := loadCfg()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(cfg.Groups) == 0 {
		cfg.Groups = config.Default("").Groups
	}
	var b strings.Builder
	for _, g := range cfg.Groups {
		names, err := listGroupSnapshots(s.cfg.Pool, g.Name)
		if err != nil {
			fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(err.Error()))
			continue
		}
		pol := g.Policy
		if pol.Frequency == "" {
			pol = config.DefaultPolicy()
		}
		marks := retain.Marks(names, retainPolicy(pol))
		hourly := pol.Frequency == "hourly"
		fmt.Fprintf(&b, `<h2>%s</h2><table class="list"><tr><th>Snapshot</th><th>Daily</th><th>Weekly</th><th>Monthly</th><th>Yearly</th>`, html.EscapeString(g.Name))
		if hourly {
			b.WriteString(`<th>Hourly</th>`)
		}
		b.WriteString(`<th>MB</th></tr>`)
		if len(names) == 0 {
			fmt.Fprintf(&b, `<tr><td colspan="6">%s</td></tr>`, html.EscapeString(s.tr(r, "view.empty")))
		}
		for _, name := range names {
			m := marks[name]
			fmt.Fprintf(&b, `<tr><td><a href="%s">%s</a></td><td>%s</td><td>%s</td><td>%s</td><td>%s</td>`,
				html.EscapeString(s.href(r, "/browse?snapshot="+name)), html.EscapeString(name),
				mark(m.Daily), mark(m.Weekly), mark(m.Monthly), mark(m.Yearly))
			if hourly {
				fmt.Fprintf(&b, `<td>%s</td>`, mark(m.Hourly))
			}
			fmt.Fprintf(&b, `<td>%s</td></tr>`, html.EscapeString(snapExclusiveMB(groupSnapshot(s.cfg.Pool, g.Name, name))))
		}
		b.WriteString(`</table>`)
	}
	s.page(w, r, s.tr(r, "btn.view"), b.String())
}

func mark(on bool) string {
	if on {
		return "Yes"
	}
	return ""
}

func snapExclusiveMB(path string) string {
	out, err := output("btrfs", "filesystem", "du", "-s", "--raw", path)
	if err != nil {
		return ""
	}
	var last []string
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			last = fields
		}
	}
	if len(last) < 2 {
		return ""
	}
	n, err := strconv.ParseFloat(last[1], 64)
	if err != nil || n < 0 {
		return ""
	}
	return strconv.FormatInt(int64(n/1024/1024), 10)
}
