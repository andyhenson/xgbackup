//go:build linux

package vault

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/xgbackup/xgbackup/internal/config"
)

type copyJob struct {
	Kind     string     `json:"kind"`
	Path     string     `json:"path,omitempty"`
	Host     string     `json:"host,omitempty"`
	User     string     `json:"user,omitempty"`
	Share    string     `json:"share,omitempty"`
	Protocol string     `json:"protocol,omitempty"`
	Seen     bool       `json:"seen"`
	IsVault  bool       `json:"is_vault"`
	Started  bool       `json:"started"`
	Done     bool       `json:"done"`
	Message  string     `json:"message,omitempty"`
	Items    []copyItem `json:"items"`
}

type copyItem struct {
	Name        string `json:"name"`
	From        string `json:"from"`
	Group       string `json:"group"`
	Which       string `json:"which"`
	CurrentFrom string `json:"current_from"`
	CopySnaps   bool   `json:"copy_snaps"`
	Percent     int    `json:"percent"`
	Finished    string `json:"finished,omitempty"`
}

func loadCopyJob() (copyJob, error) {
	data, err := os.ReadFile(config.CopyJobPath)
	if err != nil {
		if os.IsNotExist(err) {
			return copyJob{Message: "Copying not started yet; click Start Copy to start"}, nil
		}
		return copyJob{}, err
	}
	var job copyJob
	if err := json.Unmarshal(data, &job); err != nil {
		return copyJob{}, err
	}
	if job.Message == "" && !job.Started {
		job.Message = "Copying not started yet; click Start Copy to start"
	}
	return job, nil
}

func saveCopyJob(job copyJob) error {
	if err := os.MkdirAll(filepath.Dir(config.CopyJobPath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(job, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(config.CopyJobPath, data, 0o644)
}

func AttachCopy(kind, path, host, user, share string) (copyJob, error) {
	job := copyJob{Kind: kind, Path: path, Host: host, User: user, Share: share, Seen: true}
	if kind == "disk" {
		job.IsVault = looksLikeVault(path)
		job.Protocol = "local"
	} else if err := exec.Command("ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=8", user+"@"+host, "echo ok").Run(); err == nil {
		job.Protocol = "rsync"
		job.IsVault = true
	} else {
		job.Protocol = "smb"
		job.IsVault = false
	}
	job.Message = "Copying not started yet; click Start Copy to start"
	return job, saveCopyJob(job)
}

func looksLikeVault(path string) bool {
	for _, name := range []string{"main", "snap", "drop"} {
		if st, err := os.Stat(filepath.Join(path, name)); err == nil && st.IsDir() {
			return true
		}
	}
	return false
}

func QueueAllFolders(group, which, current string, copySnaps bool) error {
	job, err := loadCopyJob()
	if err != nil {
		return err
	}
	if !job.Seen {
		return fmt.Errorf("attach a disk or host first")
	}
	names, err := sourceFolders(job, "")
	if err != nil {
		return err
	}
	if group == "" {
		group = "main"
	}
	for _, name := range names {
		job.Items = append(job.Items, copyItem{
			Name: name, From: name, Group: group, Which: which, CurrentFrom: current, CopySnaps: copySnaps,
		})
	}
	job.Started = false
	job.Done = false
	job.Message = "Copying not started yet; click Start Copy to start"
	return saveCopyJob(job)
}

func QueueFolder(name, from, group, which, current string, copySnaps bool) error {
	job, err := loadCopyJob()
	if err != nil {
		return err
	}
	if group == "" {
		group = "main"
	}
	if name == "" {
		name = from
	}
	job.Items = append(job.Items, copyItem{
		Name: name, From: from, Group: group, Which: which, CurrentFrom: current, CopySnaps: copySnaps,
	})
	job.Started = false
	job.Done = false
	job.Message = "Copying not started yet; click Start Copy to start"
	return saveCopyJob(job)
}

func RemoveCopyItem(index int) error {
	job, err := loadCopyJob()
	if err != nil {
		return err
	}
	if index < 0 || index >= len(job.Items) {
		return fmt.Errorf("no such folder")
	}
	if job.Items[index].Finished == "" && job.Started && !job.Done {
		return fmt.Errorf("that folder is already copying")
	}
	job.Items = append(job.Items[:index], job.Items[index+1:]...)
	return saveCopyJob(job)
}

func StartCopyJob() error {
	job, err := loadCopyJob()
	if err != nil {
		return err
	}
	if len(job.Items) == 0 {
		return fmt.Errorf("add a folder first")
	}
	job.Started = true
	job.Done = false
	job.Message = "Copying"
	if err := saveCopyJob(job); err != nil {
		return err
	}
	return run("systemctl", "start", "--no-block", "xgbackup-copy.service")
}

func PrintCopyJob() error {
	job, err := loadCopyJob()
	if err != nil {
		return err
	}
	fmt.Println(job.Message)
	for _, item := range job.Items {
		fmt.Printf("%s from %s %d%% %s\n", item.Name, item.From, item.Percent, item.Finished)
	}
	return nil
}

func RunCopyJob() error {
	if err := requireRoot(); err != nil {
		return err
	}
	job, err := loadCopyJob()
	if err != nil {
		return err
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	for i := range job.Items {
		if job.Items[i].Finished != "" {
			continue
		}
		if err := copyOne(&job, i, cfg.Pool); err != nil {
			job.Message = err.Error()
			_ = saveCopyJob(job)
			return err
		}
	}
	job.Done = true
	job.Message = "Copy completed ok"
	return saveCopyJob(job)
}

var percentRE = regexp.MustCompile(`(\d+)%`)

func copyOne(job *copyJob, index int, pool string) error {
	item := &job.Items[index]
	if err := EnsureGroup(pool, item.Group); err != nil {
		return err
	}
	if err := AddFolder(pool, item.Group, item.Name, item.Name, dropSSH); err != nil && !os.IsExist(err) {
		if !strings.Contains(err.Error(), "already") {
			return err
		}
	}
	dest := filepath.Join(groupVol(pool, item.Group), item.Name)
	src, err := itemSource(job, item)
	if err != nil {
		return err
	}
	if err := rsyncTo(job, src, dest, func(p int) {
		item.Percent = p
		_ = saveCopyJob(*job)
	}); err != nil {
		return err
	}
	if item.CopySnaps && job.IsVault {
		if err := copySelectedSnaps(job, item, pool); err != nil {
			return err
		}
	}
	item.Percent = 100
	item.Finished = time.Now().UTC().Format(time.RFC3339)
	return saveCopyJob(*job)
}

func itemSource(job *copyJob, item *copyItem) (string, error) {
	root, err := jobRoot(job)
	if err != nil {
		return "", err
	}
	if item.CurrentFrom != "" && item.CurrentFrom != "latest" {
		return filepath.Join(root, "snap", "main", item.CurrentFrom, item.From), nil
	}
	for _, base := range []string{filepath.Join(root, "main", item.From), filepath.Join(root, "drop", item.From), filepath.Join(root, item.From)} {
		if st, err := os.Stat(base); err == nil && st.IsDir() {
			return base, nil
		}
	}
	return filepath.Join(root, item.From), nil
}

func jobRoot(job *copyJob) (string, error) {
	if job.Kind == "disk" {
		return job.Path, nil
	}
	if job.Protocol == "rsync" {
		if job.Path != "" {
			return job.Path, nil
		}
		return "/xgback", nil
	}
	if job.Protocol == "smb" {
		mnt := "/var/lib/xgbackup/copy-mnt"
		if err := os.MkdirAll(mnt, 0o755); err != nil {
			return "", err
		}
		share := job.Share
		if share == "" {
			share = "xgback"
		}
		_ = exec.Command("mount", "-t", "cifs", "//"+job.Host+"/"+share, mnt).Run()
		return mnt, nil
	}
	return "", fmt.Errorf("remote rsync sources are read through ssh in rsyncTo")
}

func rsyncTo(job *copyJob, src, dest string, progress func(int)) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	from := src + "/"
	if job != nil && job.Protocol == "rsync" {
		from = job.User + "@" + job.Host + ":" + src + "/"
	}
	cmd := exec.Command("rsync", "-aHAX", "-c", "--info=progress2", "-e", "ssh -o BatchMode=yes", from, dest+"/")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		if m := percentRE.FindStringSubmatch(sc.Text()); len(m) == 2 && progress != nil {
			var n int
			fmt.Sscanf(m[1], "%d", &n)
			progress(n)
		}
	}
	return cmd.Wait()
}

func copySelectedSnaps(job *copyJob, item *copyItem, pool string) error {
	root, err := jobRoot(job)
	if err != nil || root == "" {
		return err
	}
	names, err := listNames(job, filepath.Join(root, "snap", "main"))
	if err != nil || len(names) == 0 {
		return nil
	}
	if len(names) == 0 {
		return nil
	}
	latest := names[len(names)-1]
	var chosen []string
	chosen = append(chosen, latest)
	for _, name := range names {
		if name == latest {
			continue
		}
		if item.Which == "current" {
			continue
		}
		if strings.Contains(name, "T") {
			continue
		}
		day := strings.TrimPrefix(name, "snap-")
		if len(day) < 8 {
			continue
		}
		if strings.HasSuffix(day, "0101") && (item.Which == "yearly" || item.Which == "monthly") {
			chosen = append(chosen, name)
			continue
		}
		if strings.HasSuffix(day, "01") && item.Which == "monthly" {
			chosen = append(chosen, name)
		}
	}
	for _, name := range chosen {
		src := filepath.Join(root, "snap", "main", name, item.From)
		work := filepath.Join(pool, ".copy-work")
		_ = deleteSnapshot(work)
		if err := run("btrfs", "subvolume", "create", work); err != nil {
			return err
		}
		if err := rsyncTo(job, src, work, nil); err != nil {
			return err
		}
		dest := groupSnapshot(pool, item.Group, name)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if _, err := os.Stat(dest); os.IsNotExist(err) {
			if err := run("btrfs", "subvolume", "snapshot", "-r", work, dest); err != nil {
				return err
			}
		}
		_ = deleteSnapshot(work)
	}
	return nil
}

func sourceFolders(job copyJob, group string) ([]string, error) {
	root, err := jobRoot(&job)
	if err != nil {
		return nil, err
	}
	if root == "" {
		return nil, fmt.Errorf("this source is remote; add each folder")
	}
	dir := root
	if group != "" {
		dir = filepath.Join(root, group)
	} else if st, err := os.Stat(filepath.Join(root, "main")); err == nil && st.IsDir() {
		dir = filepath.Join(root, "main")
	} else if st, err := os.Stat(filepath.Join(root, "drop")); err == nil && st.IsDir() {
		dir = filepath.Join(root, "drop")
	}
	if job.Protocol == "rsync" {
		out, err := exec.Command("ssh", "-o", "BatchMode=yes", job.User+"@"+job.Host, "ls", "-1", dir).Output()
		if err != nil {
			return nil, err
		}
		var names []string
		for _, name := range strings.Split(string(out), "\n") {
			name = strings.TrimSpace(name)
			if validateClient(name) == nil && name != "" {
				names = append(names, name)
			}
		}
		return names, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && validateClient(e.Name()) == nil {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

func listNames(job *copyJob, dir string) ([]string, error) {
	if job.Protocol == "rsync" {
		out, err := exec.Command("ssh", "-o", "BatchMode=yes", job.User+"@"+job.Host, "ls", "-1", dir).Output()
		if err != nil {
			return nil, err
		}
		var names []string
		for _, name := range strings.Split(string(out), "\n") {
			name = strings.TrimSpace(name)
			if strings.HasPrefix(name, "snap-") {
				names = append(names, name)
			}
		}
		return names, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "snap-") {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

func SourceFolders(group string) ([]string, error) {
	job, err := loadCopyJob()
	if err != nil {
		return nil, err
	}
	return sourceFolders(job, group)
}
