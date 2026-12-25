package gate

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mihavo/gct/internal/config"
)

type healthChecker struct {
	srv     *httptest.Server
	mu      sync.Mutex
	handler http.HandlerFunc
	seen    []string
	open    map[net.Conn]bool
}

func newHealthChecker(t *testing.T) *healthChecker {
	t.Helper()
	c := &healthChecker{open: make(map[net.Conn]bool)}
	c.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		c.seen = append(c.seen, r.Method+" "+r.URL.Path)
		handler := c.handler
		c.mu.Unlock()
		handler(w, r)
	}))
	c.srv.Config.ConnState = func(conn net.Conn, state http.ConnState) {
		c.mu.Lock()
		defer c.mu.Unlock()
		switch state {
		case http.StateNew:
			c.open[conn] = true
		case http.StateClosed, http.StateHijacked:
			delete(c.open, conn)
		}
	}
	c.srv.Start()
	t.Cleanup(c.srv.Close)
	return c
}

func (c *healthChecker) handle(handler http.HandlerFunc) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.handler = handler
}

func (c *healthChecker) answer(body string) {
	c.handle(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) })
}

func (c *healthChecker) hang(t *testing.T) (arrived chan struct{}, release func()) {
	t.Helper()
	arrived = make(chan struct{}, 16)
	released := make(chan struct{})
	release = sync.OnceFunc(func() { close(released) })
	t.Cleanup(release)
	c.handle(func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		select {
		case <-released:
			io.WriteString(w, healthBody("orders", false))
		case <-r.Context().Done():
		}
	})
	return arrived, release
}

func (c *healthChecker) requests() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.seen)
}

func (c *healthChecker) openConns() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.open)
}

func healthBody(pairs ...any) string {
	targets := make([]map[string]any, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		health := pairs[i+1]
		if healthy, ok := health.(bool); ok {
			health = map[bool]string{true: "healthy", false: "unhealthy"}[healthy]
		}
		targets = append(targets, map[string]any{"name": pairs[i], "health": health})
	}
	body, err := json.Marshal(map[string]any{"targets": targets})
	if err != nil {
		panic(err)
	}
	return string(body)
}

func healthConfig(checkerURL string, interval time.Duration, routes ...string) config.GateConfig {
	cfg := config.GateConfig{CheckerURL: checkerURL, HealthPollInterval: interval}
	for _, name := range routes {
		cfg.Routes = append(cfg.Routes, config.RoutesConfig{Name: name, Prefix: "/" + name, Location: "http://" + name})
	}
	return cfg
}

func mustHealthPoller(t *testing.T, cfg config.GateConfig) *healthPoller {
	t.Helper()
	p, err := newHealthPoller(cfg)
	if err != nil {
		t.Fatalf("newHealthPoller() error = %v", err)
	}
	t.Cleanup(p.client.CloseIdleConnections)
	return p
}

func newClockedPoller(t *testing.T, checkerURL string, routes ...string) (*healthPoller, *breakerClock) {
	t.Helper()
	p := mustHealthPoller(t, healthConfig(checkerURL, time.Minute, routes...))
	c := &breakerClock{}
	c.set(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	p.now = c.now
	return p, c
}

func checkUnhealthy(t *testing.T, p *healthPoller, route string, want bool) {
	t.Helper()
	if got := p.Unhealthy(route); got != want {
		t.Fatalf("Unhealthy(%q) = %t, want %t", route, got, want)
	}
}

func waitClosed(t *testing.T, done <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting: %s", what)
	}
}

func waitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting: %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func goRun(ctx context.Context, p *healthPoller) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.Run(ctx)
	}()
	return done
}

type healthLogLine struct {
	level, route string
}

func checkHealthLog(t *testing.T, buf *syncBuffer, want ...healthLogLine) {
	t.Helper()
	var got []healthLogLine
	for line := range strings.Lines(buf.String()) {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line %q is not JSON: %v", line, err)
		}
		level, _ := entry["level"].(string)
		route, _ := entry["route"].(string)
		got = append(got, healthLogLine{level, route})
	}
	if !slices.Equal(got, want) {
		t.Fatalf("log lines %+v, want %+v\n%s", got, want, buf.String())
	}
}

type healthStep func(*http.Request) (*http.Response, error)

type healthTransport struct {
	mu    sync.Mutex
	start time.Time
	calls []time.Duration
	step  func(call int) healthStep
}

func (h *healthTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	h.mu.Lock()
	call := len(h.calls)
	h.calls = append(h.calls, time.Since(h.start))
	h.mu.Unlock()
	return h.step(call)(r)
}

func (h *healthTransport) callTimes() []time.Duration {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.calls)
}

func useHealthTransport(p *healthPoller, step func(call int) healthStep) *healthTransport {
	h := &healthTransport{start: time.Now(), step: step}
	p.client.Transport = h
	return h
}

func healthReply(body string) healthStep {
	return func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
}

func healthHang(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

type hangingBody struct {
	ctx context.Context
}

func (b hangingBody) Read([]byte) (int, error) {
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

func healthHangInBody(r *http.Request) (*http.Response, error) {
	body := io.MultiReader(strings.NewReader(healthBody("orders", true)), hangingBody{r.Context()})
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(body), Request: r}, nil
}

func TestHealthUnhealthyReturnsWhileAPollHangs(t *testing.T) {
	for _, tt := range []struct {
		name  string
		first bool
	}{
		{"before the first answer", false},
		{"with an earlier unhealthy answer", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			captureDefaultLog(t)
			checker := newHealthChecker(t)
			p, _ := newClockedPoller(t, checker.srv.URL, "orders")
			if tt.first {
				checker.answer(healthBody("orders", false))
				p.poll(t.Context())
			}
			arrived, release := checker.hang(t)

			polled := make(chan struct{})
			go func() {
				defer close(polled)
				p.poll(t.Context())
			}()
			select {
			case <-arrived:
			case <-time.After(5 * time.Second):
				t.Fatal("the poll never reached the checker")
			}

			asked := make(chan struct{})
			var wrong atomic.Int64
			go func() {
				defer close(asked)
				for range 1000 {
					if p.Unhealthy("orders") != tt.first {
						wrong.Add(1)
					}
				}
			}()
			waitClosed(t, asked, "Unhealthy to return while a poll hangs")
			select {
			case <-polled:
				t.Fatal("the poll ended before the checker was released")
			default:
			}
			if n := wrong.Load(); n != 0 {
				t.Fatalf("%d of 1000 answers during a hung poll were not %t", n, tt.first)
			}

			release()
			waitClosed(t, polled, "the released poll to end")
			checkUnhealthy(t, p, "orders", true)
		})
	}
}

func TestHealthConcurrentCallersSeeWholeAnswers(t *testing.T) {
	captureDefaultLog(t)
	p, _ := newClockedPoller(t, "http://checker", "down", "up", "flapping")
	useHealthTransport(p, func(call int) healthStep {
		return healthReply(healthBody("down", false, "up", true, "flapping", call%2 == 0))
	})
	p.poll(t.Context())

	stop := make(chan struct{})
	var wrong atomic.Int64
	var readers sync.WaitGroup
	for range 16 {
		readers.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				p.Unhealthy("flapping")
				if !p.Unhealthy("down") || p.Unhealthy("up") {
					wrong.Add(1)
				}
			}
		})
	}
	for range 300 {
		p.poll(t.Context())
	}
	close(stop)
	readers.Wait()
	if n := wrong.Load(); n != 0 {
		t.Fatalf("%d reads saw a wrong health for a route whose health never changed", n)
	}
}

func TestHealthAnswerIsTrustedForLessThanThreeIntervals(t *testing.T) {
	captureDefaultLog(t)
	checker := newHealthChecker(t)
	checker.answer(healthBody("orders", false))
	p, c := newClockedPoller(t, checker.srv.URL, "orders")
	p.poll(t.Context())

	checkUnhealthy(t, p, "orders", true)
	c.advance(3*time.Minute - time.Nanosecond)
	checkUnhealthy(t, p, "orders", true)
	c.advance(time.Nanosecond)
	checkUnhealthy(t, p, "orders", false)
	c.advance(time.Hour)
	checkUnhealthy(t, p, "orders", false)

	p.poll(t.Context())
	checkUnhealthy(t, p, "orders", true)
}

func TestHealthAgeCountsFromTheArrivalOfTheAnswer(t *testing.T) {
	captureDefaultLog(t)
	checker := newHealthChecker(t)
	p, c := newClockedPoller(t, checker.srv.URL, "orders")
	arrived, release := checker.hang(t)

	polled := make(chan struct{})
	go func() {
		defer close(polled)
		p.poll(t.Context())
	}()
	select {
	case <-arrived:
	case <-time.After(5 * time.Second):
		t.Fatal("the poll never reached the checker")
	}
	c.advance(50 * time.Second)
	release()
	waitClosed(t, polled, "the released poll to end")

	c.advance(3*time.Minute - time.Nanosecond)
	checkUnhealthy(t, p, "orders", true)
	c.advance(time.Nanosecond)
	checkUnhealthy(t, p, "orders", false)
}

func TestHealthUnhealthyIsFalseWithoutAnUnhealthyAnswerForTheRoute(t *testing.T) {
	captureDefaultLog(t)
	checker := newHealthChecker(t)
	p, _ := newClockedPoller(t, checker.srv.URL, "orders", "billing", "unsettled", "nulled", "bare", "absent")
	routes := []string{"orders", "billing", "unsettled", "nulled", "bare", "absent", "unknown", ""}
	for _, route := range routes {
		checkUnhealthy(t, p, route, false)
	}

	checker.answer(`{"targets":[{"name":"orders","health":"unhealthy"},{"name":"billing","health":"healthy"},{"name":"unsettled","health":"unknown"},{"name":"nulled","health":null},{"name":"bare"},{"name":"Unknown","health":"unhealthy"}]}`)
	p.poll(t.Context())
	for _, route := range routes {
		checkUnhealthy(t, p, route, route == "orders")
	}

	unreachable, _ := newClockedPoller(t, deadUpstreamURL(t), "orders")
	for range 3 {
		unreachable.poll(t.Context())
		checkUnhealthy(t, unreachable, "orders", false)
	}
}

var healthBodiesWithoutTargets = []string{`{}`, `null`, `{"status":"ok"}`, `{"targets":null}`, `{"targets":[]}`}

func healthFailures() map[string]http.HandlerFunc {
	healthy := healthBody("orders", true)
	failures := map[string]http.HandlerFunc{
		"garbage body":  func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "<html>ok</html>") },
		"empty body":    func(http.ResponseWriter, *http.Request) {},
		"half a body":   func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, healthy[:len(healthy)-2]) },
		"trailing junk": func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, healthy+"junk") },
		"name that is not a string": func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"targets":[{"name":"orders","health":"healthy"},{"name":7,"health":"healthy"}]}`)
		},
		"targets that is not a list": func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"targets":{"name":"orders","health":"healthy"}}`)
		},
		"cut off with a content length": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", fmt.Sprint(len(healthy)+100))
			io.WriteString(w, healthy)
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		},
		"cut off while chunked": func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, healthy)
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		},
		"connection closed without an answer": func(http.ResponseWriter, *http.Request) {
			panic(http.ErrAbortHandler)
		},
		"padded to one byte over the size limit": func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, healthy+strings.Repeat(" ", maxHealthBodyBytes+1-len(healthy)))
		},
		"padded far over the size limit": func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, healthy+strings.Repeat("\n", 2*maxHealthBodyBytes))
		},
		"over the size limit": func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, healthBody("orders", true, strings.Repeat("x", maxHealthBodyBytes), true))
		},
	}
	for _, body := range healthBodiesWithoutTargets {
		failures["no targets in "+body] = func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) }
	}
	for _, code := range []int{201, 202, 204, 206, 304, 400, 401, 404, 500, 502, 503} {
		failures[fmt.Sprintf("status %d", code)] = func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			if code != 204 && code != 304 {
				io.WriteString(w, healthy)
			}
		}
	}
	for _, code := range []int{301, 302, 303, 307, 308} {
		failures[fmt.Sprintf("redirect %d", code)] = func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/moved" {
				io.WriteString(w, healthy)
				return
			}
			w.Header().Set("Location", "/moved")
			w.WriteHeader(code)
			io.WriteString(w, healthy)
		}
	}
	return failures
}

func checkFailedPoll(t *testing.T, fail http.HandlerFunc) {
	t.Helper()
	buf := captureDefaultLog(t)
	checker := newHealthChecker(t)
	checker.answer(healthBody("orders", false))
	p, c := newClockedPoller(t, checker.srv.URL, "orders")
	p.poll(t.Context())
	unhealthy := healthLogLine{"WARN", "orders"}
	checkHealthLog(t, buf, unhealthy)

	checker.handle(fail)
	c.advance(time.Minute)
	p.poll(t.Context())
	checkUnhealthy(t, p, "orders", true)
	checkHealthLog(t, buf, unhealthy, healthLogLine{level: "WARN"})

	c.advance(2*time.Minute - time.Nanosecond)
	p.poll(t.Context())
	checkUnhealthy(t, p, "orders", true)
	c.advance(time.Nanosecond)
	checkUnhealthy(t, p, "orders", false)
	checkHealthLog(t, buf, unhealthy, healthLogLine{level: "WARN"})
}

func TestHealthFailedPollKeepsTheLastAnswerAndItsAge(t *testing.T) {
	for name, fail := range healthFailures() {
		t.Run(name, func(t *testing.T) { checkFailedPoll(t, fail) })
	}
}

func TestHealthTransportErrorKeepsTheLastAnswerAndItsAge(t *testing.T) {
	captureDefaultLog(t)
	checker := newHealthChecker(t)
	checker.answer(healthBody("orders", false))
	p, c := newClockedPoller(t, checker.srv.URL, "orders")
	p.poll(t.Context())
	checker.srv.Close()

	c.advance(3*time.Minute - time.Nanosecond)
	p.poll(t.Context())
	checkUnhealthy(t, p, "orders", true)
	c.advance(time.Nanosecond)
	checkUnhealthy(t, p, "orders", false)
}

func TestHealthAnswerAtTheSizeLimitCounts(t *testing.T) {
	captureDefaultLog(t)
	checker := newHealthChecker(t)
	body := healthBody("orders", false)
	checker.answer(strings.Repeat(" ", maxHealthBodyBytes-len(body)) + body)
	p, _ := newClockedPoller(t, checker.srv.URL, "orders")
	p.poll(t.Context())
	checkUnhealthy(t, p, "orders", true)
}

func TestHealthRunPollsAtOnceAndThenOncePerInterval(t *testing.T) {
	for _, tt := range []struct {
		name            string
		setting, period time.Duration
	}{
		{"set to 5s", 5 * time.Second, 5 * time.Second},
		{"zero means 2s", 0, 2 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				captureDefaultLog(t)
				p := mustHealthPoller(t, healthConfig("http://checker", tt.setting, "orders"))
				transport := useHealthTransport(p, func(call int) healthStep {
					if call < 3 {
						return healthReply(healthBody("orders", false))
					}
					return stepRefused
				})
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				done := goRun(ctx, p)

				synctest.Wait()
				if got := transport.callTimes(); !slices.Equal(got, []time.Duration{0}) {
					t.Fatalf("polls at %v before any time passed, want one at 0s", got)
				}
				checkUnhealthy(t, p, "orders", true)

				time.Sleep(5*tt.period - time.Nanosecond)
				synctest.Wait()
				want := []time.Duration{0, tt.period, 2 * tt.period, 3 * tt.period, 4 * tt.period}
				if got := transport.callTimes(); !slices.Equal(got, want) {
					t.Fatalf("polls at %v, want %v", got, want)
				}
				checkUnhealthy(t, p, "orders", true)
				time.Sleep(time.Nanosecond)
				checkUnhealthy(t, p, "orders", false)

				cancel()
				<-done
			})
		})
	}
}

func TestHealthHungPollTimesOutAfterOneIntervalAndPollingGoesOn(t *testing.T) {
	const interval = 4 * time.Second
	for _, tt := range []struct {
		name string
		hang healthStep
	}{
		{"no answer", healthHang},
		{"answer stuck in the body", healthHangInBody},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				buf := captureDefaultLog(t)
				p := mustHealthPoller(t, healthConfig("http://checker", interval, "orders"))
				var mu sync.Mutex
				var ended []time.Duration
				endTimes := func() []time.Duration {
					mu.Lock()
					defer mu.Unlock()
					return slices.Clone(ended)
				}
				start := time.Now()
				transport := useHealthTransport(p, func(call int) healthStep {
					if call != 1 && call != 2 {
						return healthReply(healthBody("orders", call != 0))
					}
					return func(r *http.Request) (*http.Response, error) {
						context.AfterFunc(r.Context(), func() {
							mu.Lock()
							defer mu.Unlock()
							ended = append(ended, time.Since(start))
						})
						return tt.hang(r)
					}
				})
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				done := goRun(ctx, p)

				time.Sleep(3*interval - time.Nanosecond)
				synctest.Wait()
				checkUnhealthy(t, p, "orders", true)
				if want := []time.Duration{2 * interval}; !slices.Equal(endTimes(), want) {
					t.Fatalf("hung polls ended at %v, want %v", endTimes(), want)
				}
				checkHealthLog(t, buf, healthLogLine{"WARN", "orders"}, healthLogLine{level: "WARN"})

				time.Sleep(time.Nanosecond)
				synctest.Wait()
				if want := []time.Duration{2 * interval, 3 * interval}; !slices.Equal(endTimes(), want) {
					t.Fatalf("hung polls ended at %v, want %v", endTimes(), want)
				}
				if want := []time.Duration{0, interval, 2 * interval, 3 * interval}; !slices.Equal(transport.callTimes(), want) {
					t.Fatalf("polls at %v, want %v", transport.callTimes(), want)
				}
				checkUnhealthy(t, p, "orders", false)
				checkHealthLog(t, buf,
					healthLogLine{"WARN", "orders"}, healthLogLine{level: "WARN"},
					healthLogLine{level: "INFO"}, healthLogLine{"INFO", "orders"})

				cancel()
				<-done
			})
		})
	}
}

func TestHealthRecovers(t *testing.T) {
	captureDefaultLog(t)
	checker := newHealthChecker(t)
	p, c := newClockedPoller(t, checker.srv.URL, "orders")
	poll := func(body string) {
		t.Helper()
		checker.answer(body)
		c.advance(time.Minute)
		p.poll(t.Context())
	}

	for range 2 {
		poll(healthBody("orders", false))
		checkUnhealthy(t, p, "orders", true)
		poll(healthBody("orders", true))
		checkUnhealthy(t, p, "orders", false)
	}

	poll(healthBody("orders", false))
	for range 5 {
		poll("broken")
	}
	checkUnhealthy(t, p, "orders", false)
	poll(healthBody("orders", false))
	checkUnhealthy(t, p, "orders", true)
	poll("broken")
	checkUnhealthy(t, p, "orders", true)
	poll(healthBody("orders", true))
	checkUnhealthy(t, p, "orders", false)
	poll(healthBody("orders", false))
	poll(healthBody("billing", true))
	checkUnhealthy(t, p, "orders", false)
}

func TestHealthLogsOneLinePerChange(t *testing.T) {
	const broken = "broken"
	ordersDown := healthLogLine{"WARN", "orders"}
	ordersUp := healthLogLine{"INFO", "orders"}
	billingDown := healthLogLine{"WARN", "billing"}
	billingUp := healthLogLine{"INFO", "billing"}
	failing := healthLogLine{level: "WARN"}
	working := healthLogLine{level: "INFO"}
	both := func(orders, billing bool) string { return healthBody("orders", orders, "billing", billing) }

	type poll struct {
		body string
		want []healthLogLine
	}
	for _, tt := range []struct {
		name  string
		polls []poll
	}{
		{"healthy from the start", []poll{{both(true, true), nil}, {both(true, true), nil}}},
		{"unhealthy and back, one route at a time", []poll{
			{both(true, true), nil},
			{both(false, true), []healthLogLine{ordersDown}},
			{both(false, true), nil},
			{both(false, false), []healthLogLine{billingDown}},
			{both(true, false), []healthLogLine{ordersUp}},
			{both(true, false), nil},
			{both(true, true), []healthLogLine{billingUp}},
			{both(true, true), nil},
		}},
		{"unhealthy in the first answer", []poll{
			{both(true, false), []healthLogLine{billingDown}},
			{both(true, false), nil},
			{both(true, true), []healthLogLine{billingUp}},
		}},
		{"both routes at once", []poll{
			{both(false, false), []healthLogLine{ordersDown, billingDown}},
			{both(true, true), []healthLogLine{ordersUp, billingUp}},
		}},
		{"polling fails and works again", []poll{
			{both(true, true), nil},
			{broken, []healthLogLine{failing}},
			{broken, nil},
			{broken, nil},
			{both(true, true), []healthLogLine{working}},
			{both(true, true), nil},
			{broken, []healthLogLine{failing}},
			{both(true, true), []healthLogLine{working}},
		}},
		{"polling fails from the start", []poll{
			{broken, []healthLogLine{failing}},
			{broken, nil},
			{both(true, true), []healthLogLine{working}},
		}},
		{"health unchanged across an outage", []poll{
			{both(false, true), []healthLogLine{ordersDown}},
			{broken, []healthLogLine{failing}},
			{broken, nil}, {broken, nil}, {broken, nil},
			{both(false, true), []healthLogLine{working}},
		}},
		{"health changed during an outage", []poll{
			{both(false, true), []healthLogLine{ordersDown}},
			{broken, []healthLogLine{failing}},
			{both(true, true), []healthLogLine{working, ordersUp}},
		}},
		{"answers without targets from the start", []poll{
			{`{"status":"ok"}`, []healthLogLine{failing}},
			{`{"targets":[]}`, nil},
			{both(true, false), []healthLogLine{working, billingDown}},
			{`{}`, []healthLogLine{failing}},
			{both(true, false), []healthLogLine{working}},
		}},
		{"route without a target", []poll{
			{healthBody("orders", true, "other", false), []healthLogLine{billingDown}},
			{healthBody("orders", true, "other", false), nil},
			{broken, []healthLogLine{failing}},
			{healthBody("orders", true, "other", true), []healthLogLine{working}},
			{healthBody("orders", false), []healthLogLine{ordersDown}},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureDefaultLog(t)
			checker := newHealthChecker(t)
			p, c := newClockedPoller(t, checker.srv.URL, "orders", "billing")
			var want []healthLogLine
			for i, step := range tt.polls {
				checker.answer(step.body)
				c.advance(time.Minute)
				p.poll(t.Context())
				want = append(want, step.want...)
				t.Logf("after poll %d", i+1)
				checkHealthLog(t, buf, want...)
			}
			for line := range strings.Lines(buf.String()) {
				if strings.Contains(line, "orders") && strings.Contains(line, "billing") {
					t.Fatalf("one line names two routes: %s", line)
				}
			}
		})
	}
}

func TestHealthRunEndsWhenCanceled(t *testing.T) {
	t.Run("in the middle of a poll", func(t *testing.T) {
		buf := captureDefaultLog(t)
		checker := newHealthChecker(t)
		arrived, _ := checker.hang(t)
		p := mustHealthPoller(t, healthConfig(checker.srv.URL, time.Minute, "orders"))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := goRun(ctx, p)
		select {
		case <-arrived:
		case <-time.After(5 * time.Second):
			t.Fatal("the poll never reached the checker")
		}
		cancel()
		waitClosed(t, done, "Run to end after the cancel")
		waitUntil(t, "the connection to the checker to close", func() bool { return checker.openConns() == 0 })
		checkHealthLog(t, buf)
		checkUnhealthy(t, p, "orders", false)
	})

	t.Run("between two polls", func(t *testing.T) {
		buf := captureDefaultLog(t)
		checker := newHealthChecker(t)
		checker.answer(healthBody("orders", false))
		p := mustHealthPoller(t, healthConfig(checker.srv.URL, time.Minute, "orders"))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := goRun(ctx, p)
		waitUntil(t, "the first answer", func() bool { return p.Unhealthy("orders") })
		cancel()
		waitClosed(t, done, "Run to end after the cancel")
		waitUntil(t, "the connection to the checker to close", func() bool { return checker.openConns() == 0 })
		checkHealthLog(t, buf, healthLogLine{"WARN", "orders"})
		if got := checker.requests(); len(got) != 1 {
			t.Fatalf("checker got %v, want one request", got)
		}
	})

	t.Run("while the body is still arriving", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			buf := captureDefaultLog(t)
			p := mustHealthPoller(t, healthConfig("http://checker", time.Minute, "orders"))
			transport := useHealthTransport(p, func(int) healthStep { return healthHangInBody })
			ctx, cancel := context.WithCancel(t.Context())
			done := goRun(ctx, p)
			time.Sleep(time.Second)
			synctest.Wait()
			canceledAt := time.Now()
			cancel()
			<-done
			if waited := time.Since(canceledAt); waited != 0 {
				t.Fatalf("Run ended %v after the cancel, want at once", waited)
			}
			if got := transport.callTimes(); len(got) != 1 {
				t.Fatalf("polls at %v, want one", got)
			}
			checkHealthLog(t, buf)
		})
	})

	t.Run("while polling fails", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			buf := captureDefaultLog(t)
			p := mustHealthPoller(t, healthConfig("http://checker", time.Minute, "orders"))
			useHealthTransport(p, func(call int) healthStep {
				if call == 0 {
					return stepRefused
				}
				return healthHang
			})
			ctx, cancel := context.WithCancel(t.Context())
			done := goRun(ctx, p)
			time.Sleep(90 * time.Second)
			cancel()
			<-done
			checkHealthLog(t, buf, healthLogLine{level: "WARN"})
		})
	})
}

func TestHealthPollerRejectsANegativeInterval(t *testing.T) {
	for _, checkerURL := range []string{"http://checker:9091", ""} {
		for _, interval := range []time.Duration{-time.Nanosecond, -time.Hour} {
			p, err := newHealthPoller(healthConfig(checkerURL, interval, "orders"))
			if err == nil || p != nil {
				t.Fatalf("checker_url %q, interval %v: got (%v, %v), want an error", checkerURL, interval, p, err)
			}
			if !strings.Contains(err.Error(), "health_poll_interval") {
				t.Fatalf("error %q does not name health_poll_interval", err)
			}
		}
	}
}

func TestHealthPollerWithoutACheckerURLNeverPolls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		buf := captureDefaultLog(t)
		p := mustHealthPoller(t, healthConfig("", 0, "orders"))
		transport := useHealthTransport(p, func(int) healthStep { return healthReply(healthBody("orders", false)) })
		start := time.Now()
		p.Run(t.Context())
		if waited := time.Since(start); waited != 0 {
			t.Fatalf("Run returned after %v, want at once", waited)
		}
		time.Sleep(time.Minute)
		if got := transport.callTimes(); len(got) != 0 {
			t.Fatalf("polls at %v, want none", got)
		}
		checkUnhealthy(t, p, "orders", false)
		checkHealthLog(t, buf)
	})
}

func TestHealthPollerJoinsTheCheckerURLWithHealth(t *testing.T) {
	for _, tt := range []struct{ suffix, want string }{
		{"", "GET /health"},
		{"/", "GET /health"},
		{"/base", "GET /base/health"},
		{"/base/", "GET /base/health"},
		{"/a/b", "GET /a/b/health"},
	} {
		t.Run("suffix "+tt.suffix, func(t *testing.T) {
			captureDefaultLog(t)
			checker := newHealthChecker(t)
			checker.answer(healthBody("orders", false))
			p, _ := newClockedPoller(t, checker.srv.URL+tt.suffix, "orders")
			if got := checker.requests(); len(got) != 0 {
				t.Fatalf("the constructor sent %v, want no request", got)
			}
			p.poll(t.Context())
			if got := checker.requests(); !slices.Equal(got, []string{tt.want}) {
				t.Fatalf("checker got %v, want %q", got, tt.want)
			}
			checkUnhealthy(t, p, "orders", true)
		})
	}
}

func TestHealthPollFailureIsLoggedWithItsCause(t *testing.T) {
	buf := captureDefaultLog(t)
	cause := errors.New("checker is on fire")
	p, _ := newClockedPoller(t, "http://checker", "orders")
	useHealthTransport(p, func(int) healthStep {
		return func(*http.Request) (*http.Response, error) { return nil, cause }
	})
	p.poll(t.Context())
	checkHealthLog(t, buf, healthLogLine{level: "WARN"})
	if !strings.Contains(buf.String(), cause.Error()) {
		t.Fatalf("log %q does not carry the cause", buf.String())
	}
}

func TestHealthPollClosesTheAnswerBody(t *testing.T) {
	captureDefaultLog(t)
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError} {
		for _, body := range []string{healthBody("orders", true), "broken"} {
			p, _ := newClockedPoller(t, "http://checker", "orders")
			answer := &closeRecorder{Reader: strings.NewReader(body)}
			useHealthTransport(p, func(int) healthStep {
				return func(r *http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: status, Header: http.Header{}, Body: answer, Request: r}, nil
				}
			})
			p.poll(t.Context())
			if answer.closed.Load() == 0 {
				t.Fatalf("status %d, body %q: the body was not closed", status, body)
			}
		}
	}
}

func TestHealthAnswerThatLacksARouteStillCounts(t *testing.T) {
	buf := captureDefaultLog(t)
	checker := newHealthChecker(t)
	p, c := newClockedPoller(t, checker.srv.URL, "orders", "billing")
	checker.answer(healthBody("orders", false, "billing", false))
	p.poll(t.Context())
	checkUnhealthy(t, p, "orders", true)
	checkUnhealthy(t, p, "billing", true)

	c.advance(time.Minute)
	checker.answer(healthBody("billing", false))
	p.poll(t.Context())
	checkUnhealthy(t, p, "orders", false)
	checkUnhealthy(t, p, "billing", true)
	c.advance(3*time.Minute - time.Nanosecond)
	checkUnhealthy(t, p, "billing", true)
	c.advance(time.Nanosecond)
	checkUnhealthy(t, p, "billing", false)
	checkHealthLog(t, buf, healthLogLine{"WARN", "orders"}, healthLogLine{"WARN", "billing"}, healthLogLine{"WARN", "orders"})
}

func TestHealthPollerRefusesACheckerURLThatIsNotAbsoluteHTTP(t *testing.T) {
	for _, tt := range []struct{ name, checkerURL string }{
		{"host and port without a scheme", "checker:9091"},
		{"IP and port without a scheme", "127.0.0.1:9091"},
		{"host without a scheme", "checker"},
		{"scheme left out before the slashes", "//checker:9091"},
		{"ftp scheme", "ftp://checker:9091"},
		{"unix scheme", "unix:///var/run/checker.sock"},
		{"misspelled scheme", "htp://checker:9091"},
		{"scheme that only starts with http", "httpx://checker:9091"},
		{"no host", "http://"},
		{"no host before a path", "http:///health"},
		{"port without a host", "http://:9091"},
		{"user without a host", "https://user@"},
		{"scheme without slashes", "http:checker:9091"},
		{"absolute path", "/health"},
		{"relative path", "checker/health"},
		{"only a space", " "},
		{"port that is not a number", "http://checker:port"},
		{"bad escape", "http://checker/%zz"},
		{"control character", "http://checker:9091\n"},
		{"unclosed IPv6 host", "http://[::1:9091"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := newHealthPoller(healthConfig(tt.checkerURL, 0, "orders"))
			if err == nil || p != nil {
				t.Fatalf("checker_url %q: got (%v, %v), want an error", tt.checkerURL, p, err)
			}
			if !strings.Contains(err.Error(), "checker_url") {
				t.Fatalf("error %q does not name checker_url", err)
			}
		})
	}
}

func TestHealthPollerAcceptsAnAbsoluteHTTPCheckerURL(t *testing.T) {
	for _, tt := range []struct{ checkerURL, want string }{
		{"http://checker", "http://checker/health"},
		{"https://checker", "https://checker/health"},
		{"http://checker:9091", "http://checker:9091/health"},
		{"https://checker:9091/", "https://checker:9091/health"},
		{"http://checker:9091/base", "http://checker:9091/base/health"},
		{"https://checker/base/", "https://checker/base/health"},
		{"http://127.0.0.1:9091", "http://127.0.0.1:9091/health"},
		{"http://[::1]:9091", "http://[::1]:9091/health"},
		{"https://[2001:db8::1]/base/", "https://[2001:db8::1]/base/health"},
	} {
		t.Run(tt.checkerURL, func(t *testing.T) {
			captureDefaultLog(t)
			p, _ := newClockedPoller(t, tt.checkerURL, "orders")
			var asked []string
			useHealthTransport(p, func(int) healthStep {
				return func(r *http.Request) (*http.Response, error) {
					asked = append(asked, r.URL.String())
					return healthReply(healthBody("orders", false))(r)
				}
			})
			p.poll(t.Context())
			if !slices.Equal(asked, []string{tt.want}) {
				t.Fatalf("polled %v, want %q", asked, tt.want)
			}
			checkUnhealthy(t, p, "orders", true)
		})
	}
}

func TestHealthPollerStartsWhileTheCheckerIsDown(t *testing.T) {
	buf := captureDefaultLog(t)
	p, err := newHealthPoller(healthConfig(deadUpstreamURL(t), time.Minute, "orders"))
	if err != nil {
		t.Fatalf("newHealthPoller() error = %v, want none for a checker that is only down", err)
	}
	p.poll(t.Context())
	checkUnhealthy(t, p, "orders", false)
	checkHealthLog(t, buf, healthLogLine{level: "WARN"})
}

type trackedConns struct {
	mu           sync.Mutex
	opened, peak int
	open         int
	lifetimes    []time.Duration
}

type trackedConn struct {
	net.Conn
	closeOnce func()
}

func (c trackedConn) Close() error {
	c.closeOnce()
	return c.Conn.Close()
}

func (tc *trackedConns) track(conn net.Conn) net.Conn {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	start := time.Now()
	tc.opened++
	tc.open++
	tc.peak = max(tc.peak, tc.open)
	return trackedConn{Conn: conn, closeOnce: sync.OnceFunc(func() {
		tc.mu.Lock()
		defer tc.mu.Unlock()
		tc.open--
		tc.lifetimes = append(tc.lifetimes, time.Since(start))
	})}
}

func (tc *trackedConns) counts() (opened, open, peak int) {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	return tc.opened, tc.open, tc.peak
}

func healthHTTPTransport(t *testing.T, p *healthPoller) *http.Transport {
	t.Helper()
	transport, ok := p.client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("the poller's transport is %T, want *http.Transport", p.client.Transport)
	}
	return transport
}

func TestHealthStuckTLSHandshakesDoNotPileUp(t *testing.T) {
	for _, tt := range []struct {
		name            string
		setting, period time.Duration
	}{
		{"set to 5s", 5 * time.Second, 5 * time.Second},
		{"left out means 2s", 0, 2 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				captureDefaultLog(t)
				p := mustHealthPoller(t, healthConfig("https://checker", tt.setting, "orders"))
				conns := &trackedConns{}
				transport := healthHTTPTransport(t, p)
				transport.Proxy = nil
				transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
					ours, theirs := net.Pipe()
					go io.Copy(io.Discard, theirs)
					return conns.track(ours), nil
				}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				done := goRun(ctx, p)

				time.Sleep(100*tt.period + tt.period/2)
				opened, _, peak := conns.counts()
				if opened < 50 || peak > 2 {
					t.Fatalf("%d connections opened and at most %d open at once, want at least 50 and at most 2", opened, peak)
				}
				cancel()
				<-done
				time.Sleep(tt.period)
				synctest.Wait()
				opened, open, _ := conns.counts()
				if open != 0 {
					t.Fatalf("%d of %d connections still open one interval after Run returned", open, opened)
				}
				for _, lifetime := range conns.lifetimes {
					if lifetime > tt.period {
						t.Fatalf("a stuck handshake lasted %v, want at most %v", lifetime, tt.period)
					}
				}
			})
		})
	}
}

func TestHealthStuckTLSHandshakesEndOverRealSockets(t *testing.T) {
	captureDefaultLog(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	conns := &trackedConns{}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			tracked := conns.track(conn)
			go func() {
				defer tracked.Close()
				io.Copy(io.Discard, tracked)
			}()
		}
	}()

	p := mustHealthPoller(t, healthConfig("https://"+listener.Addr().String(), 20*time.Millisecond, "orders"))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := goRun(ctx, p)
	waitUntil(t, "20 connections to the checker", func() bool {
		opened, _, _ := conns.counts()
		return opened >= 20
	})
	cancel()
	waitClosed(t, done, "Run to end after the cancel")
	waitUntil(t, "every connection to close", func() bool {
		_, open, _ := conns.counts()
		return open == 0
	})
}

func TestHealthConnectionThatArrivesAfterRunEndedIsClosed(t *testing.T) {
	captureDefaultLog(t)
	checker := newHealthChecker(t)
	checker.answer(healthBody("orders", false))
	p := mustHealthPoller(t, healthConfig(checker.srv.URL, time.Minute, "orders"))
	conns := &trackedConns{}
	dialing, release := make(chan struct{}), make(chan struct{})
	transport := healthHTTPTransport(t, p)
	dial := transport.DialContext
	transport.DialContext = func(_ context.Context, network, addr string) (net.Conn, error) {
		close(dialing)
		<-release
		conn, err := dial(context.Background(), network, addr)
		if err != nil {
			return nil, err
		}
		return conns.track(conn), nil
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := goRun(ctx, p)
	waitClosed(t, dialing, "the poll to dial")
	cancel()
	waitClosed(t, done, "Run to end while the dial is stuck")
	close(release)
	waitUntil(t, "the late connection to open and close", func() bool {
		opened, open, _ := conns.counts()
		return opened == 1 && open == 0
	})
}

const healthDialChild = "GCT_TEST_HEALTH_DIAL_CHILD"

func TestHealthDialTimesOutAfterOneInterval(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHealthDialHelperProcess$", "-test.v", "-test.timeout=60s")
	cmd.Env = append(os.Environ(), healthDialChild+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child process: %v\n%s", err, out)
	}
	for _, name := range []string{"set_to_300ms", "left_out_means_2s"} {
		if !strings.Contains(string(out), "--- PASS: TestHealthDialHelperProcess/"+name+" ") {
			t.Fatalf("the child process did not run the case %s:\n%s", name, out)
		}
	}
}

func TestHealthDialHelperProcess(t *testing.T) {
	if os.Getenv(healthDialChild) == "" {
		t.Skip("runs only as a child of TestHealthDialTimesOutAfterOneInterval, because it replaces net.DefaultResolver")
	}
	for _, tt := range []struct {
		name            string
		setting         time.Duration
		atLeast, atMost time.Duration
	}{
		{"set to 300ms", 300 * time.Millisecond, 300 * time.Millisecond, 1900 * time.Millisecond},
		{"left out means 2s", 0, 2 * time.Second, 4 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var lookups atomic.Int64
			net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
				lookups.Add(1)
				<-ctx.Done()
				return nil, ctx.Err()
			}}
			p := mustHealthPoller(t, healthConfig("http://checker.invalid.", tt.setting, "orders"))
			start := time.Now()
			conn, err := healthHTTPTransport(t, p).DialContext(context.Background(), "tcp", "checker.invalid.:80")
			took := time.Since(start)
			if err == nil {
				conn.Close()
				t.Fatal("the dial succeeded although the name lookup was stuck")
			}
			if lookups.Load() == 0 {
				t.Fatalf("the dial failed before the stuck lookup: %v", err)
			}
			if took < tt.atLeast || took > tt.atMost {
				t.Fatalf("the stuck dial took %v, want between %v and %v", took, tt.atLeast, tt.atMost)
			}
		})
	}
}

func TestHealthPollsAnHTTP2CheckerOverHTTP1(t *testing.T) {
	captureDefaultLog(t)
	var proto atomic.Int64
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proto.Store(int64(r.ProtoMajor))
		io.WriteString(w, healthBody("orders", false))
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)
	p, _ := newClockedPoller(t, srv.URL, "orders")
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	healthHTTPTransport(t, p).TLSClientConfig = &tls.Config{RootCAs: roots}

	p.poll(t.Context())
	checkUnhealthy(t, p, "orders", true)
	if got := proto.Load(); got != 1 {
		t.Fatalf("the checker was polled over HTTP/%d, want HTTP/1.1", got)
	}
}

const healthProxyChild = "GCT_TEST_HEALTH_PROXY_CHILD"

func TestHealthProxyHelperProcess(t *testing.T) {
	if os.Getenv(healthProxyChild) == "" {
		t.Skip("runs only as a child of TestHealthPollsThroughTheProxyFromTheEnvironment")
	}
	for _, checkerURL := range []string{"http://checker.invalid:9091", "https://checker.invalid:9443"} {
		p, _ := newClockedPoller(t, checkerURL, "orders")
		p.poll(t.Context())
		checkUnhealthy(t, p, "orders", strings.HasPrefix(checkerURL, "http:"))
	}
}

func TestHealthPollsThroughTheProxyFromTheEnvironment(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.Method+" "+r.RequestURI)
		mu.Unlock()
		if r.Method == http.MethodConnect {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		io.WriteString(w, healthBody("orders", false))
	}))
	t.Cleanup(proxy.Close)

	cmd := exec.Command(os.Args[0], "-test.run=^TestHealthProxyHelperProcess$", "-test.timeout=60s")
	cmd.Env = append(os.Environ(), healthProxyChild+"=1", "HTTP_PROXY="+proxy.URL, "HTTPS_PROXY="+proxy.URL, "NO_PROXY=", "no_proxy=", "REQUEST_METHOD=")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child process: %v\n%s", err, out)
	}
	mu.Lock()
	defer mu.Unlock()
	if want := []string{"GET http://checker.invalid:9091/health", "CONNECT checker.invalid:9443"}; !slices.Equal(asked, want) {
		t.Fatalf("the proxy got %q, want %q", asked, want)
	}
}

func TestHealthLogsAReturningTargetsHealthAgain(t *testing.T) {
	const (
		up      = "INFO route is healthy orders"
		down    = "WARN route is unhealthy orders"
		missing = "WARN checker reports no health for route orders"
		failing = healthPollFailing
		working = healthPollWorking
	)
	healthy := healthBody("orders", true, "billing", true)
	unhealthy := healthBody("orders", false, "billing", true)
	gone := healthBody("billing", true)
	null := healthBody("orders", nil, "billing", true)
	bare := `{"targets":[{"name":"orders"},{"name":"billing","health":"healthy"}]}`
	const broken = "broken"

	type poll struct {
		body          string
		wantUnhealthy bool
		want          []string
	}
	for _, tt := range []struct {
		name  string
		polls []poll
	}{
		{"unhealthy before and after", []poll{
			{unhealthy, true, []string{down}}, {gone, false, []string{missing}}, {gone, false, nil},
			{unhealthy, true, []string{down}}, {unhealthy, true, nil}, {unhealthy, true, nil},
		}},
		{"healthy before and after", []poll{
			{healthy, false, nil}, {gone, false, []string{missing}}, {gone, false, nil},
			{healthy, false, []string{up}}, {healthy, false, nil}, {healthy, false, nil},
		}},
		{"unhealthy before, healthy after", []poll{
			{unhealthy, true, []string{down}}, {gone, false, []string{missing}},
			{healthy, false, []string{up}}, {healthy, false, nil}, {unhealthy, true, []string{down}},
		}},
		{"healthy before, unhealthy after", []poll{
			{healthy, false, nil}, {gone, false, []string{missing}},
			{unhealthy, true, []string{down}}, {unhealthy, true, nil}, {healthy, false, []string{up}},
		}},
		{"missing from the first answer, then healthy", []poll{
			{gone, false, []string{missing}}, {gone, false, nil}, {healthy, false, []string{up}}, {healthy, false, nil},
		}},
		{"missing from the first answer, then unhealthy", []poll{
			{gone, false, []string{missing}}, {unhealthy, true, []string{down}}, {unhealthy, true, nil},
		}},
		{"missing twice", []poll{
			{unhealthy, true, []string{down}},
			{gone, false, []string{missing}}, {unhealthy, true, []string{down}}, {unhealthy, true, nil},
			{gone, false, []string{missing}}, {gone, false, nil}, {unhealthy, true, []string{down}}, {unhealthy, true, nil},
		}},
		{"failed polls before and during the missing period", []poll{
			{unhealthy, true, []string{down}}, {broken, true, []string{failing}},
			{gone, false, []string{working, missing}}, {broken, false, []string{failing}}, {broken, false, nil},
			{gone, false, []string{working}}, {broken, false, []string{failing}},
			{unhealthy, true, []string{working, down}}, {unhealthy, true, nil},
		}},
		{"a failed poll alone does not count as missing", []poll{
			{unhealthy, true, []string{down}}, {broken, true, []string{failing}}, {unhealthy, true, []string{working}},
		}},
		{"null health", []poll{
			{null, false, []string{missing}}, {null, false, nil}, {unhealthy, true, []string{down}},
			{null, false, []string{missing}}, {unhealthy, true, []string{down}}, {unhealthy, true, nil},
		}},
		{"no health field", []poll{
			{bare, false, []string{missing}}, {null, false, nil}, {gone, false, nil}, {healthy, false, []string{up}},
			{bare, false, []string{missing}}, {healthy, false, []string{up}}, {healthy, false, nil},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureDefaultLog(t)
			checker := newHealthChecker(t)
			p, c := newClockedPoller(t, checker.srv.URL, "orders", "billing")
			var want []string
			for i, step := range tt.polls {
				checker.answer(step.body)
				c.advance(time.Minute)
				p.poll(t.Context())
				checkUnhealthy(t, p, "orders", step.wantUnhealthy)
				checkUnhealthy(t, p, "billing", false)
				want = append(want, step.want...)

				if got := healthLogTexts(t, buf); !slices.Equal(got, want) {
					t.Fatalf("log after poll %d:\n%q\nwant:\n%q", i+1, got, want)
				}
			}
		})
	}
}

func TestHealthPollIntervalOfZeroSecondsInYAMLMeansTwoSeconds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gate.yml")
	if err := os.WriteFile(path, []byte("checker_url: http://checker:9091\nhealth_poll_interval: 0s\nroutes:\n  - name: orders\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadYAML[config.GateConfig](path)
	if err != nil {
		t.Fatalf("LoadYAML() error = %v", err)
	}
	synctest.Test(t, func(t *testing.T) {
		captureDefaultLog(t)
		p := mustHealthPoller(t, *cfg)
		transport := useHealthTransport(p, func(int) healthStep { return healthReply(healthBody("orders", false)) })
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := goRun(ctx, p)
		time.Sleep(5 * time.Second)
		synctest.Wait()
		if got, want := transport.callTimes(), []time.Duration{0, 2 * time.Second, 4 * time.Second}; !slices.Equal(got, want) {
			t.Fatalf("polls at %v, want %v", got, want)
		}
		cancel()
		<-done
	})
}

func newTLSChecker(t *testing.T, http2 bool, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(handler)
	srv.EnableHTTP2 = http2
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

func trackDials(t *testing.T, p *healthPoller, srv *httptest.Server, conns *trackedConns) {
	t.Helper()
	transport := healthHTTPTransport(t, p)
	if srv.TLS != nil {
		roots := x509.NewCertPool()
		roots.AddCert(srv.Certificate())
		transport.TLSClientConfig = &tls.Config{RootCAs: roots}
	}
	dial := transport.DialContext
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return conns.track(conn), nil
	}
}

type headersSeenTransport struct {
	http.RoundTripper
	seen chan struct{}
}

func (h headersSeenTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := h.RoundTripper.RoundTrip(r)
	if err == nil {
		h.seen <- struct{}{}
	}
	return res, err
}

func (h headersSeenTransport) CloseIdleConnections() {
	h.RoundTripper.(*http.Transport).CloseIdleConnections()
}

func TestHealthCanceledPollLeavesNothingRunning(t *testing.T) {
	const cancels = 25
	for _, tt := range []struct {
		name          string
		http2, inBody bool
	}{
		{"HTTP/1.1 before the headers", false, false},
		{"HTTP/1.1 while the body arrives", false, true},
		{"HTTP/2 offered, before the headers", true, false},
		{"HTTP/2 offered, while the body arrives", true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureDefaultLog(t)
			waiting := make(chan struct{}, cancels)
			var wrongProto atomic.Int64
			srv := newTLSChecker(t, tt.http2, func(w http.ResponseWriter, r *http.Request) {
				if r.ProtoMajor != 1 {
					wrongProto.Add(1)
				}
				if tt.inBody {
					io.WriteString(w, `{"targets":[`)
					w.(http.Flusher).Flush()
				} else {
					waiting <- struct{}{}
				}
				<-r.Context().Done()
			})
			conns := &trackedConns{}
			before := runtime.NumGoroutine()
			for range cancels {
				p := mustHealthPoller(t, healthConfig(srv.URL, time.Minute, "orders"))
				trackDials(t, p, srv, conns)
				if tt.inBody {
					p.client.Transport = headersSeenTransport{p.client.Transport, waiting}
				}
				ctx, cancel := context.WithCancel(t.Context())
				done := goRun(ctx, p)
				waitSignal(t, waiting, "the poll to wait for the checker")
				cancel()
				waitClosed(t, done, "Run to end after the cancel")
			}

			deadline := time.Now().Add(5 * time.Second)
			for {
				opened, open, _ := conns.counts()
				goroutines := runtime.NumGoroutine()
				if open == 0 && goroutines <= before {
					if opened != cancels {
						t.Fatalf("%d connections opened, want %d", opened, cancels)
					}
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("after %d cancels %d of %d connections are open and %d goroutines run, want none and at most %d", cancels, open, opened, goroutines, before)
				}
				time.Sleep(time.Millisecond)
			}
			if n := wrongProto.Load(); n != 0 {
				t.Fatalf("%d polls did not use HTTP/1.1", n)
			}
			checkHealthLog(t, buf)
		})
	}
}

func waitSignal(t *testing.T, signal <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting: %s", what)
	}
}

func TestHealthRunLeavesNoStuckDialBehind(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		buf := captureDefaultLog(t)
		p := mustHealthPoller(t, healthConfig("http://checker", time.Minute, "orders"))
		transport := healthHTTPTransport(t, p)
		transport.Proxy = nil
		var dialing atomic.Int64
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			dialing.Add(1)
			defer dialing.Add(-1)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Minute):
				return nil, errors.New("dial timed out")
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := goRun(ctx, p)
		time.Sleep(time.Second)
		synctest.Wait()
		if got := dialing.Load(); got != 1 {
			t.Fatalf("%d dials running, want 1", got)
		}
		cancel()
		<-done
		synctest.Wait()
		if got := dialing.Load(); got != 0 {
			t.Fatalf("%d dials still running when Run has returned, want none", got)
		}
		checkHealthLog(t, buf)
	})
}

func TestHealthEachPollOpensAndClosesItsOwnConnection(t *testing.T) {
	const polls = 50
	answer := func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, healthBody("orders", false)) }
	for _, tt := range []struct {
		name  string
		start func(t *testing.T) *httptest.Server
	}{
		{"http", func(t *testing.T) *httptest.Server {
			srv := httptest.NewServer(http.HandlerFunc(answer))
			t.Cleanup(srv.Close)
			return srv
		}},
		{"https with HTTP/1.1", func(t *testing.T) *httptest.Server { return newTLSChecker(t, false, answer) }},
		{"https with HTTP/2 offered", func(t *testing.T) *httptest.Server { return newTLSChecker(t, true, answer) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			captureDefaultLog(t)
			srv := tt.start(t)
			p, _ := newClockedPoller(t, srv.URL, "orders")
			conns := &trackedConns{}
			trackDials(t, p, srv, conns)
			for i := range polls {
				p.latest.Store(nil)
				p.poll(t.Context())
				checkUnhealthy(t, p, "orders", true)
				waitUntil(t, fmt.Sprintf("the connection of poll %d to close", i+1), func() bool {
					_, open, _ := conns.counts()
					return open == 0
				})
			}
			if opened, _, peak := conns.counts(); opened != polls || peak != 1 {
				t.Fatalf("%d polls opened %d connections, at most %d at once, want one each and one at once", polls, opened, peak)
			}
		})
	}
}

type silencedConn struct {
	net.Conn
	silent *atomic.Bool
}

func (c silencedConn) Write(b []byte) (int, error) {
	if c.silent.Load() {
		return len(b), nil
	}
	return c.Conn.Write(b)
}

func TestHealthSilentConnectionFailsAtMostItsOwnPoll(t *testing.T) {
	for _, tt := range []struct {
		name              string
		http2, duringPoll bool
	}{
		{"HTTP/1.1 after a good poll", false, false},
		{"HTTP/1.1 during a poll", false, true},
		{"HTTP/2 offered, after a good poll", true, false},
		{"HTTP/2 offered, during a poll", true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			captureDefaultLog(t)
			var silent atomic.Bool
			var requests atomic.Int64
			srv := newTLSChecker(t, tt.http2, func(w http.ResponseWriter, r *http.Request) {
				if requests.Add(1) == 1 && tt.duringPoll {
					silent.Store(true)
					<-r.Context().Done()
					return
				}
				io.WriteString(w, healthBody("orders", false))
			})
			p := mustHealthPoller(t, healthConfig(srv.URL, 500*time.Millisecond, "orders"))
			conns := &trackedConns{}
			trackDials(t, p, srv, conns)
			transport := healthHTTPTransport(t, p)
			dial := transport.DialContext
			first := true
			transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				conn, err := dial(ctx, network, addr)
				if err != nil || !first {
					return conn, err
				}
				first = false
				return silencedConn{conn, &silent}, nil
			}

			p.poll(t.Context())
			if worked := p.latest.Load() != nil; worked == tt.duringPoll {
				t.Fatalf("the first poll worked: %t, want %t", worked, !tt.duringPoll)
			}
			silent.Store(true)
			p.latest.Store(nil)
			p.poll(t.Context())
			checkUnhealthy(t, p, "orders", true)
			waitUntil(t, "both connections to close", func() bool {
				opened, open, _ := conns.counts()
				return opened == 2 && open == 0
			})
		})
	}
}

const (
	healthPollFailing = "WARN polling the checker failed"
	healthPollWorking = "INFO polling the checker works again"
)

func healthLogTexts(t *testing.T, buf *syncBuffer) []string {
	t.Helper()
	var texts []string
	for line := range strings.Lines(buf.String()) {
		var entry struct{ Level, Msg, Route string }
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line %q is not JSON: %v", line, err)
		}
		texts = append(texts, strings.TrimSpace(entry.Level+" "+entry.Msg+" "+entry.Route))
	}
	return texts
}

func TestHealthUnknownIsForwarded(t *testing.T) {
	captureDefaultLog(t)
	checker := newHealthChecker(t)
	p, c := newClockedPoller(t, checker.srv.URL, "orders", "billing")
	for i, step := range []struct {
		body string
		want bool
	}{
		{healthBody("orders", "unknown", "billing", "unhealthy"), false},
		{healthBody("orders", "unhealthy", "billing", "unhealthy"), true},
		{healthBody("orders", "unknown", "billing", "unhealthy"), false},
		{"broken", false},
		{healthBody("orders", "unknown", "billing", "unhealthy"), false},
		{healthBody("orders", "unhealthy", "billing", "unhealthy"), true},
		{healthBody("orders", "healthy", "billing", "unhealthy"), false},
		{healthBody("orders", "unknown", "billing", "unhealthy"), false},
	} {
		checker.answer(step.body)
		c.advance(time.Second)
		p.poll(t.Context())
		t.Logf("after poll %d", i+1)
		checkUnhealthy(t, p, "orders", step.want)
		checkUnhealthy(t, p, "billing", true)
	}
}

func TestHealthOddValueCountsAsAMissingTarget(t *testing.T) {
	odd := map[string]string{
		"absent":                  `{"name":"orders"}`,
		"old healthy false":       `{"name":"orders","healthy":false}`,
		"old healthy true":        `{"name":"orders","healthy":true}`,
		"null":                    `{"name":"orders","health":null}`,
		"false":                   `{"name":"orders","health":false}`,
		"true":                    `{"name":"orders","health":true}`,
		"zero":                    `{"name":"orders","health":0}`,
		"a number":                `{"name":"orders","health":1.5}`,
		"a list":                  `{"name":"orders","health":["unhealthy"]}`,
		"an object":               `{"name":"orders","health":{"state":"unhealthy"}}`,
		"an empty string":         `{"name":"orders","health":""}`,
		"another word":            `{"name":"orders","health":"down"}`,
		"unhealthy in upper case": `{"name":"orders","health":"UNHEALTHY"}`,
		"unhealthy with a space":  `{"name":"orders","health":"unhealthy "}`,
		"healthy capitalized":     `{"name":"orders","health":"Healthy"}`,
	}
	const (
		down        = "WARN route is unhealthy orders"
		missing     = "WARN checker reports no health for route orders"
		billingDown = "WARN route is unhealthy billing"
	)
	for name, target := range odd {
		for _, position := range []string{"before", "after"} {
			t.Run(name+" "+position+" a valid target", func(t *testing.T) {
				buf := captureDefaultLog(t)
				checker := newHealthChecker(t)
				p, c := newClockedPoller(t, checker.srv.URL, "orders", "billing")
				billing := `{"name":"billing","health":"unhealthy"}`
				body := `{"targets":[` + target + `,` + billing + `]}`
				if position == "after" {
					body = `{"targets":[` + billing + `,` + target + `]}`
				}
				checkLog := func(want ...string) {
					t.Helper()
					if got := healthLogTexts(t, buf); !slices.Equal(got, want) {
						t.Fatalf("log:\n%q\nwant:\n%q", got, want)
					}
				}

				checker.answer(body)
				p.poll(t.Context())
				checkUnhealthy(t, p, "orders", false)
				checkUnhealthy(t, p, "billing", true)
				checkLog(missing, billingDown)

				checker.answer(healthBody("orders", "unhealthy", "billing", "unhealthy"))
				p.poll(t.Context())
				checkUnhealthy(t, p, "orders", true)
				checkLog(missing, billingDown, down)

				c.advance(time.Minute)
				checker.answer(body)
				for range 2 {
					p.poll(t.Context())
					checkUnhealthy(t, p, "orders", false)
					checkUnhealthy(t, p, "billing", true)
					checkLog(missing, billingDown, down, missing)
				}
				c.advance(3*time.Minute - time.Nanosecond)
				checkUnhealthy(t, p, "billing", true)
				c.advance(time.Nanosecond)
				checkUnhealthy(t, p, "billing", false)
			})
		}
	}
}

func wantHealthLine(earlier []string, current string) string {
	lines := map[string]string{
		"missing":   "WARN checker reports no health for route orders",
		"unknown":   "INFO route health is unknown orders",
		"healthy":   "INFO route is healthy orders",
		"unhealthy": "WARN route is unhealthy orders",
	}
	previous := ""
	if len(earlier) > 0 {
		previous = earlier[len(earlier)-1]
	}
	unknownFromTheStart := !slices.ContainsFunc(earlier, func(state string) bool { return state != "unknown" })
	switch {
	case current == previous:
		return ""
	case current == "missing", current == "unhealthy":
		return lines[current]
	case unknownFromTheStart:
		return ""
	}
	return lines[current]
}

func TestHealthLogsEverySequenceOfStates(t *testing.T) {
	states := []string{"missing", "unknown", "healthy", "unhealthy"}
	bodies := map[string]string{"missing": healthBody("billing", "healthy")}
	for _, state := range states[1:] {
		bodies[state] = healthBody("orders", state, "billing", "healthy")
	}
	sequences := [][]string{}
	last := [][]string{{}}
	for range 4 {
		var longer [][]string
		for _, sequence := range last {
			for _, state := range states {
				longer = append(longer, append(slices.Clone(sequence), state))
			}
		}
		sequences = append(sequences, longer...)
		last = longer
	}
	if len(sequences) != 4+16+64+256 {
		t.Fatalf("%d sequences, want 340", len(sequences))
	}

	for _, sequence := range sequences {
		every := 1<<len(sequence) - 1
		for failures := range every + 1 {
			if failures != every && failures&(failures-1) != 0 {
				continue
			}
			buf := captureDefaultLog(t)
			p, _ := newClockedPoller(t, "http://checker", "orders", "billing")
			var body string
			useHealthTransport(p, func(int) healthStep { return healthReply(body) })
			var want []string
			unhealthy := false
			check := func(step int) {
				t.Helper()
				if got := healthLogTexts(t, buf); !slices.Equal(got, want) {
					t.Fatalf("%v with failed polls %04b, answer %d, log:\n%q\nwant:\n%q", sequence, failures, step+1, got, want)
				}
				if got := p.Unhealthy("orders"); got != unhealthy {
					t.Fatalf("%v with failed polls %04b, answer %d: Unhealthy = %t, want %t", sequence, failures, step+1, got, unhealthy)
				}
			}
			for i, state := range sequence {
				if failures&(1<<i) != 0 {
					body = "broken"
					want = append(want, healthPollFailing)
					for range 2 {
						p.poll(t.Context())
						check(i)
					}
					want = append(want, healthPollWorking)
				}
				body = bodies[state]
				p.poll(t.Context())
				unhealthy = state == "unhealthy"
				if line := wantHealthLine(sequence[:i], state); line != "" {
					want = append(want, line)
				}
				check(i)
			}
		}
	}
}

func TestHealthLogsTheExamplesOfTheUnknownState(t *testing.T) {
	const (
		missing = "WARN checker reports no health for route orders"
		unknown = "INFO route health is unknown orders"
		up      = "INFO route is healthy orders"
		down    = "WARN route is unhealthy orders"
	)
	for _, tt := range []struct {
		name   string
		states []string
		want   []string
	}{
		{"checker restart while unhealthy", []string{"unhealthy", "unknown", "unknown", "unhealthy"}, []string{down, unknown, down}},
		{"checker restart while healthy", []string{"healthy", "unknown", "healthy"}, []string{unknown, up}},
		{"recovery across a restart", []string{"unhealthy", "unknown", "healthy"}, []string{down, unknown, up}},
		{"unknown from the start, then healthy", []string{"unknown", "unknown", "healthy"}, nil},
		{"unknown from the start, then unhealthy", []string{"unknown", "unhealthy"}, []string{down}},
		{"returns as unknown, then healthy", []string{"missing", "unknown", "healthy"}, []string{missing, unknown, up}},
		{"unknown at the start, goes missing, returns", []string{"unknown", "missing", "unknown", "healthy"}, []string{missing, unknown, up}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureDefaultLog(t)
			checker := newHealthChecker(t)
			p, _ := newClockedPoller(t, checker.srv.URL, "orders")
			for _, state := range tt.states {
				checker.answer(healthBody("orders", state))
				if state == "missing" {
					checker.answer(healthBody("billing", "healthy"))
				}
				p.poll(t.Context())
			}
			if got := healthLogTexts(t, buf); !slices.Equal(got, tt.want) {
				t.Fatalf("log:\n%q\nwant:\n%q", got, tt.want)
			}
		})
	}
}
