//go:build linux

package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/user"

	"github.com/xgbackup/xgbackup/internal/config"
	"github.com/xgbackup/xgbackup/internal/vault"
	"github.com/xgbackup/xgbackup/internal/version"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	maybeReexec()
	var err error
	switch os.Args[1] {
	case "version", "-version", "--version":
		fmt.Println(version.Version)
		return
	case "init":
		err = cmdInit(os.Args[2:])
	case "client", "account":
		err = cmdClient(os.Args[2:])
	case "net":
		err = cmdNet(os.Args[2:])
	case "passwd":
		err = cmdPasswd()
	case "snapshot":
		err = cmdSnapshot(os.Args[2:])
	case "status":
		err = cmdStatus()
	case "restore":
		err = cmdRestore(os.Args[2:])
	case "ls":
		err = cmdLs(os.Args[2:])
	case "menu":
		err = cmdMenu()
	case "access":
		err = cmdAccess(os.Args[2:])
	case "web":
		err = cmdWeb(os.Args[2:])
	case "query":
		err = cmdQuery()
	case "smb":
		err = cmdSmb(os.Args[2:])
	case "copy":
		err = cmdCopy(os.Args[2:])
	case "cloud":
		err = cmdCloud(os.Args[2:])
	case "monitor":
		err = cmdMonitor(os.Args[2:])
	case "group":
		err = cmdGroup(os.Args[2:])
	case "folder":
		err = cmdFolder(os.Args[2:])
	case "secure":
		err = cmdSecure()
	case "upgrade":
		err = cmdUpgrade(os.Args[2:])
	case "reboot":
		err = vault.Reboot()
	case "poweroff":
		err = vault.Poweroff()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "xgbackup: %s\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `xgbackup %s

Usage:
  xgbackup init [--device /dev/nvme1n1]
  xgbackup account add NAME
  xgbackup client list
  xgbackup net set --address ADDR --prefix BITS --gateway ADDR --dns ADDR
  xgbackup web allow any|CIDR[,CIDR]
  xgbackup smb allow any|CIDR[,CIDR]
  xgbackup passwd
  xgbackup snapshot --schedule daily
  xgbackup status
  xgbackup ls [--snapshot NAME] [--client NAME] [--path PATH]
  xgbackup restore --client xgb-demo --snapshot NAME --path FILE --dest PATH
  xgbackup restore --all --snapshot NAME --dest DIR
  xgbackup menu
  xgbackup access list
  xgbackup web
  xgbackup smb sync
  xgbackup copy --from POOL --yes
  xgbackup copy --host HOST --user USER --key KEY --remote-pool POOL --accept-host --yes
  xgbackup cloud add git --name NAME --url URL
  xgbackup cloud add rclone --name NAME --device DEVICE --path PATH
  xgbackup cloud list
  xgbackup cloud run [--name NAME]
  xgbackup cloud remove NAME
  xgbackup cloud schedule 21:00
  xgbackup monitor upload
`, version.Version)
}

func maybeReexec() {
	if os.Geteuid() == 0 {
		return
	}
	switch os.Args[1] {
	case "version", "-version", "--version", "menu", "web", "query", "ls", "status":
		return
	}
	if !inGroup("xgbackup") {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		exe = "/usr/bin/xgbackup"
	}
	cmd := exec.Command("sudo", append([]string{"-n", exe}, os.Args[1:]...)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err = cmd.Run()
	if err == nil {
		os.Exit(0)
	}
	if ee, ok := err.(*exec.ExitError); ok {
		os.Exit(ee.ExitCode())
	}
	fmt.Fprintf(os.Stderr, "xgbackup: %s\n", err)
	os.Exit(1)
}

func inGroup(name string) bool {
	g, err := user.LookupGroup(name)
	if err != nil {
		return false
	}
	groups, err := os.Getgroups()
	if err != nil {
		return false
	}
	for _, id := range groups {
		if fmt.Sprint(id) == g.Gid {
			return true
		}
	}
	return false
}

func cmdNet(args []string) error {
	if len(args) < 1 || args[0] != "set" {
		return fmt.Errorf("net set --address ADDR --prefix BITS --gateway ADDR --dns ADDR")
	}
	fs := flag.NewFlagSet("net set", flag.ContinueOnError)
	addr := fs.String("address", "", "IP address")
	prefix := fs.String("prefix", "", "prefix length")
	gateway := fs.String("gateway", "", "gateway")
	dns := fs.String("dns", "", "DNS server")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	return vault.SetAddress(*addr, *prefix, *gateway, *dns)
}

func cmdPasswd() error {
	fmt.Fprint(os.Stderr, "New password: ")
	var password string
	if _, err := fmt.Scanln(&password); err != nil {
		return err
	}
	if err := vault.SetAdminPassword(password); err != nil {
		return err
	}
	fmt.Println("password updated")
	return nil
}

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	device := fs.String("device", "", "block device for a new btrfs pool")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return vault.Init(*device)
}

func cmdClient(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("client requires add or list")
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	switch args[0] {
	case "list":
		names, err := vault.ListClients(cfg.Pool)
		if err != nil {
			return err
		}
		if len(names) == 0 {
			fmt.Println("no clients")
			return nil
		}
		for _, name := range names {
			fmt.Println(name)
		}
		return nil
	case "add":
		if len(args) != 2 {
			return fmt.Errorf("client add NAME")
		}
		key, err := vault.AddClient(cfg.Pool, args[1])
		if err != nil {
			return err
		}
		fmt.Printf("client %s\nkey %s\n", args[1], key)
		return nil
	default:
		return fmt.Errorf("unknown client command %s", args[0])
	}
}

func cmdSnapshot(args []string) error {
	fs := flag.NewFlagSet("snapshot", flag.ContinueOnError)
	schedule := fs.String("schedule", "", "hourly, daily, weekly, monthly, or yearly")
	group := fs.String("group", "", "folder group, or every group when empty")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *schedule == "" {
		return fmt.Errorf("snapshot requires --schedule")
	}
	return vault.SnapshotGroup(*schedule, *group)
}

func cmdMonitor(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("monitor upload|check")
	}
	switch args[0] {
	case "upload":
		return vault.MonitorUpload()
	case "check":
		msg, err := vault.MonitorCheck()
		fmt.Println(msg)
		return err
	default:
		return fmt.Errorf("monitor upload|check")
	}
}

func cmdStatus() error {
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	return vault.PrintStatus(cfg)
}

func cmdRestore(args []string) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	client := fs.String("client", "", "client name")
	snapshot := fs.String("snapshot", "", "snapshot name")
	rel := fs.String("path", "", "path inside the snapshot; . restores the whole client")
	dest := fs.String("dest", "", "local destination path")
	all := fs.Bool("all", false, "restore every client in the snapshot")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *snapshot == "" || *dest == "" {
		return fmt.Errorf("restore requires --snapshot and --dest")
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	if *all {
		return vault.RestoreAll(cfg.Pool, *snapshot, *dest)
	}
	if *client == "" || *rel == "" {
		return fmt.Errorf("restore requires --client and --path, or --all")
	}
	return vault.Restore(cfg.Pool, *client, *snapshot, *rel, *dest)
}
