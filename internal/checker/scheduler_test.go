package checker

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mihavo/gct/internal/config"
)

const (
	nothingOffered = "nothing"
	loopEnded      = "the end of the loop"
)

type loopScene struct {
	t          *testing.T
	c          *Checker
	cancel     context.CancelFunc
	busyClosed bool
}

func runLoop(t *testing.T, names []string, test func(t *testing.T, s *loopScene)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		targets := make([]Target, 0, len(names))
		for _, name := range names {
			targets = append(targets, Target{Name: name, URL: "http://" + name + ".internal/", ExpectedStatus: 200})
		}
		c := newTestChecker(t, 1, time.Second, targets...)
		c.Config.Workers = 0
		c.Config.Interval = 10 * time.Second
		c.Out = &tableRecorder{}
		gatherer := make(chan struct{})
		c.now = func() time.Time {
			<-gatherer
			return time.Now()
		}

		ctx, cancel := context.WithCancel(t.Context())
		s := &loopScene{t: t, c: c, cancel: cancel}
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			c.schedule(ctx, make(chan struct{}))
		}()
		defer func() {
			cancel()
			synctest.Wait()
			if s.busyClosed {
				c.busy = make(chan string)
			}
			close(gatherer)
			<-ended
		}()
		time.Sleep(c.Config.Interval / 2)
		test(t, s)
	})
}

func (s *loopScene) tick() {
	time.Sleep(s.c.Config.Interval)
}

func (s *loopScene) closeBusy() {
	s.busyClosed = true
	close(s.c.busy)
}

func (s *loopScene) offered() string {
	synctest.Wait()
	select {
	case target, ok := <-s.c.targets:
		if !ok {
			return loopEnded
		}
		return target.Name
	default:
		return nothingOffered
	}
}

func (s *loopScene) want(names ...string) {
	s.t.Helper()
	for i, name := range names {
		if got := s.offered(); got != name {
			s.t.Fatalf("hand-out %d of %v: got %s, want %s", i+1, names, got, name)
		}
	}
}

func (s *loopScene) report(names ...string) {
	s.t.Helper()
	for _, name := range names {
		synctest.Wait()
		select {
		case s.c.busy <- name:
		default:
			s.t.Fatalf("the loop doesn't take the report of %s", name)
		}
	}
}

func TestStartErrorsAreInLowerCase(t *testing.T) {
	targets := []Target{{Name: "a", URL: "http://a.internal/", ExpectedStatus: 200}}
	tests := []struct {
		name    string
		targets []Target
		workers int
		want    string
	}{
		{"no targets", nil, 1, "no targets defined"},
		{"zero workers", targets, 0, "no workers amount defined"},
		{"negative workers", targets, -1, "no workers amount defined"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewChecker(config.CheckerConfig{
				Interval: time.Second,
				Timeout:  time.Second,
				Workers:  tt.workers,
				Targets:  tt.targets,
			})
			if err == nil || err.Error() != tt.want {
				t.Fatalf("got error %v, want exactly %q", err, tt.want)
			}
		})
	}
}

func TestTargetsAreHandedOutInConfigOrder(t *testing.T) {
	runLoop(t, []string{"c", "a", "d", "b"}, func(t *testing.T, s *loopScene) {
		s.want(nothingOffered)
		s.tick()
		s.want("c", "a", "d", "b", nothingOffered)

		s.tick()
		s.want(nothingOffered)

		s.report("b", "d", "c")
		s.want(nothingOffered)
		s.tick()
		s.want("c", "d", "b", nothingOffered)
	})
}

func TestBusyTargetGetsNoSecondTurn(t *testing.T) {
	runLoop(t, []string{"a", "b", "c"}, func(t *testing.T, s *loopScene) {
		s.tick()
		s.want("a", "b", "c", nothingOffered)
		s.report("b", "c")

		s.tick()
		s.report("a")
		s.want("b", "c", nothingOffered)

		s.report("b", "c")
		s.tick()
		s.want("a", "b", "c", nothingOffered)
	})
}

func TestReportAfterTheHandOutBeforeDoesNotFreeATargetInTime(t *testing.T) {
	const pairs = 50
	var free, busy, all []string
	for i := range pairs {
		free = append(free, fmt.Sprintf("free-%d", i))
		busy = append(busy, fmt.Sprintf("busy-%d", i))
		all = append(all, free[i], busy[i])
	}
	runLoop(t, all, func(t *testing.T, s *loopScene) {
		s.tick()
		s.want(all...)
		s.want(nothingOffered)
		s.report(free...)

		s.tick()
		for i := range pairs {
			s.want(free[i])
			s.c.busy <- busy[i]
		}
		s.want(nothingOffered)

		s.tick()
		s.want(busy...)
		s.want(nothingOffered)
	})
}

func TestWaitingTargetKeepsItsTurnWhenReportsArrive(t *testing.T) {
	runLoop(t, []string{"a", "b", "c", "d"}, func(t *testing.T, s *loopScene) {
		s.tick()
		s.want("a")
		s.report("a")
		s.want("b", "c")
		s.report("c", "b")
		s.want("d", nothingOffered)

		s.report("d")
		s.tick()
		s.want("a", "b", "c", "d", nothingOffered)
	})
}

func TestTickDuringAWaitStartsOneMorePassAfterIt(t *testing.T) {
	runLoop(t, []string{"a", "b", "c"}, func(t *testing.T, s *loopScene) {
		s.tick()
		s.want("a")
		s.report("a")
		s.tick()
		s.tick()
		s.tick()
		s.want("b", "c", "a", nothingOffered)
	})
}

func TestLoopEndsAtOnce(t *testing.T) {
	stop := func(s *loopScene) { s.cancel() }
	waiting := func(s *loopScene) {
		s.tick()
		s.want("a")
	}
	waitingAfterAReport := func(s *loopScene) {
		waiting(s)
		s.report("a")
	}
	idle := func(s *loopScene) {
		s.tick()
		s.want("a", "b", "c", nothingOffered)
	}
	tests := []struct {
		name    string
		prepare func(s *loopScene)
		end     func(s *loopScene)
	}{
		{"stop while a target waits for a worker", waiting, stop},
		{"stop while a target still waits after a report", waitingAfterAReport, stop},
		{"stop between two ticks", idle, stop},
		{"stop before the first tick", func(*loopScene) {}, stop},
		{"busy closed while a target waits for a worker", waiting, (*loopScene).closeBusy},
		{"busy closed between two ticks", idle, (*loopScene).closeBusy},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runLoop(t, []string{"a", "b", "c"}, func(t *testing.T, s *loopScene) {
				tt.prepare(s)
				tt.end(s)
				s.want(loopEnded)
			})
		})
	}
}

func TestLoopEndsWhenAStopMeetsAReport(t *testing.T) {
	for _, handedOut := range [][]string{{"a"}, {"a", "b", nothingOffered}} {
		for i := range 10 {
			t.Run(fmt.Sprintf("after %v, run %d", handedOut, i+1), func(t *testing.T) {
				runLoop(t, []string{"a", "b"}, func(t *testing.T, s *loopScene) {
					s.tick()
					s.want(handedOut...)

					synctest.Wait()
					stopped := make(chan struct{})
					var together sync.WaitGroup
					together.Go(func() {
						select {
						case s.c.busy <- "a":
						case <-stopped:
						}
					})
					together.Go(func() {
						s.cancel()
						close(stopped)
					})
					together.Wait()
					s.want(loopEnded)
				})
			})
		}
	}
}

func TestHandOutsFollowAModel(t *testing.T) {
	names := []string{"e", "b", "a", "d", "c"}
	for seed := range uint64(5) {
		t.Run(fmt.Sprintf("seed %d", seed), func(t *testing.T) {
			runLoop(t, names, func(t *testing.T, s *loopScene) {
				random := rand.New(rand.NewPCG(seed, 110))
				busy := map[string]bool{}
				position, tickWaits := len(names), false
				settle := func() {
					for {
						for position < len(names) && busy[names[position]] {
							position++
						}
						if position < len(names) || !tickWaits {
							return
						}
						position, tickWaits = 0, false
					}
				}

				for step := range 400 {
					switch action := random.IntN(10); {
					case action < 1:
						s.tick()
						tickWaits = true
						settle()
					case action < 6:
						want := nothingOffered
						if position < len(names) {
							want = names[position]
						}
						if got := s.offered(); got != want {
							t.Fatalf("step %d: got %s, want %s, busy are %v", step, got, want, busy)
						}
						if want != nothingOffered {
							busy[want] = true
							position++
							settle()
						}
					default:
						var running []string
						for _, name := range names {
							if busy[name] {
								running = append(running, name)
							}
						}
						if len(running) > 0 {
							finished := running[random.IntN(len(running))]
							s.report(finished)
							delete(busy, finished)
						}
					}
				}
			})
		})
	}
}

func TestOneWorkerProbesManyTargetsInTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var names []string
		var targets []Target
		for i := range 20 {
			name := fmt.Sprintf("target-%d", 20-i)
			names = append(names, name)
			targets = append(targets, Target{Name: name, URL: "http://" + name + ".internal/", ExpectedStatus: 200})
		}
		c := newTestChecker(t, 1, time.Minute, targets...)
		c.Config.Interval = 10 * time.Second
		c.Out = &tableRecorder{}
		var mu sync.Mutex
		var probed []string
		c.client.Transport = scriptedTransport(func(r *http.Request) (*http.Response, error) {
			mu.Lock()
			probed = append(probed, r.URL.Hostname())
			mu.Unlock()
			time.Sleep(time.Second)
			return &http.Response{StatusCode: 200, Body: http.NoBody, Header: http.Header{}}, nil
		})

		ctx, cancel := context.WithCancel(t.Context())
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			c.Schedule(ctx)
		}()
		time.Sleep(c.Config.Interval + 3*time.Duration(len(names))*time.Second - time.Second/2)
		cancel()
		<-ended

		var want []string
		for i := range names {
			want = append(want, names[i]+".internal")
		}
		if want = slices.Concat(want, want, want); !slices.Equal(probed, want) {
			t.Fatalf("probed %v, want %v", probed, want)
		}
	})
}
