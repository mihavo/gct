package checker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mihavo/gct/internal/config"
)

const (
	up      = "healthy"
	down    = "unhealthy"
	unknown = "unknown"
)

func newHealthChecker(t *testing.T, threshold int, targets ...Target) *Checker {
	t.Helper()
	c, err := NewChecker(config.CheckerConfig{
		Server:           config.ServerConfig{ListenAddress: "127.0.0.1", Port: 1},
		History:          config.HistoryConfig{Path: filepath.Join(t.TempDir(), "history.db")},
		Interval:         5 * time.Millisecond,
		Timeout:          10 * time.Second,
		Workers:          len(targets),
		FailureThreshold: threshold,
		Targets:          targets,
	})
	if err != nil {
		t.Fatalf("NewChecker: %v", err)
	}
	c.Out = io.Discard
	return c
}

func startSchedule(t *testing.T, c *Checker) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Schedule(ctx)
	}()
	stop := func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("Schedule did not return after cancel")
		}
	}
	t.Cleanup(stop)
	return stop
}

func startGatherer(t *testing.T, c *Checker) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.GatherAndPresent(ctx)
	}()
	stop := func() {
		cancel()
		<-done
	}
	t.Cleanup(stop)
	return stop
}

func deliver(t *testing.T, c *Checker, result Result) {
	t.Helper()
	select {
	case c.results <- result:
	case <-time.After(2 * time.Second):
		t.Fatalf("the gatherer did not take the result of %q", result.targetName)
	}
	select {
	case got := <-c.busy:
		if got != result.targetName {
			t.Fatalf("the gatherer released %q, want %q", got, result.targetName)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("the gatherer did not release %q", result.targetName)
	}
}

func report(t *testing.T, c *Checker, name string, outcome Outcome) {
	t.Helper()
	deliver(t, c, Result{targetName: name, outcome: outcome})
}

func request(c *Checker, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	c.Server.Handler.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func readHealth(t *testing.T, c *Checker) map[string]string {
	t.Helper()
	rec := request(c, http.MethodGet, "/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health = %d, want 200", rec.Code)
	}
	var body struct {
		Targets []struct {
			Name   string `json:"name"`
			Health string `json:"health"`
		} `json:"targets"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding %q: %v", rec.Body, err)
	}
	if len(body.Targets) != len(c.Config.Targets) {
		t.Fatalf("%d targets served, want %d", len(body.Targets), len(c.Config.Targets))
	}
	got := make(map[string]string, len(body.Targets))
	for i, target := range body.Targets {
		if want := c.Config.Targets[i].Name; target.Name != want {
			t.Fatalf("target %d is %q, want %q", i, target.Name, want)
		}
		if target.Health != up && target.Health != down && target.Health != unknown {
			t.Fatalf("health of %q is %q in %s", target.Name, target.Health, rec.Body)
		}
		got[target.Name] = target.Health
	}
	return got
}

func requireHealth(t *testing.T, c *Checker, when string, want map[string]string) {
	t.Helper()
	if got := readHealth(t, c); !maps.Equal(got, want) {
		t.Fatalf("%s: health = %v, want %v", when, got, want)
	}
}

func wantedHealth(past []Outcome, threshold int) string {
	switch {
	case len(past) >= threshold && !slices.Contains(past[len(past)-threshold:], OutcomeOK):
		return down
	case slices.Contains(past, OutcomeOK):
		return up
	default:
		return unknown
	}
}

func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting: %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func awaitProbe(t *testing.T, arrived <-chan struct{}) {
	t.Helper()
	select {
	case <-arrived:
	case <-time.After(5 * time.Second):
		t.Fatal("the target was not probed again")
	}
}

func steppedServer(t *testing.T) (url string, arrived chan struct{}, statuses chan int) {
	t.Helper()
	arrived = make(chan struct{})
	statuses = make(chan int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case arrived <- struct{}{}:
		case <-r.Context().Done():
			return
		}
		select {
		case status := <-statuses:
			w.WriteHeader(status)
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, arrived, statuses
}

func okServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(srv.Close)
	return srv
}

func TestNewCheckerFailureThreshold(t *testing.T) {
	tests := []struct {
		name      string
		threshold int
		want      int
		wantErr   bool
	}{
		{"left out", 0, 2, false},
		{"one", 1, 1, false},
		{"three", 3, 3, false},
		{"minus one", -1, 0, true},
		{"very negative", -1 << 40, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := NewChecker(config.CheckerConfig{
				Interval:         time.Second,
				Timeout:          time.Second,
				Workers:          1,
				FailureThreshold: tt.threshold,
				Targets:          []Target{{Name: "a", URL: "http://localhost"}},
			})
			if tt.wantErr {
				if err == nil || !strings.Contains(err.Error(), "failure_threshold") {
					t.Fatalf("error = %v, want one that mentions failure_threshold", err)
				}
				if c != nil {
					t.Fatal("a checker came back together with the error")
				}
				return
			}
			if err != nil {
				t.Fatalf("NewChecker: %v", err)
			}
			if c.Config.FailureThreshold != tt.want {
				t.Fatalf("FailureThreshold = %d, want %d", c.Config.FailureThreshold, tt.want)
			}
		})
	}
}

func TestNewCheckerServerFollowsThePort(t *testing.T) {
	tests := []struct {
		name     string
		server   config.ServerConfig
		wantAddr string
	}{
		{"no server block", config.ServerConfig{}, ""},
		{"address without a port", config.ServerConfig{ListenAddress: "127.0.0.1"}, ""},
		{"address and port", config.ServerConfig{ListenAddress: "127.0.0.1", Port: 9100}, "127.0.0.1:9100"},
		{"port only", config.ServerConfig{Port: 9100}, ":9100"},
		{"IPv6 address", config.ServerConfig{ListenAddress: "::1", Port: 9100}, "[::1]:9100"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := NewChecker(config.CheckerConfig{
				Server:   tt.server,
				Interval: time.Second,
				Timeout:  time.Second,
				Workers:  1,
				Targets:  []Target{{Name: "a", URL: "http://localhost"}},
			})
			if err != nil {
				t.Fatalf("NewChecker: %v", err)
			}
			if tt.wantAddr == "" {
				if c.Server != nil {
					t.Fatalf("a server exists at %q without a port", c.Server.Addr)
				}
				return
			}
			if c.Server == nil {
				t.Fatal("no server although a port is set")
			}
			if c.Server.Addr != tt.wantAddr {
				t.Fatalf("Addr = %q, want %q", c.Server.Addr, tt.wantAddr)
			}
		})
	}
}

func TestHealthCountsFailuresInARow(t *testing.T) {
	const ok, fail = OutcomeOK, OutcomeFail
	tests := []struct {
		name      string
		threshold int
		outcomes  []Outcome
		want      []string
	}{
		{"default needs two", 0, []Outcome{fail, fail, fail}, []string{unknown, down, down}},
		{"default ignores failures that alternate", 0, []Outcome{fail, ok, fail, ok, fail, ok}, []string{unknown, up, up, up, up, up}},
		{"one good probe heals", 0, []Outcome{fail, fail, fail, fail, ok}, []string{unknown, down, down, down, up}},
		{"the count restarts after healing", 0, []Outcome{fail, fail, ok, fail, fail}, []string{unknown, down, up, up, down}},
		{"one is enough", 1, []Outcome{ok, fail, ok, fail}, []string{up, down, up, down}},
		{"three", 3, []Outcome{fail, fail, ok, fail, fail, fail, ok}, []string{unknown, unknown, up, up, up, down, up}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newHealthChecker(t, tt.threshold, Target{Name: "a", URL: "http://localhost"})
			startGatherer(t, c)
			for i, outcome := range tt.outcomes {
				report(t, c, "a", outcome)
				if got := readHealth(t, c)["a"]; got != tt.want[i] {
					t.Fatalf("after %v: health = %s, want %s", tt.outcomes[:i+1], got, tt.want[i])
				}
			}
		})
	}
}

func TestHealthMovesBetweenStatesOnEveryPath(t *testing.T) {
	settled := map[string]bool{
		"unknown to healthy":     true,
		"unknown to unhealthy":   true,
		"healthy to healthy":     true,
		"healthy to unhealthy":   true,
		"unhealthy to unhealthy": true,
		"unhealthy to healthy":   true,
	}
	lasting := maps.Clone(settled)
	lasting["unknown to unknown"] = true
	tests := []struct {
		threshold int
		want      map[string]bool
	}{
		{1, settled},
		{2, lasting},
		{3, lasting},
	}

	const probes = 8
	for _, tt := range tests {
		t.Run(fmt.Sprintf("threshold %d", tt.threshold), func(t *testing.T) {
			seen := map[string]bool{}
			for sequence := range 1 << probes {
				c := newHealthChecker(t, tt.threshold, Target{Name: "a", URL: "http://localhost"})
				stop := startGatherer(t, c)
				requireHealth(t, c, "before the first result", map[string]string{"a": unknown})

				var past []Outcome
				last := unknown
				for probe := range probes {
					outcome := OutcomeOK
					if sequence>>probe&1 == 1 {
						outcome = OutcomeFail
					}
					report(t, c, "a", outcome)
					past = append(past, outcome)

					got := readHealth(t, c)["a"]
					if want := wantedHealth(past, tt.threshold); got != want {
						t.Fatalf("after %v: health = %s, want %s", past, got, want)
					}
					if got == unknown && last != unknown {
						t.Fatalf("after %v: a settled target became unknown again", past)
					}
					seen[last+" to "+got] = true
					last = got
				}
				stop()
			}
			if !maps.Equal(seen, tt.want) {
				t.Fatalf("paths seen = %v, want %v", seen, tt.want)
			}
		})
	}
}

func TestOneTargetStaysUnknownWhileOthersSettle(t *testing.T) {
	c := newHealthChecker(t, 2,
		Target{Name: "good", URL: "http://localhost/good"},
		Target{Name: "slow", URL: "http://localhost/slow"},
		Target{Name: "bad", URL: "http://localhost/bad"},
	)
	startGatherer(t, c)
	requireHealth(t, c, "before any result", map[string]string{"good": unknown, "slow": unknown, "bad": unknown})

	report(t, c, "good", OutcomeOK)
	requireHealth(t, c, "after one good probe", map[string]string{"good": up, "slow": unknown, "bad": unknown})
	report(t, c, "slow", OutcomeTimeout)
	for range 5 {
		report(t, c, "good", OutcomeOK)
		report(t, c, "bad", OutcomeFail)
	}
	requireHealth(t, c, "after the others settled", map[string]string{"good": up, "slow": unknown, "bad": down})

	report(t, c, "slow", OutcomeTimeout)
	requireHealth(t, c, "after the second timeout", map[string]string{"good": up, "slow": down, "bad": down})
}

func TestHealthTreatsEveryOutcomeExceptOKAsAFailure(t *testing.T) {
	outcomes := []Outcome{
		OutcomeUnknownError, OutcomeFail, OutcomeTimeout,
		OutcomeUnreachable, OutcomeInvalid, OutcomePending, Outcome(99),
	}

	for _, first := range outcomes {
		for _, second := range outcomes {
			t.Run(first.String()+" then "+second.String(), func(t *testing.T) {
				c := newHealthChecker(t, 2, Target{Name: "a", URL: "http://localhost"})
				startGatherer(t, c)
				report(t, c, "a", first)
				requireHealth(t, c, "after one failed probe", map[string]string{"a": unknown})
				report(t, c, "a", second)
				requireHealth(t, c, "after two failed probes in a row", map[string]string{"a": down})
				report(t, c, "a", OutcomeOK)
				requireHealth(t, c, "after a good probe", map[string]string{"a": up})
			})
		}
	}
}

func TestHealthCountsEachTargetSeparately(t *testing.T) {
	names := []string{"d", "a", "c", "b"}
	targets := make([]Target, 0, len(names))
	for _, name := range names {
		targets = append(targets, Target{Name: name, URL: "http://localhost/" + name})
	}
	const threshold = 3
	c := newHealthChecker(t, threshold, targets...)
	startGatherer(t, c)

	random := rand.New(rand.NewPCG(103, 2026))
	history := map[string][]Outcome{}
	for step := range 2000 {
		name := names[random.IntN(len(names))]
		outcome := Outcome(random.IntN(int(OutcomePending) + 1))
		if random.IntN(3) == 0 {
			outcome = OutcomeOK
		}
		report(t, c, name, outcome)
		history[name] = append(history[name], outcome)

		got := readHealth(t, c)
		for _, name := range names {
			past := history[name]
			if want := wantedHealth(past, threshold); got[name] != want {
				t.Fatalf("step %d: health of %q = %s, want %s after %v", step, name, got[name], want, past)
			}
		}
	}
}

func TestHealthFollowsRealProbesOneByOne(t *testing.T) {
	const ok, broken = http.StatusOK, http.StatusInternalServerError
	tests := []struct {
		name      string
		threshold int
		statuses  []int
		want      []string
	}{
		{"default", 0, []int{ok, broken, ok, broken, broken, broken, ok, broken}, []string{up, up, up, up, down, down, up, up}},
		{"default, broken from the start", 0, []int{broken, broken, ok}, []string{unknown, down, up}},
		{"one", 1, []int{broken, ok, broken}, []string{down, up, down}},
		{"three", 3, []int{broken, broken, ok, broken, broken, broken, ok}, []string{unknown, unknown, up, up, up, down, up}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url, arrived, statuses := steppedServer(t)
			c := newHealthChecker(t, tt.threshold, Target{Name: "a", URL: url, ExpectedStatus: ok})
			startSchedule(t, c)

			awaitProbe(t, arrived)
			for i, status := range tt.statuses {
				statuses <- status
				awaitProbe(t, arrived)
				if got := readHealth(t, c)["a"]; got != tt.want[i] {
					t.Fatalf("after %v: health = %s, want %s", tt.statuses[:i+1], got, tt.want[i])
				}
			}
		})
	}
}

func TestHealthTurnsUnhealthyForEveryKindOfBrokenTarget(t *testing.T) {
	fine := okServer(t)
	dropping := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	}))
	t.Cleanup(dropping.Close)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	hanging := blockingServer(t)

	tests := []struct {
		name    string
		target  Target
		timeout time.Duration
	}{
		{"wrong status", Target{Name: "bad", URL: fine.URL, ExpectedStatus: http.StatusTeapot}, 0},
		{"nothing listening", Target{Name: "bad", URL: closed.URL, ExpectedStatus: 200}, 0},
		{"dropped connection", Target{Name: "bad", URL: dropping.URL, ExpectedStatus: 200}, 0},
		{"no answer in time", Target{Name: "bad", URL: hanging.URL, ExpectedStatus: 200}, 500 * time.Millisecond},
		{"malformed url", Target{Name: "bad", URL: "http://exa mple.com", ExpectedStatus: 200}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			good := Target{Name: "good", URL: fine.URL, ExpectedStatus: 200}
			c := newHealthChecker(t, 0, good, tt.target)
			if tt.timeout != 0 {
				c.Config.Timeout = tt.timeout
			}
			created := c.health.Load().resultAt
			c.now = func() time.Time { return created }
			startSchedule(t, c)

			last := map[string]string{"good": unknown, "bad": unknown}
			waitFor(t, "the good target is healthy and the broken one unhealthy", func() bool {
				got := readHealth(t, c)
				if got["good"] == down || got["bad"] == up {
					t.Fatalf("health = %v", got)
				}
				for name, health := range got {
					if health == unknown && last[name] != unknown {
						t.Fatalf("%q was %s and became unknown again", name, last[name])
					}
				}
				last = got
				return got["good"] == up && got["bad"] == down
			})
		})
	}
}

func TestHealthIsUnknownBeforeTheFirstResult(t *testing.T) {
	arrived := make(chan struct{}, 1)
	hanging := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		<-r.Context().Done()
	}))
	t.Cleanup(hanging.Close)
	url, probed, statuses := steppedServer(t)

	c := newHealthChecker(t, 1,
		Target{Name: "hang", URL: hanging.URL, ExpectedStatus: 200},
		Target{Name: "other", URL: url, ExpectedStatus: 200},
	)
	requireHealth(t, c, "before any probe", map[string]string{"hang": unknown, "other": unknown})

	startSchedule(t, c)
	awaitProbe(t, arrived)
	awaitProbe(t, probed)
	requireHealth(t, c, "during the first probes", map[string]string{"hang": unknown, "other": unknown})

	statuses <- http.StatusBadGateway
	awaitProbe(t, probed)
	requireHealth(t, c, "after one target answered", map[string]string{"hang": unknown, "other": down})
}

func TestHealthAnswerIsExact(t *testing.T) {
	c := newHealthChecker(t, 1,
		Target{Name: "zulu", URL: "http://zulu.internal:81/secret", ExpectedStatus: 204},
		Target{Name: "alpha", URL: "http://alpha.internal:82/", ExpectedStatus: 200},
		Target{Name: `odd "näme"`, URL: "http://odd.internal/", ExpectedStatus: 200},
	)
	startGatherer(t, c)

	check := func(want string) {
		t.Helper()
		rec := request(c, http.MethodGet, "/health")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if got := rec.Result().Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("Content-Type = %q, want application/json", got)
		}
		if got := strings.TrimSpace(rec.Body.String()); got != want {
			t.Fatalf("body = %s\nwant   %s", got, want)
		}
	}

	check(`{"targets":[{"name":"zulu","health":"unknown"},{"name":"alpha","health":"unknown"},{"name":"odd \"näme\"","health":"unknown"}]}`)

	deliver(t, c, Result{
		targetName:     "zulu",
		statusCode:     503,
		expectedStatus: 204,
		duration:       time.Second,
		errorData:      errors.New("dial tcp zulu.internal:81: refused"),
		outcome:        OutcomeFail,
	})
	check(`{"targets":[{"name":"zulu","health":"unhealthy"},{"name":"alpha","health":"unknown"},{"name":"odd \"näme\"","health":"unknown"}]}`)

	report(t, c, `odd "näme"`, OutcomeOK)
	check(`{"targets":[{"name":"zulu","health":"unhealthy"},{"name":"alpha","health":"unknown"},{"name":"odd \"näme\"","health":"healthy"}]}`)
}

func TestHealthIsServedOnlyToGetOnItsPath(t *testing.T) {
	c := newHealthChecker(t, 0, Target{Name: "alpha", URL: "http://localhost"})
	tests := []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodPost, "/health", http.StatusMethodNotAllowed},
		{http.MethodPut, "/health", http.StatusMethodNotAllowed},
		{http.MethodPatch, "/health", http.StatusMethodNotAllowed},
		{http.MethodDelete, "/health", http.StatusMethodNotAllowed},
		{http.MethodOptions, "/health", http.StatusMethodNotAllowed},
		{http.MethodGet, "/", http.StatusNotFound},
		{http.MethodGet, "/health/", http.StatusNotFound},
		{http.MethodGet, "/health/alpha", http.StatusNotFound},
		{http.MethodGet, "/healthz", http.StatusNotFound},
		{http.MethodGet, "/Health", http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			rec := request(c, tt.method, tt.path)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
			if body := rec.Body.String(); strings.Contains(body, "alpha") || strings.Contains(body, "health") || strings.Contains(body, unknown) {
				t.Errorf("health leaked: %s", body)
			}
		})
	}
}

func TestConcurrentReadersSeeWholeAnswersWhileProbingGoesOn(t *testing.T) {
	var hits atomic.Int64
	flapping := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1)%4 < 2 {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	t.Cleanup(flapping.Close)

	c := newHealthChecker(t, 2,
		Target{Name: "flap", URL: flapping.URL, ExpectedStatus: 200},
		Target{Name: "steady", URL: okServer(t).URL, ExpectedStatus: 200},
	)
	startSchedule(t, c)
	waitFor(t, "both targets are settled", func() bool {
		got := readHealth(t, c)
		return got["flap"] != unknown && got["steady"] != unknown
	})

	const (
		flapUp   = `{"targets":[{"name":"flap","health":"healthy"},{"name":"steady","health":"healthy"}]}`
		flapDown = `{"targets":[{"name":"flap","health":"unhealthy"},{"name":"steady","health":"healthy"}]}`
	)
	var sawUp, sawDown atomic.Bool
	stop := make(chan struct{})
	var readers sync.WaitGroup
	for range 32 {
		readers.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				switch body := strings.TrimSpace(request(c, http.MethodGet, "/health").Body.String()); body {
				case flapUp:
					sawUp.Store(true)
				case flapDown:
					sawDown.Store(true)
				default:
					t.Errorf("unexpected answer: %s", body)
					return
				}
				time.Sleep(time.Millisecond)
			}
		})
	}

	waitFor(t, "40 probes and both answers while 32 readers run", func() bool {
		return hits.Load() >= 40 && sawUp.Load() && sawDown.Load()
	})
	close(stop)
	readers.Wait()
}

type stuckWriter struct {
	header  http.Header
	writing chan struct{}
	release chan struct{}
}

func (w *stuckWriter) Header() http.Header { return w.header }

func (w *stuckWriter) WriteHeader(int) {}

func (w *stuckWriter) Write(p []byte) (int, error) {
	w.writing <- struct{}{}
	<-w.release
	return len(p), nil
}

func TestAReaderThatNeverReadsDoesNotHoldUpHealth(t *testing.T) {
	url, arrived, statuses := steppedServer(t)
	c := newHealthChecker(t, 1, Target{Name: "a", URL: url, ExpectedStatus: 200})
	startSchedule(t, c)
	awaitProbe(t, arrived)

	writing, release := make(chan struct{}, 8), make(chan struct{})
	var handlers sync.WaitGroup
	t.Cleanup(func() {
		close(release)
		handlers.Wait()
	})
	for range 8 {
		handlers.Go(func() {
			stuck := &stuckWriter{header: http.Header{}, writing: writing, release: release}
			c.Server.Handler.ServeHTTP(stuck, httptest.NewRequest(http.MethodGet, "/health", nil))
		})
	}
	for range 8 {
		awaitProbe(t, writing)
	}

	for i := range 6 {
		status, want := http.StatusOK, up
		if i%2 == 0 {
			status, want = http.StatusBadGateway, down
		}
		statuses <- status
		awaitProbe(t, arrived)

		got := make(chan string, 1)
		go func() { got <- strings.TrimSpace(request(c, http.MethodGet, "/health").Body.String()) }()
		select {
		case body := <-got:
			if want := fmt.Sprintf(`{"targets":[{"name":"a","health":%q}]}`, want); body != want {
				t.Fatalf("round %d: body = %s, want %s", i, body, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("round %d: health is locked by a stuck reader", i)
		}
	}
}

func checkResultsAfterCancel(t *testing.T, outcome Outcome, prepare func() *Checker, check func(run int, c *Checker)) {
	t.Helper()
	taken := 0
	for run := range 200 {
		c := prepare()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		stopped := make(chan struct{})
		sent := make(chan bool)
		go func() {
			select {
			case c.results <- Result{targetName: c.Config.Targets[0].Name, outcome: outcome}:
				sent <- true
			case <-stopped:
				sent <- false
			}
		}()
		time.Sleep(50 * time.Microsecond)
		c.GatherAndPresent(ctx)
		close(stopped)
		if <-sent {
			taken++
		}
		check(run, c)
	}
	if taken == 0 {
		t.Fatal("the gatherer never took a result after the cancel, so nothing was tested")
	}
}

func TestResultsAfterCancelDoNotSettleATarget(t *testing.T) {
	for _, outcome := range []Outcome{OutcomeOK, OutcomeFail, OutcomeUnknownError} {
		t.Run(outcome.String(), func(t *testing.T) {
			checkResultsAfterCancel(t, outcome,
				func() *Checker {
					return newHealthChecker(t, 1, Target{Name: "a", URL: "http://localhost"})
				},
				func(run int, c *Checker) {
					requireHealth(t, c, fmt.Sprintf("run %d, after a result that came after the cancel", run), map[string]string{"a": unknown})
				},
			)
		})
	}
}

func TestCancelDuringProbesLeavesHealthAlone(t *testing.T) {
	tests := []struct {
		name       string
		goodProbes int64
		want       string
	}{
		{"first probe cut off", 0, unknown},
		{"later probe cut off", 1, up},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for run := range 20 {
				var hanging atomic.Int64
				probes := map[string]*atomic.Int64{}
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if probes[r.URL.Path].Add(1) <= tt.goodProbes {
						return
					}
					hanging.Add(1)
					<-r.Context().Done()
				}))
				t.Cleanup(srv.Close)
				var targets []Target
				want := map[string]string{}
				for _, name := range strings.Split("abcdefgh", "") {
					probes["/"+name] = new(atomic.Int64)
					targets = append(targets, Target{Name: name, URL: srv.URL + "/" + name, ExpectedStatus: 200})
					want[name] = tt.want
				}
				c := newHealthChecker(t, 1, targets...)
				stop := startSchedule(t, c)
				waitFor(t, "every target hangs", func() bool { return hanging.Load() == int64(len(targets)) })
				stop()
				requireHealth(t, c, fmt.Sprintf("run %d, after the shutdown", run), want)
			}
		})
	}
}
