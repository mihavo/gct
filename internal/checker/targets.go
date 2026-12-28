package checker

import (
	"net/http"
	"time"

	appjson "github.com/mihavo/gct/internal/core/json"
)

type targetStatus struct {
	targetHealth
	Result       string     `json:"result"`
	Status       *int       `json:"status,omitempty"`
	DurationMS   *int64     `json:"duration_ms,omitempty"`
	FailedInARow int        `json:"failed_in_a_row"`
	ProbedAt     *time.Time `json:"probed_at,omitempty"`
}

type targetsResponse struct {
	Now              time.Time      `json:"now"`
	Stale            bool           `json:"stale"`
	FailureThreshold int            `json:"failure_threshold"`
	Targets          []targetStatus `json:"targets"`
}

func newTargetStatus(health targetHealth, result Result, probed bool, failures int) targetStatus {
	if !probed {
		return targetStatus{targetHealth: health, Result: OutcomePending.String()}
	}

	status := targetStatus{
		targetHealth: health,
		Result:       result.outcome.String(),
		DurationMS:   new(wholeMilliseconds(result.duration)),
		FailedInARow: failures,
		ProbedAt:     new(result.endedAt.UTC()),
	}
	if result.outcome.responded() {
		status.Status = new(result.statusCode)
	}
	return status
}

func wholeMilliseconds(d time.Duration) int64 {
	ms := d.Milliseconds()
	if d%time.Millisecond > 0 {
		ms++
	}
	return max(ms, 1)
}

func (c *Checker) handleTargets(w http.ResponseWriter, r *http.Request) {
	snapshot := c.health.Load()
	now := c.now()
	appjson.Write(w, http.StatusOK, targetsResponse{
		Now:              now.UTC(),
		Stale:            c.isStale(snapshot, now),
		FailureThreshold: c.Config.FailureThreshold,
		Targets:          snapshot.targets,
	})
}
