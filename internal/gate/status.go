package gate

import (
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/mihavo/gct/internal/config"
	appjson "github.com/mihavo/gct/internal/core/json"
)

const (
	statusReadTimeout  = 5 * time.Second
	statusWriteTimeout = 5 * time.Second
)

type checkerState string

const (
	checkerFresh   checkerState = "fresh"
	checkerLost    checkerState = "lost"
	checkerNotUsed checkerState = "not_used"
)

type requestHandling string

const (
	handlingForwarded   requestHandling = "forwarded"
	handlingTurnedAway  requestHandling = "turned_away"
	handlingTesting     requestHandling = "testing"
	handlingReadyToTest requestHandling = "ready_to_test"
)

type turnedAwayReason string

const (
	reasonUnhealthy   turnedAwayReason = "unhealthy"
	reasonBreakerOpen turnedAwayReason = "breaker_open"
)

const healthNoTarget healthState = "no_target"

type statusResponse struct {
	Now       time.Time       `json:"now"`
	Checker   checkerState    `json:"checker"`
	RateLimit rateLimitStatus `json:"rate_limit"`
	Routes    []routeStatus   `json:"routes"`
}

type rateLimitStatus struct {
	BucketSize   int   `json:"bucket_size"`
	RefillTokens int   `json:"refill_tokens"`
	RefillPerMS  int64 `json:"refill_per_ms"`
}

type routeStatus struct {
	Name     string           `json:"name"`
	Prefix   string           `json:"prefix"`
	Handling requestHandling  `json:"handling"`
	Reason   turnedAwayReason `json:"reason,omitempty"`
	Health   healthState      `json:"health"`
	Breaker  breakerStatus    `json:"breaker"`
	Settings settingsStatus   `json:"settings"`
}

type breakerStatus struct {
	State        string     `json:"state"`
	FailedInARow *int       `json:"failed_in_a_row,omitempty"`
	OpenedAt     *time.Time `json:"opened_at,omitempty"`
}

type settingsStatus struct {
	UpstreamTimeoutMS       int64 `json:"upstream_timeout_ms"`
	Retries                 int   `json:"retries"`
	RetryDelayMS            int64 `json:"retry_delay_ms"`
	BreakerFailureThreshold int   `json:"breaker_failure_threshold"`
	BreakerOpenMS           int64 `json:"breaker_open_ms"`
}

type statusHandler struct {
	routes  *RoutingTable
	health  *healthPoller
	limiter config.LimiterConfig
}

func newStatusHandler(routes *RoutingTable, health *healthPoller, limiter config.LimiterConfig) http.Handler {
	h := &statusHandler{routes: routes, health: health, limiter: limiter}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /routes", h.handleRoutes)
	return mux
}

func newStatusServer(server config.ServerConfig, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:         net.JoinHostPort(server.ListenAddress, strconv.Itoa(server.Port)),
		Handler:      handler,
		ReadTimeout:  statusReadTimeout,
		WriteTimeout: statusWriteTimeout,
	}
}

func (h *statusHandler) handleRoutes(w http.ResponseWriter, r *http.Request) {
	body, err := json.Marshal(h.status())
	if err != nil {
		slog.Error("encoding the status failed", "err", err)
		appjson.WriteError(w, "unexpected error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(append(body, '\n'))
}

func (h *statusHandler) status() statusResponse {
	answer := h.health.latest.Load()
	readings := make([]breakerReading, len(h.routes.inConfigOrder))
	for i, route := range h.routes.inConfigOrder {
		readings[i] = route.breaker.read()
	}
	now := h.health.now()

	checker := h.health.checkerState(answer, now)
	routes := make([]routeStatus, len(h.routes.inConfigOrder))
	for i, route := range h.routes.inConfigOrder {
		health := healthUnknown
		if checker == checkerFresh {
			health = answer.of(route.Name)
		}
		routes[i] = newRouteStatus(route, health, readings[i], now)
	}
	return statusResponse{
		Now:     now.UTC(),
		Checker: checker,
		RateLimit: rateLimitStatus{
			BucketSize:   h.limiter.BucketSize,
			RefillTokens: h.limiter.RefillRate.Tokens,
			RefillPerMS:  wholeMilliseconds(h.limiter.RefillRate.Per),
		},
		Routes: routes,
	}
}

func (p *healthPoller) checkerState(answer *healthAnswer, now time.Time) checkerState {
	if p.url == "" {
		return checkerNotUsed
	}
	if !p.isFresh(answer, now) {
		return checkerLost
	}
	return checkerFresh
}

func (a *healthAnswer) of(route string) healthState {
	health, ok := a.health[route]
	switch {
	case !ok:
		return healthNoTarget
	case health == healthUnreadable:
		return healthUnknown
	}
	return health
}

func newRouteStatus(route Route, health healthState, reading breakerReading, now time.Time) routeStatus {
	openFor := now.Sub(reading.openedAt)
	handling, reason := handlingOf(route.breaker, health, reading.state, openFor)
	return routeStatus{
		Name:     route.Name,
		Prefix:   route.Prefix,
		Handling: handling,
		Reason:   reason,
		Health:   health,
		Breaker:  newBreakerStatus(reading, now.Add(-openFor)),
		Settings: settingsStatus{
			UpstreamTimeoutMS:       wholeMilliseconds(route.settings.upstreamTimeout),
			Retries:                 route.settings.retryAttempts,
			RetryDelayMS:            wholeMilliseconds(route.settings.retryBaseDelay),
			BreakerFailureThreshold: route.settings.breakerFailureThreshold,
			BreakerOpenMS:           wholeMilliseconds(route.settings.breakerOpenDuration),
		},
	}
}

func handlingOf(b *breaker, health healthState, state breakerState, openFor time.Duration) (requestHandling, turnedAwayReason) {
	switch {
	case health == healthUnhealthy:
		return handlingTurnedAway, reasonUnhealthy
	case state == stateHalfOpen:
		return handlingTesting, ""
	case state == stateClosed:
		return handlingForwarded, ""
	case b.openTimeOver(openFor):
		return handlingReadyToTest, ""
	}
	return handlingTurnedAway, reasonBreakerOpen
}

func newBreakerStatus(reading breakerReading, openedAt time.Time) breakerStatus {
	status := breakerStatus{State: reading.state.String()}
	switch reading.state {
	case stateClosed:
		status.FailedInARow = new(reading.failures)
	case stateOpen:
		status.OpenedAt = new(openedAt.UTC())
	}
	return status
}

func wholeMilliseconds(d time.Duration) int64 {
	ms := d.Milliseconds()
	if d%time.Millisecond > 0 {
		ms++
	}
	return ms
}
