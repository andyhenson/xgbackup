//go:build linux

package vault

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// BlockVolume is one row from lsblk.
type BlockVolume struct {
	Name   string
	Path   string
	Size   string
	Type   string
	FSType string
	Mount  string
	Label  string
	Grey   bool
	Reason string
}

type lsblkReport struct {
	Blockdevices []lsblkDev `json:"blockdevices"`
}

type lsblkDev struct {
	Name       string     `json:"name"`
	Path       string     `json:"path"`
	Size       string     `json:"size"`
	Type       string     `json:"type"`
	FSType     string     `json:"fstype"`
	Mountpoint string     `json:"mountpoint"`
	Label      string     `json:"label"`
	Children   []lsblkDev `json:"children"`
}

func PoolIsBtrfs(pool string) bool {
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && fields[1] == pool && fields[2] == "btrfs" {
			return true
		}
	}
	return false
}

func ListBlock(pool string) ([]BlockVolume, error) {
	out, err := output("lsblk", "-J", "-o", "NAME,PATH,SIZE,TYPE,FSTYPE,MOUNTPOINT,LABEL")
	if err != nil {
		return nil, err
	}
	var report lsblkReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		return nil, err
	}
	var rows []BlockVolume
	var walk func(dev lsblkDev)
	walk = func(dev lsblkDev) {
		path := dev.Path
		if path == "" {
			path = "/dev/" + dev.Name
		}
		row := BlockVolume{
			Name: dev.Name, Path: path, Size: dev.Size, Type: dev.Type,
			FSType: dev.FSType, Mount: dev.Mountpoint, Label: dev.Label,
		}
		if dev.Mountpoint != "" {
			row.Grey = true
			row.Reason = "mounted at " + dev.Mountpoint
		}
		if !row.Grey {
			if err := assertSafePoolDevice(path, pool); err != nil {
				row.Grey = true
				row.Reason = err.Error()
			}
		}
		rows = append(rows, row)
		for _, child := range dev.Children {
			walk(child)
		}
	}
	for _, dev := range report.Blockdevices {
		walk(dev)
	}
	return rows, nil
}

func PoolUsage(pool string) (string, error) {
	return output("btrfs", "filesystem", "usage", "-T", pool)
}

func PoolDevices(pool string) ([]string, error) {
	out, err := output("btrfs", "filesystem", "show", pool)
	if err != nil {
		return nil, err
	}
	var devs []string
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		for i, field := range fields {
			if field == "path" && i+1 < len(fields) {
				devs = append(devs, fields[i+1])
			}
		}
	}
	return devs, nil
}

func AddPoolDevice(pool, dev string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if !PoolIsBtrfs(pool) {
		return fmt.Errorf("%s is not a btrfs pool", pool)
	}
	real, err := resolveDevice(dev)
	if err != nil {
		return err
	}
	if err := assertSafePoolDevice(real, pool); err != nil {
		return err
	}
	return run("btrfs", "device", "add", real, pool)
}

func ReplacePoolDevice(pool, oldDev, newDev string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if !PoolIsBtrfs(pool) {
		return fmt.Errorf("%s is not a btrfs pool", pool)
	}
	oldReal, err := resolveDevice(oldDev)
	if err != nil {
		return err
	}
	newReal, err := resolveDevice(newDev)
	if err != nil {
		return err
	}
	if err := assertSafePoolDevice(newReal, pool); err != nil {
		return err
	}
	return run("btrfs", "replace", "start", oldReal, newReal, pool)
}
