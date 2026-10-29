//go:build linux

package vault

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
)

const clientGroup = "xgbackup-clients"
const sshShell = "/usr/lib/xgbackup/ssh-shell"

func prepareAccount(pool, name string) error {
	if err := run("groupadd", "-f", clientGroup); err != nil {
		return err
	}
	u, err := user.Lookup(name)
	if err != nil {
		return err
	}
	if err := run("usermod", "-aG", clientGroup, name); err != nil {
		return err
	}
	if err := run("usermod", "-s", sshShell, name); err != nil {
		return err
	}
	drop := dropDir(pool, name)
	if err := os.MkdirAll(drop, 0o755); err != nil {
		return err
	}
	if err := run("chown", u.Uid+":"+u.Gid, drop); err != nil {
		return err
	}
	if err := os.Chmod(drop, 0o700); err != nil {
		return err
	}
	if err := ensureShells(); err != nil {
		return err
	}
	return setupJail(pool, name, drop)
}

func ensureShells() error {
	data, err := os.ReadFile("/etc/shells")
	if err != nil {
		return err
	}
	if strings.Contains(string(data), sshShell+"\n") || strings.HasSuffix(string(data), sshShell) {
		return nil
	}
	f, err := os.OpenFile("/etc/shells", os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(sshShell + "\n")
	return err
}

func setupJail(pool, name, drop string) error {
	jail := jailDir(pool, name)
	if err := mkdirRoot(filepath.Dir(jail), 0o755); err != nil {
		return err
	}
	if err := mkdirRoot(jail, 0o755); err != nil {
		return err
	}
	for _, item := range []string{"usr", "bin", "lib", "lib64", "dev"} {
		if err := linkOrBind(jail, item); err != nil {
			return err
		}
	}
	dest := filepath.Join(jail, "drop")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	if err := os.Chown(dest, 0, 0); err != nil {
		return err
	}
	if !mountPointIs(dest) {
		if err := run("mount", "--bind", drop, dest); err != nil {
			return err
		}
	}
	return rememberBind(drop, dest)
}

func linkOrBind(jail, name string) error {
	host := "/" + name
	info, err := os.Lstat(host)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	dest := filepath.Join(jail, name)
	if info.Mode()&os.ModeSymlink != 0 {
		if _, err := os.Lstat(dest); err == nil {
			return nil
		}
		target, err := os.Readlink(host)
		if err != nil {
			return err
		}
		return os.Symlink(target, dest)
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	if err := os.Chown(dest, 0, 0); err != nil {
		return err
	}
	if mountPointIs(dest) {
		return nil
	}
	if err := run("mount", "--bind", host, dest); err != nil {
		return err
	}
	return rememberBind(host, dest)
}

func mountPointIs(path string) bool {
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return false
	}
	needle := " " + path + " "
	return strings.Contains(string(data), needle)
}

func rememberBind(src, dest string) error {
	line := fmt.Sprintf("%s %s none bind 0 0\n", src, dest)
	data, err := os.ReadFile("/etc/fstab")
	if err != nil {
		return err
	}
	if strings.Contains(string(data), " "+dest+" ") {
		return nil
	}
	f, err := os.OpenFile("/etc/fstab", os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(line)
	return err
}
