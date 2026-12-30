package checker

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

const (
	tableLimit   = 2 * time.Second
	logLimit     = 250 * time.Millisecond
	givingUpText = "giving up on the last table, the output is blocked"
)

type logRecorder struct {
	mu      sync.Mutex
	records []string
	before  func(message string)
}

func (l *logRecorder) Enabled(context.Context, slog.Level) bool { return true }
func (l *logRecorder) WithAttrs([]slog.Attr) slog.Handler       { return l }
func (l *logRecorder) WithGroup(string) slog.Handler            { return l }

func (l *logRecorder) Handle(_ context.Context, r slog.Record) error {
	if l.before != nil {
		l.before(r.Message)
	}
	line := r.Level.String() + " " + r.Message
	r.Attrs(func(a slog.Attr) bool {
		line += " " + a.String()
		return true
	})
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = append(l.records, line)
	return nil
}

func (l *logRecorder) with(part string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(l.records), func(line string) bool { return !strings.Contains(line, part) })
}

func recordLog(t *testing.T, before func(message string)) *logRecorder {
	t.Helper()
	logger, out, flags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(logger)
		log.SetOutput(out)
		log.SetFlags(flags)
	})
	recorder := &logRecorder{before: before}
	slog.SetDefault(slog.New(recorder))
	return recorder
}

type gatedOutput struct {
	tableRecorder
	begun atomic.Int64
	gate  atomic.Pointer[chan struct{}]
}

func (o *gatedOutput) Write(p []byte) (int, error) {
	o.begun.Add(1)
	if gate := o.gate.Load(); gate != nil {
		<-*gate
	}
	return o.tableRecorder.Write(p)
}

func (o *gatedOutput) block() (release func()) {
	gate := make(chan struct{})
	o.gate.Store(&gate)
	return sync.OnceFunc(func() { close(gate) })
}

type stopScene struct {
	c       *Checker
	out     *gatedOutput
	cancel  context.CancelFunc
	elapsed chan time.Duration
	probes  atomic.Int64
}

func newStopScene(t *testing.T) *stopScene {
	t.Helper()
	s := &stopScene{out: &gatedOutput{}, elapsed: make(chan time.Duration, 1)}
	s.c = newHealthChecker(t, 1,
		Target{Name: "good", URL: "http://good.internal/", ExpectedStatus: 200},
		Target{Name: "hanging", URL: "http://hanging.internal/", ExpectedStatus: 200},
	)
	s.c.Config.Interval = 10 * time.Second
	s.c.Config.Timeout = time.Hour
	s.c.Out = s.out
	s.answer(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	return s
}

func (s *stopScene) answer(hang func(r *http.Request) (*http.Response, error)) {
	s.c.client.Transport = scriptedTransport(func(r *http.Request) (*http.Response, error) {
		s.probes.Add(1)
		if r.URL.Hostname() == "good.internal" {
			return &http.Response{StatusCode: 200, Body: http.NoBody, Header: http.Header{}}, nil
		}
		return hang(r)
	})
}

func (s *stopScene) start(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	var stopped atomic.Int64
	s.cancel = func() {
		stopped.Store(time.Now().UnixNano())
		cancel()
	}
	if ctx.Err() != nil {
		s.cancel()
	}
	go func() {
		s.c.Schedule(ctx)
		s.elapsed <- time.Duration(time.Now().UnixNano() - stopped.Load())
	}()
}

func requireWholeTable(t *testing.T, out *gatedOutput, want map[string]string) {
	t.Helper()
	table, got := out.last(t)
	if len(got) != len(want) {
		t.Fatalf("the last table shows %v, want %v:\n%s", got, want, table)
	}
	for name, outcome := range want {
		if got[name] != outcome {
			t.Errorf("the last table shows %s for %s, want %s:\n%s", got[name], name, outcome, table)
		}
	}
	if !strings.HasPrefix(table, "round at ") || !strings.HasSuffix(table, " not ok\n") {
		t.Errorf("the last table is not whole:\n%q", table)
	}
}

func TestScheduleWaitsTwoSecondsForItsOutput(t *testing.T) {
	const never = time.Duration(-1)
	tests := []struct {
		name         string
		blockedSince time.Duration
		free         time.Duration
		slow         time.Duration
		want         time.Duration
		wantBegun    int64
		wantGivingUp bool
	}{
		{"a free output", 0, 0, 0, 0, 1, false},
		{"only the last table blocks", 0, never, 0, tableLimit, 1, true},
		{"blocked before the stop", 6 * time.Second, never, 0, tableLimit, 0, true},
		{"blocked long before the stop", 10 * time.Minute, never, 0, tableLimit, 0, true},
		{"free again just in time for the last table", 0, 1900 * time.Millisecond, 0, 1900 * time.Millisecond, 1, false},
		{"free again just in time for both tables", 6 * time.Second, 1900 * time.Millisecond, 0, 1900 * time.Millisecond, 1, false},
		{"free again too late", 6 * time.Second, 2100 * time.Millisecond, 0, tableLimit, 0, true},
		{"a slow reader", 0, 0, 1900 * time.Millisecond, 1900 * time.Millisecond, 1, false},
		{"a reader that is too slow", 0, 0, 2100 * time.Millisecond, tableLimit, 1, true},
		{"two slow tables within one limit", 6 * time.Second, time.Second, 400 * time.Millisecond, 1800 * time.Millisecond, 1, false},
		{"two slow tables share one limit", 6 * time.Second, time.Second, 600 * time.Millisecond, tableLimit, 1, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				logs := recordLog(t, nil)
				s := newStopScene(t)
				s.start(t.Context())
				time.Sleep(25 * time.Second)
				release := s.out.block()
				defer release()
				time.Sleep(tt.blockedSince)
				synctest.Wait()
				begun := s.out.begun.Load()
				if tt.blockedSince > 0 && begun != int64(s.out.count())+1 {
					t.Fatalf("%d tables begun and %d finished before the stop, want one that is stuck", begun, s.out.count())
				}
				s.out.delay.Store(int64(tt.slow))

				s.cancel()
				if tt.free != never {
					time.AfterFunc(tt.free, release)
				}
				if got := <-s.elapsed; got != tt.want {
					t.Errorf("Schedule returned %s after the stop, want %s", got, tt.want)
				}
				synctest.Wait()
				messages := logs.with("giving up")
				want := []string{"WARN " + givingUpText + " waited=2s"}
				if !tt.wantGivingUp {
					want = nil
				}
				if !slices.Equal(messages, want) {
					t.Errorf("the log has %q, want %q", messages, want)
				}

				release()
				time.Sleep(time.Hour)
				synctest.Wait()
				if got := s.out.begun.Load() - begun; got != tt.wantBegun {
					t.Errorf("%d tables begun after the stop, want %d", got, tt.wantBegun)
				}
				if !tt.wantGivingUp {
					requireWholeTable(t, s.out, map[string]string{"good": "OK", "hanging": "PENDING"})
				}
				if again := logs.with("giving up"); len(again) != len(messages) {
					t.Errorf("the log has %q later, want no more than %q", again, messages)
				}
			})
		})
	}
}

func TestNoTableStartsOnceTheCheckerSaysItGaveUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var release func()
		recordLog(t, func(message string) {
			if message == givingUpText {
				release()
				time.Sleep(100 * time.Millisecond)
			}
		})
		s := newStopScene(t)
		s.start(t.Context())
		time.Sleep(25 * time.Second)
		release = s.out.block()
		defer func() { release() }()
		time.Sleep(6 * time.Second)
		synctest.Wait()
		begun := s.out.begun.Load()

		s.cancel()
		if got := <-s.elapsed; got != tableLimit+100*time.Millisecond {
			t.Errorf("Schedule returned %s after the stop, want it right after its message was written", got)
		}
		time.Sleep(time.Hour)
		synctest.Wait()
		if got := s.out.begun.Load(); got != begun {
			t.Errorf("%d tables begun after giving up, want none", got-begun)
		}
	})
}

func TestScheduleEndsWhenItsLogIsBlocked(t *testing.T) {
	tests := []struct {
		name          string
		stuck         func(message string) bool
		outputBlocked bool
		want          time.Duration
		wantBegun     int64
		wantTable     bool
	}{
		{"every line and the output", func(string) bool { return true }, true, tableLimit + logLimit, 0, false},
		{"every line", func(string) bool { return true }, false, tableLimit + logLimit, 0, false},
		{"only the message about giving up", func(m string) bool { return m == givingUpText }, true, tableLimit + logLimit, 1, false},
		{"only the scheduler's last line", func(m string) bool { return strings.Contains(m, "scheduler") }, false, tableLimit, 1, true},
		{"only the workers' last lines", func(m string) bool { return strings.Contains(m, "worker") }, false, tableLimit, 1, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				unblock := make(chan struct{})
				logs := recordLog(t, func(message string) {
					if tt.stuck(message) {
						<-unblock
					}
				})
				s := newStopScene(t)
				s.start(t.Context())
				time.Sleep(25 * time.Second)
				release := func() {}
				if tt.outputBlocked {
					release = s.out.block()
				}
				defer release()
				synctest.Wait()
				before, begun := s.out.count(), s.out.begun.Load()

				s.cancel()
				if got := <-s.elapsed; got != tt.want {
					t.Errorf("Schedule returned %s after the stop, want %s", got, tt.want)
				}
				if tt.wantTable {
					if got := s.out.count() - before; got != 1 {
						t.Errorf("%d tables after the stop, want 1", got)
					}
				}
				close(unblock)
				synctest.Wait()
				release()
				synctest.Wait()
				if got := s.out.begun.Load() - begun; got != tt.wantBegun {
					t.Errorf("%d tables begun after the stop, want %d", got, tt.wantBegun)
				}
				if got := logs.with("giving up"); tt.wantTable && len(got) != 0 {
					t.Errorf("the log has %q although the last table was written", got)
				}
			})
		})
	}
}

func TestAProbeThatIgnoresTheStopIsNotBlamedOnTheOutput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := recordLog(t, nil)
		s := newStopScene(t)
		s.answer(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			time.Sleep(time.Minute)
			return nil, r.Context().Err()
		})
		s.start(t.Context())
		time.Sleep(25 * time.Second)
		before := s.out.count()

		s.cancel()
		if got := <-s.elapsed; got != tableLimit {
			t.Errorf("Schedule returned %s after the stop, want %s", got, tableLimit)
		}
		if got := s.out.count() - before; got != 1 {
			t.Errorf("%d tables after the stop, want 1", got)
		}
		requireWholeTable(t, s.out, map[string]string{"good": "OK", "hanging": "PENDING"})
		if got := logs.with("giving up"); len(got) != 0 {
			t.Errorf("the log has %q although the last table was written", got)
		}
		time.Sleep(time.Hour)
	})
}

func TestScheduleWithAContextThatIsAlreadyDone(t *testing.T) {
	for _, blocked := range []bool{false, true} {
		name, want := "free output", time.Duration(0)
		if blocked {
			name, want = "blocked output", tableLimit
		}
		t.Run(name, func(t *testing.T) {
			for range 20 {
				synctest.Test(t, func(t *testing.T) {
					logs := recordLog(t, nil)
					s := newStopScene(t)
					release := func() {}
					if blocked {
						release = s.out.block()
					}
					ctx, cancel := context.WithCancel(t.Context())
					cancel()
					s.start(ctx)

					if got := <-s.elapsed; got != want {
						t.Errorf("Schedule returned after %s, want %s", got, want)
					}
					if got := len(logs.with("giving up")) == 1; got != blocked {
						t.Errorf("the checker gave up: %t, want %t", got, blocked)
					}
					release()
					time.Sleep(time.Hour)
					synctest.Wait()
					if got := s.out.begun.Load(); got != 1 {
						t.Errorf("%d tables, want 1", got)
					}
					requireWholeTable(t, s.out, map[string]string{"good": "PENDING", "hanging": "PENDING"})
					if got := s.probes.Load(); got != 0 {
						t.Errorf("%d probes after the stop, want none", got)
					}
				})
			}
		})
	}
}

type failingOutput struct{ writes atomic.Int64 }

func (f *failingOutput) Write([]byte) (int, error) {
	f.writes.Add(1)
	return 0, errors.New("no space left on device")
}

func TestScheduleDoesNotWaitForAnOutputThatFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := recordLog(t, nil)
		s := newStopScene(t)
		out := &failingOutput{}
		s.c.Out = out
		s.start(t.Context())
		time.Sleep(25 * time.Second)
		synctest.Wait()
		before := out.writes.Load()
		if before != 2 {
			t.Fatalf("%d tables tried in two rounds, want 2", before)
		}

		s.cancel()
		if got := <-s.elapsed; got != 0 {
			t.Errorf("Schedule returned %s after the stop, want it at once", got)
		}
		if got := out.writes.Load() - before; got != 1 {
			t.Errorf("%d tables tried after the stop, want 1", got)
		}
		if got := logs.with("no space left on device"); len(got) != 3 {
			t.Errorf("the log has the failure %d times, want once for each of 3 tables: %q", len(got), got)
		}
		if got := logs.with("giving up"); len(got) != 0 {
			t.Errorf("the log has %q for an output that isn't blocked", got)
		}
	})
}

func TestEndpointsAnswerWhileTheCheckerWaitsForItsOutput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		recordLog(t, nil)
		s := newStopScene(t)
		s.start(t.Context())
		time.Sleep(25 * time.Second)
		release := s.out.block()
		defer release()
		time.Sleep(6 * time.Second)
		s.cancel()

		for range 3 {
			time.Sleep(500 * time.Millisecond)
			requireHealth(t, s.c, "while the checker waits", map[string]string{"good": up, "hanging": unknown})
			rec := request(s.c, http.MethodGet, "/targets")
			body := rec.Body.String()
			if rec.Code != http.StatusOK || !strings.Contains(body, `"result":"OK"`) || !strings.Contains(body, `"stale":false`) {
				t.Errorf("GET /targets = %d %s, want the results from before the stop", rec.Code, body)
			}
			if strings.Contains(body, "ERROR") {
				t.Errorf("GET /targets shows a failure caused by the stop: %s", body)
			}
		}
		if got := <-s.elapsed; got != tableLimit {
			t.Errorf("Schedule returned %s after the stop, want %s", got, tableLimit)
		}
	})
}
