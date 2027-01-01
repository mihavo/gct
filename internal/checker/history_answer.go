package checker

import (
	"context"
	"net/http"
	"slices"
	"time"

	appjson "github.com/mihavo/gct/internal/core/json"
)

const (
	historyDays        = 90
	historyReadTimeout = 2 * time.Second
)

type unavailableHistoryResponse struct {
	Now       time.Time `json:"now"`
	Available bool      `json:"available"`
}

type historyResponse struct {
	Now       time.Time       `json:"now"`
	Available bool            `json:"available"`
	KeptFrom  time.Time       `json:"kept_from"`
	Running   []period        `json:"running"`
	Targets   []targetHistory `json:"targets"`
}

type targetHistory struct {
	Name         string         `json:"name"`
	CompleteFrom time.Time      `json:"complete_from"`
	Days         []dayHistory   `json:"days"`
	Outages      []outagePeriod `json:"outages"`
	NoData       []period       `json:"no_data"`
}

type dayHistory struct {
	Day         string `json:"day"`
	HealthyMS   int64  `json:"healthy_ms"`
	UnhealthyMS int64  `json:"unhealthy_ms"`
}

type outagePeriod struct {
	From   time.Time  `json:"from"`
	To     *time.Time `json:"to,omitempty"`
	Result string     `json:"result"`
}

type period struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

type historySnapshot struct {
	now     int64
	totals  *historyTotals
	unsaved []stretch
	current []stretch
	ongoing []bool
}

func (c *Checker) handleHistory(w http.ResponseWriter, r *http.Request) {
	snapshot, ok := c.history.snapshot(r.Context(), c.now)
	if !ok {
		appjson.Write(w, http.StatusOK, unavailableHistoryResponse{Now: moment(c.now().UnixMilli())})
		return
	}
	appjson.Write(w, http.StatusOK, c.newHistoryResponse(snapshot))
}

func (h *history) snapshot(ctx context.Context, now func() time.Time) (historySnapshot, bool) {
	timeout := time.NewTimer(historyReadTimeout)
	defer timeout.Stop()
	for {
		snapshot, ready, ok := h.trySnapshot(now())
		if ready == nil {
			return snapshot, ok
		}
		select {
		case <-ready:
		case <-timeout.C:
			return historySnapshot{}, false
		case <-ctx.Done():
			return historySnapshot{}, false
		}
	}
}

func (h *history) trySnapshot(at time.Time) (snapshot historySnapshot, ready <-chan struct{}, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.unavailable {
		return snapshot, nil, false
	}
	if h.running {
		h.observe(at)
	}
	if h.totals == nil {
		return snapshot, h.ready, false
	}

	snapshot = historySnapshot{
		now:     max(at.UnixMilli(), h.run.to),
		totals:  h.totals.clone(),
		unsaved: slices.Concat(h.writing, h.pending),
	}
	if !h.running {
		return snapshot, nil, true
	}
	snapshot.now = h.run.to
	for _, current := range h.current {
		if !current.known {
			continue
		}
		fresh := h.clock-current.resultAt <= int64(h.maxAge)
		if fresh {
			current.to = h.run.to
		}
		snapshot.current = append(snapshot.current, current.stretch)
		snapshot.ongoing = append(snapshot.ongoing, fresh)
	}
	snapshot.current = append(snapshot.current, h.run)
	snapshot.ongoing = append(snapshot.ongoing, true)
	return snapshot, nil, true
}

func historyStart(now int64, retentionDays int) int64 {
	return startOfDay(now) - int64(min(retentionDays, historyDays-1))*millisecondsPerDay
}

func (c *Checker) newHistoryResponse(snapshot historySnapshot) historyResponse {
	totals := snapshot.totals
	for _, s := range snapshot.unsaved {
		totals.add(s, false)
	}
	for i, s := range snapshot.current {
		totals.add(s, snapshot.ongoing[i])
	}

	from := historyStart(snapshot.now, c.Config.History.RetentionDays)
	running := since(totals.running, from)
	response := historyResponse{
		Now:       moment(snapshot.now),
		Available: true,
		KeptFrom:  moment(from),
		Running:   periods(running),
		Targets:   make([]targetHistory, 0, len(totals.targets)),
	}
	for i, target := range totals.targets {
		completeFrom := max(from, target.completeFrom)
		noData := without(running, target.known)
		if cut := len(noData) - maxNoData; cut > 0 {
			completeFrom = max(completeFrom, noData[cut-1].to)
			noData = noData[cut:]
		}
		response.Targets = append(response.Targets, targetHistory{
			Name:         c.Config.Targets[i].Name,
			CompleteFrom: moment(completeFrom),
			Days:         target.daysSince(from),
			Outages:      target.outagesSince(from),
			NoData:       periods(noData),
		})
	}
	return response
}

func (t *targetTotals) daysSince(from int64) []dayHistory {
	days := make([]dayHistory, 0, len(t.days))
	for _, total := range t.days {
		if total.day >= from {
			days = append(days, dayHistory{
				Day:         moment(total.day).Format(time.DateOnly),
				HealthyMS:   total.healthy,
				UnhealthyMS: total.unhealthy,
			})
		}
	}
	return days
}

func (t *targetTotals) outagesSince(from int64) []outagePeriod {
	outages := make([]outagePeriod, 0, len(t.outages))
	for _, o := range t.outages {
		if o.from < from && o.to <= from {
			continue
		}
		shown := outagePeriod{From: moment(o.from), Result: o.result}
		if !o.ongoing {
			shown.To = new(moment(o.to))
		}
		outages = append(outages, shown)
	}
	return outages
}

func periods(spans []span) []period {
	list := make([]period, 0, len(spans))
	for _, s := range spans {
		list = append(list, period{From: moment(s.from), To: moment(s.to)})
	}
	return list
}

func moment(milliseconds int64) time.Time {
	return time.UnixMilli(milliseconds).UTC()
}
