package gate

import (
	"math"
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

func snapshotBreaker(b *Breaker) breakerSnapshot {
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

func newTestBreaker(t *testing.T, threshold int, openDuration time.Duration) (*Breaker, *breakerClock) {
	t.Helper()
	b, err := NewBreaker(threshold, openDuration)
	if err != nil {
		t.Fatalf("NewBreaker(%d, %v) error: %v", threshold, openDuration, err)
	}
	c := &breakerClock{t: breakerEpoch}
	b.now = c.now
	return b, c
}

func mustAllowBreaker(t *testing.T, b *Breaker) Ticket {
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

func mustRejectBreaker(t *testing.T, b *Breaker) {
	t.Helper()
	tk, ok := b.Allow()
	if ok {
		t.Fatalf("Allow admitted, want rejected; breaker %+v", snapshotBreaker(b))
	}
	if tk != (Ticket{}) {
		t.Fatalf("rejected Allow returned %+v, want the zero Ticket", tk)
	}
}

func failBreaker(t *testing.T, b *Breaker, n int) {
	t.Helper()
	for range n {
		b.Report(mustAllowBreaker(t, b), ResultFailure)
	}
}

func tripBreaker(t *testing.T, b *Breaker, c *breakerClock) time.Time {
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

func halfOpenBreaker(t *testing.T, b *Breaker, c *breakerClock) Ticket {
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
	build func(t *testing.T) (*Breaker, *breakerClock, Ticket)
}

func breakerStaleSetups() []breakerSetup {
	return []breakerSetup{
		{"closed after a full cycle, ticket from the first closed", func(t *testing.T) (*Breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			stale := mustAllowBreaker(t, b)
			b.Report(halfOpenBreaker(t, b, c), ResultSuccess)
			failBreaker(t, b, breakerTestThreshold-1)
			return b, c, stale
		}},
		{"open, ticket from closed", func(t *testing.T) (*Breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			stale := mustAllowBreaker(t, b)
			tripBreaker(t, b, c)
			return b, c, stale
		}},
		{"half-open with the probe held, ticket from closed", func(t *testing.T) (*Breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			stale := mustAllowBreaker(t, b)
			halfOpenBreaker(t, b, c)
			return b, c, stale
		}},
		{"half-open with the slot free, ticket from closed", func(t *testing.T) (*Breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			stale := mustAllowBreaker(t, b)
			b.Report(halfOpenBreaker(t, b, c), ResultIgnored)
			return b, c, stale
		}},
		{"closed after the probe succeeded, the probe's ticket", func(t *testing.T) (*Breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultSuccess)
			failBreaker(t, b, breakerTestThreshold-1)
			return b, c, probe
		}},
		{"open after the probe failed, the probe's ticket", func(t *testing.T) (*Breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultFailure)
			return b, c, probe
		}},
		{"half-open again with the probe held, the previous probe's ticket", func(t *testing.T) (*Breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultFailure)
			c.set(snapshotBreaker(b).openedAt.Add(breakerTestOpen))
			mustAllowBreaker(t, b)
			return b, c, probe
		}},
		{"half-open again with the slot free, the previous probe's ticket", func(t *testing.T) (*Breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultFailure)
			c.set(snapshotBreaker(b).openedAt.Add(breakerTestOpen))
			b.Report(mustAllowBreaker(t, b), ResultIgnored)
			return b, c, probe
		}},
	}
}

func checkBreakerUnchanged(t *testing.T, b *Breaker, before breakerSnapshot) {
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

func checkBreakerSlotFree(t *testing.T, b *Breaker, before breakerSnapshot) {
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
			b, err := NewBreaker(tt.threshold, tt.openDuration)
			if err == nil {
				t.Fatalf("NewBreaker(%d, %v) error = nil, want an error", tt.threshold, tt.openDuration)
			}
			if b != nil {
				t.Fatalf("NewBreaker(%d, %v) returned a breaker with its error", tt.threshold, tt.openDuration)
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
			b, err := NewBreaker(tt.threshold, tt.openDuration)
			if err != nil {
				t.Fatalf("NewBreaker(%d, %v) error: %v", tt.threshold, tt.openDuration, err)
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
		{"new breaker", func(t *testing.T) (*Breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			return b, c, Ticket{}
		}},
		{"closed with threshold minus one failures", func(t *testing.T) (*Breaker, *breakerClock, Ticket) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			failBreaker(t, b, breakerTestThreshold-1)
			return b, c, Ticket{}
		}},
		{"threshold one", func(t *testing.T) (*Breaker, *breakerClock, Ticket) {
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
		build func(t *testing.T) (*Breaker, *breakerClock, Ticket, Result)
		check func(t *testing.T, b *Breaker, before breakerSnapshot)
	}{
		{"ignored probe then succeeds before the next request", func(t *testing.T) (*Breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultIgnored)
			return b, c, probe, ResultSuccess
		}, checkBreakerSlotFree},
		{"ignored probe then fails before the next request", func(t *testing.T) (*Breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultIgnored)
			return b, c, probe, ResultFailure
		}, checkBreakerSlotFree},
		{"ignored probe then is ignored again before the next request", func(t *testing.T) (*Breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultIgnored)
			return b, c, probe, ResultIgnored
		}, checkBreakerSlotFree},
		{"probe succeeded then fails", func(t *testing.T) (*Breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultSuccess)
			return b, c, probe, ResultFailure
		}, checkBreakerUnchanged},
		{"probe failed then succeeds", func(t *testing.T) (*Breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultFailure)
			return b, c, probe, ResultSuccess
		}, checkBreakerUnchanged},
		{"probe failed then is ignored", func(t *testing.T) (*Breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			b.Report(probe, ResultFailure)
			return b, c, probe, ResultIgnored
		}, checkBreakerUnchanged},
		{"closed success twice", func(t *testing.T) (*Breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			tk := mustAllowBreaker(t, b)
			b.Report(tk, ResultSuccess)
			return b, c, tk, ResultSuccess
		}, checkBreakerUnchanged},
		{"closed ignored twice", func(t *testing.T) (*Breaker, *breakerClock, Ticket, Result) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			failBreaker(t, b, breakerTestThreshold-1)
			tk := mustAllowBreaker(t, b)
			b.Report(tk, ResultIgnored)
			return b, c, tk, ResultIgnored
		}, checkBreakerUnchanged},
		{"tripping failure reported again", func(t *testing.T) (*Breaker, *breakerClock, Ticket, Result) {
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

func replayBreakerTickets(t *testing.T, b *Breaker, tickets []Ticket) {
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
