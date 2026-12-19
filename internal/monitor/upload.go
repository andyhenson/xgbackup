package monitor

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	DelayMod    = 600
	RetryMin    = 30
	RetryMod    = 127
	MaxAttempts = 10
)

// InitialDelay is (R % 600) seconds, the stagger before the first attempt.
func InitialDelay(r uint64) time.Duration {
	return time.Duration(r%DelayMod) * time.Second
}

// RetryDelay is (30 + (R % 127)) seconds between attempts.
func RetryDelay(r uint64) time.Duration {
	return time.Duration(RetryMin+r%RetryMod) * time.Second
}

// RandomR is the per-run value used for both delays.
func RandomR() uint64 {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return uint64(time.Now().UnixNano())
	}
	return binary.BigEndian.Uint64(buf[:])
}

// Runner posts status until the monitor accepts it, or ten attempts have failed.
type Runner struct {
	URL        string
	ResultPath string
	Build      func() ([]byte, error)
	Sleep      func(time.Duration)
	Random     func() uint64
	Now        func() time.Time
	Client     *http.Client
}

// Run sleeps, posts, and writes the local result. A build error is not retried.
func (r Runner) Run() Result {
	now := r.Now
	if now == nil {
		now = time.Now
	}
	sleep := r.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	random := r.Random
	if random == nil {
		random = RandomR
	}
	client := r.Client
	if client == nil {
		client = NewClient()
	}
	res := Result{Time: now().UTC().Format(time.RFC3339)}
	url := strings.TrimSpace(r.URL)
	if url == "" {
		res.Error = "monitor url is missing"
		_ = SaveResult(r.ResultPath, res)
		return res
	}
	if r.Build == nil {
		res.Error = "monitor status is missing"
		_ = SaveResult(r.ResultPath, res)
		return res
	}
	n := random()
	sleep(InitialDelay(n))
	var last error
	for attempt := 1; attempt <= MaxAttempts; attempt++ {
		res.Attempts = attempt
		body, err := r.Build()
		if err != nil {
			last = err
			break
		}
		if err = postJSON(client, url, body); err == nil {
			res.OK = true
			res.Error = ""
			res.Time = now().UTC().Format(time.RFC3339)
			_ = SaveResult(r.ResultPath, res)
			return res
		}
		last = err
		if attempt < MaxAttempts {
			sleep(RetryDelay(n))
		}
	}
	res.OK = false
	if last != nil {
		res.Error = last.Error()
	}
	res.Time = now().UTC().Format(time.RFC3339)
	_ = SaveResult(r.ResultPath, res)
	return res
}

// NewClient posts once per attempt and does not follow redirects with the password.
func NewClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// FailKind is how a monitor upload failed.
type FailKind int

const (
	FailOther FailKind = iota
	FailConnection
	FailPassword
)

// UploadError separates a bad connection, a rejected password, and anything else.
type UploadError struct {
	Kind FailKind
	Err  error
}

func (e *UploadError) Error() string { return e.Err.Error() }

func (e *UploadError) Unwrap() error { return e.Err }

// Classify says whether err is the connection, the password, or some other issue.
func Classify(err error) FailKind {
	var up *UploadError
	if errors.As(err, &up) {
		return up.Kind
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return FailConnection
	}
	return FailOther
}

// PostOnce uploads one payload and does not retry.
func PostOnce(url string, body []byte) error {
	return postJSON(NewClient(), url, body)
}

func postJSON(client *http.Client, url string, body []byte) error {
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return &UploadError{Kind: FailOther, Err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return &UploadError{Kind: FailConnection, Err: err}
	}
	defer resp.Body.Close()
	slurp, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	msg := strings.TrimSpace(string(slurp))
	if msg == "" {
		msg = resp.Status
	}
	kind := FailOther
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		kind = FailPassword
	}
	return &UploadError{Kind: kind, Err: fmt.Errorf("upload %s", msg)}
}
