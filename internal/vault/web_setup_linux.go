//go:build linux

package vault

import (
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/xgbackup/xgbackup/internal/config"
)

const upgradeTimer = "xgbackup-upgrade.timer"

func filterNets(mode string, custom []string) ([]string, error) {
	switch mode {
	case "disable", "any":
		return nil, nil
	case "localhost":
		return []string{"127.0.0.1/32", "::1/128"}, nil
	case "localhost_vpn":
		vpn, err := vpnNets()
		if err != nil {
			return nil, err
		}
		return append([]string{"127.0.0.1/32", "::1/128"}, vpn...), nil
	case "lan_vpn":
		lan, err := lanNets()
		if err != nil {
			return nil, err
		}
		vpn, err := vpnNets()
		if err != nil {
			return nil, err
		}
		return append(lan, vpn...), nil
	case "custom":
		var out []string
		for _, item := range custom {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			if _, err := netip.ParsePrefix(item); err != nil {
				return nil, fmt.Errorf("network %s: %w", item, err)
			}
			out = append(out, item)
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("custom list is empty")
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unknown filter %s", mode)
	}
}

func lanNets() ([]string, error) {
	iface, err := defaultIface()
	if err != nil {
		return nil, err
	}
	return ifaceNets(iface)
}

func vpnNets() ([]string, error) {
	out, err := output("ip", "-o", "link", "show")
	if err != nil {
		return nil, err
	}
	var nets []string
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimSuffix(fields[1], ":")
		if !strings.HasPrefix(name, "wg") {
			continue
		}
		found, err := ifaceNets(name)
		if err != nil {
			return nil, err
		}
		nets = append(nets, found...)
	}
	return nets, nil
}

func ifaceNets(iface string) ([]string, error) {
	out, err := output("ip", "-o", "addr", "show", "dev", iface)
	if err != nil {
		return nil, err
	}
	var nets []string
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		for i, field := range fields {
			if field == "inet" || field == "inet6" {
				if i+1 < len(fields) {
					nets = append(nets, fields[i+1])
				}
			}
		}
	}
	if len(nets) == 0 {
		return nil, fmt.Errorf("no address on %s", iface)
	}
	return nets, nil
}

func ipAllowed(cidrs []string, host string) bool {
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	for _, cidr := range cidrs {
		prefix, err := netip.ParsePrefix(cidr)
		if err != nil {
			continue
		}
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func clientHost(remote string) string {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return remote
	}
	return host
}

func (s *webServer) saveWebFilter(mode string, cidrs []string) error {
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	cfg.Web.AllowMode = mode
	cfg.Web.AllowCIDR = cidrs
	cfg.UI.WebFilter = mode
	if cfg.Web.Listen == "" {
		cfg.Web.Listen = "0.0.0.0:443"
	}
	if err := config.Save(config.ConfigPath, cfg); err != nil {
		return err
	}
	s.cfg = cfg
	s.web = cfg.EffectiveWeb()
	return nil
}

func (s *webServer) saveSMBFilter(mode string, cidrs []string) error {
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	cfg.SMBAllowMode = mode
	cfg.SMBAllow = cidrs
	cfg.UI.SMBFilter = mode
	if err := config.Save(config.ConfigPath, cfg); err != nil {
		return err
	}
	s.cfg = cfg
	return SyncSamba()
}

func currentZone() (string, error) {
	out, err := output("timedatectl", "show", "-p", "Timezone", "--value")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func setZone(name string) error {
	out, err := output("timedatectl", "list-timezones")
	if err != nil {
		return err
	}
	ok := false
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == name {
			ok = true
			break
		}
	}
	if !ok {
		return fmt.Errorf("unknown timezone %s", name)
	}
	return run("timedatectl", "set-timezone", name)
}

func listZones() ([]string, error) {
	out, err := output("timedatectl", "list-timezones")
	if err != nil {
		return nil, err
	}
	var zones []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			zones = append(zones, line)
		}
	}
	return zones, nil
}

func ntpServer() string {
	data, err := os.ReadFile("/etc/systemd/timesyncd.conf")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "NTP=") {
			return strings.TrimSpace(strings.TrimPrefix(line, "NTP="))
		}
	}
	return ""
}

func saveNTP(server string) error {
	server = strings.TrimSpace(server)
	if server == "" {
		return fmt.Errorf("NTP server is empty")
	}
	body := "# written by xgbackup\n[Time]\nNTP=" + server + "\n"
	if err := os.WriteFile("/etc/systemd/timesyncd.conf", []byte(body), 0o644); err != nil {
		return err
	}
	_ = run("timedatectl", "set-ntp", "true")
	return run("systemctl", "restart", "systemd-timesyncd")
}

func applySnapshotSchedule(mode, when string) error {
	when, err := clock(when)
	if err != nil && mode != "off" {
		return err
	}
	switch mode {
	case "off":
		for _, name := range []string{"hourly", "daily", "weekly", "monthly", "yearly"} {
			_ = run("systemctl", "disable", "--now", "xgbackup-snapshot-"+name+".timer")
		}
		return nil
	case "nightly":
		if err := timerAt("xgbackup-snapshot-daily.timer", "*-*-* "+when+":00", ""); err != nil {
			return err
		}
		if err := timerAt("xgbackup-snapshot-weekly.timer", "Sun *-*-* "+when+":00", ""); err != nil {
			return err
		}
		if err := timerAt("xgbackup-snapshot-monthly.timer", "*-*-01 "+when+":00", ""); err != nil {
			return err
		}
		if err := timerAt("xgbackup-snapshot-yearly.timer", "*-01-01 "+when+":00", ""); err != nil {
			return err
		}
		if err := run("systemctl", "daemon-reload"); err != nil {
			return err
		}
		_ = run("systemctl", "disable", "--now", "xgbackup-snapshot-hourly.timer")
		for _, name := range []string{"daily", "weekly", "monthly", "yearly"} {
			if err := run("systemctl", "enable", "--now", "xgbackup-snapshot-"+name+".timer"); err != nil {
				return err
			}
		}
		return nil
	case "hourly":
		minute := "00"
		if len(when) >= 5 {
			minute = when[3:5]
		}
		if err := timerAt("xgbackup-snapshot-hourly.timer", "*-*-* *:"+minute+":00", ""); err != nil {
			return err
		}
		if err := run("systemctl", "daemon-reload"); err != nil {
			return err
		}
		if err := run("systemctl", "enable", "--now", "xgbackup-snapshot-hourly.timer"); err != nil {
			return err
		}
		for _, name := range []string{"daily", "weekly", "monthly", "yearly"} {
			_ = run("systemctl", "disable", "--now", "xgbackup-snapshot-"+name+".timer")
		}
		return nil
	default:
		return fmt.Errorf("unknown snapshot mode %s", mode)
	}
}

func applyUpgradeSchedule(mode, when, day string) error {
	when, err := clock(when)
	if err != nil && mode != "off" {
		return err
	}
	switch mode {
	case "off":
		return run("systemctl", "disable", "--now", upgradeTimer)
	case "nightly":
		if err := timerAt(upgradeTimer, "*-*-* "+when+":00", "RandomizedDelaySec=90m"); err != nil {
			return err
		}
	case "weekly":
		if !validDay(day) {
			return fmt.Errorf("unknown day %s", day)
		}
		if err := timerAt(upgradeTimer, day+" *-*-* "+when+":00", "RandomizedDelaySec=90m"); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown upgrade mode %s", mode)
	}
	if err := run("systemctl", "daemon-reload"); err != nil {
		return err
	}
	return run("systemctl", "enable", "--now", upgradeTimer)
}

func timerAt(unit, calendar, extra string) error {
	dir := "/etc/systemd/system/" + unit + ".d"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	body := "[Timer]\nOnCalendar=\nOnCalendar=" + calendar + "\n"
	if extra != "" {
		body += extra + "\n"
	}
	if err := os.WriteFile(dir+"/schedule.conf", []byte(body), 0o644); err != nil {
		return err
	}
	return nil
}

func clock(value string) (string, error) {
	value = strings.TrimSpace(value)
	parsed, err := time.Parse("15:04", value)
	if err != nil {
		return "", fmt.Errorf("time must be HH:MM")
	}
	return parsed.Format("15:04"), nil
}

func windowEnd(start string) string {
	parsed, err := time.Parse("15:04", start)
	if err != nil {
		return start
	}
	return parsed.Add(2 * time.Hour).Format("15:04")
}

func validDay(day string) bool {
	switch day {
	case "Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun":
		return true
	default:
		return false
	}
}

func (s *webServer) saveUI(fn func(*config.Config)) error {
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	fn(&cfg)
	if err := config.Save(config.ConfigPath, cfg); err != nil {
		return err
	}
	s.cfg = cfg
	s.web = cfg.EffectiveWeb()
	return nil
}
