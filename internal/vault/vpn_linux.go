//go:build linux

package vault

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const vpnPath = "/etc/xgbackup/vpn.json"

// VPNProfile is one WireGuard peer or OpenVPN client.
type VPNProfile struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Enabled    bool   `json:"enabled"`
	Endpoint   string `json:"endpoint,omitempty"`
	Address    string `json:"address,omitempty"`
	AllowedIPs string `json:"allowed_ips,omitempty"`
	PeerPublic string `json:"peer_public,omitempty"`
	PublicKey  string `json:"public_key,omitempty"`
	Server     string `json:"server,omitempty"`
	Username   string `json:"username,omitempty"`
}

type vpnFile struct {
	Profiles []VPNProfile `json:"profiles"`
}

func loadVPN() (vpnFile, error) {
	data, err := os.ReadFile(vpnPath)
	if err != nil {
		if os.IsNotExist(err) {
			return vpnFile{}, nil
		}
		return vpnFile{}, err
	}
	var file vpnFile
	if err := json.Unmarshal(data, &file); err != nil {
		return vpnFile{}, err
	}
	return file, nil
}

func saveVPN(file vpnFile) error {
	if file.Profiles == nil {
		file.Profiles = []VPNProfile{}
	}
	if err := os.MkdirAll(filepath.Dir(vpnPath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	tmp := vpnPath + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, vpnPath)
}

func ListVPN() ([]VPNProfile, error) {
	file, err := loadVPN()
	if err != nil {
		return nil, err
	}
	return file.Profiles, nil
}

func VPNByName(name string) (VPNProfile, error) {
	file, err := loadVPN()
	if err != nil {
		return VPNProfile{}, err
	}
	for _, item := range file.Profiles {
		if item.Name == name {
			return item, nil
		}
	}
	return VPNProfile{}, fmt.Errorf("no VPN %s", name)
}

func AddVPN(name, kind string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if err := validateClient(name); err != nil {
		return err
	}
	if kind != "wireguard" && kind != "openvpn" {
		return fmt.Errorf("VPN type must be WireGuard or OpenVPN")
	}
	file, err := loadVPN()
	if err != nil {
		return err
	}
	for _, item := range file.Profiles {
		if item.Name == name {
			return fmt.Errorf("VPN %s already exists", name)
		}
	}
	file.Profiles = append(file.Profiles, VPNProfile{Name: name, Type: kind, Enabled: false})
	return saveVPN(file)
}

func DeleteVPN(name string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if err := validateClient(name); err != nil {
		return err
	}
	file, err := loadVPN()
	if err != nil {
		return err
	}
	next := file.Profiles[:0]
	found := false
	var kind string
	for _, item := range file.Profiles {
		if item.Name == name {
			found = true
			kind = item.Type
			continue
		}
		next = append(next, item)
	}
	if !found {
		return fmt.Errorf("no VPN %s", name)
	}
	file.Profiles = next
	if err := saveVPN(file); err != nil {
		return err
	}
	_ = setVPNUnit(kind, name, false)
	if kind == "wireguard" {
		_ = os.Remove("/etc/wireguard/" + name + ".conf")
	} else {
		dir := "/etc/openvpn/client"
		for _, ext := range []string{".conf", ".crt", ".key", ".auth"} {
			_ = os.Remove(filepath.Join(dir, name+ext))
		}
	}
	return nil
}

func GenerateWireGuard(name string) (string, error) {
	if err := requireRoot(); err != nil {
		return "", err
	}
	if _, err := VPNByName(name); err != nil {
		return "", err
	}
	if _, err := os.Stat("/usr/bin/wg"); err != nil {
		return "", fmt.Errorf("wireguard-tools is not installed")
	}
	priv, err := output("wg", "genkey")
	if err != nil {
		return "", err
	}
	priv = strings.TrimSpace(priv)
	cmd := exec.Command("wg", "pubkey")
	cmd.Stdin = strings.NewReader(priv + "\n")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("wg pubkey: %s", err)
	}
	pub := strings.TrimSpace(string(out))
	if err := os.MkdirAll("/etc/wireguard", 0o700); err != nil {
		return "", err
	}
	profile, err := VPNByName(name)
	if err != nil {
		return "", err
	}
	profile.PublicKey = pub
	body := wgConf(priv, profile)
	if err := os.WriteFile("/etc/wireguard/"+name+".conf", []byte(body), 0o600); err != nil {
		return "", err
	}
	if err := updateVPN(profile); err != nil {
		return "", err
	}
	return pub, nil
}

func SaveWireGuard(profile VPNProfile, enable bool) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if err := validateClient(profile.Name); err != nil {
		return err
	}
	current, err := VPNByName(profile.Name)
	if err != nil {
		return err
	}
	if current.Type != "wireguard" {
		return fmt.Errorf("%s is not WireGuard", profile.Name)
	}
	if err := checkCIDRList(profile.Address); err != nil {
		return fmt.Errorf("internal address: %w", err)
	}
	if err := checkCIDRList(profile.AllowedIPs); err != nil {
		return fmt.Errorf("allowed addresses: %w", err)
	}
	if !endpointOK(profile.Endpoint) {
		return fmt.Errorf("remote address must look like host:51820")
	}
	if !wgKeyOK(profile.PeerPublic) {
		return fmt.Errorf("peer public key is not a WireGuard key")
	}
	priv, err := wgPrivate(profile.Name)
	if err != nil {
		return fmt.Errorf("generate a key pair first")
	}
	profile.Type = "wireguard"
	profile.Enabled = enable
	profile.PublicKey = current.PublicKey
	body := wgConf(priv, profile)
	if err := os.MkdirAll("/etc/wireguard", 0o700); err != nil {
		return err
	}
	if err := os.WriteFile("/etc/wireguard/"+profile.Name+".conf", []byte(body), 0o600); err != nil {
		return err
	}
	if err := updateVPN(profile); err != nil {
		return err
	}
	return setVPNUnit("wireguard", profile.Name, enable)
}

func wgConf(priv string, profile VPNProfile) string {
	var b strings.Builder
	b.WriteString("[Interface]\n")
	fmt.Fprintf(&b, "PrivateKey = %s\n", strings.TrimSpace(priv))
	if profile.Address != "" {
		fmt.Fprintf(&b, "Address = %s\n", profile.Address)
	}
	b.WriteString("\n[Peer]\n")
	if profile.PeerPublic != "" {
		fmt.Fprintf(&b, "PublicKey = %s\n", profile.PeerPublic)
	}
	if profile.Endpoint != "" {
		fmt.Fprintf(&b, "Endpoint = %s\n", profile.Endpoint)
	}
	if profile.AllowedIPs != "" {
		fmt.Fprintf(&b, "AllowedIPs = %s\n", profile.AllowedIPs)
	}
	b.WriteString("PersistentKeepalive = 25\n")
	return b.String()
}

func wgPrivate(name string) (string, error) {
	data, err := os.ReadFile("/etc/wireguard/" + name + ".conf")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "PrivateKey") {
			_, val, ok := strings.Cut(line, "=")
			if ok {
				return strings.TrimSpace(val), nil
			}
		}
	}
	return "", fmt.Errorf("missing private key")
}

func updateVPN(profile VPNProfile) error {
	file, err := loadVPN()
	if err != nil {
		return err
	}
	found := false
	for i, item := range file.Profiles {
		if item.Name == profile.Name {
			file.Profiles[i] = profile
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("no VPN %s", profile.Name)
	}
	return saveVPN(file)
}

func SetVPNEnabled(name string, enabled bool) error {
	if err := requireRoot(); err != nil {
		return err
	}
	profile, err := VPNByName(name)
	if err != nil {
		return err
	}
	profile.Enabled = enabled
	if err := updateVPN(profile); err != nil {
		return err
	}
	return setVPNUnit(profile.Type, name, enabled)
}

func setVPNUnit(kind, name string, enabled bool) error {
	var unit string
	switch kind {
	case "wireguard":
		unit = "wg-quick@" + name
	case "openvpn":
		unit = "openvpn-client@" + name
	default:
		return fmt.Errorf("unknown VPN type")
	}
	action := "disable"
	if enabled {
		action = "enable"
	}
	if err := run("systemctl", action, "--now", unit); err != nil {
		return err
	}
	return nil
}

// SaveOpenVPN stores the client profile. ovpn, cert, and key are file bodies.
// An empty body leaves the file already on disk.
func SaveOpenVPN(profile VPNProfile, ovpn, cert, key []byte, password string, enable bool) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if err := validateClient(profile.Name); err != nil {
		return err
	}
	current, err := VPNByName(profile.Name)
	if err != nil {
		return err
	}
	if current.Type != "openvpn" {
		return fmt.Errorf("%s is not OpenVPN", profile.Name)
	}
	dir := "/etc/openvpn/client"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	confPath := filepath.Join(dir, profile.Name+".conf")
	if len(ovpn) > 0 {
		clean, err := cleanOVPN(ovpn)
		if err != nil {
			return err
		}
		if err := os.WriteFile(confPath, clean, 0o600); err != nil {
			return err
		}
	} else if _, err := os.Stat(confPath); err != nil {
		return fmt.Errorf("add an ovpn file")
	}
	if len(cert) > 0 {
		if err := os.WriteFile(filepath.Join(dir, profile.Name+".crt"), cert, 0o644); err != nil {
			return err
		}
		if err := appendOVPN(confPath, "cert "+filepath.Join(dir, profile.Name+".crt")); err != nil {
			return err
		}
	}
	if len(key) > 0 {
		if err := os.WriteFile(filepath.Join(dir, profile.Name+".key"), key, 0o600); err != nil {
			return err
		}
		if err := appendOVPN(confPath, "key "+filepath.Join(dir, profile.Name+".key")); err != nil {
			return err
		}
	}
	if profile.Username != "" {
		if strings.ContainsAny(profile.Username, "\r\n ") {
			return fmt.Errorf("username is not valid")
		}
		if password == "" {
			return fmt.Errorf("password is required with a username")
		}
		auth := filepath.Join(dir, profile.Name+".auth")
		body := profile.Username + "\n" + password + "\n"
		if err := os.WriteFile(auth, []byte(body), 0o600); err != nil {
			return err
		}
		if err := appendOVPN(confPath, "auth-user-pass "+auth); err != nil {
			return err
		}
	}
	if profile.Server != "" {
		if err := checkServer(profile.Server); err != nil {
			return err
		}
		if err := appendOVPN(confPath, "remote "+profile.Server); err != nil {
			return err
		}
	}
	if _, err := os.Stat(confPath); err != nil {
		return fmt.Errorf("add an ovpn file")
	}
	profile.Type = "openvpn"
	profile.Enabled = enable
	if err := updateVPN(profile); err != nil {
		return err
	}
	return setVPNUnit("openvpn", profile.Name, enable)
}

func cleanOVPN(body []byte) ([]byte, error) {
	deny := map[string]bool{
		"script-security": true, "up": true, "down": true, "route-up": true,
		"route-pre-down": true, "learn-address": true, "tls-verify": true,
		"auth-user-pass-verify": true, "client-connect": true, "client-disconnect": true,
		"ipchange": true, "setenv": true, "plugin": true,
	}
	var out []string
	for _, line := range strings.Split(string(body), "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			out = append(out, line)
			continue
		}
		word := strings.ToLower(strings.Fields(trim)[0])
		if deny[word] {
			return nil, fmt.Errorf("ovpn directive %s is not allowed", word)
		}
		out = append(out, line)
	}
	text := strings.Join(out, "\n")
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return []byte(text), nil
}

func appendOVPN(path, line string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	word := strings.Fields(line)[0]
	for _, have := range strings.Split(string(data), "\n") {
		fields := strings.Fields(have)
		if len(fields) > 0 && fields[0] == word {
			return nil
		}
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	data = append(data, []byte(line+"\n")...)
	return os.WriteFile(path, data, 0o600)
}

func checkCIDRList(list string) error {
	list = strings.TrimSpace(list)
	if list == "" {
		return fmt.Errorf("required")
	}
	for _, part := range strings.Split(list, ",") {
		part = strings.TrimSpace(part)
		if _, err := netip.ParsePrefix(part); err != nil {
			return fmt.Errorf("%s", part)
		}
	}
	return nil
}

func endpointOK(endpoint string) bool {
	host, port, ok := strings.Cut(endpoint, ":")
	if !ok || host == "" || port == "" {
		return false
	}
	if strings.ContainsAny(host, " \t/") || strings.HasPrefix(host, "-") {
		return false
	}
	for _, c := range port {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func wgKeyOK(key string) bool {
	if len(key) != 44 || !strings.HasSuffix(key, "=") {
		return false
	}
	for _, c := range key {
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '+', c == '/', c == '=':
		default:
			return false
		}
	}
	return true
}

func checkServer(server string) error {
	if strings.ContainsAny(server, " \t\r\n") || strings.HasPrefix(server, "-") || server == "" {
		return fmt.Errorf("server address is not valid")
	}
	return nil
}
