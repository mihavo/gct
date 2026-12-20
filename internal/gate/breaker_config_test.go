package gate

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/goccy/go-yaml"

	"github.com/mihavo/gct/internal/config"
)

func breakerConfigRoutes(threshold int, openDuration time.Duration) []config.RoutesConfig {
	return []config.RoutesConfig{
		{Name: "users", Prefix: "/users", Location: "http://127.0.0.1:9", ProxyBreakerFailureThreshold: 5, ProxyBreakerOpenDuration: 30 * time.Second},
		{Name: "orders", Prefix: "/orders", Location: "http://127.0.0.1:9", ProxyBreakerFailureThreshold: threshold, ProxyBreakerOpenDuration: openDuration},
		{Name: "billing", Prefix: "/billing", Location: "http://127.0.0.1:9"},
	}
}

func TestBuildRoutingTableRejectsNegativeBreakerSettings(t *testing.T) {
	tests := []struct {
		name         string
		threshold    int
		openDuration time.Duration
		wantErr      string
	}{
		{
			name:      "threshold of minus one",
			threshold: -1,
			wantErr:   `route "orders": proxy_breaker_failure_threshold -1 must not be negative`,
		},
		{
			name:      "most negative threshold",
			threshold: math.MinInt,
			wantErr:   `route "orders": proxy_breaker_failure_threshold -9223372036854775808 must not be negative`,
		},
		{
			name:         "negative threshold with a valid open duration",
			threshold:    -3,
			openDuration: 10 * time.Second,
			wantErr:      `route "orders": proxy_breaker_failure_threshold -3 must not be negative`,
		},
		{
			name:         "open duration of minus one and a half seconds",
			openDuration: -1500 * time.Millisecond,
			wantErr:      `route "orders": proxy_breaker_open_duration -1.5s must not be negative`,
		},
		{
			name:         "smallest negative open duration",
			openDuration: -time.Nanosecond,
			wantErr:      `route "orders": proxy_breaker_open_duration -1ns must not be negative`,
		},
		{
			name:         "negative open duration with a valid threshold",
			threshold:    3,
			openDuration: -30 * time.Second,
			wantErr:      `route "orders": proxy_breaker_open_duration -30s must not be negative`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table, err := buildRoutingTable(breakerConfigRoutes(tt.threshold, tt.openDuration))
			if err == nil {
				t.Fatalf("buildRoutingTable() error = nil, want %q", tt.wantErr)
			}
			if err.Error() != tt.wantErr {
				t.Fatalf("error = %q, want %q", err.Error(), tt.wantErr)
			}
			for _, other := range []string{"users", "billing"} {
				if strings.Contains(err.Error(), other) {
					t.Errorf("error %q names route %q, which is valid", err, other)
				}
			}
			if len(table.routes) != 0 {
				t.Errorf("table has %d routes after an error, want 0", len(table.routes))
			}
		})
	}
}

func TestBuildRoutingTableRejectsANegativeBreakerSettingOnTheFirstOrLastRoute(t *testing.T) {
	tests := []struct {
		name    string
		routes  []config.RoutesConfig
		wantErr string
	}{
		{
			name: "first route",
			routes: []config.RoutesConfig{
				{Name: "users", Prefix: "/users", Location: "http://127.0.0.1:9", ProxyBreakerFailureThreshold: -2},
				{Name: "orders", Prefix: "/orders", Location: "http://127.0.0.1:9"},
			},
			wantErr: `route "users": proxy_breaker_failure_threshold -2 must not be negative`,
		},
		{
			name: "last route",
			routes: []config.RoutesConfig{
				{Name: "users", Prefix: "/users", Location: "http://127.0.0.1:9"},
				{Name: "orders", Prefix: "/orders", Location: "http://127.0.0.1:9", ProxyBreakerOpenDuration: -time.Minute},
			},
			wantErr: `route "orders": proxy_breaker_open_duration -1m0s must not be negative`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := buildRoutingTable(tt.routes)
			if err == nil {
				t.Fatalf("buildRoutingTable() error = nil, want %q", tt.wantErr)
			}
			if err.Error() != tt.wantErr {
				t.Fatalf("error = %q, want %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestBuildRoutingTableRejectsBothNegativeBreakerSettings(t *testing.T) {
	_, err := buildRoutingTable(breakerConfigRoutes(-1, -time.Second))
	if err == nil {
		t.Fatal("buildRoutingTable() error = nil, want an error")
	}
	if !strings.Contains(err.Error(), `route "orders"`) {
		t.Errorf("error %q does not name the route", err)
	}
	if !strings.Contains(err.Error(), "proxy_breaker_") {
		t.Errorf("error %q does not name a breaker setting", err)
	}
}

func TestBuildRoutingTableAcceptsNonNegativeBreakerSettings(t *testing.T) {
	tests := []struct {
		name         string
		threshold    int
		openDuration time.Duration
	}{
		{name: "both omitted"},
		{name: "threshold omitted", openDuration: 10 * time.Second},
		{name: "open duration omitted", threshold: 3},
		{name: "smallest positive values", threshold: 1, openDuration: time.Nanosecond},
		{name: "typical values", threshold: 5, openDuration: 30 * time.Second},
		{name: "largest values", threshold: math.MaxInt, openDuration: time.Duration(math.MaxInt64)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table, err := buildRoutingTable(breakerConfigRoutes(tt.threshold, tt.openDuration))
			if err != nil {
				t.Fatalf("buildRoutingTable() error = %v, want nil", err)
			}
			if len(table.routes) != 3 {
				t.Fatalf("table has %d routes, want 3", len(table.routes))
			}
		})
	}
}

func TestBuildRoutingTableFromYAMLBreakerSettings(t *testing.T) {
	tests := []struct {
		name    string
		route   string
		wantErr string
	}{
		{
			name:  "keys omitted",
			route: "name: orders\nprefix: /orders\nlocation: http://127.0.0.1:9\n",
		},
		{
			name:  "keys set to zero",
			route: "name: orders\nprefix: /orders\nlocation: http://127.0.0.1:9\nproxy_breaker_failure_threshold: 0\nproxy_breaker_open_duration: 0s\n",
		},
		{
			name:  "keys set to positive values",
			route: "name: orders\nprefix: /orders\nlocation: http://127.0.0.1:9\nproxy_breaker_failure_threshold: 4\nproxy_breaker_open_duration: 1500ms\n",
		},
		{
			name:    "negative threshold",
			route:   "name: orders\nprefix: /orders\nlocation: http://127.0.0.1:9\nproxy_breaker_failure_threshold: -3\n",
			wantErr: `route "orders": proxy_breaker_failure_threshold -3 must not be negative`,
		},
		{
			name:    "negative open duration",
			route:   "name: orders\nprefix: /orders\nlocation: http://127.0.0.1:9\nproxy_breaker_open_duration: -2s\n",
			wantErr: `route "orders": proxy_breaker_open_duration -2s must not be negative`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var rc config.RoutesConfig
			if err := yaml.Unmarshal([]byte(tt.route), &rc); err != nil {
				t.Fatalf("yaml.Unmarshal() error = %v", err)
			}

			_, err := buildRoutingTable([]config.RoutesConfig{rc})
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("buildRoutingTable() error = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("buildRoutingTable() error = nil, want %q", tt.wantErr)
			}
			if err.Error() != tt.wantErr {
				t.Fatalf("error = %q, want %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestGateConfigFilesBuildARoutingTable(t *testing.T) {
	for _, path := range []string{
		filepath.Join("..", "..", "configs", "gate.yml"),
		filepath.Join("..", "..", "examples", "compose", "gate.yml"),
	} {
		t.Run(path, func(t *testing.T) {
			cfg, err := config.LoadYAML[config.GateConfig](path)
			if err != nil {
				t.Fatalf("LoadYAML() error = %v", err)
			}
			table, err := buildRoutingTable(cfg.Routes)
			if err != nil {
				t.Fatalf("buildRoutingTable() error = %v, want nil", err)
			}
			if len(table.routes) != 6 {
				t.Fatalf("table has %d routes, want 6", len(table.routes))
			}
		})
	}
}
