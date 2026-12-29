package tailer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mihavo/gct/internal/config"
)

const composeStopTime = 5 * time.Second

func requireNoServerLeft(t *testing.T) {
	t.Helper()
	synctest.Wait()
	for _, function := range []string{"(*Tailer).handle", "(*Tailer).stream", "(*Tailer).serve", "(*Tailer).StreamAll", "(*Tailer).Print"} {
		if n := goroutinesIn(function); n != 0 {
			t.Errorf("%d goroutines are left in %s", n, function)
		}
	}
}

func TestTheTailerStopsInTime(t *testing.T) {
	tests := []struct {
		name string
		open func(r *rig)
	}{
		{"no page", func(*rig) {}},
		{"idle pages", func(r *rig) {
			for range 3 {
				r.connect().readAll()
			}
		}},
		{"a page that takes nothing", func(r *rig) { r.connect() }},
		{"a connection without a request", func(r *rig) { r.dial() }},
		{"half a request", func(r *rig) {
			if _, err := io.WriteString(r.dial(), "GET /lines HTTP/1.1\r\nHost:"); err != nil {
				r.t.Error(err)
			}
		}},
		{"a request that doesn't send its body", func(r *rig) {
			if _, err := io.WriteString(r.dial(), "GET /lines HTTP/1.1\r\nHost: tailer\r\nContent-Length: 9\r\n\r\n"); err != nil {
				r.t.Error(err)
			}
		}},
		{"all of them", func(r *rig) {
			r.connect().readAll()
			r.connect()
			r.dial()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				logged := captureLog(t)
				r := startRig(t, "gate")
				tt.open(r)
				r.writeAndWait("gate", numberedLines(1, 500))
				time.Sleep(3 * time.Second)

				if took := r.stop(); took >= composeStopTime {
					t.Errorf("the stop took %s, want less than %s", took, composeStopTime)
				}
				requireNoServerLeft(t)
				if got := strings.Count(r.out.String(), "\n"); got != 500 {
					t.Errorf("the output has %d lines, want 500", got)
				}
				if logged.String() != "" {
					t.Errorf("a stop logged %q", logged.String())
				}
			})
		})
	}
}

func TestIdlePagesEndAtOnceAtAStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate")
		p := r.connect()
		p.readAll()
		time.Sleep(time.Second)
		begin := time.Now()
		r.stop()
		p.waitUntilEnded()
		if took := p.ended.Sub(begin); took > 100*time.Millisecond {
			t.Errorf("an idle page ended %s after the stop", took)
		}
	})
}

func TestAStopWhileLinesArriveLeavesWholeLines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate")
		p := r.connect()
		p.readAll()
		r.connect()
		ended := make(chan struct{})
		writing := make(chan struct{})
		stopWriting := sync.OnceFunc(func() {
			close(ended)
			<-writing
		})
		go func() {
			defer close(writing)
			for i := 0; ; i++ {
				select {
				case <-ended:
					return
				case <-time.After(10 * time.Millisecond):
					r.write("gate", numberedLines(i*20+1, (i+1)*20))
				}
			}
		}()
		t.Cleanup(stopWriting)
		time.Sleep(3 * time.Second)
		if took := r.stop(); took >= composeStopTime {
			t.Errorf("the stop took %s, want less than %s", took, composeStopTime)
		}
		stopWriting()
		p.waitUntilEnded()
		requireNoServerLeft(t)

		printed := strings.Count(r.out.String(), "\n")
		want := strings.ReplaceAll(numberedLines(1, printed), "line", "[gate] line")
		if printed == 0 || r.out.String() != want {
			t.Errorf("the output isn't the first %d lines, whole and in order", printed)
		}
		lines := p.named("line")
		p.requireNumbers(1, len(lines))
		if len(lines) == 0 || len(lines) > printed {
			t.Errorf("the page has %d lines, the output %d", len(lines), printed)
		}
	})
}

func TestABlockedOutputHoldsUpOnlyTheStopOfThePrinter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r, out := startBlockedRig(t, "gate")
		p := r.connect()
		p.readAll()
		r.write("gate", "one\ntwo\n")
		out.waitUntilBlocked(t)

		r.cancel()
		time.Sleep(time.Minute)
		if p.isOpen() {
			t.Error("the page is still open after the stop")
		}
		if n := openHandlers(); n != 0 {
			t.Errorf("%d streams are open after the stop", n)
		}
		select {
		case <-r.done:
			t.Error("the tailer stopped without its last line in the output")
		default:
		}

		out.open()
		synctest.Wait()
		select {
		case <-r.done:
		default:
			t.Error("the tailer didn't stop when the output took data again")
		}
		if got := out.String(); got != "[gate] one\n" {
			t.Errorf("output = %q, want the line that was being printed", got)
		}
	})
}

func TestAServerThatFailsLaterDoesNotStopThePrinting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logged := captureLog(t)
		r := startRig(t, "gate")
		idle, stuck := r.connect(), r.connect()
		idle.readAll()
		r.writeAndWait("gate", numberedLines(1, 500))

		r.listener.broken <- errors.New("the network is gone")
		synctest.Wait()
		if idle.isOpen() {
			t.Error("a page is still open after the server failed")
		}
		if n := openHandlers(); n != 0 {
			t.Errorf("%d streams are open after the server failed", n)
		}
		if n, err := stuck.conn.Read(make([]byte, 1)); n != 0 || err != io.EOF {
			t.Errorf("reading from the stuck page = %d, %v, want EOF", n, err)
		}

		r.writeAndWait("gate", numberedLines(501, 5000))
		time.Sleep(time.Minute)
		if got := strings.Count(r.out.String(), "\n"); got != 5000 {
			t.Errorf("the output has %d lines, want 5000", got)
		}
		r.stop()
		requireNoServerLeft(t)
		if got := logged.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "level=ERROR") || !strings.Contains(got, "the network is gone") {
			t.Errorf("log = %q, want one error that says why", got)
		}
	})
}

func TestTheTailerEndsWhenNoSourceCanBeRead(t *testing.T) {
	for _, server := range []bool{false, true} {
		t.Run(fmt.Sprintf("server %v", server), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				captureLog(t)
				r := newRig(t, "gate")
				for _, file := range r.tailer.files {
					file.Close()
				}
				if !server {
					r.tailer.config.Server = nil
					if err := r.tailer.Run(t.Context()); err != nil {
						t.Errorf("Run() = %v, want nil", err)
					}
					return
				}
				r.start()
				select {
				case <-r.done:
				case <-time.After(composeStopTime):
					t.Error("the tailer goes on without a source")
				}
			})
		})
	}
}

func tailerOn(t *testing.T, address string, port int) (*Tailer, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.log")
	writeFile(t, path, "")
	tl, err := NewTailer(config.TailerConfig{
		Sources: []config.SourceConfig{{Name: "gate", Path: path}},
		Server:  &config.ServerConfig{ListenAddress: address, Port: port},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tl.Close() })
	tl.Out = io.Discard
	return tl, path
}

func TestRunReportsATakenPortAndLeavesNothingBehind(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	tl, _ := tailerOn(t, "127.0.0.1", busy.Addr().(*net.TCPAddr).Port)

	err = tl.Run(t.Context())

	if err == nil || !strings.Contains(err.Error(), busy.Addr().String()) {
		t.Errorf("Run() = %v, want an error that names %s", err, busy.Addr())
	}
	for _, function := range []string{"(*Tailer).Stream", "(*Tailer).Print", "(*Tailer).serve"} {
		if n := goroutinesIn(function); n != 0 {
			t.Errorf("%d goroutines are left in %s", n, function)
		}
	}
}

func TestRunStoppedWhileThePortOpensIsNotAnError(t *testing.T) {
	asked := make(chan struct{}, 10)
	saved := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		asked <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	defer func() { net.DefaultResolver = saved }()
	tl, _ := tailerOn(t, "slow.example.com", 9093)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- tl.Run(ctx) }()
	select {
	case <-asked:
	case err := <-done:
		t.Fatalf("Run() = %v before the name lookup", err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run() = %v, want nil after a stop", err)
		}
	case <-time.After(composeStopTime):
		t.Fatal("Run() doesn't stop while the port opens")
	}
}

func TestABlockWithoutAPortIsRefused(t *testing.T) {
	_, err := NewTailer(config.TailerConfig{
		Sources: []config.SourceConfig{{Name: "gate", Path: "/dev/null"}},
		Server:  &config.ServerConfig{ListenAddress: "127.0.0.1"},
	})
	if err == nil || !strings.Contains(err.Error(), "server.port") {
		t.Errorf("NewTailer() error = %v, want one that names server.port", err)
	}
}
