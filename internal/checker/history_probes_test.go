package checker

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type probeEntry struct {
	At           time.Time `json:"at"`
	Result       string    `json:"result"`
	Status       *int      `json:"status"`
	DurationMS   int64     `json:"duration_ms"`
	FailedInARow int       `json:"failed_in_a_row"`
}

type probesAnswerBody struct {
	Now       time.Time     `json:"now"`
	Available bool          `json:"available"`
	Kept      []historySpan `json:"kept"`
	Probes    []probeEntry  `json:"probes"`
}

func probesPath(name string, from, to time.Duration) string {
	query := url.Values{
		"target": {name},
		"from":   {historyBase.Add(from).Format(time.RFC3339Nano)},
		"to":     {historyBase.Add(to).Format(time.RFC3339Nano)},
	}
	return "/history/probes?" + query.Encode()
}

func (s *historyScene) probes(name string, from, to time.Duration) (probesAnswerBody, string) {
	s.t.Helper()
	rec := request(s.c, http.MethodGet, probesPath(name, from, to))
	if rec.Code != http.StatusOK {
		s.t.Fatalf("GET /history/probes = %d %s, want 200", rec.Code, rec.Body)
	}
	var answer probesAnswerBody
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		s.t.Fatalf("decoding %q: %v", rec.Body, err)
	}
	return answer, strings.TrimSpace(rec.Body.String())
}

func (s *historyScene) requireProbes(when, name string, from, to time.Duration, kept string, count int) {
	s.t.Helper()
	var periods []string
	total := 0
	for at := from; at < to; at += time.Hour {
		answer, body := s.probes(name, at, min(at+time.Hour, to))
		if !answer.Available {
			s.t.Fatalf("%s: %s", when, body)
		}
		for _, span := range answer.Kept {
			start, end := span.From.Sub(historyBase).String(), span.To.Sub(historyBase).String()
			if n := len(periods); n > 0 && strings.HasSuffix(periods[n-1], " to "+start) {
				periods[n-1] = strings.TrimSuffix(periods[n-1], start) + end
				continue
			}
			periods = append(periods, start+" to "+end)
		}
		total += len(answer.Probes)
	}
	if got := strings.Join(periods, ", "); got != kept || total != count {
		s.t.Fatalf("%s: %d probes of %q, kept %s\nwant %d, kept %s", when, total, name, got, count, kept)
	}
}

func TestTheProbesAnswerIsExact(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(2, "orders", "users")
		s.at(time.Second)
		deliver(t, s.c, Result{targetName: "orders", outcome: OutcomeOK, statusCode: 200, duration: 4200 * time.Microsecond})
		s.at(3 * time.Second)
		deliver(t, s.c, Result{targetName: "orders", outcome: OutcomeFail, statusCode: 503, duration: 7 * time.Millisecond})
		for i := range 3 {
			s.at(time.Duration(5+2*i)*time.Second).report(OutcomeUnreachable, "orders")
		}
		s.at(10 * time.Second)
		const want = `{"now":"2026-05-20T12:00:%sZ","available":true,"kept":[{"from":"2026-05-20T12:00:00Z","to":"2026-05-20T12:00:10Z"}%s],"probes":[` +
			`{"at":"2026-05-20T12:00:01Z","result":"OK","status":200,"duration_ms":5,"failed_in_a_row":0},` +
			`{"at":"2026-05-20T12:00:03Z","result":"FAIL","status":503,"duration_ms":7,"failed_in_a_row":1},` +
			`{"at":"2026-05-20T12:00:05Z","result":"UNREACHABLE","duration_ms":1,"failed_in_a_row":2},` +
			`{"at":"2026-05-20T12:00:07Z","result":"UNREACHABLE","duration_ms":1,"failed_in_a_row":3},` +
			`{"at":"2026-05-20T12:00:09Z","result":"UNREACHABLE","duration_ms":1,"failed_in_a_row":4}]}`
		if _, got := s.probes("orders", -time.Minute, 59*time.Minute); got != fmt.Sprintf(want, "10", "") {
			t.Fatalf("before the save the answer is\n%s\nwant\n%s", got, fmt.Sprintf(want, "10", ""))
		}
		s.restart(20*time.Second, 2, "orders", "users")
		s.at(21 * time.Second)
		if _, got := s.probes("orders", -time.Minute, 59*time.Minute); got != fmt.Sprintf(want, "21", `,{"from":"2026-05-20T12:00:20Z","to":"2026-05-20T12:00:21Z"}`) {
			t.Fatalf("after a restart the answer is\n%s", got)
		}
		s.requireProbes("a watched target without probes", "users", 0, time.Hour, "0s to 10s, 20s to 21s", 0)
		s.requireProbes("a part", "orders", 3*time.Second, 7*time.Second, "3s to 7s", 2)
	})
}

func TestAWrongRequestForProbesIsRefused(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a")
		for _, tt := range []struct {
			path string
			want int
		}{
			{probesPath("a", 0, time.Hour), http.StatusOK},
			{probesPath("a", 0, time.Hour+time.Nanosecond), http.StatusBadRequest},
			{probesPath("a", time.Second, 0), http.StatusBadRequest},
			{probesPath("other", 0, time.Hour), http.StatusNotFound},
			{"/history/probes?target=a", http.StatusBadRequest},
			{"/history/probes?target=a&from=2026-05-20T12:00:00Z", http.StatusBadRequest},
			{"/history/probes?target=a&from=yesterday&to=2026-05-20T12:00:00Z", http.StatusBadRequest},
		} {
			if got := request(s.c, http.MethodGet, tt.path).Code; got != tt.want {
				t.Errorf("GET %s = %d, want %d", tt.path, got, tt.want)
			}
		}
	})
}

func TestOnlyProbesAroundAChangeStayLongerThanADay(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.timeout = 2 * time.Minute
		names := []string{"a", "steady", "removed"}
		s.start(1, names...)
		changes := []time.Duration{3*time.Hour + 5*time.Minute, 5 * time.Hour, 7*time.Hour + time.Minute, 7*time.Hour + 4*time.Minute}
		outcome := OutcomeOK
		for at := time.Duration(0); at <= 32*time.Hour; at += time.Minute {
			if slices.Contains(changes, at) {
				outcome = map[Outcome]Outcome{OutcomeOK: OutcomeFail, OutcomeFail: OutcomeOK}[outcome]
			}
			s.at(at).report(outcome, "a").report(OutcomeOK, "steady", "removed")
			if at%(10*time.Minute) == 0 {
				time.Sleep(historySaveInterval)
				synctest.Wait()
			}
		}
		const (
			around = "0s to 10m0s, 3h0m0s to 3h10m0s, 4h50m0s to 5h10m0s, 7h0m0s to 7h10m0s, 8h0m0s to 32h0m0s"
			steady = "0s to 10m0s, 8h0m0s to 32h0m0s"
		)
		_, before := readHistoryBody(t, s.c)
		s.requireProbes("while running", "a", 0, 33*time.Hour, around, 50+24*60+1)
		s.requireProbes("while running", "steady", 0, 33*time.Hour, steady, 10+24*60+1)
		s.restart(32*time.Hour, 1, names...)
		if _, after := readHistoryBody(t, s.c); after != before {
			t.Fatalf("the history changed from\n%s\nto\n%s", before, after)
		}
		s.requireProbes("after a restart", "a", 0, 33*time.Hour, around, 50+24*60+1)
		s.requireProbes("after a restart", "removed", 0, 33*time.Hour, steady, 10+24*60+1)
	})
}

func TestProbesThatCannotBeSavedYetAreInTheAnswer(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a").report(OutcomeOK, "a")
		synctest.Wait()
		unlock := lockHistory(t, s.path, "IMMEDIATE")
		for i := 1; i <= 30; i++ {
			s.at(time.Duration(i)*2*time.Second).report(OutcomeOK, "a")
		}
		s.requireProbes("while the file is locked", "a", 0, time.Hour, "0s to 1m0s", 31)
		unlock()
		time.Sleep(historySaveInterval)
		synctest.Wait()
		s.requireProbes("after the save", "a", 0, time.Hour, "0s to 1m0s", 31)
		s.crash().at(2*time.Minute).start(1, "a")
		s.requireProbes("after a crash", "a", 0, time.Hour, "0s to 1m0s", 31)
	})
}

func TestProbesFollowAClockThatIsSetBack(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a")
		for at := time.Duration(0); at <= 2*time.Minute; at += 2 * time.Second {
			s.at(at).report(OutcomeOK, "a")
		}
		s.at(2*time.Minute-historyLimit).report(OutcomeFail, "a")
		s.requireProbes("after a small step back", "a", 0, time.Hour, "0s to 2m0s", 62)
		s.at(time.Minute).report(OutcomeFail, "a")
		synctest.Wait()
		s.at(61*time.Second).report(OutcomeFail, "a")
		s.requireProbes("after a big step back", "a", 0, time.Hour, "0s to 1m1s", 32)
	})
}
