package gate

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/mihavo/gct/internal/config"
)

const (
	gateHealthInterval   = 7 * time.Second
	gateHealthRetryAfter = "7"
)

type healthGate struct {
	key        *ecdsa.PrivateKey
	issuerHits *int
	redis      *miniredis.Miniredis
	checker    *healthChecker
	log        *syncBuffer
	cfg        config.GateConfig
	gate       *Gate
	cancel     context.CancelFunc
}

func newHealthGate(t *testing.T, routes ...config.RoutesConfig) *healthGate {
	t.Helper()
	f := &healthGate{key: newTestKey(t), log: captureDefaultLog(t), checker: newHealthChecker(t), redis: miniredis.RunT(t)}
	f.redis.SetTime(epoch)
	issuer, hits := newJWKSServer(t, map[string]*ecdsa.PublicKey{testKid: &f.key.PublicKey})
	issuer.Config.SetKeepAlivesEnabled(false)
	f.issuerHits = hits
	f.cfg = gateConfigFor(issuer.URL, "")
	f.cfg.Limiter = limiterConfig(100_000, 1, time.Hour)
	f.cfg.JWKSRefreshIntervalMinutes = 60
	f.cfg.CheckerURL = f.checker.srv.URL
	f.cfg.HealthPollInterval = gateHealthInterval
	f.cfg.Routes = routes
	return f
}

func healthUpstream(t *testing.T, status int) *breakerUpstream {
	t.Helper()
	u := newBreakerUpstream(t, status)
	u.srv.Config.SetKeepAlivesEnabled(false)
	return u
}

func healthRoute(name string, u *breakerUpstream) config.RoutesConfig {
	return config.RoutesConfig{Name: name, Prefix: "/" + name, Location: u.srv.URL}
}

func (f *healthGate) start(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	f.cancel = cancel
	g, err := NewGate(ctx, newClient(t, f.redis.Addr()), f.cfg)
	if err != nil {
		t.Fatalf("NewGate() error = %v", err)
	}
	f.gate = g
}

func (f *healthGate) run(t *testing.T, test func(t *testing.T)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		f.start(t)
		synctest.Wait()
		test(t)
	})
}

func (f *healthGate) request(t *testing.T, method, path string, body io.Reader) *http.Request {
	t.Helper()
	r := httptest.NewRequest(method, path, body)
	r.Header.Set("Authorization", "Bearer "+signToken(t, jwt.SigningMethodES256, f.key, testKid, validClaims("billing-service")))
	return r
}

func (f *healthGate) get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	return breakerDo(f.gate.Server.Handler, f.request(t, http.MethodGet, path, nil))
}

func (f *healthGate) report(t *testing.T, pairs ...any) {
	t.Helper()
	f.checker.answer(healthBody(pairs...))
	polls := len(f.checker.requests())
	time.Sleep(f.gate.Config.HealthPollInterval)
	synctest.Wait()
	if got := len(f.checker.requests()); got != polls+1 {
		t.Fatalf("%d polls in one interval, want 1", got-polls)
	}
}

func (f *healthGate) tokens(t *testing.T) string {
	t.Helper()
	return f.redis.HGet(redisKeyPrefix+"192.0.2.1", tokensField)
}

func healthPollersRunning() int {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}
	running := 0
	for goroutine := range strings.SplitSeq(string(buf), "\n\n") {
		if strings.Contains(goroutine, "(*healthPoller)") {
			running++
		}
	}
	return running
}

func checkHealthPollers(t *testing.T, want int) {
	t.Helper()
	if got := healthPollersRunning(); got != want {
		t.Fatalf("%d health pollers running, want %d", got, want)
	}
}

func TestGateRejectsEveryMethodForAnUnhealthyRoute(t *testing.T) {
	u := healthUpstream(t, http.StatusOK)
	f := newHealthGate(t, healthRoute("orders", u))
	f.checker.answer(healthBody("orders", false))
	f.run(t, func(t *testing.T) {
		for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions} {
			for _, path := range []string{"/orders", "/orders/", "/orders/42?expand=items"} {
				checkRejectedByBreaker(t, breakerDo(f.gate.Server.Handler, f.request(t, method, path, nil)), gateHealthRetryAfter)
				checkRejectedByBreaker(t, breakerDo(f.gate.Server.Handler, f.request(t, method, path, strings.NewReader(`{"item":1}`))), gateHealthRetryAfter)
			}
		}
		checkHits(t, u, 0)
		if got := f.checker.requests(); !slices.Equal(got, []string{"GET /health"}) {
			t.Fatalf("checker requests %q, want only the first poll", got)
		}
	})
}

func TestGateChecksHealthAfterAuthTheLimiterAndTheLookup(t *testing.T) {
	u := healthUpstream(t, http.StatusOK)
	f := newHealthGate(t, healthRoute("orders", u), healthRoute("users", u))
	f.cfg.Limiter = limiterConfig(4, 1, time.Hour)
	f.checker.answer(healthBody("orders", false, "users", false, "", false, "unknown", false))
	f.run(t, func(t *testing.T) {
		checkOther := func(what string, rec *httptest.ResponseRecorder, want int) {
			t.Helper()
			if rec.Code != want {
				t.Fatalf("%s: status = %d, want %d", what, rec.Code, want)
			}
			if got := rec.Result().Header.Values("Retry-After"); len(got) != 0 {
				t.Fatalf("%s: Retry-After = %q, want none", what, got)
			}
		}
		checkTokens := func(want string) {
			t.Helper()
			if got := f.tokens(t); got != want {
				t.Fatalf("%q tokens left in the bucket, want %q", got, want)
			}
		}
		noToken := func(path string) *httptest.ResponseRecorder {
			return breakerGet(f.gate.Server.Handler, path)
		}
		badToken := f.request(t, http.MethodGet, "/orders/1", nil)
		badToken.Header.Set("Authorization", "Bearer nonsense")

		checkOther("no token", noToken("/orders/1"), http.StatusUnauthorized)
		checkOther("no token on an unknown path", noToken("/unknown"), http.StatusUnauthorized)
		checkOther("bad token", breakerDo(f.gate.Server.Handler, badToken), http.StatusUnauthorized)
		checkTokens("")

		checkRejectedByBreaker(t, f.get(t, "/orders/1"), gateHealthRetryAfter)
		checkTokens("3")
		checkOther("unknown path", f.get(t, "/unknown"), http.StatusNotFound)
		checkOther("path that only starts like a route", f.get(t, "/orders-old"), http.StatusNotFound)
		checkTokens("1")
		checkRejectedByBreaker(t, f.get(t, "/users/1"), gateHealthRetryAfter)
		checkTokens("0")

		checkOther("empty bucket", f.get(t, "/orders/1"), http.StatusTooManyRequests)
		checkOther("empty bucket on an unknown path", f.get(t, "/unknown"), http.StatusTooManyRequests)
		checkOther("no token with an empty bucket", noToken("/orders/1"), http.StatusUnauthorized)
		checkHits(t, u, 0)
	})
}

func TestGateRejectsForHealthWhileTheLimiterFailsOpen(t *testing.T) {
	u := healthUpstream(t, http.StatusOK)
	f := newHealthGate(t, healthRoute("orders", u))
	f.checker.answer(healthBody("orders", false))
	f.run(t, func(t *testing.T) {
		f.redis.SetError("redis is broken")
		checkRejectedByBreaker(t, f.get(t, "/orders/1"), gateHealthRetryAfter)
		checkHits(t, u, 0)
	})
}

func TestGateRejectsOnlyTheUnhealthyRoute(t *testing.T) {
	names := []string{"auth", "auth-admin", "orders"}
	paths := []struct{ path, route string }{
		{"/auth", "auth"},
		{"/auth/login", "auth"},
		{"/auth/administrators", "auth"},
		{"/auth/admin", "auth-admin"},
		{"/auth/admin/users", "auth-admin"},
		{"/orders/1", "orders"},
		{"/orders/auth/admin", "orders"},
	}
	upstreams := map[string]*breakerUpstream{}
	for _, name := range names {
		upstreams[name] = healthUpstream(t, http.StatusOK)
	}
	f := newHealthGate(t,
		config.RoutesConfig{Name: "auth", Prefix: "/auth", Location: upstreams["auth"].srv.URL},
		config.RoutesConfig{Name: "auth-admin", Prefix: "/auth/admin", Location: upstreams["auth-admin"].srv.URL},
		config.RoutesConfig{Name: "orders", Prefix: "/orders", Location: upstreams["orders"].srv.URL},
	)
	f.checker.answer(healthBody("auth", true, "auth-admin", true, "orders", true))
	f.run(t, func(t *testing.T) {
		for down := range 1 << len(names) {
			var pairs []any
			unhealthy := map[string]bool{}
			for i, name := range names {
				unhealthy[name] = down&(1<<i) != 0
				pairs = append(pairs, name, !unhealthy[name])
			}
			f.report(t, pairs...)
			for _, p := range paths {
				before := upstreams[p.route].hits.Load()
				rec := f.get(t, p.path)
				if unhealthy[p.route] {
					checkRejectedByBreaker(t, rec, gateHealthRetryAfter)
					checkHits(t, upstreams[p.route], before)
				} else {
					checkPassedThrough(t, rec, http.StatusOK)
					checkHits(t, upstreams[p.route], before+1)
				}
			}
		}
	})
}

func TestGateRoutesWithTheSameLocationHaveTheirOwnHealthAndBreaker(t *testing.T) {
	u := healthUpstream(t, http.StatusServiceUnavailable)
	orders, users := healthRoute("orders", u), healthRoute("users", u)
	orders.ProxyBreakerFailureThreshold, users.ProxyBreakerFailureThreshold = 1, 1
	f := newHealthGate(t, orders, users)
	f.checker.answer(healthBody("orders", true, "users", true))
	f.run(t, func(t *testing.T) {
		checkPassedThrough(t, f.get(t, "/orders/1"), http.StatusServiceUnavailable)
		u.status.Store(http.StatusOK)
		checkRejectedByBreaker(t, f.get(t, "/orders/1"), "30")
		checkPassedThrough(t, f.get(t, "/users/1"), http.StatusOK)
		checkHits(t, u, 2)
		checkBreakerLogLines(t, f.log, breakerLogLine{"WARN", "orders", "closed", "open"})

		f.report(t, "orders", true, "users", false)
		checkRejectedByBreaker(t, f.get(t, "/users/1"), gateHealthRetryAfter)
		checkRejectedByBreaker(t, f.get(t, "/orders/1"), "30")
		time.Sleep(30 * time.Second)
		synctest.Wait()
		checkPassedThrough(t, f.get(t, "/orders/1"), http.StatusOK)
		checkRejectedByBreaker(t, f.get(t, "/users/1"), gateHealthRetryAfter)
		checkHits(t, u, 3)
	})
}

func TestGateMatchesTheTargetByTheExactRouteName(t *testing.T) {
	near := []string{"orders", "Orders V2", "orders v2 ", " orders v2", "orders  v2", "orders v", "orders v22", "/orders", "/orders/", "orders%20v2"}
	u := healthUpstream(t, http.StatusOK)
	f := newHealthGate(t, config.RoutesConfig{Name: "orders v2", Prefix: "/orders", Location: u.srv.URL})
	var pairs []any
	for _, name := range near {
		pairs = append(pairs, name, false)
	}
	f.checker.answer(healthBody(pairs...))
	f.run(t, func(t *testing.T) {
		checkPassedThrough(t, f.get(t, "/orders/1"), http.StatusOK)
		checkHits(t, u, 1)
		f.report(t, append(pairs, "orders v2", false)...)
		checkRejectedByBreaker(t, f.get(t, "/orders/1"), gateHealthRetryAfter)
		checkHits(t, u, 1)
	})
}

func TestGateForwardsWithoutAnUnhealthyAnswer(t *testing.T) {
	status := func(code int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			io.WriteString(w, healthBody("orders", false))
		}
	}
	answer := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) }
	}
	for _, tt := range []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"the checker is down", nil},
		{"the checker answers 500", status(http.StatusInternalServerError)},
		{"the checker answers 503", status(http.StatusServiceUnavailable)},
		{"the answer is not JSON", answer("unhealthy")},
		{"the answer has no targets", answer(healthBody())},
		{"the route is healthy", answer(healthBody("orders", true, "users", false))},
		{"the route's health is unknown", answer(healthBody("orders", "unknown", "users", false))},
		{"the route has no target", answer(healthBody("users", false))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			u := healthUpstream(t, http.StatusOK)
			f := newHealthGate(t, healthRoute("orders", u))
			if tt.handler == nil {
				f.cfg.CheckerURL = deadUpstreamURL(t)
			} else {
				f.checker.handle(tt.handler)
			}
			f.run(t, func(t *testing.T) {
				for i := range 5 {
					checkPassedThrough(t, f.get(t, "/orders/1"), http.StatusOK)
					checkHits(t, u, int64(i+1))
					time.Sleep(gateHealthInterval)
					synctest.Wait()
				}
				if tt.handler != nil && len(f.checker.requests()) != 6 {
					t.Fatalf("%d polls, want 6", len(f.checker.requests()))
				}
			})
		})
	}
}

func TestGateForwardsAgainOnceTheRouteIsNoLongerReportedUnhealthy(t *testing.T) {
	for _, tt := range []struct {
		name  string
		pairs []any
	}{
		{"healthy", []any{"orders", true}},
		{"unknown", []any{"orders", "unknown"}},
		{"no longer listed", []any{"users", false}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			u := healthUpstream(t, http.StatusOK)
			f := newHealthGate(t, healthRoute("orders", u))
			f.checker.answer(healthBody("orders", false))
			f.run(t, func(t *testing.T) {
				for i := range int64(3) {
					checkRejectedByBreaker(t, f.get(t, "/orders/1"), gateHealthRetryAfter)
					checkHits(t, u, i)
					f.report(t, tt.pairs...)
					checkPassedThrough(t, f.get(t, "/orders/1"), http.StatusOK)
					checkHits(t, u, i+1)
					f.report(t, "orders", false)
				}
			})
		})
	}
}

func TestGateTrustsAnUnhealthyAnswerForLessThanThreeIntervals(t *testing.T) {
	u := healthUpstream(t, http.StatusOK)
	f := newHealthGate(t, healthRoute("orders", u))
	f.checker.answer(healthBody("orders", false))
	f.run(t, func(t *testing.T) {
		f.checker.handle(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
		checkRejectedByBreaker(t, f.get(t, "/orders/1"), gateHealthRetryAfter)
		time.Sleep(3*gateHealthInterval - time.Nanosecond)
		synctest.Wait()
		checkRejectedByBreaker(t, f.get(t, "/orders/1"), gateHealthRetryAfter)
		checkHits(t, u, 0)
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		checkPassedThrough(t, f.get(t, "/orders/1"), http.StatusOK)
		checkHits(t, u, 1)
		f.report(t, "orders", false)
		checkRejectedByBreaker(t, f.get(t, "/orders/1"), gateHealthRetryAfter)
		checkHits(t, u, 1)
	})
}

func TestGateHealthRetryAfterIsThePollIntervalRoundedUp(t *testing.T) {
	for _, tt := range []struct {
		interval time.Duration
		want     string
	}{
		{0, "2"},
		{50 * time.Millisecond, "1"},
		{999 * time.Millisecond, "1"},
		{time.Second, "1"},
		{time.Second + time.Nanosecond, "2"},
		{1500 * time.Millisecond, "2"},
		{2001 * time.Millisecond, "3"},
		{90 * time.Second, "90"},
	} {
		t.Run(tt.interval.String(), func(t *testing.T) {
			u := healthUpstream(t, http.StatusOK)
			f := newHealthGate(t, healthRoute("orders", u))
			f.cfg.HealthPollInterval = tt.interval
			f.checker.answer(healthBody("orders", false))
			f.run(t, func(t *testing.T) {
				checkRejectedByBreaker(t, f.get(t, "/orders/1"), tt.want)
				checkHits(t, u, 0)
			})
		})
	}
}

func TestGateLogsAHealthRejectionOnlyInTheAccessLog(t *testing.T) {
	u := healthUpstream(t, http.StatusOK)
	f := newHealthGate(t, healthRoute("orders", u))
	f.checker.answer(healthBody("orders", false))
	linesOfOneRequest := func(t *testing.T, wantStatus int) []string {
		t.Helper()
		before := len(f.log.String())
		if rec := f.get(t, "/orders/1"); rec.Code != wantStatus {
			t.Fatalf("status = %d, want %d", rec.Code, wantStatus)
		}
		var lines []string
		for line := range strings.Lines(f.log.String()[before:]) {
			var entry struct {
				Level, Msg, Method, Path string
				Status                   int
			}
			if err := json.Unmarshal([]byte(line), &entry); err != nil {
				t.Fatalf("log line %q is not JSON: %v", line, err)
			}
			lines = append(lines, entry.Level+" "+entry.Msg)
			if entry.Msg == "Request Details: " && (entry.Status != wantStatus || entry.Method != http.MethodGet || entry.Path != "/orders/1") {
				t.Fatalf("access log line %q, want GET /orders/1 with status %d", line, wantStatus)
			}
		}
		if !slices.Contains(lines, "INFO Request Details: ") {
			t.Fatalf("log lines %q, want an access log line", lines)
		}
		return lines
	}
	f.run(t, func(t *testing.T) {
		rejected := linesOfOneRequest(t, http.StatusServiceUnavailable)
		f.report(t, "orders", true)
		forwarded := linesOfOneRequest(t, http.StatusOK)
		if !slices.Equal(rejected, forwarded) {
			t.Fatalf("a rejection logs %q, want the same lines as a forwarded request %q", rejected, forwarded)
		}
	})
}

func TestGateBreakerCarriesOnAfterHealthRejections(t *testing.T) {
	const (
		interval = 2 * time.Second
		open     = 30 * time.Second
	)
	u := healthUpstream(t, http.StatusServiceUnavailable)
	route := healthRoute("orders", u)
	route.ProxyBreakerFailureThreshold = 3
	route.ProxyBreakerOpenDuration = open
	f := newHealthGate(t, route)
	f.cfg.HealthPollInterval = interval
	f.checker.answer(healthBody("orders", true))
	f.run(t, func(t *testing.T) {
		reject := func(hits int64) {
			t.Helper()
			for range 5 {
				checkRejectedByBreaker(t, f.get(t, "/orders/1"), "2")
			}
			checkHits(t, u, hits)
		}
		opened := breakerLogLine{"WARN", "orders", "closed", "open"}
		probed := breakerLogLine{"INFO", "orders", "open", "half-open"}
		closed := breakerLogLine{"INFO", "orders", "half-open", "closed"}

		checkPassedThrough(t, f.get(t, "/orders/1"), http.StatusServiceUnavailable)
		checkPassedThrough(t, f.get(t, "/orders/1"), http.StatusServiceUnavailable)
		f.report(t, "orders", false)
		reject(2)
		checkBreakerLogLines(t, f.log)

		f.report(t, "orders", true)
		checkPassedThrough(t, f.get(t, "/orders/1"), http.StatusServiceUnavailable)
		openedAt := time.Now()
		checkBreakerLogLines(t, f.log, opened)
		checkRejectedByBreaker(t, f.get(t, "/orders/1"), "30")
		checkHits(t, u, 3)

		f.report(t, "orders", false)
		reject(3)
		f.report(t, "orders", true)
		checkRejectedByBreaker(t, f.get(t, "/orders/1"), "30")
		checkHits(t, u, 3)

		f.report(t, "orders", false)
		time.Sleep(open - time.Since(openedAt))
		synctest.Wait()
		reject(3)
		checkBreakerLogLines(t, f.log, opened)

		u.status.Store(http.StatusOK)
		f.report(t, "orders", true)
		checkPassedThrough(t, f.get(t, "/orders/1"), http.StatusOK)
		checkHits(t, u, 4)
		checkBreakerLogLines(t, f.log, opened, probed, closed)
	})
}

func newHealthHandler(t *testing.T, u *breakerUpstream) (*Handler, *healthPoller, *breaker, *breakerClock, func(healthy bool)) {
	t.Helper()
	table, err := buildRoutingTable([]config.RoutesConfig{{
		Name: "orders", Prefix: "/orders", Location: u.srv.URL,
		ProxyBreakerFailureThreshold: breakerTestThreshold, ProxyBreakerOpenDuration: breakerTestOpen,
	}})
	if err != nil {
		t.Fatalf("building routing table: %v", err)
	}
	p, _ := newClockedPoller(t, "http://checker", "orders")
	report := func(healthy bool) {
		t.Helper()
		useHealthTransport(p, func(int) healthStep { return healthReply(healthBody("orders", healthy)) })
		p.poll(t.Context())
		checkUnhealthy(t, p, "orders", !healthy)
	}
	b := routeBreaker(t, &table, "orders")
	return NewHandler(&table, p), p, b, freezeBreakerClock(b), report
}

func TestHandlerHealthRejectionLeavesTheBreakerUntouched(t *testing.T) {
	for _, tt := range []struct {
		name  string
		setup func(t *testing.T, b *breaker, c *breakerClock)
		state breakerState
	}{
		{"closed without failures", func(*testing.T, *breaker, *breakerClock) {}, stateClosed},
		{"closed one failure short of opening", func(t *testing.T, b *breaker, _ *breakerClock) { failBreaker(t, b, breakerTestThreshold-1) }, stateClosed},
		{"open", func(t *testing.T, b *breaker, c *breakerClock) { tripBreaker(t, b, c) }, stateOpen},
		{"open past its open duration", func(t *testing.T, b *breaker, c *breakerClock) {
			tripBreaker(t, b, c)
			c.advance(breakerTestOpen)
		}, stateOpen},
		{"half-open with the slot free", func(t *testing.T, b *breaker, c *breakerClock) { b.Report(halfOpenBreaker(t, b, c), ResultIgnored) }, stateHalfOpen},
		{"half-open with the slot taken", func(t *testing.T, b *breaker, c *breakerClock) { halfOpenBreaker(t, b, c) }, stateHalfOpen},
	} {
		t.Run(tt.name, func(t *testing.T) {
			captureDefaultLog(t)
			u := newBreakerUpstream(t, http.StatusOK)
			h, _, b, c, report := newHealthHandler(t, u)
			tt.setup(t, b, c)
			before := snapshotBreaker(b)
			if before.state != tt.state {
				t.Fatalf("breaker state = %v, want %v", before.state, tt.state)
			}
			report(false)
			for range 2 * breakerTestThreshold {
				checkRejectedByBreaker(t, breakerGet(h, "/orders/1"), "60")
				checkRejectedByBreaker(t, breakerDo(h, httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader("body"))), "60")
			}
			if after := snapshotBreaker(b); after != before {
				t.Fatalf("breaker changed from %+v to %+v", before, after)
			}
			checkHits(t, u, 0)
		})
	}
}

func TestHandlerProbeInFlightFinishesWhileItsRouteIsUnhealthy(t *testing.T) {
	captureDefaultLog(t)
	u := newBreakerUpstream(t, http.StatusOK)
	u.hold.Store(true)
	h, _, b, c, report := newHealthHandler(t, u)
	report(true)
	tripBreaker(t, b, c)
	c.advance(breakerTestOpen)

	probe := make(chan *httptest.ResponseRecorder, 1)
	go func() { probe <- breakerGet(h, "/orders/1") }()
	u.waitArrived(t)
	before := snapshotBreaker(b)
	if before.state != stateHalfOpen || !before.probing {
		t.Fatalf("breaker %+v, want half-open with the probe held", before)
	}

	report(false)
	for range 5 {
		checkRejectedByBreaker(t, breakerGet(h, "/orders/1"), "60")
	}
	checkBreakerUnchanged(t, b, before)
	checkHits(t, u, 1)

	u.releaseAll()
	select {
	case rec := <-probe:
		checkPassedThrough(t, rec, http.StatusOK)
	case <-time.After(5 * time.Second):
		t.Fatal("the request in flight never finished")
	}
	checkBreakerState(t, b, stateClosed, 0)
}

func TestGateStartsAndForwardsWhileTheFirstPollHangs(t *testing.T) {
	u := healthUpstream(t, http.StatusOK)
	f := newHealthGate(t, healthRoute("orders", u))
	f.cfg.HealthPollInterval = time.Minute
	arrived, release := f.checker.hang(t)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	client := newClient(t, f.redis.Addr())
	started := make(chan struct{})
	var err error
	go func() {
		defer close(started)
		f.gate, err = NewGate(ctx, client, f.cfg)
	}()
	waitClosed(t, started, "NewGate to return while the checker hangs")
	if err != nil {
		t.Fatalf("NewGate() error = %v", err)
	}
	waitSignal(t, arrived, "the first poll to reach the checker")

	answered := make(chan struct{})
	recs := make([]*httptest.ResponseRecorder, 10)
	reqs := make([]*http.Request, len(recs))
	for i := range reqs {
		reqs[i] = f.request(t, http.MethodGet, "/orders/1", nil)
	}
	go func() {
		defer close(answered)
		for i := range recs {
			recs[i] = breakerDo(f.gate.Server.Handler, reqs[i])
		}
	}()
	waitClosed(t, answered, "requests to be answered while the first poll hangs")
	for _, rec := range recs {
		checkPassedThrough(t, rec, http.StatusOK)
	}
	checkHits(t, u, int64(len(recs)))
	if got := len(f.checker.requests()); got != 1 {
		t.Fatalf("%d requests to the checker, want only the first poll", got)
	}

	release()
	waitUntil(t, "the released answer to count", func() bool {
		return strings.Contains(f.log.String(), "route is unhealthy")
	})
	checkRejectedByBreaker(t, f.get(t, "/orders/1"), "60")
	cancel()
	waitUntil(t, "the polling to end", func() bool { return healthPollersRunning() == 0 })
}

func (f *healthGate) prepareHang(t *testing.T) (hang func(), gaveUp *atomic.Bool) {
	t.Helper()
	arrived, release := f.checker.hang(t)
	handler := f.checker.handler
	gaveUp = &atomic.Bool{}
	watchdog := time.AfterFunc(5*time.Second, func() {
		gaveUp.Store(true)
		release()
	})
	t.Cleanup(func() { watchdog.Stop() })
	return func() {
		f.checker.handle(handler)
		time.Sleep(gateHealthInterval)
		<-arrived
	}, gaveUp
}

func TestGateAnswersFromTheLastPollWhileTheNextOneHangs(t *testing.T) {
	u := healthUpstream(t, http.StatusOK)
	f := newHealthGate(t, healthRoute("orders", u), healthRoute("users", u))
	hang, gaveUp := f.prepareHang(t)
	f.checker.answer(healthBody("orders", false, "users", true))
	f.run(t, func(t *testing.T) {
		checkHealthPollers(t, 1)
		hang()
		for i := range int64(10) {
			checkRejectedByBreaker(t, f.get(t, "/orders/1"), gateHealthRetryAfter)
			checkPassedThrough(t, f.get(t, "/users/1"), http.StatusOK)
			checkHits(t, u, i+1)
			if gaveUp.Load() {
				t.Fatal("requests waited for the checker")
			}
		}
		if got := len(f.checker.requests()); got != 2 {
			t.Fatalf("%d requests to the checker, want only the two polls", got)
		}
	})
}

func TestNewGateThatFailsStartsNoPolling(t *testing.T) {
	brokenIssuer := func(t *testing.T) string {
		srv := httptest.NewServer(http.NotFoundHandler())
		srv.Config.SetKeepAlivesEnabled(false)
		t.Cleanup(srv.Close)
		return srv.URL
	}
	for _, tt := range []struct {
		name  string
		setup func(t *testing.T, f *healthGate)
	}{
		{"redis is down", func(_ *testing.T, f *healthGate) { f.redis.SetError("redis is broken") }},
		{"the bucket size is zero", func(_ *testing.T, f *healthGate) { f.cfg.Limiter.BucketSize = 0 }},
		{"the refill interval is negative", func(_ *testing.T, f *healthGate) { f.cfg.Limiter.RefillRate.Per = -time.Second }},
		{"the issuer URL is malformed", func(_ *testing.T, f *healthGate) { f.cfg.IssuerURL = "http://%zz" }},
		{"the issuer is down", func(t *testing.T, f *healthGate) { f.cfg.IssuerURL = deadUpstreamURL(t) }},
		{"the issuer has no key set", func(t *testing.T, f *healthGate) { f.cfg.IssuerURL = brokenIssuer(t) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newHealthGate(t, healthRoute("orders", healthUpstream(t, http.StatusOK)))
			f.checker.answer(healthBody("orders", false))
			tt.setup(t, f)
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				g, err := NewGate(ctx, newClient(t, f.redis.Addr()), f.cfg)
				if err == nil || g != nil {
					t.Fatalf("NewGate() = (%v, %v), want only an error", g, err)
				}
				synctest.Wait()
				checkHealthPollers(t, 0)
				time.Sleep(5 * gateHealthInterval)
				synctest.Wait()
				if got := f.checker.requests(); len(got) != 0 {
					t.Fatalf("checker requests %q after a failed start, want none", got)
				}
			})
		})
	}
}

func TestNewGateRefusesABadHealthConfigBeforeAnyCall(t *testing.T) {
	for _, tt := range []struct {
		name       string
		checkerURL string
		interval   time.Duration
		want       string
	}{
		{"checker_url without a scheme", "checker:9091", 0, "checker_url"},
		{"checker_url with only a path", "/health", 0, "checker_url"},
		{"checker_url with another scheme", "ftp://checker", 0, "checker_url"},
		{"checker_url without a host", "http://", 0, "checker_url"},
		{"checker_url that does not parse", "http://%zz", 0, "checker_url"},
		{"negative interval", "http://checker:9091", -time.Nanosecond, "health_poll_interval"},
		{"negative interval without a checker_url", "", -time.Second, "health_poll_interval"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newHealthGate(t, healthRoute("orders", healthUpstream(t, http.StatusOK)))
			f.cfg.CheckerURL = tt.checkerURL
			f.cfg.HealthPollInterval = tt.interval
			synctest.Test(t, func(t *testing.T) {
				g, err := NewGate(t.Context(), newClient(t, f.redis.Addr()), f.cfg)
				if err == nil || g != nil {
					t.Fatalf("NewGate() = (%v, %v), want only an error", g, err)
				}
				if !strings.Contains(err.Error(), tt.want) {
					t.Fatalf("error %q does not name %s", err, tt.want)
				}
				synctest.Wait()
				checkHealthPollers(t, 0)
			})
			if got := f.redis.TotalConnectionCount(); got != 0 {
				t.Fatalf("%d connections to redis, want none", got)
			}
			if *f.issuerHits != 0 {
				t.Fatalf("%d requests to the issuer, want none", *f.issuerHits)
			}
		})
	}
}

func TestNewGateRefusesEmptyAndDuplicateRoutesBeforeAnyCall(t *testing.T) {
	for _, tt := range []struct {
		name  string
		setup func(routes []config.RoutesConfig)
		want  string
	}{
		{"empty name", func(routes []config.RoutesConfig) { routes[1].Name = "" }, `route with prefix "/orders": name must not be empty`},
		{"duplicate name", func(routes []config.RoutesConfig) { routes[2].Name = "users" }, `route with prefix "/billing": duplicate name "users"`},
		{"duplicate prefix", func(routes []config.RoutesConfig) { routes[2].Prefix = "/users" }, `route "billing": duplicate prefix "/users"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			u := healthUpstream(t, http.StatusOK)
			f := newHealthGate(t, healthRoute("users", u), healthRoute("orders", u), healthRoute("billing", u))
			tt.setup(f.cfg.Routes)
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				g, err := NewGate(ctx, newClient(t, f.redis.Addr()), f.cfg)
				if err == nil || g != nil {
					t.Fatalf("NewGate() = (%v, %v), want only an error", g, err)
				}
				if err.Error() != tt.want {
					t.Fatalf("error = %q, want %q", err.Error(), tt.want)
				}
				synctest.Wait()
				checkHealthPollers(t, 0)
				time.Sleep(5 * gateHealthInterval)
				synctest.Wait()
				if got := f.checker.requests(); len(got) != 0 {
					t.Fatalf("checker requests %q after a failed start, want none", got)
				}
			})
			if got := f.redis.TotalConnectionCount(); got != 0 {
				t.Fatalf("%d connections to redis, want none", got)
			}
			if *f.issuerHits != 0 {
				t.Fatalf("%d requests to the issuer, want none", *f.issuerHits)
			}
		})
	}
}

func TestGateCancelEndsThePolling(t *testing.T) {
	for _, tt := range []struct {
		name    string
		midPoll bool
	}{
		{"between two polls", false},
		{"in the middle of a poll", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			u := healthUpstream(t, http.StatusOK)
			f := newHealthGate(t, healthRoute("orders", u))
			hang, gaveUp := f.prepareHang(t)
			f.checker.answer(healthBody("orders", false))
			f.run(t, func(t *testing.T) {
				checkHealthPollers(t, 1)
				if tt.midPoll {
					hang()
				} else {
					time.Sleep(gateHealthInterval / 2)
				}
				f.cancel()
				synctest.Wait()
				if gaveUp.Load() {
					t.Fatal("the cancel did not end the poll")
				}
				checkHealthPollers(t, 0)
				polls := len(f.checker.requests())
				checkRejectedByBreaker(t, f.get(t, "/orders/1"), gateHealthRetryAfter)
				checkHits(t, u, 0)

				time.Sleep(10 * gateHealthInterval)
				synctest.Wait()
				if got := len(f.checker.requests()); got != polls {
					t.Fatalf("%d polls after the cancel, want none", got-polls)
				}
				checkPassedThrough(t, f.get(t, "/orders/1"), http.StatusOK)
			})
			waitUntil(t, "the connections to the checker to close", func() bool { return f.checker.openConns() == 0 })
			if strings.Contains(f.log.String(), "polling the checker failed") {
				t.Fatalf("the cancel was logged as a failed poll:\n%s", f.log.String())
			}
		})
	}
}

func TestGateServesHealthRejectionsAndShutsDownWithNothingRunning(t *testing.T) {
	u := healthUpstream(t, http.StatusOK)
	f := newHealthGate(t, healthRoute("orders", u), healthRoute("users", u))
	f.checker.answer(healthBody("orders", false, "users", true))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	f.run(t, func(t *testing.T) {
		served := make(chan error, 1)
		go func() { served <- f.gate.Server.Serve(ln) }()
		client := &http.Client{Transport: &http.Transport{}}
		t.Cleanup(func() {
			client.CloseIdleConnections()
			f.gate.Server.Close()
		})
		send := func(method, path, body string) *httptest.ResponseRecorder {
			t.Helper()
			signed := f.request(t, method, path, nil)
			req, err := http.NewRequest(method, "http://"+ln.Addr().String()+path, strings.NewReader(body))
			if err != nil {
				t.Fatalf("building request: %v", err)
			}
			req.Header = signed.Header
			res, err := client.Do(req)
			if err != nil {
				t.Fatalf("%s %s: %v", method, path, err)
			}
			defer res.Body.Close()
			rec := httptest.NewRecorder()
			for name, values := range res.Header {
				rec.Header()[name] = values
			}
			rec.WriteHeader(res.StatusCode)
			io.Copy(rec, res.Body)
			return rec
		}
		large := strings.Repeat("x", 100<<10)
		for i := range int64(3) {
			checkRejectedByBreaker(t, send(http.MethodPost, "/orders", large), gateHealthRetryAfter)
			checkRejectedByBreaker(t, send(http.MethodGet, "/orders/1", ""), gateHealthRetryAfter)
			checkHits(t, u, i)
			checkPassedThrough(t, send(http.MethodPost, "/users", "body"), http.StatusOK)
			checkHits(t, u, i+1)
		}
		client.CloseIdleConnections()

		f.cancel()
		if err := f.gate.Server.Shutdown(context.Background()); err != nil {
			t.Fatalf("Shutdown() error = %v", err)
		}
		if err := <-served; err != http.ErrServerClosed {
			t.Fatalf("Serve() error = %v, want %v", err, http.ErrServerClosed)
		}
		synctest.Wait()
		checkHealthPollers(t, 0)
	})
}

func TestGateWithoutACheckerURLNeverPollsAndForwards(t *testing.T) {
	u := healthUpstream(t, http.StatusOK)
	f := newHealthGate(t, healthRoute("orders", u))
	f.cfg.CheckerURL = ""
	f.checker.answer(healthBody("orders", false))
	f.run(t, func(t *testing.T) {
		checkHealthPollers(t, 0)
		for i := range int64(5) {
			checkPassedThrough(t, f.get(t, "/orders/1"), http.StatusOK)
			checkHits(t, u, i+1)
			time.Sleep(gateHealthInterval)
			synctest.Wait()
		}
		if rec := f.get(t, "/unknown"); rec.Code != http.StatusNotFound {
			t.Fatalf("status for an unknown path = %d, want 404", rec.Code)
		}
		if rec := breakerGet(f.gate.Server.Handler, "/orders/1"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("status without a token = %d, want 401", rec.Code)
		}
		u.status.Store(http.StatusServiceUnavailable)
		checkPassedThrough(t, f.get(t, "/orders/1"), http.StatusServiceUnavailable)
		if got := f.checker.requests(); len(got) != 0 {
			t.Fatalf("checker requests %q, want none", got)
		}
		if strings.Contains(f.log.String(), "checker") {
			t.Fatalf("the log mentions the checker:\n%s", f.log.String())
		}
	})
}

func TestGateConcurrentRequestsWhileTheHealthFlips(t *testing.T) {
	const (
		workers = 8
		rounds  = 20
	)
	names := []string{"down", "up", "flapping"}
	upstreams := map[string]*breakerUpstream{}
	var routes []config.RoutesConfig
	for _, name := range names {
		upstreams[name] = healthUpstream(t, http.StatusOK)
		route := healthRoute(name, upstreams[name])
		route.ProxyBreakerFailureThreshold = 1
		routes = append(routes, route)
	}
	f := newHealthGate(t, routes...)
	var polls atomic.Int64
	f.checker.handle(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, healthBody("down", false, "up", true, "flapping", polls.Add(1)%2 == 0))
	})
	forwarded := map[string]*atomic.Int64{"down": {}, "up": {}, "flapping": {}}
	f.run(t, func(t *testing.T) {
		var wg sync.WaitGroup
		for worker := range workers {
			wg.Go(func() {
				for range rounds {
					for _, name := range names {
						r := f.request(t, http.MethodGet, "/"+name+"/1", nil)
						r.RemoteAddr = net.JoinHostPort(net.IPv4(10, 0, 0, byte(worker+1)).String(), "5000")
						rec := breakerDo(f.gate.Server.Handler, r)
						body := rec.Body.String()
						switch {
						case rec.Code == http.StatusOK && body == upstreamBody && rec.Header().Get("Retry-After") == "":
							forwarded[name].Add(1)
						case rec.Code == http.StatusServiceUnavailable && body == "{\"error\":\"service unavailable\"}\n" && rec.Header().Get("Retry-After") == gateHealthRetryAfter:
						default:
							t.Errorf("%s: status %d, Retry-After %q, body %q", name, rec.Code, rec.Header().Get("Retry-After"), body)
						}
					}
					time.Sleep(gateHealthInterval)
				}
			})
		}
		wg.Wait()
	})
	for _, name := range names {
		checkHits(t, upstreams[name], forwarded[name].Load())
	}
	if got := forwarded["down"].Load(); got != 0 {
		t.Errorf("%d requests forwarded to the unhealthy route, want none", got)
	}
	if got := forwarded["up"].Load(); got != workers*rounds {
		t.Errorf("%d requests forwarded to the healthy route, want %d", got, workers*rounds)
	}
	if got := forwarded["flapping"].Load(); got == 0 || got == workers*rounds {
		t.Errorf("%d of %d requests forwarded to the flapping route, want some but not all", got, workers*rounds)
	}
	checkBreakerLogLines(t, f.log)
}
