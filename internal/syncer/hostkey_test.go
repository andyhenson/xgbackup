package syncer

import (
	"crypto/ed25519"
	"crypto/rand"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestSaveHostKeyRoundTrip(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "known_hosts")
	if err := SaveHostKey(path, "10.4.1.33", 22, signer.PublicKey()); err != nil {
		t.Fatal(err)
	}
	known, mismatch, err := HostKeyStatus(path, "10.4.1.33", 22, signer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	if !known || mismatch {
		t.Fatalf("known=%v mismatch=%v", known, mismatch)
	}
	_, other, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	otherSigner, err := ssh.NewSignerFromKey(other)
	if err != nil {
		t.Fatal(err)
	}
	known, mismatch, err = HostKeyStatus(path, "10.4.1.33", 22, otherSigner.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	if known || !mismatch {
		t.Fatalf("other key known=%v mismatch=%v", known, mismatch)
	}
	if Fingerprint(signer.PublicKey()) == "" {
		t.Fatal("empty fingerprint")
	}
}
