package checker

import (
	"net/http"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestAFailedWriteCostsNoTargetProbe(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		old, _ := versionOneHistory(t)
		if err := os.WriteFile(s.path, old, 0o600); err != nil {
			t.Fatal(err)
		}
		p := recordProbes(s)
		p.watchConnection()
		var commits, failures atomic.Int64
		failures.Store(2)
		s.onCommit(func() bool { return commits.Add(1) > failures.Load() })
		const start = time.Hour
		p.begin(start, "a", "b")
		p.ran[0].from += time.Millisecond
		for round := range 6 {
			synctest.Wait()
			commits.Store(0)
			failures.Store(int64(round % 4))
			for second := range 20 {
				at := start + time.Duration(round*20+second)*time.Second
				p.result(at, []Outcome{OutcomeOK, OutcomeFail}[round%2], "a")
				p.result(at, OutcomeOK, "b")
			}
			for range 3 {
				saveAndDelete()
				p.requireAllRecorded("after failed writes")
			}
			if commits.Load() <= failures.Load() {
				t.Fatalf("only %d writes with %d failures", commits.Load(), failures.Load())
			}
		}
		s.crash().start(1, "a", "b")
		p.requireAllRecorded("after a crash")
	})
}

func TestKeptCoversOnlyThePartThatWasSaved(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		p := recordProbes(s)
		p.watchConnection()
		p.begin(0, "a")
		p.result(0, OutcomeOK, "a")
		saveAndDelete()
		var allowed atomic.Int64
		s.onCommit(func() bool { return allowed.Add(-1) >= 0 })
		for i := range 140 {
			p.recordQuickly(time.Duration(i+1)*100*time.Millisecond, "a")
		}
		for range 6 {
			saveAndDelete()
		}
		allowed.Store(1)
		saveAndDelete()
		s.stop()
		time.Sleep(time.Second)
		s.onCommit(func() bool { return true })
		p.begin(20*time.Minute, "a")
		kept, marks := p.everything("a", 0, time.Hour)
		p.requireHonest("after a crash", "a", kept, marks)
		if len(marks) < minProbesAtOnce || len(marks) == len(p.marks["a"]) || len(kept) == 0 {
			t.Fatalf("%d target probes and %v are kept, want a part of them", len(marks), kept)
		}
	})
}

func TestASlowDiskHoldsUpNoAnswer(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		p := recordProbes(s)
		p.watchConnection()
		p.begin(0, "a")
		p.result(0, OutcomeOK, "a")
		saveAndDelete()
		const slow = time.Minute
		s.onCommit(func() bool {
			time.Sleep(slow)
			return true
		})
		p.result(time.Second, OutcomeFail, "a")
		p.result(2*time.Second, OutcomeFail, "a")
		synctest.Wait()
		began := time.Now()
		p.result(3*time.Second, OutcomeOK, "a")
		for _, path := range []string{"/health", "/targets", "/history"} {
			if rec := request(s.c, http.MethodGet, path); rec.Code != http.StatusOK {
				t.Fatalf("GET %s = %d on a slow disk, want 200", path, rec.Code)
			}
		}
		if took := time.Since(began); took > 0 {
			t.Fatalf("a slow disk held up a result or an answer for %s", took)
		}
		if answer, body := s.ask("a", 0, time.Hour); answer.Available || time.Since(began) != historyReadTimeout {
			t.Fatalf("on a slow disk the target probes took %s: %s", time.Since(began), body)
		}
		s.onCommit(func() bool { return true })
		time.Sleep(2 * slow)
		p.requireAllRecorded("after the slow write")
	})
}

func TestTargetProbesWaitWithTheHistoryAfterARestart(t *testing.T) {
	for _, when := range []string{"before the file is open", "before anything is saved"} {
		t.Run(when, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				p := recordProbes(s)
				p.watchConnection()
				p.begin(0, "a")
				p.result(0, OutcomeOK, "a")
				p.result(10*time.Second, OutcomeOK, "a")
				p.result(20*time.Second, OutcomeFail, "a")
				s.stop()
				time.Sleep(time.Second)
				opened := make(chan struct{})
				goOn := sync.OnceFunc(func() { close(opened) })
				defer goOn()
				if when == "before the file is open" {
					s.onOpening(func() { <-opened })
				} else {
					goOn = lockHistory(t, s.path, "IMMEDIATE")
				}
				s.at(15*time.Second).start(1, "a").report(OutcomeTimeout, "a")
				s.at(17*time.Second).report(OutcomeOK, "a")
				synctest.Wait()
				want := append(slices.Clone(p.marks["a"]), probeMark{20 * time.Second, "TIMEOUT 1"}, probeMark{20 * time.Second, "OK 0"})
				check := func(when string) {
					t.Helper()
					_, marks := p.everything("a", 0, time.Hour)
					requireMarks(t, when, marks, want)
				}
				if when == "before anything is saved" {
					check("while nothing can be saved")
				}
				goOn()
				saveAndDelete()
				check("after the save")
				s.at(30*time.Second).report(OutcomeOK, "a")
				want = append(want, probeMark{30 * time.Second, "OK 0"})
				saveAndDelete()
				s.restart(31*time.Second, 1, "a")
				check("after a restart")
			})
		})
	}
}
