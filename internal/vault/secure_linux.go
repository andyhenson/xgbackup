//go:build linux

package vault

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/xgbackup/xgbackup/internal/config"
)

// SudoUsers lists accounts that can become root, other than root itself.
func SudoUsers() ([]string, error) {
	out, err := exec.Command("getent", "group", "sudo").Output()
	if err != nil {
		out, err = exec.Command("getent", "group", "wheel").Output()
		if err != nil {
			return nil, nil
		}
	}
	line := strings.TrimSpace(string(out))
	parts := strings.Split(line, ":")
	if len(parts) < 4 || parts[3] == "" {
		return nil, nil
	}
	var names []string
	for _, name := range strings.Split(parts[3], ",") {
		name = strings.TrimSpace(name)
		if name == "" || name == "root" {
			continue
		}
		names = append(names, name)
	}
	return names, nil
}

// SetSecureMode locks root login, turns on AppArmor enforcement, and makes
// the menu the admin shell. It cannot be reversed by this program.
func SetSecureMode() ([]string, error) {
	if err := requireRoot(); err != nil {
		return nil, err
	}
	cfg, err := loadCfg()
	if err != nil {
		return nil, err
	}
	if cfg.Security == config.SecuritySecure {
		return SudoUsers()
	}
	if err := run("passwd", "-l", "root"); err != nil {
		return nil, err
	}
	if err := denyRootSSH(); err != nil {
		return nil, err
	}
	if err := run("usermod", "-s", menuShell, "admin"); err != nil {
		return nil, err
	}
	enforceAppArmor()
	cfg.Security = config.SecuritySecure
	if err := saveCfg(cfg); err != nil {
		return nil, err
	}
	users, err := SudoUsers()
	return users, err
}

func denyRootSSH() error {
	const path = "/etc/ssh/sshd_config.d/xgbackup-secure.conf"
	if err := os.MkdirAll("/etc/ssh/sshd_config.d", 0o755); err != nil {
		return err
	}
	body := "PermitRootLogin no\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		return err
	}
	_ = run("systemctl", "reload", "ssh")
	_ = run("systemctl", "reload", "sshd")
	return nil
}

func enforceAppArmor() {
	profiles := []string{"/etc/apparmor.d/usr.bin.xgbackup", "/etc/apparmor.d/xgbackup-web"}
	if _, err := exec.LookPath("aa-enforce"); err == nil {
		args := append([]string{}, profiles...)
		_ = run("aa-enforce", args...)
		return
	}
	for _, profile := range profiles {
		_ = run("apparmor_parser", "-r", "-W", profile)
	}
}

func SecurityLevel() (string, error) {
	cfg, err := loadCfg()
	if err != nil {
		return config.SecurityUser, err
	}
	if cfg.Security == "" {
		return config.SecurityUser, nil
	}
	return cfg.Security, nil
}

func Reboot() error {
	if err := requireRoot(); err != nil {
		return err
	}
	return run("systemctl", "reboot")
}

func Poweroff() error {
	if err := requireRoot(); err != nil {
		return err
	}
	return run("systemctl", "poweroff")
}

func UpgradeNow() error {
	if err := requireRoot(); err != nil {
		return err
	}
	if err := run("apt-get", "update"); err != nil {
		return err
	}
	return run("apt-get", "install", "-y", "xgbackup")
}

func SetTestingRepo(on bool) error {
	if err := requireRoot(); err != nil {
		return err
	}
	suite := "xgbackup"
	if on {
		suite = "testing"
	}
	body := fmt.Sprintf("deb [signed-by=/usr/share/keyrings/xgbackup-archive-keyring.gpg] https://files-xgbackup.s3.eu-west-1.amazonaws.com/%s %s %s\n", suite, suite, suite)
	if err := os.WriteFile("/etc/apt/sources.list.d/xgbackup.list", []byte(body), 0o644); err != nil {
		return err
	}
	cfg, err := loadCfg()
	if err != nil {
		return err
	}
	cfg.UI.TestingRepo = on
	return saveCfg(cfg)
}
