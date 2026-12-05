package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestCLIConfigPosition(t *testing.T) {
	for _, args := range [][]string{{"-c", "a b.json", "status"}, {"status", "-c", "a b.json"}, {"status", "-c=a b.json"}} {
		command, path, err := parseCLI(args)
		if err != nil || command != "status" || path != "a b.json" {
			t.Errorf("parseCLI(%v) = %q, %q, %v", args, command, path, err)
		}
	}
	for _, arg := range []string{"-v", "--version", "version"} {
		if command, _, err := parseCLI([]string{arg}); command != "version" || err != nil {
			t.Errorf("parseCLI(%s) = %q, %v", arg, command, err)
		}
	}
}

func TestDaemonSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	checkAt := time.Unix(100, 0)
	success := daemonState{lastIP: netip.MustParseAddr("8.8.8.8"), lastKnockTime: checkAt}
	var snapshot serviceSnapshot
	snapshot.record(success, true, nil, checkAt)
	snapshot.record(daemonState{}, false, fmt.Errorf("认证失败"), checkAt.Add(time.Second))
	if err := writeJSON(statePath(path), snapshot); err != nil {
		t.Fatal(err)
	}
	got, err := readSnapshot(path)
	if err != nil || got.LastIP != success.lastIP || !got.LastSuccessAt.Equal(checkAt) ||
		got.LastError != "认证失败" || !got.LastCheckAt.Equal(checkAt.Add(time.Second)) {
		t.Fatalf("snapshot = %+v, error = %v", got, err)
	}
	got.record(daemonState{}, false, nil, checkAt.Add(2*time.Second))
	if got.LastError != "" || got.LastIP != success.lastIP {
		t.Fatalf("successful check should clear error and retain last grant: %+v", got)
	}
}

func TestDaemonRetryDelay(t *testing.T) {
	for i, seconds := range []int{60, 5, 15, 30, 60, 60} {
		if got := retryDelay(time.Minute, i); got != time.Duration(seconds)*time.Second {
			t.Errorf("failures %d: delay %v, want %ds", i, got, seconds)
		}
	}
	if got := retryDelay(time.Second, 3); got != time.Second {
		t.Errorf("short normal interval yielded %v", got)
	}
}

func TestFriendlyNetworkErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&net.DNSError{Name: "private-host"}, "DNS 解析失败"},
		{syscall.ECONNREFUSED, "连接被拒绝"},
		{&tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}, "TLS 证书验证失败"},
	} {
		input := &url.Error{Op: "Get", URL: "https://host/?token=secret", Err: tc.err}
		if got := networkErrorText(input); !strings.Contains(got, tc.want) || strings.Contains(got, "secret") || strings.Contains(got, "private-host") {
			t.Errorf("networkErrorText = %q, want %q and no details", got, tc.want)
		}
	}
}

func TestFriendlyHTTPAuthErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   string
	}{{401, "认证失败"}, {403, "服务端拒绝访问"}} {
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
		}))
		cfg := defaultConfig()
		cfg.OnURL = server.URL + "/?token=secret"
		client := newKnockClient(cfg)
		client.http = server.Client()
		err := client.on(context.Background())
		server.Close()
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("status %d: unexpected error %v", tc.status, err)
		}
	}
}
