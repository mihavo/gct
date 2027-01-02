package gate

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mihavo/gct/internal/config"
)

func TestLookupWithTheRootPrefix(t *testing.T) {
	table, err := buildRoutingTable([]config.RoutesConfig{
		{Name: "rest", Prefix: "/", Location: "http://localhost:8081"},
		{Name: "users", Prefix: "/users", Location: "http://localhost:8082"},
		{Name: "orders", Prefix: "/orders/", Location: "http://localhost:8083"},
	})
	if err != nil {
		t.Fatalf("building routing table: %v", err)
	}
	h := &Handler{Routes: &table}

	for path, want := range map[string]string{
		"/":          "rest",
		"/billing":   "rest",
		"/users-old": "rest",
		"/orders":    "rest",
		"/orders/42": "orders",
		"/users":     "users",
		"/users/42":  "users",
	} {
		if route, ok := h.Lookup(path); !ok || route.Name != want {
			t.Errorf("Lookup(%q) = %q, %v, want %q", path, route.Name, ok, want)
		}
	}
}

func TestLookup(t *testing.T) {
	table, err := buildRoutingTable([]config.RoutesConfig{
		{Name: "auth", Prefix: "/auth", Location: "http://localhost:8081"},
		{Name: "auth-admin", Prefix: "/auth/admin", Location: "http://localhost:8083"},
		{Name: "service1", Prefix: "/service1", Location: "http://localhost:8082"},
	})
	if err != nil {
		t.Fatalf("building routing table: %v", err)
	}
	h := &Handler{Routes: &table}

	tests := []struct {
		name      string
		path      string
		wantRoute string
		wantOK    bool
	}{
		{name: "exact prefix", path: "/auth", wantRoute: "auth", wantOK: true},
		{name: "prefix with trailing slash", path: "/auth/", wantRoute: "auth", wantOK: true},
		{name: "deeper path", path: "/auth/login", wantRoute: "auth", wantOK: true},
		{name: "overlapping exact", path: "/auth/admin", wantRoute: "auth-admin", wantOK: true},
		{name: "overlapping deeper", path: "/auth/admin/users", wantRoute: "auth-admin", wantOK: true},
		{name: "other route", path: "/service1/items/42", wantRoute: "service1", wantOK: true},
		{name: "shared characters without boundary", path: "/authors", wantOK: false},
		{name: "hyphenated sibling", path: "/auth-legacy", wantOK: false},
		{name: "near miss on overlap", path: "/auth/administrators", wantRoute: "auth", wantOK: true},
		{name: "unknown path", path: "/billing", wantOK: false},
		{name: "root", path: "/", wantOK: false},
		{name: "empty path", path: "", wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			route, ok := h.Lookup(tt.path)
			if ok != tt.wantOK {
				t.Fatalf("Lookup(%q) ok = %v, want %v", tt.path, ok, tt.wantOK)
			}
			if route.Name != tt.wantRoute {
				t.Errorf("Lookup(%q) route = %q, want %q", tt.path, route.Name, tt.wantRoute)
			}
		})
	}
}

func TestNotFoundAnswerShowsThePathAsItIs(t *testing.T) {
	table, err := buildRoutingTable([]config.RoutesConfig{
		{Name: "auth", Prefix: "/auth", Location: "http://localhost:8081"},
	})
	if err != nil {
		t.Fatalf("building routing table: %v", err)
	}
	h := NewHandler(&table, nil)

	for _, tt := range []struct{ name, path, shown string }{
		{"string verb", "/a%sb", `/a%sb`},
		{"percent sign at the end", "/100%", `/100%`},
		{"several verbs", "/%d%v%%", `/%d%v%%`},
		{"indexed verb", "/%[2]s", `/%[2]s`},
		{"text of a formatting error", "/%!s(MISSING)", `/%!s(MISSING)`},
		{"quotes", `/say "hi"`, `/say \"hi\"`},
		{"backslash", `/a\b`, `/a\\b`},
		{"markup", "/<b>&", `/\u003cb\u003e\u0026`},
		{"line break", "/a\nb", `/a\nb`},
		{"invalid UTF-8", "/a\xffb", "/a\ufffdb"},
		{"other letters", "/καφές", `/καφές`},
		{"empty", "", ``},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.URL.Path = tt.path
			rec := breakerDo(h, req)

			if rec.Code != http.StatusNotFound {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
			}
			if got := rec.Result().Header.Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
			if want := `{"error":"Requested path ` + tt.shown + ` not found"}` + "\n"; rec.Body.String() != want {
				t.Errorf("body = %q, want %q", rec.Body, want)
			}
		})
	}
}
