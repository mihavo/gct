package checker

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestTargetProbesAgreeWithTheTargetsAnswer(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.withoutDiskWaits()
		outcomes := []Outcome{OutcomeOK, OutcomeFail, OutcomeTimeout, OutcomeUnreachable, OutcomeInvalid, OutcomeUnknownError, OutcomeFail, OutcomeOK, OutcomeTimeout}
		durations := []time.Duration{0, 1, time.Millisecond, time.Millisecond + 1, 7*time.Second - 1, 7 * time.Second}
		at := time.Duration(0)
		for round := range 2 {
			if round == 0 {
				s.start(3, "a")
			} else {
				s.restart(at, 3, "a")
			}
			for i, outcome := range outcomes {
				at += time.Second
				s.at(at)
				deliver(t, s.c, Result{targetName: "a", outcome: outcome, statusCode: []int{200, 204, 404, 503}[i%4], duration: durations[i%len(durations)]})
				row := readTargets(t, s.c).row(t, "a")
				answer, body := s.ask("a", at, at+time.Millisecond)
				if len(answer.Probes) != 1 {
					t.Fatalf("the newest target probe isn't in %s", body)
				}
				got := answer.Probes[0]
				if got.Result != row.Result || got.DurationMS != *row.DurationMS || got.FailedInARow != *row.FailedInARow || (got.Status == nil) != (row.Status == nil) || got.Status != nil && *got.Status != *row.Status {
					t.Fatalf("GET /history/probes has %s, want the same as %+v", body, row)
				}
				if answered := outcome == OutcomeOK || outcome == OutcomeFail; strings.Contains(body, `"status"`) != answered {
					t.Fatalf("the status after %s is wrong in %s", outcome, body)
				}
			}
			failed := []int{0, 1, 2, 3, 4, 5, 6, 0, 1}
			answer, body := s.ask("a", at-time.Duration(len(outcomes)-1)*time.Second, at+time.Second)
			if len(answer.Probes) != len(failed) {
				t.Fatalf("%d target probes in round %d, want %d: %s", len(answer.Probes), round, len(failed), body)
			}
			for i, probe := range answer.Probes {
				if probe.FailedInARow != failed[i] {
					t.Fatalf("failed_in_a_row is %d at number %d of round %d, want %d", probe.FailedInARow, i, round, failed[i])
				}
			}
		}
		all, _ := s.ask("a", 0, time.Hour)
		if len(all.Probes) != 2*len(outcomes) {
			t.Fatalf("%d target probes after the restart, want %d", len(all.Probes), 2*len(outcomes))
		}
	})
}

func TestTheBoundsOfAPeriodOfTargetProbes(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.withoutDiskWaits()
		s.start(1, "a")
		for i := range 5 {
			s.at(time.Duration(i)*time.Second).report(OutcomeOK, "a")
		}
		s.at(10 * time.Second)
		ask := func(from, to string) (probesAnswerBody, string) {
			query := url.Values{"target": {"a"}, "from": {from}, "to": {to}}
			rec := request(s.c, http.MethodGet, "/history/probes?"+query.Encode())
			if rec.Code != http.StatusOK {
				t.Fatalf("from %s to %s: %d %s", from, to, rec.Code, rec.Body)
			}
			return decodeProbes(t, rec.Body.String())
		}
		for _, when := range []string{"in memory", "in the file"} {
			for _, tt := range []struct {
				from, to string
				kept     string
				probes   int
			}{
				{"2026-05-20T12:00:01Z", "2026-05-20T12:00:03Z", "1s 3s", 2},
				{"2026-05-20T12:00:01.001Z", "2026-05-20T12:00:03.001Z", "1.001s 3.001s", 2},
				{"2026-05-20T12:00:00.999Z", "2026-05-20T12:00:02.999Z", "999ms 2.999s", 2},
				{"2026-05-20T14:30:01+02:30", "2026-05-20T07:00:03-05:00", "1s 3s", 2},
				{"2026-05-20T12:00:01Z", "2026-05-20T12:00:01Z", "", 0},
				{"2026-05-20T12:00:01Z", "2026-05-20T12:00:01.001Z", "1s 1.001s", 1},
				{"2026-05-20T11:00:00Z", "2026-05-20T12:00:00Z", "", 0},
				{"2026-05-20T11:00:00.001Z", "2026-05-20T12:00:00.001Z", "0s 1ms", 1},
				{"2026-05-20T12:00:00.000000001Z", "2026-05-20T13:00:00.000000001Z", "1ms 10s", 4},
				{"2026-05-20T12:00:10Z", "2026-05-20T13:00:10Z", "", 0},
				{"2030-01-01T00:00:00Z", "2030-01-01T01:00:00Z", "", 0},
				{"0001-01-01T00:00:00Z", "0001-01-01T01:00:00Z", "", 0},
				{"9999-12-31T23:00:00Z", "9999-12-31T23:59:59.999Z", "", 0},
			} {
				answer, body := ask(tt.from, tt.to)
				var kept []string
				for _, span := range answer.Kept {
					kept = append(kept, span.From.Sub(historyBase).String(), span.To.Sub(historyBase).String())
				}
				if got := strings.Join(kept, " "); got != tt.kept || len(answer.Probes) != tt.probes {
					t.Errorf("%s, %s to %s: %s, want kept %q and %d target probes", when, tt.from, tt.to, body, tt.kept, tt.probes)
				}
				if tt.kept == "" && !strings.HasSuffix(body, `"kept":[],"probes":[]}`) {
					t.Errorf("%s: empty lists aren't [] in %s", when, body)
				}
			}
			s.restart(10*time.Second, 1, "a")
		}
	})
}

func TestNonsenseRequestsForTargetProbesAreRefused(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.withoutDiskWaits()
		s.start(1, "a").report(OutcomeOK, "a")
		const from, to = "2026-05-20T12:00:00Z", "2026-05-20T13:00:00Z"
		for _, tt := range []struct {
			query string
			want  int
		}{
			{"target=a&from=" + from + "&to=" + to, http.StatusOK},
			{"target=a&from=" + from + "&to=2026-05-20T13:00:00.001Z", http.StatusBadRequest},
			{"target=a&from=" + from + "&to=2026-05-20T13:00:00.000000001Z", http.StatusBadRequest},
			{"target=a&from=2026-05-20T12:00:00.001Z&to=" + from, http.StatusBadRequest},
			{"target=a&from=" + from + "&to=2026-05-20T13:00:00-00:01", http.StatusBadRequest},
			{"target=a&from=" + from + "&to=2026-05-20T14:00:00%2B01:00", http.StatusOK},
			{"target=a&to=" + to, http.StatusBadRequest},
			{"target=a&from=&to=", http.StatusBadRequest},
			{"target=a&from=1779278400&to=1779282000", http.StatusBadRequest},
			{"target=a&from=2026-05-20&to=2026-05-20", http.StatusBadRequest},
			{"target=a&from=2026-02-30T12:00:00Z&to=2026-02-30T12:00:01Z", http.StatusBadRequest},
			{"target=a&from=0001-01-01T00:00:00Z&to=9999-12-31T23:59:59Z", http.StatusBadRequest},
			{"target=a&from=%00&to=%FF", http.StatusBadRequest},
			{"target=a&from=%27%3B+DROP+TABLE+probes%3B--&to=" + to, http.StatusBadRequest},
			{"from=" + from + "&to=" + to, http.StatusNotFound},
			{"target=&from=" + from + "&to=" + to, http.StatusNotFound},
			{"target=A&from=" + from + "&to=" + to, http.StatusNotFound},
			{"target=a%20&from=" + from + "&to=" + to, http.StatusNotFound},
			{"target=%25&from=" + from + "&to=" + to, http.StatusNotFound},
			{"target=secret&from=x&to=y", http.StatusNotFound},
			{"", http.StatusNotFound},
			{"target=a&target=secret&from=" + from + "&from=x&to=" + to + "&to=y", 0},
			{"%zz=1;;&target=a&from=" + from + "&to=" + to, 0},
		} {
			rec := request(s.c, http.MethodGet, "/history/probes?"+tt.query)
			if tt.want != 0 && rec.Code != tt.want || rec.Code >= 500 {
				t.Errorf("GET ?%s = %d %s, want %d", tt.query, rec.Code, rec.Body, tt.want)
			}
			for _, leaked := range []string{"secret", "DROP", "internal", "parsing", "SQL", s.path} {
				if strings.Contains(rec.Body.String(), leaked) {
					t.Errorf("GET ?%s answers with %q: %s", tt.query, leaked, rec.Body)
				}
			}
		}
		path := probesPath("a", 0, time.Hour)
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
			if got := request(s.c, method, path).Code; got != http.StatusMethodNotAllowed {
				t.Errorf("%s /history/probes = %d, want 405", method, got)
			}
		}
		if got := request(s.c, http.MethodGet, "/history/probes/a").Code; got != http.StatusNotFound {
			t.Errorf("GET /history/probes/a = %d, want 404", got)
		}
	})
}

func TestTargetProbesBelongToTheExactName(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.withoutDiskWaits()
		names := []string{"a", "A", "a ", "a&to=b", "ü", "u\u0308", "100%", "_", "'; DROP TABLE probes; --", "日本 / ?#", `"quoted"`}
		for _, when := range []string{"before", "after"} {
			if when == "before" {
				s.start(1, names...)
				for i, name := range names {
					for n := range i + 1 {
						s.at(time.Duration(n)*time.Second).report(OutcomeFail, name)
					}
				}
			} else {
				s.restart(time.Minute, 1, names...)
			}
			for i, name := range names {
				answer, body := s.ask(name, 0, time.Hour)
				if len(answer.Probes) != i+1 || answer.Probes[i].FailedInARow != i+1 {
					t.Errorf("%s the restart %q has %s, want %d target probes", when, name, body, i+1)
				}
			}
		}
	})
}

func TestTargetProbesHaveNoURLAndNoErrorText(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.withoutDiskWaits()
		s.startTargets(1, Target{Name: "a", URL: "http://user:s3cret@hidden.internal/", ExpectedStatus: 200})
		for i, outcome := range []Outcome{OutcomeFail, OutcomeTimeout, OutcomeUnreachable, OutcomeInvalid, OutcomeUnknownError} {
			s.at(time.Duration(i) * time.Second)
			deliver(t, s.c, Result{targetName: "a", outcome: outcome, statusCode: 502, errorData: fmt.Errorf("dial tcp hidden.internal: refused")})
		}
		check := func(when string) {
			if _, body := s.ask("a", 0, time.Hour); strings.Count(body, `"at"`) != 5 || strings.Contains(body, "hidden") || strings.Contains(body, "s3cret") || strings.Contains(body, "dial") {
				t.Errorf("%s the answer is %s", when, body)
			}
		}
		check("before the restart")
		s.stop()
		s.at(time.Minute).startTargets(1, Target{Name: "a", URL: "http://user:s3cret@hidden.internal/", ExpectedStatus: 200})
		check("after the restart")
	})
}

func TestKeptTellsAWatchedTimeFromAnUnwatchedOne(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		p := recordProbes(s)
		p.begin(0, "a", "silent")
		p.result(0, OutcomeOK, "a")
		p.runUntil(time.Minute, 2*time.Second, "a")
		s.stop()
		p.begin(2*time.Minute, "a")
		p.result(2*time.Minute, OutcomeOK, "a")
		p.runUntil(3*time.Minute, 2*time.Second, "a")
		s.stop()
		p.begin(3*time.Minute, "a", "silent", "new")
		p.result(3*time.Minute, OutcomeOK, "a", "new")
		p.runUntil(4*time.Minute, 2*time.Second, "a", "new")
		sleepEnds := 4*time.Minute + historyLimit + time.Millisecond
		p.ran = append(p.ran, timeSpan{sleepEnds, sleepEnds})
		p.result(sleepEnds, OutcomeOK, "a")
		p.runUntil(5*time.Minute, time.Second, "a")
		last := p.ran[len(p.ran)-1]
		saveAndDelete()
		for _, when := range []string{"while running", "after a restart"} {
			p.requireExact(when, "a", []timeSpan{{0, time.Minute}, {2 * time.Minute, 3 * time.Minute}, {3*time.Minute + time.Millisecond, 4 * time.Minute}, last}, p.marks["a"])
			p.requireExact(when, "silent", []timeSpan{{0, time.Minute}, {3*time.Minute + time.Millisecond, 4 * time.Minute}, last}, nil)
			p.requireExact(when, "new", []timeSpan{{3*time.Minute + time.Millisecond, 4 * time.Minute}, last}, p.marks["new"])
			s.restart(last.to, 1, "a", "silent", "new")
		}
		if got := request(s.restart(6*time.Minute, 1, "a").c, http.MethodGet, probesPath("silent", 0, time.Hour)).Code; got != http.StatusNotFound {
			t.Errorf("a target that isn't in the config any more gets %d, want 404", got)
		}
	})
}

func TestKeptEndsAtTheAskedEnd(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a").report(OutcomeOK, "a")
		s.at(10 * time.Second)
		s.ask("a", 0, 5*time.Second+time.Nanosecond)
	})
}
