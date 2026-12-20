package gate

import (
	"errors"
	"math"
	"math/rand/v2"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var breakerEpoch = time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)

const (
	breakerTestThreshold = 3
	breakerTestOpen      = 30 * time.Second
)

var breakerResults = []struct {
	name   string
	result Result
}{
	{"success", ResultSuccess},
	{"failure", ResultFailure},
	{"ignored", ResultIgnored},
}

type breakerClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *breakerClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *breakerClock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = t
}

func (c *breakerClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type breakerSnapshot struct {
	state      breakerState
	failures   int
	probing    bool
	generation uint64
	openedAt   time.Time
}

func snapshotBreaker(b *breaker) breakerSnapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	return breakerSnapshot{
		state:      b.state,
		failures:   b.failures,
		probing:    b.probing,
		generation: b.generation,
		openedAt:   b.openedAt,
	}
}

func newTestBreaker(t *testing.T, threshold int, openDuration time.Duration) (*breaker, *breakerClock) {
	t.Helper()
	b, err := newBreaker(threshold, openDuration, func(from, to breakerState) {})
	if err != nil {
		t.Fatalf("newBreaker(%d, %v) error: %v", threshold, openDuration, err)
	}
	c := &breakerClock{t: breakerEpoch}
	b.now = c.now
	return b, c
}

func mustAllowBreaker(t *testing.T, b *breaker) Ticket {
	t.Helper()
	tk, ok := b.Allow()
	if !ok {
		t.Fatalf("Allow rejected, want admitted; breaker %+v", snapshotBreaker(b))
	}
	if tk == (Ticket{}) {
		t.Fatalf("Allow admitted with the zero Ticket")
	}
	return tk
}

func mustRejectBreaker(t *testing.T, b *breaker) {
	t.Helper()
	tk, ok := b.Allow()
	if ok {
		t.Fatalf("Allow admitted, want rejected; breaker %+v", snapshotBreaker(b))
	}
	if tk != (Ticket{}) {
		t.Fatalf("rejected Allow returned %+v, want the zero Ticket", tk)
	}
}

func failBreaker(t *testing.T, b *breaker, n int) {
	t.Helper()
	for range n {
		b.Report(mustAllowBreaker(t, b), ResultFailure)
	}
}

func tripBreaker(t *testing.T, b *breaker, c *breakerClock) time.Time {
	t.Helper()
	c.advance(7 * time.Second)
	failBreaker(t, b, b.threshold)
	s := snapshotBreaker(b)
	if s.state != stateOpen {
		t.Fatalf("after %d failures state = %v, want open", b.threshold, s.state)
	}
	if !s.openedAt.Equal(c.now()) {
		t.Fatalf("openedAt = %v, want %v", s.openedAt, c.now())
	}
	return c.now()
}

func halfOpenBreaker(t *testing.T, b *breaker, c *breakerClock) Ticket {
	t.Helper()
	opened := tripBreaker(t, b, c)
	c.set(opened.Add(b.openDuration))
	probe := mustAllowBreaker(t, b)
	s := snapshotBreaker(b)
	if s.state != stateHalfOpen || !s.probing {
		t.Fatalf("after the open duration got %+v, want half-open with the probe held", s)
	}
	return probe
}

type breakerSetup struct {
	name  string
	build func(t *testing.T) (*breaker, *breakerClock, Ticket)
}

func breakerStaleSetups() []breakerSetup {
	return []breakerSetup{
		{"closed after a full cycle, ticket from the first closed", func(t *testing.T) (*breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			stale := mustAllowBreaker(t, b)
			b.Report(halfOpenBreaker(t, b, c), ResultSuccess)
			failBreaker(t, b, breakerTestThreshold-1)
			return b, c, stale
		}},
		{"open, ticket from closed", func(t *testing.T) (*breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			stale := mustAllowBreaker(t, b)
			tripBreaker(t, b, c)
			return b, c, stale
		}},
		{"half-open with the probe held, ticket from closed", func(t *testing.T) (*breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			stale := mustAllowBreaker(t, b)
			halfOpenBreaker(t, b, c)
			return b, c, stale
		}},
		{"half-open with the slot free, ticket from closed", func(t *testing.T) (*breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			stale := mustAllowBreaker(t, b)
			b.Report(halfOpenBreaker(t, b, c), ResultIgnored)
			return b, c, stale
		}},
		{"closed after the probe succeeded, the probe's ticket", func(t *testing.T) (*breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultSuccess)
			failBreaker(t, b, breakerTestThreshold-1)
			return b, c, probe
		}},
		{"open after the probe failed, the probe's ticket", func(t *testing.T) (*breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultFailure)
			return b, c, probe
		}},
		{"half-open again with the probe held, the previous probe's ticket", func(t *testing.T) (*breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultFailure)
			c.set(snapshotBreaker(b).openedAt.Add(breakerTestOpen))
			mustAllowBreaker(t, b)
			return b, c, probe
		}},
		{"half-open again with the slot free, the previous probe's ticket", func(t *testing.T) (*breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultFailure)
			c.set(snapshotBreaker(b).openedAt.Add(breakerTestOpen))
			b.Report(mustAllowBreaker(t, b), ResultIgnored)
			return b, c, probe
		}},
	}
}

func checkBreakerUnchanged(t *testing.T, b *breaker, before breakerSnapshot) {
	t.Helper()
	after := snapshotBreaker(b)
	if after != before {
		t.Fatalf("breaker changed from %+v to %+v", before, after)
	}
	if after.state == stateHalfOpen && after.probing {
		mustRejectBreaker(t, b)
	}
	if after.state == stateOpen {
		mustRejectBreaker(t, b)
	}
}

func checkBreakerSlotFree(t *testing.T, b *breaker, before breakerSnapshot) {
	t.Helper()
	checkBreakerUnchanged(t, b, before)
	if before.state != stateHalfOpen || before.probing {
		t.Fatalf("breaker %+v, want half-open with the slot free", before)
	}
	mustAllowBreaker(t, b)
	mustRejectBreaker(t, b)
}

func TestNewBreakerRejectsBadInput(t *testing.T) {
	tests := []struct {
		name         string
		threshold    int
		openDuration time.Duration
	}{
		{"zero threshold", 0, breakerTestOpen},
		{"negative threshold", -1, breakerTestOpen},
		{"smallest int threshold", math.MinInt, breakerTestOpen},
		{"zero open duration", breakerTestThreshold, 0},
		{"negative open duration", breakerTestThreshold, -time.Nanosecond},
		{"smallest open duration", breakerTestThreshold, math.MinInt64},
		{"both zero", 0, 0},
		{"both negative", -5, -time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := newBreaker(tt.threshold, tt.openDuration, func(from, to breakerState) {})
			if err == nil {
				t.Fatalf("newBreaker(%d, %v) error = nil, want an error", tt.threshold, tt.openDuration)
			}
			if b != nil {
				t.Fatalf("newBreaker(%d, %v) returned a breaker with its error", tt.threshold, tt.openDuration)
			}
		})
	}
}

func TestNewBreakerAcceptsGoodInput(t *testing.T) {
	tests := []struct {
		name         string
		threshold    int
		openDuration time.Duration
	}{
		{"smallest values", 1, time.Nanosecond},
		{"defaults", 5, 30 * time.Second},
		{"largest values", math.MaxInt, math.MaxInt64},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := newBreaker(tt.threshold, tt.openDuration, func(from, to breakerState) {})
			if err != nil {
				t.Fatalf("newBreaker(%d, %v) error: %v", tt.threshold, tt.openDuration, err)
			}
			if b.threshold != tt.threshold || b.openDuration != tt.openDuration {
				t.Fatalf("stored threshold %d and open duration %v, want %d and %v", b.threshold, b.openDuration, tt.threshold, tt.openDuration)
			}
			if b.now == nil {
				t.Fatal("now is nil")
			}
			if d := time.Since(b.now()); d < 0 || d > time.Minute {
				t.Fatalf("now() is %v away from the wall clock", d)
			}
			s := snapshotBreaker(b)
			if s.state != stateClosed || s.failures != 0 || s.probing {
				t.Fatalf("new breaker %+v, want closed with no failures and no probe", s)
			}
			mustAllowBreaker(t, b)
		})
	}
}

func TestBreakerClosedCountsOnlyFailuresInARow(t *testing.T) {
	S, F, I := ResultSuccess, ResultFailure, ResultIgnored
	tests := []struct {
		name         string
		results      []Result
		wantState    breakerState
		wantFailures int
	}{
		{"nothing reported", nil, stateClosed, 0},
		{"one failure", []Result{F}, stateClosed, 1},
		{"threshold minus one failures", []Result{F, F}, stateClosed, 2},
		{"exactly the threshold of failures", []Result{F, F, F}, stateOpen, 0},
		{"success after threshold minus one failures", []Result{F, F, S}, stateClosed, 0},
		{"failures split by a success", []Result{F, F, S, F, F}, stateClosed, 2},
		{"threshold in a row after a success", []Result{F, F, S, F, F, F}, stateOpen, 0},
		{"ignored after threshold minus one failures", []Result{F, F, I}, stateClosed, 2},
		{"ignored neither resets nor counts", []Result{F, F, I, I, I, I, F}, stateOpen, 0},
		{"failures split by ignored still trip", []Result{F, I, F, I, F}, stateOpen, 0},
		{"only ignored", []Result{I, I, I, I, I, I}, stateClosed, 0},
		{"only successes", []Result{S, S, S, S, S, S}, stateClosed, 0},
		{"success then threshold minus one failures", []Result{S, F, F}, stateClosed, 2},
		{"alternating never trips", []Result{F, S, F, S, F, S, F, S}, stateClosed, 0},
		{"two then success then two", []Result{F, F, S, F, F, S, F, F}, stateClosed, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			for _, r := range tt.results {
				b.Report(mustAllowBreaker(t, b), r)
			}
			s := snapshotBreaker(b)
			if s.state != tt.wantState || s.failures != tt.wantFailures {
				t.Fatalf("got state %v with %d failures, want state %v with %d", s.state, s.failures, tt.wantState, tt.wantFailures)
			}
			if tt.wantState == stateOpen {
				mustRejectBreaker(t, b)
			}
		})
	}
}

func TestBreakerThresholdBoundary(t *testing.T) {
	for _, threshold := range []int{1, 2, 5, 17} {
		t.Run("threshold "+strconv.Itoa(threshold), func(t *testing.T) {
			b, _ := newTestBreaker(t, threshold, breakerTestOpen)
			failBreaker(t, b, threshold-1)
			if s := snapshotBreaker(b); s.state != stateClosed || s.failures != threshold-1 {
				t.Fatalf("after threshold minus one failures got %+v, want closed with %d", s, threshold-1)
			}
			mustAllowBreaker(t, b)
			failBreaker(t, b, 1)
			if s := snapshotBreaker(b); s.state != stateOpen {
				t.Fatalf("after exactly the threshold of failures state = %v, want open", s.state)
			}
			mustRejectBreaker(t, b)
		})
	}
}

func TestBreakerThresholdOneResults(t *testing.T) {
	tests := []struct {
		name      string
		result    Result
		wantState breakerState
	}{
		{"success", ResultSuccess, stateClosed},
		{"failure", ResultFailure, stateOpen},
		{"ignored", ResultIgnored, stateClosed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBreaker(t, 1, breakerTestOpen)
			b.Report(mustAllowBreaker(t, b), tt.result)
			if s := snapshotBreaker(b); s.state != tt.wantState || s.failures != 0 {
				t.Fatalf("got %+v, want state %v with no failures", s, tt.wantState)
			}
		})
	}
}

func TestBreakerAllowInClosedChangesNothing(t *testing.T) {
	b, _ := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	failBreaker(t, b, breakerTestThreshold-1)
	before := snapshotBreaker(b)
	tickets := make([]Ticket, 0, 100)
	for range 100 {
		tickets = append(tickets, mustAllowBreaker(t, b))
	}
	checkBreakerUnchanged(t, b, before)
	b.Report(tickets[0], ResultFailure)
	if s := snapshotBreaker(b); s.state != stateOpen {
		t.Fatalf("an admitted ticket's failure did not trip at the threshold, state %v", s.state)
	}
}

func TestBreakerOpenRejectsUntilTheDurationHasPassed(t *testing.T) {
	tests := []struct {
		name   string
		offset time.Duration
		admit  bool
	}{
		{"clock moved back an hour", -time.Hour, false},
		{"clock moved back a nanosecond", -time.Nanosecond, false},
		{"at the trip", 0, false},
		{"one nanosecond after the trip", time.Nanosecond, false},
		{"half the duration", breakerTestOpen / 2, false},
		{"just before the duration", breakerTestOpen - time.Nanosecond, false},
		{"exactly the duration", breakerTestOpen, true},
		{"just after the duration", breakerTestOpen + time.Nanosecond, true},
		{"ten durations later", 10 * breakerTestOpen, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			opened := tripBreaker(t, b, c)
			before := snapshotBreaker(b)
			c.set(opened.Add(tt.offset))
			if !tt.admit {
				for range 10 {
					mustRejectBreaker(t, b)
				}
				checkBreakerUnchanged(t, b, before)
				return
			}
			mustAllowBreaker(t, b)
			s := snapshotBreaker(b)
			if s.state != stateHalfOpen || !s.probing || s.failures != 0 || s.generation != before.generation+1 {
				t.Fatalf("after the open duration got %+v, want half-open with the probe held and generation %d", s, before.generation+1)
			}
		})
	}
}

func TestBreakerOpenRejectsEveryStepOfTheDuration(t *testing.T) {
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	opened := tripBreaker(t, b, c)
	for step := time.Duration(0); step < breakerTestOpen; step += 250 * time.Millisecond {
		c.set(opened.Add(step))
		mustRejectBreaker(t, b)
	}
	c.set(opened.Add(breakerTestOpen - time.Nanosecond))
	mustRejectBreaker(t, b)
	c.set(opened.Add(breakerTestOpen))
	mustAllowBreaker(t, b)
}

func TestBreakerOpenDurationCountsFromTheTrippingFailure(t *testing.T) {
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	tickets := []Ticket{mustAllowBreaker(t, b), mustAllowBreaker(t, b), mustAllowBreaker(t, b)}
	c.advance(time.Second)
	b.Report(tickets[0], ResultFailure)
	c.advance(10 * time.Second)
	b.Report(tickets[1], ResultFailure)
	c.advance(10 * time.Second)
	b.Report(tickets[2], ResultFailure)
	tripped := c.now()
	c.set(tripped.Add(breakerTestOpen - time.Nanosecond))
	mustRejectBreaker(t, b)
	c.set(tripped.Add(breakerTestOpen))
	mustAllowBreaker(t, b)
}

func TestBreakerOpenIgnoresEveryResult(t *testing.T) {
	for _, r := range breakerResults {
		t.Run(r.name, func(t *testing.T) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			opened := tripBreaker(t, b, c)
			before := snapshotBreaker(b)
			c.set(opened.Add(breakerTestOpen - time.Nanosecond))
			for _, tk := range []Ticket{{}, {generation: before.generation}, {generation: before.generation - 1}, {generation: before.generation + 1}} {
				b.Report(tk, r.result)
				checkBreakerUnchanged(t, b, before)
			}
			c.set(opened.Add(breakerTestOpen))
			mustAllowBreaker(t, b)
		})
	}
}

func TestBreakerHalfOpenLetsOneProbeThrough(t *testing.T) {
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	halfOpenBreaker(t, b, c)
	before := snapshotBreaker(b)
	for range 100 {
		mustRejectBreaker(t, b)
	}
	c.advance(10 * breakerTestOpen)
	for range 100 {
		mustRejectBreaker(t, b)
	}
	checkBreakerUnchanged(t, b, before)
}

func TestBreakerProbeResults(t *testing.T) {
	tests := []struct {
		name           string
		result         Result
		wantState      breakerState
		wantProbing    bool
		generationStep uint64
	}{
		{"success closes", ResultSuccess, stateClosed, false, 1},
		{"failure reopens", ResultFailure, stateOpen, false, 1},
		{"ignored frees the slot", ResultIgnored, stateHalfOpen, false, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			before := snapshotBreaker(b)
			b.Report(probe, tt.result)
			s := snapshotBreaker(b)
			if s.state != tt.wantState || s.probing != tt.wantProbing || s.failures != 0 || s.generation != before.generation+tt.generationStep {
				t.Fatalf("got %+v, want state %v, probing %v, no failures, generation %d", s, tt.wantState, tt.wantProbing, before.generation+tt.generationStep)
			}
		})
	}
}

func TestBreakerProbeSuccessStartsAFreshCount(t *testing.T) {
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	b.Report(halfOpenBreaker(t, b, c), ResultSuccess)
	for range 50 {
		mustAllowBreaker(t, b)
	}
	failBreaker(t, b, breakerTestThreshold-1)
	if s := snapshotBreaker(b); s.state != stateClosed {
		t.Fatalf("threshold minus one failures after closing tripped the breaker, state %v", s.state)
	}
	failBreaker(t, b, 1)
	if s := snapshotBreaker(b); s.state != stateOpen {
		t.Fatalf("the threshold of failures after closing did not trip, state %v", s.state)
	}
}

func TestBreakerProbeFailureReopensFromTheReportTime(t *testing.T) {
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	probe := halfOpenBreaker(t, b, c)
	c.advance(5 * time.Second)
	reported := c.now()
	b.Report(probe, ResultFailure)
	if s := snapshotBreaker(b); s.state != stateOpen || !s.openedAt.Equal(reported) {
		t.Fatalf("got %+v, want open since %v", s, reported)
	}
	c.set(reported.Add(breakerTestOpen - time.Nanosecond))
	mustRejectBreaker(t, b)
	c.set(reported.Add(breakerTestOpen))
	mustAllowBreaker(t, b)
}

func TestBreakerIgnoredProbeMakesTheNextRequestTheProbe(t *testing.T) {
	tests := []struct {
		name      string
		result    Result
		wantState breakerState
	}{
		{"next probe succeeds", ResultSuccess, stateClosed},
		{"next probe fails", ResultFailure, stateOpen},
		{"next probe is ignored too", ResultIgnored, stateHalfOpen},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultIgnored)
			next := mustAllowBreaker(t, b)
			if s := snapshotBreaker(b); s.state != stateHalfOpen || !s.probing {
				t.Fatalf("after the next request got %+v, want half-open with the probe held", s)
			}
			for range 10 {
				mustRejectBreaker(t, b)
			}
			b.Report(next, tt.result)
			if s := snapshotBreaker(b); s.state != tt.wantState {
				t.Fatalf("state = %v, want %v", s.state, tt.wantState)
			}
			if tt.wantState == stateHalfOpen {
				mustAllowBreaker(t, b)
				mustRejectBreaker(t, b)
			}
		})
	}
}

func TestBreakerIgnoresTicketsFromBeforeTheLastStateChange(t *testing.T) {
	for _, setup := range breakerStaleSetups() {
		for _, r := range breakerResults {
			t.Run(setup.name+"/"+r.name, func(t *testing.T) {
				b, _, stale := setup.build(t)
				before := snapshotBreaker(b)
				if stale.generation == before.generation {
					t.Fatalf("setup ticket %+v is not stale for %+v", stale, before)
				}
				b.Report(stale, r.result)
				checkBreakerUnchanged(t, b, before)
			})
		}
	}
}

func TestBreakerIgnoresTheZeroTicket(t *testing.T) {
	setups := append([]breakerSetup{
		{"new breaker", func(t *testing.T) (*breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			return b, c, Ticket{}
		}},
		{"closed with threshold minus one failures", func(t *testing.T) (*breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			failBreaker(t, b, breakerTestThreshold-1)
			return b, c, Ticket{}
		}},
		{"threshold one", func(t *testing.T) (*breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, 1, breakerTestOpen)
			return b, c, Ticket{}
		}},
	}, breakerStaleSetups()...)
	for _, setup := range setups {
		for _, r := range breakerResults {
			t.Run(setup.name+"/"+r.name, func(t *testing.T) {
				b, _, _ := setup.build(t)
				before := snapshotBreaker(b)
				for range 5 {
					b.Report(Ticket{}, r.result)
				}
				checkBreakerUnchanged(t, b, before)
			})
		}
	}
}

func TestBreakerRejectedRequestReportsNothing(t *testing.T) {
	for _, r := range breakerResults {
		t.Run(r.name, func(t *testing.T) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			opened := tripBreaker(t, b, c)
			tk, ok := b.Allow()
			if ok {
				t.Fatal("open breaker admitted a request")
			}
			before := snapshotBreaker(b)
			b.Report(tk, r.result)
			checkBreakerUnchanged(t, b, before)

			c.set(opened.Add(breakerTestOpen))
			mustAllowBreaker(t, b)
			tk, ok = b.Allow()
			if ok {
				t.Fatal("half-open breaker admitted a second request")
			}
			before = snapshotBreaker(b)
			b.Report(tk, r.result)
			checkBreakerUnchanged(t, b, before)
		})
	}
}

func TestBreakerTicketReportedTwice(t *testing.T) {
	tests := []struct {
		name  string
		build func(t *testing.T) (*breaker, *breakerClock, Ticket, Result)
		check func(t *testing.T, b *breaker, before breakerSnapshot)
	}{
		{"ignored probe then succeeds before the next request", func(t *testing.T) (*breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultIgnored)
			return b, c, probe, ResultSuccess
		}, checkBreakerSlotFree},
		{"ignored probe then fails before the next request", func(t *testing.T) (*breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultIgnored)
			return b, c, probe, ResultFailure
		}, checkBreakerSlotFree},
		{"ignored probe then is ignored again before the next request", func(t *testing.T) (*breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultIgnored)
			return b, c, probe, ResultIgnored
		}, checkBreakerSlotFree},
		{"probe succeeded then fails", func(t *testing.T) (*breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultSuccess)
			return b, c, probe, ResultFailure
		}, checkBreakerUnchanged},
		{"probe failed then succeeds", func(t *testing.T) (*breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultFailure)
			return b, c, probe, ResultSuccess
		}, checkBreakerUnchanged},
		{"probe failed then is ignored", func(t *testing.T) (*breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultFailure)
			return b, c, probe, ResultIgnored
		}, checkBreakerUnchanged},
		{"closed success twice", func(t *testing.T) (*breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			tk := mustAllowBreaker(t, b)
			b.Report(tk, ResultSuccess)
			return b, c, tk, ResultSuccess
		}, checkBreakerUnchanged},
		{"closed ignored twice", func(t *testing.T) (*breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			failBreaker(t, b, breakerTestThreshold-1)
			tk := mustAllowBreaker(t, b)
			b.Report(tk, ResultIgnored)
			return b, c, tk, ResultIgnored
		}, checkBreakerUnchanged},
		{"tripping failure reported again", func(t *testing.T) (*breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			failBreaker(t, b, breakerTestThreshold-1)
			tk := mustAllowBreaker(t, b)
			c.advance(time.Second)
			b.Report(tk, ResultFailure)
			c.advance(time.Second)
			return b, c, tk, ResultFailure
		}, checkBreakerUnchanged},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _, tk, r := tt.build(t)
			before := snapshotBreaker(b)
			b.Report(tk, r)
			tt.check(t, b, before)
		})
	}
}

func TestBreakerFullCycleTwice(t *testing.T) {
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	for cycle := range 2 {
		probe := halfOpenBreaker(t, b, c)
		b.Report(probe, ResultSuccess)
		if s := snapshotBreaker(b); s.state != stateClosed || s.failures != 0 || s.probing {
			t.Fatalf("cycle %d: got %+v, want closed with nothing held", cycle, s)
		}
	}
	failBreaker(t, b, breakerTestThreshold-1)
	if s := snapshotBreaker(b); s.state != stateClosed {
		t.Fatalf("threshold minus one failures after two cycles tripped the breaker, state %v", s.state)
	}
}

func TestBreakerConcurrentAllowAtTheEndOfTheOpenDuration(t *testing.T) {
	tests := []struct {
		name   string
		offset time.Duration
	}{
		{"exactly the duration", breakerTestOpen},
		{"just after the duration", breakerTestOpen + time.Nanosecond},
		{"long after the duration", 100 * breakerTestOpen},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			opened := tripBreaker(t, b, c)
			c.set(opened.Add(tt.offset))
			const callers = 64
			var admitted atomic.Int64
			var ready, done sync.WaitGroup
			start := make(chan struct{})
			ready.Add(callers)
			done.Add(callers)
			for range callers {
				go func() {
					defer done.Done()
					ready.Done()
					<-start
					if _, ok := b.Allow(); ok {
						admitted.Add(1)
					}
				}()
			}
			ready.Wait()
			close(start)
			done.Wait()
			if n := admitted.Load(); n != 1 {
				t.Fatalf("%d callers admitted, want exactly 1", n)
			}
			if s := snapshotBreaker(b); s.state != stateHalfOpen || !s.probing {
				t.Fatalf("got %+v, want half-open with the probe held", s)
			}
		})
	}
}

func TestBreakerConcurrentAllowAsTheClockCrossesTheDuration(t *testing.T) {
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	opened := tripBreaker(t, b, c)
	c.set(opened.Add(breakerTestOpen - time.Nanosecond))
	const callers = 32
	var admitted, calls atomic.Int64
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	stop := make(chan struct{})
	ready.Add(callers)
	done.Add(callers)
	for range callers {
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			for {
				select {
				case <-stop:
					return
				default:
				}
				if _, ok := b.Allow(); ok {
					admitted.Add(1)
				}
				calls.Add(1)
			}
		}()
	}
	ready.Wait()
	close(start)
	deadline := time.Now().Add(10 * time.Second)
	for calls.Load() < callers*20 && time.Now().Before(deadline) {
	}
	if n := admitted.Load(); n != 0 {
		close(stop)
		done.Wait()
		t.Fatalf("%d callers admitted before the open duration passed", n)
	}
	c.set(opened.Add(breakerTestOpen))
	for admitted.Load() == 0 && time.Now().Before(deadline) {
	}
	after := calls.Load()
	for calls.Load() < after+callers*50 && time.Now().Before(deadline) {
	}
	close(stop)
	done.Wait()
	if n := admitted.Load(); n != 1 {
		t.Fatalf("%d callers admitted, want exactly 1", n)
	}
	if s := snapshotBreaker(b); s.state != stateHalfOpen || !s.probing {
		t.Fatalf("got %+v, want half-open with the probe held", s)
	}
}

func TestBreakerConcurrentProbesNeverOverlap(t *testing.T) {
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	b.Report(halfOpenBreaker(t, b, c), ResultIgnored)
	const callers = 32
	var inFlight, overlaps, probes atomic.Int64
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	ready.Add(callers)
	done.Add(callers)
	for range callers {
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			for range 200 {
				tk, ok := b.Allow()
				if !ok {
					continue
				}
				probes.Add(1)
				if inFlight.Add(1) > 1 {
					overlaps.Add(1)
				}
				inFlight.Add(-1)
				b.Report(tk, ResultIgnored)
			}
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()
	if n := overlaps.Load(); n != 0 {
		t.Fatalf("%d probes overlapped another probe", n)
	}
	if probes.Load() == 0 {
		t.Fatal("no probe was admitted")
	}
	s := snapshotBreaker(b)
	if s.state != stateHalfOpen || s.probing {
		t.Fatalf("got %+v, want half-open with the slot free", s)
	}
	mustAllowBreaker(t, b)
	mustRejectBreaker(t, b)
}

func TestBreakerConcurrentClosedReports(t *testing.T) {
	tests := []struct {
		name           string
		results        []Result
		wantState      breakerState
		generationStep uint64
	}{
		{"failures trip once", []Result{ResultFailure}, stateOpen, 1},
		{"successes and ignored never trip", []Result{ResultSuccess, ResultIgnored}, stateClosed, 0},
		{"only ignored never trips", []Result{ResultIgnored}, stateClosed, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBreaker(t, 50, breakerTestOpen)
			initial := snapshotBreaker(b)
			const callers = 32
			var ready, done sync.WaitGroup
			start := make(chan struct{})
			ready.Add(callers)
			done.Add(callers)
			for g := range callers {
				go func() {
					defer done.Done()
					ready.Done()
					<-start
					for i := range 100 {
						tk, ok := b.Allow()
						if !ok {
							continue
						}
						b.Report(tk, tt.results[(g+i)%len(tt.results)])
					}
				}()
			}
			ready.Wait()
			close(start)
			done.Wait()
			s := snapshotBreaker(b)
			if s.state != tt.wantState || s.generation != initial.generation+tt.generationStep {
				t.Fatalf("got %+v, want state %v at generation %d", s, tt.wantState, initial.generation+tt.generationStep)
			}
			if tt.wantState == stateClosed && s.failures != 0 {
				t.Fatalf("failures = %d, want 0", s.failures)
			}
		})
	}
}

func TestBreakerConcurrentStaleReportsDuringHalfOpen(t *testing.T) {
	for _, r := range breakerResults {
		t.Run(r.name, func(t *testing.T) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			stale := make([]Ticket, 64)
			for i := range stale {
				stale[i] = mustAllowBreaker(t, b)
			}
			halfOpenBreaker(t, b, c)
			before := snapshotBreaker(b)
			var done sync.WaitGroup
			done.Add(len(stale) * 2)
			for _, tk := range stale {
				go func() {
					defer done.Done()
					b.Report(tk, r.result)
				}()
				go func() {
					defer done.Done()
					if _, ok := b.Allow(); ok {
						t.Error("a second request was admitted while the probe was held")
					}
				}()
			}
			done.Wait()
			checkBreakerUnchanged(t, b, before)
		})
	}
}

var breakerNextProbeResults = []struct {
	name      string
	result    Result
	wantState breakerState
}{
	{"success", ResultSuccess, stateClosed},
	{"failure", ResultFailure, stateOpen},
	{"ignored", ResultIgnored, stateHalfOpen},
}

func replayBreakerTickets(t *testing.T, b *breaker, tickets []Ticket) {
	t.Helper()
	before := snapshotBreaker(b)
	for _, tk := range tickets {
		for _, r := range breakerResults {
			b.Report(tk, r.result)
			checkBreakerUnchanged(t, b, before)
		}
	}
}

func TestBreakerRetiredProbeCannotReportForTheNextProbe(t *testing.T) {
	for _, repeat := range breakerResults {
		for _, next := range breakerNextProbeResults {
			t.Run("repeat "+repeat.name+"/next "+next.name, func(t *testing.T) {
				b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
				first := halfOpenBreaker(t, b, c)
				b.Report(first, ResultIgnored)
				second := mustAllowBreaker(t, b)
				held := snapshotBreaker(b)
				if held.state != stateHalfOpen || !held.probing {
					t.Fatalf("after the next request got %+v, want half-open with the probe held", held)
				}
				if second.generation != held.generation || first.generation != held.generation-1 {
					t.Fatalf("first ticket %+v and second %+v at generation %d, want the second current and the first one behind", first, second, held.generation)
				}
				for range 5 {
					b.Report(first, repeat.result)
					checkBreakerUnchanged(t, b, held)
				}
				c.advance(time.Second)
				reported := c.now()
				b.Report(second, next.result)
				s := snapshotBreaker(b)
				if s.state != next.wantState || s.probing || s.failures != 0 || s.generation != held.generation+1 {
					t.Fatalf("after the second probe's report got %+v, want state %v with nothing held at generation %d", s, next.wantState, held.generation+1)
				}
				switch next.wantState {
				case stateOpen:
					if !s.openedAt.Equal(reported) {
						t.Fatalf("openedAt = %v, want the second probe's report at %v", s.openedAt, reported)
					}
					mustRejectBreaker(t, b)
				case stateHalfOpen:
					third := mustAllowBreaker(t, b)
					if third.generation != s.generation {
						t.Fatalf("third ticket %+v, want generation %d", third, s.generation)
					}
					mustRejectBreaker(t, b)
				case stateClosed:
					mustAllowBreaker(t, b)
				}
				replayBreakerTickets(t, b, []Ticket{first, second})
			})
		}
	}
}

func TestBreakerChainOfIgnoredProbesRetiresEveryTicket(t *testing.T) {
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	retired := []Ticket{mustAllowBreaker(t, b), mustAllowBreaker(t, b)}
	earlier := halfOpenBreaker(t, b, c)
	b.Report(earlier, ResultFailure)
	retired = append(retired, earlier)
	c.set(snapshotBreaker(b).openedAt.Add(breakerTestOpen))
	probe := mustAllowBreaker(t, b)
	for step := range 25 {
		before := snapshotBreaker(b)
		if probe.generation != before.generation {
			t.Fatalf("step %d: probe %+v, want the current generation %d", step, probe, before.generation)
		}
		b.Report(probe, ResultIgnored)
		freed := snapshotBreaker(b)
		if freed.state != stateHalfOpen || freed.probing || freed.failures != 0 || freed.generation != before.generation+1 || !freed.openedAt.Equal(before.openedAt) {
			t.Fatalf("step %d: after the ignored probe got %+v, want half-open with the slot free at generation %d", step, freed, before.generation+1)
		}
		retired = append(retired, probe)
		replayBreakerTickets(t, b, retired)
		next := mustAllowBreaker(t, b)
		if next.generation != freed.generation {
			t.Fatalf("step %d: next probe %+v, want generation %d", step, next, freed.generation)
		}
		for _, old := range retired {
			if old.generation >= next.generation {
				t.Fatalf("step %d: retired ticket %+v is not behind the next probe %+v", step, old, next)
			}
		}
		replayBreakerTickets(t, b, retired)
		probe = next
	}
	b.Report(probe, ResultSuccess)
	if s := snapshotBreaker(b); s.state != stateClosed || s.probing || s.failures != 0 {
		t.Fatalf("after the last probe succeeded got %+v, want closed with nothing held", s)
	}
	for range 3 * breakerTestThreshold {
		for _, old := range retired {
			b.Report(old, ResultFailure)
		}
	}
	if s := snapshotBreaker(b); s.state != stateClosed || s.failures != 0 {
		t.Fatalf("retired tickets' failures counted in closed, got %+v", s)
	}
	failBreaker(t, b, breakerTestThreshold)
	if s := snapshotBreaker(b); s.state != stateOpen {
		t.Fatalf("fresh failures did not trip after the chain, state %v", s.state)
	}
}

func TestBreakerIgnoredProbeNeedsNoFreshOpenDuration(t *testing.T) {
	tests := []struct {
		name   string
		offset time.Duration
	}{
		{"clock moved back an hour", -time.Hour},
		{"clock moved back past the trip", -2 * breakerTestOpen},
		{"clock unchanged", 0},
		{"one nanosecond later", time.Nanosecond},
		{"ten durations later", 10 * breakerTestOpen},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			b.Report(halfOpenBreaker(t, b, c), ResultIgnored)
			freed := snapshotBreaker(b)
			c.advance(tt.offset)
			next := mustAllowBreaker(t, b)
			s := snapshotBreaker(b)
			if s.state != stateHalfOpen || !s.probing || s.generation != freed.generation || next.generation != freed.generation || !s.openedAt.Equal(freed.openedAt) {
				t.Fatalf("got %+v with ticket %+v, want half-open with the probe held at generation %d", s, next, freed.generation)
			}
			mustRejectBreaker(t, b)
		})
	}
}

func TestBreakerRoundAfterAnIgnoredProbe(t *testing.T) {
	t.Run("next probe fails and the round after it", func(t *testing.T) {
		b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
		first := halfOpenBreaker(t, b, c)
		b.Report(first, ResultIgnored)
		c.advance(3 * time.Second)
		second := mustAllowBreaker(t, b)
		c.advance(4 * time.Second)
		reported := c.now()
		b.Report(second, ResultFailure)
		replayBreakerTickets(t, b, []Ticket{first, second})
		c.set(reported.Add(breakerTestOpen - time.Nanosecond))
		mustRejectBreaker(t, b)
		replayBreakerTickets(t, b, []Ticket{first, second})
		c.set(reported.Add(breakerTestOpen))
		third := mustAllowBreaker(t, b)
		if third.generation <= second.generation {
			t.Fatalf("third probe %+v is not ahead of the second %+v", third, second)
		}
		replayBreakerTickets(t, b, []Ticket{first, second})
		b.Report(third, ResultIgnored)
		fourth := mustAllowBreaker(t, b)
		replayBreakerTickets(t, b, []Ticket{first, second, third})
		b.Report(fourth, ResultSuccess)
		if s := snapshotBreaker(b); s.state != stateClosed {
			t.Fatalf("fourth probe's success left state %v, want closed", s.state)
		}
	})
	t.Run("next probe succeeds and closed counts afresh", func(t *testing.T) {
		b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
		closedTicket := mustAllowBreaker(t, b)
		first := halfOpenBreaker(t, b, c)
		b.Report(first, ResultIgnored)
		second := mustAllowBreaker(t, b)
		b.Report(second, ResultSuccess)
		for range 2 * breakerTestThreshold {
			b.Report(first, ResultFailure)
			b.Report(second, ResultFailure)
			b.Report(closedTicket, ResultFailure)
		}
		if s := snapshotBreaker(b); s.state != stateClosed || s.failures != 0 {
			t.Fatalf("old tickets' failures counted after closing, got %+v", s)
		}
		failBreaker(t, b, breakerTestThreshold-1)
		if s := snapshotBreaker(b); s.state != stateClosed || s.failures != breakerTestThreshold-1 {
			t.Fatalf("got %+v, want closed with %d failures", s, breakerTestThreshold-1)
		}
		failBreaker(t, b, 1)
		if s := snapshotBreaker(b); s.state != stateOpen {
			t.Fatalf("the threshold of fresh failures left state %v, want open", s.state)
		}
	})
}

func TestBreakerHalfOpenWithTheSlotFreeIgnoresAForgedCurrentTicket(t *testing.T) {
	for _, ignoredInARow := range []int{1, 2, 7} {
		for _, r := range breakerResults {
			t.Run(strconv.Itoa(ignoredInARow)+" ignored/"+r.name, func(t *testing.T) {
				b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
				probe := halfOpenBreaker(t, b, c)
				for i := range ignoredInARow {
					if i > 0 {
						probe = mustAllowBreaker(t, b)
					}
					b.Report(probe, ResultIgnored)
				}
				before := snapshotBreaker(b)
				for range 5 {
					b.Report(Ticket{generation: before.generation}, r.result)
				}
				checkBreakerSlotFree(t, b, before)
			})
		}
	}
}

func TestBreakerConcurrentRetiredReportsNeverFreeTheNextProbe(t *testing.T) {
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	pool := []Ticket{mustAllowBreaker(t, b)}
	first := halfOpenBreaker(t, b, c)
	b.Report(first, ResultIgnored)
	pool = append(pool, first)
	before := snapshotBreaker(b)
	var poolMu sync.Mutex
	pick := func(n int) Ticket {
		poolMu.Lock()
		defer poolMu.Unlock()
		return pool[n%len(pool)]
	}
	retire := func(tk Ticket) {
		poolMu.Lock()
		defer poolMu.Unlock()
		pool = append(pool, tk)
	}
	const callers = 32
	var inFlight, overlaps, extraAdmits, probes atomic.Int64
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	ready.Add(callers)
	done.Add(callers)
	for g := range callers {
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			for i := range 200 {
				tk, ok := b.Allow()
				if !ok {
					b.Report(pick(g*31+i), breakerResults[(g+i)%len(breakerResults)].result)
					continue
				}
				probes.Add(1)
				if inFlight.Add(1) > 1 {
					overlaps.Add(1)
				}
				b.Report(pick(g*17+i), breakerResults[(g+2*i)%len(breakerResults)].result)
				if _, ok := b.Allow(); ok {
					extraAdmits.Add(1)
				}
				inFlight.Add(-1)
				b.Report(tk, ResultIgnored)
				retire(tk)
			}
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()
	if n := overlaps.Load(); n != 0 {
		t.Fatalf("%d probes overlapped another probe", n)
	}
	if n := extraAdmits.Load(); n != 0 {
		t.Fatalf("%d requests admitted while a probe was held", n)
	}
	n := probes.Load()
	if n == 0 {
		t.Fatal("no probe was admitted")
	}
	s := snapshotBreaker(b)
	if s.state != stateHalfOpen || s.probing || s.failures != 0 || s.generation != before.generation+uint64(n) {
		t.Fatalf("after %d ignored probes got %+v, want half-open with the slot free at generation %d", n, s, before.generation+uint64(n))
	}
	mustAllowBreaker(t, b)
	mustRejectBreaker(t, b)
}

var breakerUnknownResults = []struct {
	name   string
	result Result
}{
	{"0", Result(0)},
	{"4", Result(4)},
	{"99", Result(99)},
	{"-1", Result(-1)},
	{"-2", Result(-2)},
	{"1<<40", Result(1 << 40)},
	{"max int", Result(math.MaxInt)},
	{"min int", Result(math.MinInt)},
}

func replayBreakerTicketsWithEveryResult(t *testing.T, b *breaker, tickets []Ticket) {
	t.Helper()
	replayBreakerTickets(t, b, tickets)
	before := snapshotBreaker(b)
	for _, tk := range tickets {
		for _, r := range breakerUnknownResults {
			b.Report(tk, r.result)
			checkBreakerUnchanged(t, b, before)
		}
	}
}

func TestBreakerUnknownProbeResultFreesTheSlot(t *testing.T) {
	nextResults := append([]struct {
		name      string
		result    Result
		wantState breakerState
	}{}, breakerNextProbeResults...)
	nextResults = append(nextResults, struct {
		name      string
		result    Result
		wantState breakerState
	}{"unknown 99", Result(99), stateHalfOpen})
	for _, u := range breakerUnknownResults {
		for _, next := range nextResults {
			t.Run(u.name+"/next "+next.name, func(t *testing.T) {
				b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
				closedTicket := mustAllowBreaker(t, b)
				probe := halfOpenBreaker(t, b, c)
				before := snapshotBreaker(b)
				c.advance(2 * time.Second)
				b.Report(probe, u.result)
				freed := snapshotBreaker(b)
				if freed.state != stateHalfOpen || freed.probing || freed.failures != 0 || freed.generation != before.generation+1 || !freed.openedAt.Equal(before.openedAt) {
					t.Fatalf("after reporting %d on the probe got %+v, want half-open with the slot free at generation %d and openedAt %v", u.result, freed, before.generation+1, before.openedAt)
				}
				replayBreakerTicketsWithEveryResult(t, b, []Ticket{closedTicket, probe})
				second := mustAllowBreaker(t, b)
				if second.generation != freed.generation {
					t.Fatalf("next probe %+v, want generation %d", second, freed.generation)
				}
				for range 10 {
					mustRejectBreaker(t, b)
				}
				held := snapshotBreaker(b)
				if held.state != stateHalfOpen || !held.probing || held.generation != freed.generation {
					t.Fatalf("after the next request got %+v, want half-open with the probe held at generation %d", held, freed.generation)
				}
				replayBreakerTicketsWithEveryResult(t, b, []Ticket{closedTicket, probe})
				c.advance(time.Second)
				reported := c.now()
				b.Report(second, next.result)
				s := snapshotBreaker(b)
				if s.state != next.wantState || s.probing || s.failures != 0 || s.generation != held.generation+1 {
					t.Fatalf("after the second probe's report got %+v, want state %v with nothing held at generation %d", s, next.wantState, held.generation+1)
				}
				switch next.wantState {
				case stateOpen:
					if !s.openedAt.Equal(reported) {
						t.Fatalf("openedAt = %v, want %v", s.openedAt, reported)
					}
					mustRejectBreaker(t, b)
				case stateHalfOpen:
					if !s.openedAt.Equal(before.openedAt) {
						t.Fatalf("openedAt = %v, want it unchanged at %v", s.openedAt, before.openedAt)
					}
					third := mustAllowBreaker(t, b)
					if third.generation != s.generation {
						t.Fatalf("third ticket %+v, want generation %d", third, s.generation)
					}
					mustRejectBreaker(t, b)
				case stateClosed:
					mustAllowBreaker(t, b)
				}
				replayBreakerTicketsWithEveryResult(t, b, []Ticket{closedTicket, probe, second})
			})
		}
	}
}

func TestBreakerChainOfUnknownProbeResults(t *testing.T) {
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	probe := halfOpenBreaker(t, b, c)
	opened := snapshotBreaker(b).openedAt
	var retired []Ticket
	for step := range 3 * len(breakerUnknownResults) {
		before := snapshotBreaker(b)
		r := breakerUnknownResults[step%len(breakerUnknownResults)].result
		if step%3 == 2 {
			r = ResultIgnored
		}
		c.advance(time.Duration(step) * time.Second)
		b.Report(probe, r)
		freed := snapshotBreaker(b)
		if freed.state != stateHalfOpen || freed.probing || freed.failures != 0 || freed.generation != before.generation+1 || !freed.openedAt.Equal(opened) {
			t.Fatalf("step %d: after reporting %d got %+v, want half-open with the slot free at generation %d", step, r, freed, before.generation+1)
		}
		retired = append(retired, probe)
		probe = mustAllowBreaker(t, b)
		mustRejectBreaker(t, b)
		replayBreakerTicketsWithEveryResult(t, b, retired)
	}
	b.Report(probe, ResultSuccess)
	if s := snapshotBreaker(b); s.state != stateClosed || s.failures != 0 || s.probing {
		t.Fatalf("after the last probe succeeded got %+v, want closed with nothing held", s)
	}
}

func TestBreakerClosedUnknownResultsLeaveTheCountAlone(t *testing.T) {
	for _, u := range breakerUnknownResults {
		for k := range breakerTestThreshold {
			t.Run(u.name+"/after "+strconv.Itoa(k)+" failures", func(t *testing.T) {
				b, _ := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
				failBreaker(t, b, k)
				before := snapshotBreaker(b)
				if before.state != stateClosed || before.failures != k {
					t.Fatalf("setup got %+v, want closed with %d failures", before, k)
				}
				held := mustAllowBreaker(t, b)
				for range 100 {
					b.Report(mustAllowBreaker(t, b), u.result)
					checkBreakerUnchanged(t, b, before)
				}
				for range 5 {
					b.Report(held, u.result)
					b.Report(Ticket{generation: before.generation}, u.result)
				}
				checkBreakerUnchanged(t, b, before)
				failBreaker(t, b, breakerTestThreshold-k-1)
				if s := snapshotBreaker(b); s.state != stateClosed || s.failures != breakerTestThreshold-1 {
					t.Fatalf("got %+v, want closed with %d failures", s, breakerTestThreshold-1)
				}
				b.Report(mustAllowBreaker(t, b), u.result)
				failBreaker(t, b, 1)
				if s := snapshotBreaker(b); s.state != stateOpen || s.generation != before.generation+1 {
					t.Fatalf("the threshold of failures around unknown results got %+v, want open at generation %d", s, before.generation+1)
				}
				mustRejectBreaker(t, b)
			})
		}
	}
}

func TestBreakerThresholdOneUnknownResultsNeverTrip(t *testing.T) {
	for _, u := range breakerUnknownResults {
		t.Run(u.name, func(t *testing.T) {
			b, _ := newTestBreaker(t, 1, breakerTestOpen)
			before := snapshotBreaker(b)
			for range 50 {
				b.Report(mustAllowBreaker(t, b), u.result)
			}
			checkBreakerUnchanged(t, b, before)
			failBreaker(t, b, 1)
			if s := snapshotBreaker(b); s.state != stateOpen {
				t.Fatalf("one failure after unknown results left state %v, want open", s.state)
			}
		})
	}
}

func TestBreakerClosedSequencesTreatUnknownAsIgnored(t *testing.T) {
	S, F, I := ResultSuccess, ResultFailure, ResultIgnored
	sequences := [][]Result{
		{I},
		{F, I},
		{F, F, I},
		{F, F, I, F},
		{F, I, F, I, F},
		{F, F, I, S, F, F},
		{I, I, I, I, I, I, I},
		{S, I, F, I, S, I, F, F, I, F},
		{F, F, I, I, S, I, F, I, F, I, I, F},
	}
	for _, u := range breakerUnknownResults {
		for i, seq := range sequences {
			t.Run(u.name+"/sequence "+strconv.Itoa(i), func(t *testing.T) {
				ignored, _ := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
				unknown, _ := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
				for step, r := range seq {
					ti, oki := ignored.Allow()
					tu, oku := unknown.Allow()
					if oki != oku || ti != tu {
						t.Fatalf("step %d: Allow gave %+v %v with ignored and %+v %v with unknown", step, ti, oki, tu, oku)
					}
					if !oki {
						break
					}
					ru := r
					if r == ResultIgnored {
						ru = u.result
					}
					ignored.Report(ti, r)
					unknown.Report(tu, ru)
					if si, su := snapshotBreaker(ignored), snapshotBreaker(unknown); si != su {
						t.Fatalf("step %d: ignored breaker %+v, unknown breaker %+v", step, si, su)
					}
				}
			})
		}
	}
}

func TestBreakerOpenIgnoresUnknownResults(t *testing.T) {
	for _, u := range breakerUnknownResults {
		t.Run(u.name, func(t *testing.T) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			closedTicket := mustAllowBreaker(t, b)
			opened := tripBreaker(t, b, c)
			before := snapshotBreaker(b)
			forged := []Ticket{{}, closedTicket, {generation: before.generation}, {generation: before.generation - 1}, {generation: before.generation + 1}}
			for _, offset := range []time.Duration{0, breakerTestOpen - time.Nanosecond, breakerTestOpen, 10 * breakerTestOpen, breakerTestOpen} {
				c.set(opened.Add(offset))
				for _, tk := range forged {
					b.Report(tk, u.result)
					if s := snapshotBreaker(b); s != before {
						t.Fatalf("at %v after the trip reporting %d with %+v changed %+v to %+v", offset, u.result, tk, before, s)
					}
				}
				if offset < breakerTestOpen {
					mustRejectBreaker(t, b)
				}
			}
			probe := mustAllowBreaker(t, b)
			s := snapshotBreaker(b)
			if s.state != stateHalfOpen || !s.probing || s.generation != before.generation+1 || probe.generation != s.generation || !s.openedAt.Equal(opened) {
				t.Fatalf("first Allow after the duration got %+v with ticket %+v, want half-open with the probe held at generation %d", s, probe, before.generation+1)
			}
			mustRejectBreaker(t, b)
		})
	}
}

func TestBreakerStaleTicketsIgnoreUnknownResults(t *testing.T) {
	for _, setup := range breakerStaleSetups() {
		for _, u := range breakerUnknownResults {
			t.Run(setup.name+"/"+u.name, func(t *testing.T) {
				b, _, stale := setup.build(t)
				before := snapshotBreaker(b)
				if stale.generation == before.generation {
					t.Fatalf("setup ticket %+v is not stale for %+v", stale, before)
				}
				for range 5 {
					b.Report(stale, u.result)
					b.Report(Ticket{}, u.result)
				}
				checkBreakerUnchanged(t, b, before)
			})
		}
	}
}

func TestBreakerRejectedRequestReportsNothingForUnknownResults(t *testing.T) {
	for _, u := range breakerUnknownResults {
		t.Run(u.name, func(t *testing.T) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			opened := tripBreaker(t, b, c)
			tk, ok := b.Allow()
			if ok {
				t.Fatal("open breaker admitted a request")
			}
			before := snapshotBreaker(b)
			b.Report(tk, u.result)
			checkBreakerUnchanged(t, b, before)
			c.set(opened.Add(breakerTestOpen))
			mustAllowBreaker(t, b)
			tk, ok = b.Allow()
			if ok {
				t.Fatal("half-open breaker admitted a second request")
			}
			before = snapshotBreaker(b)
			b.Report(tk, u.result)
			checkBreakerUnchanged(t, b, before)
		})
	}
}

func TestBreakerHalfOpenWithTheSlotFreeIgnoresUnknownOnAForgedTicket(t *testing.T) {
	for _, u := range breakerUnknownResults {
		t.Run(u.name, func(t *testing.T) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			b.Report(halfOpenBreaker(t, b, c), u.result)
			before := snapshotBreaker(b)
			for range 5 {
				b.Report(Ticket{generation: before.generation}, u.result)
				b.Report(Ticket{generation: before.generation}, ResultFailure)
				b.Report(Ticket{generation: before.generation}, ResultSuccess)
			}
			checkBreakerSlotFree(t, b, before)
		})
	}
}

func TestBreakerUnknownResultsBehaveLikeIgnored(t *testing.T) {
	offsets := []time.Duration{0, time.Nanosecond, time.Second, breakerTestOpen - time.Nanosecond, breakerTestOpen, breakerTestOpen + time.Nanosecond, -time.Nanosecond, -breakerTestOpen}
	for seed := uint64(1); seed <= 12; seed++ {
		t.Run("seed "+strconv.FormatUint(seed, 10), func(t *testing.T) {
			rng := rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15))
			threshold := 1 + rng.IntN(3)
			ignored, c := newTestBreaker(t, threshold, breakerTestOpen)
			unknown, _ := newTestBreaker(t, threshold, breakerTestOpen)
			unknown.now = c.now
			recIgnored, recUnknown := watchBreaker(ignored), watchBreaker(unknown)
			var tickets []Ticket
			var onProbe, inClosed, inOpen, frees int
			edges := map[breakerChange]int{}
			for step := range 1500 {
				prev := snapshotBreaker(ignored)
				switch op := rng.IntN(10); {
				case op < 3:
					ti, oki := ignored.Allow()
					tu, oku := unknown.Allow()
					if oki != oku || ti != tu {
						t.Fatalf("seed %d step %d: Allow gave %+v %v with ignored and %+v %v with unknown", seed, step, ti, oki, tu, oku)
					}
					if oki {
						tickets = append(tickets, ti)
					}
				case op < 8:
					cur := snapshotBreaker(ignored)
					var tk Ticket
					switch pick := rng.IntN(10); {
					case pick < 5 && len(tickets) > 0:
						tk = tickets[len(tickets)-1]
					case pick < 7 && len(tickets) > 0:
						tk = tickets[rng.IntN(len(tickets))]
					case pick < 8:
						tk = Ticket{}
					case pick < 9:
						tk = Ticket{generation: cur.generation}
					default:
						tk = Ticket{generation: cur.generation + uint64(rng.IntN(3)) - 1}
					}
					ri := []Result{ResultSuccess, ResultFailure, ResultIgnored, ResultIgnored, ResultIgnored}[rng.IntN(5)]
					ru := ri
					if ri == ResultIgnored && rng.IntN(4) > 0 {
						ru = breakerUnknownResults[rng.IntN(len(breakerUnknownResults))].result
						if tk.generation == cur.generation {
							switch {
							case cur.state == stateHalfOpen && cur.probing:
								onProbe++
							case cur.state == stateClosed:
								inClosed++
							case cur.state == stateOpen:
								inOpen++
							}
						}
					}
					ignored.Report(tk, ri)
					unknown.Report(tk, ru)
				case op < 9:
					c.advance(offsets[rng.IntN(len(offsets))])
				default:
					if s := snapshotBreaker(ignored); s.state == stateOpen {
						c.set(s.openedAt.Add(breakerTestOpen - time.Duration(rng.IntN(2))))
					} else {
						c.advance(time.Duration(rng.Int64N(int64(2 * breakerTestOpen))))
					}
				}
				si, su := snapshotBreaker(ignored), snapshotBreaker(unknown)
				if si != su {
					t.Fatalf("seed %d step %d: ignored breaker %+v, unknown breaker %+v", seed, step, si, su)
				}
				var want []breakerChange
				if prev.state != si.state {
					want = []breakerChange{{prev.state, si.state}}
					edges[want[0]]++
				} else if si.state == stateHalfOpen && si.generation == prev.generation+1 {
					frees++
				}
				for name, rec := range map[string]*breakerChangeRecorder{"ignored": recIgnored, "unknown": recUnknown} {
					got := rec.take()
					if len(got) != len(want) || (len(want) == 1 && got[0] != want[0]) {
						t.Fatalf("seed %d step %d: %s breaker went from %+v to %+v with onChange calls %v, want %v", seed, step, name, prev, si, got, want)
					}
				}
			}
			if onProbe == 0 || inClosed == 0 || inOpen == 0 {
				t.Fatalf("seed %d covered %d unknown probe reports, %d in closed and %d in open, want some of each", seed, onProbe, inClosed, inOpen)
			}
			if frees == 0 {
				t.Fatalf("seed %d freed the probe slot 0 times, want some", seed)
			}
			for _, e := range breakerEdges {
				if edges[e] == 0 {
					t.Fatalf("seed %d never changed %v->%v, changes %v", seed, e.from, e.to, edges)
				}
			}
		})
	}
}

func TestBreakerConcurrentUnknownProbeResults(t *testing.T) {
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	stale := []Ticket{mustAllowBreaker(t, b)}
	first := halfOpenBreaker(t, b, c)
	b.Report(first, Result(99))
	stale = append(stale, first)
	before := snapshotBreaker(b)
	const callers = 32
	var inFlight, overlaps, extraAdmits, probes atomic.Int64
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	ready.Add(callers)
	done.Add(callers)
	for g := range callers {
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			for i := range 200 {
				u := breakerUnknownResults[(g+i)%len(breakerUnknownResults)].result
				tk, ok := b.Allow()
				if !ok {
					b.Report(stale[(g+i)%len(stale)], u)
					continue
				}
				probes.Add(1)
				if inFlight.Add(1) > 1 {
					overlaps.Add(1)
				}
				b.Report(stale[(g*7+i)%len(stale)], u)
				if _, ok := b.Allow(); ok {
					extraAdmits.Add(1)
				}
				inFlight.Add(-1)
				if (g+i)%3 == 0 {
					b.Report(tk, ResultIgnored)
				} else {
					b.Report(tk, u)
				}
				b.Report(tk, u)
				b.Report(tk, ResultIgnored)
			}
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()
	if n := overlaps.Load(); n != 0 {
		t.Fatalf("%d probes overlapped another probe", n)
	}
	if n := extraAdmits.Load(); n != 0 {
		t.Fatalf("%d requests admitted while a probe was held", n)
	}
	n := probes.Load()
	if n == 0 {
		t.Fatal("no probe was admitted")
	}
	s := snapshotBreaker(b)
	if s.state != stateHalfOpen || s.probing || s.failures != 0 || s.generation != before.generation+uint64(n) || !s.openedAt.Equal(before.openedAt) {
		t.Fatalf("after %d probes reporting unknown or ignored got %+v, want half-open with the slot free at generation %d", n, s, before.generation+uint64(n))
	}
	mustAllowBreaker(t, b)
	mustRejectBreaker(t, b)
}

func TestBreakerConcurrentClosedUnknownReports(t *testing.T) {
	tests := []struct {
		name           string
		results        []Result
		wantState      breakerState
		generationStep uint64
	}{
		{"only unknown never trips", []Result{Result(0), Result(-1), Result(math.MaxInt), Result(math.MinInt)}, stateClosed, 0},
		{"successes and unknown never trip", []Result{ResultSuccess, Result(99), Result(-1)}, stateClosed, 0},
		{"failures and unknown trip once", []Result{ResultFailure, Result(99), Result(-2)}, stateOpen, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBreaker(t, 50, breakerTestOpen)
			initial := snapshotBreaker(b)
			const callers = 32
			var ready, done sync.WaitGroup
			start := make(chan struct{})
			ready.Add(callers)
			done.Add(callers)
			for g := range callers {
				go func() {
					defer done.Done()
					ready.Done()
					<-start
					for i := range 100 {
						tk, ok := b.Allow()
						if !ok {
							continue
						}
						b.Report(tk, tt.results[(g+i)%len(tt.results)])
					}
				}()
			}
			ready.Wait()
			close(start)
			done.Wait()
			s := snapshotBreaker(b)
			if s.state != tt.wantState || s.generation != initial.generation+tt.generationStep {
				t.Fatalf("got %+v, want state %v at generation %d", s, tt.wantState, initial.generation+tt.generationStep)
			}
			if tt.wantState == stateClosed && s.failures != 0 {
				t.Fatalf("failures = %d, want 0", s.failures)
			}
		})
	}
}

func TestBreakerResultConstantsLeaveZeroUnset(t *testing.T) {
	var unset Result
	named := []struct {
		name   string
		result Result
		want   int
	}{
		{"success", ResultSuccess, 1},
		{"failure", ResultFailure, 2},
		{"ignored", ResultIgnored, 3},
	}
	for i, n := range named {
		if int(n.result) != n.want {
			t.Errorf("%s = %d, want %d", n.name, int(n.result), n.want)
		}
		if n.result == unset {
			t.Errorf("%s equals the zero Result", n.name)
		}
		for _, m := range named[i+1:] {
			if n.result == m.result {
				t.Errorf("%s and %s are both %d", n.name, m.name, int(n.result))
			}
		}
	}
}

type breakerOutcome struct {
	result Result
}

func TestBreakerUnsetResultFieldInClosedLeavesTheCount(t *testing.T) {
	for k := range breakerTestThreshold {
		t.Run("after "+strconv.Itoa(k)+" failures", func(t *testing.T) {
			b, _ := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			failBreaker(t, b, k)
			before := snapshotBreaker(b)
			if before.state != stateClosed || before.failures != k {
				t.Fatalf("setup got %+v, want closed with %d failures", before, k)
			}
			for _, o := range make([]breakerOutcome, 30) {
				b.Report(mustAllowBreaker(t, b), o.result)
				checkBreakerUnchanged(t, b, before)
			}
			var unset Result
			for range 30 {
				b.Report(mustAllowBreaker(t, b), unset)
				checkBreakerUnchanged(t, b, before)
			}
			b.Report(mustAllowBreaker(t, b), new(breakerOutcome).result)
			checkBreakerUnchanged(t, b, before)
			failBreaker(t, b, breakerTestThreshold-k-1)
			if s := snapshotBreaker(b); s.state != stateClosed || s.failures != breakerTestThreshold-1 {
				t.Fatalf("got %+v, want closed with %d failures", s, breakerTestThreshold-1)
			}
			failBreaker(t, b, 1)
			if s := snapshotBreaker(b); s.state != stateOpen || s.generation != before.generation+1 {
				t.Fatalf("the threshold of failures around unset results got %+v, want open at generation %d", s, before.generation+1)
			}
			mustRejectBreaker(t, b)
		})
	}
}

func TestBreakerUnsetResultInOpenChangesNothing(t *testing.T) {
	var unset Result
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	closedTicket := mustAllowBreaker(t, b)
	opened := tripBreaker(t, b, c)
	before := snapshotBreaker(b)
	for _, offset := range []time.Duration{0, time.Nanosecond, breakerTestOpen / 2, breakerTestOpen - time.Nanosecond, breakerTestOpen, 3 * breakerTestOpen} {
		c.set(opened.Add(offset))
		for _, tk := range []Ticket{{}, closedTicket, {generation: before.generation}} {
			b.Report(tk, unset)
			if s := snapshotBreaker(b); s != before {
				t.Fatalf("at %v after the trip reporting the zero Result with %+v changed %+v to %+v", offset, tk, before, s)
			}
		}
		if offset < breakerTestOpen {
			mustRejectBreaker(t, b)
		}
	}
	probe := mustAllowBreaker(t, b)
	held := snapshotBreaker(b)
	if held.state != stateHalfOpen || !held.probing || held.generation != before.generation+1 || probe.generation != held.generation {
		t.Fatalf("first Allow after the duration got %+v with ticket %+v, want half-open with the probe held at generation %d", held, probe, before.generation+1)
	}
	b.Report(probe, unset)
	s := snapshotBreaker(b)
	if s.state != stateHalfOpen || s.probing || s.failures != 0 || s.generation != held.generation+1 || !s.openedAt.Equal(opened) {
		t.Fatalf("after the zero Result on the probe got %+v, want half-open with the slot free at generation %d", s, held.generation+1)
	}
	mustAllowBreaker(t, b)
	mustRejectBreaker(t, b)
}

func TestBreakerUnsetProbeResultFreesTheSlotAndNeverCloses(t *testing.T) {
	var unset Result
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	retired := []Ticket{mustAllowBreaker(t, b)}
	probe := halfOpenBreaker(t, b, c)
	opened := snapshotBreaker(b).openedAt
	for i := range 10 {
		before := snapshotBreaker(b)
		c.advance(time.Second)
		b.Report(probe, unset)
		freed := snapshotBreaker(b)
		if freed.state != stateHalfOpen || freed.probing || freed.failures != 0 || freed.generation != before.generation+1 || !freed.openedAt.Equal(opened) {
			t.Fatalf("probe %d: after the zero Result got %+v, want half-open with the slot free at generation %d", i, freed, before.generation+1)
		}
		retired = append(retired, probe)
		for _, tk := range retired {
			b.Report(tk, unset)
			b.Report(tk, ResultSuccess)
			b.Report(tk, ResultFailure)
		}
		checkBreakerUnchanged(t, b, freed)
		probe = mustAllowBreaker(t, b)
		if probe.generation != freed.generation {
			t.Fatalf("probe %d: next probe %+v, want generation %d", i, probe, freed.generation)
		}
		mustRejectBreaker(t, b)
	}
	c.advance(time.Second)
	reported := c.now()
	b.Report(probe, ResultFailure)
	if s := snapshotBreaker(b); s.state != stateOpen || !s.openedAt.Equal(reported) {
		t.Fatalf("after the last probe failed got %+v, want open at %v", s, reported)
	}
	mustRejectBreaker(t, b)
}

func TestBreakerUnsetResultTracksIgnoredNotSuccess(t *testing.T) {
	var unset Result
	script := "FFMMFWMMFWSFFMMFMFWM"
	run := func(maybe Result) []breakerSnapshot {
		b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
		trace := make([]breakerSnapshot, 0, len(script))
		for _, op := range script {
			switch op {
			case 'W':
				c.advance(breakerTestOpen)
			default:
				r := map[rune]Result{'S': ResultSuccess, 'F': ResultFailure, 'M': maybe}[op]
				if tk, ok := b.Allow(); ok {
					b.Report(tk, r)
				}
			}
			trace = append(trace, snapshotBreaker(b))
		}
		return trace
	}
	ignored, zero, success := run(ResultIgnored), run(unset), run(ResultSuccess)
	for i := range script {
		if ignored[i] != zero[i] {
			t.Fatalf("step %d (%c): ignored breaker %+v, zero-Result breaker %+v", i, script[i], ignored[i], zero[i])
		}
	}
	if ignored[3].failures != 2 || success[3].failures != 0 {
		t.Fatalf("after FFMM ignored has %d failures and success %d, want 2 and 0", ignored[3].failures, success[3].failures)
	}
	if ignored[4].state != stateOpen || success[4].state != stateClosed {
		t.Fatalf("after FFMMF ignored is %v and success %v, want open and closed", ignored[4].state, success[4].state)
	}
	if ignored[6].state != stateHalfOpen || ignored[6].probing {
		t.Fatalf("after the first probe reported M ignored is %+v, want half-open with the slot free", ignored[6])
	}
}

func breakerForgetfulClassify(err error, status int) Result {
	var r Result
	switch {
	case err != nil:
		r = ResultFailure
	case status >= 200 && status < 300:
		r = ResultSuccess
	case status >= 400 && status < 500:
		r = ResultIgnored
	case status == 500, status == 502, status == 504:
		r = ResultFailure
	}
	return r
}

func TestBreakerForgottenBranchStillTripsAndNeverCloses(t *testing.T) {
	var unset Result
	if got := breakerForgetfulClassify(nil, 503); got != unset {
		t.Fatalf("classify 503 = %d, want the zero Result", got)
	}
	refused := errors.New("connection refused")
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	call := func(err error, status int) bool {
		tk, ok := b.Allow()
		if ok {
			b.Report(tk, breakerForgetfulClassify(err, status))
		}
		return ok
	}
	closedSteps := []struct {
		err          error
		status       int
		wantState    breakerState
		wantFailures int
	}{
		{nil, 500, stateClosed, 1},
		{nil, 503, stateClosed, 1},
		{nil, 503, stateClosed, 1},
		{nil, 404, stateClosed, 1},
		{refused, 0, stateClosed, 2},
		{nil, 503, stateClosed, 2},
		{nil, 503, stateClosed, 2},
		{nil, 503, stateClosed, 2},
		{nil, 502, stateOpen, 0},
	}
	for i, step := range closedSteps {
		if !call(step.err, step.status) {
			t.Fatalf("step %d: closed breaker rejected the request", i)
		}
		if s := snapshotBreaker(b); s.state != step.wantState || s.failures != step.wantFailures {
			t.Fatalf("step %d (status %d, err %v): got %+v, want state %v with %d failures", i, step.status, step.err, s, step.wantState, step.wantFailures)
		}
	}
	opened := snapshotBreaker(b).openedAt
	if !opened.Equal(c.now()) {
		t.Fatalf("openedAt = %v, want %v", opened, c.now())
	}
	for range 5 {
		if call(nil, 503) {
			t.Fatal("open breaker admitted a request")
		}
	}
	c.set(opened.Add(breakerTestOpen))
	for i := range 5 {
		before := snapshotBreaker(b)
		if !call(nil, 503) {
			t.Fatalf("probe %d: breaker %+v rejected the probe", i, before)
		}
		wantStep := uint64(1)
		if i == 0 {
			wantStep = 2
		}
		s := snapshotBreaker(b)
		if s.state != stateHalfOpen || s.probing || s.generation != before.generation+wantStep || !s.openedAt.Equal(opened) {
			t.Fatalf("probe %d answered 503: got %+v, want half-open with the slot free", i, s)
		}
	}
	c.advance(time.Second)
	if !call(nil, 504) {
		t.Fatal("half-open breaker rejected the probe")
	}
	reopened := snapshotBreaker(b)
	if reopened.state != stateOpen || !reopened.openedAt.Equal(c.now()) {
		t.Fatalf("probe answered 504: got %+v, want open at %v", reopened, c.now())
	}
	c.set(reopened.openedAt.Add(breakerTestOpen))
	if !call(nil, 200) {
		t.Fatal("breaker rejected the probe after the second open duration")
	}
	if s := snapshotBreaker(b); s.state != stateClosed || s.failures != 0 || s.probing {
		t.Fatalf("probe answered 200: got %+v, want closed", s)
	}
}

func TestBreakerConcurrentUnsetResultsNeverResetTheCount(t *testing.T) {
	const callers, rounds, failEvery = 16, 60, 6
	wantFailures := callers * rounds / failEvery
	b, _ := newTestBreaker(t, wantFailures+1, breakerTestOpen)
	initial := snapshotBreaker(b)
	var unset Result
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	ready.Add(callers)
	done.Add(callers)
	for g := range callers {
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			for i := range rounds {
				tk, ok := b.Allow()
				if !ok {
					t.Errorf("caller %d round %d: closed breaker rejected the request", g, i)
					return
				}
				r := unset
				if (g+i)%failEvery == 0 {
					r = ResultFailure
				}
				b.Report(tk, r)
			}
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()
	s := snapshotBreaker(b)
	if s.state != stateClosed || s.failures != wantFailures || s.generation != initial.generation {
		t.Fatalf("got %+v, want closed with %d failures at generation %d", s, wantFailures, initial.generation)
	}
	failBreaker(t, b, 1)
	if s := snapshotBreaker(b); s.state != stateOpen || s.generation != initial.generation+1 {
		t.Fatalf("one more failure got %+v, want open at generation %d", s, initial.generation+1)
	}
}
