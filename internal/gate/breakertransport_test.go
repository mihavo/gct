package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mihavo/gct/internal/config"
)

const upstreamBody = "from upstream"

type breakerUpstream struct {
	srv         *httptest.Server
	hits        atomic.Int64
	status      atomic.Int64
	hold        atomic.Bool
	arrived     chan struct{}
	release     chan struct{}
	releaseOnce sync.Once
}

func newBreakerUpstream(t *testing.T, status int) *breakerUpstream {
	t.Helper()
	u := &breakerUpstream{arrived: make(chan struct{}, 256), release: make(chan struct{})}
	u.status.Store(int64(status))
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.hits.Add(1)
		select {
		case u.arrived <- struct{}{}:
		default:
		}
		if u.hold.Load() {
			select {
			case <-u.release:
			case <-r.Context().Done():
				return
			}
		}
		w.WriteHeader(int(u.status.Load()))
		io.WriteString(w, upstreamBody)
	}))
	t.Cleanup(u.srv.Close)
	t.Cleanup(u.releaseAll)
	return u
}

func (u *breakerUpstream) releaseAll() {
	u.releaseOnce.Do(func() { close(u.release) })
}

func (u *breakerUpstream) drainArrived() {
	for {
		select {
		case <-u.arrived:
		default:
			return
		}
	}
}

func (u *breakerUpstream) waitArrived(t *testing.T) {
	t.Helper()
	select {
	case <-u.arrived:
	case <-time.After(5 * time.Second):
		t.Fatal("the request never reached the upstream")
	}
}

func deadUpstreamURL(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}
	addr := l.Addr().String()
	l.Close()
	return "http://" + addr
}

func newBreakerGate(t *testing.T, routes ...config.RoutesConfig) (*Handler, *RoutingTable) {
	t.Helper()
	table, err := buildRoutingTable(routes)
	if err != nil {
		t.Fatalf("building routing table: %v", err)
	}
	return &Handler{Routes: &table}, &table
}

func routeByName(t *testing.T, table *RoutingTable, name string) Route {
	t.Helper()
	for _, r := range table.routes {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no route named %q", name)
	return Route{}
}

func routeTransport(t *testing.T, table *RoutingTable, name string) *breakerTransport {
	t.Helper()
	bt, ok := routeByName(t, table, name).Proxy.Transport.(*breakerTransport)
	if !ok {
		t.Fatalf("route %q transport is %T, want *breakerTransport", name, routeByName(t, table, name).Proxy.Transport)
	}
	return bt
}

func routeBreaker(t *testing.T, table *RoutingTable, name string) *breaker {
	t.Helper()
	b := routeTransport(t, table, name).breaker
	if b == nil {
		t.Fatalf("route %q has no breaker", name)
	}
	return b
}

func freezeBreakerClock(b *breaker) *breakerClock {
	c := &breakerClock{t: breakerEpoch}
	b.mu.Lock()
	b.now = c.now
	b.mu.Unlock()
	return c
}

func breakerDo(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func breakerGet(h http.Handler, path string) *httptest.ResponseRecorder {
	return breakerDo(h, httptest.NewRequest(http.MethodGet, path, nil))
}

func checkRejectedByBreaker(t *testing.T, rec *httptest.ResponseRecorder, wantRetryAfter string) {
	t.Helper()
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d; body %q", rec.Code, http.StatusServiceUnavailable, rec.Body.String())
	}
	if got := rec.Result().Header.Values("Retry-After"); len(got) != 1 || got[0] != wantRetryAfter {
		t.Errorf("Retry-After = %q, want exactly [%q]", got, wantRetryAfter)
	}
	if got := rec.Result().Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if got := errorBody(t, rec); got != "service unavailable" {
		t.Errorf("error body = %q, want %q", got, "service unavailable")
	}
}

func checkPassedThrough(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d from the upstream; body %q", rec.Code, wantStatus, rec.Body.String())
	}
	if got := rec.Body.String(); got != upstreamBody {
		t.Errorf("body = %q, want the upstream's %q", got, upstreamBody)
	}
	if got := rec.Result().Header.Values("Retry-After"); len(got) != 0 {
		t.Errorf("Retry-After = %q on an upstream answer, want none", got)
	}
}

func checkBreakerState(t *testing.T, b *breaker, wantState breakerState, wantFailures int) {
	t.Helper()
	s := snapshotBreaker(b)
	if s.state != wantState || s.failures != wantFailures {
		t.Fatalf("breaker state %v with %d failures, want %v with %d", s.state, s.failures, wantState, wantFailures)
	}
}

func checkHits(t *testing.T, u *breakerUpstream, want int64) {
	t.Helper()
	if got := u.hits.Load(); got != want {
		t.Fatalf("upstream hits = %d, want %d", got, want)
	}
}

type scriptedRoundTripper struct {
	mu    sync.Mutex
	steps []func(*http.Request) (*http.Response, error)
	calls int
}

func (s *scriptedRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	s.mu.Lock()
	i := s.calls
	s.calls++
	if i >= len(s.steps) {
		i = len(s.steps) - 1
	}
	step := s.steps[i]
	s.mu.Unlock()
	return step(r)
}

func (s *scriptedRoundTripper) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func stepRefused(*http.Request) (*http.Response, error) {
	return nil, refusedError()
}

func stepStatus(code int) func(*http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: code,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader(upstreamBody)),
			Request:    r,
		}, nil
	}
}

func scriptRoute(t *testing.T, table *RoutingTable, name string, steps ...func(*http.Request) (*http.Response, error)) *scriptedRoundTripper {
	t.Helper()
	bt := routeTransport(t, table, name)
	rt, ok := bt.next.(*retryTransport)
	if !ok {
		t.Fatalf("route %q breaker wraps %T, want *retryTransport", name, bt.next)
	}
	s := &scriptedRoundTripper{steps: steps}
	rt.transport = s
	return s
}

func TestRetryAfterSecondsRoundsUp(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{time.Nanosecond, "1"},
		{time.Millisecond, "1"},
		{999 * time.Millisecond, "1"},
		{time.Second, "1"},
		{time.Second + time.Nanosecond, "2"},
		{1500 * time.Millisecond, "2"},
		{2 * time.Second, "2"},
		{2001 * time.Millisecond, "3"},
		{30 * time.Second, "30"},
		{time.Minute + time.Nanosecond, "61"},
		{time.Hour, "3600"},
	}
	for _, tt := range tests {
		t.Run(tt.d.String(), func(t *testing.T) {
			if got := retryAfterSeconds(tt.d); got != tt.want {
				t.Errorf("retryAfterSeconds(%v) = %q, want %q", tt.d, got, tt.want)
			}
		})
	}
}

func TestBreakerRejectionNeverReachesTheUpstream(t *testing.T) {
	up := newBreakerUpstream(t, http.StatusServiceUnavailable)
	h, table := newBreakerGate(t, config.RoutesConfig{
		Name: "orders", Prefix: "/orders", Location: up.srv.URL,
		ProxyBreakerFailureThreshold: 2, ProxyBreakerOpenDuration: 1500 * time.Millisecond,
	})
	b := routeBreaker(t, table, "orders")
	freezeBreakerClock(b)

	checkPassedThrough(t, breakerGet(h, "/orders/1"), http.StatusServiceUnavailable)
	checkPassedThrough(t, breakerGet(h, "/orders/1"), http.StatusServiceUnavailable)
	checkHits(t, up, 2)
	checkBreakerState(t, b, stateOpen, 0)

	before := snapshotBreaker(b)
	up.status.Store(http.StatusOK)
	for range 5 {
		checkRejectedByBreaker(t, breakerGet(h, "/orders/1"), "2")
	}
	post := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(`{"item":1}`))
	checkRejectedByBreaker(t, breakerDo(h, post), "2")
	head := httptest.NewRequest(http.MethodHead, "/orders/1", nil)
	if rec := breakerDo(h, head); rec.Code != http.StatusServiceUnavailable || rec.Result().Header.Get("Retry-After") != "2" {
		t.Errorf("HEAD status %d Retry-After %q, want 503 and 2", rec.Code, rec.Result().Header.Get("Retry-After"))
	}

	checkHits(t, up, 2)
	if after := snapshotBreaker(b); after != before {
		t.Errorf("breaker changed on rejected requests: before %+v, after %+v", before, after)
	}
}

func TestBreakerRetryAfterFromTheRouteOpenDuration(t *testing.T) {
	tests := []struct {
		name string
		open time.Duration
		want string
	}{
		{"one nanosecond", time.Nanosecond, "1"},
		{"just under a second", 999 * time.Millisecond, "1"},
		{"exactly one second", time.Second, "1"},
		{"one and a half seconds", 1500 * time.Millisecond, "2"},
		{"exactly two seconds", 2 * time.Second, "2"},
		{"just over two seconds", 2001 * time.Millisecond, "3"},
		{"zero means the 30s default", 0, "30"},
		{"just over ninety seconds", 90*time.Second + time.Nanosecond, "91"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			up := newBreakerUpstream(t, http.StatusServiceUnavailable)
			h, table := newBreakerGate(t, config.RoutesConfig{
				Name: "r", Prefix: "/r", Location: up.srv.URL,
				ProxyBreakerFailureThreshold: 1, ProxyBreakerOpenDuration: tt.open,
			})
			freezeBreakerClock(routeBreaker(t, table, "r"))

			checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusServiceUnavailable)
			checkRejectedByBreaker(t, breakerGet(h, "/r/x"), tt.want)
			checkHits(t, up, 1)
		})
	}
}

func TestBreakerCountsOnlyUpstream503AsAFailingStatus(t *testing.T) {
	statuses := []int{
		http.StatusOK, http.StatusCreated, http.StatusNoContent, http.StatusMovedPermanently,
		http.StatusBadRequest, http.StatusNotFound, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusNotImplemented, http.StatusBadGateway,
		http.StatusGatewayTimeout, http.StatusHTTPVersionNotSupported,
	}
	for _, code := range statuses {
		t.Run(http.StatusText(code), func(t *testing.T) {
			up := newBreakerUpstream(t, code)
			h, table := newBreakerGate(t, config.RoutesConfig{
				Name: "r", Prefix: "/r", Location: up.srv.URL, ProxyBreakerFailureThreshold: 2,
			})
			b := routeBreaker(t, table, "r")
			for range 10 {
				if rec := breakerGet(h, "/r/x"); rec.Code != code {
					t.Fatalf("status = %d, want %d passed through", rec.Code, code)
				}
			}
			checkHits(t, up, 10)
			checkBreakerState(t, b, stateClosed, 0)
		})
	}
}

func TestBreakerUpstream503Trips(t *testing.T) {
	up := newBreakerUpstream(t, http.StatusServiceUnavailable)
	h, table := newBreakerGate(t, config.RoutesConfig{
		Name: "r", Prefix: "/r", Location: up.srv.URL, ProxyBreakerFailureThreshold: 2,
	})
	b := routeBreaker(t, table, "r")
	freezeBreakerClock(b)

	checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusServiceUnavailable)
	checkBreakerState(t, b, stateClosed, 1)

	up.status.Store(http.StatusInternalServerError)
	breakerGet(h, "/r/x")
	checkBreakerState(t, b, stateClosed, 0)

	up.status.Store(http.StatusServiceUnavailable)
	checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusServiceUnavailable)
	checkBreakerState(t, b, stateClosed, 1)
	checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusServiceUnavailable)
	checkBreakerState(t, b, stateOpen, 0)
	checkRejectedByBreaker(t, breakerGet(h, "/r/x"), "30")
	checkHits(t, up, 4)
}

func TestBreakerHeaderTimeoutIsAFailure(t *testing.T) {
	up := newBreakerUpstream(t, http.StatusOK)
	up.hold.Store(true)
	h, table := newBreakerGate(t, config.RoutesConfig{
		Name: "slow", Prefix: "/slow", Location: up.srv.URL,
		ProxyUpstreamTimeout: 50 * time.Millisecond, ProxyBreakerFailureThreshold: 1, ProxyBreakerOpenDuration: 7 * time.Second,
	})
	b := routeBreaker(t, table, "slow")
	freezeBreakerClock(b)

	rec := breakerGet(h, "/slow/x")
	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusGatewayTimeout)
	}
	if got := rec.Result().Header.Get("Retry-After"); got != "" {
		t.Errorf("Retry-After = %q on a header timeout, want none", got)
	}
	checkBreakerState(t, b, stateOpen, 0)
	checkRejectedByBreaker(t, breakerGet(h, "/slow/x"), "7")
	checkHits(t, up, 1)
}

func TestBreakerRefusedConnectionIsAFailure(t *testing.T) {
	h, table := newBreakerGate(t, config.RoutesConfig{
		Name: "down", Prefix: "/down", Location: deadUpstreamURL(t),
		ProxyRetryBaseDelay: time.Millisecond, ProxyBreakerFailureThreshold: 2, ProxyBreakerOpenDuration: 4 * time.Second,
	})
	b := routeBreaker(t, table, "down")
	freezeBreakerClock(b)

	for i, method := range []string{http.MethodPost, http.MethodGet} {
		rec := breakerDo(h, httptest.NewRequest(method, "/down/x", nil))
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("%s status = %d, want %d", method, rec.Code, http.StatusBadGateway)
		}
		if got := rec.Result().Header.Get("Retry-After"); got != "" {
			t.Errorf("%s Retry-After = %q on a refused connection, want none", method, got)
		}
		if i == 0 {
			checkBreakerState(t, b, stateClosed, 1)
		}
	}
	checkBreakerState(t, b, stateOpen, 0)
	checkRejectedByBreaker(t, breakerGet(h, "/down/x"), "4")
}

func TestBreakerRetriedRequestCountsOnce(t *testing.T) {
	h, table := newBreakerGate(t, config.RoutesConfig{
		Name: "down", Prefix: "/down", Location: deadUpstreamURL(t),
		ProxyRetryAttempts: 2, ProxyRetryBaseDelay: time.Millisecond, ProxyBreakerFailureThreshold: 3,
	})
	b := routeBreaker(t, table, "down")

	for want := 1; want <= 2; want++ {
		if rec := breakerGet(h, "/down/x"); rec.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadGateway)
		}
		checkBreakerState(t, b, stateClosed, want)
	}
	breakerGet(h, "/down/x")
	checkBreakerState(t, b, stateOpen, 0)
}

func TestBreakerRetriedRequestReportsTheLastAttempt(t *testing.T) {
	t.Run("refused twice then 503 is one failure", func(t *testing.T) {
		h, table := newBreakerGate(t, config.RoutesConfig{
			Name: "r", Prefix: "/r", Location: "http://upstream.invalid",
			ProxyRetryAttempts: 2, ProxyRetryBaseDelay: time.Millisecond, ProxyBreakerFailureThreshold: 3,
		})
		b := routeBreaker(t, table, "r")
		for want := 1; want <= 2; want++ {
			s := scriptRoute(t, table, "r", stepRefused, stepRefused, stepStatus(http.StatusServiceUnavailable))
			checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusServiceUnavailable)
			if got := s.callCount(); got != 3 {
				t.Fatalf("attempts = %d, want 3", got)
			}
			checkBreakerState(t, b, stateClosed, want)
		}
	})

	t.Run("refused twice then 200 is one success", func(t *testing.T) {
		h, table := newBreakerGate(t, config.RoutesConfig{
			Name: "r", Prefix: "/r", Location: "http://upstream.invalid",
			ProxyRetryAttempts: 2, ProxyRetryBaseDelay: time.Millisecond, ProxyBreakerFailureThreshold: 3,
		})
		b := routeBreaker(t, table, "r")
		scriptRoute(t, table, "r", stepStatus(http.StatusServiceUnavailable))
		breakerGet(h, "/r/x")
		breakerGet(h, "/r/x")
		checkBreakerState(t, b, stateClosed, 2)

		s := scriptRoute(t, table, "r", stepRefused, stepRefused, stepStatus(http.StatusOK))
		checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusOK)
		if got := s.callCount(); got != 3 {
			t.Fatalf("attempts = %d, want 3", got)
		}
		checkBreakerState(t, b, stateClosed, 0)
	})

	t.Run("refused on every attempt is one failure", func(t *testing.T) {
		h, table := newBreakerGate(t, config.RoutesConfig{
			Name: "r", Prefix: "/r", Location: "http://upstream.invalid",
			ProxyRetryAttempts: 2, ProxyRetryBaseDelay: time.Millisecond, ProxyBreakerFailureThreshold: 3,
		})
		b := routeBreaker(t, table, "r")
		s := scriptRoute(t, table, "r", stepRefused)
		if rec := breakerGet(h, "/r/x"); rec.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadGateway)
		}
		if got := s.callCount(); got != 3 {
			t.Fatalf("attempts = %d, want 3", got)
		}
		checkBreakerState(t, b, stateClosed, 1)
	})

	t.Run("a half-open probe retried to success closes", func(t *testing.T) {
		h, table := newBreakerGate(t, config.RoutesConfig{
			Name: "r", Prefix: "/r", Location: "http://upstream.invalid",
			ProxyRetryAttempts: 2, ProxyRetryBaseDelay: time.Millisecond,
			ProxyBreakerFailureThreshold: 1, ProxyBreakerOpenDuration: 5 * time.Second,
		})
		b := routeBreaker(t, table, "r")
		c := freezeBreakerClock(b)
		scriptRoute(t, table, "r", stepStatus(http.StatusServiceUnavailable))
		breakerGet(h, "/r/x")
		checkBreakerState(t, b, stateOpen, 0)

		c.advance(5 * time.Second)
		s := scriptRoute(t, table, "r", stepRefused, stepRefused, stepStatus(http.StatusOK))
		checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusOK)
		if got := s.callCount(); got != 3 {
			t.Fatalf("attempts = %d, want 3", got)
		}
		checkBreakerState(t, b, stateClosed, 0)
	})
}

func TestBreakerClientDisconnectIsIgnored(t *testing.T) {
	t.Run("while the upstream is answering", func(t *testing.T) {
		up := newBreakerUpstream(t, http.StatusServiceUnavailable)
		h, table := newBreakerGate(t, config.RoutesConfig{
			Name: "r", Prefix: "/r", Location: up.srv.URL, ProxyBreakerFailureThreshold: 2,
		})
		b := routeBreaker(t, table, "r")
		breakerGet(h, "/r/x")
		checkBreakerState(t, b, stateClosed, 1)
		up.drainArrived()
		up.hold.Store(true)

		for range 3 {
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				defer close(done)
				breakerDo(h, httptest.NewRequest(http.MethodGet, "/r/x", nil).WithContext(ctx))
			}()
			up.waitArrived(t)
			cancel()
			<-done
			checkBreakerState(t, b, stateClosed, 1)
		}
	})

	t.Run("before the request is sent", func(t *testing.T) {
		up := newBreakerUpstream(t, http.StatusOK)
		h, table := newBreakerGate(t, config.RoutesConfig{
			Name: "r", Prefix: "/r", Location: up.srv.URL, ProxyBreakerFailureThreshold: 1,
		})
		b := routeBreaker(t, table, "r")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		for range 3 {
			breakerDo(h, httptest.NewRequest(http.MethodGet, "/r/x", nil).WithContext(ctx))
		}
		checkBreakerState(t, b, stateClosed, 0)
		checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusOK)
	})

	t.Run("during the retry wait", func(t *testing.T) {
		h, table := newBreakerGate(t, config.RoutesConfig{
			Name: "r", Prefix: "/r", Location: "http://upstream.invalid",
			ProxyRetryAttempts: 2, ProxyRetryBaseDelay: time.Hour, ProxyBreakerFailureThreshold: 1,
		})
		b := routeBreaker(t, table, "r")
		first := make(chan struct{})
		scriptRoute(t, table, "r",
			func(*http.Request) (*http.Response, error) {
				close(first)
				return nil, refusedError()
			},
			func(r *http.Request) (*http.Response, error) {
				<-r.Context().Done()
				return nil, r.Context().Err()
			},
		)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			breakerDo(h, httptest.NewRequest(http.MethodGet, "/r/x", nil).WithContext(ctx))
		}()
		select {
		case <-first:
		case <-time.After(5 * time.Second):
			t.Fatal("the first attempt never ran")
		}
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("the request did not stop after the client left")
		}
		checkBreakerState(t, b, stateClosed, 0)
	})

	t.Run("a header timeout is still a failure", func(t *testing.T) {
		up := newBreakerUpstream(t, http.StatusOK)
		up.hold.Store(true)
		h, table := newBreakerGate(t, config.RoutesConfig{
			Name: "r", Prefix: "/r", Location: up.srv.URL,
			ProxyUpstreamTimeout: 30 * time.Millisecond, ProxyBreakerFailureThreshold: 2,
		})
		b := routeBreaker(t, table, "r")
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		breakerDo(h, httptest.NewRequest(http.MethodGet, "/r/x", nil).WithContext(ctx))
		checkBreakerState(t, b, stateClosed, 1)
	})
}

func TestBreakerEachRouteHasItsOwnBreaker(t *testing.T) {
	failing := newBreakerUpstream(t, http.StatusServiceUnavailable)
	healthy := newBreakerUpstream(t, http.StatusOK)
	h, table := newBreakerGate(t,
		config.RoutesConfig{Name: "a", Prefix: "/a", Location: failing.srv.URL, ProxyBreakerFailureThreshold: 1, ProxyBreakerOpenDuration: 5 * time.Second},
		config.RoutesConfig{Name: "b", Prefix: "/b", Location: healthy.srv.URL, ProxyBreakerFailureThreshold: 1},
	)
	ba, bb := routeBreaker(t, table, "a"), routeBreaker(t, table, "b")
	if ba == bb {
		t.Fatal("routes a and b share one breaker")
	}
	if routeTransport(t, table, "a") == routeTransport(t, table, "b") {
		t.Fatal("routes a and b share one breaker transport")
	}
	freezeBreakerClock(ba)
	freezeBreakerClock(bb)

	checkPassedThrough(t, breakerGet(h, "/a/x"), http.StatusServiceUnavailable)
	checkBreakerState(t, ba, stateOpen, 0)
	checkRejectedByBreaker(t, breakerGet(h, "/a/x"), "5")

	for range 3 {
		checkPassedThrough(t, breakerGet(h, "/b/x"), http.StatusOK)
	}
	checkBreakerState(t, bb, stateClosed, 0)
	checkHits(t, healthy, 3)

	healthy.status.Store(http.StatusServiceUnavailable)
	checkPassedThrough(t, breakerGet(h, "/b/x"), http.StatusServiceUnavailable)
	checkRejectedByBreaker(t, breakerGet(h, "/b/x"), "30")
	checkRejectedByBreaker(t, breakerGet(h, "/a/x"), "5")
	checkHits(t, failing, 1)
}

func TestBreakerDefaultsWhenSettingsAreZero(t *testing.T) {
	up := newBreakerUpstream(t, http.StatusServiceUnavailable)
	h, table := newBreakerGate(t, config.RoutesConfig{Name: "r", Prefix: "/r", Location: up.srv.URL})
	b := routeBreaker(t, table, "r")
	if b.threshold != 5 || b.openDuration != 30*time.Second {
		t.Fatalf("breaker threshold %d, open %v, want 5 and 30s", b.threshold, b.openDuration)
	}
	c := freezeBreakerClock(b)

	for want := 1; want <= 4; want++ {
		checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusServiceUnavailable)
		checkBreakerState(t, b, stateClosed, want)
	}
	checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusServiceUnavailable)
	checkBreakerState(t, b, stateOpen, 0)
	checkRejectedByBreaker(t, breakerGet(h, "/r/x"), "30")

	c.advance(30*time.Second - time.Nanosecond)
	checkRejectedByBreaker(t, breakerGet(h, "/r/x"), "30")
	checkHits(t, up, 5)

	c.advance(time.Nanosecond)
	up.status.Store(http.StatusOK)
	checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusOK)
	checkBreakerState(t, b, stateClosed, 0)
	checkHits(t, up, 6)
}

func TestBreakerSettingsReachTheRouteBreaker(t *testing.T) {
	_, table := newBreakerGate(t,
		config.RoutesConfig{Name: "a", Prefix: "/a", Location: "http://upstream.invalid", ProxyBreakerFailureThreshold: 7, ProxyBreakerOpenDuration: 1500 * time.Millisecond},
		config.RoutesConfig{Name: "b", Prefix: "/b", Location: "http://upstream.invalid", ProxyBreakerFailureThreshold: 2},
		config.RoutesConfig{Name: "c", Prefix: "/c", Location: "http://upstream.invalid", ProxyBreakerOpenDuration: time.Minute},
	)
	tests := []struct {
		route     string
		threshold int
		open      time.Duration
	}{
		{"a", 7, 1500 * time.Millisecond},
		{"b", 2, 30 * time.Second},
		{"c", 5, time.Minute},
	}
	for _, tt := range tests {
		b := routeBreaker(t, table, tt.route)
		if b.threshold != tt.threshold || b.openDuration != tt.open {
			t.Errorf("route %q breaker threshold %d, open %v, want %d and %v", tt.route, b.threshold, b.openDuration, tt.threshold, tt.open)
		}
	}
}

func TestBreakerHalfOpenProbe(t *testing.T) {
	const open = 10 * time.Second
	setup := func(t *testing.T, timeout time.Duration) (*Handler, *breaker, *breakerClock, *breakerUpstream) {
		t.Helper()
		up := newBreakerUpstream(t, http.StatusServiceUnavailable)
		h, table := newBreakerGate(t, config.RoutesConfig{
			Name: "r", Prefix: "/r", Location: up.srv.URL, ProxyUpstreamTimeout: timeout,
			ProxyBreakerFailureThreshold: 1, ProxyBreakerOpenDuration: open,
		})
		b := routeBreaker(t, table, "r")
		c := freezeBreakerClock(b)
		checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusServiceUnavailable)
		checkBreakerState(t, b, stateOpen, 0)
		checkRejectedByBreaker(t, breakerGet(h, "/r/x"), "10")
		checkHits(t, up, 1)
		up.drainArrived()
		c.advance(open)
		return h, b, c, up
	}

	t.Run("success closes", func(t *testing.T) {
		h, b, _, up := setup(t, 0)
		up.status.Store(http.StatusOK)
		checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusOK)
		checkBreakerState(t, b, stateClosed, 0)
		checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusOK)
		checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusOK)
		checkHits(t, up, 4)
	})

	t.Run("a 500 counts as success and closes", func(t *testing.T) {
		h, b, _, up := setup(t, 0)
		up.status.Store(http.StatusInternalServerError)
		breakerGet(h, "/r/x")
		checkBreakerState(t, b, stateClosed, 0)
	})

	t.Run("503 reopens from the report time", func(t *testing.T) {
		h, b, c, up := setup(t, 0)
		checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusServiceUnavailable)
		checkBreakerState(t, b, stateOpen, 0)
		if s := snapshotBreaker(b); !s.openedAt.Equal(c.now()) {
			t.Fatalf("openedAt = %v, want %v", s.openedAt, c.now())
		}
		checkRejectedByBreaker(t, breakerGet(h, "/r/x"), "10")
		c.advance(open - time.Nanosecond)
		checkRejectedByBreaker(t, breakerGet(h, "/r/x"), "10")
		checkHits(t, up, 2)

		c.advance(time.Nanosecond)
		up.status.Store(http.StatusOK)
		checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusOK)
		checkBreakerState(t, b, stateClosed, 0)
		checkHits(t, up, 3)
	})

	t.Run("a header timeout reopens", func(t *testing.T) {
		h, b, _, up := setup(t, 30*time.Millisecond)
		up.hold.Store(true)
		if rec := breakerGet(h, "/r/x"); rec.Code != http.StatusGatewayTimeout {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusGatewayTimeout)
		}
		checkBreakerState(t, b, stateOpen, 0)
		checkRejectedByBreaker(t, breakerGet(h, "/r/x"), "10")
		checkHits(t, up, 2)
	})

	t.Run("a concurrent request during the probe gets 503", func(t *testing.T) {
		h, b, _, up := setup(t, 0)
		up.status.Store(http.StatusOK)
		up.hold.Store(true)

		probe := make(chan *httptest.ResponseRecorder, 1)
		go func() { probe <- breakerGet(h, "/r/x") }()
		up.waitArrived(t)

		for range 3 {
			checkRejectedByBreaker(t, breakerGet(h, "/r/x"), "10")
		}
		post := httptest.NewRequest(http.MethodPost, "/r/x", strings.NewReader("body"))
		checkRejectedByBreaker(t, breakerDo(h, post), "10")
		checkHits(t, up, 2)
		if s := snapshotBreaker(b); s.state != stateHalfOpen || !s.probing {
			t.Fatalf("during the probe got %+v, want half-open with the slot held", s)
		}

		up.releaseAll()
		select {
		case rec := <-probe:
			checkPassedThrough(t, rec, http.StatusOK)
		case <-time.After(5 * time.Second):
			t.Fatal("the probe never finished")
		}
		checkBreakerState(t, b, stateClosed, 0)
		checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusOK)
		checkHits(t, up, 3)
	})

	t.Run("a probe whose client leaves frees the slot", func(t *testing.T) {
		h, b, _, up := setup(t, 0)
		up.hold.Store(true)

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			breakerDo(h, httptest.NewRequest(http.MethodGet, "/r/x", nil).WithContext(ctx))
		}()
		up.waitArrived(t)
		checkRejectedByBreaker(t, breakerGet(h, "/r/x"), "10")
		cancel()
		<-done

		if s := snapshotBreaker(b); s.state != stateHalfOpen || s.probing {
			t.Fatalf("after the probe's client left got %+v, want half-open with the slot free", s)
		}
		up.hold.Store(false)
		up.status.Store(http.StatusOK)
		checkPassedThrough(t, breakerGet(h, "/r/x"), http.StatusOK)
		checkBreakerState(t, b, stateClosed, 0)
		checkHits(t, up, 3)
	})
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func captureDefaultLog(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return buf
}

type breakerLogLine struct {
	level, route, from, to string
}

func breakerLogLines(t *testing.T, buf *syncBuffer) []breakerLogLine {
	t.Helper()
	var out []breakerLogLine
	for line := range strings.Lines(buf.String()) {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		if entry["msg"] != "circuit breaker state changed" {
			continue
		}
		str := func(k string) string {
			s, ok := entry[k].(string)
			if !ok {
				t.Errorf("log line %q: %s is %T, want a string", line, k, entry[k])
			}
			return s
		}
		out = append(out, breakerLogLine{level: str("level"), route: str("route"), from: str("from"), to: str("to")})
	}
	return out
}

func checkBreakerLogLines(t *testing.T, buf *syncBuffer, want ...breakerLogLine) {
	t.Helper()
	got := breakerLogLines(t, buf)
	if len(got) != len(want) {
		t.Fatalf("breaker log lines %+v, want %+v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("breaker log lines %+v, want %+v", got, want)
		}
	}
}

func TestBreakerLogsEachStateChange(t *testing.T) {
	buf := captureDefaultLog(t)
	orders := newBreakerUpstream(t, http.StatusServiceUnavailable)
	billing := newBreakerUpstream(t, http.StatusServiceUnavailable)
	h, table := newBreakerGate(t,
		config.RoutesConfig{Name: "orders", Prefix: "/orders", Location: orders.srv.URL, ProxyBreakerFailureThreshold: 2, ProxyBreakerOpenDuration: 10 * time.Second},
		config.RoutesConfig{Name: "billing", Prefix: "/billing", Location: billing.srv.URL, ProxyBreakerFailureThreshold: 1},
	)
	b := routeBreaker(t, table, "orders")
	c := freezeBreakerClock(b)
	freezeBreakerClock(routeBreaker(t, table, "billing"))

	trip := breakerLogLine{"WARN", "orders", "closed", "open"}
	probe := breakerLogLine{"INFO", "orders", "open", "half-open"}
	reopen := breakerLogLine{"WARN", "orders", "half-open", "open"}
	closed := breakerLogLine{"INFO", "orders", "half-open", "closed"}

	breakerGet(h, "/orders/x")
	checkBreakerLogLines(t, buf)

	breakerGet(h, "/orders/x")
	checkBreakerLogLines(t, buf, trip)

	breakerGet(h, "/orders/x")
	breakerGet(h, "/orders/x")
	checkBreakerLogLines(t, buf, trip)

	c.advance(10 * time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	breakerDo(h, httptest.NewRequest(http.MethodGet, "/orders/x", nil).WithContext(ctx))
	checkBreakerState(t, b, stateHalfOpen, 0)
	checkBreakerLogLines(t, buf, trip, probe)

	breakerGet(h, "/orders/x")
	checkBreakerLogLines(t, buf, trip, probe, reopen)

	c.advance(10 * time.Second)
	orders.status.Store(http.StatusOK)
	breakerGet(h, "/orders/x")
	checkBreakerLogLines(t, buf, trip, probe, reopen, probe, closed)

	breakerGet(h, "/orders/x")
	breakerGet(h, "/billing/x")
	checkBreakerLogLines(t, buf, trip, probe, reopen, probe, closed, breakerLogLine{"WARN", "billing", "closed", "open"})
}

func TestBreakerLogUsesTheCurrentDefaultLogger(t *testing.T) {
	up := newBreakerUpstream(t, http.StatusServiceUnavailable)
	h, table := newBreakerGate(t, config.RoutesConfig{Name: "late", Prefix: "/late", Location: up.srv.URL, ProxyBreakerFailureThreshold: 1})
	freezeBreakerClock(routeBreaker(t, table, "late"))

	buf := captureDefaultLog(t)
	breakerGet(h, "/late/x")
	checkBreakerLogLines(t, buf, breakerLogLine{"WARN", "late", "closed", "open"})
}

func TestLogBreakerChangeLevels(t *testing.T) {
	buf := captureDefaultLog(t)
	log := logBreakerChange("svc")
	for _, e := range breakerEdges {
		log(e.from, e.to)
	}
	checkBreakerLogLines(t, buf,
		breakerLogLine{"WARN", "svc", "closed", "open"},
		breakerLogLine{"INFO", "svc", "open", "half-open"},
		breakerLogLine{"INFO", "svc", "half-open", "closed"},
		breakerLogLine{"WARN", "svc", "half-open", "open"},
	)
}

func TestBreakerOverARealConnection(t *testing.T) {
	up := newBreakerUpstream(t, http.StatusServiceUnavailable)
	h, table := newBreakerGate(t, config.RoutesConfig{
		Name: "r", Prefix: "/r", Location: up.srv.URL,
		ProxyBreakerFailureThreshold: 2, ProxyBreakerOpenDuration: 2500 * time.Millisecond,
	})
	b := routeBreaker(t, table, "r")
	freezeBreakerClock(b)
	served := make(chan struct{}, 16)
	gate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() { served <- struct{}{} }()
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(gate.Close)
	waitServed := func(t *testing.T) {
		t.Helper()
		select {
		case <-served:
		case <-time.After(5 * time.Second):
			t.Fatal("the gate never finished the request")
		}
	}

	res, err := gate.Client().Get(gate.URL + "/r/x")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	res.Body.Close()
	waitServed(t)
	checkBreakerState(t, b, stateClosed, 1)

	up.drainArrived()
	up.hold.Store(true)
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, gate.URL+"/r/x", nil)
	if err != nil {
		t.Fatalf("building request: %v", err)
	}
	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		if res, err := gate.Client().Do(req); err == nil {
			res.Body.Close()
		}
	}()
	up.waitArrived(t)
	cancel()
	<-clientDone
	waitServed(t)
	checkBreakerState(t, b, stateClosed, 1)

	up.hold.Store(false)
	res, err = gate.Client().Get(gate.URL + "/r/x")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	res.Body.Close()
	waitServed(t)
	checkBreakerState(t, b, stateOpen, 0)
	hits := up.hits.Load()

	res, err = gate.Client().Get(gate.URL + "/r/x")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer res.Body.Close()
	waitServed(t)
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusServiceUnavailable)
	}
	if got := res.Header.Values("Retry-After"); len(got) != 1 || got[0] != "3" {
		t.Errorf("Retry-After = %q, want exactly [\"3\"]", got)
	}
	if got := res.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var body struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil || body.Error != "service unavailable" {
		t.Errorf("body error = %q (decode err %v), want %q", body.Error, err, "service unavailable")
	}
	checkHits(t, up, hits)
}

func TestBreakerRequestDeadlineIsAFailure(t *testing.T) {
	t.Run("while the upstream is answering", func(t *testing.T) {
		up := newBreakerUpstream(t, http.StatusOK)
		up.hold.Store(true)
		h, table := newBreakerGate(t, config.RoutesConfig{
			Name: "r", Prefix: "/r", Location: up.srv.URL, ProxyBreakerFailureThreshold: 2,
		})
		b := routeBreaker(t, table, "r")
		freezeBreakerClock(b)

		for want := 1; want <= 2; want++ {
			ctx := newExpiringContext()
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() {
				done <- breakerDo(h, httptest.NewRequest(http.MethodGet, "/r/x", nil).WithContext(ctx))
			}()
			up.waitArrived(t)
			ctx.expire()
			var rec *httptest.ResponseRecorder
			select {
			case rec = <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("the request did not stop after its deadline")
			}
			if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
				t.Fatalf("request context error = %v, want context.DeadlineExceeded", ctx.Err())
			}
			if rec.Code == http.StatusOK {
				t.Fatalf("status = %d, want an error answer", rec.Code)
			}
			checkHits(t, up, int64(want))
			if want < 2 {
				checkBreakerState(t, b, stateClosed, want)
			}
		}
		checkBreakerState(t, b, stateOpen, 0)
		checkHits(t, up, 2)
		checkRejectedByBreaker(t, breakerGet(h, "/r/x"), "30")
		checkHits(t, up, 2)
	})

	t.Run("before the request is sent", func(t *testing.T) {
		up := newBreakerUpstream(t, http.StatusOK)
		h, table := newBreakerGate(t, config.RoutesConfig{
			Name: "r", Prefix: "/r", Location: up.srv.URL, ProxyBreakerFailureThreshold: 1,
		})
		b := routeBreaker(t, table, "r")
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()
		breakerDo(h, httptest.NewRequest(http.MethodGet, "/r/x", nil).WithContext(ctx))
		checkBreakerState(t, b, stateOpen, 0)
		checkHits(t, up, 0)
	})

	t.Run("during the retry wait", func(t *testing.T) {
		h, table := newBreakerGate(t, config.RoutesConfig{
			Name: "r", Prefix: "/r", Location: "http://upstream.invalid",
			ProxyRetryAttempts: 2, ProxyRetryBaseDelay: time.Hour, ProxyBreakerFailureThreshold: 1,
		})
		b := routeBreaker(t, table, "r")
		s := scriptRoute(t, table, "r", stepRefused, func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()
		breakerDo(h, httptest.NewRequest(http.MethodGet, "/r/x", nil).WithContext(ctx))
		if s.callCount() < 1 {
			t.Fatal("the first attempt never ran")
		}
		checkBreakerState(t, b, stateOpen, 0)
	})

	t.Run("a half-open probe whose deadline runs out reopens", func(t *testing.T) {
		up := newBreakerUpstream(t, http.StatusServiceUnavailable)
		h, table := newBreakerGate(t, config.RoutesConfig{
			Name: "r", Prefix: "/r", Location: up.srv.URL,
			ProxyBreakerFailureThreshold: 1, ProxyBreakerOpenDuration: 10 * time.Second,
		})
		b := routeBreaker(t, table, "r")
		c := freezeBreakerClock(b)
		breakerGet(h, "/r/x")
		checkBreakerState(t, b, stateOpen, 0)

		c.advance(10 * time.Second)
		up.hold.Store(true)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()
		breakerDo(h, httptest.NewRequest(http.MethodGet, "/r/x", nil).WithContext(ctx))
		checkBreakerState(t, b, stateOpen, 0)
		if s := snapshotBreaker(b); !s.openedAt.Equal(c.now()) {
			t.Fatalf("openedAt = %v, want %v", s.openedAt, c.now())
		}
		checkRejectedByBreaker(t, breakerGet(h, "/r/x"), "10")
	})
}

func TestBreakerResultForAFinishedRequestContext(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	causeCanceled, cancelCause := context.WithCancelCause(context.Background())
	cancelCause(errors.New("client went away"))
	expired, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()
	causeExpired, cancelCauseExpired := context.WithDeadlineCause(context.Background(), time.Now().Add(-time.Second), errors.New("budget spent"))
	defer cancelCauseExpired()
	canceledThenExpired, cancelCTE := context.WithTimeout(canceled, time.Hour)
	defer cancelCTE()

	tests := []struct {
		name string
		ctx  context.Context
		err  error
		want Result
	}{
		{"live context, transport error", context.Background(), refusedError(), ResultFailure},
		{"canceled", canceled, context.Canceled, ResultIgnored},
		{"canceled with another transport error", canceled, refusedError(), ResultIgnored},
		{"live context with a canceled error", context.Background(), context.Canceled, ResultFailure},
		{"canceled with a cause", causeCanceled, context.Canceled, ResultIgnored},
		{"canceled parent of a timeout", canceledThenExpired, context.Canceled, ResultIgnored},
		{"deadline exceeded", expired, context.DeadlineExceeded, ResultFailure},
		{"deadline exceeded with a cause", causeExpired, context.DeadlineExceeded, ResultFailure},
		{"deadline exceeded with another error", expired, refusedError(), ResultFailure},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/x", nil).WithContext(tt.ctx)
			if got := breakerResult(r, nil, tt.err); got != tt.want {
				t.Errorf("breakerResult() = %v, want %v (context error %v)", got, tt.want, tt.ctx.Err())
			}
		})
	}
}

type closeRecorder struct {
	*strings.Reader
	closed atomic.Int64
}

func (c *closeRecorder) Close() error {
	c.closed.Add(1)
	return nil
}

func openBreakerTransport(t *testing.T) (*breakerTransport, *scriptedRoundTripper) {
	t.Helper()
	b, _ := newTestBreaker(t, 1, time.Minute)
	b.Report(mustAllowBreaker(t, b), ResultFailure)
	if s := snapshotBreaker(b); s.state != stateOpen {
		t.Fatalf("breaker state %v, want open", s.state)
	}
	next := &scriptedRoundTripper{steps: []func(*http.Request) (*http.Response, error){stepStatus(http.StatusOK)}}
	return &breakerTransport{next: next, breaker: b}, next
}

func TestRejectedRoundTripClosesTheBody(t *testing.T) {
	bt, next := openBreakerTransport(t)
	body := &closeRecorder{Reader: strings.NewReader("x")}
	req := httptest.NewRequest(http.MethodPost, "http://upstream.invalid/x", nil)
	req.Body = body

	res, err := bt.RoundTrip(req)
	if !errors.Is(err, errBreakerOpen) {
		t.Fatalf("RoundTrip() error = %v, want errBreakerOpen", err)
	}
	if res != nil {
		t.Errorf("RoundTrip() response = %v, want nil", res)
	}
	if got := body.closed.Load(); got != 1 {
		t.Errorf("request body closed %d times, want once", got)
	}
	if got := next.callCount(); got != 0 {
		t.Errorf("inner transport called %d times, want 0", got)
	}
}

func TestRejectedRoundTripWithoutABody(t *testing.T) {
	tests := []struct {
		name string
		body io.ReadCloser
	}{
		{"nil body", nil},
		{"http.NoBody", http.NoBody},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bt, next := openBreakerTransport(t)
			req := httptest.NewRequest(http.MethodGet, "http://upstream.invalid/x", nil)
			req.Body = tt.body

			res, err := bt.RoundTrip(req)
			if !errors.Is(err, errBreakerOpen) {
				t.Fatalf("RoundTrip() error = %v, want errBreakerOpen", err)
			}
			if res != nil {
				t.Errorf("RoundTrip() response = %v, want nil", res)
			}
			if got := next.callCount(); got != 0 {
				t.Errorf("inner transport called %d times, want 0", got)
			}
		})
	}
}

func TestAdmittedRoundTripLeavesTheBodyToTheInnerTransport(t *testing.T) {
	b, _ := newTestBreaker(t, 1, time.Minute)
	next := &scriptedRoundTripper{steps: []func(*http.Request) (*http.Response, error){stepStatus(http.StatusOK)}}
	bt := &breakerTransport{next: next, breaker: b}
	body := &closeRecorder{Reader: strings.NewReader("x")}
	req := httptest.NewRequest(http.MethodPost, "http://upstream.invalid/x", nil)
	req.Body = body

	res, err := bt.RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip() error = %v, want nil", err)
	}
	res.Body.Close()
	if got := body.closed.Load(); got != 0 {
		t.Errorf("breaker transport closed an admitted request body %d times, want 0", got)
	}
	if got := next.callCount(); got != 1 {
		t.Errorf("inner transport called %d times, want 1", got)
	}
}

type expiringContext struct {
	context.Context
	done chan struct{}
	once sync.Once
	mu   sync.Mutex
	err  error
}

func newExpiringContext() *expiringContext {
	return &expiringContext{Context: context.Background(), done: make(chan struct{})}
}

func (c *expiringContext) Deadline() (time.Time, bool) {
	return breakerEpoch, true
}

func (c *expiringContext) Done() <-chan struct{} {
	return c.done
}

func (c *expiringContext) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *expiringContext) expire() {
	c.once.Do(func() {
		c.mu.Lock()
		c.err = context.DeadlineExceeded
		c.mu.Unlock()
		close(c.done)
	})
}

type transportPanic struct{}

func stepPanic(*http.Request) (*http.Response, error) {
	panic(transportPanic{})
}

func roundTripRecovering(t *testing.T, bt *breakerTransport) (recovered any) {
	t.Helper()
	defer func() { recovered = recover() }()
	res, err := bt.RoundTrip(httptest.NewRequest(http.MethodGet, "http://upstream.invalid/x", nil))
	if err == nil {
		res.Body.Close()
	}
	return nil
}

func TestBreakerTransportPanicReportsTheZeroResult(t *testing.T) {
	t.Run("half-open probe", func(t *testing.T) {
		b, c := newTestBreaker(t, 2, breakerTestOpen)
		opened := tripBreaker(t, b, c)
		c.set(opened.Add(breakerTestOpen))
		next := &scriptedRoundTripper{steps: []func(*http.Request) (*http.Response, error){stepPanic}}
		bt := &breakerTransport{next: next, breaker: b}
		before := snapshotBreaker(b)

		if got := roundTripRecovering(t, bt); got != (transportPanic{}) {
			t.Fatalf("recovered %#v, want the inner transport's panic value", got)
		}
		after := snapshotBreaker(b)
		if after.state != stateHalfOpen || after.probing || after.failures != 0 {
			t.Fatalf("after the panicking probe got %+v, want half-open with the slot free and no failures", after)
		}
		if after.generation != before.generation+2 {
			t.Fatalf("generation %d, want %d: one change to half-open and one for the freed slot", after.generation, before.generation+2)
		}
		if !after.openedAt.Equal(before.openedAt) {
			t.Fatalf("openedAt moved from %v to %v, want no reopen", before.openedAt, after.openedAt)
		}

		next.steps = []func(*http.Request) (*http.Response, error){stepStatus(http.StatusOK)}
		res, err := bt.RoundTrip(httptest.NewRequest(http.MethodGet, "http://upstream.invalid/x", nil))
		if err != nil {
			t.Fatalf("RoundTrip() after the panic error = %v, want the next request to be the probe", err)
		}
		res.Body.Close()
		checkBreakerState(t, b, stateClosed, 0)
		if got := next.callCount(); got != 2 {
			t.Fatalf("inner transport called %d times, want 2", got)
		}
	})

	t.Run("closed", func(t *testing.T) {
		b, _ := newTestBreaker(t, 2, breakerTestOpen)
		failBreaker(t, b, 1)
		next := &scriptedRoundTripper{steps: []func(*http.Request) (*http.Response, error){stepPanic}}
		bt := &breakerTransport{next: next, breaker: b}
		before := snapshotBreaker(b)

		for range 3 {
			if got := roundTripRecovering(t, bt); got != (transportPanic{}) {
				t.Fatalf("recovered %#v, want the inner transport's panic value", got)
			}
		}
		if after := snapshotBreaker(b); after != before {
			t.Fatalf("panics changed the breaker: before %+v, after %+v", before, after)
		}

		next.steps = []func(*http.Request) (*http.Response, error){stepStatus(http.StatusServiceUnavailable)}
		res, err := bt.RoundTrip(httptest.NewRequest(http.MethodGet, "http://upstream.invalid/x", nil))
		if err != nil {
			t.Fatalf("RoundTrip() error = %v, want the 503 response", err)
		}
		res.Body.Close()
		checkBreakerState(t, b, stateOpen, 0)
	})
}
