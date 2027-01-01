package checker

import (
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

const almostAnHour = time.Hour - time.Millisecond

func (s *historyScene) change(at time.Duration, names ...string) {
	s.t.Helper()
	outcome := OutcomeOK
	if readTargets(s.t, s.c).row(s.t, names[0]).Health != down {
		outcome = OutcomeFail
	}
	s.at(at).report(outcome, names...)
	synctest.Wait()
}

func (s *historyScene) keepChanging(to time.Duration, name string) {
	s.t.Helper()
	const step = 29 * time.Minute
	for at := s.clock.now().Sub(historyBase) + step; at < to; at += step {
		s.change(at, name)
	}
	s.change(to, name)
}

func (s *historyScene) requireInFile(when string, outages map[time.Duration]bool) {
	s.t.Helper()
	later := *s
	later.crash()
	later.days = 90
	later.start(1, "a")
	defer later.stop()
	listed := later.read().target(s.t, "a").Outages
	for from, want := range outages {
		got := slices.ContainsFunc(listed, func(outage historySpan) bool { return outage.From.Equal(historyBase.Add(from)) })
		if got != want {
			s.t.Fatalf("%s: the outage from %s is in the file: %t, want %t", when, from, got, want)
		}
	}
}

func startWithOldOutages(s *historyScene, starts ...time.Duration) {
	s.t.Helper()
	s.timeout, s.days = 30*time.Minute, 2
	for _, from := range starts {
		s.at(from).start(1, "a").report(OutcomeFail, "a")
		s.at(from+10*time.Minute).report(OutcomeOK, "a")
		s.stop()
	}
	s.at(10*day).start(1, "a")
}

func TestAClockThatIsAheadForLessThanAnHourCostsNoHistory(t *testing.T) {
	scenario := func(t *testing.T, how string, ahead, hold time.Duration) (bodies []string) {
		inBubble(t, func(t *testing.T, s *historyScene) {
			names := []string{"a", "starved"}
			s.timeout, s.days = 6*time.Hour, 30
			s.at(-29*day).start(1, names...)
			for i := range 140 {
				at := -29*day + time.Duration(i)*5*time.Hour
				if i == 70 {
					s.restart(at, 1, names...)
				}
				s.at(at).report([]Outcome{OutcomeOK, OutcomeOK, OutcomeTimeout}[i%3], "a")
				if i%4 == 0 {
					s.report([]Outcome{OutcomeFail, OutcomeOK}[i/4%2], "starved")
				}
			}
			s.at(0).report(OutcomeOK, names...)

			right := hold + time.Minute
			if how != "jump" {
				s.stop()
			}
			if how != "never" {
				s.at(ahead)
				if how != "jump" {
					s.start(1, names...)
				}
				s.change(ahead, names...)
				s.change(ahead+hold, names...)
				time.Sleep(historySaveInterval + time.Second)
				synctest.Wait()
				if got := s.read().KeptFrom; !got.After(historyBase) {
					t.Fatalf("kept from %s with the clock ahead, want a day after %s", got, historyBase)
				}
			}
			if how == "start and stop" {
				s.stop()
			}
			s.at(right)
			if how == "never" || how == "start and stop" {
				s.start(1, names...)
			}
			s.report(OutcomeFail, names...)
			s.at(right+time.Second).report(OutcomeFail, names...)
			for range 2 {
				s.read()
				_, body := readHistoryBody(t, s.c)
				bodies = append(bodies, body)
				s.restart(right+2*time.Second, 1, names...)
			}
		})
		return bodies
	}
	for _, hold := range []time.Duration{0, almostAnHour} {
		want := scenario(t, "never", 0, hold)
		for _, ahead := range []time.Duration{31 * day, 365 * day} {
			for _, how := range []string{"start", "start and stop", "jump"} {
				t.Run(fmt.Sprintf("%s, %s ahead for %s", how, ahead, hold), func(t *testing.T) {
					got := scenario(t, how, ahead, hold)
					for i, when := range []string{"after the clock was corrected", "after a restart"} {
						if got[i] != want[i] {
							t.Errorf("%s the answer is\n%s\nwant\n%s", when, got[i], want[i])
						}
					}
				})
			}
		}
	}
}

func TestOldHistoryIsDeletedAfterExactlyAnHourAndAfterEachMidnight(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		const oldest, older, midnight = 0, 8 * day, 10*day + 12*time.Hour
		startWithOldOutages(s, oldest, older)
		timeline := []string{"192h0m0s FAIL", "192h10m0s not running"}
		s.requireTimeline("at the start", "a", append(timeline, "240h0m0s now")...)
		s.requireInFile("at the start", map[time.Duration]bool{oldest: true, older: true})

		s.keepChanging(10*day+almostAnHour, "a")
		if outages := s.read().target(t, "a").Outages; !outages[0].From.Equal(historyBase.Add(older)) {
			t.Fatalf("the first outage before the hour is %s, want the one from %s", describeSpan(outages[0]), historyBase.Add(older))
		}
		s.requireInFile("just under an hour", map[time.Duration]bool{oldest: true, older: true})
		s.change(10*day+time.Hour, "a")
		s.requireInFile("after an hour", map[time.Duration]bool{oldest: false, older: true})

		s.keepChanging(midnight-time.Millisecond, "a")
		s.requireInFile("just before midnight", map[time.Duration]bool{oldest: false, older: true})
		s.change(midnight, "a")
		s.requireInFile("at midnight", map[time.Duration]bool{oldest: false, older: false})
	})
}

func TestTheHourBeforeDeletingStartsAgainAfterADisturbance(t *testing.T) {
	const (
		start = 10 * day
		limit = 30*time.Minute + 6*time.Second
	)
	for _, tt := range []struct {
		name    string
		at      time.Duration
		clock   time.Duration
		restart bool
		from    time.Duration
	}{
		{"a stop", 50 * time.Minute, 50*time.Minute + time.Second, true, 50*time.Minute + time.Second},
		{"a stop without a pause", 50 * time.Minute, 50 * time.Minute, true, 50 * time.Minute},
		{"a sleep", 25 * time.Minute, 25*time.Minute + limit + time.Millisecond, false, 25*time.Minute + limit + time.Millisecond},
		{"a pause as long as the limit", 25 * time.Minute, 25*time.Minute + limit, false, 0},
		{"a big set-back", 50 * time.Minute, 50*time.Minute - limit - time.Millisecond, false, 50*time.Minute - limit - time.Millisecond},
		{"a set-back as long as the limit", 50 * time.Minute, 50*time.Minute - limit, false, 0},
		{"a small set-back", 50 * time.Minute, 40 * time.Minute, false, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				startWithOldOutages(s, 0)
				s.keepChanging(start+tt.at, "a")
				if tt.restart {
					s.restart(start+tt.clock, 1, "a")
				}
				s.change(start+tt.clock, "a")
				s.keepChanging(start+tt.from+almostAnHour, "a")
				s.requireInFile("just under an hour", map[time.Duration]bool{0: true})
				s.change(start+tt.from+time.Hour, "a")
				s.requireInFile("after an hour", map[time.Duration]bool{0: false})
			})
		})
	}
}
