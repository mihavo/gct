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
)

type targetHealth struct {
	Name    string `json:"name"`
	Healthy bool   `json:"healthy"`
}

type healthResponse struct {
	Targets []targetHealth `json:"targets"`
}

func newHealthResponse(cfg config.CheckerConfig, failures map[string]int) *healthResponse {
	targets := make([]targetHealth, 0, len(cfg.Targets))
	for _, target := range cfg.Targets {
		targets = append(targets, targetHealth{
			Name:    target.Name,
			Healthy: failures[target.Name] < cfg.FailureThreshold,
		})
	}
	return &healthResponse{Targets: targets}
}

func (c *Checker) handleHealth(w http.ResponseWriter, r *http.Request) {
	json.Write(w, http.StatusOK, c.health.Load())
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
