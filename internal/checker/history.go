package checker

import (
	"cmp"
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
	reads    chan probesRequest

	targets       []config.TargetConfig
	retentionDays int
	indexes       map[string]int
	maxAge        time.Duration

	mu            sync.Mutex
	stopped       bool
	stoppedAt     time.Time
	unavailable   bool
	failing       bool
	clock         int64
	running       bool
	run           stretch
	current       []currentStretch
	epoch         epoch
	nothingLater  bool
	pending       []stretch
	writing       []stretch
	logs          []*probeLog
	probesPerSave batchSize
	unsavedProbes int
	totals        *historyTotals
	ready         chan struct{}
}

type historyBatch struct {
	epoch      epoch
	closed     []stretch
	open       []stretch
	probes     []probePart
	hasTotals  bool
	deletesOld bool
}

func newHistory() *history {
	return &history{
		wake:     make(chan struct{}, 1),
		stopping: make(chan struct{}),
		done:     make(chan struct{}),
		ready:    make(chan struct{}),
		reads:    make(chan probesRequest),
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

func (h *history) record(at time.Time, result Result, health healthState, failed int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return false
	}
	h.observe(at)
	i, ok := h.indexes[result.targetName]
	if !ok {
		return true
	}
	h.recordProbe(i, result, failed)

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
		current.result = result.outcome.String()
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
	h.beginLog()
}

func (h *history) endRun() {
	h.endLog()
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
		for _, log := range h.logs {
			if log.epoch == next.epoch {
				log.epoch = first.epoch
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
			h.dropLogs(func(log *probeLog) bool { return log.epoch == s.epoch })
			return true
		}
	}
	return false
}

func (h *history) take(withProbes bool) (historyBatch, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped && h.unsavedProbes > maxProbesAtOnce {
		h.dropLogs(func(log *probeLog) bool { return log.epoch != h.epoch })
	}
	batch := historyBatch{epoch: h.epoch}
	if len(h.pending) > 0 {
		batch.epoch = h.pending[0].epoch
	}
	if withProbes && len(h.logs) > 0 && h.logs[0].epoch.number < batch.epoch.number {
		batch.epoch = h.logs[0].epoch
	}
	end := slices.IndexFunc(h.pending, func(s stretch) bool { return s.epoch != batch.epoch })
	if end < 0 {
		end = len(h.pending)
	}
	batch.hasTotals = batch.epoch != h.epoch || h.totals != nil
	batch.deletesOld = batch.epoch == h.epoch && h.hasRunAnHour()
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
	if withProbes {
		var left bool
		batch.probes, left = h.takeProbes(batch.epoch)
		more = more || left
	}
	return batch, more
}

func (h *history) putBack(batch historyBatch) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nothingIsBeingSaved()
	h.pending = append(h.writing, h.pending...)
	h.writing = nil
	h.putBackProbes(batch.probes)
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
	h.noteStoredEnds(batch.probes)
	h.forgetSavedLogs(batch.epoch)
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
	h.logs = nil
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
	for _, log := range h.logs {
		if continues(log.epoch) {
			log.epoch = epoch{number: first, from: latest, continues: true}
			log.from, log.to = max(log.from, latest+1), max(log.to, latest+1)
			for i := range log.probes {
				log.probes[i].at = max(log.probes[i].at, latest)
			}
		}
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
	nothingLater, err := file.hasNothingAfter(current)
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
		stored, saveErr := h.save(file)
		if stopped {
			h.reportSave(saveErr)
			if stored || time.Since(stoppedAt) >= historyStopTimeout {
				return
			}
			time.Sleep(historyStopRetryDelay)
			continue
		}

		var deleteMore <-chan time.Time
		deleteOld := func() error {
			deleteMore = nil
			more, err := h.deleteOldProbes(file)
			if more {
				deleteMore = time.After(historyDeletePause)
			}
			return err
		}
		err := saveErr
		if stored {
			err = cmp.Or(saveErr, deleteOld())
		}
		h.reportSave(err)
		var retry <-chan time.Time
		if err != nil {
			retry = time.After(historyRetryInterval)
		}

		select {
		case request := <-h.reads:
			h.answerRead(file, request)
		default:
		}
		for waiting := true; waiting; {
			select {
			case <-h.wake:
				waiting = false
			case <-ticker.C:
				waiting = false
			case <-retry:
				waiting = false
			case <-h.stopping:
				waiting = false
			case <-deleteMore:
				if err := deleteOld(); err != nil {
					h.reportSave(err)
					retry = time.After(historyRetryInterval)
				}
			case request := <-h.reads:
				h.answerRead(file, request)
				select {
				case <-h.wake:
					waiting = false
				default:
				}
			}
		}
	}
}

func (h *history) save(file *historyFile) (stored bool, err error) {
	var probesErr error
	for {
		batch, more := h.take(probesErr == nil)
		if !batch.hasTotals {
			h.putBack(batch)
			if err := h.load(file); err != nil {
				return false, err
			}
			continue
		}
		nothingLater, err := file.save(batch)
		if len(batch.probes) > 0 {
			h.probesPerSave.adapt(err)
		}
		if err != nil && !isBusy(err) {
			if len(batch.probes) > 0 {
				probesErr = err
				h.putBack(batch)
				continue
			}
			if failedWith(err, sqliteFull) {
				h.putBack(batch)
				if !h.makeRoomForHealth(file) {
					return false, err
				}
				continue
			}
		}
		if err != nil {
			h.putBack(batch)
			return false, err
		}
		h.saved(batch, nothingLater)
		if !more {
			return true, probesErr
		}
	}
}

func (h *history) makeRoomForHealth(file *historyFile) bool {
	if stopped, stoppedAt := h.isStopped(); stopped && time.Since(stoppedAt) >= historyStopTimeout {
		return false
	}
	removed := false
	err := h.deleteStored(file, func() (err error) {
		removed, err = file.removeOldestProbes()
		return err
	})
	if err != nil || !removed {
		return false
	}
	select {
	case request := <-h.reads:
		h.answerRead(file, request)
	default:
	}
	return true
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
