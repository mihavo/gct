package checker

import (
	"context"
	"errors"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

type tableRecorder struct {
	delay  atomic.Int64
	mu     sync.Mutex
	tables []string
}

func (r *tableRecorder) Write(p []byte) (int, error) {
	time.Sleep(time.Duration(r.delay.Load()))
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tables = append(r.tables, string(p))
	return len(p), nil
}

func (r *tableRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.tables)
}

func (r *tableRecorder) last(t *testing.T) (string, map[string]string) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.tables) == 0 {
		t.Fatal("no table was printed")
	}
	table := r.tables[len(r.tables)-1]
	lines := strings.Split(strings.TrimSpace(table), "\n")
	if len(lines) < 3 {
		t.Fatalf("the last table is incomplete:\n%s", table)
	}
	outcomes := map[string]string{}
	for _, line := range lines[2 : len(lines)-1] {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			t.Fatalf("row %q has too few columns in:\n%s", line, table)
		}
		outcomes[fields[0]] = fields[3]
	}
	return table, outcomes
}

var heldResult = Result{targetName: "held", errorData: errors.New("connection refused"), outcome: OutcomeUnreachable}

var gathererExits = []struct {
	name string
	stop func(t *testing.T, c *Checker, cancel context.CancelFunc)
}{
	{"canceled while it waits", func(t *testing.T, c *Checker, cancel context.CancelFunc) {
		deliver(t, c, heldResult)
		synctest.Wait()
		cancel()
	}},
	{"canceled while it releases a target", func(t *testing.T, c *Checker, cancel context.CancelFunc) {
		c.results <- heldResult
		synctest.Wait()
		cancel()
	}},
	{"results closed", func(t *testing.T, c *Checker, cancel context.CancelFunc) {
		deliver(t, c, heldResult)
		close(c.results)
	}},
}

func TestGathererPrintsOneLastTableOnEveryExit(t *testing.T) {
	for _, tt := range gathererExits {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var targets []Target
				for _, name := range []string{"good", "bad", "healed", "broken", "held", "never"} {
					targets = append(targets, Target{Name: name, URL: "http://localhost", ExpectedStatus: 200})
				}
				c := newHealthChecker(t, 1, targets...)
				c.Config.Interval = time.Hour
				out := &tableRecorder{}
				c.Out = out
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				done := make(chan struct{})
				go func() {
					defer close(done)
					c.GatherAndPresent(ctx)
				}()

				report(t, c, "good", OutcomeOK)
				report(t, c, "bad", OutcomeFail)
				report(t, c, "healed", OutcomeTimeout)
				report(t, c, "healed", OutcomeOK)
				report(t, c, "broken", OutcomeOK)
				report(t, c, "broken", OutcomeTimeout)
				if got := out.count(); got != 0 {
					t.Fatalf("%d tables printed before the stop, want 0", got)
				}
				tt.stop(t, c, cancel)
				synctest.Wait()
				select {
				case <-done:
				default:
					t.Fatal("the gatherer did not return")
				}

				if got := out.count(); got != 1 {
					t.Fatalf("%d tables printed while stopping, want 1", got)
				}
				table, got := out.last(t)
				want := map[string]string{
					"good": "OK", "bad": "FAIL", "healed": "OK", "broken": "TIMEOUT", "held": "UNREACHABLE", "never": "PENDING",
				}
				if !maps.Equal(got, want) {
					t.Errorf("the last table shows %v, want %v", got, want)
				}
				if !strings.Contains(table, "connection refused") {
					t.Errorf("the last table lost the error of a real failure:\n%s", table)
				}
			})
		})
	}
}

var (
	colorCode = regexp.MustCompile("\x1b\\[[0-9;]*m")
	redraw    = regexp.MustCompile("^\x1b\\[([0-9]+)A\x1b\\[J")
)

func TestLastTableGoesBelowTheEarlierOneInATerminal(t *testing.T) {
	for _, tt := range gathererExits {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				terminal, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
				if err != nil {
					t.Fatal(err)
				}
				defer terminal.Close()
				screen, err := os.Create(filepath.Join(t.TempDir(), "screen"))
				if err != nil {
					t.Fatal(err)
				}
				defer screen.Close()
				printed := func() string {
					content, err := os.ReadFile(screen.Name())
					if err != nil {
						t.Fatal(err)
					}
					return string(content)
				}

				c := newHealthChecker(t, 1,
					Target{Name: "good", URL: "http://localhost", ExpectedStatus: 200},
					Target{Name: "held", URL: "http://localhost", ExpectedStatus: 200},
				)
				c.Config.Interval = time.Hour
				c.Out = terminal
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				done := make(chan struct{})
				go func() {
					defer close(done)
					c.GatherAndPresent(ctx)
				}()
				report(t, c, "good", OutcomeOK)
				*terminal = *screen
				report(t, c, "good", OutcomeOK)

				var before, table string
				for round := 1; round <= 3; round++ {
					time.Sleep(time.Hour)
					synctest.Wait()
					added := strings.TrimPrefix(printed(), before)
					before += added
					if round > 1 {
						move := redraw.FindStringSubmatch(added)
						if move == nil || move[1] != strconv.Itoa(strings.Count(table, "\n")) {
							t.Fatalf("round %d does not redraw the %d lines above it:\n%q", round, strings.Count(table, "\n"), added)
						}
						added = added[len(move[0]):]
					}
					table = added
					if !strings.Contains(table, ansiGreen) {
						t.Fatalf("round %d is not drawn for a terminal:\n%q", round, table)
					}
				}

				tt.stop(t, c, cancel)
				<-done
				after := printed()
				if !strings.HasPrefix(after, before) {
					t.Fatalf("the earlier output changed:\n%q", after)
				}
				last := colorCode.ReplaceAllString(after[len(before):], "")
				if strings.Contains(last, "\x1b") {
					t.Errorf("the last table moves the cursor or clears the screen:\n%q", last)
				}
				if got := strings.Count(last, "round at "); got != 1 || !strings.HasPrefix(last, "round at ") {
					t.Errorf("%d tables printed while stopping, want 1:\n%q", got, last)
				}
			})
		})
	}
}

type switchedContext struct {
	context.Context
	canceled atomic.Bool
}

func (s *switchedContext) Err() error {
	if s.canceled.Load() {
		return context.Canceled
	}
	return nil
}

func TestAfterTheCancelOnlyTheLastTableIsPrintedWithEarlierResults(t *testing.T) {
	tests := []struct {
		name       string
		before     []Outcome
		late       Result
		want       string
		wantHealth string
	}{
		{"cut off without a result", nil, Result{outcome: OutcomeUnknownError, errorData: context.Canceled}, "PENDING", unknown},
		{"cut off after a good result", []Outcome{OutcomeOK}, Result{outcome: OutcomeUnknownError, errorData: context.Canceled}, "OK", up},
		{"cut off after a real failure", []Outcome{OutcomeOK, OutcomeFail}, Result{outcome: OutcomeUnknownError, errorData: context.Canceled}, "FAIL", down},
		{"good result too late", []Outcome{OutcomeTimeout}, Result{outcome: OutcomeOK, statusCode: 200}, "TIMEOUT", down},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c := newHealthChecker(t, 1, Target{Name: "a", URL: "http://localhost", ExpectedStatus: 200})
				c.Config.Interval = time.Hour
				c.Config.Timeout = 24 * time.Hour
				out := &tableRecorder{}
				c.Out = out
				ctx := &switchedContext{Context: context.Background()}
				done := make(chan struct{})
				go func() {
					defer close(done)
					c.GatherAndPresent(ctx)
				}()
				for _, outcome := range tt.before {
					report(t, c, "a", outcome)
				}

				ctx.canceled.Store(true)
				tt.late.targetName = "a"
				deliver(t, c, tt.late)
				time.Sleep(3*time.Hour + time.Minute)
				synctest.Wait()
				if got := out.count(); got != 0 {
					t.Errorf("%d regular tables printed after the cancel, want 0", got)
				}
				close(c.results)
				<-done

				table, got := out.last(t)
				if got["a"] != tt.want {
					t.Errorf("the last table shows %s, want %s:\n%s", got["a"], tt.want, table)
				}
				requireHealth(t, c, "after the stop", map[string]string{"a": tt.wantHealth})
			})
		})
	}
}

type scriptedTransport func(r *http.Request) (*http.Response, error)

func (s scriptedTransport) RoundTrip(r *http.Request) (*http.Response, error) { return s(r) }

func TestScheduleEndsWithOneTableWithoutFailuresFromTheStop(t *testing.T) {
	answer := func(status int) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: http.NoBody, Header: http.Header{}}, nil
	}
	tests := []struct {
		name        string
		probeDelay  time.Duration
		outputDelay time.Duration
	}{
		{"nothing is slow", 0, 0},
		{"probes end late", time.Second, 0},
		{"the output is slow", 0, time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for range 20 {
				synctest.Test(t, func(t *testing.T) {
					var later, probing atomic.Int64
					hang := func(r *http.Request) (*http.Response, error) {
						probing.Add(1)
						defer probing.Add(-1)
						<-r.Context().Done()
						time.Sleep(tt.probeDelay)
						return nil, r.Context().Err()
					}
					var targets []Target
					for _, name := range []string{"good", "failing", "refused", "later", "hanging"} {
						targets = append(targets, Target{Name: name, URL: "http://" + name + ".internal/", ExpectedStatus: 200})
					}
					c := newHealthChecker(t, 1, targets...)
					c.Config.Interval = 2 * time.Second
					c.Config.Timeout = time.Minute
					c.client.Transport = scriptedTransport(func(r *http.Request) (*http.Response, error) {
						switch r.URL.Hostname() {
						case "good.internal":
							return answer(200)
						case "failing.internal":
							return answer(500)
						case "refused.internal":
							return nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
						case "later.internal":
							if later.Add(1) == 1 {
								return answer(200)
							}
						}
						return hang(r)
					})
					out := &tableRecorder{}
					c.Out = out
					ctx, cancel := context.WithCancel(context.Background())
					defer cancel()
					done := make(chan int, 1)
					var left int64
					go func() {
						c.Schedule(ctx)
						left = probing.Load()
						done <- out.count()
					}()

					time.Sleep(5 * time.Second)
					synctest.Wait()
					if got := later.Load(); got != 2 {
						t.Fatalf("%d probes of the target that hangs later, want 2", got)
					}
					before := out.count()
					out.delay.Store(int64(tt.outputDelay))
					cancel()
					if got := <-done; got != before+1 {
						t.Fatalf("%d tables after Schedule returned, want one more than the %d before the cancel", got, before)
					}
					if left != 0 {
						t.Errorf("%d probes were still running when Schedule returned", left)
					}

					table, got := out.last(t)
					want := map[string]string{"good": "OK", "failing": "FAIL", "refused": "UNREACHABLE", "later": "OK", "hanging": "PENDING"}
					if !maps.Equal(got, want) {
						t.Errorf("the last table shows %v, want %v", got, want)
					}
					if strings.Contains(table, "context canceled") {
						t.Errorf("the last table shows a failure caused by the stop:\n%s", table)
					}
					requireHealth(t, c, "after the stop", map[string]string{"good": up, "failing": down, "refused": down, "later": up, "hanging": unknown})
				})
			}
		})
	}
}

type exitingOutput struct {
	exitOn int
	writes int
}

func (e *exitingOutput) Write(p []byte) (int, error) {
	e.writes++
	if e.writes == e.exitOn {
		runtime.Goexit()
	}
	return len(p), nil
}

func TestScheduleReturnsWhenTheGathererIsGone(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Checker)
		exitOn int
	}{
		{"while it waits for the next round", func(c *Checker) { c.Config.Targets = nil }, 1},
		{"while it hands out a target", func(c *Checker) { c.Config.Workers = 0 }, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestChecker(t, 1, time.Second, Target{Name: "a", URL: "http://localhost"})
			tt.mutate(c)
			c.Out = &exitingOutput{exitOn: tt.exitOn}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan struct{})
			go func() {
				defer close(done)
				c.Schedule(ctx)
			}()

			select {
			case <-done:
			case <-time.After(2 * time.Second):
				cancel()
				<-done
				t.Fatal("Schedule kept running after the gatherer closed busy")
			}
		})
	}
}
