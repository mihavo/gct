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

type probeMark struct {
	at    time.Duration
	label string
}

type timeSpan struct {
	from, to time.Duration
}

type probeScene struct {
	*historyScene
	names   []string
	marks   map[string][]probeMark
	changes map[string][]time.Duration
	health  map[string]Outcome
	failed  map[string]int
	ran     []timeSpan

	keptFrom time.Duration
}

func recordProbes(s *historyScene) *probeScene {
	s.withoutDiskWaits()
	return &probeScene{historyScene: s, marks: map[string][]probeMark{}, changes: map[string][]time.Duration{}}
}

func (p *probeScene) begin(at time.Duration, names ...string) {
	p.t.Helper()
	p.names = names
	p.health, p.failed = map[string]Outcome{}, map[string]int{}
	p.ran = append(p.ran, timeSpan{at, at})
	p.at(at).start(1, names...)
}

func (p *probeScene) result(at time.Duration, outcome Outcome, names ...string) {
	p.t.Helper()
	p.at(at)
	p.ran[len(p.ran)-1].to = at
	for _, name := range names {
		p.report(outcome, name)
		if outcome == OutcomeOK {
			p.failed[name] = 0
		} else {
			p.failed[name]++
		}
		health := min(outcome, OutcomeFail)
		if before, known := p.health[name]; !known || before != health {
			p.changes[name] = append(p.changes[name], at)
		}
		p.health[name] = health
		p.marks[name] = append(p.marks[name], probeMark{at, fmt.Sprintf("%s %d", outcome, p.failed[name])})
	}
}

func (p *probeScene) recordQuickly(at time.Duration, names ...string) {
	p.at(at)
	p.ran[len(p.ran)-1].to = at
	for _, name := range names {
		p.c.history.record(p.clock.now(), Result{targetName: name, outcome: OutcomeOK, statusCode: 200}, healthHealthy, 0)
		p.marks[name] = append(p.marks[name], probeMark{at, "OK 0"})
	}
}

func (p *probeScene) lastOutcome(name string) Outcome {
	if p.health[name] == OutcomeFail {
		return OutcomeFail
	}
	return OutcomeOK
}

func saveAndDelete() {
	time.Sleep(historySaveInterval + time.Second)
	synctest.Wait()
}

func (s *historyScene) ask(name string, from, to time.Duration) (probesAnswerBody, string) {
	s.t.Helper()
	query := url.Values{
		"target": {name},
		"from":   {s.clock.base.Add(from).Format(time.RFC3339Nano)},
		"to":     {s.clock.base.Add(to).Format(time.RFC3339Nano)},
	}
	rec := request(s.c, http.MethodGet, "/history/probes?"+query.Encode())
	if rec.Code != http.StatusOK {
		s.t.Fatalf("GET /history/probes = %d %s, want 200", rec.Code, rec.Body)
	}
	answer, body := decodeProbes(s.t, rec.Body.String())
	if answer.Available {
		requireSoundProbes(s.t, answer, body, s.clock.base.Add(from), s.clock.base.Add(to))
	}
	return answer, body
}

func decodeProbes(t *testing.T, content string) (probesAnswerBody, string) {
	t.Helper()
	body := strings.TrimSpace(content)
	var answer probesAnswerBody
	if err := json.Unmarshal([]byte(body), &answer); err != nil {
		t.Fatalf("decoding %q: %v", body, err)
	}
	return answer, body
}

func requireSoundProbes(t *testing.T, answer probesAnswerBody, body string, from, to time.Time) {
	t.Helper()
	if !strings.Contains(body, `"kept":[`) || !strings.Contains(body, `"probes":[`) {
		t.Fatalf("a list is missing or null in %s", body)
	}
	for i, kept := range answer.Kept {
		if !kept.From.Before(*kept.To) || kept.From.Before(from) || kept.To.After(to) || kept.To.After(answer.Now) {
			t.Fatalf("kept %s isn't inside %s to %s, now %s", describeSpan(kept), from, to, answer.Now)
		}
		if i > 0 && !kept.From.After(*answer.Kept[i-1].To) {
			t.Fatalf("kept %s overlaps or touches %s", describeSpan(kept), describeSpan(answer.Kept[i-1]))
		}
	}
	for i, probe := range answer.Probes {
		if probe.At.Before(from) || !probe.At.Before(to) || probe.At.After(answer.Now) {
			t.Fatalf("a target probe at %s isn't inside %s to %s, now %s", probe.At, from, to, answer.Now)
		}
		if i > 0 && probe.At.Before(answer.Probes[i-1].At) {
			t.Fatalf("a target probe at %s comes after one at %s", probe.At, answer.Probes[i-1].At)
		}
	}
}

func (s *historyScene) everything(name string, from, to time.Duration) (kept []timeSpan, marks []probeMark) {
	s.t.Helper()
	for at := from; at < to; at += time.Hour {
		answer, body := s.ask(name, at, min(at+time.Hour, to))
		if !answer.Available {
			s.t.Fatalf("the target probes aren't available: %s", body)
		}
		for _, span := range answer.Kept {
			next := timeSpan{span.From.Sub(s.clock.base), span.To.Sub(s.clock.base)}
			if n := len(kept); n > 0 && next.from == at && kept[n-1].to == at {
				kept[n-1].to = next.to
				continue
			}
			kept = append(kept, next)
		}
		for _, probe := range answer.Probes {
			marks = append(marks, probeMark{probe.At.Sub(s.clock.base), fmt.Sprintf("%s %d", probe.Result, probe.FailedInARow)})
		}
	}
	return kept, marks
}

func (p *probeScene) wantedAfterDeleting(name string) (kept []timeSpan, marks []probeMark) {
	const block = 10 * time.Minute
	base := p.clock.base
	blockOf := func(at time.Duration) time.Duration {
		into := time.Duration(base.Add(at).Minute()%10)*time.Minute + time.Duration(base.Add(at).Second())*time.Second + time.Duration(base.Add(at).Nanosecond())
		return at - into
	}
	stays := map[time.Duration]bool{}
	for _, change := range p.changes[name] {
		start := blockOf(change)
		stays[start] = true
		if change-start < time.Minute {
			stays[start-block] = true
		}
	}
	now := p.ran[len(p.ran)-1].to
	isKept := func(at time.Duration) bool {
		start := blockOf(at)
		return at >= p.keptFrom && (stays[start] || start+block > now-day)
	}
	for _, run := range p.ran {
		for at := run.from; at < run.to; {
			end := min(blockOf(at)+block, run.to)
			if isKept(at) {
				if n := len(kept); n > 0 && kept[n-1].to == at {
					kept[n-1].to = end
				} else {
					kept = append(kept, timeSpan{at, end})
				}
			}
			at = end
		}
	}
	for _, mark := range p.marks[name] {
		if isKept(mark.at) {
			marks = append(marks, mark)
		}
	}
	return kept, marks
}

func (p *probeScene) requireExact(when, name string, kept []timeSpan, marks []probeMark) {
	p.t.Helper()
	gotKept, gotMarks := p.everything(name, p.ran[0].from-time.Hour, p.ran[len(p.ran)-1].to+time.Millisecond)
	if !slices.Equal(gotKept, kept) {
		p.t.Fatalf("%s: kept of %q is\n%v\nwant\n%v", when, name, gotKept, kept)
	}
	requireMarks(p.t, when+": "+name, gotMarks, marks)
}

func requireMarks(t *testing.T, when string, got, want []probeMark) {
	t.Helper()
	if slices.Equal(got, want) {
		return
	}
	for i := range max(len(got), len(want)) {
		if i >= len(got) || i >= len(want) || got[i] != want[i] {
			t.Fatalf("%s: %d target probes, want %d, and number %d differs:\n%v\nwant\n%v", when, len(got), len(want), i, got[i:min(i+3, len(got))], want[i:min(i+3, len(want))])
		}
	}
}

func (p *probeScene) requireAllRecorded(when string) {
	p.t.Helper()
	for _, name := range p.names {
		var ran []timeSpan
		for _, run := range p.ran {
			if run.from < run.to {
				ran = append(ran, run)
			}
		}
		p.requireExact(when, name, ran, p.marks[name])
	}
}

func (p *probeScene) requireOldOnesDeleted(when string) {
	p.t.Helper()
	for _, name := range p.names {
		kept, marks := p.wantedAfterDeleting(name)
		p.requireExact(when, name, kept, marks)
	}
}

func (p *probeScene) requireHonest(when, name string, kept []timeSpan, got []probeMark) {
	p.t.Helper()
	next := 0
	for _, mark := range got {
		for next < len(p.marks[name]) && p.marks[name][next] != mark {
			next++
		}
		if next == len(p.marks[name]) {
			p.t.Fatalf("%s: %q has the target probe %v, which was never recorded, or twice, or in another order", when, name, mark)
		}
		next++
	}
	in := func(marks []probeMark, span timeSpan) (inside []probeMark) {
		for _, mark := range marks {
			if mark.at >= span.from && mark.at < span.to {
				inside = append(inside, mark)
			}
		}
		return inside
	}
	for _, span := range kept {
		requireMarks(p.t, fmt.Sprintf("%s: %q, kept %s to %s", when, name, span.from, span.to), in(got, span), in(p.marks[name], span))
	}
}
