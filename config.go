package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type config struct {
	IPURL            string `json:"ip_url"`
	OnURL            string `json:"on_url"`
	OffURL           string `json:"off_url"`
	Username         string `json:"username"`
	Password         string `json:"password"`
	CheckIntervalSec int64  `json:"check_interval_sec"`
	ForceRenewSec    int64  `json:"force_renew_sec"`
	ForceIPv4        bool   `json:"force_ipv4"`
	OffOnExit        bool   `json:"off_on_exit"`
}

func defaultConfig() config {
	return config{
		CheckIntervalSec: 60, ForceRenewSec: 14400, ForceIPv4: true,
	}
}

func configPath(override string) (string, error) {
	if override != "" {
		return filepath.Abs(override)
	}
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		return "/etc/knocker-client/config.json", nil
	}
	if runtime.GOOS == "windows" {
		programData := os.Getenv("ProgramData")
		if !filepath.IsAbs(programData) {
			return "", errors.New("无法定位 Windows ProgramData 配置目录")
		}
		return filepath.Join(programData, "knocker-client", "config.json"), nil
	}
	return userConfigPath()
}

func userConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("定位用户配置目录: %w", err)
	}
	return filepath.Abs(filepath.Join(dir, "knocker-client", "config.json"))
}

func loadConfig(path string) (config, error) {
	cfg := defaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	// Use a pointer so a top-level JSON null is distinguishable from {}.
	decoded := &cfg
	if err := json.Unmarshal(data, &decoded); err != nil {
		return cfg, fmt.Errorf("解析配置 %s: %w", path, err)
	}
	if decoded == nil {
		return cfg, errors.New("配置必须是 JSON 对象")
	}
	return cfg, cfg.validateSettings()
}

func saveConfig(path string, cfg config) error {
	if err := cfg.validateSettings(); err != nil {
		return err
	}
	return writeJSON(path, cfg)
}

func writeJSON(path string, value any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// CreateTemp opens the file with mode 0600. Rename only after a complete write.
	f, err := os.CreateTemp(dir, ".knocker-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	encoder := json.NewEncoder(f)
	encoder.SetIndent("", "  ")
	writeErr := encoder.Encode(value)
	if writeErr == nil {
		writeErr = f.Sync()
	}
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func validateEndpoint(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" ||
		u.Opaque != "" || u.User != nil || strings.Contains(raw, "#") {
		return errors.New("请输入有效的 HTTPS URL，且 URL 中不能包含认证信息或片段")
	}
	return nil
}

func (cfg *config) setServerURL(raw string) error {
	base := strings.TrimRight(strings.TrimSpace(raw), "/")
	if err := validateEndpoint(base); err != nil {
		return err
	}
	if strings.Contains(base, "?") {
		return errors.New("服务地址不能包含查询参数")
	}
	cfg.IPURL, cfg.OnURL, cfg.OffURL = base+"/ip", base+"/all/on", base+"/all/off"
	return nil
}

func (cfg config) serverURL() string {
	base, ok := strings.CutSuffix(cfg.IPURL, "/ip")
	if ok && !strings.Contains(base, "?") && cfg.OnURL == base+"/all/on" && cfg.OffURL == base+"/all/off" {
		return base
	}
	return ""
}

func (cfg config) hasEndpoints() bool {
	return cfg.IPURL != "" && cfg.OnURL != "" && cfg.OffURL != ""
}

const maxIntervalSeconds = int64((1<<63 - 1) / int64(time.Second))

func validateInterval(seconds int64) error {
	if seconds < 1 || seconds > maxIntervalSeconds {
		return fmt.Errorf("秒数须为 1 至 %d 之间的整数", maxIntervalSeconds)
	}
	return nil
}

func validateUsername(username string) error {
	if strings.TrimSpace(username) == "" || strings.Contains(username, ":") {
		return errors.New("用户名不能为空或包含冒号")
	}
	return nil
}

func (cfg config) validateSettings() error {
	for _, field := range []struct{ name, value string }{
		{"ip_url", cfg.IPURL}, {"on_url", cfg.OnURL}, {"off_url", cfg.OffURL},
	} {
		if field.value != "" {
			if err := validateEndpoint(field.value); err != nil {
				return fmt.Errorf("%s: %w", field.name, err)
			}
		}
	}
	if cfg.Username != "" {
		if err := validateUsername(cfg.Username); err != nil {
			return fmt.Errorf("username: %w", err)
		}
	}
	if err := validateInterval(cfg.CheckIntervalSec); err != nil {
		return fmt.Errorf("check_interval_sec: %w", err)
	}
	if err := validateInterval(cfg.ForceRenewSec); err != nil {
		return fmt.Errorf("force_renew_sec: %w", err)
	}
	return nil
}

func (cfg config) validateReady() error {
	if err := cfg.validateSettings(); err != nil {
		return err
	}
	if !cfg.hasEndpoints() {
		return errors.New("服务地址未配置，请先无参数启动并填写 HTTPS 服务地址")
	}
	if cfg.Username == "" {
		return errors.New("用户名为空，请先无参数启动并配置账号")
	}
	if cfg.Password == "" {
		return errors.New("password 为空，请先无参数启动并配置账号")
	}
	return nil
}
