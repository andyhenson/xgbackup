package monitor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestBackupAndDiskWords(t *testing.T) {
	if BackupWord(true, "") != "OK" {
		t.Fatal("ok")
	}
	if BackupWord(false, "no snapshot yet") != "Warn" {
		t.Fatal("warn")
	}
	if BackupWord(false, "connection failed") != "Fail" {
		t.Fatal("fail")
	}
	if BackupWord(false, "") != "Fail" {
		t.Fatal("empty error")
	}
	if OverallBackup(nil) != "OK" {
		t.Fatal("no clients")
	}
	if OverallBackup([]string{"OK", "Warn"}) != "Warn" {
		t.Fatal("warn overall")
	}
	if OverallBackup([]string{"Warn", "Fail", "OK"}) != "Fail" {
		t.Fatal("fail overall")
	}
	if DiskWord("good", false) != "OK" || DiskWord("", false) != "OK" {
		t.Fatal("disk ok")
	}
	if DiskWord("good", true) != "Warn" {
		t.Fatal("disk warn")
	}
	if DiskWord("statfs failed", true) != "Fail" {
		t.Fatal("disk fail beats missing")
	}
}

func TestScheduleUploads(t *testing.T) {
	if !ScheduleUploads("daily") || !ScheduleUploads("hourly") {
		t.Fatal("daily and hourly upload")
	}
	for _, schedule := range []string{"weekly", "monthly", "yearly", ""} {
		if ScheduleUploads(schedule) {
			t.Fatalf("%s should not upload", schedule)
		}
	}
}

func TestDelays(t *testing.T) {
	if InitialDelay(600) != 0 {
		t.Fatal(InitialDelay(600))
	}
	if InitialDelay(601) != time.Second {
		t.Fatal(InitialDelay(601))
	}
	if RetryDelay(0) != 30*time.Second {
		t.Fatal(RetryDelay(0))
	}
	if RetryDelay(127) != 30*time.Second {
		t.Fatal(RetryDelay(127))
	}
	if RetryDelay(126) != 156*time.Second {
		t.Fatal(RetryDelay(126))
	}
}

func TestParsePoolShow(t *testing.T) {
	one := "Label: none\n\tTotal devices 1 FS bytes used 1.00GiB\n\tdevid    1 size 10.00GiB used 1.00GiB path /dev/nvme1n1\n"
	disks, missing := ParsePoolShow(one)
	if disks != nil || missing {
		t.Fatalf("single disk %#v %v", disks, missing)
	}
	two := "\tdevid    1 size 10.00GiB used 1.00GiB path /dev/sda\n\tdevid    2 size 10.00GiB used 0 path MISSING\n*** Some devices missing\n"
	disks, missing = ParsePoolShow(two)
	if !missing || len(disks) != 2 || disks[0].Name != "sda" || disks[0].State != "OK" || disks[1].State != "Fail" {
		t.Fatalf("%#v %v", disks, missing)
	}
}

func TestBuildBodyTrim(t *testing.T) {
	when := time.Date(2026, 11, 24, 18, 30, 0, 0, time.UTC)
	clients := make([]ClientBackup, 40)
	for i := range clients {
		clients[i] = ClientBackup{Name: fmt.Sprintf("account-%02d-with-a-long-name", i), OK: false, Error: "connection failed"}
	}
	body, err := BuildBody(Input{
		When:           when,
		Account:        "mycompany.org",
		Name:           "vault-1",
		Password:       "secret-password",
		DiskStatus:     "good",
		DiskUsage:      44,
		LatestSnapshot: "snap-20261124",
		Disks:          []Disk{{Name: "sda", State: "OK"}, {Name: "sdb", State: "Fail"}},
		Clients:        clients,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(body) > MaxBody {
		t.Fatalf("len %d", len(body))
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["Backups"]; ok {
		t.Fatal("backups should be dropped")
	}
	disks, ok := got["Disks"].([]any)
	if !ok || len(disks) != 2 {
		t.Fatal("disks kept")
	}
	if got["Date"] != "20261124T18" || got["BackupStatus"] != "Fail" || got["DiskStatus"] != "OK" || got["ServerStatus"] != "OK" {
		t.Fatalf("%v", got)
	}
	if got["Password"] != "secret-password" || got["LatestSnapshot"] != "snap-20261124" {
		t.Fatalf("%v", got)
	}

	_, err = BuildBody(Input{
		When:     when,
		Account:  "a",
		Name:     "n",
		Password: strings.Repeat("p", 1200),
	})
	if err == nil || !strings.Contains(err.Error(), "999") {
		t.Fatal(err)
	}

	small, err := BuildBody(Input{
		When:       when,
		Account:    "a",
		Name:       "n",
		Password:   "p",
		DiskStatus: "good",
		DiskUsage:  12,
		Clients:    []ClientBackup{{Name: "xgb-demo", OK: false, Error: "no snapshot yet"}},
		Disks:      []Disk{{Name: "sda", State: "OK"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got = map[string]any{}
	if err := json.Unmarshal(small, &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["Disks"]; ok {
		t.Fatal("single disk omitted")
	}
	backups, ok := got["Backups"].(map[string]any)
	if !ok || backups["xgb-demo"] != "Warn" || got["BackupStatus"] != "Warn" {
		t.Fatalf("%v", got)
	}
}

func TestSaveAuthMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "monitor-auth.json")
	if err := SaveAuth(path, Auth{Account: "@test.org", Name: "vault", Password: "secret-password"}); err != nil {
		t.Fatal(err)
	}
	auth, err := LoadAuth(path)
	if err != nil || auth.Password != "secret-password" || auth.Account != "@test.org" {
		t.Fatalf("%+v %v", auth, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("mode %o", info.Mode().Perm())
		}
	}
	missing, err := LoadAuth(filepath.Join(dir, "nope.json"))
	if err != nil || missing.Password != "" {
		t.Fatal(err)
	}
}

func TestUploadSuccessAndRetries(t *testing.T) {
	when := time.Date(2026, 11, 24, 18, 5, 0, 0, time.UTC)
	build := func() ([]byte, error) {
		return BuildBody(Input{
			When: when, Account: "mycompany.org", Name: "vault-1", Password: "secret-password",
			DiskStatus: "good", DiskUsage: 63, LatestSnapshot: "snap-20261124",
		})
	}
	t.Run("success", func(t *testing.T) {
		var posts int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			posts++
			if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("request %s %s", r.Method, r.Header.Get("Content-Type"))
			}
			w.WriteHeader(http.StatusNoContent)
		}))
		defer srv.Close()
		res, sleeps, path := runUpload(t, srv, build, func() uint64 { return 601 })
		if !res.OK || res.Attempts != 1 || posts != 1 {
			t.Fatalf("%+v posts %d", res, posts)
		}
		if len(sleeps) != 1 || sleeps[0] != time.Second {
			t.Fatalf("sleeps %v", sleeps)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "secret-password") {
			t.Fatal("result stored the password")
		}
	})
	t.Run("retry", func(t *testing.T) {
		var posts int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			posts++
			if posts == 1 {
				http.Error(w, "busy", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}))
		defer srv.Close()
		res, sleeps, _ := runUpload(t, srv, build, func() uint64 { return 0 })
		if !res.OK || res.Attempts != 2 || posts != 2 {
			t.Fatalf("%+v posts %d", res, posts)
		}
		if len(sleeps) != 2 || sleeps[0] != 0 || sleeps[1] != 30*time.Second {
			t.Fatalf("sleeps %v", sleeps)
		}
	})
	t.Run("give up", func(t *testing.T) {
		var posts int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			posts++
			http.Error(w, "down", http.StatusBadGateway)
		}))
		defer srv.Close()
		res, sleeps, _ := runUpload(t, srv, build, func() uint64 { return 126 })
		if res.OK || res.Attempts != MaxAttempts || posts != MaxAttempts {
			t.Fatalf("%+v posts %d", res, posts)
		}
		if len(sleeps) != MaxAttempts || sleeps[0] != 126*time.Second || sleeps[1] != 156*time.Second {
			t.Fatalf("sleeps %v", sleeps)
		}
		if !strings.Contains(res.Error, "down") {
			t.Fatal(res.Error)
		}
	})
	t.Run("missing url", func(t *testing.T) {
		var sleeps []time.Duration
		res := Runner{
			ResultPath: filepath.Join(t.TempDir(), "result.json"),
			Build:      build,
			Sleep:      func(d time.Duration) { sleeps = append(sleeps, d) },
			Now:        func() time.Time { return when },
			Random:     func() uint64 { return 1 },
		}.Run()
		if res.OK || len(sleeps) != 0 || res.Error != "monitor url is missing" {
			t.Fatalf("%+v %v", res, sleeps)
		}
	})
	t.Run("body too long", func(t *testing.T) {
		var posts int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			posts++
			w.WriteHeader(http.StatusNoContent)
		}))
		defer srv.Close()
		res, sleeps, _ := runUpload(t, srv, func() ([]byte, error) {
			return nil, fmt.Errorf("JSON body is longer than 999 characters")
		}, func() uint64 { return 0 })
		if res.OK || posts != 0 || res.Attempts != 1 || len(sleeps) != 1 {
			t.Fatalf("%+v posts %d sleeps %v", res, posts, sleeps)
		}
	})
}

func runUpload(t *testing.T, srv *httptest.Server, build func() ([]byte, error), random func() uint64) (Result, []time.Duration, string) {
	t.Helper()
	var sleeps []time.Duration
	path := filepath.Join(t.TempDir(), "monitor-upload.json")
	res := Runner{
		URL:        srv.URL,
		ResultPath: path,
		Build:      build,
		Sleep:      func(d time.Duration) { sleeps = append(sleeps, d) },
		Random:     random,
		Now: func() time.Time {
			return time.Date(2026, 11, 24, 18, 5, 0, 0, time.UTC)
		},
		Client: srv.Client(),
	}.Run()
	return res, sleeps, path
}
