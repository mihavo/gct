package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestHealthcheckHelperProcess(t *testing.T) {
	if os.Getenv("GCT_HEALTHCHECK_HELPER") != "1" {
		return
	}
	runHealthCheck()
}

func writeIssuerConfig(t *testing.T, port int) string {
	t.Helper()
	content := fmt.Sprintf(`server:
  listen_address: "127.0.0.1"
  port: %d
  enable_ssl: false
  health_probe_timeout: 300ms
token_expiration_delay_minutes: 1
`, port)
	path := filepath.Join(t.TempDir(), "issuer.yml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}
	return path
}

func runProbe(t *testing.T, configPath string) (int, time.Duration) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHealthcheckHelperProcess$")
	cmd.Env = append(os.Environ(), "GCT_HEALTHCHECK_HELPER=1", "ISSUER_CONFIG_PATH="+configPath)
	start := time.Now()
	err := cmd.Run()
	elapsed := time.Since(start)
	if err == nil {
		return 0, elapsed
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode(), elapsed
	}
	t.Fatalf("running probe: %v", err)
	return -1, elapsed
}

func portOf(srv *httptest.Server) int {
	return srv.Listener.Addr().(*net.TCPAddr).Port
}

func TestHealthcheckExitCodes(t *testing.T) {
	tests := []struct {
		name        string
		handler     http.HandlerFunc
		closeFirst  bool
		wantHealthy bool
		maxElapsed  time.Duration
	}{
		{
			name: "issuer answers 200 on /jwks",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/jwks" || r.Method != http.MethodGet {
					http.NotFound(w, r)
					return
				}
				w.Write([]byte(`{"keys":[]}`))
			},
			wantHealthy: true,
		},
		{
			name: "issuer answers 503",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "down", http.StatusServiceUnavailable)
			},
		},
		{
			name:       "nothing is listening",
			handler:    func(w http.ResponseWriter, r *http.Request) {},
			closeFirst: true,
		},
		{
			name: "issuer accepts the connection and never answers",
			handler: func(w http.ResponseWriter, r *http.Request) {
				<-r.Context().Done()
			},
			maxElapsed: 2 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()
			port := portOf(srv)
			if tt.closeFirst {
				srv.Close()
			}

			code, elapsed := runProbe(t, writeIssuerConfig(t, port))

			if tt.wantHealthy && code != 0 {
				t.Fatalf("exit code = %d, want 0", code)
			}
			if !tt.wantHealthy && code == 0 {
				t.Fatalf("exit code = 0, want non-zero")
			}
			if tt.maxElapsed > 0 && elapsed > tt.maxElapsed {
				t.Fatalf("probe took %v, want under %v", elapsed, tt.maxElapsed)
			}
		})
	}
}

func TestHealthcheckFailsWithoutConfig(t *testing.T) {
	code, _ := runProbe(t, filepath.Join(t.TempDir(), "missing.yml"))
	if code == 0 {
		t.Fatalf("exit code = 0, want non-zero")
	}
}
