//go:build linux

package vault

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"strings"
)

const adminShell = "/bin/bash"
const menuShell = "/usr/bin/xgbackup-menu"

// ensureAdmin makes admin the one console account. It is in the xgbackup
// group. The login shell stays bash until Secure mode. An older install
// that still has menu and no admin is renamed. admin is created when
// neither account exists.
func ensureAdmin() error {
	if err := run("groupadd", "-f", "xgbackup"); err != nil {
		return err
	}
	_, adminErr := user.Lookup("admin")
	_, menuErr := user.Lookup("menu")
	switch {
	case adminErr != nil && menuErr == nil:
		if err := run("usermod", "-l", "admin", "menu"); err != nil {
			return fmt.Errorf("rename menu to admin: %w", err)
		}
		_ = run("usermod", "-d", "/home/admin", "-m", "admin")
	case adminErr != nil:
		if err := run("useradd", "--create-home", "--shell", adminShell, "--comment", "XG Backup admin", "admin"); err != nil {
			return err
		}
	case menuErr == nil:
		_ = run("usermod", "-L", "menu")
	}
	if err := run("usermod", "-aG", "xgbackup", "admin"); err != nil {
		return err
	}
	if _, err := user.Lookup("admin"); err == nil {
		// Leave an existing shell alone so Secure mode is not undone.
	}
	if _, err := user.LookupGroup("admin"); err != nil {
		if _, err := user.LookupGroup("menu"); err == nil {
			_ = run("groupmod", "-n", "admin", "menu")
		}
	}
	_ = run("usermod", "-c", "XG Backup admin", "admin")
	if err := ensureLoginShell(adminShell); err != nil {
		return err
	}
	return ensureLoginShell(menuShell)
}

func useAdmin(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, name := range names {
		if name == "menu" {
			name = "admin"
		}
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	if len(out) == 0 {
		out = []string{"admin"}
	}
	return out
}

func ensureLoginShell(path string) error {
	body, err := os.ReadFile("/etc/shells")
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, line := range strings.Split(string(body), "\n") {
		if strings.TrimSpace(line) == path {
			return nil
		}
	}
	f, err := os.OpenFile("/etc/shells", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "%s\n", path)
	return err
}

// SetAdminPassword sets the admin account password. That password is the
// console login and the web login. It must be at least 8 characters and
// must not contain spaces.
func SetAdminPassword(password string) error {
	if strings.ContainsAny(password, " \t\r\n") {
		return fmt.Errorf("password must not contain spaces")
	}
	if len(password) < 8 {
		return fmt.Errorf("password must be at least 8 characters")
	}
	if _, err := user.Lookup("admin"); err != nil {
		return fmt.Errorf("admin account is missing; run xgbackup init")
	}
	cmd := exec.Command("chpasswd")
	cmd.Stdin = strings.NewReader("admin:" + password + "\n")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("password for admin: %w", err)
	}
	return nil
}
