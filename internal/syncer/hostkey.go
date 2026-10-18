package syncer

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// HostAddress is the known_hosts marker for host and port.
func HostAddress(host string, port int) string {
	if port == 0 || port == 22 {
		return host
	}
	return fmt.Sprintf("[%s]:%d", host, port)
}

// Fingerprint is the SHA256 host key fingerprint shown before it is saved.
func Fingerprint(key ssh.PublicKey) string {
	return ssh.FingerprintSHA256(key)
}

// SignerFromFile reads a client private key.
func SignerFromFile(path string) (ssh.Signer, error) {
	return readKey(path)
}

type staticAddr struct{ s string }

func (a staticAddr) Network() string { return "tcp" }
func (a staticAddr) String() string  { return a.s }

var errCaptured = errors.New("host key captured")

// CaptureHostKey connects far enough to read the server host key.
func CaptureHostKey(host string, port int) (ssh.PublicKey, error) {
	if port == 0 {
		port = 22
	}
	var got ssh.PublicKey
	cfg := &ssh.ClientConfig{
		User: "xgbackup-probe",
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			got = key
			return errCaptured
		},
		Timeout: 15 * time.Second,
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", addr, 15*time.Second)
	if err != nil {
		return nil, Classify(err)
	}
	_, _, _, err = ssh.NewClientConn(conn, addr, cfg)
	conn.Close()
	if got == nil {
		if err == nil {
			return nil, fmt.Errorf("no host key from %s", addr)
		}
		return nil, Classify(err)
	}
	return got, nil
}

// HostKeyStatus reports whether knownPath already trusts key.
// mismatch is true when a different key is stored for this host.
func HostKeyStatus(knownPath, host string, port int, key ssh.PublicKey) (known bool, mismatch bool, err error) {
	if port == 0 {
		port = 22
	}
	if _, err := os.Stat(knownPath); err != nil {
		if os.IsNotExist(err) {
			return false, false, nil
		}
		return false, false, err
	}
	cb, err := knownhosts.New(knownPath)
	if err != nil {
		return false, false, err
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	err = cb(addr, staticAddr{addr}, key)
	if err == nil {
		return true, false, nil
	}
	var ke *knownhosts.KeyError
	if errors.As(err, &ke) {
		return false, len(ke.Want) > 0, nil
	}
	return false, false, err
}

// SaveHostKey appends key to knownPath.
func SaveHostKey(knownPath, host string, port int, key ssh.PublicKey) error {
	if port == 0 {
		port = 22
	}
	if err := os.MkdirAll(filepath.Dir(knownPath), 0o700); err != nil {
		return err
	}
	line := strings.TrimSpace(knownhosts.Line([]string{HostAddress(host, port)}, key))
	f, err := os.OpenFile(knownPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "%s\n", line)
	return err
}

// EnsureHostKey saves the server host key after accept returns true.
// A changed key is refused until that line is removed from knownPath.
func EnsureHostKey(host string, port int, knownPath string, accept func(fingerprint string) (bool, error)) error {
	key, err := CaptureHostKey(host, port)
	if err != nil {
		return err
	}
	known, mismatch, err := HostKeyStatus(knownPath, host, port, key)
	if err != nil {
		return err
	}
	if mismatch {
		return fmt.Errorf("host key for %s has changed; remove it from %s and accept the new key", host, knownPath)
	}
	if known {
		return nil
	}
	ok, err := accept(Fingerprint(key))
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("host key was not accepted")
	}
	return SaveHostKey(knownPath, host, port, key)
}
