package checker

import (
	"database/sql"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func (p *probeScene) burst(from time.Duration, changes int, names ...string) time.Duration {
	p.t.Helper()
	for i := range changes {
		from += time.Second
		p.result(from, []Outcome{OutcomeFail, OutcomeOK}[i%2], names...)
	}
	return from
}

const filled = 6 * time.Minute

func twoDisks(t *testing.T, s *historyScene) (p, q *probeScene, both func(func(*probeScene))) {
	p, q = recordProbes(s), recordProbes(newHistoryScene(t))
	q.settle = synctest.Wait
	p.watchConnection()
	return p, q, func(do func(*probeScene)) {
		do(p)
		do(q)
	}
}

func (p *probeScene) fill(to time.Duration, names ...string) {
	p.t.Helper()
	p.begin(0, names...)
	p.result(5*time.Second, OutcomeOK, names...)
	for at := 6 * time.Second; at <= to; at += time.Second {
		p.recordQuickly(at, names...)
	}
}

func requireSameHistory(t *testing.T, when string, p, q *probeScene) {
	t.Helper()
	_, got := readHistoryBody(t, p.c)
	if _, want := readHistoryBody(t, q.c); got != want {
		t.Fatalf("%s the history is\n%.2000s\nwant\n%.2000s", when, got, want)
	}
}

func TestADeletionThatFailsCostsNothing(t *testing.T) {
	log := recordLog(t, nil)
	inBubble(t, func(t *testing.T, s *historyScene) {
		p, q, both := twoDisks(t, s)
		both(func(scene *probeScene) { scene.fill(filled, "a", "b") })
		saveAndDelete()
		s.setOnConnection(diskIsFull)
		var commits atomic.Int64
		s.onCommit(func() bool {
			commits.Add(1)
			return false
		})
		both(func(scene *probeScene) { scene.burst(filled, 120, "a") })
		saveAndDelete()
		p.requireAllRecorded("while no deletion works")
		requireSameHistory(t, "while no deletion works", p, q)
		if errors := log.with("ERROR "); len(errors) != 1 || len(log.with("ERROR "+storingFailed)) != 1 {
			t.Fatalf("the log has %v, want one error", errors)
		}
		if commits.Load() == 0 {
			t.Fatal("no deletion was tried, so this test shows nothing")
		}
		s.onCommit(func() bool { return true })
		saveAndDelete()
		both(func(scene *probeScene) { scene.crash().start(1, "a", "b") })
		requireSameHistory(t, "after a crash", p, q)
	})
}

func TestAClockChangeWhileRoomIsMadeChangesNoHealth(t *testing.T) {
	for _, jump := range []time.Duration{-5 * time.Minute, 5 * time.Minute} {
		t.Run(jump.String(), func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				p, q, both := twoDisks(t, s)
				both(func(scene *probeScene) { scene.fill(filled, "a", "b") })
				saveAndDelete()
				s.setOnConnection(diskIsFull)
				var slow atomic.Int64
				s.onCommit(func() bool {
					if slow.Add(1) <= 8 {
						time.Sleep(1500 * time.Millisecond)
					}
					return true
				})
				at := filled
				both(func(scene *probeScene) { at = scene.burst(filled, 120, "a") })
				synctest.Wait()
				if answer, body := s.ask("b", 0, time.Hour); !answer.Available || slow.Load() > 2 {
					t.Fatalf("while room is made, an answer came after %d writes: %.300s", slow.Load(), body)
				}
				for step := range 4 {
					time.Sleep(700 * time.Millisecond)
					at += jump
					both(func(scene *probeScene) {
						scene.at(at).report(OutcomeFail, "b")
						scene.at(at+time.Duration(step)*time.Second).report(OutcomeOK, "a")
					})
				}
				if slow.Load() < 2 || slow.Load() > 8 {
					t.Fatalf("%d writes when the clock changed for the last time, so this test shows nothing", slow.Load())
				}
				for range 3 {
					saveAndDelete()
				}
				requireSameHistory(t, "after the clock changes", p, q)
				both(func(scene *probeScene) { scene.crash().at(time.Hour).start(1, "a", "b") })
				requireSameHistory(t, "after a crash", p, q)
				s.ask("a", 0, time.Hour)
			})
		})
	}
}

func TestAStopWhileRoomIsMade(t *testing.T) {
	for _, slow := range []time.Duration{1200 * time.Millisecond, 2 * time.Second} {
		t.Run(slow.String(), func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				p, _, both := twoDisks(t, s)
				both(func(scene *probeScene) { scene.fill(5*filled, "a") })
				saveAndDelete()
				s.setOnConnection(diskIsFull)
				var commits, delay atomic.Int64
				delay.Store(int64(slow))
				s.onCommit(func() bool {
					commits.Add(1)
					time.Sleep(time.Duration(delay.Load()))
					return true
				})
				end := time.Duration(0)
				both(func(scene *probeScene) { end = scene.burst(5*filled, 1200, "a") })
				synctest.Wait()
				if slow < historyReadTimeout {
					if answer, body := s.ask("a", 0, time.Hour); !answer.Available {
						t.Fatalf("while room is made the answer is %s", body)
					}
				}
				began := time.Now()
				both(func(scene *probeScene) { scene.stop() })
				if took := time.Since(began); took > 2*historyStopTimeout {
					t.Fatalf("the stop took %s", took)
				}
				before := commits.Load()
				time.Sleep(time.Minute)
				if late := commits.Load() - before; late > 1 {
					t.Fatalf("%d writes began after the stop", late)
				}
				delay.Store(0)
				both(func(scene *probeScene) { scene.begin(end+time.Minute, "a") })
				for _, name := range p.names {
					kept, marks := p.everything(name, 0, time.Hour)
					p.requireHonest("after the stop", name, kept, marks)
					if before == 0 || len(marks) == 0 || len(marks) == len(p.marks[name]) {
						t.Fatalf("%d of %d target probes are left after %d writes, so this test shows nothing", len(marks), len(p.marks[name]), before)
					}
				}
			})
		})
	}
}

func TestAFullDiskWithoutTargetProbesKeepsHealthInMemory(t *testing.T) {
	for _, file := range []string{"version 1", "only kept times", "a few target probes"} {
		t.Run(file, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				p, q, both := twoDisks(t, s)
				start := time.Hour
				if file == "version 1" {
					old, _ := versionOneHistory(t)
					both(func(scene *probeScene) {
						if err := os.WriteFile(scene.path, old, 0o600); err != nil {
							t.Fatal(err)
						}
					})
					s.onCommit(func() bool { return false })
				}
				both(func(scene *probeScene) { scene.begin(start, "a", "b") })
				s.setOnConnection(diskIsFull)
				s.onCommit(func() bool { return true })
				if file == "a few target probes" {
					both(func(scene *probeScene) { scene.result(start+time.Second, OutcomeOK, "a", "b") })
				}
				if file != "version 1" {
					both(func(scene *probeScene) {
						scene.at(start + 10*time.Second)
						scene.c.history.mark(scene.clock.now())
					})
					saveAndDelete()
				}
				both(func(scene *probeScene) { scene.burst(start+10*time.Second, 150, "a") })
				for range 3 {
					saveAndDelete()
					requireSameHistory(t, "on a full disk", p, q)
					if file == "version 1" {
						for _, name := range p.names {
							_, marks := p.everything(name, 0, 2*time.Hour)
							requireMarks(t, "on a full disk: "+name, marks, p.marks[name])
						}
					}
				}
				s.setOnConnection(diskHasRoom)
				time.Sleep(2 * historyRetryInterval)
				both(func(scene *probeScene) { scene.crash().start(1, "a", "b") })
				requireSameHistory(t, "with room again", p, q)
				if _, marks := p.everything("a", 0, 2*time.Hour); file == "version 1" && len(marks) < 150 {
					t.Fatalf("only %d target probes were stored with room again", len(marks))
				}
			})
		})
	}
}

func TestTheOldestBlockGoesForEveryTarget(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		p := recordProbes(s)
		p.watchConnection()
		names := []string{"a", "b", "silent", "late"}
		p.begin(0, names...)
		for at := 5 * time.Second; at < 40*time.Minute; at += 3 * time.Second {
			p.result(at, OutcomeOK, "a", "b")
			if at >= 25*time.Minute {
				p.result(at, OutcomeOK, "late")
			}
		}
		saveAndDelete()
		s.setOnConnection(diskIsFull)
		first := func(name string) time.Duration {
			kept, marks := p.everything(name, 0, 2*time.Hour)
			p.requireHonest("on a full disk", name, kept, marks)
			return kept[0].from
		}
		at := 40 * time.Minute
		for first("a") == 0 {
			if at > 100*time.Minute {
				t.Fatal("no target probe was deleted, so this test shows nothing")
			}
			for i := range 10 {
				at += time.Second
				p.result(at, []Outcome{OutcomeFail, OutcomeOK}[i%2], "a")
			}
			synctest.Wait()
		}
		got := []time.Duration{first("a"), first("b"), first("silent"), first("late")}
		if got[0]%(10*time.Minute) != 0 && got[1]%(10*time.Minute) != 0 || (got[0]-got[1]).Abs() > 10*time.Minute || got[2] != 0 {
			t.Fatalf("kept begins at %v for %v", got, names)
		}
		if got[3] != 0 && min(got[0], got[1]) < 20*time.Minute {
			t.Fatalf("kept begins at %v for %v, so not the oldest went first", got, names)
		}
	})
}

func TestKeptStaysInsideAPeriodWithFractions(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.withoutDiskWaits()
		s.start(1, "a")
		for _, at := range []time.Duration{0, 5 * time.Second, 15 * time.Second} {
			s.at(at).report(OutcomeOK, "a")
		}
		saveAndDelete()
		s.at(20 * time.Second)
		const ms, us = time.Millisecond, time.Microsecond
		for _, test := range []struct {
			from, to time.Duration
			kept     []timeSpan
			marks    int
		}{
			{0, 5 * time.Second, []timeSpan{{0, 5 * time.Second}}, 1},
			{0, 5*time.Second + us, []timeSpan{{0, 5 * time.Second}}, 2},
			{5*time.Second + us, 5*time.Second + 2*us, nil, 0},
			{5*time.Second + us, 5*time.Second + 2*ms + us, []timeSpan{{5*time.Second + ms, 5*time.Second + 2*ms}}, 0},
			{us, 12*time.Second + us, []timeSpan{{ms, 12 * time.Second}}, 1},
			{10 * time.Second, 15*time.Second + 999*us, []timeSpan{{10 * time.Second, 15 * time.Second}}, 1},
			{-time.Second, us, nil, 1},
		} {
			kept, marks := s.everything("a", test.from, test.to)
			if !slices.Equal(kept, test.kept) || len(marks) != test.marks {
				t.Errorf("from %s to %s: kept %v and %v, want %v and %d", test.from, test.to, kept, marks, test.kept, test.marks)
			}
		}
	})
}

func TestEnoughRoomIsMadeAtOnce(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		p, q, both := twoDisks(t, s)
		both(func(scene *probeScene) { scene.fill(2*filled, "a") })
		saveAndDelete()
		s.setOnConnection(diskIsFull)
		both(func(scene *probeScene) { scene.burst(2*filled, 320, "a") })
		both(func(scene *probeScene) { scene.crash().at(time.Hour).start(1, "a") })
		requireSameHistory(t, "after a crash", p, q)
	})
}

func TestReplacedHealthWithoutTargetProbesIsGoneAfterARestart(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.withoutDiskWaits()
		s.watchConnection()
		s.start(1, "a", "b")
		for at := time.Duration(0); at < time.Minute; at += 10 * time.Second {
			s.at(at).report(OutcomeOK, "a", "b")
		}
		saveAndDelete()
		var commits atomic.Int64
		s.onCommit(func() bool { return commits.Add(1)%2 == 0 })
		s.at(time.Minute).report(OutcomeFail, "a")
		synctest.Wait()
		for _, at := range []time.Duration{40 * time.Second, 50 * time.Second, time.Minute - time.Millisecond} {
			s.at(at).report(OutcomeOK, "b")
		}
		synctest.Wait()
		s.crash().at(time.Minute-time.Millisecond).start(1, "a", "b")
		s.at(70*time.Second).report(OutcomeOK, "b")
		saveAndDelete()
		s.restart(71*time.Second, 1, "a", "b")
		if outages := s.read().target(t, "a").Outages; len(outages) != 0 {
			t.Fatalf("a replaced outage is back: %s", describeAll(outages))
		}
	})
}

func TestOldHealthIsReplacedWhenItsTargetProbesAreGone(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		p, q := recordProbes(s), recordProbes(newHistoryScene(t))
		for _, scene := range []*probeScene{p, q} {
			scene.settle = synctest.Wait
			scene.fill(time.Hour, "a")
			saveAndDelete()
			scene.stop()
		}
		db, err := sql.Open("sqlite", p.path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("DELETE FROM probes; DELETE FROM kept"); err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		for _, scene := range []*probeScene{p, q} {
			scene.at(30*time.Minute).start(1, "a")
			scene.at(30*time.Minute+time.Second).report(OutcomeFail, "a")
			scene.at(30*time.Minute+2*time.Second).report(OutcomeFail, "a")
			saveAndDelete()
			scene.restart(30*time.Minute+3*time.Second, 1, "a")
		}
		requireSameHistory(t, "after the clock was set back", p, q)
		for _, day := range p.read().target(t, "a").Days {
			if day.HealthyMS != nil && *day.HealthyMS > (30 * time.Minute).Milliseconds() {
				t.Fatalf("%d ms are healthy, but only 30 minutes were", *day.HealthyMS)
			}
		}
	})
}
