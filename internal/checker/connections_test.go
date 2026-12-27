package checker

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type connCounter struct {
	mu     sync.Mutex
	opened int
	open   map[net.Conn]struct{}
}

func (c *connCounter) track(conn net.Conn, state http.ConnState) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch state {
	case http.StateNew:
		c.opened++
		c.open[conn] = struct{}{}
	case http.StateClosed, http.StateHijacked:
		delete(c.open, conn)
	}
}

func (c *connCounter) counts() (opened, open int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.opened, len(c.open)
}

func (c *connCounter) allClosed(atLeast int) bool {
	deadline := time.Now().Add(2 * time.Second)
	for {
		if opened, open := c.counts(); opened >= atLeast && open == 0 {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(time.Millisecond)
	}
}

func (c *connCounter) requireAllClosed(t *testing.T, when string, atLeast int) {
	t.Helper()
	if !c.allClosed(atLeast) {
		opened, open := c.counts()
		t.Fatalf("%s: %d connections opened and %d still open, want at least %d opened and none open", when, opened, open, atLeast)
	}
}

func countingServer(t *testing.T, https bool, handler http.HandlerFunc) (*httptest.Server, *connCounter) {
	t.Helper()
	counter := &connCounter{open: map[net.Conn]struct{}{}}
	srv := httptest.NewUnstartedServer(handler)
	srv.Config.ConnState = counter.track
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	if https {
		srv.EnableHTTP2 = true
		srv.StartTLS()
	} else {
		srv.Start()
	}
	t.Cleanup(srv.Close)
	return srv, counter
}

func trust(t *testing.T, c *Checker, srv *httptest.Server) {
	t.Helper()
	if srv.TLS == nil {
		return
	}
	transport, ok := c.client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("the client uses a %T, want *http.Transport", c.client.Transport)
	}
	roots := srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	if transport.TLSClientConfig == nil {
		transport.TLSClientConfig = &tls.Config{}
	}
	transport.TLSClientConfig.RootCAs = roots
}

func answerEmpty(http.ResponseWriter, *http.Request) {}

func answerBody(w http.ResponseWriter, _ *http.Request) {
	io.WriteString(w, "hello")
}

func answerEndlessBody(w http.ResponseWriter, _ *http.Request) {
	chunk := make([]byte, 1024)
	for {
		if _, err := w.Write(chunk); err != nil {
			return
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
	}
}

func answerStalledBody(w http.ResponseWriter, r *http.Request) {
	io.WriteString(w, "hello")
	http.NewResponseController(w).Flush()
	<-r.Context().Done()
}

func answerNothing(_ http.ResponseWriter, r *http.Request) {
	<-r.Context().Done()
}

func TestEachProbeOpensAndClosesItsOwnConnection(t *testing.T) {
	tests := []struct {
		name     string
		handler  http.HandlerFunc
		https    bool
		timeout  time.Duration
		requests int
		want     Outcome
	}{
		{"empty body", answerEmpty, false, 5 * time.Second, 1, OutcomeOK},
		{"body", answerBody, false, 5 * time.Second, 1, OutcomeOK},
		{"endless body", answerEndlessBody, false, 5 * time.Second, 1, OutcomeOK},
		{"body that stalls", answerStalledBody, false, 5 * time.Second, 1, OutcomeOK},
		{"unexpected status", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}, false, 5 * time.Second, 1, OutcomeFail},
		{"redirect", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/end" {
				http.Redirect(w, r, "/end", http.StatusFound)
			}
		}, false, 5 * time.Second, 2, OutcomeOK},
		{"no answer in time", answerNothing, false, 500 * time.Millisecond, 1, OutcomeTimeout},
		{"https with an empty body and HTTP/2 on offer", answerEmpty, true, 5 * time.Second, 1, OutcomeOK},
		{"https with an endless body and HTTP/2 on offer", answerEndlessBody, true, 5 * time.Second, 1, OutcomeOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, conns := countingServer(t, tt.https, tt.handler)
			target := Target{Name: "a", URL: srv.URL, ExpectedStatus: http.StatusOK}
			c := newTestChecker(t, 1, tt.timeout, target)
			trust(t, c, srv)
			startWorkers(t, c, 1)

			for probe := 1; probe <= 3; probe++ {
				send(t, c, target)
				if r := receive(t, c, 3*time.Second); r.outcome != tt.want {
					t.Fatalf("probe %d: outcome = %s, want %s (error: %v)", probe, r.outcome, tt.want, r.errorData)
				}
				conns.requireAllClosed(t, fmt.Sprintf("after probe %d", probe), probe*tt.requests)
				if opened, _ := conns.counts(); opened != probe*tt.requests {
					t.Fatalf("%d connections opened after %d probes, want %d", opened, probe, probe*tt.requests)
				}
			}
		})
	}
}

func TestNewCheckerLeavesTheDefaultTransportAlone(t *testing.T) {
	c := newTestChecker(t, 1, time.Second, Target{Name: "a", URL: "http://localhost"})
	if c.client.Transport == http.DefaultTransport {
		t.Error("the checker shares http.DefaultTransport with the rest of the program")
	}
	if http.DefaultTransport.(*http.Transport).DisableKeepAlives {
		t.Error("creating a checker turned keep-alives off for the whole program")
	}
}

func TestScheduleLeavesNothingBehind(t *testing.T) {
	for run := range 5 {
		var hits, hanging atomic.Int64
		handlers := map[string]http.HandlerFunc{
			"/empty":   answerEmpty,
			"/body":    answerBody,
			"/endless": answerEndlessBody,
			"/stalled": answerStalledBody,
			"/hang": func(w http.ResponseWriter, r *http.Request) {
				hanging.Add(1)
				answerNothing(w, r)
			},
		}
		srv, conns := countingServer(t, false, func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			handlers[r.URL.Path](w, r)
		})
		var targets []Target
		for path := range handlers {
			targets = append(targets, Target{Name: path, URL: srv.URL + path, ExpectedStatus: http.StatusOK})
		}
		c := newHealthChecker(t, 1, targets...)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		done := make(chan string, 1)
		go func() {
			c.Schedule(ctx)
			buf := make([]byte, 1<<20)
			done <- string(buf[:runtime.Stack(buf, true)])
		}()
		waitFor(t, "a few rounds with one target hanging", func() bool { return hanging.Load() == 1 && hits.Load() > 20 })
		cancel()

		var stacks string
		select {
		case stacks = <-done:
		case <-time.After(3 * time.Second):
			t.Fatalf("run %d: Schedule did not return after cancel", run)
		}
		for _, frame := range []string{"checker.(*Checker).Check(", "checker.(*Checker).GatherAndPresent("} {
			if strings.Contains(stacks, frame) {
				t.Fatalf("run %d: a goroutine is still in %s) after Schedule returned", run, frame)
			}
		}
		conns.requireAllClosed(t, fmt.Sprintf("run %d, after Schedule returned", run), 1)
	}
}

func TestDurationEndsWhenTheHeadersArrive(t *testing.T) {
	const headersAfter = 100 * time.Millisecond
	tests := []struct {
		name   string
		status int
		body   http.HandlerFunc
		want   Outcome
	}{
		{"empty body", http.StatusOK, answerEmpty, OutcomeOK},
		{"body that stalls", http.StatusOK, answerStalledBody, OutcomeOK},
		{"endless body", http.StatusOK, answerEndlessBody, OutcomeOK},
		{"unexpected status with an endless body", http.StatusServiceUnavailable, answerEndlessBody, OutcomeFail},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := countingServer(t, false, func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(headersAfter)
				w.WriteHeader(tt.status)
				tt.body(w, r)
			})
			next := okServer(t)
			slow := Target{Name: "slow", URL: srv.URL, ExpectedStatus: http.StatusOK}
			c := newTestChecker(t, 1, 30*time.Second, slow)
			startWorkers(t, c, 1)

			start := time.Now()
			send(t, c, slow)
			r := receive(t, c, 5*time.Second)
			waited := time.Since(start)

			if r.outcome != tt.want || r.statusCode != tt.status || r.errorData != nil {
				t.Errorf("result = %s with status %d and error %v, want %s with status %d", r.outcome, r.statusCode, r.errorData, tt.want, tt.status)
			}
			if r.duration < headersAfter || r.duration > waited {
				t.Errorf("duration = %s, want at least the %s until the headers and at most the %s until the result", r.duration, headersAfter, waited)
			}

			send(t, c, Target{Name: "next", URL: next.URL, ExpectedStatus: http.StatusOK})
			if r := receive(t, c, 5*time.Second); r.targetName != "next" || r.outcome != OutcomeOK {
				t.Errorf("the next probe gave %s for %q, want OK", r.outcome, r.targetName)
			}
		})
	}
}
