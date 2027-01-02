package gate

import (
	"testing"

	"github.com/goccy/go-yaml"

	"github.com/mihavo/gct/internal/config"
)

func TestBuildRoutingTableRejectsBadNamesAndPrefixes(t *testing.T) {
	route := func(name, prefix string) config.RoutesConfig {
		return config.RoutesConfig{Name: name, Prefix: prefix, Location: "http://127.0.0.1:9"}
	}
	tests := []struct {
		name    string
		routes  []config.RoutesConfig
		wantErr string
	}{
		{
			name:    "empty name on the first route",
			routes:  []config.RoutesConfig{route("", "/users"), route("orders", "/orders")},
			wantErr: `route with prefix "/users": name must not be empty`,
		},
		{
			name:    "empty name on the last route",
			routes:  []config.RoutesConfig{route("users", "/users"), route("orders", "/orders"), route("", "/billing")},
			wantErr: `route with prefix "/billing": name must not be empty`,
		},
		{
			name:    "duplicate name on adjacent routes",
			routes:  []config.RoutesConfig{route("users", "/users"), route("orders", "/orders"), route("orders", "/orders/v2")},
			wantErr: `route with prefix "/orders/v2": duplicate name "orders"`,
		},
		{
			name:    "duplicate name on the first and last routes",
			routes:  []config.RoutesConfig{route("users", "/users"), route("orders", "/orders"), route("billing", "/billing"), route("users", "/accounts")},
			wantErr: `route with prefix "/accounts": duplicate name "users"`,
		},
		{
			name:    "duplicate prefix on the first and last routes",
			routes:  []config.RoutesConfig{route("users", "/users"), route("orders", "/orders"), route("accounts", "/users")},
			wantErr: `route "accounts": duplicate prefix "/users"`,
		},
		{
			name:    "empty name and duplicate prefix",
			routes:  []config.RoutesConfig{route("users", "/users"), route("", "/users")},
			wantErr: `route with prefix "/users": name must not be empty`,
		},
		{
			name:    "duplicate name and prefix",
			routes:  []config.RoutesConfig{route("users", "/users"), route("orders", "/orders"), route("users", "/users")},
			wantErr: `route "users": duplicate prefix "/users"`,
		},
		{
			name:    "empty prefix",
			routes:  []config.RoutesConfig{route("users", "/users"), route("orders", "")},
			wantErr: `route "orders": prefix must not be empty`,
		},
		{
			name:    "prefix without a slash",
			routes:  []config.RoutesConfig{route("users", "users"), route("orders", "/orders")},
			wantErr: `route "users": prefix "users" must start with /`,
		},
		{
			name:    "prefix with a space before the slash",
			routes:  []config.RoutesConfig{route("users", " /users")},
			wantErr: `route "users": prefix " /users" must start with /`,
		},
		{
			name:    "line break in the prefix",
			routes:  []config.RoutesConfig{route("users", "/users\n")},
			wantErr: `route "users": prefix "/users\n" must not contain control characters`,
		},
		{
			name:    "other control characters in the prefix",
			routes:  []config.RoutesConfig{route("users", "/a\tb\x00\x1b[31m\x7f\u0085")},
			wantErr: `route "users": prefix "/a\tb\x00\x1b[31m\x7f\u0085" must not contain control characters`,
		},
		{
			name:    "location as the prefix",
			routes:  []config.RoutesConfig{route("users", "http://user:s3cret@host:8081")},
			wantErr: `route "users": prefix "http://user:***@host:8081" must start with /`,
		},
		{
			name:    "location as the prefix without a name",
			routes:  []config.RoutesConfig{route("", "http://user:s3cret@host:8081")},
			wantErr: `route with prefix "http://user:***@host:8081": name must not be empty`,
		},
		{
			name:    "location without a scheme as the prefix with a line break",
			routes:  []config.RoutesConfig{route("users", "//user:s3cret@host\n")},
			wantErr: `route "users": prefix "//user:***@host\n" must not contain control characters`,
		},
		{
			name:    "location without a scheme as a duplicate prefix",
			routes:  []config.RoutesConfig{route("users", "//user:s3cret@host"), route("orders", "//user:s3cret@host")},
			wantErr: `route "orders": duplicate prefix "//user:***@host"`,
		},
		{
			name:    "location without a scheme as the prefix with a duplicate name",
			routes:  []config.RoutesConfig{route("users", "/users"), route("users", "//user:s3cret@host")},
			wantErr: `route with prefix "//user:***@host": duplicate name "users"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table, err := buildRoutingTable(tt.routes)
			if err == nil {
				t.Fatalf("buildRoutingTable() error = nil, want %q", tt.wantErr)
			}
			if err.Error() != tt.wantErr {
				t.Fatalf("error = %q, want %q", err.Error(), tt.wantErr)
			}
			if len(table.routes) != 0 {
				t.Errorf("table has %d routes after an error, want 0", len(table.routes))
			}
		})
	}
}

func TestBuildRoutingTableRejectsARouteWithoutANameInYAML(t *testing.T) {
	tests := []struct {
		name string
		key  string
	}{
		{name: "key missing"},
		{name: "empty string", key: "    name: \"\"\n"},
		{name: "no value", key: "    name:\n"},
		{name: "null", key: "    name: null\n"},
		{name: "tilde", key: "    name: ~\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cfg config.GateConfig
			doc := "routes:\n" +
				"  - prefix: /users\n    location: http://127.0.0.1:9\n    name: users\n" +
				"  - prefix: /orders\n    location: http://127.0.0.1:9\n" + tt.key
			if err := yaml.Unmarshal([]byte(doc), &cfg); err != nil {
				t.Fatalf("yaml.Unmarshal() error = %v", err)
			}

			_, err := buildRoutingTable(cfg.Routes)
			want := `route with prefix "/orders": name must not be empty`
			if err == nil {
				t.Fatalf("buildRoutingTable() error = nil, want %q", want)
			}
			if err.Error() != want {
				t.Fatalf("error = %q, want %q", err.Error(), want)
			}
		})
	}
}
