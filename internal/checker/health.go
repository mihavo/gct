package checker

import (
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/mihavo/gct/internal/config"
	"github.com/mihavo/gct/internal/core/json"
)

const (
	defaultFailureThreshold = 2
	serverReadTimeout       = 5 * time.Second
	serverWriteTimeout      = 5 * time.Second
	maxMissedIntervals      = 3
)

type targetHealth struct {
	Name    string `json:"name"`
	Healthy bool   `json:"healthy"`
}

type healthResponse struct {
	Targets []targetHealth `json:"targets"`
}

type healthSnapshot struct {
	response healthResponse
	resultAt time.Time
}

func newHealthSnapshot(cfg config.CheckerConfig, failures map[string]int, resultAt time.Time) *healthSnapshot {
	targets := make([]targetHealth, 0, len(cfg.Targets))
	for _, target := range cfg.Targets {
		targets = append(targets, targetHealth{
			Name:    target.Name,
			Healthy: failures[target.Name] < cfg.FailureThreshold,
		})
	}
	return &healthSnapshot{response: healthResponse{Targets: targets}, resultAt: resultAt}
}

func (c *Checker) handleHealth(w http.ResponseWriter, r *http.Request) {
	snapshot := c.health.Load()
	maxAge := c.Config.Timeout + maxMissedIntervals*c.Config.Interval
	if c.now().Sub(snapshot.resultAt) > maxAge {
		json.WriteError(w, "no recent probe results", http.StatusServiceUnavailable)
		return
	}
	json.Write(w, http.StatusOK, snapshot.response)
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
