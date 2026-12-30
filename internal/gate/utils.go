package gate

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"
	"uuid"

	"github.com/mihavo/gct/internal/config"
	appjson "github.com/mihavo/gct/internal/core/json"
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

func buildProxy(config config.RoutesConfig, upstream *url.URL, settings routeSettings, routeBreaker *breaker) (*httputil.ReverseProxy, error) {
	retryAfter := retryAfterSeconds(settings.breakerOpenDuration)
	upstreamURL := upstream.String()
	shownUpstream := redact.URL(upstreamURL)
	transport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("http.DefaultTransport is %T, want *http.Transport", http.DefaultTransport)
	}
	transport = transport.Clone()
	transport.ResponseHeaderTimeout = settings.upstreamTimeout
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Path = strings.TrimPrefix(pr.In.URL.Path, config.Prefix)
			pr.Out.URL.RawPath = strings.TrimPrefix(pr.In.URL.RawPath, config.Prefix)
			nothingLeft := pr.Out.URL.Path == ""
			pr.SetURL(upstream)
			if nothingLeft && upstream.Path != "" {
				pr.Out.URL.Path = upstream.Path
				pr.Out.URL.RawPath = upstream.RawPath
			}
			pr.Out.Header.Set("X-Forwarded-Prefix", config.Prefix)

			if requestUUID, ok := pr.In.Context().Value(RequestID{}).(uuid.UUID); ok {
				pr.Out.Header.Set(requestIDHeader, requestUUID.String())
			}
			clientId, ok := pr.In.Context().Value(ClientId{}).(string)
			if ok {
				pr.Out.Header.Set("X-Client-Id", clientId)
			} else {
				pr.Out.Header.Del("X-Client-Id")
			}
			pr.Out.Header.Del(AuthKeyHeader)
			pr.Out.Header.Del("Authorization")
			pr.SetXForwarded()
		},
		ModifyResponse: func(res *http.Response) error {
			if res.StatusCode == http.StatusSwitchingProtocols {
				return errSwitchingProtocols
			}
			delete(res.Trailer, requestIDHeader)
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log := slog.Default()
			if requestID, ok := r.Context().Value(RequestID{}).(uuid.UUID); ok {
				log = log.With("RequestID", requestID)
			}
			if errors.Is(err, errBreakerOpen) {
				w.Header().Set("Retry-After", retryAfter)
				appjson.WriteError(w, "service unavailable", http.StatusServiceUnavailable)
				return
			}
			var netError net.Error
			if !errors.As(err, &netError) {
				log.Error("upstream request failed", "route", config.Name, "upstream", shownUpstream, "err", redact.Error(upstreamURL, err))
				appjson.WriteError(w, "service unavailable", http.StatusBadGateway)
				return
			}
			if netError.Timeout() {
				log.Warn("upstream timed out", "route", config.Name, "upstream", shownUpstream, "timeout", settings.upstreamTimeout, "err", redact.Error(upstreamURL, err))
				appjson.WriteError(w, "upstream timed out", http.StatusGatewayTimeout)
				return
			}
			log.Error("upstream unreachable", "route", config.Name, "upstream", shownUpstream, "err", redact.Error(upstreamURL, err))
			appjson.WriteError(w, "service unavailable", http.StatusBadGateway)
		},
		Transport: &breakerTransport{
			next:    &retryTransport{transport: transport, attempts: settings.retryAttempts, baseDelay: settings.retryBaseDelay},
			breaker: routeBreaker,
		},
	}, nil
}

func RequireEnv(keys ...string) (map[string]string, error) {
	vals := make(map[string]string, len(keys))
	var missing []string

	for _, k := range keys {
		v, ok := os.LookupEnv(k)
		if !ok {
			missing = append(missing, k)
			continue
		}
		vals[k] = v
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("missing env vars: %s", strings.Join(missing, ", "))
	}
	return vals, nil
}
