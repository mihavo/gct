package gate

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/mihavo/gct/internal/config"
	"github.com/mihavo/gct/internal/redact"
)

func buildRoutingTable(configs []config.RoutesConfig) (RoutingTable, error) {
	table := RoutingTable{
		routes: make([]Route, 0, len(configs)),
	}
	seenPrefixes := make(map[string]bool, len(configs))
	seenNames := make(map[string]bool, len(configs))

	for _, rc := range configs {
		shownPrefix := redact.URL(rc.Prefix)
		if rc.Name == "" {
			return RoutingTable{}, fmt.Errorf("route with prefix %q: name must not be empty", shownPrefix)
		}
		if rc.Prefix == "" {
			return RoutingTable{}, fmt.Errorf("route %q: prefix must not be empty", rc.Name)
		}
		if !strings.HasPrefix(rc.Prefix, "/") {
			return RoutingTable{}, fmt.Errorf("route %q: prefix %q must start with /", rc.Name, shownPrefix)
		}
		if strings.ContainsFunc(rc.Prefix, unicode.IsControl) {
			return RoutingTable{}, fmt.Errorf("route %q: prefix %q must not contain control characters", rc.Name, shownPrefix)
		}
		if seenPrefixes[rc.Prefix] {
			return RoutingTable{}, fmt.Errorf("route %q: duplicate prefix %q", rc.Name, shownPrefix)
		}
		seenPrefixes[rc.Prefix] = true
		if seenNames[rc.Name] {
			return RoutingTable{}, fmt.Errorf("route with prefix %q: duplicate name %q", shownPrefix, rc.Name)
		}
		seenNames[rc.Name] = true

		upstream, err := url.Parse(rc.Location)
		if err != nil {
			return RoutingTable{}, fmt.Errorf("route %q: parsing location: %w", rc.Name, redact.Error(rc.Location, err))
		}

		if upstream.Scheme == "" || upstream.Host == "" {
			return RoutingTable{}, fmt.Errorf("route %q: location %q must be an absolute URL such as http://host:port/path", rc.Name, redact.URL(rc.Location))
		}

		if rc.ProxyUpstreamTimeout < 0 {
			return RoutingTable{}, fmt.Errorf("route %q: proxy_upstream_timeout %s must not be negative", rc.Name, rc.ProxyUpstreamTimeout)
		}

		if rc.ProxyRetryAttempts < 0 {
			return RoutingTable{}, fmt.Errorf("route %q: proxy_retry_attempts %d must not be negative", rc.Name, rc.ProxyRetryAttempts)
		}

		if rc.ProxyRetryBaseDelay < 0 {
			return RoutingTable{}, fmt.Errorf("route %q: proxy_retry_base_delay %s must not be negative", rc.Name, rc.ProxyRetryBaseDelay)
		}

		if rc.ProxyBreakerFailureThreshold < 0 {
			return RoutingTable{}, fmt.Errorf("route %q: proxy_breaker_failure_threshold %d must not be negative", rc.Name, rc.ProxyBreakerFailureThreshold)
		}

		if rc.ProxyBreakerOpenDuration < 0 {
			return RoutingTable{}, fmt.Errorf("route %q: proxy_breaker_open_duration %s must not be negative", rc.Name, rc.ProxyBreakerOpenDuration)
		}

		settings := effectiveSettings(rc)
		routeBreaker, err := newBreaker(settings.breakerFailureThreshold, settings.breakerOpenDuration, logBreakerChange(rc.Name))
		if err != nil {
			return RoutingTable{}, fmt.Errorf("route %q: building breaker: %w", rc.Name, err)
		}
		proxy, err := buildProxy(rc, upstream, settings, routeBreaker)
		if err != nil {
			return RoutingTable{}, fmt.Errorf("route %q: building proxy: %w", rc.Name, err)
		}
		table.routes = append(table.routes, Route{
			Name:     rc.Name,
			Prefix:   rc.Prefix,
			Upstream: upstream,
			Proxy:    proxy,
			settings: settings,
			breaker:  routeBreaker,
		})
	}

	table.inConfigOrder = slices.Clone(table.routes)
	slices.SortFunc(table.routes, func(a, b Route) int {
		return cmp.Compare(len(b.Prefix), len(a.Prefix))
	})

	return table, nil
}

type routeSettings struct {
	upstreamTimeout         time.Duration
	retryAttempts           int
	retryBaseDelay          time.Duration
	breakerFailureThreshold int
	breakerOpenDuration     time.Duration
}

func effectiveSettings(rc config.RoutesConfig) routeSettings {
	return routeSettings{
		upstreamTimeout:         cmp.Or(rc.ProxyUpstreamTimeout, 10*time.Second),
		retryAttempts:           cmp.Or(rc.ProxyRetryAttempts, 2),
		retryBaseDelay:          cmp.Or(rc.ProxyRetryBaseDelay, 100*time.Millisecond),
		breakerFailureThreshold: cmp.Or(rc.ProxyBreakerFailureThreshold, 5),
		breakerOpenDuration:     cmp.Or(rc.ProxyBreakerOpenDuration, 30*time.Second),
	}
}
