package checker

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/mihavo/gct/internal/config"
	appjson "github.com/mihavo/gct/internal/core/json"
)

const (
	maxProbesPeriod   = time.Hour
	historyAskAgainIn = 20 * time.Millisecond
)

type probesResponse struct {
	Now       time.Time       `json:"now"`
	Available bool            `json:"available"`
	Kept      []period        `json:"kept"`
	Probes    []probeResponse `json:"probes"`
}

type probeResponse struct {
	At           time.Time `json:"at"`
	Result       string    `json:"result"`
	Status       *int64    `json:"status,omitempty"`
	DurationMS   int64     `json:"duration_ms"`
	FailedInARow int       `json:"failed_in_a_row"`
}

func (c *Checker) handleHistoryProbes(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	target := slices.IndexFunc(c.Config.Targets, func(target config.TargetConfig) bool { return target.Name == query.Get("target") })
	if target < 0 {
		appjson.WriteError(w, "no target with this name", http.StatusNotFound)
		return
	}
	from, fromErr := time.Parse(time.RFC3339, query.Get("from"))
	to, toErr := time.Parse(time.RFC3339, query.Get("to"))
	if fromErr != nil || toErr != nil || to.Before(from) || to.Sub(from) > maxProbesPeriod {
		appjson.WriteError(w, "from and to must be times like 2026-12-28T13:00:00Z, in this order and at most an hour apart", http.StatusBadRequest)
		return
	}

	answer, ok := c.history.askForProbes(r.Context(), probesRequest{
		now:    c.now,
		target: target,
		period: span{from: wholeMillisecondFrom(from), to: wholeMillisecondFrom(to)},
	})
	if !ok {
		appjson.Write(w, http.StatusOK, unavailableHistoryResponse{Now: moment(c.now().UnixMilli())})
		return
	}
	var kept []span
	for _, s := range answer.kept {
		kept = appendSpan(kept, s.within(span{from: s.from, to: to.UnixMilli()}))
	}
	response := probesResponse{
		Now:       moment(answer.now),
		Available: true,
		Kept:      periods(kept),
		Probes:    make([]probeResponse, 0, len(answer.probes)),
	}
	for _, p := range answer.probes {
		shown := probeResponse{At: moment(p.at), Result: p.result, DurationMS: p.duration, FailedInARow: p.failed}
		if p.status.Valid {
			shown.Status = new(p.status.Int64)
		}
		response.Probes = append(response.Probes, shown)
	}
	appjson.Write(w, http.StatusOK, response)
}

func wholeMillisecondFrom(at time.Time) int64 {
	milliseconds := at.UnixMilli()
	if at.Nanosecond()%int(time.Millisecond) > 0 {
		milliseconds++
	}
	return milliseconds
}

func (h *history) askForProbes(ctx context.Context, request probesRequest) (probesAnswer, bool) {
	ctx, cancel := context.WithTimeout(ctx, historyReadTimeout)
	defer cancel()
	request.ctx = ctx
	for {
		request.answer = make(chan probesAnswer, 1)
		select {
		case h.reads <- request:
		case <-h.done:
			return probesAnswer{}, false
		case <-ctx.Done():
			return probesAnswer{}, false
		}
		select {
		case answer := <-request.answer:
			if !answer.tooNew {
				return answer, answer.err == nil
			}
		case <-ctx.Done():
			return probesAnswer{}, false
		}
		select {
		case <-time.After(historyAskAgainIn):
		case <-ctx.Done():
			return probesAnswer{}, false
		}
	}
}
