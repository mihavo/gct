package serve

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

const hangingName = "slow.example.com:9092"

type hangingLookup struct {
	asked    chan struct{}
	givenUp  chan struct{}
	released chan struct{}
}

func hangNameLookups(t *testing.T) *hangingLookup {
	t.Helper()
	h := &hangingLookup{asked: make(chan struct{}), givenUp: make(chan struct{}), released: make(chan struct{})}
	asked := sync.OnceFunc(func() { close(h.asked) })
	givenUp := sync.OnceFunc(func() { close(h.givenUp) })
	saved := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		asked()
		select {
		case <-ctx.Done():
			givenUp()
			return nil, ctx.Err()
		case <-h.released:
			return nil, errors.New("no name server")
		}
	}}
	t.Cleanup(func() {
		close(h.released)
		net.DefaultResolver = saved
	})
	return h
}

func requireSoon(t *testing.T, what string, happened <-chan struct{}) {
	t.Helper()
	select {
	case <-happened:
	case <-time.After(4 * time.Second):
		t.Fatalf("timed out waiting: %s", what)
	}
}

func listenAsync(ctx context.Context, server *http.Server) <-chan error {
	done := make(chan error, 1)
	go func() {
		listener, err := Listen(ctx, server)
		if err == nil {
			listener.Close()
		}
		done <- err
	}()
	return done
}

func requireStopError(t *testing.T, err error, addr string, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("Listen() = %v, want an error wrapping %v", err, want)
	}
	if !strings.HasPrefix(err.Error(), "serving on "+addr+": ") {
		t.Errorf("Listen() = %q, want it to name %s", err, addr)
	}
}

func ownPorts() map[int]bool {
	ports := make(map[int]bool)
	for fd := range 256 {
		addr, err := syscall.Getsockname(fd)
		if err != nil {
			continue
		}
		switch addr := addr.(type) {
		case *syscall.SockaddrInet4:
			ports[addr.Port] = true
		case *syscall.SockaddrInet6:
			ports[addr.Port] = true
		}
	}
	return ports
}

func requireNoPortLeft(t *testing.T, before map[int]bool) {
	t.Helper()
	for port := range ownPorts() {
		if !before[port] {
			t.Fatalf("port %d stays open after a stop", port)
		}
	}
}

func openPort(t *testing.T, ctx context.Context) (*http.Server, net.Listener) {
	t.Helper()
	server := &http.Server{Addr: "127.0.0.1:0", Handler: http.NewServeMux()}
	listener, err := Listen(ctx, server)
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	t.Cleanup(func() { listener.Close() })
	return server, listener
}

func requireStillOpen(t *testing.T, listener net.Listener) {
	t.Helper()
	second, err := net.Listen("tcp", listener.Addr().String())
	if err == nil {
		second.Close()
	}
	if !errors.Is(err, syscall.EADDRINUSE) {
		t.Fatalf("listening on an open port = %v, want %v", err, syscall.EADDRINUSE)
	}
}

func TestRunStopsAtOnceDuringAHangingNameLookup(t *testing.T) {
	lookup := hangNameLookups(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := runAsync(ctx, &http.Server{Addr: hangingName}, time.Second)
	requireSoon(t, "the name lookup", lookup.asked)

	cancel()

	if err := waitResult(t, done, 2*time.Second); err != nil {
		t.Errorf("Run() = %v, want nil after a stop", err)
	}
	requireSoon(t, "the end of the name lookup", lookup.givenUp)
}

func TestRunStoppedBeforeItStartsIgnoresATakenPort(t *testing.T) {
	server := &http.Server{Addr: takePort(t)}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for range 100 {
		if err := Run(ctx, server, time.Second); err != nil {
			t.Fatalf("Run() = %v, want nil after a stop", err)
		}
	}
}

func TestListenGivesUpWhenItsContextEndsDuringTheLookup(t *testing.T) {
	cause := errors.New("asked to stop")
	tests := []struct {
		name  string
		start func() (context.Context, func())
		want  error
	}{
		{"cancelled", func() (context.Context, func()) {
			return context.WithCancel(context.Background())
		}, context.Canceled},
		{"cancelled with a cause", func() (context.Context, func()) {
			ctx, cancel := context.WithCancelCause(context.Background())
			return ctx, func() { cancel(cause) }
		}, context.Canceled},
		{"deadline", func() (context.Context, func()) {
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			t.Cleanup(cancel)
			return ctx, func() {}
		}, context.DeadlineExceeded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lookup := hangNameLookups(t)
			ctx, stop := tt.start()
			listened := listenAsync(ctx, &http.Server{Addr: hangingName})
			ran := runAsync(ctx, &http.Server{Addr: hangingName}, time.Second)
			requireSoon(t, "the name lookup", lookup.asked)

			stop()

			requireStopError(t, waitResult(t, listened, 2*time.Second), hangingName, tt.want)
			if err := waitResult(t, ran, 2*time.Second); err != nil {
				t.Errorf("Run() = %v, want nil after a stop", err)
			}
		})
	}
}

func TestListenWithAnEndedContextLeavesNoPortOpen(t *testing.T) {
	cancelled, cancel := context.WithCancelCause(context.Background())
	cancel(errors.New("asked to stop"))
	expired, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()
	tests := []struct {
		name string
		ctx  context.Context
		want error
	}{
		{"cancelled", cancelled, context.Canceled},
		{"deadline", expired, context.DeadlineExceeded},
	}

	for _, tt := range tests {
		t.Run(tt.name+", free port", func(t *testing.T) {
			server := &http.Server{Addr: "127.0.0.1:0"}
			before := ownPorts()
			for range 1000 {
				listener, err := Listen(tt.ctx, server)
				if listener != nil {
					t.Fatalf("Listen() listener = %v, want nil after a stop", listener)
				}
				requireStopError(t, err, server.Addr, tt.want)
				requireNoPortLeft(t, before)
			}
			if err := Run(tt.ctx, server, time.Second); err != nil {
				t.Errorf("Run() = %v, want nil after a stop", err)
			}
			requireNoPortLeft(t, before)
		})
		t.Run(tt.name+", taken port", func(t *testing.T) {
			addr := takePort(t)
			listener, err := Listen(tt.ctx, &http.Server{Addr: addr})
			if listener != nil {
				t.Errorf("Listen() listener = %v, want nil after a stop", listener)
			}
			requireStopError(t, err, addr, tt.want)
		})
	}
}

func TestTheCheckForAnOpenPortSeesOne(t *testing.T) {
	before := ownPorts()
	_, listener := openPort(t, context.Background())
	port := listener.Addr().(*net.TCPAddr).Port
	if before[port] || !ownPorts()[port] {
		t.Fatalf("port %d: seen before it opened = %t, seen while open = %t", port, before[port], ownPorts()[port])
	}
	listener.Close()
	if ownPorts()[port] {
		t.Fatalf("port %d is seen after it closed", port)
	}
}

func TestStopAtTheMomentThePortOpensLeavesNoPortOpen(t *testing.T) {
	server := &http.Server{Addr: "127.0.0.1:0"}
	before := ownPorts()
	for i := range 1000 {
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			for range i % 30 {
				runtime.Gosched()
			}
			cancel()
		}()
		listener, err := Listen(ctx, server)
		if err == nil {
			listener.Close()
		} else {
			requireStopError(t, err, server.Addr, context.Canceled)
			if listener != nil {
				t.Fatalf("Listen() listener = %v, want nil with an error", listener)
			}
		}
		requireNoPortLeft(t, before)
		<-ctx.Done()
	}
}

func TestListenReportsATakenPortWhileItsContextIsAlive(t *testing.T) {
	addr := takePort(t)
	want := "serving on " + addr + ": listen tcp " + addr + ": bind: address already in use"
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()

	_, listenErr := Listen(ctx, &http.Server{Addr: addr})
	runErr := Run(ctx, &http.Server{Addr: addr}, time.Second)

	for name, err := range map[string]error{"Listen": listenErr, "Run": runErr} {
		if err == nil || err.Error() != want {
			t.Errorf("%s() = %v, want %q", name, err, want)
		}
		if !errors.Is(err, syscall.EADDRINUSE) {
			t.Errorf("%s() = %v, want an error wrapping %v", name, err, syscall.EADDRINUSE)
		}
	}
}

func TestStopBetweenListenAndServe(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server, listener := openPort(t, ctx)

	cancel()
	requireStillOpen(t, listener)

	if err := waitResult(t, serveAsync(ctx, server, listener, time.Second), 5*time.Second); err != nil {
		t.Errorf("Serve() = %v, want nil after a stop", err)
	}
	if err := listener.Close(); !errors.Is(err, net.ErrClosed) {
		t.Errorf("closing the port after Serve returned = %v, want %v", err, net.ErrClosed)
	}
}

func TestASecondPortThatCannotBeOpenedLeavesTheFirstToTheCaller(t *testing.T) {
	t.Run("the second port is taken", func(t *testing.T) {
		_, first := openPort(t, context.Background())
		addr := takePort(t)

		if _, err := Listen(context.Background(), &http.Server{Addr: addr}); !errors.Is(err, syscall.EADDRINUSE) {
			t.Fatalf("Listen() = %v, want an error wrapping %v", err, syscall.EADDRINUSE)
		}

		requireStillOpen(t, first)
		if err := first.Close(); err != nil {
			t.Errorf("closing the first port: %v", err)
		}
	})
	t.Run("a stop while the second port is opened", func(t *testing.T) {
		lookup := hangNameLookups(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		_, first := openPort(t, ctx)
		second := listenAsync(ctx, &http.Server{Addr: hangingName})
		requireSoon(t, "the name lookup", lookup.asked)

		cancel()

		requireStopError(t, waitResult(t, second, 2*time.Second), hangingName, context.Canceled)
		requireStillOpen(t, first)
		if err := first.Close(); err != nil {
			t.Errorf("closing the first port: %v", err)
		}
	})
}

func TestTwoServersShareAContextButNotAFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		answer := func(text string) *http.Server {
			return &http.Server{Addr: text, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, text) })}
		}
		clients, status := newPipeListener("clients"), newPipeListener("status")
		clientsDone := serveAsync(ctx, answer("clients"), clients, time.Second)
		statusDone := serveAsync(ctx, answer("status"), status, time.Second)
		if got := <-status.get(t, "/"); got != "200 status" {
			t.Fatalf("status answer = %q, want %q", got, "200 status")
		}

		status.fail <- errors.New("accept broke")
		if err := <-statusDone; err == nil {
			t.Error("Serve() on the status port = nil, want its failure")
		}
		if got := <-clients.get(t, "/"); got != "200 clients" {
			t.Errorf("client answer after the status port failed = %q, want %q", got, "200 clients")
		}
		if clients.closed.Load() {
			t.Error("the failed status port closed the port for clients")
		}

		cancel()
		if err := <-clientsDone; err != nil {
			t.Errorf("Serve() on the port for clients = %v, want nil", err)
		}
	})
}
