package syncer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DestFor is where one source lands. A single source fills /drop.
// Several sources each land in /drop plus that folder's own name.
func DestFor(srcs []string, src string) (string, error) {
	if len(srcs) == 1 {
		return "/drop", nil
	}
	base := filepath.Base(filepath.Clean(src))
	if base == "." || base == ".." || strings.ContainsAny(base, `/\`) {
		return "", fmt.Errorf("source folder needs a name: %s", src)
	}
	n := 0
	for _, item := range srcs {
		if filepath.Base(filepath.Clean(item)) == base {
			n++
		}
	}
	if n > 1 {
		return "", fmt.Errorf("two source folders are both named %s", base)
	}
	return "/drop/" + base, nil
}

// RunSaved pushes every source folder stored in the profile.
func RunSaved(dir string) (Result, error) {
	prof, err := LoadProfile(dir)
	if err != nil {
		return Result{}, err
	}
	if prof.Host == "" || prof.User == "" || prof.Key == "" {
		return Result{}, fmt.Errorf("host, user, and key are required (saved in %s)", dir)
	}
	if len(prof.Srcs) == 0 {
		return Result{}, fmt.Errorf("no source folders saved in %s", dir)
	}
	known := KnownHostsPath(dir)
	if _, err := os.Stat(known); err != nil {
		return Result{}, fmt.Errorf("host key is not saved; open the menu and accept it")
	}
	port := prof.Port
	if port == 0 {
		port = 22
	}
	var total Result
	for _, src := range prof.Srcs {
		dest, err := DestFor(prof.Srcs, src)
		if err != nil {
			return total, err
		}
		res, err := Run(Options{
			Host:       prof.Host,
			Port:       port,
			User:       prof.User,
			KeyPath:    prof.Key,
			Src:        src,
			Dest:       dest,
			KnownHosts: known,
		})
		total.Uploaded += res.Uploaded
		total.Identical += res.Identical
		total.Deleted += res.Deleted
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
