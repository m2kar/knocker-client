package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"
	"time"
)

func TestParsePublicIP(t *testing.T) {
	for _, tc := range []struct {
		input    string
		ipv4Only bool
		want     string
	}{
		{" 1.1.1.1\r\n", true, "1.1.1.1"},
		{"::ffff:8.8.8.8", true, "8.8.8.8"},
		{"2606:4700:4700::1111", false, "2606:4700:4700::1111"},
		{"2606:4700:4700::1111", true, ""},
		{"2606:4700:4700::1111%en0", false, ""},
		{"127.0.0.1", true, ""},
		{"10.0.0.1", true, ""},
		{"192.168.1.1", true, ""},
		{"100.64.1.2", true, ""},
		{"169.254.1.2", true, ""},
		{"192.0.2.1", true, ""},
		{"240.0.0.1", true, ""},
		{"2001:db8::1", false, ""},
		{"fd00::1", false, ""},
		{"1.1.1.1:443", true, ""},
		{"1.1.1.1\n8.8.8.8", true, ""},
		{"<html>login</html>", true, ""},
		{"", true, ""},
	} {
		t.Run(fmt.Sprintf("%s/ipv4=%t", tc.input, tc.ipv4Only), func(t *testing.T) {
			got, err := parsePublicIP([]byte(tc.input), tc.ipv4Only)
			if tc.want == "" {
				if err == nil {
					t.Fatalf("unexpected valid address %v", got)
				}
			} else if err != nil || got.String() != tc.want {
				t.Errorf("got (%v, %v), want %v", got, err, tc.want)
			}
		})
	}
}

func mockClient(t *testing.T, handler http.HandlerFunc) *knockClient {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	cfg := defaultConfig()
	cfg.Username = "tester"
	cfg.IPURL, cfg.OnURL, cfg.OffURL = server.URL+"/ip", server.URL+"/all/on", server.URL+"/all/off"
	cfg.Password = "test-password"
	client := newKnockClient(cfg)
	transport := client.http.Transport.(*http.Transport)
	transport.TLSClientConfig = server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	return client
}

func TestCheckAndRenew(t *testing.T) {
	var mu sync.Mutex
	ip := "1.1.1.1"
	onStatus, ipStatus := http.StatusNoContent, http.StatusOK
	onCount := 0
	client := mockClient(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		user, password, ok := r.BasicAuth()
		if !ok || user != "tester" || password != "test-password" ||
			r.UserAgent() != userAgent || r.Method != http.MethodGet || !r.Close {
			t.Error("missing expected request headers, authentication or method")
		}
		switch r.URL.Path {
		case "/ip":
			w.WriteHeader(ipStatus)
			_, _ = io.WriteString(w, ip+"\n")
		case "/all/on":
			onCount++
			w.WriteHeader(onStatus)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})

	base := time.Date(2026, time.January, 1, 8, 0, 0, 0, time.UTC)
	var state daemonState
	steps := []struct {
		name       string
		elapsed    time.Duration
		ip         string
		ipStatus   int
		onStatus   int
		wantCalled int
		wantRenew  bool
		wantError  bool
	}{
		{"IP endpoint unavailable at startup", 0, "1.1.1.1", 503, 204, 0, false, true},
		{"startup registration fails", time.Minute, "1.1.1.1", 200, 401, 1, false, true},
		{"startup retries", 2 * time.Minute, "1.1.1.1", 200, 204, 2, true, false},
		{"IP unchanged", 3 * time.Minute, "1.1.1.1", 200, 204, 2, false, false},
		{"IP changes", 4 * time.Minute, "8.8.8.8", 200, 204, 3, true, false},
		{"one second before renewal", 4*time.Hour + 4*time.Minute - time.Second, "8.8.8.8", 200, 204, 3, false, false},
		{"four hour renewal fails", 4*time.Hour + 4*time.Minute, "8.8.8.8", 200, 500, 4, false, true},
		{"renewal retries", 4*time.Hour + 5*time.Minute, "8.8.8.8", 200, 204, 5, true, false},
		{"IP changes but on redirects", 4*time.Hour + 6*time.Minute, "9.9.9.9", 200, 302, 6, false, true},
		{"IP change retries", 4*time.Hour + 7*time.Minute, "9.9.9.9", 200, 204, 7, true, false},
	}
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			mu.Lock()
			ip, ipStatus, onStatus = step.ip, step.ipStatus, step.onStatus
			mu.Unlock()
			before := state
			now := base.Add(step.elapsed)
			renewed, err := client.checkAndRenew(context.Background(), &state, func() time.Time { return now })
			if renewed != step.wantRenew || (err != nil) != step.wantError {
				t.Errorf("got (%t, %v), want renewal=%t error=%t", renewed, err, step.wantRenew, step.wantError)
			}
			mu.Lock()
			count := onCount
			mu.Unlock()
			if count != step.wantCalled {
				t.Errorf("on calls = %d, want %d", count, step.wantCalled)
			}
			if renewed {
				if state.lastIP != netip.MustParseAddr(step.ip) || state.lastKnockTime != now {
					t.Errorf("successful renewal did not update state: %+v", state)
				}
			} else if state != before {
				t.Errorf("state changed without a successful renewal: %+v", state)
			}
		})
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	client := mockClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/all/on" {
			t.Errorf("followed redirect to %s", r.URL.Path)
		}
		http.Redirect(w, r, "/other", http.StatusFound)
	})
	if err := client.on(context.Background()); err == nil {
		t.Fatal("redirect was accepted")
	}
}

type silentLogger struct{}

func (silentLogger) Info(...interface{}) error    { return nil }
func (silentLogger) Warning(...interface{}) error { return nil }

func TestDaemonOffOnExit(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			calls := make(chan string, 1)
			client := mockClient(t, func(w http.ResponseWriter, r *http.Request) {
				select {
				case calls <- r.URL.Path:
				default:
					t.Error("unexpected extra request")
				}
				w.WriteHeader(http.StatusNoContent)
			})
			client.config.OffOnExit = enabled
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			client.runDaemon(ctx, silentLogger{}, t.TempDir()+"/config.json")
			select {
			case path := <-calls:
				if !enabled || path != "/all/off" {
					t.Fatalf("unexpected request %s, off_on_exit=%t", path, enabled)
				}
			default:
				if enabled {
					t.Fatal("expected /all/off on shutdown")
				}
			}
		})
	}
}
