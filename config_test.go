package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings", "config.json")
	cfg, err := loadConfig(path)
	if !errors.Is(err, os.ErrNotExist) || cfg != defaultConfig() {
		t.Fatalf("missing file: got %v, defaults matched: %t", err, cfg == defaultConfig())
	}
	if cfg.Password != "" || cfg.Username != "" || cfg.CheckIntervalSec != 60 ||
		cfg.ForceRenewSec != 14400 || !cfg.ForceIPv4 || cfg.OffOnExit {
		t.Fatal("unexpected defaults")
	}

	for i, password := range []string{"first", "second"} {
		cfg.Password = password
		cfg.ForceIPv4 = i == 0
		cfg.OffOnExit = i != 0
		if err := saveConfig(path, cfg); err != nil {
			t.Fatal(err)
		}
		got, err := loadConfig(path)
		if err != nil || got != cfg {
			t.Fatalf("round-trip %d: err = %v, equal = %t", i, err, got == cfg)
		}
		if runtime.GOOS != "windows" {
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0600 {
				t.Errorf("mode %o, want 0600", info.Mode().Perm())
			}
		}
	}

	invalid := cfg
	invalid.ForceRenewSec = 0
	if err := saveConfig(path, invalid); err == nil {
		t.Fatal("invalid update succeeded")
	}
	got, err := loadConfig(path)
	if err != nil || got != cfg {
		t.Fatal("invalid update changed the existing config")
	}
}

func TestLoadPartialConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"password":"new","force_ipv4":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(path)
	want := defaultConfig()
	want.Password, want.ForceIPv4 = "new", false
	if err != nil || cfg != want {
		t.Fatalf("partial config: err = %v, equal = %t", err, cfg == want)
	}
}

func TestRejectInvalidConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	for _, input := range []string{
		`null`,
		`{}` + `{}`,
		`{"ip_url":"http://example.org/ip"}`,
		`{"on_url":"https://name:pwd@example.org/on"}`,
		`{"off_url":"https://example.org/off#fragment"}`,
		`{"username":"prefix:suffix"}`,
		`{"check_interval_sec":0}`,
		`{"force_renew_sec":9223372037}`,
	} {
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadConfig(path); err == nil {
			t.Errorf("accepted invalid config %s", input)
		}
	}
	if err := defaultConfig().validateReady(); err == nil {
		t.Error("accepted empty password for network operations")
	}
}

func TestConfigPath(t *testing.T) {
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	got, err := configPath("")
	want := filepath.Join(dir, "knocker-client", "config.json")
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		want = "/etc/knocker-client/config.json"
	}
	if runtime.GOOS == "windows" {
		want = filepath.Join(os.Getenv("ProgramData"), "knocker-client", "config.json")
	}
	if err != nil || got != want || !filepath.IsAbs(got) {
		t.Fatalf("default config path = %q, error %v, want %q", got, err, want)
	}
	got, err = configPath("./some-config.json")
	if err != nil || !filepath.IsAbs(got) || filepath.Base(got) != "some-config.json" {
		t.Fatalf("override config path = %q, error %v", got, err)
	}
}
