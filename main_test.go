package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// startApp calls run in the background and waits until its HTTP server is ready.
// stop shuts the app down and waits until run returns.
func startApp(t *testing.T, args ...string) (addr string, stop func()) {
	t.Helper()

	// Find a free port for the HTTP server
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		errCh <- run(ctx, append([]string{
			"--metrics-host", "127.0.0.1",
			"--metrics-port", fmt.Sprintf("%d", port),
			"--check-timeout", "1s",
		}, args...))
	}()

	// Wait for the HTTP server to be ready
	addr = fmt.Sprintf("http://127.0.0.1:%d", port)
	ready := false
	for i := 0; i < 100; i++ {
		resp, err := http.Get(addr + "/api/v1/status")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				ready = true
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !ready {
		cancel()
		t.Fatal("HTTP server did not become ready")
	}

	return addr, func() {
		t.Helper()
		cancel()

		select {
		case err := <-errCh:
			if err != nil {
				t.Fatalf("run returned error: %v", err)
			}
		case <-time.After(15 * time.Second):
			t.Fatal("run did not exit within timeout")
		}
	}
}

func TestRunStartupSequence(t *testing.T) {
	// Create a fake subscription server that returns a hysteria2 link
	subServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "hysteria2://testauth@127.0.0.1:44556/?insecure=1#test-proxy")
	}))
	defer subServer.Close()

	addr, stop := startApp(t,
		"--subscription-url", subServer.URL,
		"--check-interval", "1h",
		"--web-public",
	)

	// Verify status endpoint returns valid JSON
	resp, err := http.Get(addr + "/api/v1/status")
	if err != nil {
		t.Fatalf("status request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("expected application/json, got %s", ct)
	}

	// Verify metrics endpoint
	resp, err = http.Get(addr + "/metrics")
	if err != nil {
		t.Fatalf("metrics request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected metrics status 200, got %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading metrics body failed: %v", err)
	}
	if !strings.Contains(string(body), `hysteria_proxy_status{address="***"`) {
		t.Error("expected masked address in metrics in public mode")
	}
	if strings.Contains(string(body), "127.0.0.1:44556") {
		t.Error("expected server address to be hidden in metrics in public mode")
	}

	// Verify dashboard
	resp, err = http.Get(addr + "/")
	if err != nil {
		t.Fatalf("dashboard request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected dashboard status 200, got %d", resp.StatusCode)
	}

	// Graceful shutdown
	stop()
}

func TestRunIDSecret(t *testing.T) {
	const warning = "WEB_PUBLIC is enabled without ID_SECRET"

	// The invalid port range makes each check fail at once, without a connect timeout.
	const link = "hysteria2://testauth@127.0.0.1:44556-x/?insecure=1#test-proxy"

	// Reference IDs come from openssl:
	// printf %s '17:127.0.0.1:44556-x,8:testauth,1:2,0:,0:,0:,0:,' | openssl dgst -sha256 [-hmac <secret>]
	tests := []struct {
		name     string
		args     []string
		secret   string
		wantID   string
		wantWarn bool
	}{
		{name: "private, no secret", wantID: "9700d00ac879c1c7"},
		{name: "public, no secret", args: []string{"--web-public"}, wantID: "9700d00ac879c1c7", wantWarn: true},
		{name: "public, secret", args: []string{"--web-public"}, secret: "first-test-secret", wantID: "708beb1c0cbbfd9f"},
		{name: "public, same secret after restart", args: []string{"--web-public"}, secret: "first-test-secret", wantID: "708beb1c0cbbfd9f"},
		{name: "public, another secret", args: []string{"--web-public"}, secret: "second-test-secret", wantID: "098b242549a94cbe"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var fetches atomic.Int32
			subServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fetches.Add(1)
				fmt.Fprintln(w, link)
			}))
			defer subServer.Close()

			// run logs to os.Stdout
			logFile, err := os.Create(filepath.Join(t.TempDir(), "log"))
			if err != nil {
				t.Fatal(err)
			}
			defer logFile.Close()
			stdout, logger := os.Stdout, slog.Default()
			os.Stdout = logFile
			defer func() {
				os.Stdout = stdout
				slog.SetDefault(logger)
			}()

			t.Setenv("ID_SECRET", tt.secret)
			addr, stop := startApp(t, append([]string{
				"--subscription-url", subServer.URL,
				"--check-interval", "100ms",
				"--check-method", "status",
				"--log-level", "debug",
			}, tt.args...)...)

			// The third fetch starts after the first refresh is published.
			for deadline := time.Now().Add(15 * time.Second); fetches.Load() < 3; {
				if time.Now().After(deadline) {
					t.Fatal("subscription was not refreshed")
				}
				time.Sleep(20 * time.Millisecond)
			}

			for path, want := range map[string]string{
				"/api/v1/proxies":              `"id":"` + tt.wantID + `"`,
				"/api/v1/proxies/" + tt.wantID: `"id":"` + tt.wantID + `"`,
				"/metrics":                     `id="` + tt.wantID + `"`,
			} {
				resp, err := http.Get(addr + path)
				if err != nil {
					t.Fatalf("GET %s failed: %v", path, err)
				}
				body, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil {
					t.Fatalf("reading %s failed: %v", path, err)
				}
				if !strings.Contains(string(body), want) {
					t.Errorf("GET %s: expected %s in %s", path, want, body)
				}
			}
			stop()

			logs, err := os.ReadFile(logFile.Name())
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(logs), "hysteria-checker starting") {
				t.Fatal("startup log was not captured")
			}
			if got := strings.Contains(string(logs), warning); got != tt.wantWarn {
				t.Errorf("startup warning logged = %v, want %v", got, tt.wantWarn)
			}
			if tt.secret != "" && strings.Contains(string(logs), tt.secret) {
				t.Error("log contains the secret")
			}
		})
	}
}

func TestParseLogLevel(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"debug", "DEBUG"},
		{"info", "INFO"},
		{"warn", "WARN"},
		{"error", "ERROR"},
		{"unknown", "INFO"},
		{"DEBUG", "DEBUG"},
	}
	for _, tt := range tests {
		got := parseLogLevel(tt.input)
		if got.String() != tt.want {
			t.Errorf("parseLogLevel(%q) = %s, want %s", tt.input, got.String(), tt.want)
		}
	}
}
