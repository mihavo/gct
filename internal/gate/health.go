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
)

const (
	healthPath                = "/health"
	defaultHealthPollInterval = 2 * time.Second
	healthMaxAgeIntervals     = 3
	maxHealthBodyBytes        = 1 << 20
)

type healthResponse struct {
	Targets []healthTarget `json:"targets"`
}

type healthTarget struct {
	Name    string `json:"name"`
	Healthy *bool  `json:"healthy"`
}

type healthAnswer struct {
	healthy   map[string]bool
	arrivedAt time.Time
}

type healthPoller struct {
	url      string
	interval time.Duration
	routes   []string
	client   *http.Client
	now      func() time.Time
	latest   atomic.Pointer[healthAnswer]

	failing   bool
	unhealthy map[string]bool
	missing   map[string]bool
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
			return nil, fmt.Errorf("parsing checker_url: %w", err)
		}
		if (checkerURL.Scheme != "http" && checkerURL.Scheme != "https") || checkerURL.Hostname() == "" {
			return nil, fmt.Errorf("checker_url %q must be an absolute http or https URL such as http://host:port", gateConfig.CheckerURL)
		}
		healthURL = checkerURL.JoinPath(healthPath).String()
	}

	routes := make([]string, 0, len(gateConfig.Routes))
	for _, route := range gateConfig.Routes {
		routes = append(routes, route.Name)
	}

	return &healthPoller{
		url:      healthURL,
		interval: interval,
		routes:   routes,
		client: &http.Client{
			Transport: &http.Transport{
				Proxy:               http.ProxyFromEnvironment,
				DialContext:         (&net.Dialer{Timeout: interval}).DialContext,
				TLSHandshakeTimeout: interval,
				ForceAttemptHTTP2:   true,
				DisableKeepAlives:   true,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		now:       time.Now,
		unhealthy: make(map[string]bool),
		missing:   make(map[string]bool),
	}, nil
}

func (p *healthPoller) Unhealthy(route string) bool {
	answer := p.latest.Load()
	if answer == nil || p.now().Sub(answer.arrivedAt) >= healthMaxAgeIntervals*p.interval {
		return false
	}
	healthy, ok := answer.healthy[route]
	return ok && !healthy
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
	healthy, err := p.fetch(ctx)
	if err != nil {
		if ctx.Err() == nil && !p.failing {
			p.failing = true
			slog.Warn("polling the checker failed", "err", err)
		}
		return
	}
	p.latest.Store(&healthAnswer{healthy: healthy, arrivedAt: p.now()})

	if p.failing {
		p.failing = false
		slog.Info("polling the checker works again")
	}
	p.logChanges(healthy)
}

func (p *healthPoller) fetch(ctx context.Context) (map[string]bool, error) {
	ctx, cancel := context.WithTimeout(ctx, p.interval)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return nil, err
	}
	res, err := p.client.Do(req)
	if err != nil {
		return nil, err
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

	healthy := make(map[string]bool, len(response.Targets))
	for _, target := range response.Targets {
		if target.Healthy != nil {
			healthy[target.Name] = *target.Healthy
		}
	}
	return healthy, nil
}

func (p *healthPoller) logChanges(healthy map[string]bool) {
	for _, route := range p.routes {
		routeHealthy, ok := healthy[route]
		if !ok {
			if !p.missing[route] {
				p.missing[route] = true
				slog.Warn("checker reports no health for route", "route", route)
			}
			continue
		}
		returned := p.missing[route]
		p.missing[route] = false

		if !returned && routeHealthy != p.unhealthy[route] {
			continue
		}
		p.unhealthy[route] = !routeHealthy
		if routeHealthy {
			slog.Info("route is healthy", "route", route)
		} else {
			slog.Warn("route is unhealthy", "route", route)
		}
	}
}
