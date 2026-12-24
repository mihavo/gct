package checker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mihavo/gct/internal/config"
)

func newHealthChecker(t *testing.T, threshold int, targets ...Target) *Checker {
	t.Helper()
	c, err := NewChecker(config.CheckerConfig{
		Server:           config.ServerConfig{ListenAddress: "127.0.0.1", Port: 1},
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

func startGatherer(t *testing.T, c *Checker) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.GatherAndPresent(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

func report(t *testing.T, c *Checker, name string, outcome Outcome) {
	t.Helper()
	select {
	case c.results <- Result{targetName: name, outcome: outcome}:
	case <-time.After(2 * time.Second):
		t.Fatalf("the gatherer did not take the result of %q", name)
	}
	select {
	case got := <-c.busy:
		if got != name {
			t.Fatalf("the gatherer released %q, want %q", got, name)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("the gatherer did not release %q", name)
	}
}

func request(c *Checker, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	c.Server.Handler.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func readHealth(t *testing.T, c *Checker) map[string]bool {
	t.Helper()
	rec := request(c, http.MethodGet, "/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health = %d, want 200", rec.Code)
	}
	var body healthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding %q: %v", rec.Body, err)
	}
	if len(body.Targets) != len(c.Config.Targets) {
		t.Fatalf("%d targets served, want %d", len(body.Targets), len(c.Config.Targets))
	}
	got := make(map[string]bool, len(body.Targets))
	for _, target := range body.Targets {
		got[target.Name] = target.Healthy
	}
	return got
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
		want      []bool
	}{
		{"default needs two", 0, []Outcome{fail, fail, fail}, []bool{true, false, false}},
		{"default ignores failures that alternate", 0, []Outcome{fail, ok, fail, ok, fail, ok}, []bool{true, true, true, true, true, true}},
		{"one good probe heals", 0, []Outcome{fail, fail, fail, fail, ok}, []bool{true, false, false, false, true}},
		{"the count restarts after healing", 0, []Outcome{fail, fail, ok, fail, fail}, []bool{true, false, true, true, false}},
		{"one is enough", 1, []Outcome{ok, fail, ok, fail}, []bool{true, false, true, false}},
		{"three", 3, []Outcome{fail, fail, ok, fail, fail, fail, ok}, []bool{true, true, true, true, true, false, true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newHealthChecker(t, tt.threshold, Target{Name: "a", URL: "http://localhost"})
			startGatherer(t, c)
			for i, outcome := range tt.outcomes {
				report(t, c, "a", outcome)
				if got := readHealth(t, c)["a"]; got != tt.want[i] {
					t.Fatalf("after %v: healthy = %t, want %t", tt.outcomes[:i+1], got, tt.want[i])
				}
			}
		})
	}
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
				if !readHealth(t, c)["a"] {
					t.Fatal("unhealthy after one failed probe")
				}
				report(t, c, "a", second)
				if readHealth(t, c)["a"] {
					t.Fatal("still healthy after two failed probes in a row")
				}
				report(t, c, "a", OutcomeOK)
				if !readHealth(t, c)["a"] {
					t.Fatal("still unhealthy after a good probe")
				}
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
			want := len(past) < threshold || slices.Contains(past[len(past)-threshold:], OutcomeOK)
			if got[name] != want {
				t.Fatalf("step %d: %q healthy = %t, want %t after %v", step, name, got[name], want, past)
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
		want      []bool
	}{
		{"default", 0, []int{ok, broken, ok, broken, broken, broken, ok, broken}, []bool{true, true, true, true, false, false, true, true}},
		{"one", 1, []int{broken, ok, broken}, []bool{false, true, false}},
		{"three", 3, []int{broken, broken, ok, broken, broken, broken, ok}, []bool{true, true, true, true, true, false, true}},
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
					t.Fatalf("after %v: healthy = %t, want %t", tt.statuses[:i+1], got, tt.want[i])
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

			waitFor(t, "the broken target turns unhealthy", func() bool {
				got := readHealth(t, c)
				if !got["good"] {
					t.Fatal("the good target turned unhealthy")
				}
				return !got["bad"]
			})
		})
	}
}

func TestHealthIsTrueBeforeTheFirstResult(t *testing.T) {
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
	if got := readHealth(t, c); !got["hang"] || !got["other"] {
		t.Fatalf("health before any probe = %v, want all true", got)
	}

	startSchedule(t, c)
	awaitProbe(t, arrived)
	awaitProbe(t, probed)
	if got := readHealth(t, c); !got["hang"] || !got["other"] {
		t.Fatalf("health during the first probes = %v, want all true", got)
	}

	statuses <- http.StatusBadGateway
	awaitProbe(t, probed)
	if got := readHealth(t, c); !got["hang"] || got["other"] {
		t.Fatalf("health = %v, want only the hanging target healthy", got)
	}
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

	check(`{"targets":[{"name":"zulu","healthy":true},{"name":"alpha","healthy":true},{"name":"odd \"näme\"","healthy":true}]}`)

	select {
	case c.results <- Result{
		targetName:     "zulu",
		statusCode:     503,
		expectedStatus: 204,
		duration:       time.Second,
		errorData:      errors.New("dial tcp zulu.internal:81: refused"),
		outcome:        OutcomeFail,
	}:
		<-c.busy
	case <-time.After(2 * time.Second):
		t.Fatal("the gatherer did not take the result")
	}

	check(`{"targets":[{"name":"zulu","healthy":false},{"name":"alpha","healthy":true},{"name":"odd \"näme\"","healthy":true}]}`)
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
			if body := rec.Body.String(); strings.Contains(body, "alpha") || strings.Contains(body, "healthy") {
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

	const (
		up   = `{"targets":[{"name":"flap","healthy":true},{"name":"steady","healthy":true}]}`
		down = `{"targets":[{"name":"flap","healthy":false},{"name":"steady","healthy":true}]}`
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
				case up:
					sawUp.Store(true)
				case down:
					sawDown.Store(true)
				default:
					t.Errorf("torn answer: %s", body)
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
		status, want := http.StatusOK, true
		if i%2 == 0 {
			status, want = http.StatusBadGateway, false
		}
		statuses <- status
		awaitProbe(t, arrived)

		got := make(chan string, 1)
		go func() { got <- strings.TrimSpace(request(c, http.MethodGet, "/health").Body.String()) }()
		select {
		case body := <-got:
			if want := fmt.Sprintf(`{"targets":[{"name":"a","healthy":%t}]}`, want); body != want {
				t.Fatalf("round %d: body = %s, want %s", i, body, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("round %d: health is locked by a stuck reader", i)
		}
	}
}

func TestResultsAfterCancelDoNotCount(t *testing.T) {
	for i := range 200 {
		c := newHealthChecker(t, 1, Target{Name: "a", URL: "http://localhost"})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		sending := make(chan struct{})
		done := make(chan struct{})
		go func() {
			close(sending)
			select {
			case c.results <- Result{targetName: "a", outcome: OutcomeUnknownError}:
			case <-done:
			}
		}()
		<-sending
		time.Sleep(50 * time.Microsecond)
		c.GatherAndPresent(ctx)
		close(done)

		if !readHealth(t, c)["a"] {
			t.Fatalf("run %d: a probe cut off by the shutdown counted as a failure", i)
		}
	}
}

func TestCancelDuringProbesLeavesHealthAlone(t *testing.T) {
	var hits atomic.Int64
	hanging := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		<-r.Context().Done()
	}))
	t.Cleanup(hanging.Close)

	targets := make([]Target, 0, 8)
	for _, name := range strings.Split("abcdefgh", "") {
		targets = append(targets, Target{Name: name, URL: hanging.URL, ExpectedStatus: 200})
	}
	for i := range 20 {
		hits.Store(0)
		c := newHealthChecker(t, 1, targets...)
		stop := startSchedule(t, c)
		waitFor(t, "every probe is in flight", func() bool { return hits.Load() == int64(len(targets)) })
		stop()

		for name, healthy := range readHealth(t, c) {
			if !healthy {
				t.Fatalf("run %d: %q turned unhealthy because of the shutdown", i, name)
			}
		}
	}
}
