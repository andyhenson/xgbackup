//go:build linux

package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/xgbackup/xgbackup/internal/config"
	"github.com/xgbackup/xgbackup/internal/vault"
)

func cmdGroup(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("group add|list|remove|schedule")
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	switch args[0] {
	case "list":
		for _, g := range cfg.Groups {
			fmt.Printf("%s %s hourly=%d daily=%d weekly=%d monthly=%d yearly=%d\n", g.Name, g.Policy.Frequency, g.Policy.Hourly, g.Policy.Daily, g.Policy.Weekly, g.Policy.Monthly, g.Policy.Yearly)
		}
		return nil
	case "add":
		if len(args) != 2 {
			return fmt.Errorf("group add NAME")
		}
		return vault.EnsureGroup(cfg.Pool, args[1])
	case "remove":
		if len(args) != 2 {
			return fmt.Errorf("group remove NAME")
		}
		return vault.RemoveGroup(cfg.Pool, args[1])
	case "schedule":
		if len(args) < 3 {
			return fmt.Errorf("group schedule NAME daily|hourly [hourly N] [daily N] [weekly N] [monthly N] [yearly N]")
		}
		pol := config.DefaultPolicy()
		pol.Frequency = args[2]
		for i := 3; i+1 < len(args); i += 2 {
			n, err := strconv.Atoi(args[i+1])
			if err != nil {
				return err
			}
			switch args[i] {
			case "hourly":
				pol.Hourly = n
			case "daily":
				pol.Daily = n
			case "weekly":
				pol.Weekly = n
			case "monthly":
				pol.Monthly = n
			case "yearly":
				pol.Yearly = n
			default:
				return fmt.Errorf("unknown keep %s", args[i])
			}
		}
		return vault.SetGroupPolicy(args[1], pol)
	default:
		return fmt.Errorf("unknown group command %s", args[0])
	}
}

func cmdFolder(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("folder add|list|remove")
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	switch args[0] {
	case "list":
		for _, f := range cfg.Folders {
			fmt.Printf("%s/%s %s\n", f.Group, f.Name, f.DropAccount)
		}
		return nil
	case "add":
		if len(args) < 2 {
			return fmt.Errorf("folder add GROUP/NAME [--account USER] [--kind ssh|smb|cloud]")
		}
		group, name, ok := strings.Cut(args[1], "/")
		if !ok {
			group, name = "main", args[1]
		}
		account, kind := name, "ssh"
		for i := 2; i < len(args); i++ {
			switch args[i] {
			case "--account":
				i++
				account = args[i]
			case "--kind":
				i++
				kind = args[i]
			}
		}
		return vault.AddFolder(cfg.Pool, group, name, account, kind)
	case "remove":
		if len(args) != 2 {
			return fmt.Errorf("folder remove GROUP/NAME")
		}
		group, name, ok := strings.Cut(args[1], "/")
		if !ok {
			group, name = "main", args[1]
		}
		return vault.RemoveFolder(cfg.Pool, group, name)
	default:
		return fmt.Errorf("unknown folder command %s", args[0])
	}
}

func cmdSecure() error {
	users, err := vault.SetSecureMode()
	if err != nil {
		return err
	}
	fmt.Println("secure mode is on and cannot be undone")
	if len(users) > 0 {
		fmt.Printf("sudo users: %s\n", strings.Join(users, ", "))
	}
	return nil
}

func cmdUpgrade(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("upgrade now | upgrade testing on|off")
	}
	switch args[0] {
	case "now":
		return vault.UpgradeNow()
	case "testing":
		if len(args) != 2 {
			return fmt.Errorf("upgrade testing on|off")
		}
		return vault.SetTestingRepo(args[1] == "on")
	default:
		return fmt.Errorf("upgrade now | upgrade testing on|off")
	}
}
