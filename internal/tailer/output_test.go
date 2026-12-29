package tailer

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mihavo/gct/internal/config"
)

type recordingWriter struct {
	mu     sync.Mutex
	writes []string
}

func (w *recordingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.writes = append(w.writes, string(p))
	return len(p), nil
}

type gatedWriter struct {
	lockedBuffer
	entered chan struct{}
	release chan struct{}
	open    func()
}

func newGatedWriter() *gatedWriter {
	release := make(chan struct{})
	return &gatedWriter{
		entered: make(chan struct{}, 10000),
		release: release,
		open:    sync.OnceFunc(func() { close(release) }),
	}
}

func startBlockedRig(t *testing.T, names ...string) (*rig, *gatedWriter) {
	t.Helper()
	r := newRig(t, names...)
	out := newGatedWriter()
	r.tailer.Out = out
	r.start()
	t.Cleanup(out.open)
	return r, out
}

func (w *gatedWriter) waitUntilBlocked(t *testing.T) {
	t.Helper()
	select {
	case <-w.entered:
	case <-time.After(time.Minute):
		t.Fatal("no line reaches the output")
	}
}

func (w *gatedWriter) Write(p []byte) (int, error) {
	w.entered <- struct{}{}
	<-w.release
	return w.lockedBuffer.Write(p)
}

func TestTheOutputIsTheSameWithAndWithoutTheBlock(t *testing.T) {
	long := strings.Repeat("ab€", maxTextBytes)
	parts := []string{
		"plain\n",
		"crlf\r\n",
		"\n\r\n\n",
		"only \r inside\n",
		"bad \xff\xfe\xe2\x82 bytes\x00\n",
		"%d %s 100%\n",
		long + "\n",
		"writ", "ten in ", "parts\n",
		"split char \xe2\x82", "\xac\n",
		"crlf in parts\r", "\n",
		"[checker] \u2028 <b>\n",
		"half a line that never ends",
	}
	want := []string{
		"[ga te] plain\n",
		"[ga te] crlf\r\n",
		"[ga te] \n",
		"[ga te] \r\n",
		"[ga te] \n",
		"[ga te] only \r inside\n",
		"[ga te] bad \xff\xfe\xe2\x82 bytes\x00\n",
		"[ga te] %d %s 100%\n",
		"[ga te] " + long + "\n",
		"[ga te] written in parts\n",
		"[ga te] split char €\n",
		"[ga te] crlf in parts\r\n",
		"[ga te] [checker] \u2028 <b>\n",
	}
	for _, withBlock := range []bool{false, true} {
		name := "without the block"
		if withBlock {
			name = "with the block"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out := &recordingWriter{}
				var path string
				var stop func()
				if withBlock {
					r := newRig(t, "ga te")
					r.tailer.Out = out
					r.start()
					r.connect().readAll()
					path, stop = r.paths["ga te"], func() { r.stop() }
				} else {
					path = filepath.Join(t.TempDir(), "a.log")
					writeFile(t, path, "")
					tl, err := NewTailer(config.TailerConfig{Sources: []config.SourceConfig{{Name: "ga te", Path: path}}})
					if err != nil {
						t.Fatal(err)
					}
					tl.Out = out
					ctx, cancel := context.WithCancel(t.Context())
					done := make(chan error, 1)
					go func() { done <- tl.Run(ctx) }()
					stop = sync.OnceFunc(func() {
						cancel()
						if err := <-done; err != nil {
							t.Errorf("Run() = %v, want nil", err)
						}
						tl.Close()
					})
					t.Cleanup(stop)
				}
				for _, part := range parts {
					appendToFile(t, path, part)
					time.Sleep(pollTime)
				}
				stop()
				if !slices.Equal(out.writes, want) {
					t.Errorf("the output was written as %.600q, want %.600q", out.writes, want)
				}
			})
		})
	}
}

func TestALineReachesTheOutputBeforeAnyPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r, out := startBlockedRig(t, "gate", "checker")
		early := r.connect()
		early.readAll()
		r.write("gate", "one\ntwo\n")
		r.write("checker", "three\n")
		out.waitUntilBlocked(t)
		late := r.connect()
		late.readAll()
		time.Sleep(time.Minute + time.Second)
		synctest.Wait()

		for name, p := range map[string]*client{"early": early, "late": late} {
			if n := len(p.named("line")); n != 0 {
				t.Errorf("the %s page got %d lines while the output is blocked", name, n)
			}
			if n := len(p.named("alive")); n != 30 {
				t.Errorf("the %s page got %d signs of life in a minute, want 30", name, n)
			}
		}

		out.release <- struct{}{}
		synctest.Wait()
		early.requireNumbers(1, 1)
		late.requireNumbers(1, 1)
		if n := strings.Count(out.String(), "\n"); n != 1 {
			t.Errorf("%d lines in the output, want 1", n)
		}

		out.open()
		time.Sleep(pollTime)
		synctest.Wait()
		early.requireNumbers(1, 3)
		late.requireNumbers(1, 3)
	})
}
