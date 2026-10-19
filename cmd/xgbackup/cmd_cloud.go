//go:build linux

package main

import (
	"flag"
	"fmt"

	"github.com/xgbackup/xgbackup/internal/config"
	"github.com/xgbackup/xgbackup/internal/vault"
)

func cmdCloud(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("cloud requires add, list, run, remove, or schedule")
	}
	switch args[0] {
	case "list":
		text, err := vault.CloudText()
		if err != nil {
			return err
		}
		fmt.Print(text)
		return nil
	case "add":
		return cmdCloudAdd(args[1:])
	case "remove":
		if len(args) != 2 {
			return fmt.Errorf("cloud remove NAME")
		}
		return vault.RemoveCloudSource(args[1])
	case "run":
		return cmdCloudRun(args[1:])
	case "schedule":
		if len(args) != 2 {
			return fmt.Errorf("cloud schedule HH:MM or cloud schedule off")
		}
		return vault.SetCloudSchedule(args[1])
	default:
		return fmt.Errorf("unknown cloud command %s", args[0])
	}
}

func cmdCloudAdd(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("cloud add git or cloud add rclone")
	}
	switch args[0] {
	case "git":
		fs := flag.NewFlagSet("cloud add git", flag.ContinueOnError)
		name := fs.String("name", "", "short name")
		raw := fs.String("url", "", "git url")
		client := fs.String("client", "", "vault client, default xgb-cloud")
		key := fs.String("key", "", "SSH private key under /etc/xgbackup")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return vault.AddCloudSource(vault.CloudSource{
			Name: *name, Kind: "git", URL: *raw, Client: *client, Key: *key,
		})
	case "rclone":
		fs := flag.NewFlagSet("cloud add rclone", flag.ContinueOnError)
		name := fs.String("name", "", "short name")
		device := fs.String("device", "", "rclone device name")
		path := fs.String("path", "", "path on that device")
		client := fs.String("client", "", "vault client, default xgb-cloud")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return vault.AddCloudSource(vault.CloudSource{
			Name: *name, Kind: "rclone", Device: *device, Path: *path, Client: *client,
		})
	default:
		return fmt.Errorf("cloud add %s", args[0])
	}
}

func cmdCloudRun(args []string) error {
	fs := flag.NewFlagSet("cloud run", flag.ContinueOnError)
	name := fs.String("name", "", "pull one source")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	return vault.RunCloud(cfg.Pool, *name)
}
