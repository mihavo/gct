package serve

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

type pipeListener struct {
	addr   string
	conns  chan net.Conn
	fail   chan error
	done   chan struct{}
	once   sync.Once
	closed atomic.Bool
}

func newPipeListener(addr string) *pipeListener {
	return &pipeListener{addr: addr, conns: make(chan net.Conn), fail: make(chan error, 1), done: make(chan struct{})}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case err := <-l.fail:
		return nil, err
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() {
		l.closed.Store(true)
		close(l.done)
	})
	return nil
}

func (l *pipeListener) Addr() net.Addr { return pipeAddr(l.addr) }

type pipeAddr string

func (a pipeAddr) Network() string { return "pipe" }
func (a pipeAddr) String() string  { return string(a) }

func (l *pipeListener) get(t *testing.T, path string) <-chan string {
	t.Helper()
	client, server := net.Pipe()
	l.conns <- server
	answer := make(chan string, 1)
	go func() {
		defer client.Close()
		if _, err := io.WriteString(client, "GET "+path+" HTTP/1.1\r\nHost: gct\r\nConnection: close\r\n\r\n"); err != nil {
			answer <- "write: " + err.Error()
			return
		}
		resp, err := http.ReadResponse(bufio.NewReader(client), nil)
		if err != nil {
			answer <- "read: " + err.Error()
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			answer <- "body: " + err.Error()
			return
		}
		answer <- fmt.Sprintf("%d %s", resp.StatusCode, body)
	}()
	return answer
}

func serveAsync(ctx context.Context, server *http.Server, listener net.Listener, timeout time.Duration) <-chan error {
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, server, listener, timeout) }()
	return done
}

func takePort(t *testing.T) string {
	t.Helper()
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("taking a port: %v", err)
	}
	t.Cleanup(func() { busy.Close() })
	return busy.Addr().String()
}

func requirePortFree(t *testing.T, addr string) {
	t.Helper()
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("%s is still taken: %v", addr, err)
	}
	listener.Close()
}

func TestListenSaysWhyAnAddressCannotBeOpened(t *testing.T) {
	tests := []struct {
		name string
		addr string
		want string
		is   error
	}{
		{name: "taken port", addr: takePort(t), want: "bind: address already in use", is: syscall.EADDRINUSE},
		{name: "address of another machine", addr: "192.0.2.1:0", want: "bind: ", is: syscall.EADDRNOTAVAIL},
		{name: "port above the range", addr: "127.0.0.1:65536", want: "address 65536: invalid port"},
		{name: "negative port", addr: "127.0.0.1:-1", want: "address -1: invalid port"},
		{name: "no port", addr: "127.0.0.1", want: "missing port in address"},
		{name: "address without brackets", addr: "::1:9092", want: "too many colons in address"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			listener, err := Listen(context.Background(), &http.Server{Addr: tt.addr})
			if err == nil {
				listener.Close()
				t.Fatal("Listen() error = nil, want an error")
			}
			if listener != nil {
				t.Errorf("Listen() listener = %v, want nil with an error", listener)
			}
			if prefix := "serving on " + tt.addr + ": listen tcp"; !strings.HasPrefix(err.Error(), prefix) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Listen() error = %q, want %q and %q", err, prefix, tt.want)
			}
			if _, ok := errors.AsType[*net.OpError](err); !ok {
				t.Errorf("the cause cannot be unwrapped from %T: %v", err, err)
			}
			if tt.is != nil && !errors.Is(err, tt.is) {
				t.Errorf("Listen() error = %v, want it to wrap %v", err, tt.is)
			}

			runErr := waitResult(t, runAsync(context.Background(), &http.Server{Addr: tt.addr}, time.Second), 5*time.Second)
			if runErr == nil || runErr.Error() != err.Error() {
				t.Errorf("Run() = %v, want the same error as Listen: %v", runErr, err)
			}
		})
	}
}

func TestListenWithoutAnAddressUsesTheHTTPPort(t *testing.T) {
	listener, err := Listen(context.Background(), &http.Server{})
	if err != nil {
		if !strings.HasPrefix(err.Error(), "serving on : listen tcp :80: ") {
			t.Fatalf("Listen() error = %v, want one about port 80", err)
		}
		return
	}
	defer listener.Close()
	if port := listener.Addr().(*net.TCPAddr).Port; port != 80 {
		t.Fatalf("Listen() opened port %d, want 80", port)
	}
}

func TestListenTakesThePortBeforeAnythingIsServed(t *testing.T) {
	var handled atomic.Int64
	server := &http.Server{Addr: "127.0.0.1:0", Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handled.Add(1)
	})}
	listener, err := Listen(context.Background(), server)
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	defer listener.Close()
	addr := listener.Addr().String()

	if second, err := Listen(context.Background(), &http.Server{Addr: addr}); !errors.Is(err, syscall.EADDRINUSE) {
		if err == nil {
			second.Close()
		}
		t.Fatalf("Listen() on an opened port = %v, want an error wrapping %v", err, syscall.EADDRINUSE)
	}

	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatalf("connecting before Serve: %v", err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatalf("setting a deadline: %v", err)
	}
	if _, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: gct\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatalf("sending a request before Serve: %v", err)
	}
	if n := handled.Load(); n != 0 {
		t.Fatalf("%d requests were handled before Serve", n)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := serveAsync(ctx, server, listener, 5*time.Second)
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("reading the answer after Serve: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || handled.Load() != 1 {
		t.Errorf("status %d after %d handled requests, want 200 after 1", resp.StatusCode, handled.Load())
	}

	cancel()
	if err := waitResult(t, done, 10*time.Second); err != nil {
		t.Fatalf("Serve() = %v, want nil", err)
	}
	requirePortFree(t, addr)
}

func TestListenedPortIsFreeAfterClose(t *testing.T) {
	listener, err := Listen(context.Background(), &http.Server{Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	if err := listener.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	requirePortFree(t, listener.Addr().String())
}

func TestServeStoppedBeforeItStartsClosesThePort(t *testing.T) {
	for range 200 {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		listener := newPipeListener("early:1")

		if err := Serve(ctx, &http.Server{Addr: "early:1"}, listener, time.Second); err != nil {
			t.Fatalf("Serve() = %v, want nil", err)
		}
		if !listener.closed.Load() {
			t.Fatal("the port is still open after Serve returned")
		}
	}
}

func TestServeStoppedWhileItStartsClosesThePort(t *testing.T) {
	for range 200 {
		server := &http.Server{Addr: "127.0.0.1:0"}
		listener, err := Listen(context.Background(), server)
		if err != nil {
			t.Fatalf("Listen() error = %v", err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		go cancel()

		if err := waitResult(t, serveAsync(ctx, server, listener, 5*time.Second), 10*time.Second); err != nil {
			t.Fatalf("Serve() = %v, want nil", err)
		}
		if err := listener.Close(); !errors.Is(err, net.ErrClosed) {
			t.Fatalf("closing the port after Serve returned = %v, want %v", err, net.ErrClosed)
		}
	}
}

func TestRunServesOnItsAddressAndFreesThePort(t *testing.T) {
	addrs := make(chan string, 1)
	server := &http.Server{
		Addr: "127.0.0.1:0",
		BaseContext: func(l net.Listener) context.Context {
			addrs <- l.Addr().String()
			return context.Background()
		},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "served") }),
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := runAsync(ctx, server, 5*time.Second)
	var addr string
	select {
	case addr = <-addrs:
	case err := <-done:
		t.Fatalf("Run() = %v before it served", err)
	case <-time.After(10 * time.Second):
		t.Fatal("Run didn't serve")
	}

	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	resp, err := client.Get("http://" + addr + "/")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || string(body) != "served" {
		t.Errorf("body = %q, %v, want %q", body, err, "served")
	}

	cancel()
	if err := waitResult(t, done, 10*time.Second); err != nil {
		t.Fatalf("Run() = %v, want nil with an idle connection open", err)
	}
	requirePortFree(t, addr)
}

func TestServeStopWaitsForARequestInFlight(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const limit = 8 * time.Second
		const work = 7 * time.Second
		listener := newPipeListener("status:1")
		requestCancelled := make(chan bool, 1)
		server := &http.Server{Addr: "status:1", Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(work)
			requestCancelled <- r.Context().Err() != nil
			io.WriteString(w, "finished")
		})}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := serveAsync(ctx, server, listener, limit)
		answer := listener.get(t, "/")
		synctest.Wait()

		start := time.Now()
		cancel()
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("Serve() = %v with a request in flight", err)
		default:
		}
		if !listener.closed.Load() {
			t.Error("new requests are still accepted after the stop")
		}

		if got := <-answer; got != "200 finished" {
			t.Errorf("answer = %q, want %q", got, "200 finished")
		}
		if <-requestCancelled {
			t.Error("the stop cancelled the request in flight")
		}
		if err := <-done; err != nil {
			t.Errorf("Serve() = %v, want nil", err)
		}
		if took := time.Since(start); took < work || took >= limit {
			t.Errorf("the stop took %v, want between %v and %v", took, work, limit)
		}
	})
}

func TestServeStopGivesUpAtTheTimeLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const limit = 8 * time.Second
		listener := newPipeListener("status:1")
		server := &http.Server{Addr: "status:1", Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(time.Minute)
			io.WriteString(w, "late")
		})}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := serveAsync(ctx, server, listener, limit)
		answer := listener.get(t, "/")
		synctest.Wait()

		start := time.Now()
		cancel()
		err := <-done

		if took := time.Since(start); took != limit {
			t.Errorf("Serve returned after %v, want %v", took, limit)
		}
		if want := "shutting down status:1: context deadline exceeded"; err == nil || err.Error() != want {
			t.Errorf("Serve() = %v, want %q", err, want)
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Serve() = %v, want an error wrapping %v", err, context.DeadlineExceeded)
		}
		if !listener.closed.Load() {
			t.Error("the port is still open after Serve returned")
		}
		if got := <-answer; got != "200 late" {
			t.Errorf("answer = %q, want %q", got, "200 late")
		}
	})
}

func TestServeReportsAServerThatFailsLater(t *testing.T) {
	broken := errors.New("accept broke")
	tests := []struct {
		name string
		fail func(*http.Server, *pipeListener)
		want error
	}{
		{"the port breaks", func(_ *http.Server, l *pipeListener) { l.fail <- broken }, broken},
		{"someone else closes the port", func(_ *http.Server, l *pipeListener) { l.Close() }, net.ErrClosed},
		{"someone else closes the server", func(s *http.Server, _ *pipeListener) { s.Close() }, http.ErrServerClosed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				listener := newPipeListener("status:1")
				server := &http.Server{Addr: "status:1", Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					io.WriteString(w, "served")
				})}
				done := serveAsync(t.Context(), server, listener, time.Second)
				if got := <-listener.get(t, "/"); got != "200 served" {
					t.Fatalf("answer before the failure = %q, want %q", got, "200 served")
				}
				synctest.Wait()
				select {
				case err := <-done:
					t.Fatalf("Serve() = %v before the failure", err)
				default:
				}

				tt.fail(server, listener)
				synctest.Wait()
				select {
				case err := <-done:
					if want := "serving on status:1: " + tt.want.Error(); err == nil || err.Error() != want {
						t.Errorf("Serve() = %v, want %q", err, want)
					}
					if !errors.Is(err, tt.want) {
						t.Errorf("Serve() = %v, want an error wrapping %v", err, tt.want)
					}
				default:
					t.Fatal("Serve didn't return after the failure")
				}
				if !listener.closed.Load() {
					t.Error("the port is still open after Serve returned")
				}
			})
		})
	}
}

func TestServeOnAPortThatIsAlreadyClosed(t *testing.T) {
	server := &http.Server{Addr: "127.0.0.1:0"}
	listener, err := Listen(context.Background(), server)
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	listener.Close()

	err = waitResult(t, serveAsync(context.Background(), server, listener, time.Second), 10*time.Second)
	if !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Serve() = %v, want an error wrapping %v", err, net.ErrClosed)
	}
}
