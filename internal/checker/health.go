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
	resultAt time.Time
}

func newHealthSnapshot(cfg config.CheckerConfig, states map[string]healthState, resultAt time.Time) *healthSnapshot {
	targets := make([]targetHealth, 0, len(cfg.Targets))
	for _, target := range cfg.Targets {
		state, ok := states[target.Name]
		if !ok {
			state = healthUnknown
		}
		targets = append(targets, targetHealth{Name: target.Name, Health: state})
	}
	return &healthSnapshot{response: healthResponse{Targets: targets}, resultAt: resultAt}
}

func (c *Checker) handleHealth(w http.ResponseWriter, r *http.Request) {
	snapshot := c.health.Load()
	maxAge := c.Config.Timeout + maxMissedIntervals*c.Config.Interval
	if c.now().Sub(snapshot.resultAt) > maxAge {
		appjson.WriteError(w, "no recent probe results", http.StatusServiceUnavailable)
		return
	}
	appjson.Write(w, http.StatusOK, snapshot.response)
}

func (c *Checker) newServer() *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", c.handleHealth)
	return &http.Server{
		Addr:         net.JoinHostPort(c.Config.Server.ListenAddress, strconv.Itoa(c.Config.Server.Port)),
		Handler:      mux,
		ReadTimeout:  serverReadTimeout,
		WriteTimeout: serverWriteTimeout,
	}
}
