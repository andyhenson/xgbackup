//go:build linux

package vault

import (
	"fmt"
	"os"
	"os/user"
	"sort"
	"strings"
	"time"

	"github.com/xgbackup/xgbackup/internal/config"
	"github.com/xgbackup/xgbackup/internal/monitor"
	"github.com/xgbackup/xgbackup/internal/retain"
)

func Snapshot(schedule string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	sch, err := cfg.Schedule(schedule)
	if err != nil {
		return err
	}
	if !sch.Enabled {
		fmt.Printf("%s snapshots are disabled\n", schedule)
		return nil
	}
	if schedule != "yearly" && sch.Keep < 1 {
		return fmt.Errorf("keep for %s must be at least 1", schedule)
	}
	clients, err := ListClients(cfg.Pool)
	if err != nil {
		return err
	}
	if err := mkdirRoot(snapsRoot(cfg.Pool), 0o750); err != nil {
		return err
	}
	if grp, err := user.LookupGroup("xgbackup"); err == nil {
		_ = run("chgrp", grp.Gid, snapsRoot(cfg.Pool))
	}
	if len(clients) == 0 {
		fmt.Println("no clients")
		return nil
	}
	snap, err := snapshotName(schedule, time.Now().UTC())
	if err != nil {
		return err
	}
	dest := snapshotTree(cfg.Pool, snap)
	if _, err := os.Stat(dest); os.IsNotExist(err) {
		if err := run("btrfs", "subvolume", "snapshot", "-r", dropRoot(cfg.Pool), dest); err != nil {
			return err
		}
		fmt.Printf("snapshot %s\n", snap)
	} else if err != nil {
		return err
	} else {
		fmt.Printf("snapshot %s already exists\n", snap)
	}
	st, err := loadState()
	if err != nil {
		return err
	}
	for _, name := range clients {
		st.Clients[name] = ClientState{
			LastSnapshot:     snap,
			LastSnapshotTime: time.Now().UTC().Format(time.RFC3339),
			LastSnapshotOK:   true,
		}
		fmt.Printf("%s snapshot %s\n", name, snap)
	}
	if err := pruneSnapshots(cfg); err != nil {
		return err
	}
	if err := saveState(st); err != nil {
		return err
	}
	if err := RebuildAccessViews(cfg.Pool); err != nil {
		return err
	}
	if err := WriteStatus(cfg); err != nil {
		return err
	}
	if monitor.ScheduleUploads(schedule) {
		noteMonitorUpload(cfg)
	}
	return nil
}

func snapshotName(schedule string, now time.Time) (string, error) {
	switch schedule {
	case "hourly":
		return "snap-" + now.UTC().Format("20060102T15"), nil
	case "daily", "weekly", "monthly", "yearly":
		return "snap-" + now.UTC().Format("20060102"), nil
	default:
		return "", fmt.Errorf("unknown schedule %s", schedule)
	}
}

func pruneSnapshots(cfg config.Config) error {
	names, err := snapshotNames(snapsRoot(cfg.Pool))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	pol := retain.Policy{
		DailyOn: cfg.Schedules["daily"].Enabled, DailyKeep: cfg.Schedules["daily"].Keep,
		WeeklyOn: cfg.Schedules["weekly"].Enabled, WeeklyKeep: cfg.Schedules["weekly"].Keep,
		MonthlyOn: cfg.Schedules["monthly"].Enabled, MonthlyKeep: cfg.Schedules["monthly"].Keep,
		YearlyOn: cfg.Schedules["yearly"].Enabled, YearlyKeep: cfg.Schedules["yearly"].Keep,
		HourlyOn: cfg.Schedules["hourly"].Enabled, HourlyKeep: cfg.Schedules["hourly"].Keep,
	}
	for _, old := range retain.Drop(names, pol) {
		if err := deleteSnapshotTree(snapshotTree(cfg.Pool, old)); err != nil {
			return err
		}
		fmt.Printf("pruned %s\n", old)
	}
	return nil
}

func snapshotNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		name := e.Name()
		if name == "." || name == ".." {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func deleteSnapshot(path string) error {
	err := run("btrfs", "subvolume", "delete", path)
	if err == nil {
		return nil
	}
	if setErr := run("btrfs", "property", "set", path, "ro", "false"); setErr != nil {
		return err
	}
	return run("btrfs", "subvolume", "delete", path)
}

func deleteSnapshotTree(dir string) error {
	if _, err := os.Stat(dir); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return deleteSnapshot(dir)
}

func newestSnapshotForClient(pool, client string) (string, error) {
	names, err := snapshotNames(snapsRoot(pool))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	var snaps []string
	for _, name := range names {
		if !strings.Contains(name, "-") {
			continue
		}
		st, err := os.Stat(clientSnapDir(pool, name, client))
		if err == nil && st.IsDir() {
			snaps = append(snaps, name)
		}
	}
	if len(snaps) == 0 {
		return "", nil
	}
	return snaps[len(snaps)-1], nil
}
