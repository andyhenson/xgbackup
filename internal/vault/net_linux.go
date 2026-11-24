//go:build linux

package vault

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strings"

	"github.com/xgbackup/xgbackup/internal/config"
)

func SetAddress(addr, prefix, gateway, dns string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	ip, err := netip.ParseAddr(addr)
	if err != nil {
		return fmt.Errorf("address: %w", err)
	}
	var bits int
	if _, err := fmt.Sscanf(prefix, "%d", &bits); err != nil || bits < 0 || bits > 128 {
		return fmt.Errorf("prefix must be a number")
	}
	if _, err := netip.ParseAddr(gateway); err != nil {
		return fmt.Errorf("gateway: %w", err)
	}
	if _, err := netip.ParseAddr(dns); err != nil {
		return fmt.Errorf("dns: %w", err)
	}
	body, err := json.Marshal(map[string]string{
		"address": ip.String(), "prefix": prefix, "gateway": gateway, "dns": dns,
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll("/etc/xgbackup", 0o755); err != nil {
		return err
	}
	if err := os.WriteFile("/etc/xgbackup/network.json", append(body, '\n'), 0o644); err != nil {
		return err
	}
	if st, err := os.Stat("/etc/xgbackup/set-ip"); err == nil && !st.IsDir() {
		return run("/etc/xgbackup/set-ip", ip.String(), prefix, gateway, dns)
	}
	if _, err := exec.LookPath("nmcli"); err == nil {
		iface, err := defaultIface()
		if err != nil {
			return err
		}
		return run("nmcli", "con", "mod", iface, "ipv4.method", "manual", "ipv4.addresses", ip.String()+"/"+prefix, "ipv4.gateway", gateway, "ipv4.dns", dns)
	}
	iface, err := defaultIface()
	if err != nil {
		return err
	}
	text := fmt.Sprintf("auto %s\niface %s inet static\n    address %s/%s\n    gateway %s\n    dns-nameservers %s\n", iface, iface, ip, prefix, gateway, dns)
	if err := os.WriteFile("/etc/network/interfaces.d/xgbackup", []byte(text), 0o644); err != nil {
		return err
	}
	fmt.Printf("address %s/%s via %s on %s\n", ip, prefix, gateway, iface)
	return nil
}

func defaultIface() (string, error) {
	out, err := output("ip", "route", "show", "default")
	if err != nil {
		return "", err
	}
	fields := strings.Fields(out)
	for i, field := range fields {
		if field == "dev" && i+1 < len(fields) {
			return fields[i+1], nil
		}
	}
	return "", fmt.Errorf("no default route")
}

func SetWebAllow(cidrs []string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	for _, cidr := range cidrs {
		if !allowsAny(cidr) {
			if _, err := netip.ParsePrefix(cidr); err != nil {
				return fmt.Errorf("network %s: %w", cidr, err)
			}
		}
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	if cfg.Web.Listen == "" {
		cfg.Web.Listen = "0.0.0.0:443"
	}
	cfg.Web.AllowCIDR = cidrs
	if len(cidrs) == 0 {
		cfg.Web.AllowMode = "any"
	} else {
		cfg.Web.AllowMode = "custom"
	}
	cfg.UI.WebFilter = cfg.Web.AllowMode
	if err := config.Save(config.ConfigPath, cfg); err != nil {
		return err
	}
	if len(cidrs) == 0 {
		fmt.Println("web allow any")
	} else {
		fmt.Printf("web allow %s\n", strings.Join(cidrs, ", "))
	}
	_ = run("systemctl", "try-restart", "xgbackup-web.service")
	return nil
}

func allowsAny(cidr string) bool {
	switch strings.TrimSpace(cidr) {
	case "", "any", "0.0.0.0/0", "::/0":
		return true
	default:
		return false
	}
}

func LocallyManaged() bool {
	st, err := os.Stat("/etc/xgbackup/set-ip")
	return err == nil && !st.IsDir()
}

// NetInfo is what the network page shows.
type NetInfo struct {
	Address string
	Prefix  string
	Gateway string
	DNS     string
	Iface   string
	DHCP    bool
	Managed bool
	Ifaces  []string
}

func ReadNet() (NetInfo, error) {
	info := NetInfo{Managed: LocallyManaged()}
	ifaces, err := physicalIfaces()
	if err != nil {
		return info, err
	}
	info.Ifaces = ifaces
	iface, err := defaultIface()
	if err != nil {
		return info, nil
	}
	info.Iface = iface
	out, err := output("ip", "-4", "-o", "addr", "show", "dev", iface)
	if err == nil {
		fields := strings.Fields(out)
		for i, field := range fields {
			if field == "inet" && i+1 < len(fields) {
				addr, pref, _ := strings.Cut(fields[i+1], "/")
				info.Address = addr
				info.Prefix = pref
				break
			}
		}
	}
	route, err := output("ip", "route", "show", "default")
	if err == nil {
		fields := strings.Fields(route)
		for i, field := range fields {
			if field == "via" && i+1 < len(fields) {
				info.Gateway = fields[i+1]
				break
			}
		}
	}
	info.DNS = currentDNS(iface)
	info.DHCP = dhcpOn(iface)
	return info, nil
}

func physicalIfaces() ([]string, error) {
	entries, err := os.ReadDir("/sys/class/net")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		switch {
		case name == "lo", strings.HasPrefix(name, "veth"), strings.HasPrefix(name, "docker"),
			strings.HasPrefix(name, "br-"), strings.HasPrefix(name, "virbr"),
			strings.HasPrefix(name, "wg"), strings.HasPrefix(name, "tun"), strings.HasPrefix(name, "tap"):
			continue
		}
		if _, err := os.Stat("/sys/class/net/" + name + "/device"); err != nil {
			continue
		}
		out = append(out, name)
	}
	sortStrings(out)
	return out, nil
}

func sortStrings(items []string) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j] < items[j-1]; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

func currentDNS(iface string) string {
	if out, err := output("resolvectl", "dns", iface); err == nil {
		for _, field := range strings.Fields(out) {
			if ip, err := netip.ParseAddr(field); err == nil && !ip.IsLoopback() {
				return ip.String()
			}
		}
	}
	data, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "nameserver" {
			if ip, err := netip.ParseAddr(fields[1]); err == nil && !ip.IsLoopback() {
				return ip.String()
			}
		}
	}
	return ""
}

func dhcpOn(iface string) bool {
	if _, err := exec.LookPath("nmcli"); err == nil {
		for _, name := range []string{iface, "xgbackup-bond"} {
			out, err := output("nmcli", "-g", "ipv4.method", "con", "show", name)
			if err == nil && strings.TrimSpace(out) == "auto" {
				return true
			}
		}
	}
	for _, path := range []string{"/etc/network/interfaces.d/xgbackup", "/etc/network/interfaces.d/xgbackup-bond"} {
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), "inet dhcp") {
			return true
		}
	}
	return false
}

// ApplyNet sets DHCP or a static address. Bonding runs only when asked.
// A machine with /etc/xgbackup/set-ip keeps that program in charge.
func ApplyNet(dhcp, bond bool, addr, prefix, gateway, dns string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if LocallyManaged() {
		return fmt.Errorf("this machine's address is set by /etc/xgbackup/set-ip")
	}
	iface, err := defaultIface()
	con := iface
	if bond {
		ifaces, err := physicalIfaces()
		if err != nil {
			return err
		}
		if len(ifaces) < 2 {
			return fmt.Errorf("bonding needs two network interfaces")
		}
		if err := createBond(ifaces); err != nil {
			return err
		}
		iface = "bond0"
		con = "xgbackup-bond"
		if _, lookErr := exec.LookPath("nmcli"); lookErr != nil {
			con = "bond0"
		}
	} else if err != nil {
		return err
	}
	if dhcp {
		return setDHCP(iface, con)
	}
	ip, err := netip.ParseAddr(addr)
	if err != nil {
		return fmt.Errorf("address: %w", err)
	}
	var bits int
	if _, err := fmt.Sscanf(prefix, "%d", &bits); err != nil || bits < 0 || bits > 128 {
		return fmt.Errorf("prefix must be a number")
	}
	if _, err := netip.ParseAddr(gateway); err != nil {
		return fmt.Errorf("gateway: %w", err)
	}
	if _, err := netip.ParseAddr(dns); err != nil {
		return fmt.Errorf("dns: %w", err)
	}
	if err := writeNetJSON(ip.String(), prefix, gateway, dns); err != nil {
		return err
	}
	return applyManual(iface, con, ip.String(), prefix, gateway, dns)
}

func writeNetJSON(addr, prefix, gateway, dns string) error {
	body, err := json.Marshal(map[string]string{
		"address": addr, "prefix": prefix, "gateway": gateway, "dns": dns,
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll("/etc/xgbackup", 0o755); err != nil {
		return err
	}
	return os.WriteFile("/etc/xgbackup/network.json", append(body, '\n'), 0o644)
}

func createBond(ifaces []string) error {
	if _, err := exec.LookPath("nmcli"); err == nil {
		_ = run("nmcli", "con", "delete", "xgbackup-bond")
		if err := run("nmcli", "con", "add", "type", "bond", "ifname", "bond0", "con-name", "xgbackup-bond", "bond.options", "mode=active-backup,miimon=100"); err != nil {
			return err
		}
		for _, iface := range ifaces {
			_ = run("nmcli", "con", "delete", "xgbackup-bond-"+iface)
			if err := run("nmcli", "con", "add", "type", "ethernet", "ifname", iface, "con-name", "xgbackup-bond-"+iface, "master", "xgbackup-bond"); err != nil {
				return err
			}
		}
		return nil
	}
	text := fmt.Sprintf("auto bond0\niface bond0 inet manual\n    bond-slaves %s\n    bond-mode active-backup\n    bond-miimon 100\n", strings.Join(ifaces, " "))
	return os.WriteFile("/etc/network/interfaces.d/xgbackup-bond", []byte(text), 0o644)
}

func setDHCP(iface, con string) error {
	if _, err := exec.LookPath("nmcli"); err == nil {
		if err := run("nmcli", "con", "mod", con, "ipv4.method", "auto"); err != nil {
			return err
		}
		return run("nmcli", "con", "up", con)
	}
	text := fmt.Sprintf("auto %s\niface %s inet dhcp\n", iface, iface)
	if err := os.WriteFile("/etc/network/interfaces.d/xgbackup", []byte(text), 0o644); err != nil {
		return err
	}
	_ = run("ifdown", iface)
	return run("ifup", iface)
}

func applyManual(iface, con, addr, prefix, gateway, dns string) error {
	if _, err := exec.LookPath("nmcli"); err == nil {
		if err := run("nmcli", "con", "mod", con, "ipv4.method", "manual", "ipv4.addresses", addr+"/"+prefix, "ipv4.gateway", gateway, "ipv4.dns", dns); err != nil {
			return err
		}
		return run("nmcli", "con", "up", con)
	}
	text := fmt.Sprintf("auto %s\niface %s inet static\n    address %s/%s\n    gateway %s\n    dns-nameservers %s\n", iface, iface, addr, prefix, gateway, dns)
	if err := os.WriteFile("/etc/network/interfaces.d/xgbackup", []byte(text), 0o644); err != nil {
		return err
	}
	_ = run("ifdown", iface)
	return run("ifup", iface)
}
