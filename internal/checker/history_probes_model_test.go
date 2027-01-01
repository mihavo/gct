package checker

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type probeModel struct {
	now    time.Duration
	marks  map[string][]probeMark
	behind map[string][]probeMark
	unsure []time.Duration
}

func (m *probeModel) explains(kept, running []timeSpan) bool {
	claims := func(at timeSpan) bool {
		return slices.ContainsFunc(running, func(run timeSpan) bool { return at.from >= run.from && at.to <= run.to })
	}
	for _, span := range kept {
		if span.from >= span.to || !claims(span) {
			return false
		}
	}
	for _, run := range running {
		at := run.from
		for _, span := range append(slices.Clone(kept), timeSpan{run.to, run.to}) {
			if span.to < at || span.from > run.to {
				continue
			}
			if missing := span.from - at; missing > time.Millisecond || missing > 0 && !slices.Contains(m.unsure, at) {
				return false
			}
			at = max(at, span.to)
		}
	}
	return true
}

func marksFrom(marks []probeMark, from, to time.Duration) (inside []probeMark) {
	for _, mark := range marks {
		if mark.at >= from && mark.at < to {
			inside = append(inside, mark)
		}
	}
	return inside
}

func (m *probeModel) move(to time.Duration, restarted bool, names []string) {
	const end = 1000 * time.Hour
	for _, name := range names {
		switch {
		case to < m.now-historyLimit:
			m.behind[name] = slices.Concat(marksFrom(m.marks[name], to, end), m.behind[name])
			m.marks[name] = marksFrom(m.marks[name], 0, to)
		case to <= m.now:
			continue
		case restarted || to > m.now+historyLimit:
			m.marks[name] = append(m.marks[name], marksFrom(m.behind[name], m.now+time.Millisecond, to)...)
		}
		m.behind[name] = marksFrom(m.behind[name], to+time.Millisecond, end)
	}
	if to < m.now-historyLimit || to > m.now {
		m.now = to
	}
}

func TestTargetProbesMatchASimpleModelInRandomRuns(t *testing.T) {
	answers, refused := 0, 0
	for seed := range uint64(2) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				s.withoutDiskWaits()
				answered, unavailable := compareTargetProbes(s, seed)
				answers += answered
				refused += unavailable
			})
		})
	}
	if answers < 3*refused {
		t.Errorf("only %d answers, and %d that weren't available", answers, refused)
	}
}

func compareTargetProbes(s *historyScene, seed uint64) (answers, refused int) {
	random := rand.New(rand.NewPCG(seed, 153))
	names := []string{"a", "b"}
	grid := []time.Duration{time.Millisecond, time.Second}[seed%2]
	m := &probeModel{marks: map[string][]probeMark{}, behind: map[string][]probeMark{}}
	failed := map[string]int{}
	var steps []string
	var unlock func()
	clock := time.Duration(0)
	s.start(2, names...)

	check := func() {
		s.t.Helper()
		running := readRunning(s)
		for _, name := range names {
			answer, body := s.ask(name, 0, time.Hour)
			if !answer.Available {
				if unlock == nil {
					s.t.Fatalf("after\n  %s\nthe answer is %s", strings.Join(steps, "\n  "), body)
				}
				refused++
				continue
			}
			answers++
			kept, marks := s.everything(name, 0, time.Hour)
			if !slices.Equal(marks, m.marks[name]) {
				s.t.Fatalf("after\n  %s\nthe target probes of %q are\n%v\nwant\n%v", strings.Join(steps, "\n  "), name, marks, m.marks[name])
			}
			if !m.explains(kept, running) {
				s.t.Fatalf("after\n  %s\nkept of %q is\n%v\nbut the checker was running\n%v", strings.Join(steps, "\n  "), name, kept, running)
			}
		}
	}
	restart := func(how string, at time.Duration) {
		clock = max(at, 0)
		if clock <= m.now && clock >= m.now-historyLimit {
			m.unsure = append(m.unsure, m.now)
		}
		s.at(clock).start(2, names...)
		m.move(clock, true, names)
		clear(failed)
		steps = append(steps, how+", start at "+clock.String())
	}
	for range 70 {
		switch step := random.IntN(20); {
		case step < 3:
			time.Sleep(time.Duration(random.IntN(11_000)) * time.Millisecond)
			steps = append(steps, "pause")
		case step == 3 && unlock == nil:
			synctest.Wait()
			unlock = lockHistory(s.t, s.path, "IMMEDIATE")
			steps = append(steps, "lock")
		case step <= 5 && unlock != nil:
			unlock()
			unlock = nil
			saveAndDelete()
			steps = append(steps, "unlock")
		case step == 6 && unlock == nil:
			s.stop()
			restart("stop", m.now+(time.Duration(random.IntN(30_000)-15_000)*time.Millisecond).Truncate(grid))
		case step == 7 && unlock == nil:
			saveAndDelete()
			s.crash()
			restart("crash after a save", m.now+max(grid, (time.Duration(random.IntN(30_000))*time.Millisecond).Truncate(grid)))
		case step == 8 && unlock == nil:
			s.stop()
			restart("stop", m.now)
		default:
			clock += (time.Duration(random.IntN(4000)) * time.Millisecond).Truncate(grid)
			switch random.IntN(12) {
			case 0:
				clock = m.now + historyLimit
			case 1:
				clock = m.now + historyLimit + time.Millisecond
			case 2:
				clock = m.now - historyLimit
			case 3:
				clock = m.now - historyLimit - time.Millisecond
			case 4:
				clock = m.now - time.Duration(random.IntN(90))*time.Second
			case 5:
				clock = m.now + time.Duration(random.IntN(60))*time.Second
			}
			clock = max(clock, 0)
			s.at(clock)
			m.move(clock, false, names)
			for range random.IntN(3) {
				name := names[random.IntN(len(names))]
				outcome := []Outcome{OutcomeOK, OutcomeFail, OutcomeTimeout}[random.IntN(3)]
				if failed[name]++; outcome == OutcomeOK {
					failed[name] = 0
				}
				s.report(outcome, name)
				m.marks[name] = append(m.marks[name], probeMark{m.now, fmt.Sprintf("%s %d", outcome, failed[name])})
			}
			s.c.history.mark(s.clock.now())
			steps = append(steps, "clock at "+clock.String())
		}
		check()
	}
	if unlock != nil {
		unlock()
	}
	return answers, refused
}

func TestKeptIsHonestAfterRandomLosses(t *testing.T) {
	lost := 0
	for seed := range uint64(3) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) { lost += loseTargetProbes(s, seed) })
		})
	}
	if lost == 0 {
		t.Error("nothing was lost, so this test shows nothing")
	}
}

func loseTargetProbes(s *historyScene, seed uint64) int {
	random := rand.New(rand.NewPCG(seed, 1530))
	names := []string{"a", "b"}
	p := recordProbes(s)
	p.begin(0, names...)
	unlock := func() {}
	locked := false
	at, recorded, lost := time.Duration(0), time.Duration(0), 0
	check := func(when string) {
		s.t.Helper()
		for _, name := range names {
			kept, marks := p.everything(name, 0, time.Hour)
			p.requireHonest(when, name, kept, marks)
		}
	}
	restart := func() {
		locked = false
		at = max(recorded+time.Duration(random.IntN(32_000)-12_000)*time.Millisecond, 0)
		for slices.ContainsFunc(names, func(name string) bool { return len(marksFrom(p.marks[name], at, at+time.Millisecond)) > 0 }) {
			at += time.Millisecond
		}
		p.begin(at, names...)
		answer, _ := s.ask("a", 0, time.Hour)
		recorded = answer.Now.Sub(s.clock.base)
		for _, name := range names {
			before := len(p.marks[name])
			p.marks[name] = marksFrom(p.marks[name], 0, recorded+time.Millisecond)
			lost += before - len(p.marks[name])
		}
	}
	for range 90 {
		switch step := random.IntN(20); {
		case step == 0 && !locked:
			synctest.Wait()
			unlock, locked = lockHistory(s.t, s.path, "IMMEDIATE"), true
		case step == 1 && locked:
			unlock()
			locked = false
			time.Sleep(time.Duration(random.IntN(3)) * time.Second)
		case step == 2:
			s.crash()
			restart()
		case step == 3:
			s.stop()
			time.Sleep(time.Second)
			unlock()
			restart()
		case step < 7:
			time.Sleep(time.Duration(random.IntN(12_000)) * time.Millisecond)
		default:
			at += time.Duration(random.IntN(4)) * 700 * time.Millisecond
			switch random.IntN(15) {
			case 0:
				at += historyLimit
			case 1:
				at = max(at-time.Duration(random.IntN(6_000))*time.Millisecond, recorded-historyLimit, 0)
			}
			recorded = max(recorded, at)
			p.at(at)
			for range 1 + random.IntN(2) {
				name := names[random.IntN(2)]
				s.report(OutcomeOK, name)
				p.marks[name] = append(p.marks[name], probeMark{recorded, "OK 0"})
			}
		}
		if random.IntN(3) == 0 {
			check("in the middle")
		}
	}
	check("at the end")
	for _, name := range names {
		_, marks := p.everything(name, 0, time.Hour)
		lost += len(p.marks[name]) - len(marks)
	}
	return lost
}

func readRunning(s *historyScene) (running []timeSpan) {
	answer, _ := readHistoryBody(s.t, s.c)
	for _, run := range answer.Running {
		running = append(running, timeSpan{run.From.Sub(historyBase), run.To.Sub(historyBase)})
	}
	return running
}
