//go:build linux

package vault

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Menu is the login shell for the menu user. It only sets this machine's
// address and which machines may open the web UI.
func Menu() error {
	if _, err := exec.LookPath("whiptail"); err != nil {
		return fmt.Errorf("whiptail is not installed")
	}
	info, err := os.Stdin.Stat()
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeCharDevice == 0 {
		return fmt.Errorf("menu needs a terminal")
	}
	for {
		choice, err := whiptail("XG Backup", "Choose", []string{
			"address", "This machine's IP address",
			"web", "Which machines may open the web UI",
			"quit", "Leave the menu",
		})
		if err != nil || choice == "" || choice == "quit" {
			return nil
		}
		if err := menuAct(choice); err != nil {
			fmt.Fprintf(os.Stderr, "%s\n", err)
			_, _ = whiptail("XG Backup", err.Error(), []string{"ok", "Continue"})
		}
	}
}

func menuAct(choice string) error {
	switch choice {
	case "address":
		return menuAddress()
	case "web":
		return menuWeb()
	default:
		return nil
	}
}

func menuAddress() error {
	addr, err := whiptailInput("IP address, for example 10.4.1.33")
	if err != nil || addr == "" {
		return err
	}
	prefix, err := whiptailInputDefault("Prefix length", "24")
	if err != nil || prefix == "" {
		return err
	}
	gateway, err := whiptailInput("Gateway")
	if err != nil || gateway == "" {
		return err
	}
	dns, err := whiptailInput("DNS server")
	if err != nil || dns == "" {
		return err
	}
	if os.Geteuid() == 0 {
		if err := SetAddress(addr, prefix, gateway, dns); err != nil {
			return err
		}
	} else if err := sudoRun("net", "set", "--address", addr, "--prefix", prefix, "--gateway", gateway, "--dns", dns); err != nil {
		return err
	}
	whiptailMsg("Address", "The address is saved.")
	return nil
}

func menuNames(pool, snapshot, client, rel string) ([]string, error) {
	if os.Geteuid() == 0 {
		return Entries(pool, snapshot, client, rel)
	}
	return queryNames(snapshot, client, rel)
}

func menuBrowse(pool string) error {
	snaps, err := menuNames(pool, "", "", "")
	if err != nil {
		return err
	}
	snap, err := pick("Snapshot", snaps)
	if err != nil || snap == "" {
		return err
	}
	clients, err := menuNames(pool, snap, "", "")
	if err != nil {
		return err
	}
	client, err := pick("Client", clients)
	if err != nil || client == "" {
		return err
	}
	rel := ""
	for {
		names, err := menuNames(pool, snap, client, rel)
		if err != nil {
			return err
		}
		items := []string{"..", "Up"}
		for _, name := range names {
			items = append(items, name, name)
		}
		choice, err := whiptail("Browse "+client, rel, items)
		if err != nil || choice == "" {
			return err
		}
		if choice == ".." {
			if rel == "" || rel == "." {
				return nil
			}
			rel = pathDir(rel)
			continue
		}
		if strings.HasSuffix(choice, "/") {
			next := strings.TrimSuffix(choice, "/")
			if rel == "" || rel == "." {
				rel = next
			} else {
				rel = rel + "/" + next
			}
			continue
		}
		whiptailMsg("File", client+"/"+joinMenu(rel, choice))
		return nil
	}
}

func menuWeb() error {
	raw, err := whiptailInputDefault("Addresses and networks that may open the web UI. Leave any to allow every machine.", "any")
	if err != nil || raw == "" {
		return err
	}
	if os.Geteuid() == 0 {
		if err := SetWebAllow(splitNets(raw)); err != nil {
			return err
		}
	} else if err := sudoRun("web", "allow", raw); err != nil {
		return err
	}
	whiptailMsg("Web", "The web UI is https:// this machine's address, on port 443.")
	return nil
}

func splitNets(raw string) []string {
	if strings.EqualFold(strings.TrimSpace(raw), "any") {
		return nil
	}
	var cidrs []string
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			cidrs = append(cidrs, item)
		}
	}
	return cidrs
}

func sudoRun(args ...string) error {
	cmd := exec.Command("sudo", append([]string{"-n", "/usr/bin/xgbackup"}, args...)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func pick(title string, names []string) (string, error) {
	if len(names) == 0 {
		return "", fmt.Errorf("nothing to choose")
	}
	items := make([]string, 0, len(names)*2)
	for _, name := range names {
		items = append(items, name, name)
	}
	return whiptail(title, "Choose", items)
}

func whiptail(title, prompt string, pairs []string) (string, error) {
	args := []string{"--title", title, "--menu", prompt, "22", "76", "12"}
	args = append(args, pairs...)
	cmd := exec.Command("whiptail", args...)
	cmd.Stdin = os.Stdin
	var buf bytes.Buffer
	cmd.Stderr = &buf
	cmd.Stdout = os.Stdout
	if err := cmd.Run(); err != nil {
		return "", nil
	}
	return strings.TrimSpace(buf.String()), nil
}

func whiptailInput(prompt string) (string, error) {
	return whiptailInputDefault(prompt, "")
}

func whiptailInputDefault(prompt, init string) (string, error) {
	args := []string{"--title", "XG Backup", "--inputbox", prompt, "10", "70"}
	if init != "" {
		args = append(args, init)
	}
	cmd := exec.Command("whiptail", args...)
	cmd.Stdin = os.Stdin
	var buf bytes.Buffer
	cmd.Stderr = &buf
	cmd.Stdout = os.Stdout
	if err := cmd.Run(); err != nil {
		return "", nil
	}
	return strings.TrimSpace(buf.String()), nil
}

func whiptailPassword(prompt string) (string, error) {
	cmd := exec.Command("whiptail", "--title", "XG Backup", "--passwordbox", prompt, "10", "70")
	cmd.Stdin = os.Stdin
	var buf bytes.Buffer
	cmd.Stderr = &buf
	cmd.Stdout = os.Stdout
	if err := cmd.Run(); err != nil {
		return "", nil
	}
	return strings.TrimSpace(buf.String()), nil
}

func whiptailChecks() ([]string, error) {
	cmd := exec.Command("whiptail", "--title", "Web", "--checklist", "Required checks. Password is used when none are selected.", "20", "76", "6",
		"password", "Username and password", "on",
		"ip", "Limit by IP range", "off",
		"cookie", "Approved browser cookie", "off",
		"totp", "Authenticator code", "off",
		"email", "Email code", "off")
	cmd.Stdin = os.Stdin
	var buf bytes.Buffer
	cmd.Stderr = &buf
	cmd.Stdout = os.Stdout
	if err := cmd.Run(); err != nil {
		return nil, nil
	}
	raw := strings.TrimSpace(buf.String())
	if raw == "" {
		return []string{"password"}, nil
	}
	var out []string
	for _, field := range strings.Fields(raw) {
		out = append(out, strings.Trim(field, `"`))
	}
	return out, nil
}

func whiptailMsg(title, text string) {
	if text == "" {
		text = "(empty)"
	}
	cmd := exec.Command("whiptail", "--title", title, "--scrolltext", "--msgbox", text, "22", "76")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	_ = cmd.Run()
}

func pathDir(rel string) string {
	i := strings.LastIndex(rel, "/")
	if i < 0 {
		return ""
	}
	return rel[:i]
}

func joinMenu(rel, name string) string {
	if rel == "" || rel == "." {
		return name
	}
	return rel + "/" + name
}
