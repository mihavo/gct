package checker

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestKeptDoesNotClaimADeletedLastTargetProbe(t *testing.T) {
	for _, step := range []time.Duration{time.Millisecond, time.Second} {
		t.Run(step.String(), func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				p := recordProbes(s)
				p.watchConnection()
				p.begin(0, "a")
				p.result(0, OutcomeOK, "a")
				p.result(10*time.Second, OutcomeOK, "a")
				saveAndDelete()
				s.setOnConnection(diskIsFull)
				for i := range 400 {
					p.result(10*time.Second+time.Duration(i+1)*step, []Outcome{OutcomeFail, OutcomeOK}[i%2], "a")
					if i%10 == 0 {
						synctest.Wait()
					}
				}
				saveAndDelete()
				kept, marks := p.everything("a", 0, time.Hour)
				if len(marks) == len(p.marks["a"]) {
					t.Fatal("no target probe was deleted, so this test shows nothing")
				}
				requireHonestlyKept(t, p, "on a full disk", kept, marks)
				s.setOnConnection(diskHasRoom)
				saveAndDelete()
				s.crash()
				p.begin(20*time.Minute, "a")
				kept, marks = p.everything("a", 0, time.Hour)
				requireHonestlyKept(t, p, "after a restart", kept, marks)
			})
		})
	}
}

func TestKeptDoesNotClaimTheLastStoredTargetProbeADayLater(t *testing.T) {
	for _, full := range []bool{true, false} {
		t.Run(map[bool]string{true: "full", false: "writes fail"}[full], func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				s.timeout = 30 * time.Minute
				p := recordProbes(s)
				p.watchConnection()
				p.begin(0, "a")
				p.result(0, OutcomeOK, "a")
				p.runUntil(time.Hour, 20*time.Second, "a")
				saveAndDelete()
				stored := len(p.marks["a"])
				if full {
					s.setOnConnection(diskIsFull)
				} else {
					s.onCommit(func() bool { return false })
				}
				for at := 80 * time.Minute; at <= 30*time.Hour; at += 20 * time.Minute {
					p.result(at, OutcomeOK, "a")
					if at < 23*time.Hour {
						continue
					}
					if at > 25*time.Hour+20*time.Minute {
						s.onCommit(func() bool { return true })
					}
					for range 30 {
						time.Sleep(500 * time.Millisecond)
						synctest.Wait()
						kept, marks := p.everything("a", 0, 31*time.Hour)
						requireHonestlyKept(t, p, "after "+at.String(), kept, marks)
					}
				}
				kept, marks := p.everything("a", 0, 31*time.Hour)
				t.Logf("%d stored before, kept %v, %d of %d left", stored, kept, len(marks), len(p.marks["a"]))
			})
		})
	}
}

func requireHonestlyKept(t *testing.T, p *probeScene, when string, kept []timeSpan, marks []probeMark) {
	t.Helper()
	for _, span := range kept {
		got, want := marksFrom(marks, span.from, span.to), marksFrom(p.marks["a"], span.from, span.to)
		if len(got) != len(want) {
			t.Errorf("%s: kept claims %s to %s, but %d of its %d target probes are there, and the first one is missing: %t", when, span.from, span.to, len(got), len(want), len(got) == 0 || got[0] != want[0])
		}
	}
}

func TestKeptDoesNotClaimADeletedOldTargetProbeWhileNewOnesWait(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.timeout = 30 * time.Minute
		p := recordProbes(s)
		p.watchConnection()
		p.begin(0, "a")
		p.result(0, OutcomeOK, "a")
		p.result(15*time.Minute, OutcomeOK, "a")
		saveAndDelete()
		s.setOnConnection("CREATE TRIGGER refuse BEFORE INSERT ON probes BEGIN SELECT RAISE(ABORT, 'refused'); END")
		p.runUntil(25*time.Hour, 10*time.Minute, "a")
		saveAndDelete()
		kept, marks := p.everything("a", 0, 26*time.Hour)
		if len(marksFrom(marks, 15*time.Minute, 16*time.Minute)) > 0 {
			t.Fatal("the last stored target probe wasn't deleted, so this test shows nothing")
		}
		requireHonestlyKept(t, p, "while new ones wait", kept, marks)
		s.setOnConnection("DROP TRIGGER refuse")
		saveAndDelete()
		kept, marks = p.everything("a", 0, 26*time.Hour)
		requireHonestlyKept(t, p, "after the save", kept, marks)
	})
}
