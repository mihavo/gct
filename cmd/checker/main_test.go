package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mihavo/gct/internal/checker"
	"github.com/mihavo/gct/internal/config"
)

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("finding a free port: %v", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func newChecker(t *testing.T, port int, targets ...config.TargetConfig) *checker.Checker {
	t.Helper()
	c, err := checker.NewChecker(config.CheckerConfig{
		Server:   config.ServerConfig{ListenAddress: "127.0.0.1", Port: port},
		Interval: 10 * time.Millisecond,
		Timeout:  30 * time.Second,
		Workers:  len(targets),
		Targets:  targets,
	})
	if err != nil {
		t.Fatalf("NewChecker: %v", err)
	}
	c.Out = io.Discard
	return c
}

func countingServer(t *testing.T) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	hits := new(atomic.Int64)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	t.Cleanup(srv.Close)
	return srv, hits
}

func hangingServer(t *testing.T) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	hits := new(atomic.Int64)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	return srv, hits
}

func startRun(t *testing.T, c *checker.Checker) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- run(ctx, c) }()
	return cancel, done
}

func waitRun(t *testing.T, done <-chan error, within time.Duration) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(within):
		t.Fatalf("run did not return within %s", within)
		return nil
	}
}

func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting: %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func getHealth(addr string) (map[string]bool, error) {
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Get("http://" + addr + "/health")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	var body struct {
		Targets []struct {
			Name    string `json:"name"`
			Healthy bool   `json:"healthy"`
		} `json:"targets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	got := make(map[string]bool, len(body.Targets))
	for _, target := range body.Targets {
		got[target.Name] = target.Healthy
	}
	return got, nil
}

func goroutinesMatching(parts ...string) []string {
	buf := make([]byte, 4<<20)
	buf = buf[:runtime.Stack(buf, true)]
	var matching []string
	for i, stack := range strings.Split(string(buf), "\n\n") {
		if i == 0 {
			continue
		}
		for _, part := range parts {
			if strings.Contains(stack, part) {
				matching = append(matching, stack)
				break
			}
		}
	}
	return matching
}

func requireNoGoroutines(t *testing.T) {
	t.Helper()
	if left := goroutinesMatching("checker.(*Checker).Schedule("); len(left) != 0 {
		t.Fatalf("run returned before Schedule did:\n%s", strings.Join(left, "\n\n"))
	}
	parts := []string{"gct/internal/checker.", "gct/internal/serve.", "cmd/checker.run"}
	deadline := time.Now().Add(2 * time.Second)
	for {
		left := goroutinesMatching(parts...)
		if len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d goroutines still run after run returned:\n%s", len(left), strings.Join(left, "\n\n"))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestRunServesHealthAndStopsWithAProbeInFlight(t *testing.T) {
	good, goodHits := countingServer(t)
	hanging, hangingHits := hangingServer(t)
	c := newChecker(t, freePort(t),
		config.TargetConfig{Name: "good", URL: good.URL, ExpectedStatus: 200},
		config.TargetConfig{Name: "bad", URL: good.URL, ExpectedStatus: 500},
		config.TargetConfig{Name: "hang", URL: hanging.URL, ExpectedStatus: 200},
	)
	cancel, done := startRun(t, c)

	waitFor(t, "health shows the bad target", func() bool {
		got, err := getHealth(c.Server.Addr)
		return err == nil && got["good"] && !got["bad"] && got["hang"]
	})
	waitFor(t, "a probe is in flight", func() bool { return hangingHits.Load() == 1 })

	cancel()
	if err := waitRun(t, done, 3*time.Second); err != nil {
		t.Fatalf("run = %v, want nil after a cancel", err)
	}
	requireNoGoroutines(t)

	after := goodHits.Load()
	time.Sleep(100 * time.Millisecond)
	if got := goodHits.Load(); got != after {
		t.Fatalf("%d probes after run returned", got-after)
	}
	if got, err := getHealth(c.Server.Addr); err == nil {
		t.Fatalf("health still answers %v after run returned", got)
	}
}

func TestRunKeepsProbingAndStopsWithStuckClients(t *testing.T) {
	good, hits := countingServer(t)
	hanging, hangingHits := hangingServer(t)
	long := strings.Repeat("x", 64<<10)
	c := newChecker(t, freePort(t),
		config.TargetConfig{Name: "good", URL: good.URL, ExpectedStatus: 200},
		config.TargetConfig{Name: "hang", URL: hanging.URL, ExpectedStatus: 200},
		config.TargetConfig{Name: long, URL: good.URL, ExpectedStatus: 200},
	)
	cancel, done := startRun(t, c)
	waitFor(t, "the server is up", func() bool {
		_, err := getHealth(c.Server.Addr)
		return err == nil
	})

	complete := "GET /health HTTP/1.1\r\nHost: checker\r\n\r\n"
	for _, sent := range []string{
		"",
		"GET /health HT",
		"GET /health HTTP/1.1\r\nHost: checker\r\n",
		complete,
		strings.Repeat(complete, 1000),
		strings.Repeat(complete, 1000),
		"GET /health HTTP/1.1\r\nHost: checker\r\nContent-Length: 1000\r\n\r\nhalf",
	} {
		conn, err := net.Dial("tcp", c.Server.Addr)
		if err != nil {
			t.Fatalf("connecting: %v", err)
		}
		t.Cleanup(func() { conn.Close() })
		go io.WriteString(conn, sent)
	}
	waitFor(t, "two answers are stuck in a write", func() bool {
		return len(goroutinesMatching("checker.(*Checker).handleHealth")) >= 2
	})

	before := hits.Load()
	waitFor(t, "40 more probes while clients are stuck", func() bool { return hits.Load() >= before+40 })
	waitFor(t, "a probe is in flight", func() bool { return hangingHits.Load() >= 1 })
	if left := goroutinesMatching("checker.(*Checker).handleHealth"); len(left) == 0 {
		t.Fatal("no client was stuck while the probes ran")
	}

	cancel()
	if err := waitRun(t, done, shutdownTimeout); err != nil {
		t.Fatalf("run = %v, want nil although clients are stuck", err)
	}
	requireNoGoroutines(t)
}

func TestRunFailsAndStopsProbingWhenThePortIsTaken(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("occupying a port: %v", err)
	}
	defer taken.Close()

	good, hits := countingServer(t)
	hanging, _ := hangingServer(t)
	c := newChecker(t, taken.Addr().(*net.TCPAddr).Port,
		config.TargetConfig{Name: "good", URL: good.URL, ExpectedStatus: 200},
		config.TargetConfig{Name: "hang", URL: hanging.URL, ExpectedStatus: 200},
	)
	_, done := startRun(t, c)

	err = waitRun(t, done, 3*time.Second)
	if err == nil {
		t.Fatal("run = nil, want the listen error")
	}
	if !strings.Contains(err.Error(), c.Server.Addr) {
		t.Errorf("error %q does not name the address %s", err, c.Server.Addr)
	}
	requireNoGoroutines(t)

	after := hits.Load()
	time.Sleep(100 * time.Millisecond)
	if got := hits.Load(); got != after {
		t.Fatalf("%d probes after run returned", got-after)
	}
}

func TestRunStopsProbingWhenTheServerDiesLater(t *testing.T) {
	hanging, hits := hangingServer(t)
	c := newChecker(t, freePort(t), config.TargetConfig{Name: "hang", URL: hanging.URL, ExpectedStatus: 200})
	_, done := startRun(t, c)
	waitFor(t, "health is served during a probe", func() bool {
		_, err := getHealth(c.Server.Addr)
		return err == nil && hits.Load() == 1
	})

	if err := c.Server.Close(); err != nil {
		t.Fatalf("closing the server: %v", err)
	}
	if err := waitRun(t, done, 3*time.Second); err == nil {
		t.Fatal("run = nil, want an error after the server died")
	}
	requireNoGoroutines(t)
}

type slowOutput struct {
	started  chan struct{}
	finished atomic.Bool
}

func (o *slowOutput) Write(p []byte) (int, error) {
	select {
	case o.started <- struct{}{}:
		time.Sleep(300 * time.Millisecond)
		o.finished.Store(true)
	default:
	}
	return len(p), nil
}

func TestRunWaitsForTheSchedulerToStop(t *testing.T) {
	good, _ := countingServer(t)
	c := newChecker(t, freePort(t), config.TargetConfig{Name: "good", URL: good.URL, ExpectedStatus: 200})
	out := &slowOutput{started: make(chan struct{})}
	c.Out = out
	cancel, done := startRun(t, c)
	waitFor(t, "the server is up", func() bool {
		_, err := getHealth(c.Server.Addr)
		return err == nil
	})

	select {
	case <-out.started:
	case <-time.After(3 * time.Second):
		t.Fatal("no table was written")
	}
	cancel()
	if err := waitRun(t, done, 3*time.Second); err != nil {
		t.Fatalf("run = %v, want nil", err)
	}
	if !out.finished.Load() {
		t.Fatal("run returned while the scheduler was still writing its table")
	}
	requireNoGoroutines(t)
}

func TestRunWithoutAPortOnlyProbes(t *testing.T) {
	good, hits := countingServer(t)
	c := newChecker(t, 0, config.TargetConfig{Name: "good", URL: good.URL, ExpectedStatus: 200})
	if c.Server != nil {
		t.Fatalf("a server exists at %q without a port", c.Server.Addr)
	}
	cancel, done := startRun(t, c)

	waitFor(t, "ten probes", func() bool { return hits.Load() >= 10 })
	if serving := goroutinesMatching("gct/internal/serve."); len(serving) != 0 {
		t.Errorf("a server runs without a port:\n%s", strings.Join(serving, "\n\n"))
	}
	select {
	case err := <-done:
		t.Fatalf("run returned %v before the cancel", err)
	default:
	}

	cancel()
	if err := waitRun(t, done, 3*time.Second); err != nil {
		t.Fatalf("run = %v, want nil", err)
	}
	requireNoGoroutines(t)
}
