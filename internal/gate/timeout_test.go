package gate

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mihavo/gct/internal/config"
)

func TestBuildRoutingTableValidatesUpstreamTimeout(t *testing.T) {
	tests := []struct {
		name    string
		timeout time.Duration
		wantErr bool
	}{
		{name: "omitted uses the default", timeout: 0},
		{name: "positive is accepted", timeout: 3 * time.Second},
		{name: "negative is rejected", timeout: -5 * time.Second, wantErr: true},
		{name: "smallest negative is rejected", timeout: -time.Nanosecond, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := buildRoutingTable([]config.RoutesConfig{
				{Name: "slow", Prefix: "/slow", Location: "http://127.0.0.1:9", ProxyUpstreamTimeout: tt.timeout},
			})
			if !tt.wantErr {
				if err != nil {
					t.Fatalf("buildRoutingTable() error = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatal("buildRoutingTable() error = nil, want an error for a negative timeout")
			}
			if !strings.Contains(err.Error(), `route "slow"`) {
				t.Errorf("error %q does not name the route", err)
			}
		})
	}
}

func newStalledUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	return srv
}

func TestStalledUpstreamGetsGatewayTimeout(t *testing.T) {
	buf := captureDefaultLog(t)
	stalled := newStalledUpstream(t)
	fast := newEchoUpstream(t, "fast")

	table, err := buildRoutingTable([]config.RoutesConfig{
		{Name: "stalled", Prefix: "/stalled", Location: stalled.URL, ProxyUpstreamTimeout: 100 * time.Millisecond},
		{Name: "fast", Prefix: "/fast", Location: fast.URL},
	})
	if err != nil {
		t.Fatalf("building routing table: %v", err)
	}
	h := &Handler{Routes: &table}

	start := time.Now()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stalled/ping", nil))
	elapsed := time.Since(start)

	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("stalled route status = %d, want %d", rec.Code, http.StatusGatewayTimeout)
	}
	if !strings.Contains(rec.Body.String(), "upstream timed out") {
		t.Errorf("stalled route body = %q, want it to say the upstream timed out", rec.Body.String())
	}
	if elapsed < 100*time.Millisecond || elapsed > 5*time.Second {
		t.Errorf("stalled route answered after %v, want about 100ms", elapsed)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/fast/ping", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "fast" {
		t.Errorf("fast route after a timeout = %d %q, want 200 %q", rec.Code, rec.Body.String(), "fast")
	}

	lines := upstreamErrorLines(t, buf)
	if len(lines) != 1 {
		t.Fatalf("got %d upstream error log lines %v, want 1 for the stalled route", len(lines), lines)
	}
	line := lines[0]
	if got := line.str(t, "msg"); got != "upstream timed out" {
		t.Errorf("msg = %q, want %q", got, "upstream timed out")
	}
	if got := line.str(t, "level"); got != "WARN" {
		t.Errorf("level = %q, want WARN", got)
	}
	if got := line.str(t, "route"); got != "stalled" {
		t.Errorf("route = %q, want %q", got, "stalled")
	}
	if got := line.str(t, "upstream"); got != stalled.URL {
		t.Errorf("upstream = %q, want %q", got, stalled.URL)
	}
	if d, ok := line.entry["timeout"].(float64); !ok || time.Duration(d) != 100*time.Millisecond {
		t.Errorf("timeout = %v, want %d nanoseconds", line.entry["timeout"], 100*time.Millisecond)
	}
}

func TestUpstreamThatDropsTheConnectionGetsBadGateway(t *testing.T) {
	dropping := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		conn.Close()
	}))
	t.Cleanup(dropping.Close)

	table, err := buildRoutingTable([]config.RoutesConfig{
		{Name: "dropping", Prefix: "/dropping", Location: dropping.URL},
	})
	if err != nil {
		t.Fatalf("building routing table: %v", err)
	}
	h := &Handler{Routes: &table}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dropping/ping", nil))

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("dropping route status = %d, want %d", rec.Code, http.StatusBadGateway)
	}
}
