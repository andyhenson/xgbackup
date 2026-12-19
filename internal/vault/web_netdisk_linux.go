//go:build linux

package vault

import (
	"fmt"
	"html"
	"net/http"
	"strings"
)

func (s *webServer) networkPage(w http.ResponseWriter, r *http.Request) {
	info, err := ReadNet()
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	editing := r.URL.Query().Get("edit") == "1"
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		dhcp := r.FormValue("dhcp") == "yes"
		bond := r.FormValue("bond") == "yes"
		if err := ApplyNet(dhcp, bond, strings.TrimSpace(r.FormValue("address")), strings.TrimSpace(r.FormValue("prefix")), strings.TrimSpace(r.FormValue("gateway")), strings.TrimSpace(r.FormValue("dns"))); err != nil {
			msg = err.Error()
			editing = true
		} else {
			http.Redirect(w, r, s.href(r, "/network"), http.StatusSeeOther)
			return
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<h2>%s</h2>`, html.EscapeString(s.tr(r, "btn.network")))
	if msg != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(msg))
	}
	dhcp := s.tr(r, "drop.off")
	if info.DHCP {
		dhcp = s.tr(r, "drop.on")
	}
	fmt.Fprintf(&b, `<div class="box"><p>%s: %s/%s</p><p>%s: %s</p><p>%s: %s</p><p>%s: %s</p></div>`,
		html.EscapeString(s.tr(r, "net.address")), html.EscapeString(info.Address), html.EscapeString(info.Prefix),
		html.EscapeString(s.tr(r, "net.gateway")), html.EscapeString(info.Gateway),
		html.EscapeString(s.tr(r, "net.dns")), html.EscapeString(info.DNS),
		html.EscapeString(s.tr(r, "net.dhcp")), html.EscapeString(dhcp))
	if info.Managed {
		fmt.Fprintf(&b, `<p><button type="button" disabled>%s</button></p><p>%s</p>`, html.EscapeString(s.tr(r, "drop.edit")), html.EscapeString(s.tr(r, "net.locked")))
	} else if !editing {
		fmt.Fprintf(&b, `<p><a href="%s">%s</a></p>`, html.EscapeString(s.href(r, "/network")+"?edit=1"), html.EscapeString(s.tr(r, "drop.edit")))
	} else {
		fmt.Fprintf(&b, `<div class="box"><form method="post" action="%s" onsubmit="return this.bond &amp;&amp; this.bond.checked ? confirm('%s') : true">`, html.EscapeString(s.href(r, "/network")), html.EscapeString(s.tr(r, "net.bondconfirm")))
		mark := ""
		if info.DHCP {
			mark = " checked"
		}
		fmt.Fprintf(&b, `<p><label class="choice"><input type="checkbox" name="dhcp" value="yes"%s> %s</label></p>`, mark, html.EscapeString(s.tr(r, "net.dhcp")))
		fmt.Fprintf(&b, `<p>%s <input name="address" value="%s"></p>`, html.EscapeString(s.tr(r, "net.address")), html.EscapeString(info.Address))
		fmt.Fprintf(&b, `<p>%s <input name="prefix" value="%s" size="4"></p>`, html.EscapeString(s.tr(r, "net.prefix")), html.EscapeString(info.Prefix))
		fmt.Fprintf(&b, `<p>%s <input name="gateway" value="%s"></p>`, html.EscapeString(s.tr(r, "net.gateway")), html.EscapeString(info.Gateway))
		fmt.Fprintf(&b, `<p>%s <input name="dns" value="%s"></p>`, html.EscapeString(s.tr(r, "net.dns")), html.EscapeString(info.DNS))
		if len(info.Ifaces) > 1 {
			fmt.Fprintf(&b, `<p><label class="choice"><input type="checkbox" name="bond" value="yes"> %s (%s)</label></p>`, html.EscapeString(s.tr(r, "net.bond")), html.EscapeString(strings.Join(info.Ifaces, ", ")))
		}
		fmt.Fprintf(&b, `<p><button type="submit">%s</button></p></form></div>`, html.EscapeString(s.tr(r, "filter.save")))
	}
	b.WriteString(s.back(r, "/"))
	s.page(w, r, s.tr(r, "btn.network"), b.String())
}

func (s *webServer) disksPage(w http.ResponseWriter, r *http.Request) {
	msg := ""
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		var err error
		switch r.FormValue("action") {
		case "create":
			err = Init(r.FormValue("device"))
		case "add":
			err = AddPoolDevice(s.cfg.Pool, r.FormValue("device"))
		case "replace":
			err = ReplacePoolDevice(s.cfg.Pool, r.FormValue("old"), r.FormValue("device"))
		default:
			err = fmt.Errorf("unknown disk action")
		}
		if err != nil {
			msg = err.Error()
		} else {
			http.Redirect(w, r, s.href(r, "/disks"), http.StatusSeeOther)
			return
		}
	}
	rows, err := ListBlock(s.cfg.Pool)
	if err != nil && msg == "" {
		msg = err.Error()
	}
	ready := PoolIsBtrfs(s.cfg.Pool)
	var b strings.Builder
	fmt.Fprintf(&b, `<h2>%s</h2>`, html.EscapeString(s.tr(r, "btn.disks")))
	if msg != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(msg))
	}
	if ready {
		usage, err := PoolUsage(s.cfg.Pool)
		if err != nil {
			fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(err.Error()))
		} else {
			fmt.Fprintf(&b, `<div class="box"><pre>%s</pre></div>`, html.EscapeString(usage))
		}
		devs, _ := PoolDevices(s.cfg.Pool)
		s.diskPicker(&b, r, "add", s.tr(r, "disk.add"), rows, devs, false)
		s.diskPicker(&b, r, "replace", s.tr(r, "disk.replace"), rows, devs, true)
	} else {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(s.tr(r, "disk.none")))
		s.diskPicker(&b, r, "create", s.tr(r, "disk.create"), rows, nil, false)
	}
	b.WriteString(s.back(r, "/"))
	s.page(w, r, s.tr(r, "btn.disks"), b.String())
}

func (s *webServer) diskPicker(b *strings.Builder, r *http.Request, action, label string, rows []BlockVolume, current []string, replace bool) {
	fmt.Fprintf(b, `<div class="box"><h3>%s</h3><form method="post" action="%s" onsubmit="return confirm('%s')"><input type="hidden" name="action" value="%s">`,
		html.EscapeString(label), html.EscapeString(s.href(r, "/disks")), html.EscapeString(s.tr(r, "disk.confirm")), html.EscapeString(action))
	if replace && len(current) > 0 {
		fmt.Fprintf(b, `<p>%s <select name="old">`, html.EscapeString(s.tr(r, "disk.old")))
		for _, dev := range current {
			fmt.Fprintf(b, `<option value="%s">%s</option>`, html.EscapeString(dev), html.EscapeString(dev))
		}
		b.WriteString(`</select></p>`)
	}
	b.WriteString(`<table class="list"><tr><th></th><th>Device</th><th>Size</th><th>Type</th><th>Filesystem</th><th>Mount</th></tr>`)
	for _, row := range rows {
		if row.Grey {
			fmt.Fprintf(b, `<tr class="grey"><td></td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>`,
				html.EscapeString(row.Path), html.EscapeString(row.Size), html.EscapeString(row.Type), html.EscapeString(row.FSType), html.EscapeString(row.Mount))
			continue
		}
		fmt.Fprintf(b, `<tr><td><input type="radio" name="device" value="%s"></td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>`,
			html.EscapeString(row.Path), html.EscapeString(row.Path), html.EscapeString(row.Size), html.EscapeString(row.Type), html.EscapeString(row.FSType), html.EscapeString(row.Mount))
	}
	fmt.Fprintf(b, `</table><p><button type="submit">%s</button></p></form></div>`, html.EscapeString(label))
}
