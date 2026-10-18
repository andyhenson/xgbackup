//go:build linux

package vault

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/xgbackup/xgbackup/internal/access"
	"github.com/xgbackup/xgbackup/internal/config"
)

type copyBody struct {
	From       string `json:"from"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	User       string `json:"user"`
	Key        string `json:"key"`
	RemotePool string `json:"remote_pool"`
	AcceptHost bool   `json:"accept_host"`
	Yes        bool   `json:"yes"`
}

func (b copyBody) source() CopySource {
	return CopySource{
		From:       b.From,
		Host:       b.Host,
		Port:       b.Port,
		User:       b.User,
		Key:        b.Key,
		RemotePool: b.RemotePool,
		AcceptHost: b.AcceptHost,
	}
}

func allowCopy(actor string) error {
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		return err
	}
	if !access.AllowConfigure(cfg.SetupUsers, actor, webConfigured(cfg.Web)) {
		return fmt.Errorf("%s cannot copy a vault", actor)
	}
	return nil
}

func handleCopyPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	actor, err := peerName(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if err := allowCopy(actor); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	var body copyBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	preview, err := PreviewCopy(cfg.Pool, body.source())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(preview)
}

func handleCopy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	actor, err := peerName(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if err := allowCopy(actor); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	var body copyBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !body.Yes {
		http.Error(w, "confirmation is required", http.StatusBadRequest)
		return
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	result, err := Copy(cfg.Pool, body.source())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	fmt.Fprintf(w, "copied %s\n%s\n", strings.Join(result.Clients, ", "), strings.Join(result.Notes, "\n"))
}
