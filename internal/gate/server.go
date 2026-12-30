package gate

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/http/httputil"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/mihavo/gct/internal/config"
	appjson "github.com/mihavo/gct/internal/core/json"
	"github.com/mihavo/gct/internal/redact"
	"github.com/redis/go-redis/v9"
)

type Gate struct {
	Config       config.GateConfig
	Server       *http.Server
	StatusServer *http.Server
}

type Handler struct {
	Routes *RoutingTable
	health *healthPoller
}

type ResponseWriterWithCode struct {
	code        int
	headersSent bool
	requestID   string
	http.ResponseWriter
}

type RequestID struct {
}

type ClientId struct {
}

type RoutingTable struct {
	routes        []Route
	inConfigOrder []Route
}

type Route struct {
	Name     string
	Prefix   string
	Upstream *url.URL
	Proxy    *httputil.ReverseProxy
	settings routeSettings
	breaker  *breaker
}

type retryTransport struct {
	transport http.RoundTripper
	attempts  int
	baseDelay time.Duration
}

func NewGate(ctx context.Context, redisClient *redis.Client, gateConfig config.GateConfig) (*Gate, error) {

	if len(gateConfig.Routes) == 0 {
		return nil, errors.New("no routes declared")
	}

	if err := gateConfig.CheckStatusServer(); err != nil {
		return nil, err
	}
	if gateConfig.StatusServer != nil && gateConfig.StatusServer.Port == gateConfig.Server.Port {
		return nil, fmt.Errorf("server.port and status_server.port are both %d, but they must differ", gateConfig.Server.Port)
	}
	if err := checkPlainHTTP(gateConfig); err != nil {
		return nil, err
	}

	routes, err := buildRoutingTable(gateConfig.Routes)
	if err != nil {
		return nil, err
	}

	poller, err := newHealthPoller(gateConfig)
	if err != nil {
		return nil, err
	}

	var handler http.Handler = NewHanlder(&routes, poller)

	limiter, err := NewLimiter(ctx, redisClient, gateConfig.Limiter)

	if err != nil {
		return nil, err
	}

	jwksURL, err := url.JoinPath(gateConfig.IssuerURL, JWKSPath)
	if err != nil {
		return nil, fmt.Errorf("parsing issuer_url: %w", redact.Error(gateConfig.IssuerURL, err))
	}

	noErrorOnFirstFetch := false
	keyfnc, err := keyfunc.NewDefaultOverrideCtx(ctx, []string{
		jwksURL,
	}, keyfunc.Override{
		RefreshInterval:           time.Duration(gateConfig.JWKSRefreshIntervalMinutes) * time.Minute,
		NoErrorReturnFirstHTTPReq: &noErrorOnFirstFetch,
		RefreshErrorHandlerFunc:   logRefreshError(gateConfig.IssuerURL),
	})

	if err != nil {
		return nil, redact.ErrorOfRewritten(gateConfig.IssuerURL, jwksURL, err)
	}

	handler = Chain(handler,
		&LoggingMiddleware{},
		&RecoveryMiddleware{},
		&AuthMiddleware{keyfnc: keyfnc},
		&LimiterMiddleware{limiter: limiter})

	server := http.Server{
		Addr:    net.JoinHostPort(gateConfig.Server.ListenAddress, strconv.Itoa(gateConfig.Server.Port)),
		Handler: handler,
	}

	var statusServer *http.Server
	if gateConfig.StatusServer != nil {
		statusServer = newStatusServer(*gateConfig.StatusServer, newStatusHandler(&routes, poller, gateConfig.Limiter))
	}

	go poller.Run(ctx)

	return &Gate{
		Config:       gateConfig,
		Server:       &server,
		StatusServer: statusServer,
	}, nil
}

func checkPlainHTTP(gateConfig config.GateConfig) error {
	const refusal = "%s.enable_ssl is true, but the gate serves plain HTTP only: set it to false and put a proxy with TLS in front of the gate"
	if gateConfig.Server.EnableSsl {
		return fmt.Errorf(refusal, "server")
	}
	if gateConfig.StatusServer != nil && gateConfig.StatusServer.EnableSsl {
		return fmt.Errorf(refusal, "status_server")
	}
	return nil
}

func (g *Gate) LogValue() slog.Value {
	type plainGate Gate
	shown := plainGate(*g)
	shown.Config = g.Config.WithoutPasswords()
	return slog.AnyValue(&shown)
}

func logRefreshError(issuerURL string) func(jwksURL string) func(ctx context.Context, err error) {
	return func(jwksURL string) func(ctx context.Context, err error) {
		return func(ctx context.Context, err error) {
			slog.Default().ErrorContext(ctx, "Failed to refresh HTTP JWK Set from remote HTTP resource.",
				"error", redact.ErrorOfRewritten(issuerURL, jwksURL, err),
				"url", redact.URLOfRewritten(issuerURL, jwksURL),
			)
		}
	}
}

func NewHanlder(routes *RoutingTable, health *healthPoller) *Handler {
	return &Handler{
		Routes: routes,
		health: health,
	}
}
func (h *Handler) Lookup(path string) (Route, bool) {

	for _, route := range h.Routes.routes {
		prefix := route.Prefix
		if !strings.HasSuffix(prefix, "/") {
			prefix += "/"
		}
		if strings.HasPrefix(path, prefix) || path == route.Prefix {
			return route, true
		}
	}
	return Route{}, false
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route, ok := h.Lookup(r.URL.Path)
	if !ok {
		appjson.WriteError(w, fmt.Sprintf(ErrPathNotFound.Error(), r.URL.Path), http.StatusNotFound)
		return
	}
	if h.health != nil && h.health.Unhealthy(route.Name) {
		w.Header().Set("Retry-After", retryAfterSeconds(h.health.interval))
		appjson.WriteError(w, "service unavailable", http.StatusServiceUnavailable)
		return
	}
	route.Proxy.ServeHTTP(w, withoutUpgrade(r))
}

func withoutUpgrade(r *http.Request) *http.Request {
	if _, ok := r.Header["Upgrade"]; !ok {
		return r
	}
	plain := r.WithContext(r.Context())
	plain.Header = r.Header.Clone()
	plain.Header.Del("Upgrade")
	return plain
}

func (rw *ResponseWriterWithCode) WriteHeader(statusCode int) {
	if !rw.headersSent && statusCode >= http.StatusOK {
		rw.code = statusCode
		rw.headersSent = true
	}
	rw.Header().Set(requestIDHeader, rw.requestID)
	rw.ResponseWriter.WriteHeader(statusCode)
}

func (rw *ResponseWriterWithCode) Flush() {
	rw.headersSent = true
	_ = http.NewResponseController(rw.ResponseWriter).Flush()
}

func (rt *retryTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	switched := refuseSwitchingProtocols(r)
	attempts := 0
	delay := rt.baseDelay
	for {
		attempts++
		res, err := rt.transport.RoundTrip(r)
		if err == nil {
			return res, nil
		}
		if switched.Load() {
			return nil, errSwitchingProtocols
		}
		if !isRequestRetriable(r, err) {
			return res, err
		}
		if attempts > rt.attempts {
			return res, fmt.Errorf("max attempts (%v) exceeded: %w", rt.attempts, err)
		}
		timer := time.NewTimer(rand.N(delay))
		select {
		case <-timer.C:
		case <-r.Context().Done():
			timer.Stop()
			return nil, r.Context().Err()
		}
		delay *= 2
	}
}

func refuseSwitchingProtocols(r *http.Request) *atomic.Bool {
	switched := &atomic.Bool{}
	trace := httptrace.ContextClientTrace(r.Context())
	if trace == nil || trace.Got1xxResponse == nil {
		return switched
	}
	forward := trace.Got1xxResponse
	trace.Got1xxResponse = func(code int, header textproto.MIMEHeader) error {
		if code == http.StatusSwitchingProtocols {
			switched.Store(true)
			return errSwitchingProtocols
		}
		return forward(code, header)
	}
	return switched
}

func isRequestRetriable(r *http.Request, errReceived error) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if !errors.Is(errReceived, syscall.ECONNREFUSED) {
		return false
	}
	return r.Body == nil || r.Body == http.NoBody
}
