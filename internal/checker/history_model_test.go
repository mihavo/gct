package checker

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	modelNotRunning = "not running"
	modelNoData     = "no data"
	modelHealthy    = "healthy"
)

type modelSpan struct {
	from, to time.Duration
	label    string
}

type modelTarget struct {
	past   []modelSpan
	label  string
	since  time.Duration
	last   time.Duration
	failed int
	health string
}

type historyModel struct {
	limit     time.Duration
	threshold int
	now       time.Duration
	wrongTo   time.Duration
	targets   map[string]*modelTarget
}

func (m *modelTarget) add(from, to time.Duration, label string) {
	if from >= to {
		return
	}
	if n := len(m.past); n > 0 && m.past[n-1].to == from && m.past[n-1].label == label && slices.Contains([]string{modelNoData, modelHealthy, modelNotRunning}, label) {
		m.past[n-1].to = to
		return
	}
	m.past = append(m.past, modelSpan{from, to, label})
}

func (m *modelTarget) lose(now time.Duration) {
	if m.label != "" {
		m.add(m.since, m.last, m.label)
		m.since = m.last
	}
	m.add(m.since, now, modelNoData)
	m.label = ""
	m.since = now
}

func (m *modelTarget) cut(at time.Duration) {
	m.past = slices.DeleteFunc(m.past, func(s modelSpan) bool { return s.from >= at })
	if n := len(m.past); n > 0 {
		m.past[n-1].to = min(m.past[n-1].to, at)
	}
	m.since = at
}

func (m *historyModel) move(to time.Duration, restarted bool) {
	switch {
	case to < m.now-m.limit:
		for _, target := range m.targets {
			target.lose(m.now)
			target.cut(to)
		}
		m.wrongTo = max(m.wrongTo, m.now)
		m.now = to
	case to <= m.now:
	case to > m.now+m.limit || restarted:
		for _, target := range m.targets {
			target.lose(m.now)
			target.add(m.now, to, modelNotRunning)
			target.since = to
		}
		m.now = to
	default:
		m.now = to
	}
}

func (m *historyModel) result(name string, outcome Outcome) {
	target := m.targets[name]
	if outcome == OutcomeOK {
		target.failed, target.health = 0, up
	} else if target.failed++; target.failed >= m.threshold {
		target.health = down
	}
	if target.label != "" && m.now-target.last > m.limit {
		target.lose(m.now)
	}
	label := ""
	switch target.health {
	case up:
		label = modelHealthy
	case down:
		label = outcome.String()
		if target.label != "" && target.label != modelHealthy {
			label = target.label
		}
	}
	if label != target.label {
		before := target.label
		if before == "" {
			before = modelNoData
		}
		target.add(target.since, m.now, before)
		target.since = m.now
		target.label = label
	}
	target.last = m.now
}

func (m *historyModel) restart(at time.Duration) {
	for _, target := range m.targets {
		target.lose(m.now)
		target.failed, target.health = 0, ""
	}
	m.move(at, true)
}

func (m *historyModel) timeline(name string) []string {
	target := *m.targets[name]
	target.past = slices.Clone(target.past)
	if target.label != "" && m.now-target.last > m.limit {
		target.lose(m.now)
	}
	switch {
	case target.label == "":
		target.add(target.since, m.now, modelNoData)
	case target.label == modelHealthy:
		target.add(target.since, m.now, modelHealthy)
	default:
		n := len(target.past)
		if m.now > target.since || n > 0 && target.past[n-1].label != modelNotRunning {
			target.past = append(target.past, modelSpan{target.since, m.now, target.label + " goes on"})
		}
	}
	if len(target.past) > 0 && target.past[0].label == modelNotRunning {
		target.past = target.past[1:]
	}
	lines := make([]string, 0, len(target.past)+1)
	for _, s := range target.past {
		lines = append(lines, s.from.String()+" "+s.label)
	}
	return append(lines, m.now.String()+" now")
}

func TestTheHistoryMatchesASimpleModelInRandomRuns(t *testing.T) {
	for seed := range uint64(12) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) { compareWithModel(s, seed) })
		})
	}
}

func compareWithModel(s *historyScene, seed uint64) {
	random := rand.New(rand.NewPCG(seed, 151))
	names := []string{"a", "b", "c"}
	threshold := 1 + int(seed%3)
	begin := 12*time.Hour - 2*time.Minute
	s.clock.base = historyBase.In(time.FixedZone("half an hour off", 5*3600+1800))
	s.at(begin).start(threshold, names...)
	m := &historyModel{limit: historyLimit, threshold: threshold, now: begin, targets: map[string]*modelTarget{}}
	for _, name := range names {
		m.targets[name] = &modelTarget{since: begin}
	}

	var steps []string
	check := func() {
		answer := s.read()
		for _, name := range slices.Sorted(maps.Keys(m.targets)) {
			if got, want := timelineOf(s.t, answer, name), m.timeline(name); !slices.Equal(got, want) {
				s.t.Fatalf("after\n  %s\nthe history of %q is\n  %s\nwant\n  %s", strings.Join(steps, "\n  "), name, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
			}
		}
	}

	clock := begin
	outcomes := []Outcome{OutcomeOK, OutcomeOK, OutcomeOK, OutcomeFail, OutcomeTimeout, OutcomeUnreachable}
	for range 80 {
		move := []time.Duration{0, time.Millisecond, time.Second, 2 * time.Second, 5 * time.Second, historyLimit - 1, historyLimit}[random.IntN(7)]
		restart := random.IntN(12) == 0
		switch random.IntN(16) {
		case 0:
			move = historyLimit + time.Millisecond
		case 1:
			move = time.Minute
		case 2:
			move = -time.Duration(random.IntN(13)) * time.Second
		case 3:
			move = m.now - clock - historyLimit
		case 4:
			move = m.now - clock - historyLimit - time.Millisecond
		case 5:
			move = -time.Duration(random.IntN(40)) * time.Second
		}
		clock = max(clock+move, begin)
		if hidden := m.now < m.wrongTo; hidden && clock > m.now && (restart || clock > m.now+historyLimit) {
			restart = false
			clock = m.now + historyInterval
		}
		clock = clock.Truncate(time.Millisecond)
		if restart {
			s.restart(clock, threshold, names...)
			m.restart(clock)
			steps = append(steps, "restart at "+clock.String())
		} else {
			s.at(clock)
			m.move(clock, false)
			steps = append(steps, "clock at "+clock.String())
		}
		if random.IntN(3) == 0 {
			check()
		}
		for _, name := range names {
			if random.IntN(3) == 0 {
				outcome := outcomes[random.IntN(len(outcomes))]
				s.report(outcome, name)
				m.result(name, outcome)
				steps = append(steps, name+" "+outcome.String())
			}
		}
		check()
	}
	s.restart(clock, threshold, names...)
	m.restart(clock)
	steps = append(steps, "last restart at "+clock.String())
	check()
}
