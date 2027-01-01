package checker

import (
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/mihavo/gct/internal/config"
	appjson "github.com/mihavo/gct/internal/core/json"
)

const (
	defaultFailureThreshold = 2
	serverReadTimeout       = 5 * time.Second
	serverWriteTimeout      = 5 * time.Second
	maxMissedIntervals      = 3
)

type healthState string

const (
	healthUnknown   healthState = "unknown"
	healthHealthy   healthState = "healthy"
	healthUnhealthy healthState = "unhealthy"
)

type targetHealth struct {
	Name   string      `json:"name"`
	Health healthState `json:"health"`
}

type healthResponse struct {
	Targets []targetHealth `json:"targets"`
}

type healthSnapshot struct {
	response healthResponse
	targets  []targetStatus
	resultAt time.Time
}

func newHealthSnapshot(cfg config.CheckerConfig, states map[string]healthState, results map[string]Result, failures map[string]int, resultAt time.Time) *healthSnapshot {
	targets := make([]targetHealth, 0, len(cfg.Targets))
	statuses := make([]targetStatus, 0, len(cfg.Targets))
	for _, target := range cfg.Targets {
		state, ok := states[target.Name]
		if !ok {
			state = healthUnknown
		}
		health := targetHealth{Name: target.Name, Health: state}
		targets = append(targets, health)

		result, probed := results[target.Name]
		statuses = append(statuses, newTargetStatus(health, result, probed, failures[target.Name]))
	}
	return &healthSnapshot{response: healthResponse{Targets: targets}, targets: statuses, resultAt: resultAt}
}

func (c *Checker) maxResultAge() time.Duration {
	return c.Config.Timeout + maxMissedIntervals*c.Config.Interval
}

func (c *Checker) isStale(snapshot *healthSnapshot, now time.Time) bool {
	return now.Sub(snapshot.resultAt) > c.maxResultAge()
}

func (c *Checker) handleHealth(w http.ResponseWriter, r *http.Request) {
	snapshot := c.health.Load()
	if c.isStale(snapshot, c.now()) {
		appjson.WriteError(w, "no recent probe results", http.StatusServiceUnavailable)
		return
	}
	appjson.Write(w, http.StatusOK, snapshot.response)
}

func (c *Checker) newServer() *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", c.handleHealth)
	mux.HandleFunc("GET /targets", c.handleTargets)
	mux.HandleFunc("GET /history", c.handleHistory)
	mux.HandleFunc("GET /history/probes", c.handleHistoryProbes)
	return &http.Server{
		Addr:         net.JoinHostPort(c.Config.Server.ListenAddress, strconv.Itoa(c.Config.Server.Port)),
		Handler:      mux,
		ReadTimeout:  serverReadTimeout,
		WriteTimeout: serverWriteTimeout,
	}
}
