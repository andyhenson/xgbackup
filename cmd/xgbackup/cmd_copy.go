//go:build linux

package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/xgbackup/xgbackup/internal/config"
	"github.com/xgbackup/xgbackup/internal/vault"
)

func cmdCopy(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "run":
			return vault.RunCopyJob()
		case "start":
			return vault.StartCopyJob()
		case "status":
			return vault.PrintCopyJob()
		}
	}
	fs := flag.NewFlagSet("copy", flag.ContinueOnError)
	from := fs.String("from", "", "local pool path, the directory that contains clients/")
	host := fs.String("host", "", "remote vault address")
	port := fs.Int("port", 22, "remote vault SSH port")
	user := fs.String("user", "", "SSH user that can read the remote pool")
	key := fs.String("key", "", "SSH private key on this vault")
	remotePool := fs.String("remote-pool", "", "pool path on the remote vault")
	accept := fs.Bool("accept-host", false, "save the remote host key")
	yes := fs.Bool("yes", false, "replace live drops")
	if err := fs.Parse(args); err != nil {
		return err
	}
	src := vault.CopySource{
		From:       *from,
		Host:       *host,
		Port:       *port,
		User:       *user,
		Key:        *key,
		RemotePool: *remotePool,
		AcceptHost: *accept,
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	preview, err := vault.PreviewCopy(cfg.Pool, src)
	if err != nil {
		return err
	}
	if preview.NeedAccept {
		return fmt.Errorf("unknown host key %s; pass --accept-host to save it", preview.HostKey)
	}
	if !*yes {
		fmt.Println(strings.Join(preview.Clients, "\n"))
		return fmt.Errorf("pass --yes to replace live drops")
	}
	result, err := vault.Copy(cfg.Pool, src)
	if err != nil {
		return err
	}
	for _, name := range result.Clients {
		fmt.Println(name)
	}
	for _, note := range result.Notes {
		fmt.Println(note)
	}
	return nil
}
