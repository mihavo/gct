package gate

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/mihavo/gct/internal/config"
)

func refusedError() error {
	return &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}
}

type fakeTransport struct {
	calls    int
	failures int
	err      error
}

func (f *fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls++
	if f.calls <= f.failures {
		return nil, f.err
	}
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
}

func newTestRequest(method, body string) *http.Request {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	return httptest.NewRequest(method, "/x", reader)
}

func TestIsRequestRetriable(t *testing.T) {
	tests := []struct {
		name   string
		method string
		body   string
		err    error
		want   bool
	}{
		{name: "GET refused", method: http.MethodGet, err: refusedError(), want: true},
		{name: "HEAD refused", method: http.MethodHead, err: refusedError(), want: true},
		{name: "POST refused", method: http.MethodPost, err: refusedError(), want: false},
		{name: "PUT refused", method: http.MethodPut, err: refusedError(), want: false},
		{name: "GET dropped connection", method: http.MethodGet, err: io.EOF, want: false},
		{name: "GET timed out", method: http.MethodGet, err: context.DeadlineExceeded, want: false},
		{name: "GET refused with a body", method: http.MethodGet, body: "payload", err: refusedError(), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isRequestRetriable(newTestRequest(tt.method, tt.body), tt.err)
			if got != tt.want {
				t.Errorf("isRequestRetriable() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRetryTransportRecoversAfterRefusedConnections(t *testing.T) {
	inner := &fakeTransport{failures: 2, err: refusedError()}
	rt := &retryTransport{transport: inner, attempts: 2, baseDelay: time.Millisecond}

	res, err := rt.RoundTrip(newTestRequest(http.MethodGet, ""))

	if err != nil {
		t.Fatalf("RoundTrip() error = %v, want nil", err)
	}
	if res.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want %d", res.StatusCode, http.StatusOK)
	}
	if inner.calls != 3 {
		t.Errorf("calls = %d, want 3", inner.calls)
	}
}

func TestRetryTransportGivesUpAfterTheConfiguredAttempts(t *testing.T) {
	inner := &fakeTransport{failures: 100, err: refusedError()}
	rt := &retryTransport{transport: inner, attempts: 2, baseDelay: time.Millisecond}

	_, err := rt.RoundTrip(newTestRequest(http.MethodGet, ""))

	if err == nil {
		t.Fatal("RoundTrip() error = nil, want an error")
	}
	if inner.calls != 3 {
		t.Errorf("calls = %d, want 3 (the first try and 2 retries)", inner.calls)
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		t.Errorf("error %q does not wrap ECONNREFUSED", err)
	}
	if _, ok := errors.AsType[net.Error](err); !ok {
		t.Errorf("error %q does not contain a net.Error", err)
	}
}

func TestRetryTransportMakesOneAttemptWhenNotRetriable(t *testing.T) {
	tests := []struct {
		name   string
		method string
		body   string
		err    error
	}{
		{name: "POST refused", method: http.MethodPost, err: refusedError()},
		{name: "GET dropped connection", method: http.MethodGet, err: io.EOF},
		{name: "GET refused with a body", method: http.MethodGet, body: "payload", err: refusedError()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inner := &fakeTransport{failures: 100, err: tt.err}
			rt := &retryTransport{transport: inner, attempts: 2, baseDelay: time.Millisecond}

			_, err := rt.RoundTrip(newTestRequest(tt.method, tt.body))

			if inner.calls != 1 {
				t.Errorf("calls = %d, want 1", inner.calls)
			}
			if err != tt.err {
				t.Errorf("error = %v, want the original error %v unchanged", err, tt.err)
			}
		})
	}
}

func TestRetryTransportStopsWaitingWhenTheClientLeaves(t *testing.T) {
	inner := &fakeTransport{failures: 100, err: refusedError()}
	rt := &retryTransport{transport: inner, attempts: 5, baseDelay: 10 * time.Second}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	req := newTestRequest(http.MethodGet, "").WithContext(ctx)

	start := time.Now()
	_, err := rt.RoundTrip(req)
	elapsed := time.Since(start)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
	if elapsed > 2*time.Second {
		t.Errorf("RoundTrip() returned after %v, want it to stop soon after the cancel", elapsed)
	}
}

func TestRefusedUpstreamGetsBadGateway(t *testing.T) {
	buf := captureDefaultLog(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}
	addr := l.Addr().String()
	l.Close()

	table, err := buildRoutingTable([]config.RoutesConfig{
		{Name: "down", Prefix: "/down", Location: "http://" + addr, ProxyRetryAttempts: 2, ProxyRetryBaseDelay: 5 * time.Millisecond},
	})
	if err != nil {
		t.Fatalf("building routing table: %v", err)
	}
	h := &Handler{Routes: &table}
	rt, ok := routeTransport(t, &table, "down").next.(*retryTransport)
	if !ok {
		t.Fatalf("route transport wraps %T, want *retryTransport", routeTransport(t, &table, "down").next)
	}
	inner, ok := rt.transport.(*http.Transport)
	if !ok {
		t.Fatalf("retry transport wraps %T, want *http.Transport", rt.transport)
	}
	var dials atomic.Int64
	dialer := &net.Dialer{}
	inner.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		dials.Add(1)
		return dialer.DialContext(ctx, network, address)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/down/ping", nil))

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadGateway)
	}
	if !strings.Contains(rec.Body.String(), "service unavailable") {
		t.Errorf("body = %q, want it to say the service is unavailable", rec.Body.String())
	}
	if got := dials.Load(); got != 3 {
		t.Errorf("dials = %d, want 3 (the first try and 2 retries)", got)
	}

	lines := upstreamErrorLines(t, buf)
	if len(lines) != 1 {
		t.Fatalf("got %d upstream error log lines %v for one request retried twice, want 1", len(lines), lines)
	}
	line := lines[0]
	if got := line.str(t, "msg"); got != "upstream unreachable" {
		t.Errorf("msg = %q, want %q", got, "upstream unreachable")
	}
	if got := line.str(t, "level"); got != "ERROR" {
		t.Errorf("level = %q, want ERROR", got)
	}
	if want := []string{"route", "upstream", "err"}; !slices.Equal(line.attrs, want) {
		t.Errorf("attributes %v, want %v in that order", line.attrs, want)
	}
	if got := line.str(t, "route"); got != "down" {
		t.Errorf("route = %q, want %q", got, "down")
	}
	if got := line.str(t, "upstream"); got != "http://"+addr {
		t.Errorf("upstream = %q, want %q", got, "http://"+addr)
	}
	if got := line.str(t, "err"); !strings.Contains(got, "connection refused") {
		t.Errorf("err = %q, want it to say the connection was refused", got)
	}
}

func TestBuildRoutingTableValidatesRetrySettings(t *testing.T) {
	tests := []struct {
		name     string
		attempts int
		delay    time.Duration
		wantErr  bool
	}{
		{name: "omitted uses the defaults"},
		{name: "positive values are accepted", attempts: 3, delay: 50 * time.Millisecond},
		{name: "negative attempts are rejected", attempts: -1, wantErr: true},
		{name: "negative delay is rejected", delay: -time.Millisecond, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := buildRoutingTable([]config.RoutesConfig{
				{Name: "flaky", Prefix: "/flaky", Location: "http://127.0.0.1:9", ProxyRetryAttempts: tt.attempts, ProxyRetryBaseDelay: tt.delay},
			})
			if !tt.wantErr {
				if err != nil {
					t.Fatalf("buildRoutingTable() error = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatal("buildRoutingTable() error = nil, want an error")
			}
			if !strings.Contains(err.Error(), `route "flaky"`) {
				t.Errorf("error %q does not name the route", err)
			}
		})
	}
}
