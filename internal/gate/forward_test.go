package gate

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/mihavo/gct/internal/config"
)

func newEchoUpstream(t *testing.T, name string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen-Path", r.URL.Path)
		w.Header().Set("X-Seen-Escaped-Path", r.URL.EscapedPath())
		w.Header().Set("X-Seen-Query", r.URL.RawQuery)
		w.Header().Set("X-Seen-Prefix", r.Header.Get("X-Forwarded-Prefix"))
		w.Header().Set("X-Seen-Forwarded-For", r.Header.Get("X-Forwarded-For"))
		w.Header().Set("X-Seen-Request-Id", r.Header.Get("X-Request-Id"))
		io.WriteString(w, name)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestForwardKeepsEncodedSlashes(t *testing.T) {
	auth := newEchoUpstream(t, "auth")
	service1 := newEchoUpstream(t, "service1")

	table, err := buildRoutingTable([]config.RoutesConfig{
		{Name: "auth", Prefix: "/auth", Location: auth.URL},
		{Name: "service1", Prefix: "/service1", Location: service1.URL + "/v1"},
	})
	if err != nil {
		t.Fatalf("building routing table: %v", err)
	}
	h := (&LoggingMiddleware{}).Process(&Handler{Routes: &table})

	tests := []struct {
		name        string
		target      string
		wantPath    string
		wantEscaped string
	}{
		{"encoded slash in a segment", "/auth/files/a%2Fb", "/files/a/b", "/files/a%2Fb"},
		{"encoded slash with an upstream base path", "/service1/items/a%2Fb", "/v1/items/a/b", "/v1/items/a%2Fb"},
		{"other escapes survive", "/auth/files/a%20b", "/files/a b", "/files/a%20b"},
		{"plain path unchanged", "/auth/login", "/login", "/login"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.target, nil))

			res := rec.Result()
			if res.StatusCode != http.StatusOK {
				t.Fatalf("GET %s status = %d, want 200", tt.target, res.StatusCode)
			}
			if got := res.Header.Get("X-Seen-Path"); got != tt.wantPath {
				t.Errorf("GET %s upstream path = %q, want %q", tt.target, got, tt.wantPath)
			}
			if got := res.Header.Get("X-Seen-Escaped-Path"); got != tt.wantEscaped {
				t.Errorf("GET %s upstream escaped path = %q, want %q", tt.target, got, tt.wantEscaped)
			}
		})
	}
}

func TestForwardTakesTheAcceptedPrefixesAsWritten(t *testing.T) {
	routes := []config.RoutesConfig{
		{Name: "rest", Prefix: "/", Location: newEchoUpstream(t, "rest").URL},
		{Name: "orders", Prefix: "/orders/", Location: newEchoUpstream(t, "orders").URL},
		{Name: "cafe", Prefix: "/caf\u00e9", Location: newEchoUpstream(t, "cafe").URL + "/v1"},
		{Name: "slashes", Prefix: "//", Location: newEchoUpstream(t, "slashes").URL},
	}
	table, err := buildRoutingTable(routes)
	if err != nil {
		t.Fatalf("building routing table: %v", err)
	}
	h := &Handler{Routes: &table}

	for _, tt := range []struct {
		target, wantRoute, wantEscaped, wantPrefix string
	}{
		{"/", "rest", "/", "/"},
		{"/billing/a%2Fb", "rest", "/billing/a%2Fb", "/"},
		{"/orders", "rest", "/orders", "/"},
		{"/orders/", "orders", "/", "/orders/"},
		{"/orders/42/a%2Fb", "orders", "/42/a%2Fb", "/orders/"},
		{"/caf%C3%A9/menu", "cafe", "/v1/menu", "/caf\u00e9"},
		{"//billing", "slashes", "/billing", "//"},
	} {
		t.Run(tt.target, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			target, err := url.ParseRequestURI(tt.target)
			if err != nil {
				t.Fatalf("parsing the target: %v", err)
			}
			req.URL = target
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK || rec.Body.String() != tt.wantRoute {
				t.Fatalf("answer = %d %q, want 200 from %q", rec.Code, rec.Body.String(), tt.wantRoute)
			}
			if got := rec.Header().Get("X-Seen-Escaped-Path"); got != tt.wantEscaped {
				t.Errorf("upstream path = %q, want %q", got, tt.wantEscaped)
			}
			if got := rec.Header().Get("X-Seen-Prefix"); got != tt.wantPrefix {
				t.Errorf("X-Forwarded-Prefix = %q, want %q", got, tt.wantPrefix)
			}
		})
	}
}

func TestForward(t *testing.T) {
	auth := newEchoUpstream(t, "auth")
	service1 := newEchoUpstream(t, "service1")

	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()

	table, err := buildRoutingTable([]config.RoutesConfig{
		{Name: "auth", Prefix: "/auth", Location: auth.URL},
		{Name: "service1", Prefix: "/service1", Location: service1.URL + "/v1"},
		{Name: "dead", Prefix: "/dead", Location: deadURL},
	})
	if err != nil {
		t.Fatalf("building routing table: %v", err)
	}
	logger := LoggingMiddleware{}
	h := logger.Process(&Handler{Routes: &table})

	tests := []struct {
		name       string
		target     string
		header     map[string]string
		wantStatus int
		wantBody   string
		wantPath   string
		wantQuery  string
		wantPrefix string
	}{
		{name: "deeper path", target: "/auth/login", wantStatus: http.StatusOK, wantBody: "auth", wantPath: "/login", wantPrefix: "/auth"},
		{name: "exact prefix", target: "/auth", wantStatus: http.StatusOK, wantBody: "auth", wantPath: "/", wantPrefix: "/auth"},
		{name: "prefix with trailing slash", target: "/auth/", wantStatus: http.StatusOK, wantBody: "auth", wantPath: "/", wantPrefix: "/auth"},
		{name: "query kept", target: "/auth/login?user=1&next=%2Fhome", wantStatus: http.StatusOK, wantBody: "auth", wantPath: "/login", wantQuery: "user=1&next=%2Fhome", wantPrefix: "/auth"},
		{name: "upstream base path", target: "/service1/items/42", wantStatus: http.StatusOK, wantBody: "service1", wantPath: "/v1/items/42", wantPrefix: "/service1"},
		{name: "client prefix header replaced", target: "/auth/login", header: map[string]string{"X-Forwarded-Prefix": "/evil"}, wantStatus: http.StatusOK, wantBody: "auth", wantPath: "/login", wantPrefix: "/auth"},
		{name: "unknown path", target: "/billing", wantStatus: http.StatusNotFound},
		{name: "upstream down", target: "/dead/ping", wantStatus: http.StatusBadGateway},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			for k, v := range tt.header {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			res := rec.Result()
			if res.StatusCode != tt.wantStatus {
				t.Fatalf("GET %s status = %d, want %d", tt.target, res.StatusCode, tt.wantStatus)
			}
			if tt.wantStatus != http.StatusOK {
				return
			}
			if got := rec.Body.String(); got != tt.wantBody {
				t.Errorf("GET %s reached %q, want %q", tt.target, got, tt.wantBody)
			}
			if got := res.Header.Get("X-Seen-Path"); got != tt.wantPath {
				t.Errorf("GET %s upstream path = %q, want %q", tt.target, got, tt.wantPath)
			}
			if got := res.Header.Get("X-Seen-Query"); got != tt.wantQuery {
				t.Errorf("GET %s upstream query = %q, want %q", tt.target, got, tt.wantQuery)
			}
			if got := res.Header.Get("X-Seen-Prefix"); got != tt.wantPrefix {
				t.Errorf("GET %s upstream X-Forwarded-Prefix = %q, want %q", tt.target, got, tt.wantPrefix)
			}
			if got := res.Header.Get("X-Seen-Forwarded-For"); got == "" {
				t.Errorf("GET %s upstream X-Forwarded-For is empty", tt.target)
			}
			if got := res.Header.Get("X-Seen-Request-Id"); got == "" {
				t.Errorf("GET %s upstream X-Request-Id is empty", tt.target)
			}
		})
	}
}

func TestForwardJoinsTheLocationPath(t *testing.T) {
	type seen struct {
		uri, host string
		header    http.Header
	}
	var got seen
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = seen{uri: r.RequestURI, host: r.Host, header: r.Header.Clone()}
	}))
	t.Cleanup(upstream.Close)

	for _, tt := range []struct {
		prefix, location, target, want string
	}{
		{"/users", "/api/users", "/users", "/api/users"},
		{"/users", "/api/users", "/users/", "/api/users/"},
		{"/users", "/api/users", "/users/1", "/api/users/1"},
		{"/users", "/api/users", "/users/1/", "/api/users/1/"},
		{"/users", "/api/", "/users", "/api/"},
		{"/users", "/api/", "/users/", "/api/"},
		{"/users", "/api/", "/users/1", "/api/1"},
		{"/users", "", "/users", "/"},
		{"/users", "", "/users/", "/"},
		{"/users", "", "/users/1", "/1"},
		{"/users", "/", "/users", "/"},
		{"/users", "/", "/users/", "/"},
		{"/users", "/", "/users/1", "/1"},
		{"/users/", "/api/users", "/users/", "/api/users"},
		{"/users/", "/api/users", "/users/1", "/api/users/1"},
		{"/", "/api", "/", "/api"},
		{"/", "/api", "/users", "/api/users"},
		{"/users", "/api/users", "/users?a=b", "/api/users?a=b"},
		{"/users", "/api/users?x=1", "/users", "/api/users?x=1"},
		{"/users", "/api/users?x=1", "/users?a=b", "/api/users?x=1&a=b"},
		{"/users", "/api/users?x=1", "/users/1?a=b", "/api/users/1?x=1&a=b"},
		{"/users", "?x=1", "/users?a=b", "/?x=1&a=b"},
		{"/users", "/api%2Fv1/users", "/users", "/api%2Fv1/users"},
		{"/users", "/api%2Fv1/users", "/users/a%2Fb", "/api%2Fv1/users/a%2Fb"},
		{"/users", "/api%2F", "/users", "/api%2F"},
		{"/users", "/api/users", "/users/a%2Fb", "/api/users/a%2Fb"},
		{"/users", "/api/users", "/users/%2F", "/api/users/%2F"},
		{"/a b", "/api", "/a%20b", "/api"},
		{"/a/b", "/api", "/a%2Fb", "/api"},
	} {
		t.Run(tt.prefix+" to "+tt.location+" for "+tt.target, func(t *testing.T) {
			table, err := buildRoutingTable([]config.RoutesConfig{
				{Name: "users", Prefix: tt.prefix, Location: upstream.URL + tt.location},
			})
			if err != nil {
				t.Fatalf("building routing table: %v", err)
			}
			got = seen{}
			rec := httptest.NewRecorder()

			(&Handler{Routes: &table}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.target, nil))

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want 200", tt.target, rec.Code)
			}
			if got.uri != tt.want {
				t.Errorf("GET %s upstream request = %q, want %q", tt.target, got.uri, tt.want)
			}
			if want := upstream.Listener.Addr().String(); got.host != want {
				t.Errorf("GET %s upstream Host = %q, want %q", tt.target, got.host, want)
			}
			for header, want := range map[string]string{
				"X-Forwarded-Prefix": tt.prefix,
				"X-Forwarded-Host":   "example.com",
				"X-Forwarded-Proto":  "http",
				"X-Forwarded-For":    "192.0.2.1",
			} {
				if value := got.header.Get(header); value != want {
					t.Errorf("GET %s upstream %s = %q, want %q", tt.target, header, value, want)
				}
			}
		})
	}
}

func TestForwardRequestsDoNotChangeTheRoutesLocation(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, r.RequestURI)
	}))
	t.Cleanup(upstream.Close)

	location := upstream.URL + "/api%2Fv1/users?x=1"
	table, err := buildRoutingTable([]config.RoutesConfig{
		{Name: "users", Prefix: "/users", Location: location},
		{Name: "people", Prefix: "/people", Location: location},
	})
	if err != nil {
		t.Fatalf("building routing table: %v", err)
	}
	h := &Handler{Routes: &table}

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 5 {
				for _, tt := range []struct{ target, want string }{
					{"/users?a=b", "/api%2Fv1/users?x=1&a=b"},
					{"/people?c=d", "/api%2Fv1/users?x=1&c=d"},
					{"/users/", "/api%2Fv1/users/?x=1"},
					{"/users//1", "/api%2Fv1/users//1?x=1"},
					{"/people/1/../2/.", "/api%2Fv1/users/1/../2/.?x=1"},
					{"/users", "/api%2Fv1/users?x=1"},
				} {
					rec := httptest.NewRecorder()
					h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.target, nil))
					if rec.Code != http.StatusOK || rec.Body.String() != tt.want {
						t.Errorf("GET %s = %d, upstream request %q, want 200 and %q", tt.target, rec.Code, rec.Body.String(), tt.want)
					}
				}
			}
		})
	}
	wg.Wait()

	for _, route := range table.routes {
		if got := route.Upstream.String(); got != location {
			t.Errorf("route %q location after the requests = %q, want %q", route.Name, got, location)
		}
	}
}
