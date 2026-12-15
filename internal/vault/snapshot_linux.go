//go:build linux

package vault

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/xgbackup/xgbackup/internal/config"
	"github.com/xgbackup/xgbackup/internal/monitor"
	"github.com/xgbackup/xgbackup/internal/retain"
)

func Snapshot(schedule string) error {
	return SnapshotGroup(schedule, "")
}

// SnapshotGroup snapshots one folder group, or every group when group is empty.
// hourly runs only for groups whose frequency is hourly. A daily, weekly,
// monthly, or yearly run writes the date snapshot for every group.
func SnapshotGroup(schedule, only string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	if _, err := cfg.Schedule(schedule); err != nil && schedule != "hourly" && schedule != "daily" && schedule != "weekly" && schedule != "monthly" && schedule != "yearly" {
		return err
	}
	if schedule != "hourly" && schedule != "daily" && schedule != "weekly" && schedule != "monthly" && schedule != "yearly" {
		return fmt.Errorf("unknown schedule %s", schedule)
	}
	groups := cfg.Groups
	if len(groups) == 0 {
		groups = config.Default("").Groups
	}
	did := false
	for _, g := range groups {
		if only != "" && g.Name != only {
			continue
		}
		if schedule == "hourly" && g.Policy.Frequency != "hourly" {
			fmt.Printf("%s snapshots are daily\n", g.Name)
			continue
		}
		if err := snapshotOne(cfg, g.Name, schedule); err != nil {
			return err
		}
		did = true
	}
	if only != "" && !did {
		return fmt.Errorf("no folder group %s", only)
	}
	if err := RebuildAccessViews(cfg.Pool); err != nil {
		return err
	}
	if err := WriteStatus(cfg); err != nil {
		return err
	}
	if did && monitor.ScheduleUploads(schedule) {
		noteMonitorUpload(cfg)
	}
	return nil
}

func snapshotOne(cfg config.Config, group, schedule string) error {
	vol := groupVol(cfg.Pool, group)
	if _, err := os.Stat(vol); err != nil {
		fmt.Printf("%s has no subvolume yet\n", group)
		return nil
	}
	if err := mkdirRoot(groupSnapRoot(cfg.Pool, group), 0o750); err != nil {
		return err
	}
	clients, err := folderNames(cfg.Pool, group)
	if err != nil {
		return err
	}
	snap, err := snapshotName(schedule, time.Now().UTC())
	if err != nil {
		return err
	}
	dest := groupSnapshot(cfg.Pool, group, snap)
	if _, err := os.Stat(dest); os.IsNotExist(err) {
		if err := run("btrfs", "subvolume", "snapshot", "-r", vol, dest); err != nil {
			return err
		}
		fmt.Printf("snapshot %s/%s\n", group, snap)
	} else if err != nil {
		return err
	} else {
		fmt.Printf("snapshot %s/%s already exists\n", group, snap)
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
	if err := saveState(st); err != nil {
		return err
	}
	return pruneGroup(cfg, group)
}

func folderNames(pool, group string) ([]string, error) {
	entries, err := os.ReadDir(groupVol(pool, group))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && validateClient(e.Name()) == nil {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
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

func pruneGroup(cfg config.Config, group string) error {
	names, err := listGroupSnapshots(cfg.Pool, group)
	if err != nil {
		return err
	}
	pol := retainPolicy(policyOf(cfg, group))
	for _, old := range retain.Drop(names, pol) {
		if err := deleteSnapshotTree(groupSnapshot(cfg.Pool, group, old)); err != nil {
			return err
		}
		fmt.Printf("pruned %s/%s\n", group, old)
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
	names, err := listAllSnapshots(pool)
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
