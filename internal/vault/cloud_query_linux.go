//go:build linux

package vault

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/xgbackup/xgbackup/internal/config"
)

type cloudBody struct {
	Action string      `json:"action"`
	Source CloudSource `json:"source"`
	Name   string      `json:"name"`
	Daily  string      `json:"daily"`
}

func allowCloud(actor string) error {
	if err := allowCopy(actor); err != nil {
		return fmt.Errorf("%s cannot configure cloud sources", actor)
	}
	return nil
}

func handleCloud(w http.ResponseWriter, r *http.Request) {
	actor, err := peerName(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if err := allowCloud(actor); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if r.Method == http.MethodGet {
		text, err := CloudText()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, text)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	var body cloudBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	cfg, err := config.Load(config.ConfigPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	switch body.Action {
	case "add":
		err = AddCloudSource(body.Source)
	case "remove":
		err = RemoveCloudSource(body.Name)
	case "run":
		err = RunCloud(cfg.Pool, body.Name)
	case "schedule":
		err = SetCloudSchedule(body.Daily)
	case "rclone":
		err = StartRcloneGUI()
	default:
		err = fmt.Errorf("unknown cloud action")
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	fmt.Fprint(w, "ok\n")
}
