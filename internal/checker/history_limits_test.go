package checker

import (
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mihavo/gct/internal/config"
)

const (
	cycleLength = 15 * time.Second
	manyCycles  = 1020
)

func dayTotals(target historyTarget) string {
	var lines []string
	for _, total := range target.Days {
		lines = append(lines, fmt.Sprintf("%s %s %s", total.Day,
			time.Duration(*total.HealthyMS)*time.Millisecond, time.Duration(*total.UnhealthyMS)*time.Millisecond))
	}
	return strings.Join(lines, ", ")
}

func (s *historyScene) requireDays(when, name, want string) {
	s.t.Helper()
	if got := dayTotals(s.read().target(s.t, name)); got != want {
		s.t.Fatalf("%s: days of %q are\n  %s\nwant\n  %s", when, name, got, want)
	}
}

func TestAnOutageOverMidnightCountsInBothUTCDays(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.clock.base = historyBase.In(time.FixedZone("ahead", 14*3600))
		midnight := 12 * time.Hour
		s.at(midnight-10*time.Second).start(1, "a").report(OutcomeOK, "a")
		s.at(midnight-4*time.Second).report(OutcomeFail, "a")
		s.at(midnight)
		s.requireDays("at midnight", "a", "2026-05-20 6s 4s")
		s.at(midnight + time.Millisecond)
		s.requireDays("just after midnight", "a", "2026-05-20 6s 4s, 2026-05-21 0s 1ms")
		s.at(midnight+3*time.Second).report(OutcomeOK, "a")
		s.at(midnight+5*time.Second).report(OutcomeOK, "a")
		timeline := []string{"11h59m50s healthy", "11h59m56s FAIL", "12h0m3s healthy", "12h0m5s now"}
		for _, when := range []string{"while running", "after a restart"} {
			s.requireDays(when, "a", "2026-05-20 6s 4s, 2026-05-21 2s 3s")
			s.requireTimeline(when, "a", timeline...)
			s.restart(midnight+5*time.Second, 1, "a")
		}
	})
}

func TestEveryKindOfTimeAddsUpOverMidnight(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		midnight := 12 * time.Hour
		s.at(midnight-40*time.Second).start(1, "stopped", "starved")
		s.report(OutcomeOK, "stopped", "starved")
		for at := midnight - 30*time.Second; at < midnight; at += 10 * time.Second {
			s.at(at).report(OutcomeOK, "stopped")
		}
		s.restart(midnight+7*time.Second, 1, "stopped", "starved")
		s.at(midnight+9*time.Second).report(OutcomeFail, "stopped", "starved")
		s.at(midnight + 12*time.Second)
		s.requireTimeline("after a stop over midnight", "stopped", "11h59m20s healthy", "11h59m50s not running", "12h0m7s no data", "12h0m9s FAIL goes on", "12h0m12s now")
		s.requireTimeline("after a stop over midnight", "starved", "11h59m20s no data", "11h59m50s not running", "12h0m7s no data", "12h0m9s FAIL goes on", "12h0m12s now")
		s.requireDays("after a stop over midnight", "stopped", "2026-05-20 30s 0s, 2026-05-21 0s 3s")
		s.requireDays("after a stop over midnight", "starved", "2026-05-21 0s 3s")
	})
}

func TestMoreThanAThousandEntriesKeepTheTotalsExact(t *testing.T) {
	const (
		cutAt  = manyCycles - 1000 - 1
		length = manyCycles * cycleLength
	)
	for _, tt := range []struct {
		name          string
		first         Outcome
		second        Outcome
		gap           bool
		outages       int
		noData        int
		completeFrom  time.Duration
		healthyPart   time.Duration
		unhealthyPart time.Duration
	}{
		{"outages", OutcomeFail, OutcomeOK, false, 1000, 0, cutAt*cycleLength + time.Second, 14 * time.Second, time.Second},
		{"times without data", OutcomeOK, OutcomeOK, true, 0, 1000, (cutAt + 1) * cycleLength, time.Second, 0},
		{"both", OutcomeFail, OutcomeFail, true, 1000, 1000, (cutAt + 1) * cycleLength, 0, time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				s.start(1, "busy", "quiet")
				unlock := lockHistory(t, s.path, "IMMEDIATE")
				for i := range manyCycles {
					from := time.Duration(i) * cycleLength
					s.at(from).report(tt.first, "busy").report(OutcomeOK, "quiet")
					s.at(from+time.Second).report(tt.second, "busy")
					s.at(from+8*time.Second).report(OutcomeOK, "quiet")
					if !tt.gap {
						s.report(OutcomeOK, "busy")
					}
				}
				s.at(length).report(OutcomeOK, "busy", "quiet")

				for _, when := range []string{"before the save", "after the save", "after a restart", "after a second restart"} {
					answer := s.read()
					busy, quiet := answer.target(t, "busy"), answer.target(t, "quiet")
					if len(busy.Outages) != tt.outages || len(busy.NoData) != tt.noData {
						t.Fatalf("%s: %d outages and %d times without data, want %d and %d", when, len(busy.Outages), len(busy.NoData), tt.outages, tt.noData)
					}
					if got := busy.CompleteFrom.Sub(historyBase); got != tt.completeFrom {
						t.Fatalf("%s: complete from %s, want %s", when, got, tt.completeFrom)
					}
					if tt.outages > 0 {
						for i, outage := range busy.Outages {
							from := historyBase.Add(time.Duration(cutAt+1+i) * cycleLength)
							if !outage.From.Equal(from) || !outage.To.Equal(from.Add(time.Second)) {
								t.Fatalf("%s: outage %d is %s, want one from %s for a second", when, i, describeSpan(outage), from)
							}
						}
					}
					if want := fmt.Sprintf("2026-05-20 %s %s", manyCycles*tt.healthyPart, manyCycles*tt.unhealthyPart); dayTotals(busy) != want {
						t.Fatalf("%s: days = %s, want %s", when, dayTotals(busy), want)
					}
					if !quiet.CompleteFrom.Equal(answer.KeptFrom) {
						t.Fatalf("%s: the other target is complete from %s, want %s", when, quiet.CompleteFrom, answer.KeptFrom)
					}
					requireTimelineOf(t, when, answer, "quiet", "0s healthy", length.String()+" now")
					if when == "before the save" {
						unlock()
						time.Sleep(2 * time.Second)
						synctest.Wait()
					} else {
						s.restart(length, 1, "busy", "quiet")
					}
				}
			})
		})
	}
}

func TestExactlyAThousandEntriesAreComplete(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a")
		unlock := lockHistory(t, s.path, "IMMEDIATE")
		for i := range 1000 {
			s.at(time.Duration(2*i)*time.Second).report(OutcomeFail, "a")
			s.at(time.Duration(2*i+1)*time.Second).report(OutcomeOK, "a")
		}
		answer := s.read()
		if a := answer.target(t, "a"); len(a.Outages) != 1000 || !a.CompleteFrom.Equal(answer.KeptFrom) {
			t.Fatalf("%d outages, complete from %s, want 1000 from %s", len(a.Outages), a.CompleteFrom, answer.KeptFrom)
		}
		unlock()
		time.Sleep(2 * time.Second)
		s.at(2000*time.Second).report(OutcomeFail, "a")
		answer = s.read()
		if a := answer.target(t, "a"); len(a.Outages) != 1000 || !a.CompleteFrom.Equal(historyBase.Add(time.Second)) || a.Outages[999].To != nil {
			t.Fatalf("%d outages, complete from %s, want 1000 from %s with the last one going on", len(a.Outages), a.CompleteFrom, historyBase.Add(time.Second))
		}
	})
}

func TestRetentionDecidesTheFirstDay(t *testing.T) {
	for _, tt := range []struct {
		days     int
		keptFrom string
		complete int
	}{
		{0, "2026-05-23", 89},
		{1, "2026-08-19", 1},
		{30, "2026-07-21", 30},
		{89, "2026-05-23", 89},
		{90, "2026-05-23", 89},
		{365, "2026-05-23", 89},
		{1 << 40, "2026-05-23", 89},
	} {
		t.Run(fmt.Sprintf("%d days", tt.days), func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				s.timeout, s.days = 40*day, tt.days
				s.start(1, "steady", "down")
				s.report(OutcomeOK, "steady").report(OutcomeFail, "down")
				for at := 23 * day; at <= 92*day; at += 23 * day {
					s.at(at).report(OutcomeOK, "steady").report(OutcomeFail, "down")
				}
				for _, when := range []string{"while running", "after a restart"} {
					answer := s.read()
					if got := answer.KeptFrom.Format(time.DateOnly); got != tt.keptFrom {
						t.Fatalf("%s: kept from %s, want %s", when, got, tt.keptFrom)
					}
					for name, health := range map[string]string{"steady": "%s 24h0m0s 0s", "down": "%s 0s 24h0m0s"} {
						target := answer.target(t, name)
						if len(target.Days) != tt.complete+1 {
							t.Fatalf("%s: %d days of %q, want %d", when, len(target.Days), name, tt.complete+1)
						}
						today := map[string]string{"steady": "2026-08-20 12h0m0s 0s", "down": "2026-08-20 0s 12h0m0s"}[name]
						var want []string
						for i := range tt.complete {
							want = append(want, fmt.Sprintf(health, answer.KeptFrom.AddDate(0, 0, i).Format(time.DateOnly)))
						}
						if got := dayTotals(target); got != strings.Join(append(want, today), ", ") {
							t.Fatalf("%s: days of %q = %s", when, name, got)
						}
					}
					if len(answer.Running) != 1 || !answer.Running[0].From.Equal(answer.KeptFrom) {
						t.Fatalf("%s: running = %v, want one entry from %s", when, answer.Running, answer.KeptFrom)
					}
					s.restart(92*day, 1, "steady", "down")
				}
			})
		})
	}
}

func TestDeletingOldHistoryLeavesTheKeptTimeAlone(t *testing.T) {
	scenario := func(t *testing.T, days int) (bodies []string) {
		inBubble(t, func(t *testing.T, s *historyScene) {
			s.timeout, s.days = 3*day, days
			s.start(1, "changing", "down")
			s.report(OutcomeOK, "changing").report(OutcomeTimeout, "down")
			for i := range 30 {
				at := time.Duration(i) * 13 * time.Hour
				outcome := OutcomeOK
				if i%3 == 1 {
					outcome = OutcomeFail
				}
				s.at(at).report(outcome, "changing").report(OutcomeUnreachable, "down")
				if i%11 == 10 {
					s.restart(at+7*time.Hour, 1, "changing", "down")
				}
				synctest.Wait()

				answer := s.read()
				from := answer.Now.Truncate(day).AddDate(0, 0, -2)
				body := fmt.Sprintln(answer.Now, periodsSince(answer.Running, from))
				for _, target := range answer.Targets {
					kept := slices.DeleteFunc(target.Days, func(d historyDay) bool { return d.Day < from.Format(time.DateOnly) })
					body += fmt.Sprintln(target.Name, dayTotals(historyTarget{Days: kept}), periodsSince(target.NoData, from), periodsSince(target.Outages, from))
				}
				bodies = append(bodies, body)
			}
		})
		return bodies
	}
	short, long := scenario(t, 2), scenario(t, 90)
	for i := range long {
		if short[i] != long[i] {
			t.Fatalf("step %d: with 2 days the last days are\n%swith 90 they are\n%s", i, short[i], long[i])
		}
	}
}

func periodsSince(spans []historySpan, from time.Time) (lines []string) {
	for _, span := range spans {
		if span.To != nil && !span.To.After(from) {
			continue
		}
		start := span.From
		if start.Before(from) {
			start = from
		}
		line := start.Format(time.RFC3339Nano) + " on"
		if span.To != nil {
			line = start.Format(time.RFC3339Nano) + " to " + span.To.Format(time.RFC3339Nano)
		}
		if span.Result != nil {
			line += " " + *span.Result
		}
		lines = append(lines, line)
	}
	return lines
}

func TestOldHistoryIsDeleted(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.timeout, s.days = time.Hour, 2
		s.start(1, "a").report(OutcomeFail, "a")
		s.at(10*time.Second).report(OutcomeFail, "a")
		s.restart(10*day, 1, "a").report(OutcomeOK, "a")
		s.at(10*day+time.Hour).report(OutcomeOK, "a")
		s.stop()
		s.days = 90
		s.at(10*day+time.Hour+time.Second).start(1, "a")
		s.requireTimeline("with a longer time again", "a", "240h0m0s healthy", "241h0m0s not running", "241h0m1s now")
	})
}

func TestANegativeRetentionTimeIsRefused(t *testing.T) {
	for _, days := range []int{-1, -1 << 40} {
		c, err := NewChecker(config.CheckerConfig{
			History:  config.HistoryConfig{RetentionDays: days},
			Interval: time.Second,
			Timeout:  time.Second,
			Workers:  1,
			Targets:  []Target{{Name: "a", URL: "http://localhost"}},
		})
		if err == nil || c != nil || !strings.Contains(err.Error(), "history.retention_days") {
			t.Fatalf("%d days: checker %v and error %v, want only an error that names history.retention_days", days, c != nil, err)
		}
	}
}

func TestHistoryBelongsToTheNameOfAConfiguredTarget(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		const strange = `ü"'; DROP TABLE targets; -- %s`
		s.start(1, "a", "A", strange)
		s.report(OutcomeFail, "a").report(OutcomeOK, "A").report(OutcomeTimeout, strange)
		s.at(5*time.Second).report(OutcomeFail, "a").report(OutcomeOK, "A").report(OutcomeTimeout, strange)

		s.restart(10*time.Second, 1, "A")
		s.requireTimeline("with one target", "A", "0s healthy", "5s not running", "10s now")
		if _, body := readHistoryBody(t, s.c); strings.Contains(body, `"a"`) || strings.Contains(body, "DROP") {
			t.Fatalf("a target that isn't configured is in %s", body)
		}
		s.at(15*time.Second).report(OutcomeOK, "A")

		s.stop()
		s.at(20*time.Second).startTargets(1,
			Target{Name: "new", URL: "http://new.internal/"},
			Target{Name: strange, URL: "http://moved.internal/", ExpectedStatus: 204},
			Target{Name: "A", URL: "http://A.internal/"},
			Target{Name: "a", URL: "http://moved.internal/a"},
		)
		s.report(OutcomeOK, "a", "A")
		s.at(21 * time.Second)
		s.requireTimeline("back again", "a", "0s FAIL", "5s not running", "10s no data", "15s not running", "20s healthy", "21s now")
		s.requireTimeline("back again", strange, "0s TIMEOUT", "5s not running", "10s no data", "15s not running", "20s no data", "21s now")
		s.requireTimeline("back again", "A", "0s healthy", "5s not running", "10s no data", "15s not running", "20s healthy", "21s now")
		s.requireTimeline("back again", "new", "0s no data", "5s not running", "10s no data", "15s not running", "20s no data", "21s now")
	})
}

func TestTheHistoryFileIsInTheWorkingDirectoryByDefault(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.path = ""
		s.start(1, "a").report(OutcomeFail, "a")
		s.at(time.Second).report(OutcomeFail, "a")
		s.restart(2*time.Second, 1, "a")
		s.requireTimeline("after a restart", "a", "0s FAIL", "1s not running", "2s now")
		s.stop()
	})
	if _, err := os.Stat(dir + "/checker-history.db"); err != nil {
		t.Fatalf("the default file: %v", err)
	}
}

func TestThePathOfTheHistoryIsUsedAsItIs(t *testing.T) {
	for _, name := range []string{"with space.db", "what?.db", "a#b.db", "p%20q.db", "100%.db", "ü.db", "a&mode=memory", "file:x.db"} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				dir := t.TempDir()
				s.path = dir + "/" + name
				s.start(1, "a").report(OutcomeFail, "a")
				s.at(time.Second).report(OutcomeFail, "a")
				s.restart(2*time.Second, 1, "a")
				s.requireTimeline("after a restart", "a", "0s FAIL", "1s not running", "2s now")
				s.stop()
				entries, err := os.ReadDir(dir)
				if err != nil || len(entries) != 1 || entries[0].Name() != name {
					t.Fatalf("files = %v, error %v, want only %q", entries, err, name)
				}
			})
		})
	}
}

func TestTheOtherAnswersHaveNoHistory(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a").report(OutcomeFail, "a")
		s.restart(time.Second, 1, "a")
		if got, want := strings.TrimSpace(request(s.c, http.MethodGet, "/health").Body.String()), `{"targets":[{"name":"a","health":"unknown"}]}`; got != want {
			t.Errorf("GET /health = %s, want %s", got, want)
		}
		if got, want := strings.TrimSpace(request(s.c, http.MethodGet, "/targets").Body.String()),
			`{"now":"2026-05-20T12:00:01Z","stale":false,"failure_threshold":1,"targets":[{"name":"a","health":"unknown","result":"PENDING","failed_in_a_row":0}]}`; got != want {
			t.Errorf("GET /targets = %s, want %s", got, want)
		}
	})
}
