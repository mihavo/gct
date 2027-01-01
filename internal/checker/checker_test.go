package checker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mihavo/gct/internal/config"
)

func newTestChecker(t *testing.T, workers int, timeout time.Duration, targets ...Target) *Checker {
	t.Helper()
	c, err := NewChecker(config.CheckerConfig{
		History:  config.HistoryConfig{Path: filepath.Join(t.TempDir(), "history.db")},
		Interval: 20 * time.Millisecond,
		Timeout:  timeout,
		Workers:  workers,
		Targets:  targets,
	})
	if err != nil {
		t.Fatalf("NewChecker: %v", err)
	}
	return c
}

func startWorkers(t *testing.T, c *Checker, workers int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() { c.Check(ctx) })
	}
	t.Cleanup(func() {
		cancel()
		wg.Wait()
	})
}

func send(t *testing.T, c *Checker, target Target) {
	t.Helper()
	select {
	case c.targets <- target:
	case <-time.After(2 * time.Second):
		t.Fatalf("no worker took target %q", target.Name)
	}
}

func receive(t *testing.T, c *Checker, within time.Duration) Result {
	t.Helper()
	select {
	case r := <-c.results:
		return r
	case <-time.After(within):
		t.Fatalf("no result within %s", within)
		return Result{}
	}
}

func blockingServer(t *testing.T) *httptest.Server {
	t.Helper()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	return srv
}

func TestNewCheckerValidation(t *testing.T) {
	valid := config.CheckerConfig{
		Interval: time.Second,
		Timeout:  time.Second,
		Workers:  2,
		Targets: []Target{
			{Name: "a", URL: "http://localhost/a", ExpectedStatus: 200},
			{Name: "b", URL: "http://localhost/b", ExpectedStatus: 200},
		},
	}

	tests := []struct {
		name    string
		mutate  func(*config.CheckerConfig)
		wantErr string
	}{
		{"valid", func(*config.CheckerConfig) {}, ""},
		{"no targets", func(c *config.CheckerConfig) { c.Targets = nil }, "targets"},
		{"zero workers", func(c *config.CheckerConfig) { c.Workers = 0 }, "workers"},
		{"zero interval", func(c *config.CheckerConfig) { c.Interval = 0 }, "interval"},
		{"negative interval", func(c *config.CheckerConfig) { c.Interval = -time.Second }, "interval"},
		{"zero timeout", func(c *config.CheckerConfig) { c.Timeout = 0 }, "timeout"},
		{"duplicate names", func(c *config.CheckerConfig) { c.Targets[1].Name = "a" }, "duplicate"},
		{"duplicate names after a unique one", func(c *config.CheckerConfig) {
			c.Targets = append(c.Targets, Target{Name: "b", URL: "http://localhost/c", ExpectedStatus: 200})
		}, `duplicate target name "b"`},
		{"same URL twice", func(c *config.CheckerConfig) { c.Targets[1].URL = c.Targets[0].URL }, ""},
		{"name that isn't valid UTF-8", func(c *config.CheckerConfig) { c.Targets[1].Name = "b\xffc" }, `target 2: name "b\xffc" must be valid utf-8`},
		{"name with a character that is cut off", func(c *config.CheckerConfig) { c.Targets[0].Name = "a\xe2\x82" }, `target 1: name "a\xe2\x82" must be valid utf-8`},
		{"name with the replacement character", func(c *config.CheckerConfig) { c.Targets[1].Name = "b\ufffd" }, ""},
		{"first target without a name", func(c *config.CheckerConfig) { c.Targets[0].Name = "" }, "target 1: name must not be empty"},
		{"middle target without a name", func(c *config.CheckerConfig) {
			c.Targets = append(c.Targets, Target{Name: "c", URL: "http://localhost/c", ExpectedStatus: 200})
			c.Targets[1].Name = ""
		}, "target 2: name must not be empty"},
		{"last target without a name", func(c *config.CheckerConfig) {
			c.Targets = append(c.Targets, Target{URL: "http://localhost/c", ExpectedStatus: 200})
		}, "target 3: name must not be empty"},
		{"only target without a name", func(c *config.CheckerConfig) { c.Targets = []Target{{URL: "http://localhost/a"}} }, "target 1: name must not be empty"},
		{"two targets without a name", func(c *config.CheckerConfig) {
			c.Targets[0].Name = ""
			c.Targets[1].Name = ""
		}, "target 1: name must not be empty"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid
			cfg.Targets = append([]Target(nil), valid.Targets...)
			tt.mutate(&cfg)

			c, err := NewChecker(cfg)
			if tt.wantErr == "" {
				if err != nil || c == nil {
					t.Fatalf("want a checker, got %v, %v", c, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("want an error mentioning %q, got none", tt.wantErr)
			}
			if !strings.Contains(strings.ToLower(err.Error()), tt.wantErr) {
				t.Fatalf("error %q does not mention %q", err, tt.wantErr)
			}
		})
	}
}

func TestMissingNameErrorKeepsTheURLOut(t *testing.T) {
	secret := url.URL{
		Scheme: "http",
		User:   url.UserPassword("probe-user", "probe-password"),
		Host:   "private-host:8081",
		Path:   "/private-path",
	}
	_, err := NewChecker(config.CheckerConfig{
		Interval: time.Second,
		Timeout:  time.Second,
		Workers:  1,
		Targets: []Target{
			{Name: "a", URL: "http://localhost/a", ExpectedStatus: 200},
			{URL: secret.String(), ExpectedStatus: 200},
		},
	})
	if err == nil {
		t.Fatal("want an error, got none")
	}
	for _, part := range []string{"probe-user", "probe-password", "private-host", "8081", "private-path", "http"} {
		if strings.Contains(err.Error(), part) {
			t.Errorf("error %q contains %q from the target's URL", err, part)
		}
	}
}

func TestNamesFromAConfigFile(t *testing.T) {
	const missing = "target 2: name must not be empty"
	tests := []struct {
		name    string
		target  string
		wantErr string
	}{
		{"key missing", "{url: 'http://localhost/b'}", missing},
		{"empty text", "{name: \"\", url: 'http://localhost/b'}", missing},
		{"nothing after the key", "\n    name:\n    url: 'http://localhost/b'", missing},
		{"tilde", "\n    name: ~\n    url: 'http://localhost/b'", missing},
		{"null", "\n    name: null\n    url: 'http://localhost/b'", missing},
		{"empty block text", "\n    name: |\n    url: 'http://localhost/b'", missing},
		{"key in capitals", "{NAME: b, url: 'http://localhost/b'}", missing},
		{"empty list item", "", missing},
		{"tilde in quotes", "{name: \"~\", url: 'http://localhost/b'}", ""},
		{"zero", "{name: 0, url: 'http://localhost/b'}", ""},
		{"line break", "{name: \"b\\nc\", url: 'http://localhost/b'}", `target 2: name "b\nc" must not contain control characters`},
		{"line break at the end of block text", "\n    name: |\n      b\n    url: 'http://localhost/b'", `target 2: name "b\n" must not contain control characters`},
		{"tab", "{name: \"b\\tc\", url: 'http://localhost/b'}", `target 2: name "b\tc" must not contain control characters`},
		{"escape character", "{name: \"b\\e[31m\", url: 'http://localhost/b'}", `target 2: name "b\x1b[31m" must not contain control characters`},
		{"delete character", "{name: \"b\\x7f\", url: 'http://localhost/b'}", `target 2: name "b\x7f" must not contain control characters`},
		{"control character above ASCII", "{name: \"b\\u0085c\", url: 'http://localhost/b'}", `target 2: name "b\u0085c" must not contain control characters`},
		{"binary value that isn't valid UTF-8", "{name: !!binary /w==, url: 'http://localhost/b'}", `target 2: name "\xff" must be valid UTF-8`},
		{"binary value that is valid UTF-8", "{name: !!binary Yg==, url: 'http://localhost/b'}", ""},
		{"spaces", "{name: 'b and c', url: 'http://localhost/b'}", ""},
		{"letters of other languages", "{name: 'πληρωμές 支払い é', url: 'http://localhost/b'}", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "checker.yml")
			content := "interval: 1s\ntimeout: 1s\nworkers: 1\ntargets:\n  - {name: a, url: 'http://localhost/a'}\n  - " + tt.target + "\n"
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatalf("writing config: %v", err)
			}
			cfg, err := config.LoadYAML[config.CheckerConfig](path)
			if err != nil {
				t.Fatalf("LoadYAML: %v", err)
			}
			if len(cfg.Targets) != 2 {
				t.Fatalf("loaded %d targets, want 2", len(cfg.Targets))
			}

			_, err = NewChecker(*cfg)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != tt.wantErr {
				t.Errorf("error = %q, want %q", got, tt.wantErr)
			}
		})
	}
}

func TestShippedConfigsAreAccepted(t *testing.T) {
	for _, dir := range []string{"configs", filepath.Join("examples", "compose")} {
		t.Run(dir, func(t *testing.T) {
			cfg, err := config.LoadYAML[config.CheckerConfig](filepath.Join("..", "..", dir, "checker.yml"))
			if err != nil {
				t.Fatalf("LoadYAML: %v", err)
			}
			if _, err := NewChecker(*cfg); err != nil {
				t.Errorf("NewChecker: %v", err)
			}
		})
	}
}

func TestCheckClassifiesOutcomes(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(ok.Close)

	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(broken.Close)

	dropping := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	}))
	t.Cleanup(dropping.Close)

	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closed.URL
	closed.Close()

	hanging := blockingServer(t)

	tests := []struct {
		name   string
		url    string
		expect int
		want   Outcome
	}{
		{"expected status", ok.URL, 200, OutcomeOK},
		{"unexpected status", broken.URL, 200, OutcomeFail},
		{"connection dropped", dropping.URL, 200, OutcomeUnknownError},
		{"nothing listening", closedURL, 200, OutcomeUnreachable},
		{"no response in time", hanging.URL, 200, OutcomeTimeout},
		{"malformed url", "http://exa mple.com", 200, OutcomeInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := Target{Name: "t", URL: tt.url, ExpectedStatus: tt.expect}
			c := newTestChecker(t, 1, 200*time.Millisecond, target)
			startWorkers(t, c, 1)

			send(t, c, target)
			r := receive(t, c, 3*time.Second)

			if r.outcome != tt.want {
				t.Fatalf("outcome = %s, want %s (error: %v)", r.outcome, tt.want, r.errorData)
			}
			if r.targetName != "t" {
				t.Fatalf("targetName = %q, want %q", r.targetName, "t")
			}
		})
	}
}

func TestInvalidTargetKeepsWorkerAlive(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(ok.Close)

	bad := Target{Name: "bad", URL: "http://exa mple.com", ExpectedStatus: 200}
	good := Target{Name: "good", URL: ok.URL, ExpectedStatus: 200}
	c := newTestChecker(t, 1, time.Second, bad, good)
	startWorkers(t, c, 1)

	for i := range 3 {
		send(t, c, bad)
		if r := receive(t, c, 2*time.Second); r.outcome != OutcomeInvalid {
			t.Fatalf("round %d: outcome = %s, want %s", i, r.outcome, OutcomeInvalid)
		}
	}

	send(t, c, good)
	if r := receive(t, c, 2*time.Second); r.outcome != OutcomeOK {
		t.Fatalf("outcome = %s, want %s", r.outcome, OutcomeOK)
	}
}

func TestHangingTargetDoesNotDelayOthers(t *testing.T) {
	hanging := blockingServer(t)
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(fast.Close)

	targets := []Target{
		{Name: "hang", URL: hanging.URL, ExpectedStatus: 200},
		{Name: "a", URL: fast.URL, ExpectedStatus: 200},
		{Name: "b", URL: fast.URL, ExpectedStatus: 200},
	}
	c := newTestChecker(t, 3, 5*time.Second, targets...)
	startWorkers(t, c, 3)

	start := time.Now()
	for _, target := range targets {
		send(t, c, target)
	}

	got := map[string]Outcome{}
	for len(got) < 2 {
		r := receive(t, c, time.Second)
		got[r.targetName] = r.outcome
	}

	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("fast targets took %s while another target hung", elapsed)
	}
	for _, name := range []string{"a", "b"} {
		if got[name] != OutcomeOK {
			t.Fatalf("%s outcome = %s, want %s", name, got[name], OutcomeOK)
		}
	}
	if _, finished := got["hang"]; finished {
		t.Fatal("hanging target finished before its timeout")
	}
}

func TestScheduleKeepsCheckingWhileOneTargetHangs(t *testing.T) {
	var hangHits, fastHits atomic.Int64
	hangCounter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hangHits.Add(1)
		<-r.Context().Done()
	}))
	t.Cleanup(hangCounter.Close)

	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fastHits.Add(1)
	}))
	t.Cleanup(fast.Close)

	c := newTestChecker(t, 2, 5*time.Second,
		Target{Name: "hang", URL: hangCounter.URL, ExpectedStatus: 200},
		Target{Name: "fast", URL: fast.URL, ExpectedStatus: 200},
	)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Schedule(ctx)
	}()

	time.Sleep(600 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Schedule did not return after cancel")
	}

	if got := fastHits.Load(); got < 5 {
		t.Fatalf("fast target checked %d times, want at least 5", got)
	}
	if got := hangHits.Load(); got != 1 {
		t.Fatalf("hanging target requested %d times, want 1 while it is in flight", got)
	}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestScheduleWritesTheTableToTheConfiguredOutput(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	c := newTestChecker(t, 2, time.Second, Target{Name: "alpha", URL: srv.URL, ExpectedStatus: http.StatusOK})
	out := &lockedBuffer{}
	c.Out = out

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Schedule(ctx)
	}()

	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(out.String(), "alpha") || !strings.Contains(out.String(), "OK") {
		if time.Now().After(deadline) {
			cancel()
			<-done
			t.Fatalf("table never reached the configured output, got:\n%s", out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Schedule did not stop after cancel")
	}

	if strings.Contains(out.String(), "\x1b[") {
		t.Errorf("output contains terminal escape codes although it is not a terminal:\n%q", out.String())
	}
}

func TestNewCheckerDefaultsOutputToStdout(t *testing.T) {
	c := newTestChecker(t, 1, time.Second, Target{Name: "alpha", URL: "http://localhost", ExpectedStatus: http.StatusOK})
	if c.Out != os.Stdout {
		t.Errorf("Out = %v, want os.Stdout", c.Out)
	}
}

func TestScheduleStopsCleanlyMidRequest(t *testing.T) {
	hanging := blockingServer(t)
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Millisecond)
	}))
	t.Cleanup(fast.Close)

	for i := range 20 {
		c := newTestChecker(t, 4, 5*time.Second,
			Target{Name: "hang", URL: hanging.URL, ExpectedStatus: 200},
			Target{Name: "a", URL: fast.URL, ExpectedStatus: 200},
			Target{Name: "b", URL: fast.URL, ExpectedStatus: 200},
		)

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			c.Schedule(ctx)
		}()

		time.Sleep(time.Duration(30+i*3) * time.Millisecond)
		cancel()

		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatalf("run %d: Schedule did not return after cancel", i)
		}
	}
}
