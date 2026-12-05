package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type serviceSnapshot struct {
	LastIP        netip.Addr `json:"last_ip"`
	LastSuccessAt time.Time  `json:"last_success_at"`
	LastCheckAt   time.Time  `json:"last_check_at"`
	LastError     string     `json:"last_error"`
}

func statePath(configPath string) string {
	if filepath.Base(configPath) == "config.json" {
		return filepath.Join(filepath.Dir(configPath), "state.json")
	}
	return configPath + ".state.json"
}

func readSnapshot(path string) (serviceSnapshot, error) {
	var state serviceSnapshot
	data, err := os.ReadFile(statePath(path))
	if err == nil {
		err = json.Unmarshal(data, &state)
	}
	return state, err
}

func (state *serviceSnapshot) record(check daemonState, renewed bool, checkErr error, now time.Time) {
	state.LastCheckAt = now
	state.LastError = ""
	if checkErr != nil {
		state.LastError = checkErr.Error()
	}
	if renewed {
		state.LastIP = check.lastIP
		state.LastSuccessAt = check.lastKnockTime
	}
}

func snapshotText(path string) string {
	state, err := readSnapshot(path)
	if errors.Is(err, os.ErrNotExist) {
		return "后台暂无检测记录"
	}
	if err != nil {
		return "无法读取后台检测记录"
	}
	lines := []string{}
	if state.LastIP.IsValid() && !state.LastSuccessAt.IsZero() {
		lines = append(lines, fmt.Sprintf("上次放行  %s（%s）", state.LastIP, state.LastSuccessAt.Local().Format(time.DateTime)))
	}
	if !state.LastCheckAt.IsZero() {
		lines = append(lines, "最近检测  "+state.LastCheckAt.Local().Format(time.DateTime))
	}
	if state.LastError != "" {
		lines = append(lines, "最近异常  "+state.LastError)
	}
	if len(lines) == 0 {
		return "后台暂无检测记录"
	}
	return strings.Join(lines, "\n")
}
