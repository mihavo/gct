package checker

import (
	"context"
	"crypto/tls"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestHandshakeThatEndsAfterItsProbeLeavesNoConnection(t *testing.T) {
	tests := []struct {
		name       string
		stopListen bool
		want       Outcome
		wantOpened int
	}{
		{"the target still listens", false, OutcomeOK, 2},
		{"the target stopped listening", true, OutcomeUnreachable, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, conns := countingServer(t, true, answerEmpty)
			target := Target{Name: "a", URL: srv.URL, ExpectedStatus: http.StatusOK}
			c := newTestChecker(t, 1, time.Second, target)
			trust(t, c, srv)

			handshakes := make(chan error, 10)
			held := make(chan struct{})
			release := sync.OnceFunc(func() { close(held) })
			ctx, cancel := context.WithCancel(httptrace.WithClientTrace(context.Background(), &httptrace.ClientTrace{
				TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
					handshakes <- err
					<-held
				},
			}))
			done := make(chan struct{})
			go func() {
				defer close(done)
				c.Check(ctx)
			}()
			t.Cleanup(func() {
				release()
				cancel()
				<-done
			})

			send(t, c, target)
			if r := receive(t, c, 5*time.Second); r.outcome != OutcomeTimeout {
				t.Fatalf("held probe: outcome = %s, want %s (error: %v)", r.outcome, OutcomeTimeout, r.errorData)
			}
			select {
			case err := <-handshakes:
				if err != nil {
					t.Fatalf("the handshake failed, so its connection could not outlive the probe: %v", err)
				}
			default:
				t.Fatal("the probe timed out before the handshake ended")
			}
			if tt.stopListen {
				srv.Listener.Close()
			}
			release()
			if !conns.allClosed(1) {
				t.Error("the connection of the held probe is still open")
			}

			send(t, c, target)
			if r := receive(t, c, 5*time.Second); r.outcome != tt.want {
				t.Errorf("next probe: outcome = %s, want %s (error: %v)", r.outcome, tt.want, r.errorData)
			}
			if !conns.allClosed(tt.wantOpened) {
				t.Error("a connection is still open after the next probe")
			}
			if opened, _ := conns.counts(); opened != tt.wantOpened {
				t.Errorf("%d connections opened, want %d", opened, tt.wantOpened)
			}
		})
	}
}

func TestProbesUseHTTP1Only(t *testing.T) {
	tests := []struct {
		name  string
		http1 bool
		want  Outcome
	}{
		{"HTTP/2 and HTTP/1.1 on offer", true, OutcomeOK},
		{"HTTP/2 only", false, OutcomeUnknownError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			protocols := make(chan string, 10)
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				protocols <- r.Proto
			}))
			srv.Config.ErrorLog = log.New(io.Discard, "", 0)
			srv.EnableHTTP2 = true
			srv.Config.Protocols = new(http.Protocols)
			srv.Config.Protocols.SetHTTP2(true)
			srv.Config.Protocols.SetHTTP1(tt.http1)
			srv.StartTLS()
			t.Cleanup(srv.Close)

			client := srv.Client()
			response, err := client.Get(srv.URL)
			if err != nil {
				t.Fatalf("a client that may use HTTP/2: %v", err)
			}
			response.Body.Close()
			if got := <-protocols; got != "HTTP/2.0" {
				t.Fatalf("the server answers a client that may use HTTP/2 over %s", got)
			}

			target := Target{Name: "a", URL: srv.URL, ExpectedStatus: http.StatusOK}
			c := newTestChecker(t, 1, 5*time.Second, target)
			trust(t, c, srv)
			startWorkers(t, c, 1)
			send(t, c, target)
			r := receive(t, c, 10*time.Second)
			if r.outcome != tt.want {
				t.Errorf("outcome = %s, want %s (error: %v)", r.outcome, tt.want, r.errorData)
			}
			if (r.errorData != nil) != (tt.want == OutcomeUnknownError) {
				t.Errorf("error = %v with outcome %s", r.errorData, r.outcome)
			}
			close(protocols)
			var got []string
			for protocol := range protocols {
				got = append(got, protocol)
			}
			var want []string
			if tt.http1 {
				want = []string{"HTTP/1.1"}
			}
			if !slices.Equal(got, want) {
				t.Errorf("the target was asked over %q, want %q", got, want)
			}
		})
	}
}

func TestTheCheckerOffersNoHTTP2InTheHandshake(t *testing.T) {
	offers := make(chan []string, 10)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(answerEmpty))
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.TLS = &tls.Config{GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		offers <- slices.Clone(hello.SupportedProtos)
		return nil, nil
	}}
	srv.StartTLS()
	t.Cleanup(srv.Close)

	target := Target{Name: "a", URL: srv.URL, ExpectedStatus: http.StatusOK}
	c := newTestChecker(t, 1, 5*time.Second, target)
	startWorkers(t, c, 1)
	send(t, c, target)
	receive(t, c, 10*time.Second)

	select {
	case offered := <-offers:
		if slices.Contains(offered, "h2") {
			t.Errorf("the checker offers %q in the TLS handshake, want no h2", offered)
		}
	default:
		t.Fatal("no TLS handshake reached the target")
	}
}

func TestProbesAtTheSameTimeNeverShareAConnection(t *testing.T) {
	const workers, rounds = 4, 50
	var mu sync.Mutex
	requests := map[string]int{}
	srv, conns := countingServer(t, true, func(_ http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests[r.RemoteAddr]++
	})
	target := Target{Name: "a", URL: srv.URL, ExpectedStatus: http.StatusOK}
	c := newTestChecker(t, workers, 5*time.Second, target)
	trust(t, c, srv)
	startWorkers(t, c, workers)

	for range rounds {
		for range workers {
			send(t, c, target)
		}
		for range workers {
			if r := receive(t, c, 10*time.Second); r.outcome != OutcomeOK {
				t.Fatalf("outcome = %s, want %s (error: %v)", r.outcome, OutcomeOK, r.errorData)
			}
		}
	}

	conns.requireAllClosed(t, "after the last probe", workers*rounds)
	if opened, _ := conns.counts(); opened != workers*rounds {
		t.Errorf("%d connections opened for %d probes", opened, workers*rounds)
	}
	mu.Lock()
	defer mu.Unlock()
	for address, count := range requests {
		if count != 1 {
			t.Errorf("the connection from %s carried %d probes, want 1", address, count)
		}
	}
}
