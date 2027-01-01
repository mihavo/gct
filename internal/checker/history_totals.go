package checker

import (
	"math"
	"slices"
)

const (
	maxOutages = 1000
	maxNoData  = 1000
)

type dayTotal struct {
	day       int64
	healthy   int64
	unhealthy int64
}

type outage struct {
	span
	result  string
	ongoing bool
}

type targetTotals struct {
	days         []dayTotal
	known        []span
	outages      []outage
	completeFrom int64
}

type historyTotals struct {
	running []span
	targets []targetTotals
}

func newHistoryTotals(targets int) *historyTotals {
	totals := &historyTotals{targets: make([]targetTotals, targets)}
	for i := range totals.targets {
		totals.targets[i].completeFrom = math.MinInt64
	}
	return totals
}

func (t *historyTotals) clone() *historyTotals {
	copied := &historyTotals{running: slices.Clone(t.running), targets: slices.Clone(t.targets)}
	for i, target := range copied.targets {
		copied.targets[i].days = slices.Clone(target.days)
		copied.targets[i].known = slices.Clone(target.known)
		copied.targets[i].outages = slices.Clone(target.outages)
	}
	return copied
}

func (t *historyTotals) add(s stretch, ongoing bool) {
	if s.target == runningChecker {
		t.running = appendSpan(t.running, s.span)
		return
	}
	target := &t.targets[s.target]
	target.known = appendSpan(target.known, s.span)
	target.addToDays(s)
	if s.health == healthUnhealthy {
		target.addOutage(outage{span: s.span, result: s.result, ongoing: ongoing})
	}
}

func (t *targetTotals) addToDays(s stretch) {
	for from := s.from; from < s.to; {
		day := startOfDay(from)
		to := min(s.to, day+millisecondsPerDay)
		if n := len(t.days); n == 0 || t.days[n-1].day != day {
			t.days = append(t.days, dayTotal{day: day})
		}
		total := &t.days[len(t.days)-1]
		if s.health == healthHealthy {
			total.healthy += to - from
		} else {
			total.unhealthy += to - from
		}
		from = to
	}
}

func (t *targetTotals) addOutage(o outage) {
	t.outages = append(t.outages, o)
	if len(t.outages) > maxOutages {
		t.completeFrom = t.outages[0].to
		t.outages = t.outages[1:]
	}
}

func (t *historyTotals) forgetBefore(from int64) {
	ended := func(s span) bool { return s.to < from }
	t.running = dropWhile(t.running, ended)
	for i := range t.targets {
		target := &t.targets[i]
		target.known = dropWhile(target.known, ended)
		target.days = dropWhile(target.days, func(d dayTotal) bool { return d.day < from })
		target.outages = dropWhile(target.outages, func(o outage) bool { return ended(o.span) })
	}
}

func dropWhile[T any](list []T, drop func(T) bool) []T {
	for len(list) > 0 && drop(list[0]) {
		list = list[1:]
	}
	return list
}

func appendSpan(spans []span, s span) []span {
	if s.from >= s.to {
		return spans
	}
	if n := len(spans); n > 0 && s.from <= spans[n-1].to {
		spans[n-1].to = max(spans[n-1].to, s.to)
		return spans
	}
	return append(spans, s)
}

func without(spans, removed []span) []span {
	var left []span
	for _, s := range spans {
		for len(removed) > 0 && removed[0].to <= s.from {
			removed = removed[1:]
		}
		for _, r := range removed {
			if r.from >= s.to {
				break
			}
			left = appendSpan(left, span{from: s.from, to: r.from})
			s.from = max(s.from, r.to)
		}
		left = appendSpan(left, s)
	}
	return left
}

func since(spans []span, from int64) []span {
	var left []span
	for _, s := range spans {
		left = appendSpan(left, span{from: max(s.from, from), to: s.to})
	}
	return left
}
