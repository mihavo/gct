package checker

import (
	"fmt"
	"os"
	"slices"
	"testing"
	"time"
)

func (p *probeScene) runUntil(to, step time.Duration, names ...string) {
	p.t.Helper()
	for at := p.ran[len(p.ran)-1].to + step; at <= to; at += step {
		for _, name := range names {
			p.result(at, p.lastOutcome(name), name)
		}
	}
}

func TestWhichBlocksStayAfterADay(t *testing.T) {
	const end = 30 * time.Hour
	changes := map[string][]time.Duration{
		"steady":                     nil,
		"at the start of a block":    {2 * time.Hour},
		"a millisecond later":        {2*time.Hour + time.Millisecond},
		"at 59.999 s":                {2*time.Hour + 59_999*time.Millisecond},
		"at 60 s":                    {2*time.Hour + time.Minute},
		"in the last millisecond":    {2*time.Hour + 10*time.Minute - time.Millisecond},
		"at midnight":                {4 * time.Hour},
		"a millisecond before":       {4*time.Hour - time.Millisecond},
		"in two blocks in a row":     {3*time.Hour + 10*time.Minute + 30*time.Second, 3*time.Hour + 20*time.Minute},
		"again in the block between": {5*time.Hour + 10*time.Second, 5*time.Hour - 7*time.Minute, 5*time.Hour + 9*time.Minute},
	}
	names := make([]string, 0, len(changes))
	type event struct {
		at   time.Duration
		name string
	}
	var events []event
	for name, times := range changes {
		names = append(names, name)
		for _, at := range times {
			events = append(events, event{at, name})
		}
	}
	slices.Sort(names)
	slices.SortFunc(events, func(a, b event) int { return int(a.at - b.at) })
	base := time.Date(1969, 12, 31, 20, 0, 0, 0, time.UTC)
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.clock.base = base
		s.timeout = 30 * time.Minute
		p := recordProbes(s)
		p.begin(0, names...)
		left := events
		for at := time.Duration(0); at <= end; at += 5 * time.Minute {
			for len(left) > 0 && left[0].at <= at {
				flipped := OutcomeFail
				if p.lastOutcome(left[0].name) == OutcomeFail {
					flipped = OutcomeOK
				}
				p.result(left[0].at, flipped, left[0].name)
				left = left[1:]
			}
			if at > 7*time.Hour && at%(20*time.Minute) != 0 {
				continue
			}
			for _, name := range names {
				p.result(at, p.lastOutcome(name), name)
			}
			if at >= day && at%(40*time.Minute) == 0 {
				saveAndDelete()
			}
		}
		p.requireOldOnesDeleted("while running")
		if kept, _ := p.everything("steady", 0, end); !slices.Equal(kept, []timeSpan{{0, 10 * time.Minute}, {end - day, end}}) {
			t.Fatalf("kept without a change is %v", kept)
		}
		if kept, _ := p.everything("at 59.999 s", 0, 6*time.Hour); !slices.Equal(kept, []timeSpan{{0, 10 * time.Minute}, {110 * time.Minute, 130 * time.Minute}}) {
			t.Fatalf("kept around a change at 59.999 s is %v", kept)
		}
		if kept, _ := p.everything("at 60 s", 0, 6*time.Hour); !slices.Equal(kept, []timeSpan{{0, 10 * time.Minute}, {120 * time.Minute, 130 * time.Minute}}) {
			t.Fatalf("kept around a change at 60 s is %v", kept)
		}
		s.stop()
		_, before := readHistoryBody(t, s.c)
		s.start(1, names...)
		if _, after := readHistoryBody(t, s.c); after != before {
			t.Fatalf("the history changed from\n%s\nto\n%s", before, after)
		}
		p.requireOldOnesDeleted("after a restart")
		for _, target := range s.read().Targets {
			for _, outage := range target.Outages {
				from := outage.From.Sub(base)
				answer, body := s.ask(target.Name, from, from+time.Millisecond)
				if len(answer.Probes) == 0 || answer.Probes[len(answer.Probes)-1].Result != *outage.Result {
					t.Fatalf("the outage of %q from %s has no target probe: %s", target.Name, from, body)
				}
			}
		}
	})
}

func TestABlockIsDeletedWhenItsLastMillisecondIsADayOld(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.timeout = 30 * time.Minute
		p := recordProbes(s)
		p.begin(0, "a")
		p.result(0, OutcomeOK, "a")
		p.result(20*time.Minute-time.Millisecond, OutcomeOK, "a")
		p.runUntil(day+15*time.Minute, 15*time.Minute, "a")
		saveAndDelete()
		p.result(day+20*time.Minute-time.Millisecond, OutcomeOK, "a")
		saveAndDelete()
		p.requireAllRecorded("a millisecond before")
		p.result(day+20*time.Minute, OutcomeOK, "a")
		saveAndDelete()
		p.requireOldOnesDeleted("exactly a day later")
		if kept, _ := p.everything("a", 0, 2*time.Hour); !slices.Equal(kept, []timeSpan{{0, 10 * time.Minute}, {20 * time.Minute, 2 * time.Hour}}) {
			t.Fatalf("kept is %v", kept)
		}
	})
}

func TestManyBlocksDeletedAtOnceAreTheSame(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.timeout = 30 * time.Minute
		names := []string{"first minute", "second minute", "steady"}
		p := recordProbes(s)
		p.begin(0, names...)
		for at := time.Duration(0); at < 30*time.Hour; at += 10 * time.Minute {
			p.result(at, p.lastOutcome(names[0]), names[0])
			p.result(at, p.lastOutcome(names[1]), names[1])
			p.result(at, OutcomeOK, "steady")
			switch at {
			case 2 * time.Hour:
				p.result(at+time.Minute-time.Millisecond, OutcomeFail, names[0])
				p.result(at+time.Minute, OutcomeFail, names[1])
			}
		}
		saveAndDelete()
		p.requireOldOnesDeleted("after one save")
		if kept, _ := p.everything("second minute", 0, 5*time.Hour); !slices.Equal(kept, []timeSpan{{0, 10 * time.Minute}, {120 * time.Minute, 130 * time.Minute}}) {
			t.Fatalf("kept around a change at 60 s is %v", kept)
		}
	})
}

func TestTargetProbesAreDeletedOnlyAfterAnHourOfRunning(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.timeout = 30 * time.Minute
		names := []string{"a", "b"}
		p := recordProbes(s)
		for i := range 4 {
			if i > 0 {
				s.stop()
			}
			p.begin(time.Duration(i)*61*time.Minute, names...)
			p.result(p.ran[i].from+time.Duration(i)*time.Second, OutcomeOK, "a")
			p.runUntil(p.ran[i].from+50*time.Minute, 5*time.Minute, names...)
			saveAndDelete()
		}
		p.requireAllRecorded("after many short runs")
		s.stop()
		const start = 30 * time.Hour
		p.begin(start, names...)
		p.runUntil(start+55*time.Minute, 5*time.Minute, names...)
		p.result(start+almostAnHour, OutcomeOK, names...)
		saveAndDelete()
		p.requireAllRecorded("just under an hour")
		p.result(start+time.Hour, OutcomeOK, names...)
		saveAndDelete()
		p.requireOldOnesDeleted("after an hour")
		if kept, _ := p.everything("b", 0, 50*time.Minute); !slices.Equal(kept, []timeSpan{{0, 10 * time.Minute}}) {
			t.Fatalf("kept of the first run is %v", kept)
		}
	})
}

func TestTheFirstHealthAfterASleepOrAGapKeepsItsBlocks(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		const limit = 30*time.Minute + 6*time.Second
		s.timeout = 30 * time.Minute
		p := recordProbes(s)
		p.begin(0, "a", "gap")
		p.result(0, OutcomeOK, "a", "gap")
		p.runUntil(time.Hour, 10*time.Minute, "a", "gap")
		p.runUntil(2*time.Hour+30*time.Second, 5*time.Minute+3*time.Second, "a")
		delete(p.health, "gap")
		p.result(2*time.Hour+30*time.Second, OutcomeOK, "gap")
		p.runUntil(4*time.Hour, 10*time.Minute, "a", "gap")
		wake := p.ran[0].to + limit + time.Millisecond
		p.ran = append(p.ran, timeSpan{wake, wake})
		p.health = map[string]Outcome{}
		p.result(wake, OutcomeOK, "a", "gap")
		p.runUntil(30*time.Hour, 10*time.Minute, "a", "gap")
		saveAndDelete()
		p.requireOldOnesDeleted("after a day")
	})
}

func TestAClockAheadForLessThanAnHourCostsNoTargetProbe(t *testing.T) {
	for _, jump := range []bool{false, true} {
		for _, hold := range []time.Duration{0, almostAnHour, time.Hour} {
			t.Run(fmt.Sprintf("jump %t, hold %s", jump, hold), func(t *testing.T) {
				inBubble(t, func(t *testing.T, s *historyScene) {
					s.timeout = 2 * time.Hour
					p := recordProbes(s)
					p.begin(0, "a")
					p.result(0, OutcomeOK, "a")
					p.runUntil(20*time.Hour, 20*time.Minute, "a")
					if !jump {
						s.stop()
					}
					s.at(365 * day)
					if !jump {
						s.start(1, "a")
					}
					for _, at := range []time.Duration{0, hold} {
						s.at(365*day+at).report(OutcomeFail, "a")
						saveAndDelete()
					}
					right := 20*time.Hour + hold + time.Minute
					p.ran = append(p.ran, timeSpan{right, right})
					p.result(right, OutcomeOK, "a")
					p.result(right+time.Minute, OutcomeOK, "a")
					saveAndDelete()
					if hold == time.Hour {
						if kept, marks := p.everything("a", 0, 20*time.Hour); len(kept)+len(marks) > 0 {
							t.Fatalf("kept after an hour with a wrong clock is %v, so this test can't see a deletion", kept)
						}
						return
					}
					p.requireAllRecorded("after the clock was corrected")
					s.restart(right+time.Minute, 1, "a")
					p.requireAllRecorded("after a restart")
				})
			})
		}
	}
}

func TestBlocksAroundChangesGoWithTheRestOfTheHistory(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		const midnight = 12 * time.Hour
		s.timeout, s.days = 2*time.Hour, 2
		p := recordProbes(s)
		p.begin(0, "a", "b")
		p.result(0, OutcomeOK, "a", "b")
		p.runUntil(6*time.Hour, 30*time.Minute, "a", "b")
		p.result(6*time.Hour+30*time.Second, OutcomeFail, "a")
		p.runUntil(midnight+30*time.Second, time.Hour-time.Second, "a", "b")
		p.result(midnight+30*time.Second, OutcomeOK, "a")
		p.result(midnight+5*time.Minute, OutcomeFail, "b")
		p.runUntil(midnight+2*day-10*time.Minute, time.Hour, "a", "b")
		p.result(midnight+2*day-time.Millisecond, p.lastOutcome("a"), "a")
		saveAndDelete()
		p.requireOldOnesDeleted("before midnight")
		p.keptFrom = midnight
		p.runUntil(midnight+2*day+time.Hour, 30*time.Minute, "a", "b")
		saveAndDelete()
		p.requireOldOnesDeleted("before the retention time")
		p.runUntil(midnight+3*day-10*time.Minute, time.Hour, "a", "b")
		p.result(midnight+3*day-time.Millisecond, p.lastOutcome("a"), "a")
		saveAndDelete()
		p.requireOldOnesDeleted("just before the retention time")
		p.result(midnight+3*day, p.lastOutcome("a"), "a")
		saveAndDelete()
		p.keptFrom = midnight + day
		p.requireOldOnesDeleted("at the retention time")
		for _, name := range p.names {
			if kept, marks := p.everything(name, 0, midnight+day); len(kept)+len(marks) > 0 {
				t.Fatalf("%q still has %v and %v after the retention time", name, kept, marks)
			}
		}
	})
}

func TestTheFileStopsGrowing(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.withoutDiskWaits()
		s.timeout, s.days = 30*time.Minute, 1
		s.start(1, "a", "b")
		size := func() int64 {
			saveAndDelete()
			info, err := os.Stat(s.path)
			if err != nil {
				t.Fatal(err)
			}
			return info.Size()
		}
		var early int64
		for at := time.Duration(0); at <= 7*day; at += 15 * time.Minute {
			outcome := OutcomeOK
			if at%(7*time.Hour) < 20*time.Minute {
				outcome = OutcomeFail
			}
			s.at(at).report(outcome, "a").report(OutcomeOK, "b")
			if at%(6*time.Hour) == 0 {
				saveAndDelete()
			}
			if at == 3*day {
				early = size()
			}
		}
		if late := size(); late > early+early/4 {
			t.Fatalf("the file has %d bytes after 7 days, and %d after 3", late, early)
		}
		if kept, marks := s.everything("b", 4*day, 5*day); len(kept)+len(marks) > 0 {
			t.Fatalf("a steady target still has %v and %d target probes from days ago", kept, len(marks))
		}
	})
}
