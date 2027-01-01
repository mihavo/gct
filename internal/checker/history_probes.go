package checker

import (
	"context"
	"database/sql"
	"runtime"
	"slices"
	"time"
)

const (
	maxUnsavedProbes   = 50_000
	maxProbesAtOnce    = 5_000
	minProbesAtOnce    = 100
	probeRetention     = 24 * time.Hour
	historyDeletePause = 50 * time.Millisecond
)

type probe struct {
	target   int
	at       int64
	result   string
	status   sql.NullInt64
	duration int64
	failed   int
}

type probeLog struct {
	span
	epoch     epoch
	probes    []probe
	storedEnd sql.NullInt64
}

type probePart struct {
	span
	log    *probeLog
	probes []probe
}

type probesRequest struct {
	ctx    context.Context
	now    func() time.Time
	target int
	period span
	answer chan probesAnswer
}

type probesAnswer struct {
	now    int64
	kept   []span
	probes []probe
	tooNew bool
	err    error
}

type batchSize struct {
	halved int
}

func (b *batchSize) size() int {
	return max(maxProbesAtOnce>>b.halved, minProbesAtOnce)
}

func (b *batchSize) adapt(err error) {
	switch {
	case isBusy(err):
	case err == nil:
		b.halved = max(b.halved-1, 0)
	case b.size() > minProbesAtOnce:
		b.halved++
	}
}

func (h *history) openLog() *probeLog {
	if !h.running || h.unavailable {
		return nil
	}
	return h.logs[len(h.logs)-1]
}

func (h *history) beginLog() {
	if !h.unavailable {
		h.logs = append(h.logs, &probeLog{span: h.run.span, epoch: h.epoch})
		h.dropProbesThatDoNotFit()
	}
}

func (h *history) endLog() {
	if log := h.openLog(); log != nil {
		log.to = h.run.to
	}
}

func (h *history) recordProbe(target int, result Result, failed int) {
	log := h.openLog()
	if log == nil {
		return
	}
	log.probes = append(log.probes, probe{
		target:   target,
		at:       h.run.to,
		result:   result.outcome.String(),
		status:   sql.NullInt64{Int64: int64(result.statusCode), Valid: result.outcome.responded()},
		duration: wholeMilliseconds(result.duration),
		failed:   failed,
	})
	h.unsavedProbes++
	if h.unsavedProbes == maxUnsavedProbes/2 {
		h.saveSoon()
	}
	h.dropProbesThatDoNotFit()
}

func (h *history) dropProbesThatDoNotFit() {
	if excess := len(h.logs) - maxUnsavedRuns; excess > 0 {
		h.dropLogs(func(log *probeLog) bool {
			excess--
			return excess >= 0
		})
	}
	for _, log := range h.logs {
		excess := h.unsavedProbes - maxUnsavedProbes
		if excess <= 0 {
			return
		}
		dropped := min(excess, len(log.probes))
		if dropped == 0 {
			continue
		}
		last := log.probes[dropped-1].at
		for dropped < len(log.probes) && log.probes[dropped].at == last {
			dropped++
		}
		log.probes = log.probes[dropped:]
		log.from = last + 1
		h.unsavedProbes -= dropped
	}
}

func (h *history) dropLogs(drop func(log *probeLog) bool) {
	h.logs = slices.DeleteFunc(h.logs, func(log *probeLog) bool {
		dropped := drop(log)
		if dropped {
			h.unsavedProbes -= len(log.probes)
		}
		return dropped
	})
}

func (h *history) takeProbes(from epoch) (parts []probePart, left bool) {
	room := h.probesPerSave.size()
	for _, log := range h.logs {
		if log.epoch != from {
			break
		}
		if room <= 0 {
			return parts, true
		}
		if log == h.openLog() {
			log.to = h.run.to
		}
		n := min(len(log.probes), room)
		part := probePart{span: log.span, log: log, probes: log.probes[:n:n]}
		if n < len(log.probes) {
			part.to = log.probes[n].at
			left = true
		}
		part.to = max(part.to, part.from)
		log.from = part.to
		log.probes = log.probes[n:]
		h.unsavedProbes -= n
		room -= n + len(h.targets)
		parts = append(parts, part)
	}
	return parts, left
}

func (h *history) putBackProbes(parts []probePart) {
	for _, part := range parts {
		if part.log.from == part.to && slices.Contains(h.logs, part.log) {
			part.log.from = part.from
			part.log.probes = slices.Concat(part.probes, part.log.probes)
			h.unsavedProbes += len(part.probes)
		}
	}
	h.dropProbesThatDoNotFit()
}

func (h *history) noteStoredEnds(parts []probePart) {
	for _, part := range parts {
		if n := len(part.probes); n > 0 && part.probes[n-1].at == part.to {
			part.log.storedEnd = sql.NullInt64{Int64: part.to, Valid: true}
		}
	}
}

func (h *history) deleteStored(file *historyFile, remove func() error) error {
	stored := make(map[*probeLog]int64)
	h.mu.Lock()
	for _, log := range h.logs {
		if log.storedEnd.Valid && log.storedEnd.Int64 == log.from {
			stored[log] = log.from
		}
	}
	h.mu.Unlock()
	before := make(map[int64]int64)
	for _, at := range stored {
		count, err := file.probesAt(at)
		if err != nil {
			return err
		}
		before[at] = count
	}
	if err := remove(); err != nil {
		return err
	}
	for log, at := range stored {
		left, err := file.probesAt(at)
		if err != nil || left < before[at] {
			h.mu.Lock()
			log.from = max(log.from, at+1)
			h.mu.Unlock()
		}
	}
	return nil
}

func (h *history) forgetSavedLogs(saved epoch) {
	open := h.openLog()
	h.dropLogs(func(log *probeLog) bool {
		finished := log != open && len(log.probes) == 0 && log.from >= log.to
		return finished || log.epoch.number < saved.number
	})
}

func (h *history) hasRunAnHour() bool {
	return h.run.to-h.run.from >= minRunBeforeDeleting.Milliseconds()
}

func (h *history) deleteOldProbes(file *historyFile) (bool, error) {
	h.mu.Lock()
	now, allowed := h.run.to, h.running && h.hasRunAnHour()
	h.mu.Unlock()
	if !allowed {
		return false, nil
	}
	more := false
	err := h.deleteStored(file, func() (err error) {
		more, err = file.deleteOldProbes(now)
		return err
	})
	return more, err
}

func (h *history) answerRead(file *historyFile, request probesRequest) {
	request.answer <- h.readProbes(file, request)
	runtime.Gosched()
}

func (h *history) readProbes(file *historyFile, request probesRequest) probesAnswer {
	h.mu.Lock()
	at := request.now()
	if h.running {
		h.observe(at)
	}
	current := h.epoch
	settled := (len(h.pending) == 0 || h.pending[0].epoch == current) && (len(h.logs) == 0 || h.logs[0].epoch == current)
	h.mu.Unlock()
	if !settled {
		return probesAnswer{tooNew: true}
	}

	goOn := func() error {
		select {
		case <-h.stopping:
			return context.Canceled
		default:
			return request.ctx.Err()
		}
	}
	probes, kept, err := file.probes(request.target, request.period, current, goOn)
	if err != nil {
		return probesAnswer{err: err}
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.epoch != current {
		return probesAnswer{tooNew: true}
	}
	answer := probesAnswer{now: h.run.to, kept: kept, probes: probes}
	if !h.running {
		answer.now = max(answer.now, at.UnixMilli())
	}
	for _, log := range h.logs {
		if log == h.openLog() {
			log.to = h.run.to
		}
		answer.kept = appendSpan(answer.kept, log.within(request.period))
		for _, p := range log.probes {
			if p.target == request.target && p.at >= request.period.from && p.at < request.period.to {
				answer.probes = append(answer.probes, p)
			}
		}
	}
	return answer
}

func (s span) within(period span) span {
	return span{from: max(s.from, period.from), to: min(s.to, period.to)}
}
