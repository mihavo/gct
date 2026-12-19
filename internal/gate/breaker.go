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

type Result int

const (
	ResultSuccess Result = iota
	ResultFailure
	ResultIgnored
)

type Ticket struct {
	generation uint64
}

type Breaker struct {
	mu           sync.Mutex
	state        breakerState
	failures     int
	openedAt     time.Time
	threshold    int
	openDuration time.Duration
	now          func() time.Time
	generation   uint64
	probing      bool
}

func NewBreaker(threshold int, openDuration time.Duration) (*Breaker, error) {
	if threshold <= 0 {
		return nil, errors.New("breaker threshold should be greater than zero")
	}
	if openDuration <= 0 {
		return nil, errors.New("breaker open duration should be greater than zero")
	}
	return &Breaker{
		state:        stateClosed,
		threshold:    threshold,
		openDuration: openDuration,
		now:          time.Now,
		generation:   1,
	}, nil
}

func (b *Breaker) Allow() (Ticket, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	switch b.state {
	case stateClosed:
		return Ticket{generation: b.generation}, true
	case stateOpen:
		if b.now().Sub(b.openedAt) < b.openDuration {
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

func (b *Breaker) Report(t Ticket, r Result) {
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
		case ResultIgnored:
			b.transition(stateHalfOpen)
		}
	}
}

func (b *Breaker) open() {
	b.transition(stateOpen)
	b.openedAt = b.now()
}

func (b *Breaker) transition(s breakerState) {
	b.state = s
	b.failures = 0
	b.probing = false
	b.generation++
}
