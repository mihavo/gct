package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mihavo/gct/internal/config"
)

const statusTestInterval = 2 * time.Second

type statusFixture struct {
	table  *RoutingTable
	health *healthPoller
	clock  *breakerClock
	client *Handler
	status http.Handler
}

func newStatusFixture(t *testing.T, checkerURL string, limiter config.LimiterConfig, routes ...config.RoutesConfig) *statusFixture {
	t.Helper()
	table, err := buildRoutingTable(routes)
	if err != nil {
		t.Fatalf("building routing table: %v", err)
	}
	p := mustHealthPoller(t, config.GateConfig{CheckerURL: checkerURL, HealthPollInterval: statusTestInterval, Routes: routes})
	f := &statusFixture{table: &table, health: p, clock: &breakerClock{t: breakerEpoch}}
	p.now = f.clock.now
	for _, route := range table.routes {
		routeBreaker(t, &table, route.Name).now = f.clock.now
	}
	f.client = NewHandler(&table, p)
	f.status = newStatusHandler(&table, p, limiter)
	return f
}

func (f *statusFixture) report(t *testing.T, body string) {
	t.Helper()
	useHealthTransport(f.health, func(int) healthStep { return healthReply(body) })
	f.health.poll(t.Context())
}

func statusBody(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := breakerGet(h, "/routes")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /routes = %d, want 200; body %q", rec.Code, rec.Body.String())
	}
	if got := rec.Result().Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	return strings.TrimSpace(rec.Body.String())
}

func checkStatusBody(t *testing.T, h http.Handler, want string) {
	t.Helper()
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(want)); err != nil {
		t.Fatalf("the wanted answer isn't JSON: %v", err)
	}
	if got := statusBody(t, h); got != compact.String() {
		t.Fatalf("answer:\n%s\nwant:\n%s", got, compact.String())
	}
}

func plainRoute(name string) config.RoutesConfig {
	return config.RoutesConfig{Name: name, Prefix: "/" + name, Location: "http://" + name + ".invalid"}
}

func TestStatusIsTheExampleOfTheDecisionRecord(t *testing.T) {
	f := newStatusFixture(t, "http://checker", limiterConfig(10, 1, time.Second), plainRoute("payments"))
	scriptRoute(t, f.table, "payments", stepStatus(http.StatusServiceUnavailable))
	amsterdam := time.FixedZone("CET", 3600)
	f.clock.set(time.Date(2026, 12, 29, 15, 2, 7, 0, amsterdam))
	for range 5 {
		breakerGet(f.client, "/payments/1")
	}
	f.clock.set(time.Date(2026, 12, 29, 15, 2, 19, 0, amsterdam))
	f.report(t, healthBody("payments", "healthy"))

	checkStatusBody(t, f.status, `{
  "now": "2026-12-29T14:02:19Z",
  "checker": "fresh",
  "rate_limit": { "bucket_size": 10, "refill_tokens": 1, "refill_per_ms": 1000 },
  "routes": [
    {
      "name": "payments",
      "prefix": "/payments",
      "handling": "turned_away",
      "reason": "breaker_open",
      "health": "healthy",
      "breaker": { "state": "open", "opened_at": "2026-12-29T14:02:07Z" },
      "settings": {
        "upstream_timeout_ms": 10000,
        "retries": 2,
        "retry_delay_ms": 100,
        "breaker_failure_threshold": 5,
        "breaker_open_ms": 30000
      }
    }
  ]
}`)
}

func TestStatusSaysWhatTheNextRequestGets(t *testing.T) {
	type statusBreakerCase struct {
		name     string
		setup    func(t *testing.T, b *breaker, c *breakerClock)
		breaker  string
		handling string
		reason   string
		admitted bool
	}
	openFor := func(d time.Duration) func(*testing.T, *breaker, *breakerClock) {
		return func(t *testing.T, b *breaker, c *breakerClock) {
			tripBreaker(t, b, c)
			c.advance(d)
		}
	}
	open := `{"state":"open","opened_at":"2026-12-19T09:00:07Z"}`
	breakers := []statusBreakerCase{
		{"closed", func(*testing.T, *breaker, *breakerClock) {}, `{"state":"closed","failed_in_a_row":0}`, "forwarded", "", true},
		{"closed one failure short", func(t *testing.T, b *breaker, _ *breakerClock) { failBreaker(t, b, breakerTestThreshold-1) }, `{"state":"closed","failed_in_a_row":2}`, "forwarded", "", true},
		{"just opened", openFor(0), open, "turned_away", "breaker_open", false},
		{"open until the last moment", openFor(breakerTestOpen - time.Nanosecond), open, "turned_away", "breaker_open", false},
		{"open at the end of its time", openFor(breakerTestOpen), open, "ready_to_test", "", true},
		{"open long after its time", openFor(24 * time.Hour), open, "ready_to_test", "", true},
		{"half-open with the slot free", func(t *testing.T, b *breaker, c *breakerClock) { b.Report(halfOpenBreaker(t, b, c), ResultIgnored) }, `{"state":"half-open"}`, "testing", "", true},
		{"half-open with a probe running", func(t *testing.T, b *breaker, c *breakerClock) { halfOpenBreaker(t, b, c) }, `{"state":"half-open"}`, "testing", "", false},
		{"closed again after a probe", func(t *testing.T, b *breaker, c *breakerClock) { b.Report(halfOpenBreaker(t, b, c), ResultSuccess) }, `{"state":"closed","failed_in_a_row":0}`, "forwarded", "", true},
	}
	target := func(health string) string {
		return fmt.Sprintf(`{"targets":[{"name":"orders","health":%s}]}`, health)
	}
	maxAge := 3 * statusTestInterval
	healths := []struct {
		name    string
		url     string
		body    string
		age     time.Duration
		checker string
		health  string
	}{
		{"healthy", "http://checker", target(`"healthy"`), 0, "fresh", "healthy"},
		{"healthy at the last fresh moment", "http://checker", target(`"healthy"`), maxAge - time.Nanosecond, "fresh", "healthy"},
		{"unhealthy", "http://checker", target(`"unhealthy"`), 0, "fresh", "unhealthy"},
		{"unhealthy at the last fresh moment", "http://checker", target(`"unhealthy"`), maxAge - time.Nanosecond, "fresh", "unhealthy"},
		{"unknown", "http://checker", target(`"unknown"`), 0, "fresh", "unknown"},
		{"no target", "http://checker", healthBody("other", "unhealthy"), 0, "fresh", "no_target"},
		{"no value", "http://checker", `{"targets":[{"name":"orders"}]}`, 0, "fresh", "unknown"},
		{"null", "http://checker", target(`null`), 0, "fresh", "unknown"},
		{"empty", "http://checker", target(`""`), 0, "fresh", "unknown"},
		{"a number", "http://checker", target(`1`), 0, "fresh", "unknown"},
		{"the word for a missing target", "http://checker", target(`"no_target"`), 0, "fresh", "unknown"},
		{"another word", "http://checker", target(`"UNHEALTHY"`), 0, "fresh", "unknown"},
		{"unhealthy, then unreadable", "http://checker", healthBody("orders", "unhealthy", "orders", 1), 0, "fresh", "unhealthy"},
		{"unreadable, then unhealthy", "http://checker", healthBody("orders", 1, "orders", "unhealthy"), 0, "fresh", "unhealthy"},
		{"lost when unhealthy", "http://checker", target(`"unhealthy"`), maxAge, "lost", "unknown"},
		{"lost without a target", "http://checker", healthBody("other", "healthy"), maxAge, "lost", "unknown"},
		{"no answer yet", "http://checker", "", 0, "lost", "unknown"},
		{"only a broken answer", "http://checker", "broken", 0, "lost", "unknown"},
		{"no checker", "", "", 0, "not_used", "unknown"},
	}

	for _, hc := range healths {
		for _, bc := range breakers {
			t.Run(hc.name+"/"+bc.name, func(t *testing.T) {
				captureDefaultLog(t)
				route := plainRoute("orders")
				route.ProxyBreakerFailureThreshold, route.ProxyBreakerOpenDuration = breakerTestThreshold, breakerTestOpen
				f := newStatusFixture(t, hc.url, limiterConfig(1, 1, time.Second), route)
				upstream := scriptRoute(t, f.table, "orders", stepStatus(http.StatusOK))
				bc.setup(t, routeBreaker(t, f.table, "orders"), f.clock)
				now := f.clock.now()
				if hc.body != "" {
					f.clock.set(now.Add(-hc.age))
					f.report(t, hc.body)
					f.clock.set(now)
				}

				handling, reason, admitted := bc.handling, bc.reason, bc.admitted
				if hc.health == "unhealthy" {
					handling, reason, admitted = "turned_away", "unhealthy", false
				}
				if reason != "" {
					reason = `"reason":"` + reason + `",`
				}
				checkStatusBody(t, f.status, fmt.Sprintf(`{"now":%q,"checker":%q,"rate_limit":{"bucket_size":1,"refill_tokens":1,"refill_per_ms":1000},
					"routes":[{"name":"orders","prefix":"/orders","handling":%q,%s"health":%q,"breaker":%s,
					"settings":{"upstream_timeout_ms":10000,"retries":2,"retry_delay_ms":100,"breaker_failure_threshold":3,"breaker_open_ms":30000}}]}`,
					now.UTC().Format(time.RFC3339Nano), hc.checker, handling, reason, hc.health, bc.breaker))

				rec := breakerGet(f.client, "/orders/1")
				if got := upstream.callCount() == 1; got != admitted {
					t.Fatalf("the status said %s, and the next request reached the upstream: %t, want %t", handling, got, admitted)
				}
				if got := rec.Code == http.StatusOK; got != admitted {
					t.Fatalf("the status said %s, and the next request got %d", handling, rec.Code)
				}
			})
		}
	}
}

func TestStatusFollowsTheCheckerWhenItIsLostAndComesBack(t *testing.T) {
	captureDefaultLog(t)
	f := newStatusFixture(t, "http://checker", limiterConfig(1, 1, time.Second), plainRoute("orders"))
	for i, step := range []struct {
		wait            time.Duration
		body            string
		checker, health string
	}{
		{0, "broken", "lost", "unknown"},
		{time.Second, healthBody("orders", "unhealthy"), "fresh", "unhealthy"},
		{5 * time.Second, "broken", "fresh", "unhealthy"},
		{time.Second, "broken", "lost", "unknown"},
		{time.Second, healthBody("other", "healthy"), "fresh", "no_target"},
		{time.Second, healthBody("orders", "healthy"), "fresh", "healthy"},
		{time.Hour, "broken", "lost", "unknown"},
		{time.Second, healthBody("orders", "unhealthy"), "fresh", "unhealthy"},
	} {
		f.clock.advance(step.wait)
		f.report(t, step.body)
		var got statusResponse
		if err := json.Unmarshal([]byte(statusBody(t, f.status)), &got); err != nil {
			t.Fatalf("decoding: %v", err)
		}
		if string(got.Checker) != step.checker || string(got.Routes[0].Health) != step.health {
			t.Fatalf("step %d: checker %q and health %q, want %q and %q", i, got.Checker, got.Routes[0].Health, step.checker, step.health)
		}
		if turnedAway := got.Routes[0].Handling == "turned_away"; turnedAway != (step.health == "unhealthy") {
			t.Fatalf("step %d: handling %q with health %q", i, got.Routes[0].Handling, step.health)
		}
	}
}

func TestReadingTheStatusChangesNoBreaker(t *testing.T) {
	route := plainRoute("orders")
	route.ProxyBreakerFailureThreshold, route.ProxyBreakerOpenDuration = breakerTestThreshold, breakerTestOpen
	for _, tt := range []struct {
		name  string
		setup func(t *testing.T, b *breaker, c *breakerClock)
		slots int
	}{
		{"closed with failures", func(t *testing.T, b *breaker, _ *breakerClock) { failBreaker(t, b, 2) }, 5},
		{"open", func(t *testing.T, b *breaker, c *breakerClock) { tripBreaker(t, b, c) }, 0},
		{"open and its time is over", func(t *testing.T, b *breaker, c *breakerClock) {
			tripBreaker(t, b, c)
			c.advance(breakerTestOpen)
		}, 1},
		{"half-open with the slot free", func(t *testing.T, b *breaker, c *breakerClock) { b.Report(halfOpenBreaker(t, b, c), ResultIgnored) }, 1},
		{"half-open with a probe running", func(t *testing.T, b *breaker, c *breakerClock) { halfOpenBreaker(t, b, c) }, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newStatusFixture(t, "", limiterConfig(1, 1, time.Second), route)
			b := routeBreaker(t, f.table, "orders")
			tt.setup(t, b, f.clock)
			before, changes := snapshotBreaker(b), watchBreaker(b)
			first := statusBody(t, f.status)
			for range 999 {
				if got := statusBody(t, f.status); got != first {
					t.Fatalf("answer changed from\n%s\nto\n%s", first, got)
				}
			}
			if after := snapshotBreaker(b); after != before {
				t.Fatalf("breaker = %+v after 1000 reads, want %+v", after, before)
			}
			checkBreakerChanges(t, changes)
			slots := 0
			for range 5 {
				if _, ok := b.Allow(); ok {
					slots++
				}
			}
			if slots != tt.slots {
				t.Fatalf("%d of 5 requests admitted, want %d", slots, tt.slots)
			}
		})
	}
}

func TestStatusHasEveryRouteOnceInConfigOrderWithItsOwnValues(t *testing.T) {
	names := []string{"b", "long-prefix", "a", "nested", "z", "root"}
	prefixes := []string{"/api", "/a/much/longer/prefix", "/x", "/api/nested/", "/api2", "/"}
	var routes []config.RoutesConfig
	for i, name := range names {
		route := plainRoute(name)
		route.Prefix, route.ProxyBreakerFailureThreshold = prefixes[i], 10+i
		routes = append(routes, route)
	}
	f := newStatusFixture(t, "http://checker", limiterConfig(1, 1, time.Second), routes...)
	f.report(t, healthBody("z", "healthy", "nested", "unhealthy", "b", "unknown"))
	health := []healthState{"unknown", "no_target", "no_target", "unhealthy", "healthy", "no_target"}
	for i, name := range names {
		if name == "nested" {
			continue
		}
		scriptRoute(t, f.table, name, stepStatus(http.StatusServiceUnavailable))
		for range i + 1 {
			breakerGet(f.client, prefixes[i])
		}
	}

	var got statusResponse
	if err := json.Unmarshal([]byte(statusBody(t, f.status)), &got); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	if len(got.Routes) != len(names) {
		t.Fatalf("%d routes, want %d", len(got.Routes), len(names))
	}
	for i, route := range got.Routes {
		failures := i + 1
		if names[i] == "nested" {
			failures = 0
		}
		if route.Name != names[i] || route.Prefix != prefixes[i] || route.Health != health[i] ||
			route.Settings.BreakerFailureThreshold != 10+i || route.Breaker.FailedInARow == nil || *route.Breaker.FailedInARow != failures {
			t.Errorf("route %d = %+v, want %s at %s with health %s and %d failures", i, route, names[i], prefixes[i], health[i], failures)
		}
	}
}

func TestStatusDecidesEverythingFromBeforeItsTime(t *testing.T) {
	for _, tt := range []struct {
		name     string
		setup    func(t *testing.T, f *statusFixture, b *breaker)
		after    func(t *testing.T, f *statusFixture, b *breaker)
		checker  checkerState
		state    string
		handling requestHandling
	}{
		{"a breaker opens", func(t *testing.T, f *statusFixture, b *breaker) { failBreaker(t, b, breakerTestThreshold-1) },
			func(t *testing.T, f *statusFixture, b *breaker) { failBreaker(t, b, 1) }, "lost", "closed", "forwarded"},
		{"a probe starts", func(t *testing.T, f *statusFixture, b *breaker) {
			tripBreaker(t, b, f.clock)
			f.clock.advance(breakerTestOpen)
		}, func(t *testing.T, f *statusFixture, b *breaker) { mustAllowBreaker(t, b) }, "lost", "open", "ready_to_test"},
		{"the first health arrives", func(*testing.T, *statusFixture, *breaker) {},
			func(t *testing.T, f *statusFixture, _ *breaker) {
				f.health.latest.Store(&healthAnswer{health: map[string]healthState{"orders": healthUnhealthy}, arrivedAt: f.clock.now()})
			}, "lost", "closed", "forwarded"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			route := plainRoute("orders")
			route.ProxyBreakerFailureThreshold, route.ProxyBreakerOpenDuration = breakerTestThreshold, breakerTestOpen
			f := newStatusFixture(t, "http://checker", limiterConfig(1, 1, time.Second), route)
			b := routeBreaker(t, f.table, "orders")
			tt.setup(t, f, b)
			asked, before := 0, f.clock.now()
			f.health.now = func() time.Time {
				now := f.clock.now()
				asked++
				if asked == 1 {
					f.clock.advance(time.Second)
					tt.after(t, f, b)
				}
				return now
			}
			got := newStatusHandlerForTest(f).status()
			checkStatusAgreesWithItself(t, got, breakerTestThreshold, breakerTestOpen)
			if asked != 1 {
				t.Errorf("the status asked %d times for the time, want once", asked)
			}
			shown := got.Routes[0]
			if !got.Now.Equal(before) || got.Checker != tt.checker || shown.Health != healthUnknown || shown.Breaker.State != tt.state || shown.Handling != tt.handling {
				t.Errorf("answer at %v is %+v, want %s, %s and %s at %v", got.Now, got, tt.checker, tt.state, tt.handling, before)
			}
		})
	}
}

func newStatusHandlerForTest(f *statusFixture) *statusHandler {
	return &statusHandler{routes: f.table, health: f.health, limiter: limiterConfig(1, 1, time.Second)}
}

func checkStatusAgreesWithItself(t *testing.T, got statusResponse, threshold int, openDuration time.Duration) {
	t.Helper()
	for _, route := range got.Routes {
		b := route.Breaker
		wrong := func(what string) { t.Errorf("%s at %v with checker %s: %+v", what, got.Now, got.Checker, route) }
		if route.Health != got.Routes[0].Health {
			wrong("routes with health from different answers")
		}
		if got.Checker != checkerFresh && route.Health != healthUnknown {
			wrong("health without a fresh answer")
		}
		wantHandling, wantReason := requestHandling(""), turnedAwayReason("")
		switch b.State {
		case "closed":
			wantHandling = "forwarded"
			if b.FailedInARow == nil || *b.FailedInARow < 0 || *b.FailedInARow >= threshold || b.OpenedAt != nil {
				wrong("closed breaker")
			}
		case "half-open":
			wantHandling = "testing"
			if b.FailedInARow != nil || b.OpenedAt != nil {
				wrong("half-open breaker")
			}
		case "open":
			if b.FailedInARow != nil || b.OpenedAt == nil {
				wrong("open breaker")
				return
			}
			if b.OpenedAt.After(got.Now) {
				wrong("breaker opened in the future")
			}
			wantHandling = "ready_to_test"
			if got.Now.Sub(*b.OpenedAt) < openDuration {
				wantHandling, wantReason = "turned_away", "breaker_open"
			}
		}
		if route.Health == healthUnhealthy {
			wantHandling, wantReason = "turned_away", "unhealthy"
		}
		if route.Handling != wantHandling || route.Reason != wantReason {
			wrong(fmt.Sprintf("handling isn't %s %s", wantHandling, wantReason))
		}
	}
}

func TestStatusAgreesWithItselfWhileEverythingChanges(t *testing.T) {
	const threshold, openDuration = 2, 3 * time.Millisecond
	for _, realTime := range []bool{false, true} {
		t.Run(fmt.Sprintf("real time %t", realTime), func(t *testing.T) {
			captureDefaultLog(t)
			names := []string{"a", "b", "c", "d"}
			var routes []config.RoutesConfig
			for _, name := range names {
				route := plainRoute(name)
				route.ProxyBreakerFailureThreshold, route.ProxyBreakerOpenDuration = threshold, openDuration
				routes = append(routes, route)
			}
			f := newStatusFixture(t, "http://checker", limiterConfig(1, 1, time.Second), routes...)
			f.health.interval = 2 * time.Millisecond
			if realTime {
				f.health.now = time.Now
				for _, name := range names {
					routeBreaker(t, f.table, name).now = time.Now
				}
			}
			for _, name := range names {
				scriptRoute(t, f.table, name, func(r *http.Request) (*http.Response, error) {
					code := http.StatusOK
					if rand.N(3) > 0 {
						code = http.StatusServiceUnavailable
					}
					return stepStatus(code)(r)
				})
			}
			var polls atomic.Int64
			useHealthTransport(f.health, func(int) healthStep {
				pairs := []any{}
				state := []string{"healthy", "unhealthy", "unknown"}[polls.Add(1)%3]
				for _, name := range names {
					pairs = append(pairs, name, state)
				}
				return healthReply(healthBody(pairs...))
			})

			ctx, stop := context.WithCancel(t.Context())
			var others sync.WaitGroup
			repeat := func(work func()) {
				others.Go(func() {
					for ctx.Err() == nil {
						work()
					}
				})
			}
			for _, name := range names {
				repeat(func() {
					request := httptest.NewRequest(http.MethodGet, "/"+name, nil)
					if rand.N(4) == 0 {
						gone, cancel := context.WithCancel(ctx)
						cancel()
						request = request.WithContext(gone)
					}
					breakerDo(f.client, request)
				})
			}
			repeat(func() { f.health.poll(context.Background()) })
			if !realTime {
				repeat(func() { f.clock.advance(time.Millisecond / 4) })
			}
			var readers sync.WaitGroup
			for range 2 {
				readers.Go(func() {
					h := newStatusHandlerForTest(f)
					for range 3000 {
						checkStatusAgreesWithItself(t, h.status(), threshold, openDuration)
						if t.Failed() {
							return
						}
					}
				})
			}
			readers.Wait()
			stop()
			others.Wait()
		})
	}
}

func statusOf(t *testing.T, h http.Handler, name string) routeStatus {
	t.Helper()
	var got statusResponse
	if err := json.Unmarshal([]byte(statusBody(t, h)), &got); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	for _, route := range got.Routes {
		if route.Name == name {
			return route
		}
	}
	t.Fatalf("no route %q in the answer", name)
	return routeStatus{}
}

func TestStatusSettingsAreTheOnesTheGateUses(t *testing.T) {
	custom := plainRoute("orders")
	custom.ProxyUpstreamTimeout, custom.ProxyRetryAttempts, custom.ProxyRetryBaseDelay = 1500*time.Millisecond, 4, 40*time.Millisecond
	custom.ProxyBreakerFailureThreshold, custom.ProxyBreakerOpenDuration = 3, 7*time.Second
	for _, tt := range []struct {
		name  string
		route config.RoutesConfig
		want  settingsStatus
	}{
		{"defaults", plainRoute("orders"), settingsStatus{10000, 2, 100, 5, 30000}},
		{"set", custom, settingsStatus{1500, 4, 40, 3, 7000}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			captureDefaultLog(t)
			start := func(t *testing.T) (*Handler, *RoutingTable, http.Handler) {
				t.Helper()
				h, table := newBreakerGate(t, tt.route)
				p := mustHealthPoller(t, config.GateConfig{Routes: []config.RoutesConfig{tt.route}})
				status := newStatusHandler(table, p, limiterConfig(1, 1, time.Second))
				if got := statusOf(t, status, "orders").Settings; got != tt.want {
					t.Fatalf("settings = %+v, want %+v", got, tt.want)
				}
				return h, table, status
			}
			ms := func(n int64) time.Duration { return time.Duration(n) * time.Millisecond }

			t.Run("breaker", func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					h, table, status := start(t)
					upstream := scriptRoute(t, table, "orders", stepStatus(http.StatusServiceUnavailable))
					for i := range tt.want.BreakerFailureThreshold {
						b := statusOf(t, status, "orders").Breaker
						if b.State != "closed" || *b.FailedInARow != i {
							t.Fatalf("breaker = %+v after %d failures", b, i)
						}
						breakerGet(h, "/orders")
					}
					if got := statusOf(t, status, "orders").Handling; got != handlingTurnedAway {
						t.Fatalf("handling = %q after %d failures", got, tt.want.BreakerFailureThreshold)
					}
					time.Sleep(ms(tt.want.BreakerOpenMS) - time.Nanosecond)
					breakerGet(h, "/orders")
					if got := upstream.callCount(); got != tt.want.BreakerFailureThreshold {
						t.Fatalf("%d calls while the breaker is open, want %d", got, tt.want.BreakerFailureThreshold)
					}
					time.Sleep(time.Nanosecond)
					if got := statusOf(t, status, "orders").Handling; got != handlingReadyToTest {
						t.Fatalf("handling = %q at the end of the open time", got)
					}
					breakerGet(h, "/orders")
					if got := upstream.callCount(); got != tt.want.BreakerFailureThreshold+1 {
						t.Fatalf("%d calls after the open time, want one more", got)
					}
				})
			})
			t.Run("retries", func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					longest := time.Duration(0)
					for range 100 {
						h, table, _ := start(t)
						var calls []time.Time
						scriptRoute(t, table, "orders", func(r *http.Request) (*http.Response, error) {
							calls = append(calls, time.Now())
							return nil, refusedError()
						})
						breakerGet(h, "/orders")
						if len(calls) != tt.want.Retries+1 {
							t.Fatalf("%d calls, want the first and %d retries", len(calls), tt.want.Retries)
						}
						longest = max(longest, calls[1].Sub(calls[0]))
					}
					if limit := ms(tt.want.RetryDelayMS); longest >= limit || longest < limit/2 {
						t.Fatalf("the longest of 100 first delays is %v, want just below %v", longest, limit)
					}
				})
			})
			t.Run("timeout", func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					h, table, _ := start(t)
					transport := routeTransport(t, table, "orders").next.(*retryTransport).transport.(*http.Transport)
					transport.Proxy = nil
					transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
						near, far := net.Pipe()
						go func() {
							_, _ = io.Copy(io.Discard, far)
							far.Close()
						}()
						return near, nil
					}
					began := time.Now()
					rec := breakerGet(h, "/orders")
					if took := time.Since(began); rec.Code != http.StatusGatewayTimeout || took != ms(tt.want.UpstreamTimeoutMS) {
						t.Fatalf("status %d after %v, want 504 after %v", rec.Code, took, ms(tt.want.UpstreamTimeoutMS))
					}
				})
			})
		})
	}
}

func TestStatusRoundsDurationsUp(t *testing.T) {
	for _, tt := range []struct {
		d    time.Duration
		want int64
	}{
		{time.Nanosecond, 1},
		{999_999 * time.Nanosecond, 1},
		{time.Millisecond, 1},
		{time.Millisecond + time.Nanosecond, 2},
		{1500 * time.Microsecond, 2},
		{30*time.Second + time.Nanosecond, 30001},
		{1<<63 - 1, 9223372036855},
	} {
		route := plainRoute("orders")
		route.ProxyUpstreamTimeout, route.ProxyRetryBaseDelay, route.ProxyBreakerOpenDuration = tt.d, tt.d, tt.d
		f := newStatusFixture(t, "", limiterConfig(7, 3, tt.d), route)
		var got statusResponse
		if err := json.Unmarshal([]byte(statusBody(t, f.status)), &got); err != nil {
			t.Fatalf("decoding: %v", err)
		}
		if want := (rateLimitStatus{7, 3, tt.want}); got.RateLimit != want {
			t.Errorf("%v: rate limit %+v, want %+v", tt.d, got.RateLimit, want)
		}
		if want := (settingsStatus{tt.want, 2, tt.want, 5, tt.want}); got.Routes[0].Settings != want {
			t.Errorf("%v: settings %+v, want %+v", tt.d, got.Routes[0].Settings, want)
		}
	}
}

func TestHealthLogOfATargetThatIsListedTwice(t *testing.T) {
	for _, pairs := range [][]any{
		{"orders", "unhealthy", "orders", 1},
		{"orders", 1, "orders", "unhealthy"},
	} {
		buf := captureDefaultLog(t)
		p, _ := newClockedPoller(t, "http://checker", "orders")
		useHealthTransport(p, func(int) healthStep { return healthReply(healthBody(pairs...)) })
		p.poll(t.Context())
		if got, want := healthLogTexts(t, buf), []string{"WARN route is unhealthy orders"}; !slices.Equal(got, want) {
			t.Errorf("log for %v is %q, want %q", pairs, got, want)
		}
	}
}
