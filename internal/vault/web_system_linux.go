//go:build linux

package vault

import (
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/xgbackup/xgbackup/internal/config"
)

func (s *webServer) securityPage(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		if r.FormValue("action") != "secure" {
			http.Error(w, "unknown action", http.StatusBadRequest)
			return
		}
		users, err := SetSecureMode()
		msg := "Secure mode is on. This cannot be undone."
		if err != nil {
			msg = err.Error()
		}
		if len(users) > 0 {
			msg += " These users still have sudo: " + strings.Join(users, ", ") + "."
		}
		s.cfg.Security = config.SecuritySecure
		s.page(w, r, s.tr(r, "nav.security"), `<p>`+html.EscapeString(msg)+`</p>`)
		return
	}
	level, _ := SecurityLevel()
	label := "User managed"
	if level == config.SecuritySecure {
		label = "Secure"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<p>Security level: %s</p>`, html.EscapeString(label))
	users, _ := SudoUsers()
	if len(users) > 0 {
		fmt.Fprintf(&b, `<p>These users have sudo: %s.</p>`, html.EscapeString(strings.Join(users, ", ")))
	}
	if level != config.SecuritySecure {
		fmt.Fprintf(&b, `<form method="post" action="%s"><input type="hidden" name="action" value="secure"><p>Set Secure Mode cannot be undone. It locks root login, enforces AppArmor, and makes the menu the admin shell.</p><p><button type="submit">Set Secure Mode</button></p></form>`, html.EscapeString(s.href(r, "/security")))
	}
	s.page(w, r, s.tr(r, "nav.security"), b.String())
}

func (s *webServer) powerPage(w http.ResponseWriter, r *http.Request, kind string) {
	title := s.tr(r, "nav.reboot")
	if kind == "poweroff" {
		title = s.tr(r, "nav.poweroff")
	}
	if r.Method == http.MethodPost {
		if r.FormValue("confirm") != "yes" {
			s.page(w, r, title, `<p>Confirmation is required.</p>`)
			return
		}
		var err error
		if kind == "poweroff" {
			err = Poweroff()
		} else {
			err = Reboot()
		}
		if err != nil {
			s.page(w, r, title, `<p>`+html.EscapeString(err.Error())+`</p>`)
			return
		}
		s.page(w, r, title, `<p>The machine is going down.</p>`)
		return
	}
	body := `<form method="post" action="` + html.EscapeString(s.href(r, "/"+kind)) + `"><p><label class="choice"><input type="checkbox" name="confirm" value="yes"> Confirm</label></p><p><button type="submit">` + html.EscapeString(title) + `</button></p></form>`
	s.page(w, r, title, body)
}
