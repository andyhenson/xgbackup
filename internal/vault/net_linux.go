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
