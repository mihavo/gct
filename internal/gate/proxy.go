package gate

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"uuid"

	"github.com/mihavo/gct/internal/config"
	appjson "github.com/mihavo/gct/internal/core/json"
	"github.com/mihavo/gct/internal/redact"
)

func buildProxy(rc config.RoutesConfig, upstream *url.URL, settings routeSettings, routeBreaker *breaker) (*httputil.ReverseProxy, error) {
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
			pr.Out.URL.Path = strings.TrimPrefix(pr.In.URL.Path, rc.Prefix)
			pr.Out.URL.RawPath = strings.TrimPrefix(pr.In.URL.RawPath, rc.Prefix)
			nothingLeft := pr.Out.URL.Path == ""
			pr.SetURL(upstream)
			if nothingLeft && upstream.Path != "" {
				pr.Out.URL.Path = upstream.Path
				pr.Out.URL.RawPath = upstream.RawPath
			}
			pr.Out.Header.Set("X-Forwarded-Prefix", rc.Prefix)

			if requestUUID, ok := pr.In.Context().Value(RequestID{}).(uuid.UUID); ok {
				pr.Out.Header.Set(requestIDHeader, requestUUID.String())
			}
			clientID, ok := pr.In.Context().Value(ClientID{}).(string)
			if ok {
				pr.Out.Header.Set("X-Client-Id", clientID)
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
				log.Error("upstream request failed", "route", rc.Name, "upstream", shownUpstream, "err", redact.Error(upstreamURL, err))
				appjson.WriteError(w, "service unavailable", http.StatusBadGateway)
				return
			}
			if netError.Timeout() {
				log.Warn("upstream timed out", "route", rc.Name, "upstream", shownUpstream, "timeout", settings.upstreamTimeout, "err", redact.Error(upstreamURL, err))
				appjson.WriteError(w, "upstream timed out", http.StatusGatewayTimeout)
				return
			}
			log.Error("upstream unreachable", "route", rc.Name, "upstream", shownUpstream, "err", redact.Error(upstreamURL, err))
			appjson.WriteError(w, "service unavailable", http.StatusBadGateway)
		},
		Transport: &breakerTransport{
			next:    &retryTransport{transport: transport, attempts: settings.retryAttempts, baseDelay: settings.retryBaseDelay},
			breaker: routeBreaker,
		},
	}, nil
}
