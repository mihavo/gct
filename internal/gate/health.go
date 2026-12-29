package gate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/mihavo/gct/internal/config"
	"github.com/mihavo/gct/internal/redact"
)

const (
	healthPath                = "/health"
	defaultHealthPollInterval = 2 * time.Second
	healthMaxAgeIntervals     = 3
	maxHealthBodyBytes        = 1 << 20
)

type healthState string

const (
	healthUnknown   healthState = "unknown"
	healthHealthy   healthState = "healthy"
	healthUnhealthy healthState = "unhealthy"

	healthUnreadable healthState = ""
)

type healthResponse struct {
	Targets []healthTarget `json:"targets"`
}

type healthTarget struct {
	Name   string `json:"name"`
	Health any    `json:"health"`
}

type healthAnswer struct {
	health    map[string]healthState
	arrivedAt time.Time
}

type healthPoller struct {
	checkerURL string
	url        string
	interval   time.Duration
	routes     []string
	client     *http.Client
	now        func() time.Time
	latest     atomic.Pointer[healthAnswer]

	failing bool
	last    map[string]healthState
	missing map[string]bool
}

func newHealthPoller(gateConfig config.GateConfig) (*healthPoller, error) {
	if gateConfig.HealthPollInterval < 0 {
		return nil, fmt.Errorf("health_poll_interval %s must not be negative", gateConfig.HealthPollInterval)
	}
	interval := defaultHealthPollInterval
	if gateConfig.HealthPollInterval != 0 {
		interval = gateConfig.HealthPollInterval
	}

	healthURL := ""
	if gateConfig.CheckerURL != "" {
		checkerURL, err := url.Parse(gateConfig.CheckerURL)
		if err != nil {
			return nil, fmt.Errorf("parsing checker_url: %w", redact.Error(gateConfig.CheckerURL, err))
		}
		if (checkerURL.Scheme != "http" && checkerURL.Scheme != "https") || checkerURL.Hostname() == "" {
			return nil, fmt.Errorf("checker_url %q must be an absolute http or https URL such as http://host:port", redact.URL(gateConfig.CheckerURL))
		}
		healthURL = checkerURL.JoinPath(healthPath).String()
	}

	routes := make([]string, 0, len(gateConfig.Routes))
	for _, route := range gateConfig.Routes {
		routes = append(routes, route.Name)
	}

	return &healthPoller{
		checkerURL: gateConfig.CheckerURL,
		url:        healthURL,
		interval:   interval,
		routes:     routes,
		client: &http.Client{
			Transport: &http.Transport{
				Proxy:               http.ProxyFromEnvironment,
				DialContext:         (&net.Dialer{Timeout: interval}).DialContext,
				TLSHandshakeTimeout: interval,
				DisableKeepAlives:   true,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		now:     time.Now,
		last:    make(map[string]healthState),
		missing: make(map[string]bool),
	}, nil
}

func (p *healthPoller) Unhealthy(route string) bool {
	answer := p.latest.Load()
	return p.isFresh(answer, p.now()) && answer.health[route] == healthUnhealthy
}

func (p *healthPoller) isFresh(answer *healthAnswer, now time.Time) bool {
	return answer != nil && now.Sub(answer.arrivedAt) < healthMaxAgeIntervals*p.interval
}

func (p *healthPoller) Run(ctx context.Context) {
	if p.url == "" {
		return
	}
	defer p.client.CloseIdleConnections()
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	for {
		p.poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (p *healthPoller) poll(ctx context.Context) {
	health, err := p.fetch(ctx)
	if err != nil {
		if ctx.Err() == nil && !p.failing {
			p.failing = true
			slog.Warn("polling the checker failed", "err", err)
		}
		return
	}
	p.latest.Store(&healthAnswer{health: health, arrivedAt: p.now()})

	if p.failing {
		p.failing = false
		slog.Info("polling the checker works again")
	}
	p.logChanges(health)
}

func (p *healthPoller) fetch(ctx context.Context) (map[string]healthState, error) {
	ctx, cancel := context.WithTimeout(ctx, p.interval)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return nil, redact.ErrorOfRewritten(p.checkerURL, p.url, err)
	}
	res, err := p.client.Do(req)
	if err != nil {
		return nil, redact.ErrorOfRewritten(p.checkerURL, p.url, err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("checker answered %d, want %d", res.StatusCode, http.StatusOK)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxHealthBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading the checker's answer: %w", err)
	}
	if len(body) > maxHealthBodyBytes {
		return nil, fmt.Errorf("the checker's answer is longer than %d bytes", maxHealthBodyBytes)
	}
	var response healthResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("decoding the checker's answer: %w", err)
	}
	if len(response.Targets) == 0 {
		return nil, errors.New("the checker's answer has no targets")
	}

	health := make(map[string]healthState, len(response.Targets))
	for _, target := range response.Targets {
		value, _ := target.Health.(string)
		switch state := healthState(value); state {
		case healthHealthy, healthUnhealthy, healthUnknown:
			health[target.Name] = state
		default:
			if _, ok := health[target.Name]; !ok {
				health[target.Name] = healthUnreadable
			}
		}
	}
	return health, nil
}

func (p *healthPoller) logChanges(health map[string]healthState) {
	for _, route := range p.routes {
		current, ok := health[route]
		if !ok || current == healthUnreadable {
			if !p.missing[route] {
				p.missing[route] = true
				slog.Warn("checker reports no health for route", "route", route)
			}
			continue
		}
		returned := p.missing[route]
		p.missing[route] = false

		last, seen := p.last[route]
		if !returned && (current == last || !seen && current == healthUnknown) {
			continue
		}
		p.last[route] = current
		switch {
		case current == healthUnhealthy:
			slog.Warn("route is unhealthy", "route", route)
		case current == healthUnknown:
			slog.Info("route health is unknown", "route", route)
		case seen || returned:
			slog.Info("route is healthy", "route", route)
		}
	}
}
