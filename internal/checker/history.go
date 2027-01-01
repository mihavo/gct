package checker

import (
	"context"
	"log/slog"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/mihavo/gct/internal/config"
)

const (
	defaultHistoryPath    = "./checker-history.db"
	defaultRetentionDays  = 90
	historyMarkInterval   = time.Second
	historySaveInterval   = 10 * time.Second
	historyRetryInterval  = time.Second
	historyStopTimeout    = 1500 * time.Millisecond
	historyStopRetryDelay = 50 * time.Millisecond
	maxUnsavedStretches   = 10_000
	maxUnsavedRuns        = 1_000
	minRunBeforeDeleting  = time.Hour

	runningChecker = -1
	notInFile      = math.MinInt64
)

type span struct {
	from, to int64
}

type epoch struct {
	number    int
	from      int64
	continues bool
}

type stretch struct {
	span
	epoch      epoch
	target     int
	health     healthState
	result     string
	fileTo     int64
	beingSaved bool
}

type currentStretch struct {
	stretch
	known    bool
	resultAt int64
}

type history struct {
	wake     chan struct{}
	stopping chan struct{}
	done     chan struct{}

	targets       []config.TargetConfig
	retentionDays int
	indexes       map[string]int
	maxAge        time.Duration

	mu           sync.Mutex
	stopped      bool
	stoppedAt    time.Time
	unavailable  bool
	failing      bool
	clock        int64
	running      bool
	run          stretch
	current      []currentStretch
	epoch        epoch
	nothingLater bool
	pending      []stretch
	writing      []stretch
	totals       *historyTotals
	ready        chan struct{}
}

type historyBatch struct {
	epoch      epoch
	closed     []stretch
	open       []stretch
	hasTotals  bool
	deletesOld bool
}

func newHistory() *history {
	return &history{
		wake:     make(chan struct{}, 1),
		stopping: make(chan struct{}),
		done:     make(chan struct{}),
		ready:    make(chan struct{}),
	}
}

func (c *Checker) startHistory(ctx context.Context) {
	h := c.history
	h.mu.Lock()
	h.targets = c.Config.Targets
	h.retentionDays = c.Config.History.RetentionDays
	h.indexes = make(map[string]int, len(h.targets))
	for i, target := range h.targets {
		h.indexes[target.Name] = i
	}
	h.current = make([]currentStretch, len(h.targets))
	h.maxAge = c.maxResultAge()
	h.mu.Unlock()

	h.mark(c.now())
	go h.keepMarking(ctx, c.now)
	go h.keepSaving(c.Config.History)
}

func (h *history) keepMarking(ctx context.Context, now func() time.Time) {
	ticker := time.NewTicker(max(min(historyMarkInterval, h.maxAge/4), time.Millisecond))
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			h.stop(now())
			return
		case <-h.stopping:
			return
		case <-ticker.C:
			h.mark(now())
		}
	}
}

func (h *history) mark(at time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.stopped {
		h.observe(at)
	}
}

func (h *history) record(at time.Time, name string, health healthState, outcome Outcome) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return false
	}
	h.observe(at)
	i, ok := h.indexes[name]
	if !ok {
		return true
	}

	current := &h.current[i]
	if current.known {
		switch {
		case h.clock-current.resultAt > int64(h.maxAge):
			h.keep(current.stretch)
		case current.health == health:
			current.to = h.run.to
			current.resultAt = h.clock
			return true
		default:
			current.to = h.run.to
			if current.to > current.from {
				h.keep(current.stretch)
			}
		}
	}

	*current = currentStretch{}
	if health == "" {
		return true
	}
	current.known = true
	current.resultAt = h.clock
	current.stretch = stretch{
		span:   span{from: h.run.to, to: h.run.to},
		epoch:  h.epoch,
		target: i,
		health: health,
		fileTo: notInFile,
	}
	if health == healthUnhealthy {
		current.result = outcome.String()
	}
	h.saveSoon()
	return true
}

func (h *history) saveSoon() {
	select {
	case h.wake <- struct{}{}:
	default:
	}
}

func (h *history) stop(at time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return
	}
	h.observe(at)
	h.endRun()
	h.stopped = true
	h.stoppedAt = time.Now()
	close(h.stopping)
}

func (h *history) wait() {
	h.mu.Lock()
	left := time.Until(h.stoppedAt.Add(historyStopTimeout))
	h.mu.Unlock()

	timeout := time.NewTimer(left)
	defer timeout.Stop()
	select {
	case <-h.done:
		return
	case <-timeout.C:
	}
	select {
	case <-h.done:
		return
	default:
	}

	h.mu.Lock()
	logged := h.failing
	h.failing = true
	h.mu.Unlock()
	if !logged {
		logWithGracePeriod(func() {
			slog.Error("storing the history failed, the last changes can be missing", "waited", historyStopTimeout)
		})
	}
}

func (h *history) observe(at time.Time) {
	now := at.UnixNano()
	passed := time.Duration(now - h.clock)
	switch {
	case !h.running:
		h.beginRun(now, true)
	case passed > h.maxAge:
		h.endRun()
		h.beginRun(now, !h.nothingLater)
	case passed < -h.maxAge:
		h.endRun()
		h.beginRun(now, true)
	case passed > 0:
		h.clock = now
		h.run.to = now / int64(time.Millisecond)
	}
}

func (h *history) beginRun(now int64, newEpoch bool) {
	from := now / int64(time.Millisecond)
	if newEpoch {
		h.epoch = epoch{number: h.epoch.number + 1, from: from}
		h.nothingLater = false
		if h.totals != nil {
			h.totals = nil
			h.ready = make(chan struct{})
		}
		h.saveSoon()
	}
	h.running = true
	h.clock = now
	h.run = stretch{
		span:   span{from: from, to: from},
		epoch:  h.epoch,
		target: runningChecker,
		fileTo: notInFile,
	}
}

func (h *history) endRun() {
	for i := range h.current {
		if h.current[i].known {
			h.keep(h.current[i].stretch)
			h.current[i] = currentStretch{}
		}
	}
	h.keep(h.run)
	h.running = false
}

func (h *history) keep(closed stretch) {
	if h.unavailable {
		return
	}
	h.pending = append(h.pending, closed)
	h.dropWhatDoesNotFit()
}

func (h *history) dropWhatDoesNotFit() {
	h.joinRunsThatDoNotFit()
	excess := len(h.pending) - maxUnsavedStretches
	if excess <= 0 {
		return
	}
	for _, s := range h.pending {
		if s.target == runningChecker {
			excess--
		}
	}
	if excess <= 0 {
		return
	}
	kept := h.pending[:0]
	for _, s := range h.pending {
		switch {
		case excess <= 0 || s.target == runningChecker || s.beingSaved || s.to == s.fileTo:
		case s.fileTo == notInFile:
			excess--
			continue
		default:
			s.to = s.fileTo
		}
		kept = append(kept, s)
	}
	clear(h.pending[len(kept):])
	h.pending = kept
}

func (h *history) joinRunsThatDoNotFit() {
	for len(h.pending) > maxUnsavedRuns {
		var runs []int
		for i, s := range h.pending {
			if s.target == runningChecker {
				runs = append(runs, i)
			}
		}
		if len(runs) <= maxUnsavedRuns || (!h.joinOldestRuns(runs) && !h.dropOldestEpoch()) {
			return
		}
	}
}

func (h *history) joinOldestRuns(runs []int) bool {
	for i, second := range runs[1:] {
		first, next := &h.pending[runs[i]], h.pending[second]
		if next.epoch != first.epoch && (next.epoch == h.epoch || next.from < first.to) {
			continue
		}
		first.to = next.to
		for j := range h.pending {
			if h.pending[j].epoch == next.epoch {
				h.pending[j].epoch = first.epoch
			}
		}
		h.pending = slices.Delete(h.pending, second, second+1)
		return true
	}
	return false
}

func (h *history) dropOldestEpoch() bool {
	for _, s := range h.pending {
		if s.epoch != h.epoch && (len(h.writing) == 0 || s.epoch != h.writing[0].epoch) {
			h.pending = slices.DeleteFunc(h.pending, func(other stretch) bool { return other.epoch == s.epoch })
			return true
		}
	}
	return false
}

func (h *history) take() (historyBatch, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	batch := historyBatch{epoch: h.epoch}
	if len(h.pending) > 0 {
		batch.epoch = h.pending[0].epoch
	}
	end := slices.IndexFunc(h.pending, func(s stretch) bool { return s.epoch != batch.epoch })
	if end < 0 {
		end = len(h.pending)
	}
	batch.hasTotals = batch.epoch != h.epoch || h.totals != nil
	batch.deletesOld = batch.epoch == h.epoch && h.run.to-h.run.from >= minRunBeforeDeleting.Milliseconds()
	batch.closed = h.pending[:end:end]
	h.pending = slices.Clone(h.pending[end:])
	h.writing = batch.closed

	if h.running && batch.epoch == h.epoch {
		for i := range h.current {
			current := &h.current[i]
			if current.known {
				batch.open = append(batch.open, current.stretch)
				current.beingSaved = true
			}
		}
		batch.open = append(batch.open, h.run)
		h.run.beingSaved = true
	}
	more := batch.epoch != h.epoch
	return batch, more
}

func (h *history) putBack() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nothingIsBeingSaved()
	h.pending = append(h.writing, h.pending...)
	h.writing = nil
	h.dropWhatDoesNotFit()
}

func (h *history) saved(batch historyBatch, nothingLater bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.writing = nil
	if batch.epoch == h.epoch {
		h.nothingLater = nothingLater
		for _, s := range batch.closed {
			h.totals.add(s, false)
		}
		h.totals.forgetBefore(historyStart(h.run.to, h.retentionDays))
	}
	for _, written := range batch.open {
		h.markSaved(written)
	}
	h.nothingIsBeingSaved()
	h.dropWhatDoesNotFit()
}

func (h *history) nothingIsBeingSaved() {
	h.run.beingSaved = false
	for i := range h.current {
		h.current[i].beingSaved = false
	}
	for i := range h.pending {
		h.pending[i].beingSaved = false
	}
}

func (h *history) markSaved(written stretch) {
	same := func(s stretch) bool {
		return s.target == written.target && s.epoch == written.epoch && s.from == written.from && s.health == written.health
	}
	if h.running && same(h.run) {
		h.run.fileTo = written.to
		return
	}
	if written.target != runningChecker && same(h.current[written.target].stretch) {
		h.current[written.target].fileTo = written.to
		return
	}
	if i := slices.IndexFunc(h.pending, same); i >= 0 {
		h.pending[i].fileTo = written.to
	}
}

func (h *history) giveUp() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.unavailable = true
	h.pending = nil
	if h.totals == nil {
		close(h.ready)
	}
}

func (h *history) loadFirst(file *historyFile) error {
	latest, err := file.latest()
	if err != nil {
		return err
	}
	if latest.Valid {
		h.continueAfter(latest.Int64)
	}
	return h.load(file)
}

func (h *history) continueAfter(latest int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	const first = 1
	continues := func(e epoch) bool {
		return e.number == first && e.from <= latest && time.Duration(latest-e.from)*time.Millisecond <= h.maxAge
	}
	move := func(s *stretch) {
		if continues(s.epoch) {
			s.epoch = epoch{number: first, from: latest, continues: true}
			s.from, s.to = max(s.from, latest), max(s.to, latest)
		}
	}

	replaced := make(map[int]bool)
	for i := range h.current {
		current := &h.current[i]
		if current.known && continues(current.epoch) {
			move(&current.stretch)
			current.resultAt = max(current.resultAt, latest*int64(time.Millisecond))
			replaced[i] = current.from == latest
		}
	}
	for i := len(h.pending) - 1; i >= 0; i-- {
		s := &h.pending[i]
		if !continues(s.epoch) {
			continue
		}
		move(s)
		if s.target == runningChecker || s.from > latest {
			continue
		}
		if replaced[s.target] {
			h.pending = slices.Delete(h.pending, i, i+1)
			continue
		}
		replaced[s.target] = true
	}
	move(&h.run)
	if continues(h.epoch) {
		h.epoch = epoch{number: first, from: latest, continues: true}
		h.clock = max(h.clock, latest*int64(time.Millisecond))
	}
}

func (h *history) load(file *historyFile) error {
	h.mu.Lock()
	current := h.epoch
	h.mu.Unlock()

	totals, err := file.totalsBefore(current)
	if err != nil {
		return err
	}
	nothingLater, err := file.hasNothingAfter(current.from)
	if err != nil {
		return err
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	earlierUnsaved := len(h.pending) > 0 && h.pending[0].epoch != h.epoch
	if h.epoch == current && h.totals == nil && !earlierUnsaved {
		h.totals = totals
		h.nothingLater = nothingLater
		close(h.ready)
	}
	return nil
}

func (h *history) isStopped() (bool, time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stopped, h.stoppedAt
}

func (h *history) keepSaving(settings config.HistoryConfig) {
	defer close(h.done)
	file, err := openHistoryFile(settings, h.targets)
	if err == nil {
		if err = h.loadFirst(file); err != nil {
			file.close()
		}
	}
	if err != nil {
		h.giveUp()
		logWithGracePeriod(func() {
			slog.Error("opening the history failed, there is none until the next start", "path", settings.Path, "error", err)
		})
		return
	}
	defer file.close()

	ticker := time.NewTicker(historySaveInterval)
	defer ticker.Stop()
	for {
		stopped, stoppedAt := h.isStopped()
		err := h.save(file)
		h.reportSave(err)
		if stopped {
			if err == nil || time.Since(stoppedAt) >= historyStopTimeout {
				return
			}
			time.Sleep(historyStopRetryDelay)
			continue
		}

		var retry <-chan time.Time
		if err != nil {
			retry = time.After(historyRetryInterval)
		}
		select {
		case <-h.wake:
		case <-ticker.C:
		case <-retry:
		case <-h.stopping:
		}
	}
}

func (h *history) save(file *historyFile) error {
	for {
		batch, more := h.take()
		if !batch.hasTotals {
			h.putBack()
			if err := h.load(file); err != nil {
				return err
			}
			continue
		}
		nothingLater, err := file.save(batch)
		if err != nil {
			h.putBack()
			return err
		}
		h.saved(batch, nothingLater)
		if !more {
			return nil
		}
	}
}

func (h *history) reportSave(err error) {
	h.mu.Lock()
	report := err != nil && !h.failing
	h.failing = err != nil
	h.mu.Unlock()
	if report {
		logWithGracePeriod(func() {
			slog.Error("storing the history failed, trying again", "error", err)
		})
	}
}
