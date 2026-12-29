package gate

import (
	"errors"
	"sync"
	"time"
)

type breakerState int

const (
	stateClosed breakerState = iota
	stateOpen
	stateHalfOpen
)

func (s breakerState) String() string {
	switch s {
	case stateClosed:
		return "closed"
	case stateOpen:
		return "open"
	case stateHalfOpen:
		return "half-open"
	}
	return "unknown"
}

type Result int

const (
	ResultSuccess Result = iota + 1
	ResultFailure
	ResultIgnored
)

type Ticket struct {
	generation uint64
}

type breaker struct {
	mu           sync.Mutex
	state        breakerState
	failures     int
	openedAt     time.Time
	threshold    int
	openDuration time.Duration
	now          func() time.Time
	generation   uint64
	probing      bool
	onChange     func(from, to breakerState)
}

type breakerReading struct {
	state    breakerState
	failures int
	openedAt time.Time
}

func newBreaker(threshold int, openDuration time.Duration, onChange func(from, to breakerState)) (*breaker, error) {
	if threshold <= 0 {
		return nil, errors.New("breaker threshold should be greater than zero")
	}
	if openDuration <= 0 {
		return nil, errors.New("breaker open duration should be greater than zero")
	}
	if onChange == nil {
		return nil, errors.New("breaker onChange should not be nil")
	}
	return &breaker{
		state:        stateClosed,
		threshold:    threshold,
		openDuration: openDuration,
		now:          time.Now,
		generation:   1,
		onChange:     onChange,
	}, nil
}

func (b *breaker) Allow() (Ticket, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	switch b.state {
	case stateClosed:
		return Ticket{generation: b.generation}, true
	case stateOpen:
		if !b.openTimeOver(b.openedAt, b.now()) {
			return Ticket{}, false
		}
		b.transition(stateHalfOpen)
		b.probing = true
		return Ticket{generation: b.generation}, true
	case stateHalfOpen:
		if b.probing {
			return Ticket{}, false
		}
		b.probing = true
		return Ticket{generation: b.generation}, true
	}
	return Ticket{}, false
}

func (b *breaker) read() breakerReading {
	b.mu.Lock()
	defer b.mu.Unlock()

	return breakerReading{state: b.state, failures: b.failures, openedAt: b.openedAt}
}

func (b *breaker) openTimeOver(openedAt, now time.Time) bool {
	return now.Sub(openedAt) >= b.openDuration
}

func (b *breaker) Report(t Ticket, r Result) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if t.generation != b.generation {
		return
	}

	switch b.state {
	case stateClosed:
		switch r {
		case ResultSuccess:
			b.failures = 0
		case ResultFailure:
			b.failures++
			if b.failures >= b.threshold {
				b.open()
			}
		}
	case stateHalfOpen:
		if !b.probing {
			return
		}
		switch r {
		case ResultSuccess:
			b.transition(stateClosed)
		case ResultFailure:
			b.open()
		default:
			b.transition(stateHalfOpen)
		}
	}
}

func (b *breaker) open() {
	b.openedAt = b.now()
	b.transition(stateOpen)
}

func (b *breaker) transition(s breakerState) {
	from := b.state
	b.state = s
	b.failures = 0
	b.probing = false
	b.generation++
	if from != s {
		b.onChange(from, s)
	}
}
