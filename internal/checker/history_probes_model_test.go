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

func (m *probeModel) withUnsure(spans []timeSpan) (joined []timeSpan) {
	all := slices.Clone(spans)
	for _, at := range m.unsure {
		all = append(all, timeSpan{at, at + time.Millisecond})
	}
	slices.SortFunc(all, func(a, b timeSpan) int { return int(a.from - b.from) })
	for _, span := range all {
		if n := len(joined); n > 0 && span.from <= joined[n-1].to {
			joined[n-1].to = max(joined[n-1].to, span.to)
			continue
		}
		joined = append(joined, span)
	}
	return joined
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

func (m *probeModel) isBesideAnOldOne(clock time.Duration) bool {
	for name, marks := range m.behind {
		if clock > m.now && len(marksFrom(marks, clock, clock+2*time.Millisecond)) > 0 {
			return true
		}
		if clock < m.now && len(marksFrom(m.marks[name], clock+time.Millisecond, clock+2*time.Millisecond)) > 0 {
			return true
		}
	}
	return false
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
			if !slices.Equal(m.withUnsure(kept), m.withUnsure(running)) {
				s.t.Fatalf("after\n  %s\nkept of %q is\n%v\nbut the checker was running\n%v", strings.Join(steps, "\n  "), name, kept, running)
			}
		}
	}
	restart := func(how string, at time.Duration) {
		clock = max(at, 0)
		for m.isBesideAnOldOne(clock) {
			clock += time.Millisecond
		}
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
			restart("stop", m.now+time.Duration(random.IntN(30_000)-15_000)*time.Millisecond)
		case step == 7 && unlock == nil:
			saveAndDelete()
			s.crash()
			restart("crash after a save", m.now+time.Duration(random.IntN(30_000)+1)*time.Millisecond)
		case step == 8 && unlock == nil:
			s.stop()
			restart("stop", m.now)
		default:
			clock += time.Duration(random.IntN(3000)) * time.Millisecond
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
			for m.isBesideAnOldOne(clock) {
				clock += time.Millisecond
			}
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
	at := time.Duration(0)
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
			locked = false
			at += time.Duration(random.IntN(20_000)+1) * time.Millisecond
			p.begin(at, names...)
		case step == 3:
			s.stop()
			time.Sleep(time.Second)
			unlock()
			locked = false
			at += time.Duration(random.IntN(20_000)+1) * time.Millisecond
			p.begin(at, names...)
		case step < 7:
			time.Sleep(time.Duration(random.IntN(12_000)) * time.Millisecond)
		default:
			at += time.Duration(random.IntN(4)) * 700 * time.Millisecond
			if random.IntN(15) == 0 {
				at += historyLimit
			}
			p.result(at, []Outcome{OutcomeOK, OutcomeOK, OutcomeFail}[random.IntN(3)], names[random.IntN(2)])
		}
		if random.IntN(3) == 0 {
			for _, name := range names {
				kept, marks := p.everything(name, 0, time.Hour)
				p.requireHonest("in the middle", name, kept, marks)
			}
		}
	}
	lost := 0
	for _, name := range names {
		kept, marks := p.everything(name, 0, time.Hour)
		p.requireHonest("at the end", name, kept, marks)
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
