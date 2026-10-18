//go:build linux

package vault

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocalPubCandidates(t *testing.T) {
	pool := filepath.Join("/mnt", "old", "var", "lib", "xgbackup", "pool")
	got := localPubCandidates(pool, "xgb-demo")
	if len(got) != 2 {
		t.Fatalf("%v", got)
	}
	if got[0] != filepath.Join(pool, "clients", "xgb-demo", "key.pub") {
		t.Fatalf("pool key %s", got[0])
	}
	wantEtc := filepath.Join("/mnt", "old", "etc", "xgbackup", "clients", "xgb-demo.key.pub")
	if got[1] != wantEtc {
		t.Fatalf("etc key %s", got[1])
	}
	only := localPubCandidates(filepath.Join("/mnt", "pool"), "xgb-demo")
	if len(only) != 1 {
		t.Fatalf("pool-only %v", only)
	}
}

func TestRemotePubCandidates(t *testing.T) {
	got := remotePubCandidates("/var/lib/xgbackup/pool", "xgb-demo")
	if len(got) != 2 || got[1] != "/etc/xgbackup/clients/xgb-demo.key.pub" {
		t.Fatalf("%v", got)
	}
}

func TestMirrorTree(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "drop")
	dst := filepath.Join(root, "dest")
	if err := os.MkdirAll(filepath.Join(src, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "nested", "a.txt"), []byte("copied\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "old.txt"), []byte("gone\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := mirrorTree(src, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "old.txt")); !os.IsNotExist(err) {
		t.Fatal("old file kept")
	}
	data, err := os.ReadFile(filepath.Join(dst, "nested", "a.txt"))
	if err != nil || string(data) != "copied\n" {
		t.Fatalf("copied %q %v", data, err)
	}
	if err := os.Remove(filepath.Join(src, "nested", "a.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "b.txt"), []byte("newer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := mirrorTree(src, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "nested", "a.txt")); !os.IsNotExist(err) {
		t.Fatal("removed source file kept")
	}
	data, err = os.ReadFile(filepath.Join(dst, "b.txt"))
	if err != nil || string(data) != "newer\n" {
		t.Fatalf("newer %q %v", data, err)
	}
}

func TestListLocalClientsSkipsSnapshots(t *testing.T) {
	pool := t.TempDir()
	drop := filepath.Join(pool, "clients", "xgb-demo", "jail", "drop")
	if err := os.MkdirAll(drop, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(pool, "snaps", "daily-20261018", "xgb-demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pool, "snaps", "daily-20261018", "xgb-demo", "secret.txt"), []byte("nope\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	names, err := (&pull{local: pool}).clients()
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0] != "xgb-demo" {
		t.Fatalf("%v", names)
	}
}
