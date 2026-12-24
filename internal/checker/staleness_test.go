package checker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mihavo/gct/internal/config"
)

type fakeClock struct {
	base   time.Time
	offset atomic.Int64
}

func (f *fakeClock) now() time.Time {
	return f.base.Add(time.Duration(f.offset.Load()))
}

func (f *fakeClock) set(offset time.Duration) {
	f.offset.Store(int64(offset))
}

func newClockedChecker(t *testing.T, timeout, interval time.Duration, targets ...Target) (*Checker, *fakeClock) {
	t.Helper()
	c, err := NewChecker(config.CheckerConfig{
		Server:           config.ServerConfig{ListenAddress: "127.0.0.1", Port: 1},
		Interval:         interval,
		Timeout:          timeout,
		Workers:          len(targets),
		FailureThreshold: 1,
		Targets:          targets,
	})
	if err != nil {
		t.Fatalf("NewChecker: %v", err)
	}
	c.Out = io.Discard
	clock := &fakeClock{base: c.health.Load().resultAt}
	c.now = clock.now
	return c, clock
}

func requireStatus(t *testing.T, c *Checker, when string, want int) {
	t.Helper()
	if got := request(c, http.MethodGet, "/health").Code; got != want {
		t.Fatalf("%s: GET /health = %d, want %d", when, got, want)
	}
}

func TestHealthExpiresJustPastTheLimit(t *testing.T) {
	tests := []struct {
		name     string
		timeout  time.Duration
		interval time.Duration
		limit    time.Duration
	}{
		{"timeout longer than the interval", 7 * time.Second, 2 * time.Second, 13 * time.Second},
		{"interval longer than the timeout", time.Second, 5 * time.Second, 16 * time.Second},
		{"compose settings", 10 * time.Second, 2 * time.Second, 16 * time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, clock := newClockedChecker(t, tt.timeout, tt.interval, Target{Name: "a", URL: "http://localhost"})
			requireStatus(t, c, "at the start", http.StatusOK)
			clock.set(tt.limit)
			requireStatus(t, c, "at the limit without a result", http.StatusOK)
			clock.set(tt.limit + 1)
			requireStatus(t, c, "just past the limit without a result", http.StatusServiceUnavailable)

			startGatherer(t, c)
			var last time.Duration
			for range 3 {
				last += tt.limit
				clock.set(last)
				report(t, c, "a", OutcomeOK)
				clock.set(last + tt.limit)
				requireStatus(t, c, "at the limit after a result", http.StatusOK)
				clock.set(last + tt.limit + 1)
				requireStatus(t, c, "just past the limit after a result", http.StatusServiceUnavailable)
			}
			clock.set(last + 1000*tt.limit)
			requireStatus(t, c, "long past the limit", http.StatusServiceUnavailable)
		})
	}
}

func TestHealthAgeStartsWhenTheCheckerIsCreated(t *testing.T) {
	before := time.Now()
	c := newHealthChecker(t, 0, Target{Name: "a", URL: "http://localhost"})
	after := time.Now()

	if got := c.health.Load().resultAt; got.Before(before) || got.After(after) {
		t.Fatalf("the age counts from %s, want a time between %s and %s", got, before, after)
	}
	if got := c.now(); got.Before(after) || got.After(time.Now()) {
		t.Fatalf("the default clock says %s, want the current time", got)
	}
}

func TestAnyNextResultBringsHealthBack(t *testing.T) {
	const (
		bothUp = `{"targets":[{"name":"a","healthy":true},{"name":"b","healthy":true}]}`
		bDown  = `{"targets":[{"name":"a","healthy":true},{"name":"b","healthy":false}]}`
	)
	tests := []struct {
		name    string
		before  []Outcome
		outcome Outcome
		want    string
	}{
		{"first result is good", nil, OutcomeOK, bothUp},
		{"first result is a failure", nil, OutcomeTimeout, bDown},
		{"good again", []Outcome{OutcomeOK}, OutcomeOK, bothUp},
		{"failed again", []Outcome{OutcomeFail}, OutcomeUnreachable, bDown},
		{"healed", []Outcome{OutcomeFail}, OutcomeOK, bothUp},
		{"broken", []Outcome{OutcomeOK}, OutcomeUnknownError, bDown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, clock := newClockedChecker(t, 7*time.Second, 2*time.Second,
				Target{Name: "a", URL: "http://localhost/a"},
				Target{Name: "b", URL: "http://localhost/b"},
			)
			startGatherer(t, c)
			for _, outcome := range tt.before {
				report(t, c, "b", outcome)
			}
			clock.set(time.Hour)
			requireStatus(t, c, "an hour without results", http.StatusServiceUnavailable)

			report(t, c, "b", tt.outcome)
			rec := request(c, http.MethodGet, "/health")
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /health = %d after a new result, want 200", rec.Code)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tt.want {
				t.Fatalf("body = %s\nwant   %s", got, tt.want)
			}
		})
	}
}

func TestExpiredHealthAnswerCarriesOnlyAnError(t *testing.T) {
	c, clock := newClockedChecker(t, 7*time.Second, 2*time.Second,
		Target{Name: "zulu", URL: "http://backend.internal:81/secret", ExpectedStatus: 204},
		Target{Name: "alpha", URL: "http://localhost"},
	)
	startGatherer(t, c)
	select {
	case c.results <- Result{targetName: "zulu", errorData: errors.New("dial tcp backend.internal:81: refused"), outcome: OutcomeUnreachable}:
		<-c.busy
	case <-time.After(2 * time.Second):
		t.Fatal("the gatherer did not take the result")
	}
	clock.set(time.Hour)

	rec := request(c, http.MethodGet, "/health")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if got := rec.Result().Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding %q: %v", rec.Body, err)
	}
	if message, ok := body["error"].(string); !ok || message == "" || len(body) != 1 {
		t.Errorf("body = %s, want only an error text", rec.Body)
	}
	for _, leak := range []string{"zulu", "alpha", "backend", "localhost", "refused", "targets", "healthy", "204"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("body %s names %q", rec.Body, leak)
		}
	}
}

func TestResultsAfterCancelDoNotRenewHealth(t *testing.T) {
	taken := 0
	for i := range 200 {
		c, clock := newClockedChecker(t, 7*time.Second, 2*time.Second, Target{Name: "a", URL: "http://localhost"})
		clock.set(time.Hour)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		stopped := make(chan struct{})
		sent := make(chan bool)
		go func() {
			select {
			case c.results <- Result{targetName: "a", outcome: OutcomeOK}:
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

		if got := request(c, http.MethodGet, "/health").Code; got != http.StatusServiceUnavailable {
			t.Fatalf("run %d: GET /health = %d, a result after the cancel renewed it", i, got)
		}
	}
	if taken == 0 {
		t.Fatal("the gatherer never took a result after the cancel, so nothing was tested")
	}
}

type blockingOutput struct {
	armed   atomic.Bool
	entered chan struct{}
	release chan struct{}
}

func (b *blockingOutput) Write(p []byte) (int, error) {
	if b.armed.Load() {
		select {
		case b.entered <- struct{}{}:
		default:
		}
		<-b.release
	}
	return len(p), nil
}

func TestBlockedOutputTurnsHealthInto503UntilItIsReleased(t *testing.T) {
	var hits atomic.Int64
	var down atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if down.Load() {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	t.Cleanup(srv.Close)

	c := newHealthChecker(t, 1, Target{Name: "a", URL: srv.URL, ExpectedStatus: 200})
	c.Config.Timeout = 300 * time.Millisecond
	c.Config.Interval = 50 * time.Millisecond
	const limit = 450 * time.Millisecond
	out := &blockingOutput{entered: make(chan struct{}, 1), release: make(chan struct{})}
	release := sync.OnceFunc(func() { close(out.release) })
	c.Out = out
	startSchedule(t, c)
	t.Cleanup(release)

	waitFor(t, "a few probes", func() bool { return hits.Load() >= 3 })
	out.armed.Store(true)
	awaitProbe(t, out.entered)
	down.Store(true)
	lastResult := c.health.Load().resultAt

	waitFor(t, "health answers 503", func() bool {
		asked := time.Now()
		code := request(c, http.MethodGet, "/health").Code
		answered := time.Now()
		switch code {
		case http.StatusOK:
			if age := asked.Sub(lastResult); age > limit {
				t.Fatalf("200 although the last result is %s old, the limit is %s", age, limit)
			}
			return false
		case http.StatusServiceUnavailable:
			if age := answered.Sub(lastResult); age <= limit {
				t.Fatalf("503 although the last result is only %s old, the limit is %s", age, limit)
			}
			return true
		default:
			t.Fatalf("GET /health = %d", code)
			return false
		}
	})

	release()
	waitFor(t, "health answers 200 and shows the target that went down", func() bool {
		rec := request(c, http.MethodGet, "/health")
		return rec.Code == http.StatusOK && strings.Contains(rec.Body.String(), `"healthy":false`)
	})
}

type hangingTransport struct {
	timeouts atomic.Int64
}

func (h *hangingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	if errors.Is(r.Context().Err(), context.DeadlineExceeded) {
		h.timeouts.Add(1)
	}
	return nil, r.Context().Err()
}

func TestHangingTargetsNeverExpireHealth(t *testing.T) {
	tests := []struct {
		name     string
		timeout  time.Duration
		interval time.Duration
		workers  int
		targets  string
	}{
		{"one target, timeout longer than the interval", 10 * time.Second, 2 * time.Second, 1, "a"},
		{"one target, interval longer than the timeout", time.Second, 5 * time.Second, 1, "a"},
		{"one target, timeout just past an interval", 2*time.Second + time.Millisecond, 2 * time.Second, 1, "a"},
		{"more targets than workers", 10 * time.Second, 2 * time.Second, 4, "abcdef"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var targets []Target
				for _, name := range strings.Split(tt.targets, "") {
					targets = append(targets, Target{Name: name, URL: "http://hanging.internal/", ExpectedStatus: 200})
				}
				c := newHealthChecker(t, 0, targets...)
				c.Config.Timeout = tt.timeout
				c.Config.Interval = tt.interval
				c.Config.Workers = tt.workers
				transport := &hangingTransport{}
				c.client.Transport = transport

				ctx, cancel := context.WithCancel(t.Context())
				done := make(chan struct{})
				go func() {
					defer close(done)
					c.Schedule(ctx)
				}()

				start := time.Now()
				for time.Since(start) < 5*time.Minute {
					if got := request(c, http.MethodGet, "/health").Code; got != http.StatusOK {
						t.Errorf("GET /health = %d after %s of normal probing", got, time.Since(start))
						break
					}
					time.Sleep(50 * time.Millisecond)
				}
				if got := transport.timeouts.Load(); got < 10 {
					t.Errorf("%d probes timed out, want at least 10", got)
				}
				for name, healthy := range readHealth(t, c) {
					if healthy {
						t.Errorf("%q is healthy although every probe timed out", name)
					}
				}
				cancel()
				<-done
			})
		})
	}
}

type countingOutput struct {
	writes atomic.Int64
}

func (o *countingOutput) Write(p []byte) (int, error) {
	o.writes.Add(1)
	return len(p), nil
}

func TestPrintingTheTableDoesNotRenewHealth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newHealthChecker(t, 0, Target{Name: "a", URL: "http://localhost"})
		c.Config.Timeout = 7 * time.Second
		c.Config.Interval = 2 * time.Second
		out := &countingOutput{}
		c.Out = out
		startGatherer(t, c)

		time.Sleep(13 * time.Second)
		synctest.Wait()
		requireStatus(t, c, "at the limit", http.StatusOK)
		time.Sleep(1)
		requireStatus(t, c, "just past the limit", http.StatusServiceUnavailable)
		if got := out.writes.Load(); got < 6 {
			t.Errorf("%d writes to the output, want at least one for each of the 6 tables", got)
		}
	})
}
