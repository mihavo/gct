package gate

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type breakerChange struct {
	from, to breakerState
}

type breakerChangeCall struct {
	from, to   breakerState
	state      breakerState
	generation uint64
	lockHeld   bool
}

type breakerChangeRecorder struct {
	mu    sync.Mutex
	b     *breaker
	calls []breakerChangeCall
}

func (r *breakerChangeRecorder) record(from, to breakerState) {
	call := breakerChangeCall{from: from, to: to}
	if r.b != nil {
		call.state = r.b.state
		call.generation = r.b.generation
		if r.b.mu.TryLock() {
			r.b.mu.Unlock()
		} else {
			call.lockHeld = true
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, call)
}

func (r *breakerChangeRecorder) all() []breakerChangeCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]breakerChangeCall(nil), r.calls...)
}

func (r *breakerChangeRecorder) take() []breakerChange {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]breakerChange, len(r.calls))
	for i, c := range r.calls {
		out[i] = breakerChange{c.from, c.to}
	}
	r.calls = nil
	return out
}

func newRecordedBreaker(t *testing.T, threshold int, openDuration time.Duration) (*breaker, *breakerClock, *breakerChangeRecorder) {
	t.Helper()
	rec := &breakerChangeRecorder{}
	b, err := newBreaker(threshold, openDuration, rec.record)
	if err != nil {
		t.Fatalf("newBreaker(%d, %v) error: %v", threshold, openDuration, err)
	}
	rec.b = b
	c := &breakerClock{t: breakerEpoch}
	b.now = c.now
	return b, c, rec
}

func watchBreaker(b *breaker) *breakerChangeRecorder {
	rec := &breakerChangeRecorder{b: b}
	b.onChange = rec.record
	return rec
}

func checkBreakerChanges(t *testing.T, rec *breakerChangeRecorder, want ...breakerChange) {
	t.Helper()
	got := rec.take()
	if len(got) != len(want) {
		t.Fatalf("onChange calls %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("onChange calls %v, want %v", got, want)
		}
	}
}

var (
	changeTrip    = breakerChange{stateClosed, stateOpen}
	changeProbe   = breakerChange{stateOpen, stateHalfOpen}
	changeClose   = breakerChange{stateHalfOpen, stateClosed}
	changeReopen  = breakerChange{stateHalfOpen, stateOpen}
	breakerEdges  = []breakerChange{changeTrip, changeProbe, changeClose, changeReopen}
	breakerStates = []breakerState{stateClosed, stateOpen, stateHalfOpen}
)

func breakerProbeFreeingResults() []struct {
	name   string
	result Result
} {
	out := []struct {
		name   string
		result Result
	}{{"ignored", ResultIgnored}}
	return append(out, breakerUnknownResults...)
}

func TestNewBreakerRejectsNilOnChange(t *testing.T) {
	tests := []struct {
		name         string
		threshold    int
		openDuration time.Duration
	}{
		{"smallest values", 1, time.Nanosecond},
		{"defaults", 5, 30 * time.Second},
		{"test values", breakerTestThreshold, breakerTestOpen},
		{"largest values", math.MaxInt, math.MaxInt64},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := newBreaker(tt.threshold, tt.openDuration, func(from, to breakerState) {}); err != nil {
				t.Fatalf("newBreaker(%d, %v) with an onChange error: %v", tt.threshold, tt.openDuration, err)
			}
			b, err := newBreaker(tt.threshold, tt.openDuration, nil)
			if err == nil {
				t.Fatalf("newBreaker(%d, %v, nil) error = nil, want an error", tt.threshold, tt.openDuration)
			}
			if b != nil {
				t.Fatalf("newBreaker(%d, %v, nil) returned a breaker with its error", tt.threshold, tt.openDuration)
			}
		})
	}
}

func TestNewBreakerDoesNotCallOnChange(t *testing.T) {
	var calls atomic.Int64
	b, err := newBreaker(breakerTestThreshold, breakerTestOpen, func(from, to breakerState) { calls.Add(1) })
	if err != nil {
		t.Fatalf("newBreaker error: %v", err)
	}
	if b.onChange == nil {
		t.Fatal("newBreaker stored a nil onChange")
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("newBreaker called onChange %d times, want 0", n)
	}
	if s := snapshotBreaker(b); s.state != stateClosed {
		t.Fatalf("new breaker state %v, want closed", s.state)
	}
}

func TestBreakerOnChangeGoesToItsOwnBreaker(t *testing.T) {
	a, ca, ra := newRecordedBreaker(t, 1, breakerTestOpen)
	b, _, rb := newRecordedBreaker(t, 2, breakerTestOpen)
	failBreaker(t, a, 1)
	checkBreakerChanges(t, ra, changeTrip)
	checkBreakerChanges(t, rb)
	failBreaker(t, b, 2)
	checkBreakerChanges(t, rb, changeTrip)
	checkBreakerChanges(t, ra)
	ca.advance(breakerTestOpen)
	mustAllowBreaker(t, a)
	checkBreakerChanges(t, ra, changeProbe)
	checkBreakerChanges(t, rb)
}

func TestBreakerOnChangeForEachTransition(t *testing.T) {
	for _, threshold := range []int{1, breakerTestThreshold} {
		t.Run("threshold "+strconv.Itoa(threshold), func(t *testing.T) {
			b, c, rec := newRecordedBreaker(t, threshold, breakerTestOpen)
			failBreaker(t, b, threshold-1)
			checkBreakerChanges(t, rec)
			b.Report(mustAllowBreaker(t, b), ResultFailure)
			checkBreakerChanges(t, rec, changeTrip)
			opened := c.now()

			c.set(opened.Add(breakerTestOpen - time.Nanosecond))
			mustRejectBreaker(t, b)
			checkBreakerChanges(t, rec)
			c.set(opened.Add(breakerTestOpen))
			probe := mustAllowBreaker(t, b)
			checkBreakerChanges(t, rec, changeProbe)
			mustRejectBreaker(t, b)
			checkBreakerChanges(t, rec)

			b.Report(probe, ResultFailure)
			checkBreakerChanges(t, rec, changeReopen)
			reopened := snapshotBreaker(b).openedAt
			c.set(reopened.Add(breakerTestOpen - time.Nanosecond))
			mustRejectBreaker(t, b)
			checkBreakerChanges(t, rec)
			c.set(reopened.Add(breakerTestOpen))
			probe = mustAllowBreaker(t, b)
			checkBreakerChanges(t, rec, changeProbe)

			b.Report(probe, ResultSuccess)
			checkBreakerChanges(t, rec, changeClose)
			if s := snapshotBreaker(b); s.state != stateClosed {
				t.Fatalf("after the probe succeeded state = %v, want closed", s.state)
			}
		})
	}
}

func TestBreakerOnChangeFullCycleTwice(t *testing.T) {
	b, c, rec := newRecordedBreaker(t, breakerTestThreshold, breakerTestOpen)
	for range 2 {
		b.Report(halfOpenBreaker(t, b, c), ResultSuccess)
	}
	checkBreakerChanges(t, rec, changeTrip, changeProbe, changeClose, changeTrip, changeProbe, changeClose)
}

func TestBreakerOnChangeSeesTheNewState(t *testing.T) {
	b, c, rec := newRecordedBreaker(t, breakerTestThreshold, breakerTestOpen)
	start := snapshotBreaker(b).generation
	b.Report(halfOpenBreaker(t, b, c), ResultFailure)
	c.set(snapshotBreaker(b).openedAt.Add(breakerTestOpen))
	b.Report(mustAllowBreaker(t, b), ResultIgnored)
	b.Report(mustAllowBreaker(t, b), ResultSuccess)
	calls := rec.all()
	if len(calls) != 5 {
		t.Fatalf("got %d onChange calls %+v, want 5", len(calls), calls)
	}
	prev := start
	for i, call := range calls {
		if call.state != call.to {
			t.Fatalf("call %d %v->%v saw state %v, want %v", i, call.from, call.to, call.state, call.to)
		}
		if call.generation <= prev {
			t.Fatalf("call %d saw generation %d, want above %d", i, call.generation, prev)
		}
		prev = call.generation
	}
	if end := snapshotBreaker(b).generation; prev != end {
		t.Fatalf("last call saw generation %d, breaker ended at %d", prev, end)
	}
}

func TestBreakerOnChangeRunsUnderTheLock(t *testing.T) {
	b, c, rec := newRecordedBreaker(t, breakerTestThreshold, breakerTestOpen)
	b.Report(halfOpenBreaker(t, b, c), ResultFailure)
	c.set(snapshotBreaker(b).openedAt.Add(breakerTestOpen))
	b.Report(mustAllowBreaker(t, b), ResultSuccess)
	calls := rec.all()
	if len(calls) != 5 {
		t.Fatalf("got %d onChange calls, want 5", len(calls))
	}
	for i, call := range calls {
		if !call.lockHeld {
			t.Fatalf("call %d %v->%v ran with b.mu free", i, call.from, call.to)
		}
	}
}

func TestBreakerOnChangeRunsBeforeAllowAndReportReturn(t *testing.T) {
	b, c := newTestBreaker(t, 1, breakerTestOpen)
	var calls atomic.Int64
	b.onChange = func(from, to breakerState) { calls.Add(1) }
	b.Report(mustAllowBreaker(t, b), ResultFailure)
	if n := calls.Load(); n != 1 {
		t.Fatalf("after the tripping Report returned onChange ran %d times, want 1", n)
	}
	c.advance(breakerTestOpen)
	probe := mustAllowBreaker(t, b)
	if n := calls.Load(); n != 2 {
		t.Fatalf("after the probing Allow returned onChange ran %d times, want 2", n)
	}
	b.Report(probe, ResultSuccess)
	if n := calls.Load(); n != 3 {
		t.Fatalf("after the closing Report returned onChange ran %d times, want 3", n)
	}
}

func TestBreakerOnChangeSeesTheNewOpenedAt(t *testing.T) {
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	var seen []time.Time
	b.onChange = func(from, to breakerState) {
		if to == stateOpen {
			seen = append(seen, b.openedAt)
		}
	}
	tripped := tripBreaker(t, b, c)
	if len(seen) != 1 || !seen[0].Equal(tripped) {
		t.Fatalf("closed->open onChange saw openedAt %v, want [%v]", seen, tripped)
	}
	c.set(tripped.Add(breakerTestOpen))
	probe := mustAllowBreaker(t, b)
	c.advance(3 * time.Second)
	b.Report(probe, ResultFailure)
	reopened := c.now()
	if len(seen) != 2 || !seen[1].Equal(reopened) {
		t.Fatalf("half-open->open onChange saw openedAt %v, want [%v %v]", seen, tripped, reopened)
	}
}

func TestBreakerOpenPeriodSurvivesAPanickingOnChange(t *testing.T) {
	type onChangePanic struct{}
	tests := []struct {
		name      string
		threshold int
		edge      breakerChange
	}{
		{"closed to open, threshold one", 1, changeTrip},
		{"closed to open", breakerTestThreshold, changeTrip},
		{"half-open to open", breakerTestThreshold, changeReopen},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, c := newTestBreaker(t, tt.threshold, breakerTestOpen)
			var seen []time.Time
			b.onChange = func(from, to breakerState) {
				if (breakerChange{from, to}) == tt.edge {
					seen = append(seen, b.openedAt)
					panic(onChangePanic{})
				}
			}
			var tk Ticket
			if tt.edge == changeTrip {
				c.advance(7 * time.Second)
				failBreaker(t, b, tt.threshold-1)
				tk = mustAllowBreaker(t, b)
			} else {
				tk = halfOpenBreaker(t, b, c)
				c.advance(3 * time.Second)
			}
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				b.Report(tk, ResultFailure)
			}()
			if recovered != (onChangePanic{}) {
				t.Fatalf("Report recovered %v, want the onChange panic", recovered)
			}
			opened := c.now()

			mustRejectBreaker(t, b)
			if s := snapshotBreaker(b); s.state != stateOpen || !s.openedAt.Equal(opened) {
				t.Fatalf("after the panicking onChange got %+v, want open since %v", s, opened)
			}
			if len(seen) != 1 || !seen[0].Equal(opened) {
				t.Fatalf("%v->%v onChange saw openedAt %v, want [%v]", tt.edge.from, tt.edge.to, seen, opened)
			}
			c.set(opened.Add(breakerTestOpen - time.Nanosecond))
			mustRejectBreaker(t, b)
			if s := snapshotBreaker(b); s.state != stateOpen {
				t.Fatalf("a nanosecond before the open duration state = %v, want open", s.state)
			}
			c.set(opened.Add(breakerTestOpen))
			mustAllowBreaker(t, b)
			if s := snapshotBreaker(b); s.state != stateHalfOpen || !s.probing {
				t.Fatalf("after the open duration got %+v, want half-open with the probe held", s)
			}
		})
	}
}

func TestBreakerNoOnChangeInClosed(t *testing.T) {
	S, F, I := ResultSuccess, ResultFailure, ResultIgnored
	tests := []struct {
		name    string
		results []Result
	}{
		{"threshold minus one failures", []Result{F, F}},
		{"success", []Result{S}},
		{"success after failures", []Result{F, F, S}},
		{"failures broken by successes", []Result{F, F, S, F, F, S, F, F}},
		{"ignored", []Result{I, I, I, I}},
		{"ignored between failures", []Result{F, I, F, I, I}},
		{"zero value", []Result{Result(0), Result(0), Result(0), Result(0)}},
	}
	for _, u := range breakerUnknownResults {
		tests = append(tests, struct {
			name    string
			results []Result
		}{"unknown " + u.name + " between failures", []Result{F, u.result, u.result, F, u.result, u.result}})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _, rec := newRecordedBreaker(t, breakerTestThreshold, breakerTestOpen)
			before := snapshotBreaker(b)
			for _, r := range tt.results {
				b.Report(mustAllowBreaker(t, b), r)
				checkBreakerChanges(t, rec)
			}
			if s := snapshotBreaker(b); s.state != stateClosed || s.generation != before.generation {
				t.Fatalf("got %+v, want closed at generation %d", s, before.generation)
			}
		})
	}
}

func TestBreakerNoOnChangeForAllowInClosed(t *testing.T) {
	b, _, rec := newRecordedBreaker(t, 1, breakerTestOpen)
	for range 100 {
		mustAllowBreaker(t, b)
	}
	checkBreakerChanges(t, rec)
}

func TestBreakerNoOnChangeWhenTheProbeFreesTheSlot(t *testing.T) {
	for _, r := range breakerProbeFreeingResults() {
		t.Run(r.name, func(t *testing.T) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			probe := halfOpenBreaker(t, b, c)
			rec := watchBreaker(b)
			before := snapshotBreaker(b)
			b.Report(probe, r.result)
			checkBreakerChanges(t, rec)
			s := snapshotBreaker(b)
			if s.state != stateHalfOpen || s.probing || s.generation != before.generation+1 {
				t.Fatalf("after the probe reported %s got %+v, want half-open with the slot free at generation %d", r.name, s, before.generation+1)
			}
			next := mustAllowBreaker(t, b)
			mustRejectBreaker(t, b)
			checkBreakerChanges(t, rec)
			b.Report(probe, ResultSuccess)
			b.Report(probe, ResultFailure)
			checkBreakerChanges(t, rec)
			b.Report(next, ResultSuccess)
			checkBreakerChanges(t, rec, changeClose)
		})
	}
}

func TestBreakerNoOnChangeForAChainOfFreedProbes(t *testing.T) {
	b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
	probe := halfOpenBreaker(t, b, c)
	rec := watchBreaker(b)
	start := snapshotBreaker(b).generation
	frees := breakerProbeFreeingResults()
	const rounds = 50
	for i := range rounds {
		b.Report(probe, frees[i%len(frees)].result)
		c.advance(time.Duration(i) * time.Second)
		probe = mustAllowBreaker(t, b)
	}
	checkBreakerChanges(t, rec)
	if s := snapshotBreaker(b); s.state != stateHalfOpen || !s.probing || s.generation != start+rounds {
		t.Fatalf("after %d freed probes got %+v, want half-open with the probe held at generation %d", rounds, s, start+rounds)
	}
	b.Report(probe, ResultFailure)
	checkBreakerChanges(t, rec, changeReopen)
}

func TestBreakerNoOnChangeForStaleResults(t *testing.T) {
	results := append([]struct {
		name   string
		result Result
	}{}, breakerResults...)
	results = append(results, breakerUnknownResults...)
	for _, setup := range breakerStaleSetups() {
		for _, r := range results {
			t.Run(setup.name+"/"+r.name, func(t *testing.T) {
				b, _, stale := setup.build(t)
				rec := watchBreaker(b)
				before := snapshotBreaker(b)
				for range breakerTestThreshold + 1 {
					b.Report(stale, r.result)
				}
				checkBreakerChanges(t, rec)
				if s := snapshotBreaker(b); s != before {
					t.Fatalf("stale reports changed the breaker from %+v to %+v", before, s)
				}
			})
		}
	}
}

func TestBreakerNoOnChangeForRejectedAllow(t *testing.T) {
	t.Run("open", func(t *testing.T) {
		b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
		opened := tripBreaker(t, b, c)
		rec := watchBreaker(b)
		for _, d := range []time.Duration{0, time.Nanosecond, breakerTestOpen / 2, breakerTestOpen - time.Nanosecond, -time.Hour} {
			c.set(opened.Add(d))
			mustRejectBreaker(t, b)
		}
		checkBreakerChanges(t, rec)
	})
	t.Run("half-open with the probe held", func(t *testing.T) {
		b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
		halfOpenBreaker(t, b, c)
		rec := watchBreaker(b)
		for range 20 {
			c.advance(breakerTestOpen)
			mustRejectBreaker(t, b)
		}
		checkBreakerChanges(t, rec)
	})
}

func TestBreakerNoOnChangeForReportsWhileOpen(t *testing.T) {
	results := append([]struct {
		name   string
		result Result
	}{}, breakerResults...)
	results = append(results, breakerUnknownResults...)
	for _, r := range results {
		t.Run(r.name, func(t *testing.T) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			tripBreaker(t, b, c)
			rec := watchBreaker(b)
			before := snapshotBreaker(b)
			for _, tk := range []Ticket{{}, {generation: before.generation}, {generation: before.generation - 1}, {generation: before.generation + 1}} {
				b.Report(tk, r.result)
			}
			checkBreakerChanges(t, rec)
			if s := snapshotBreaker(b); s != before {
				t.Fatalf("reports while open changed the breaker from %+v to %+v", before, s)
			}
		})
	}
}

func TestBreakerNoOnChangeForTheZeroTicket(t *testing.T) {
	b, c, rec := newRecordedBreaker(t, 1, breakerTestOpen)
	for range 5 {
		b.Report(Ticket{}, ResultFailure)
	}
	checkBreakerChanges(t, rec)
	probe := halfOpenBreaker(t, b, c)
	rec.take()
	for _, r := range []Result{ResultSuccess, ResultFailure, ResultIgnored, Result(0)} {
		b.Report(Ticket{}, r)
	}
	checkBreakerChanges(t, rec)
	b.Report(probe, ResultSuccess)
	checkBreakerChanges(t, rec, changeClose)
}

func TestBreakerOnChangeExactlyOnceForConcurrentTrippingFailures(t *testing.T) {
	b, _, rec := newRecordedBreaker(t, 50, breakerTestOpen)
	const callers = 32
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	ready.Add(callers)
	done.Add(callers)
	for range callers {
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			for range 100 {
				tk, ok := b.Allow()
				if !ok {
					continue
				}
				b.Report(tk, ResultFailure)
			}
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()
	checkBreakerChanges(t, rec, changeTrip)
}

func TestBreakerOnChangeExactlyOnceForConcurrentAllowAtTheEndOfTheOpenDuration(t *testing.T) {
	for _, offset := range []time.Duration{breakerTestOpen, breakerTestOpen + time.Nanosecond, 100 * breakerTestOpen} {
		t.Run(offset.String(), func(t *testing.T) {
			b, c := newTestBreaker(t, breakerTestThreshold, breakerTestOpen)
			opened := tripBreaker(t, b, c)
			rec := watchBreaker(b)
			c.set(opened.Add(offset))
			const callers = 64
			var ready, done sync.WaitGroup
			start := make(chan struct{})
			ready.Add(callers)
			done.Add(callers)
			for range callers {
				go func() {
					defer done.Done()
					ready.Done()
					<-start
					b.Allow()
				}()
			}
			ready.Wait()
			close(start)
			done.Wait()
			checkBreakerChanges(t, rec, changeProbe)
		})
	}
}

func checkBreakerChain(t *testing.T, calls []breakerChangeCall, startGeneration uint64, final breakerSnapshot) map[breakerChange]int {
	t.Helper()
	legal := map[breakerChange]bool{}
	for _, e := range breakerEdges {
		legal[e] = true
	}
	seen := map[breakerChange]int{}
	prevTo := stateClosed
	prevGen := startGeneration
	for i, call := range calls {
		ch := breakerChange{call.from, call.to}
		if call.from == call.to {
			t.Fatalf("call %d is %v->%v, a change to the same state", i, call.from, call.to)
		}
		if !legal[ch] {
			t.Fatalf("call %d is %v->%v, not a breaker transition", i, call.from, call.to)
		}
		if call.from != prevTo {
			t.Fatalf("call %d is %v->%v, but the previous call ended in %v", i, call.from, call.to, prevTo)
		}
		if !call.lockHeld {
			t.Fatalf("call %d %v->%v ran with b.mu free", i, call.from, call.to)
		}
		if call.state != call.to {
			t.Fatalf("call %d %v->%v saw state %v", i, call.from, call.to, call.state)
		}
		if call.generation <= prevGen {
			t.Fatalf("call %d %v->%v saw generation %d after %d, out of order", i, call.from, call.to, call.generation, prevGen)
		}
		seen[ch]++
		prevTo = call.to
		prevGen = call.generation
	}
	if prevTo != final.state {
		t.Fatalf("last call ended in %v, breaker ended %v", prevTo, final.state)
	}
	if prevGen > final.generation {
		t.Fatalf("last call saw generation %d, breaker ended at %d", prevGen, final.generation)
	}
	if n := uint64(len(calls)); n > final.generation-startGeneration {
		t.Fatalf("%d calls for %d generation steps", n, final.generation-startGeneration)
	}
	return seen
}

func TestBreakerConcurrentOnChangeFormsAChain(t *testing.T) {
	for _, threshold := range []int{1, 2} {
		t.Run("threshold "+strconv.Itoa(threshold), func(t *testing.T) {
			b, c, rec := newRecordedBreaker(t, threshold, breakerTestOpen)
			start := snapshotBreaker(b).generation
			results := []Result{ResultSuccess, ResultFailure, ResultFailure, ResultIgnored, Result(0), Result(99), Result(-1)}
			const callers = 32
			var ready, done sync.WaitGroup
			begin := make(chan struct{})
			ready.Add(callers)
			done.Add(callers)
			for g := range callers {
				go func() {
					defer done.Done()
					ready.Done()
					<-begin
					rng := rand.New(rand.NewPCG(uint64(g), uint64(threshold)))
					var held []Ticket
					for range 2000 {
						if rng.IntN(16) == 0 {
							c.advance(breakerTestOpen / time.Duration(1+rng.IntN(3)))
						}
						tk, ok := b.Allow()
						if !ok {
							if len(held) > 0 && rng.IntN(4) == 0 {
								b.Report(held[rng.IntN(len(held))], results[rng.IntN(len(results))])
							}
							continue
						}
						if rng.IntN(8) == 0 {
							held = append(held, tk)
						}
						b.Report(tk, results[rng.IntN(len(results))])
					}
				}()
			}
			ready.Wait()
			close(begin)
			done.Wait()
			final := snapshotBreaker(b)
			seen := checkBreakerChain(t, rec.all(), start, final)
			for _, e := range breakerEdges {
				if seen[e] == 0 {
					t.Fatalf("edge %v->%v never happened, seen %v", e.from, e.to, seen)
				}
			}
		})
	}
}

func TestBreakerStateString(t *testing.T) {
	tests := []struct {
		state breakerState
		want  string
	}{
		{stateClosed, "closed"},
		{stateOpen, "open"},
		{stateHalfOpen, "half-open"},
	}
	for _, tt := range tests {
		if got := tt.state.String(); got != tt.want {
			t.Fatalf("breakerState(%d).String() = %q, want %q", int(tt.state), got, tt.want)
		}
		if got := fmt.Sprint(tt.state); got != tt.want {
			t.Fatalf("fmt.Sprint(breakerState(%d)) = %q, want %q", int(tt.state), got, tt.want)
		}
		if got := fmt.Sprintf("%v->%v", tt.state, tt.state); got != tt.want+"->"+tt.want {
			t.Fatalf("%%v of breakerState(%d) = %q", int(tt.state), got)
		}
	}
	for _, s := range []breakerState{-1, 3, 4, math.MaxInt, math.MinInt} {
		got := s.String()
		for _, named := range breakerStates {
			if got == named.String() {
				t.Fatalf("breakerState(%d).String() = %q, the name of a real state", int(s), got)
			}
		}
		if got == "" {
			t.Fatalf("breakerState(%d).String() is empty", int(s))
		}
	}
}
