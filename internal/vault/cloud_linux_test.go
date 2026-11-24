//go:build linux

package vault

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPublicGitURL(t *testing.T) {
	ok := []string{
		"https://github.com/andyhenson/xgbackup.git",
		"git@github.com:andyhenson/xgbackup.git",
		"ssh://git@github.com/andyhenson/xgbackup.git",
		"/tmp/xg-cloud-work",
	}
	for _, raw := range ok {
		if _, err := publicGitURL(raw); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
	}
	bad := []string{
		"https://user:token@github.com/org/repo.git",
		"https://token@github.com/org/repo.git",
		"-mirror",
		"/tmp/../etc/passwd",
		"",
	}
	for _, raw := range bad {
		if _, err := publicGitURL(raw); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}

func TestNormalizeScp(t *testing.T) {
	src, err := normalizeSource(CloudSource{Name: "docs", Kind: "scp", Host: "backup.example", User: "backup", Path: "/data/"})
	if err != nil {
		t.Fatal(err)
	}
	if src.Host != "backup.example" || src.User != "backup" {
		t.Fatalf("%+v", src)
	}
	if _, err := normalizeSource(CloudSource{Name: "docs", Kind: "scp", Host: "-bad", User: "backup", Path: "/data"}); err == nil {
		t.Fatal("accepted a bad host")
	}
}

func TestStayInDrop(t *testing.T) {
	if err := stayIn("/pool/drop", "/pool/drop/mirror.git"); err != nil {
		t.Fatal(err)
	}
	if err := stayIn("/pool/drop", "/pool/drop/../jail"); err == nil {
		t.Fatal("path escaped the drop")
	}
}

func TestMirrorGitLocal(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	src := t.TempDir()
	gitEnv := append(os.Environ(), "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com")
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = src
		cmd.Env = gitEnv
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %s", args, out)
		}
	}
	run("init")
	if err := os.WriteFile(filepath.Join(src, "hello.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "hello.txt")
	run("commit", "-m", "first")
	drop := t.TempDir()
	if err := mirrorGit(drop, CloudSource{Name: "demo", Kind: "git", URL: src}); err != nil {
		t.Fatal(err)
	}
	mirror := filepath.Join(drop, "demo.git")
	if _, err := os.Stat(filepath.Join(mirror, "HEAD")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "hello.txt"), []byte("hello\nmore\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "hello.txt")
	run("commit", "-m", "second")
	if err := mirrorGit(drop, CloudSource{Name: "demo", Kind: "git", URL: src}); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "--git-dir", mirror, "rev-parse", "HEAD")
	got, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command("git", "-C", src, "rev-parse", "HEAD")
	want, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("mirror %s source %s", got, want)
	}
}

func TestSyncRcloneMissingBinary(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	drop := t.TempDir()
	err := pullSource(drop, CloudConfig{Client: defaultCloudClient}, CloudSource{Name: "docs", Kind: "rclone", Device: "onedrive", Path: "Documents"})
	if err == nil || err.Error() != "rclone is not installed" {
		t.Fatalf("got %v", err)
	}
	entries, err := os.ReadDir(drop)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("drop changed: %v", entries)
	}
}

func TestSyncRcloneStandIn(t *testing.T) {
	bin := t.TempDir()
	script := filepath.Join(bin, "rclone")
	body := "#!/bin/sh\nif [ \"$1\" = listremotes ]; then echo localtest:; exit 0; fi\n" +
		"if [ \"$1\" = sync ]; then /bin/mkdir -p \"$3\" && /bin/cp -a \"${2#localtest:}/.\" \"$3/\"; exit; fi\nexit 1\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	prev := rcloneConfigPath
	rcloneConfigPath = filepath.Join(t.TempDir(), "rclone.conf")
	t.Cleanup(func() { rcloneConfigPath = prev })
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	drop := t.TempDir()
	err := syncRclone(drop, CloudSource{Name: "docs", Kind: "rclone", Device: "localtest", Path: src})
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(drop, "docs", "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "a\n" {
		t.Fatalf("got %q", got)
	}
}
