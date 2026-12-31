package checker

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mihavo/gct/internal/config"
)

const (
	historyTimeout  = 7 * time.Second
	historyInterval = 2 * time.Second
	historyLimit    = 13 * time.Second
	day             = 24 * time.Hour
)

var historyBase = time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)

type historySpan struct {
	From   time.Time  `json:"from"`
	To     *time.Time `json:"to"`
	Result *string    `json:"result"`
}

type historyDay struct {
	Day         string `json:"day"`
	HealthyMS   *int64 `json:"healthy_ms"`
	UnhealthyMS *int64 `json:"unhealthy_ms"`
}

type historyTarget struct {
	Name         string        `json:"name"`
	CompleteFrom time.Time     `json:"complete_from"`
	Days         []historyDay  `json:"days"`
	Outages      []historySpan `json:"outages"`
	NoData       []historySpan `json:"no_data"`
}

type historyAnswer struct {
	Now       time.Time       `json:"now"`
	Available bool            `json:"available"`
	KeptFrom  time.Time       `json:"kept_from"`
	Running   []historySpan   `json:"running"`
	Targets   []historyTarget `json:"targets"`
}

func (a historyAnswer) target(t *testing.T, name string) historyTarget {
	t.Helper()
	for _, target := range a.Targets {
		if target.Name == name {
			return target
		}
	}
	t.Fatalf("no history of %q in the answer", name)
	return historyTarget{}
}

type historyScene struct {
	t       *testing.T
	path    string
	clock   *fakeClock
	timeout time.Duration
	days    int
	settle  func()
	c       *Checker
	stop    func()
}

func newHistoryScene(t *testing.T) *historyScene {
	t.Helper()
	s := &historyScene{
		t:       t,
		path:    filepath.Join(t.TempDir(), "history.db"),
		clock:   &fakeClock{base: historyBase},
		timeout: historyTimeout,
	}
	s.settle = func() { readHistoryBody(s.t, s.c) }
	return s
}

func inBubble(t *testing.T, run func(t *testing.T, s *historyScene)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		s := newHistoryScene(t)
		s.settle = synctest.Wait
		run(t, s)
	})
}

func (s *historyScene) at(offset time.Duration) *historyScene {
	s.clock.set(offset)
	return s
}

func (s *historyScene) start(threshold int, names ...string) *historyScene {
	s.t.Helper()
	targets := make([]Target, 0, len(names))
	for _, name := range names {
		targets = append(targets, Target{Name: name, URL: "http://" + name + ".internal/", ExpectedStatus: 200})
	}
	return s.startTargets(threshold, targets...)
}

func (s *historyScene) startTargets(threshold int, targets ...Target) *historyScene {
	s.t.Helper()
	c, err := NewChecker(config.CheckerConfig{
		Server:           config.ServerConfig{ListenAddress: "127.0.0.1", Port: 1},
		History:          config.HistoryConfig{Path: s.path, RetentionDays: s.days},
		Interval:         historyInterval,
		Timeout:          s.timeout,
		Workers:          len(targets),
		FailureThreshold: threshold,
		Targets:          targets,
	})
	if err != nil {
		s.t.Fatalf("NewChecker: %v", err)
	}
	c.Out = io.Discard
	c.now = s.clock.now
	c.health.Store(newHealthSnapshot(c.Config, nil, nil, nil, c.now()))
	s.c = c
	s.stop = startGatherer(s.t, c)
	s.settle()
	return s
}

func (s *historyScene) report(outcome Outcome, names ...string) *historyScene {
	s.t.Helper()
	for _, name := range names {
		report(s.t, s.c, name, outcome)
	}
	return s
}

func readHistoryBody(t *testing.T, c *Checker) (historyAnswer, string) {
	t.Helper()
	rec := request(c, http.MethodGet, "/history")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /history = %d, want 200", rec.Code)
	}
	var answer historyAnswer
	decoder := json.NewDecoder(bytes.NewReader(rec.Body.Bytes()))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&answer); err != nil {
		t.Fatalf("decoding %q: %v", rec.Body, err)
	}
	return answer, strings.TrimSpace(rec.Body.String())
}

func (s *historyScene) read() historyAnswer {
	s.t.Helper()
	answer, _ := readHistoryBody(s.t, s.c)
	requireSoundHistory(s.t, s.c, answer)
	return answer
}

func (s *historyScene) requireTimeline(when, name string, want ...string) historyAnswer {
	s.t.Helper()
	answer := s.read()
	requireTimelineOf(s.t, when, answer, name, want...)
	return answer
}

func requireTimelineOf(t *testing.T, when string, answer historyAnswer, name string, want ...string) {
	t.Helper()
	if got := timelineOf(t, answer, name); !slices.Equal(got, want) {
		t.Fatalf("%s: history of %q is\n  %s\nwant\n  %s", when, name, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

type labeledSpan struct {
	from, to time.Time
	label    string
}

func timelineOf(t *testing.T, answer historyAnswer, name string) []string {
	t.Helper()
	target := answer.target(t, name)
	var spans []labeledSpan
	for _, span := range target.NoData {
		spans = append(spans, labeledSpan{span.From, *span.To, "no data"})
	}
	for _, span := range target.Outages {
		if span.To == nil {
			spans = append(spans, labeledSpan{span.From, answer.Now, *span.Result + " goes on"})
		} else if span.To.After(span.From) {
			spans = append(spans, labeledSpan{span.From, *span.To, *span.Result})
		}
	}
	slices.SortFunc(spans, func(a, b labeledSpan) int { return a.from.Compare(b.from) })

	var lines []string
	add := func(at time.Time, label string) {
		lines = append(lines, at.Sub(historyBase).String()+" "+label)
	}
	for i, run := range answer.Running {
		if i > 0 {
			add(*answer.Running[i-1].To, "not running")
		}
		at := run.From
		for len(spans) > 0 && !spans[0].from.After(*run.To) && (spans[0].from.Before(*run.To) || strings.HasSuffix(spans[0].label, "goes on")) {
			if spans[0].from.After(at) {
				add(at, "healthy")
			}
			add(spans[0].from, spans[0].label)
			at = spans[0].to
			spans = spans[1:]
		}
		if at.Before(*run.To) {
			add(at, "healthy")
		}
	}
	end := answer.Now
	if n := len(answer.Running); n > 0 && answer.Running[n-1].To.Before(end) {
		add(*answer.Running[n-1].To, "not running")
	}
	return append(lines, end.Sub(historyBase).String()+" now")
}

func overlap(spans []historySpan, from, to time.Time) time.Duration {
	var total time.Duration
	for _, span := range spans {
		end := to
		if span.To != nil && span.To.Before(end) {
			end = *span.To
		}
		start := span.From
		if start.Before(from) {
			start = from
		}
		total += max(end.Sub(start), 0)
	}
	return total
}

func requireSoundHistory(t *testing.T, c *Checker, answer historyAnswer) {
	t.Helper()
	if !answer.Available {
		t.Fatal("the history isn't available")
	}
	today := answer.Now.Truncate(day)
	retention := c.Config.History.RetentionDays
	if want := today.AddDate(0, 0, -min(retention, 89)); !answer.KeptFrom.Equal(want) {
		t.Fatalf("kept_from = %s, want %s with %d days", answer.KeptFrom, want, retention)
	}
	requireSoundSpans(t, "running", answer.Running, answer.KeptFrom, answer.Now)
	if len(answer.Targets) != len(c.Config.Targets) {
		t.Fatalf("%d targets in the history, want %d", len(answer.Targets), len(c.Config.Targets))
	}
	for i, target := range answer.Targets {
		if want := c.Config.Targets[i].Name; target.Name != want {
			t.Fatalf("target %d is %q, want %q", i, target.Name, want)
		}
		requireSoundTarget(t, answer, target)
	}
}

func requireSoundSpans(t *testing.T, what string, spans []historySpan, from, to time.Time) {
	t.Helper()
	if spans == nil {
		t.Fatalf("%s is missing or null", what)
	}
	for _, span := range spans {
		if span.To == nil || !span.From.Before(*span.To) || span.From.Before(from) || span.To.After(to) {
			t.Fatalf("%s has the entry %s, want one between %s and %s", what, describeSpan(span), from, to)
		}
		from = *span.To
	}
}

func describeSpan(span historySpan) string {
	if span.To == nil {
		return span.From.String() + " and no end"
	}
	return span.From.String() + " to " + span.To.String()
}

func requireSoundTarget(t *testing.T, answer historyAnswer, target historyTarget) {
	t.Helper()
	what := fmt.Sprintf("%q: ", target.Name)
	requireSoundSpans(t, what+"no_data", target.NoData, answer.KeptFrom, answer.Now)
	if target.Outages == nil || target.Days == nil {
		t.Fatalf("%soutages or days is missing or null", what)
	}
	if len(target.NoData) > 1000 || len(target.Outages) > 1000 {
		t.Fatalf("%s%d times without data and %d outages, want 1000 of each at most", what, len(target.NoData), len(target.Outages))
	}
	if target.CompleteFrom.Before(answer.KeptFrom) || target.CompleteFrom.After(answer.Now) {
		t.Fatalf("%scomplete_from = %s, want a time between %s and %s", what, target.CompleteFrom, answer.KeptFrom, answer.Now)
	}
	for i, outage := range target.Outages {
		if outage.Result == nil || *outage.Result == "" || *outage.Result == "OK" {
			t.Fatalf("%soutage %s has no result that explains it", what, describeSpan(outage))
		}
		if outage.To == nil && i != len(target.Outages)-1 {
			t.Fatalf("%soutage %d of %d has no end", what, i+1, len(target.Outages))
		}
		if outage.To != nil && (outage.To.Before(outage.From) || outage.To.After(answer.Now)) {
			t.Fatalf("%soutage %s can't be true", what, describeSpan(outage))
		}
		if i > 0 && outage.From.Before(*target.Outages[i-1].To) {
			t.Fatalf("%soutage %s overlaps the one before", what, describeSpan(outage))
		}
	}
	for _, span := range target.NoData {
		if got := overlap(answer.Running, span.From, *span.To); got != span.To.Sub(span.From) {
			t.Fatalf("%sno data %s, but the checker ran only for %s of it", what, describeSpan(span), got)
		}
		if got := overlap(target.Outages, span.From, *span.To); got != 0 {
			t.Fatalf("%sno data %s overlaps outages by %s", what, describeSpan(span), got)
		}
	}
	requireSoundDays(t, answer, target)
}

func requireSoundDays(t *testing.T, answer historyAnswer, target historyTarget) {
	t.Helper()
	if !slices.IsSortedFunc(target.Days, func(a, b historyDay) int { return cmp.Compare(a.Day, b.Day) }) {
		t.Fatalf("%q: the days aren't sorted", target.Name)
	}
	days := make(map[string]historyDay, len(target.Days))
	for _, total := range target.Days {
		if _, ok := days[total.Day]; ok {
			t.Fatalf("%q: day %s is in the answer twice", target.Name, total.Day)
		}
		if total.HealthyMS == nil || total.UnhealthyMS == nil {
			t.Fatalf("%q: day %s misses a number", target.Name, total.Day)
		}
		days[total.Day] = total
	}
	seen := 0
	for from := answer.KeptFrom; from.Before(answer.Now); from = from.Add(day) {
		to := from.Add(day)
		if to.After(answer.Now) {
			to = answer.Now
		}
		total, ok := days[from.Format(time.DateOnly)]
		var healthy, unhealthy time.Duration
		if ok {
			seen++
			healthy = time.Duration(*total.HealthyMS) * time.Millisecond
			unhealthy = time.Duration(*total.UnhealthyMS) * time.Millisecond
		}
		running := overlap(answer.Running, from, to)
		if healthy < 0 || unhealthy < 0 || healthy+unhealthy > running {
			t.Fatalf("%q, %s: healthy %s and unhealthy %s, but the checker ran for %s", target.Name, from.Format(time.DateOnly), healthy, unhealthy, running)
		}
		if from.Before(target.CompleteFrom) {
			continue
		}
		if noData := overlap(target.NoData, from, to); healthy+unhealthy+noData != running {
			t.Fatalf("%q, %s: healthy %s, unhealthy %s and no data %s don't add up to the running time %s", target.Name, from.Format(time.DateOnly), healthy, unhealthy, noData, running)
		}
		if listed := overlap(target.Outages, from, to); listed != unhealthy {
			t.Fatalf("%q, %s: unhealthy for %s, but its outages take %s", target.Name, from.Format(time.DateOnly), unhealthy, listed)
		}
	}
	if seen != len(days) {
		t.Fatalf("%q: %d days, but only %d of them are between %s and %s", target.Name, len(days), seen, answer.KeptFrom, answer.Now)
	}
}

func (s *historyScene) restart(offset time.Duration, threshold int, names ...string) *historyScene {
	s.t.Helper()
	s.stop()
	return s.at(offset).start(threshold, names...)
}

func stateAt(t *testing.T, answer historyAnswer, name string, at time.Time) string {
	t.Helper()
	within := func(spans []historySpan) bool {
		return slices.ContainsFunc(spans, func(span historySpan) bool {
			return !at.Before(span.From) && (span.To == nil || at.Before(*span.To))
		})
	}
	target := answer.target(t, name)
	switch {
	case !within(answer.Running):
		return "not running"
	case within(target.NoData):
		return unknown
	case within(target.Outages):
		return down
	default:
		return up
	}
}

func TestTheHistoryAnswerIsExact(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.clock.base = historyBase.In(time.FixedZone("elsewhere", -7*3600))
		s.start(1, "orders", "users")
		requireBody := func(when, want string) {
			t.Helper()
			rec := request(s.c, http.MethodGet, "/history")
			if got := rec.Result().Header.Get("Content-Type"); rec.Code != http.StatusOK || got != "application/json" {
				t.Fatalf("%s: status %d and Content-Type %q, want 200 and application/json", when, rec.Code, got)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != want {
				t.Fatalf("%s: body =\n%s\nwant\n%s", when, got, want)
			}
		}
		requireBody("at the start", `{"now":"2026-05-20T12:00:00Z","available":true,"kept_from":"2026-02-20T00:00:00Z","running":[],"targets":[`+
			`{"name":"orders","complete_from":"2026-02-20T00:00:00Z","days":[],"outages":[],"no_data":[]},`+
			`{"name":"users","complete_from":"2026-02-20T00:00:00Z","days":[],"outages":[],"no_data":[]}]}`)

		s.at(time.Second).report(OutcomeOK, "orders")
		s.at(4500*time.Millisecond).report(OutcomeTimeout, "orders")
		s.at(6 * time.Second)
		const users = `{"name":"users","complete_from":"2026-02-20T00:00:00Z","days":[],"outages":[],"no_data":[{"from":"2026-05-20T12:00:00Z","to":"2026-05-20T12:00:0`
		requireBody("during an outage", `{"now":"2026-05-20T12:00:06Z","available":true,"kept_from":"2026-02-20T00:00:00Z",`+
			`"running":[{"from":"2026-05-20T12:00:00Z","to":"2026-05-20T12:00:06Z"}],"targets":[`+
			`{"name":"orders","complete_from":"2026-02-20T00:00:00Z","days":[{"day":"2026-05-20","healthy_ms":3500,"unhealthy_ms":1500}],`+
			`"outages":[{"from":"2026-05-20T12:00:04.5Z","result":"TIMEOUT"}],"no_data":[{"from":"2026-05-20T12:00:00Z","to":"2026-05-20T12:00:01Z"}]},`+
			users+`6Z"}]}]}`)

		s.at(7*time.Second).report(OutcomeOK, "orders")
		s.at(8 * time.Second)
		requireBody("after an outage", `{"now":"2026-05-20T12:00:08Z","available":true,"kept_from":"2026-02-20T00:00:00Z",`+
			`"running":[{"from":"2026-05-20T12:00:00Z","to":"2026-05-20T12:00:08Z"}],"targets":[`+
			`{"name":"orders","complete_from":"2026-02-20T00:00:00Z","days":[{"day":"2026-05-20","healthy_ms":4500,"unhealthy_ms":2500}],`+
			`"outages":[{"from":"2026-05-20T12:00:04.5Z","to":"2026-05-20T12:00:07Z","result":"TIMEOUT"}],"no_data":[{"from":"2026-05-20T12:00:00Z","to":"2026-05-20T12:00:01Z"}]},`+
			users+`8Z"}]}]}`)
	})
}

func TestHistoryIsServedOnlyToGetOnItsPath(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a")
		for _, tt := range []struct {
			method, path string
			want         int
		}{
			{http.MethodGet, "/history", http.StatusOK},
			{http.MethodPost, "/history", http.StatusMethodNotAllowed},
			{http.MethodDelete, "/history", http.StatusMethodNotAllowed},
			{http.MethodGet, "/history/", http.StatusNotFound},
			{http.MethodGet, "/history/a", http.StatusNotFound},
		} {
			if got := request(s.c, tt.method, tt.path).Code; got != tt.want {
				t.Errorf("%s %s = %d, want %d", tt.method, tt.path, got, tt.want)
			}
		}
	})
}

func TestTheHistorySaysWhatHealthSaidAtEachMoment(t *testing.T) {
	outcomes := []Outcome{OutcomeFail, OutcomeOK, OutcomeTimeout, OutcomeFail, OutcomeOK, OutcomeOK, OutcomeUnreachable,
		OutcomeInvalid, OutcomeUnknownError, OutcomeOK, OutcomeFail, OutcomeFail, OutcomeFail, OutcomeFail, OutcomeOK}
	for threshold := 1; threshold <= 4; threshold++ {
		t.Run(fmt.Sprintf("threshold %d", threshold), func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				s.start(threshold, "a", "b")
				said := make([]map[string]string, len(outcomes))
				for i := range outcomes {
					s.at(time.Duration(i)*time.Second).report(outcomes[i], "a").report(outcomes[len(outcomes)-1-i], "b")
					said[i] = readHealth(t, s.c)
					answer := s.read()
					for name, health := range said[i] {
						outages := answer.target(t, name).Outages
						if ongoing := len(outages) > 0 && outages[len(outages)-1].To == nil; ongoing != (health == down) {
							t.Fatalf("second %d: health of %q is %s, but an outage that goes on is %t", i, name, health, ongoing)
						}
					}
				}
				s.at(time.Duration(len(outcomes)) * time.Second)
				answer := s.read()
				for i, targets := range said {
					for name, want := range targets {
						for _, after := range []time.Duration{0, 999 * time.Millisecond} {
							at := historyBase.Add(time.Duration(i)*time.Second + after)
							if got := stateAt(t, answer, name, at); got != want {
								t.Fatalf("at %s %q is %s in the history, but health said %s", at, name, got, want)
							}
						}
					}
				}
			})
		})
	}
}

func TestAnOutageStartsWithTheProbeThatMadeTheTargetUnhealthy(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(3, "a")
		for i, outcome := range []Outcome{OutcomeOK, OutcomeFail, OutcomeTimeout, OutcomeUnreachable, OutcomeFail, OutcomeOK, OutcomeFail, OutcomeFail} {
			s.at(time.Duration(2*i)*time.Second).report(outcome, "a")
		}
		want := []string{"0s healthy", "6s UNREACHABLE", "10s healthy", "14s now"}
		s.requireTimeline("while running", "a", want...)
		s.restart(14*time.Second, 3, "a").requireTimeline("after a restart", "a", want...)
	})
}

func TestAnOutageHasTheResultNameOfTheTargetsAnswer(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a")
		var want []string
		for i, outcome := range []Outcome{OutcomeFail, OutcomeTimeout, OutcomeUnreachable, OutcomeInvalid, OutcomeUnknownError} {
			at := time.Duration(2*i) * time.Second
			s.at(at).report(outcome, "a")
			want = append(want, at.String()+" "+readTargets(t, s.c).row(t, "a").Result)
			s.at(at+time.Second).report(OutcomeOK, "a")
			want = append(want, (at+time.Second).String()+" healthy")
		}
		want[len(want)-1] = "9s now"
		s.requireTimeline("while running", "a", want...)
		s.restart(9*time.Second, 1, "a").requireTimeline("after a restart", "a", want...)
	})
}

func TestAMissingResultIsNoDataJustPastTheLimit(t *testing.T) {
	for _, tt := range []struct {
		name  string
		gap   time.Duration
		known bool
	}{
		{"just under", historyLimit - time.Millisecond, true},
		{"exactly", historyLimit, true},
		{"just over", historyLimit + time.Millisecond, false},
		{"far over", 10 * historyLimit, false},
	} {
		for _, outcome := range []Outcome{OutcomeOK, OutcomeFail} {
			t.Run(tt.name+" with "+outcome.String(), func(t *testing.T) {
				inBubble(t, func(t *testing.T, s *historyScene) {
					last := 3 * time.Second
					s.start(1, "starved", "probed")
					s.report(outcome, "starved").report(OutcomeOK, "probed")
					s.at(last).report(outcome, "starved")
					for at := last + 5*time.Second; at < last+tt.gap; at += 5 * time.Second {
						s.at(at).report(OutcomeOK, "probed")
					}
					end := last + tt.gap
					s.at(end)

					label := map[Outcome]string{OutcomeOK: "healthy", OutcomeFail: "FAIL"}[outcome]
					live, later := []string{"0s " + label, "3s no data"}, []string{"0s " + label, "3s no data", end.String() + " " + label}
					if tt.known {
						live, later = live[:1], later[:1]
					}
					if outcome == OutcomeFail {
						if tt.known {
							live = []string{"0s FAIL goes on"}
						}
						later = append(slices.Clone(later[:len(later)-1]), later[len(later)-1]+" goes on")
					}
					s.requireTimeline("before the next result", "starved", append(live, end.String()+" now")...)
					s.report(outcome, "starved")
					s.at(end + time.Second)
					s.requireTimeline("after the next result", "starved", append(later, (end+time.Second).String()+" now")...)
				})
			})
		}
	}
}

func TestAMachineThatSleptIsACheckerThatWasNotRunning(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a", "late")
		s.report(OutcomeOK, "a", "late")
		s.at(historyLimit).report(OutcomeOK, "a")
		s.at(historyLimit + 5*time.Second)
		s.requireTimeline("awake, at the limit", "a", "0s healthy", "18s now")
		s.requireTimeline("awake, past the limit of the other", "late", "0s no data", "18s now")

		s.at(18*time.Second + historyLimit + time.Millisecond)
		s.requireTimeline("asleep just past the limit", "a", "0s healthy", "13s no data", "18s not running", "31.001s now")
		s.requireTimeline("asleep just past the limit", "late", "0s no data", "18s not running", "31.001s now")
		s.report(OutcomeFail, "a").report(OutcomeOK, "late")
		s.at(40 * time.Second)
		want := []string{"0s healthy", "13s no data", "18s not running", "31.001s FAIL goes on", "40s now"}
		s.requireTimeline("after the first result", "a", want...)
	})
}

func TestTheLimitForASleepFollowsTheSettings(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.timeout = time.Minute
		s.start(1, "a").report(OutcomeOK, "a")
		s.at(66 * time.Second)
		s.requireTimeline("exactly the limit", "a", "0s healthy", "1m6s now")
		s.at(132*time.Second + 1)
		s.requireTimeline("one nanosecond past the limit", "a", "0s no data", "1m6s not running", "2m12s now")
	})
}

func TestAStopAndAStartChangeNothingRecordedBefore(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a", "b")
		s.at(time.Second).report(OutcomeOK, "a").report(OutcomeUnreachable, "b")
		s.at(5*time.Second).report(OutcomeTimeout, "a")
		s.at(9*time.Second).report(OutcomeOK, "a", "b")
		s.at(11 * time.Second)
		s.requireTimeline("before the stop", "a", "0s no data", "1s healthy", "5s TIMEOUT", "9s healthy", "11s now")

		a := []string{"0s no data", "1s healthy", "5s TIMEOUT", "9s no data", "11s not running"}
		b := []string{"0s no data", "1s UNREACHABLE", "9s no data", "11s not running"}
		for i, away := range []time.Duration{time.Millisecond, historyLimit, time.Hour, 36 * time.Hour} {
			from := s.clock.now().Sub(historyBase) + away
			s.restart(from, 1, "a", "b")
			when := fmt.Sprintf("start %d", i+2)
			s.requireTimeline(when, "a", append(slices.Clone(a), from.String()+" now")...)
			s.requireTimeline(when, "b", append(slices.Clone(b), from.String()+" now")...)

			s.at(from+time.Second).report(OutcomeOK, "a")
			s.at(from+3*time.Second).report(OutcomeOK, "a")
			a = append(a, from.String()+" no data", (from+time.Second).String()+" healthy", (from+3*time.Second).String()+" not running")
			b = append(b, from.String()+" no data", (from+3*time.Second).String()+" not running")
		}
	})
}

func TestHealthIsUnknownAfterARestartUntilResultsSettleIt(t *testing.T) {
	for _, tt := range []struct {
		name  string
		after []Outcome
		want  []string
	}{
		{"nothing", nil, []string{"10s no data", "14s now"}},
		{"one failure", []Outcome{OutcomeFail}, []string{"10s no data", "14s now"}},
		{"two failures", []Outcome{OutcomeFail, OutcomeTimeout}, []string{"10s no data", "12s TIMEOUT goes on", "14s now"}},
		{"a good one", []Outcome{OutcomeOK}, []string{"10s healthy", "14s now"}},
		{"a failure and a good one", []Outcome{OutcomeFail, OutcomeOK}, []string{"10s no data", "12s healthy", "14s now"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				s.start(2, "a").report(OutcomeFail, "a", "a")
				s.at(5*time.Second).report(OutcomeFail, "a")
				s.restart(10*time.Second, 2, "a")
				requireHealth(t, s.c, "after the restart", map[string]string{"a": unknown})
				for i, outcome := range tt.after {
					s.at(time.Duration(10+2*i)*time.Second).report(outcome, "a")
				}
				s.at(14 * time.Second)
				s.requireTimeline("after the results", "a", append([]string{"0s FAIL", "5s not running"}, tt.want...)...)
			})
		})
	}
}

func TestAClockThatIsSetBackALittleChangesNothingRecorded(t *testing.T) {
	for _, back := range []time.Duration{1, time.Millisecond, time.Second, historyLimit - time.Millisecond, historyLimit} {
		for _, restart := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, restart %t", back, restart), func(t *testing.T) {
				inBubble(t, func(t *testing.T, s *historyScene) {
					s.start(1, "a")
					s.report(OutcomeOK, "a")
					s.at(10*time.Second).report(OutcomeOK, "a")
					s.at(20*time.Second).report(OutcomeOK, "a")
					if restart {
						s.stop()
					}
					s.at(20*time.Second - back)
					if restart {
						s.start(1, "a")
						s.requireTimeline("after the start", "a", "0s healthy", "20s now")
						s.stop()
						s.start(1, "a")
					}
					s.requireTimeline("while it waits", "a", "0s healthy", "20s now")
					s.report(OutcomeOK, "a").report(OutcomeTimeout, "a")
					requireHealth(t, s.c, "while it waits", map[string]string{"a": down})
					s.requireTimeline("a change while it waits", "a", "0s healthy", "20s TIMEOUT goes on", "20s now")
					s.at(20 * time.Second)
					s.requireTimeline("caught up", "a", "0s healthy", "20s TIMEOUT goes on", "20s now")
					s.at(25*time.Second).report(OutcomeOK, "a")
					s.at(26*time.Second).report(OutcomeOK, "a")
					want := []string{"0s healthy", "20s TIMEOUT", "25s healthy", "26s now"}
					s.requireTimeline("later", "a", want...)
					s.restart(26*time.Second, 1, "a").requireTimeline("after another restart", "a", want...)
				})
			})
		}
	}
}

func TestAClockThatIsSetBackFurtherReplacesTheSameTime(t *testing.T) {
	for _, back := range []time.Duration{historyLimit + time.Millisecond, 25 * time.Second} {
		for _, restart := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, restart %t", back, restart), func(t *testing.T) {
				inBubble(t, func(t *testing.T, s *historyScene) {
					s.start(1, "a", "b")
					for at := time.Duration(0); at <= 30*time.Second; at += 5 * time.Second {
						s.at(at).report(OutcomeOK, "a").report(OutcomeFail, "b")
					}
					from := 30*time.Second - back
					if restart {
						s.stop()
					}
					s.at(from)
					if restart {
						s.start(1, "a", "b")
					}
					s.requireTimeline("right after the change", "a", "0s healthy", from.String()+" now")
					s.requireTimeline("right after the change", "b", "0s FAIL", from.String()+" now")
					s.report(OutcomeTimeout, "a")
					at := from
					for at < 35*time.Second {
						at += 4 * time.Second
						s.at(at).report(OutcomeTimeout, "a")
					}
					a := []string{"0s healthy", from.String() + " TIMEOUT goes on", at.String() + " now"}
					b := []string{"0s FAIL", from.String() + " no data", at.String() + " now"}
					s.requireTimeline("past the old end", "a", a...)
					s.requireTimeline("past the old end", "b", b...)
					s.restart(at, 1, "a", "b")
					a[1] = from.String() + " TIMEOUT"
					s.requireTimeline("after another restart", "a", a...)
					s.requireTimeline("after another restart", "b", b...)
				})
			})
		}
	}
}

func TestSeveralChangesInOneMillisecondKeepTheLastOne(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a").report(OutcomeOK, "a")
		s.at(5 * time.Second)
		for range 5 {
			s.report(OutcomeFail, "a")
			synctest.Wait()
			s.report(OutcomeOK, "a")
			synctest.Wait()
		}
		s.report(OutcomeTimeout, "a")
		s.at(8*time.Second).report(OutcomeOK, "a")
		want := []string{"0s healthy", "5s TIMEOUT", "8s now"}
		s.requireTimeline("while running", "a", want...)
		s.restart(8*time.Second, 1, "a").requireTimeline("after a restart", "a", want...)
	})
}

func TestTheHistoryHasNoURLAndNoErrorText(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.startTargets(1, Target{Name: "orders", URL: "http://user:s3cret@backend.internal:81/private", ExpectedStatus: 204})
		result := Result{targetName: "orders", outcome: OutcomeUnreachable, errorData: fmt.Errorf("dial tcp backend.internal:81: refused")}
		deliver(t, s.c, result)
		for _, when := range []string{"while running", "after a restart"} {
			_, body := readHistoryBody(t, s.c)
			for _, leak := range []string{"backend", "internal", "81/", "private", "s3cret", "user", "http", "dial", "refused", "204"} {
				if strings.Contains(body, leak) {
					t.Errorf("%s: %q is in %s", when, leak, body)
				}
			}
			s.restart(time.Second, 1, "orders")
		}
	})
}

func TestTimeAfterABigSetBackKeepsWhatWasRecordedForIt(t *testing.T) {
	for _, restart := range []bool{false, true} {
		t.Run(fmt.Sprintf("restart %t", restart), func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				s.timeout = time.Minute
				s.start(1, "a")
				for at := time.Duration(0); at <= 60*time.Minute; at += time.Minute {
					s.at(at).report(OutcomeOK, "a")
				}
				for at := 10 * time.Minute; at <= 20*time.Minute; at += time.Minute {
					s.at(at).report(OutcomeFail, "a")
				}
				if restart {
					s.stop()
					s.at(40*time.Minute).start(1, "a")
				} else {
					s.at(40 * time.Minute)
				}
				got := timelineOf(t, s.read(), "a")
				want := []string{"0s healthy", "10m0s FAIL", "20m0s not running", "20m0.001s healthy", "40m0s now"}
				if !slices.Equal(got, want) {
					t.Errorf("restart %t:\n got %q\nwant %q", restart, got, want)
				}
			})
		})
	}
}

func TestAStartWithAClockYearsBackKeepsTheHistory(t *testing.T) {
	for _, years := range []int{50, 57} {
		t.Run(fmt.Sprintf("%d years", years), func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				wrong := -time.Duration(years) * 365 * day
				s.timeout = 6 * time.Hour
				s.at(-89*day).start(1, "a")
				for at := -89 * day; at <= 0; at += 6 * time.Hour {
					s.at(at).report([]Outcome{OutcomeOK, OutcomeFail}[int(-at/(6*time.Hour))%2], "a")
				}
				before := s.read()
				s.stop()
				s.at(wrong).start(1, "a").report(OutcomeFail, "a")
				s.at(wrong+time.Second).report(OutcomeOK, "a")
				s.read()
				s.at(10*time.Hour).report(OutcomeOK, "a")
				for _, when := range []string{"after the clock was corrected", "after a restart"} {
					answer := s.read()
					if got, want := dayTotals(answer.target(t, "a")), dayTotals(before.target(t, "a")); got != want {
						t.Fatalf("%s: days are\n  %s\nwant\n  %s", when, got, want)
					}
					if got, want := len(answer.target(t, "a").Outages), len(before.target(t, "a").Outages); got != want {
						t.Fatalf("%s: %d outages, want %d", when, got, want)
					}
					s.restart(10*time.Hour, 1, "a")
				}
			})
		})
	}
}
