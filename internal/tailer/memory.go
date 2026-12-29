package tailer

import (
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	maxLines     = 2000
	maxTextBytes = 16 * 1024
)

type line struct {
	source string
	text   string
	readAt time.Time
	cut    bool
}

func (l line) forPages() line {
	l.text = strings.TrimSuffix(l.text, "\n")
	l.text = strings.TrimSuffix(l.text, "\r")
	if len(l.text) > maxTextBytes {
		l.text = strings.Clone(l.text[:cutPosition(l.text)])
		l.cut = true
	}
	return l
}

func cutPosition(text string) int {
	for start := maxTextBytes - 1; start > maxTextBytes-utf8.UTFMax; start-- {
		if _, size := utf8.DecodeRuneInString(text[start:]); start+size > maxTextBytes {
			return start
		}
	}
	return maxTextBytes
}

type memory struct {
	mu      sync.Mutex
	lines   []line
	newest  uint64
	changed chan struct{}
}

func newMemory() *memory {
	return &memory{
		lines:   make([]line, 0, maxLines),
		changed: make(chan struct{}),
	}
}

func (m *memory) add(l line) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.lines) < maxLines {
		m.lines = append(m.lines, l)
	} else {
		m.lines[m.newest%maxLines] = l
	}
	m.newest++
	close(m.changed)
	m.changed = make(chan struct{})
}

func (m *memory) next(after uint64) (line, uint64, <-chan struct{}) {
	m.mu.Lock()
	defer m.mu.Unlock()
	oldest := m.newest - uint64(len(m.lines)) + 1
	number := max(after+1, oldest)
	if number > m.newest {
		return line{}, 0, m.changed
	}
	return m.lines[(number-1)%maxLines], number, nil
}

func (m *memory) reached(number uint64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return number > 0 && number <= m.newest
}
