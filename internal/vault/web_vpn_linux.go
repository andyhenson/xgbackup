//go:build linux

package vault

import (
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func (s *webServer) vpnPage(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil && r.Method == http.MethodPost && !strings.Contains(r.Header.Get("Content-Type"), "multipart") {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	edit := r.URL.Query().Get("edit")
	if edit == "" && r.Form != nil {
		edit = r.FormValue("edit")
	}
	if edit != "" {
		s.vpnEdit(w, r, edit)
		return
	}
	msg := ""
	if r.Method == http.MethodPost && r.FormValue("action") == "add" {
		kind := r.FormValue("type")
		name := strings.TrimSpace(r.FormValue("name"))
		if err := AddVPN(name, kind); err != nil {
			msg = err.Error()
		} else {
			http.Redirect(w, r, s.href(r, "/vpn")+"?edit="+url.QueryEscape(name), http.StatusSeeOther)
			return
		}
	}
	list, err := ListVPN()
	if err != nil && msg == "" {
		msg = err.Error()
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<h2>%s</h2>`, html.EscapeString(s.tr(r, "btn.vpn")))
	if msg != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(msg))
	}
	if len(list) == 0 {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(s.tr(r, "vpn.empty")))
	}
	for _, item := range list {
		state := s.tr(r, "drop.off")
		if item.Enabled {
			state = s.tr(r, "drop.on")
		}
		fmt.Fprintf(&b, `<p>%s (%s, %s) <a href="%s">%s</a></p>`, html.EscapeString(item.Name), html.EscapeString(item.Type), html.EscapeString(state),
			html.EscapeString(s.href(r, "/vpn")+"?edit="+url.QueryEscape(item.Name)), html.EscapeString(s.tr(r, "drop.edit")))
	}
	fmt.Fprintf(&b, `<div class="box"><form method="post" action="%s"><input type="hidden" name="action" value="add"><p>%s <input name="name" size="24"> %s <select name="type"><option value="wireguard">WireGuard</option><option value="openvpn">OpenVPN</option></select> <button type="submit">%s</button></p></form></div>`,
		html.EscapeString(s.href(r, "/vpn")), html.EscapeString(s.tr(r, "acct.name")), html.EscapeString(s.tr(r, "drop.type")), html.EscapeString(s.tr(r, "acct.add")))
	b.WriteString(s.back(r, "/"))
	s.page(w, r, s.tr(r, "btn.vpn"), b.String())
}

func (s *webServer) vpnEdit(w http.ResponseWriter, r *http.Request, name string) {
	profile, err := VPNByName(name)
	if err != nil {
		s.page(w, r, s.tr(r, "btn.vpn"), `<p>`+html.EscapeString(err.Error())+`</p>`+s.back(r, "/vpn"))
		return
	}
	msg := ""
	if r.Method == http.MethodPost {
		if strings.Contains(r.Header.Get("Content-Type"), "multipart") {
			if err := r.ParseMultipartForm(8 << 20); err != nil {
				http.Error(w, "bad form", http.StatusBadRequest)
				return
			}
		}
		switch r.FormValue("action") {
		case "generate":
			pub, err := GenerateWireGuard(name)
			if err != nil {
				msg = err.Error()
			} else {
				profile.PublicKey = pub
				msg = s.tr(r, "drop.saved")
			}
		case "save-wg":
			enable := r.FormValue("enabled") == "yes"
			next := profile
			next.Endpoint = strings.TrimSpace(r.FormValue("endpoint"))
			next.Address = strings.TrimSpace(r.FormValue("address"))
			next.AllowedIPs = strings.TrimSpace(r.FormValue("allowed"))
			next.PeerPublic = strings.TrimSpace(r.FormValue("peer"))
			if err := SaveWireGuard(next, enable); err != nil {
				msg = err.Error()
			} else {
				msg = s.tr(r, "drop.saved")
			}
		case "save-ovpn":
			enable := r.FormValue("enabled") == "yes"
			next := profile
			next.Server = strings.TrimSpace(r.FormValue("server"))
			next.Username = strings.TrimSpace(r.FormValue("username"))
			ovpn, _ := formFile(r, "ovpn")
			cert, _ := formFile(r, "cert")
			key, _ := formFile(r, "key")
			if err := SaveOpenVPN(next, ovpn, cert, key, r.FormValue("password"), enable); err != nil {
				msg = err.Error()
			} else {
				msg = s.tr(r, "drop.saved")
			}
		case "delete":
			if err := DeleteVPN(name); err != nil {
				msg = err.Error()
			} else {
				http.Redirect(w, r, s.href(r, "/vpn"), http.StatusSeeOther)
				return
			}
		}
		if again, err := VPNByName(name); err == nil {
			profile = again
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<h2>%s</h2>`, html.EscapeString(name))
	if msg != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(msg))
	}
	action := html.EscapeString(s.href(r, "/vpn") + "?edit=" + url.QueryEscape(name))
	if profile.Type == "wireguard" {
		if profile.PublicKey != "" {
			fmt.Fprintf(&b, `<p>%s</p><pre class="key">%s</pre>`, html.EscapeString(s.tr(r, "vpn.ourkey")), html.EscapeString(profile.PublicKey))
		}
		fmt.Fprintf(&b, `<form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="generate"><p><button type="submit">%s</button></p></form>`,
			action, html.EscapeString(name), html.EscapeString(s.tr(r, "vpn.generate")))
		on := ""
		if profile.Enabled {
			on = " checked"
		}
		fmt.Fprintf(&b, `<div class="box"><form method="post" action="%s"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="save-wg">`, action, html.EscapeString(name))
		fmt.Fprintf(&b, `<p>%s <input name="endpoint" value="%s" size="32"></p>`, html.EscapeString(s.tr(r, "vpn.endpoint")), html.EscapeString(profile.Endpoint))
		fmt.Fprintf(&b, `<p>%s <input name="address" value="%s" size="32"></p>`, html.EscapeString(s.tr(r, "vpn.address")), html.EscapeString(profile.Address))
		fmt.Fprintf(&b, `<p>%s <input name="allowed" value="%s" size="32"></p>`, html.EscapeString(s.tr(r, "vpn.allowed")), html.EscapeString(profile.AllowedIPs))
		fmt.Fprintf(&b, `<p>%s <input name="peer" value="%s" size="48"></p>`, html.EscapeString(s.tr(r, "vpn.peer")), html.EscapeString(profile.PeerPublic))
		fmt.Fprintf(&b, `<p><label class="choice"><input type="checkbox" name="enabled" value="yes"%s> %s</label></p>`, on, html.EscapeString(s.tr(r, "drop.enable")))
		fmt.Fprintf(&b, `<p><button type="submit">%s</button></p></form></div>`, html.EscapeString(s.tr(r, "filter.save")))
	} else {
		on := ""
		if profile.Enabled {
			on = " checked"
		}
		fmt.Fprintf(&b, `<div class="box"><form method="post" action="%s" enctype="multipart/form-data"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="save-ovpn">`, action, html.EscapeString(name))
		fmt.Fprintf(&b, `<p>%s <input type="file" name="ovpn"></p>`, html.EscapeString(s.tr(r, "vpn.ovpn")))
		fmt.Fprintf(&b, `<p>%s <input type="file" name="cert"></p>`, html.EscapeString(s.tr(r, "vpn.cert")))
		fmt.Fprintf(&b, `<p>%s <input type="file" name="key"></p>`, html.EscapeString(s.tr(r, "vpn.keyfile")))
		fmt.Fprintf(&b, `<p>%s <input name="username" value="%s"></p>`, html.EscapeString(s.tr(r, "vpn.user")), html.EscapeString(profile.Username))
		fmt.Fprintf(&b, `<p>%s <input name="password" type="password"></p>`, html.EscapeString(s.tr(r, "login.password")))
		fmt.Fprintf(&b, `<p>%s <input name="server" value="%s"></p>`, html.EscapeString(s.tr(r, "vpn.server")), html.EscapeString(profile.Server))
		fmt.Fprintf(&b, `<p><label class="choice"><input type="checkbox" name="enabled" value="yes"%s> %s</label></p>`, on, html.EscapeString(s.tr(r, "drop.enable")))
		fmt.Fprintf(&b, `<p><button type="submit">%s</button></p></form></div>`, html.EscapeString(s.tr(r, "filter.save")))
	}
	fmt.Fprintf(&b, `<form method="post" action="%s" onsubmit="return confirm('%s')"><input type="hidden" name="edit" value="%s"><input type="hidden" name="action" value="delete"><button type="submit">%s</button></form>`,
		action, html.EscapeString(s.tr(r, "vpn.confirm")), html.EscapeString(name), html.EscapeString(s.tr(r, "drop.delete")))
	b.WriteString(s.back(r, "/vpn"))
	s.page(w, r, s.tr(r, "btn.vpn"), b.String())
}

func formFile(r *http.Request, name string) ([]byte, error) {
	f, _, err := r.FormFile(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 1<<20))
}
