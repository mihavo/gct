package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/goccy/go-yaml"
)

func TestGateConfigFilesCarryTheJWKSRefreshInterval(t *testing.T) {
	tests := []struct {
		path       string
		want       int
		wantIssuer string
	}{
		{filepath.Join("..", "..", "configs", "gate.yml"), 5, "http://localhost:9090"},
		{filepath.Join("..", "..", "examples", "compose", "gate.yml"), 1, "http://issuer:9090"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got, err := LoadYAML[GateConfig](tt.path)
			if err != nil {
				t.Fatalf("LoadYAML() error = %v", err)
			}
			if got.JWKSRefreshIntervalMinutes != tt.want {
				t.Fatalf("JWKSRefreshIntervalMinutes = %d, want %d", got.JWKSRefreshIntervalMinutes, tt.want)
			}
			if got.IssuerURL != tt.wantIssuer {
				t.Fatalf("IssuerURL = %q, want %q", got.IssuerURL, tt.wantIssuer)
			}
			if got.Server.Port != 8080 || len(got.Routes) != 6 {
				t.Fatalf("rest of the file did not load: port %d, %d routes", got.Server.Port, len(got.Routes))
			}
		})
	}
}

func TestIssuerConfigFilesCarryTheTokenExpirationDelay(t *testing.T) {
	tests := []struct {
		path string
		want int
	}{
		{filepath.Join("..", "..", "configs", "issuer.yml"), 60},
		{filepath.Join("..", "..", "examples", "compose", "issuer.yml"), 2},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got, err := LoadYAML[IssuerConfig](tt.path)
			if err != nil {
				t.Fatalf("LoadYAML() error = %v", err)
			}
			if got.TokenExpirationDelayMinutes != tt.want {
				t.Fatalf("TokenExpirationDelayMinutes = %d, want %d", got.TokenExpirationDelayMinutes, tt.want)
			}
			if got.Server.HealthProbeTimeout != 2*time.Second {
				t.Fatalf("HealthProbeTimeout = %v, want 2s", got.Server.HealthProbeTimeout)
			}
			if got.Server.Port != 9090 {
				t.Fatalf("rest of the file did not load: port %d", got.Server.Port)
			}
		})
	}
}

func TestGateConfigFilesCarryTheBreakerSettingsOnEveryRoute(t *testing.T) {
	names := []string{"users", "orders", "payments", "search", "inventory", "billing"}
	tests := []struct {
		path          string
		wantThreshold int
		wantOpen      time.Duration
	}{
		{filepath.Join("..", "..", "configs", "gate.yml"), 5, 30 * time.Second},
		{filepath.Join("..", "..", "examples", "compose", "gate.yml"), 3, 10 * time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got, err := LoadYAML[GateConfig](tt.path)
			if err != nil {
				t.Fatalf("LoadYAML() error = %v", err)
			}
			if len(got.Routes) != len(names) {
				t.Fatalf("%d routes, want %d", len(got.Routes), len(names))
			}
			for i, rc := range got.Routes {
				if rc.Name != names[i] {
					t.Errorf("route %d is %q, want %q", i, rc.Name, names[i])
				}
				if rc.ProxyBreakerFailureThreshold != tt.wantThreshold {
					t.Errorf("route %q: ProxyBreakerFailureThreshold = %d, want %d", rc.Name, rc.ProxyBreakerFailureThreshold, tt.wantThreshold)
				}
				if rc.ProxyBreakerOpenDuration != tt.wantOpen {
					t.Errorf("route %q: ProxyBreakerOpenDuration = %v, want %v", rc.Name, rc.ProxyBreakerOpenDuration, tt.wantOpen)
				}
			}
		})
	}
}

func TestRoutesConfigParsesTheBreakerSettings(t *testing.T) {
	tests := []struct {
		name          string
		yaml          string
		wantThreshold int
		wantOpen      time.Duration
	}{
		{
			name:          "milliseconds",
			yaml:          "name: orders\nproxy_breaker_failure_threshold: 7\nproxy_breaker_open_duration: 1500ms\n",
			wantThreshold: 7,
			wantOpen:      1500 * time.Millisecond,
		},
		{
			name:          "minutes and seconds",
			yaml:          "name: orders\nproxy_breaker_failure_threshold: 12\nproxy_breaker_open_duration: 1m30s\n",
			wantThreshold: 12,
			wantOpen:      90 * time.Second,
		},
		{
			name:          "quoted duration",
			yaml:          "name: orders\nproxy_breaker_failure_threshold: 1\nproxy_breaker_open_duration: \"45s\"\n",
			wantThreshold: 1,
			wantOpen:      45 * time.Second,
		},
		{
			name:          "negative values survive parsing",
			yaml:          "name: orders\nproxy_breaker_failure_threshold: -3\nproxy_breaker_open_duration: -2s\n",
			wantThreshold: -3,
			wantOpen:      -2 * time.Second,
		},
		{
			name: "omitted keys are zero",
			yaml: "name: orders\n",
		},
		{
			name: "explicit zero",
			yaml: "name: orders\nproxy_breaker_failure_threshold: 0\nproxy_breaker_open_duration: 0s\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got RoutesConfig
			if err := yaml.Unmarshal([]byte(tt.yaml), &got); err != nil {
				t.Fatalf("yaml.Unmarshal() error = %v", err)
			}
			if got.Name != "orders" {
				t.Fatalf("Name = %q, want %q", got.Name, "orders")
			}
			if got.ProxyBreakerFailureThreshold != tt.wantThreshold {
				t.Errorf("ProxyBreakerFailureThreshold = %d, want %d", got.ProxyBreakerFailureThreshold, tt.wantThreshold)
			}
			if got.ProxyBreakerOpenDuration != tt.wantOpen {
				t.Errorf("ProxyBreakerOpenDuration = %v, want %v", got.ProxyBreakerOpenDuration, tt.wantOpen)
			}
		})
	}
}

func TestBreakerSettingsDoNotLeakIntoOtherRouteFields(t *testing.T) {
	var got RoutesConfig
	src := "name: orders\nproxy_upstream_timeout: 3s\nproxy_retry_attempts: 2\nproxy_retry_base_delay: 50ms\nproxy_breaker_failure_threshold: 9\nproxy_breaker_open_duration: 20s\n"
	if err := yaml.Unmarshal([]byte(src), &got); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}
	want := RoutesConfig{
		Name:                         "orders",
		ProxyUpstreamTimeout:         3 * time.Second,
		ProxyRetryAttempts:           2,
		ProxyRetryBaseDelay:          50 * time.Millisecond,
		ProxyBreakerFailureThreshold: 9,
		ProxyBreakerOpenDuration:     20 * time.Second,
	}
	if got != want {
		t.Fatalf("RoutesConfig = %+v, want %+v", got, want)
	}
}

func TestLoadYAMLReadsTheBreakerSettingsFromAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gate.yml")
	src := "routes:\n  - name: a\n    prefix: /a\n    location: http://a:80\n    proxy_breaker_failure_threshold: 2\n    proxy_breaker_open_duration: 250ms\n  - name: b\n    prefix: /b\n    location: http://b:80\n"
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}

	got, err := LoadYAML[GateConfig](path)
	if err != nil {
		t.Fatalf("LoadYAML() error = %v", err)
	}
	if len(got.Routes) != 2 {
		t.Fatalf("%d routes, want 2", len(got.Routes))
	}
	if a := got.Routes[0]; a.ProxyBreakerFailureThreshold != 2 || a.ProxyBreakerOpenDuration != 250*time.Millisecond {
		t.Errorf("route a: threshold %d, open %v, want 2 and 250ms", a.ProxyBreakerFailureThreshold, a.ProxyBreakerOpenDuration)
	}
	if b := got.Routes[1]; b.ProxyBreakerFailureThreshold != 0 || b.ProxyBreakerOpenDuration != 0 {
		t.Errorf("route b: threshold %d, open %v, want both zero", b.ProxyBreakerFailureThreshold, b.ProxyBreakerOpenDuration)
	}
}

func TestLoadYAMLReadsTheCheckerServerAndFailureThreshold(t *testing.T) {
	const rest = "interval: 2s\ntimeout: 1s\nworkers: 4\ntargets:\n  - name: orders\n    url: http://orders:80/\n    expected_status: 200\n"
	tests := []struct {
		name          string
		yaml          string
		wantServer    ServerConfig
		wantThreshold int
	}{
		{"left out", rest, ServerConfig{}, 0},
		{
			"both set",
			"server:\n  listen_address: 127.0.0.1\n  port: 9100\nfailure_threshold: 3\n" + rest,
			ServerConfig{ListenAddress: "127.0.0.1", Port: 9100},
			3,
		},
		{"port only", "server:\n  port: 9100\n" + rest, ServerConfig{Port: 9100}, 0},
		{"a negative threshold survives parsing", "failure_threshold: -1\n" + rest, ServerConfig{}, -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "checker.yml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0o600); err != nil {
				t.Fatalf("writing config: %v", err)
			}
			got, err := LoadYAML[CheckerConfig](path)
			if err != nil {
				t.Fatalf("LoadYAML() error = %v", err)
			}
			if got.Server != tt.wantServer {
				t.Errorf("Server = %+v, want %+v", got.Server, tt.wantServer)
			}
			if got.FailureThreshold != tt.wantThreshold {
				t.Errorf("FailureThreshold = %d, want %d", got.FailureThreshold, tt.wantThreshold)
			}
			if got.Interval != 2*time.Second || got.Timeout != time.Second || got.Workers != 4 || len(got.Targets) != 1 {
				t.Errorf("rest of the file did not load: %+v", got)
			}
		})
	}
}

func TestGateConfigLoadsTheHealthPollingKeys(t *testing.T) {
	tests := []struct {
		name, body   string
		wantURL      string
		wantInterval time.Duration
	}{
		{"both set", "checker_url: http://checker:9091\nhealth_poll_interval: 1500ms\n", "http://checker:9091", 1500 * time.Millisecond},
		{"zero with a unit", "health_poll_interval: 0s\n", "", 0},
		{"negative interval", "health_poll_interval: -2s\n", "", -2 * time.Second},
		{"left out", "issuer_url: http://issuer:9090\n", "", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "gate.yml")
			if err := os.WriteFile(path, []byte(tt.body), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := LoadYAML[GateConfig](path)
			if err != nil {
				t.Fatalf("LoadYAML() error = %v", err)
			}
			if got.CheckerURL != tt.wantURL || got.HealthPollInterval != tt.wantInterval {
				t.Fatalf("got checker_url %q, health_poll_interval %v, want %q, %v", got.CheckerURL, got.HealthPollInterval, tt.wantURL, tt.wantInterval)
			}
		})
	}
}

func TestShippedConfigFilesTurnOnHealth(t *testing.T) {
	tests := []struct {
		dir            string
		wantCheckerURL string
		wantAddress    string
	}{
		{filepath.Join("..", "..", "configs"), "http://localhost:9091", "localhost"},
		{filepath.Join("..", "..", "examples", "compose"), "http://checker:9091", "0.0.0.0"},
	}

	for _, tt := range tests {
		t.Run(tt.dir, func(t *testing.T) {
			gate, err := LoadYAML[GateConfig](filepath.Join(tt.dir, "gate.yml"))
			if err != nil {
				t.Fatalf("LoadYAML(gate.yml) error = %v", err)
			}
			checker, err := LoadYAML[CheckerConfig](filepath.Join(tt.dir, "checker.yml"))
			if err != nil {
				t.Fatalf("LoadYAML(checker.yml) error = %v", err)
			}

			if gate.CheckerURL != tt.wantCheckerURL {
				t.Errorf("CheckerURL = %q, want %q", gate.CheckerURL, tt.wantCheckerURL)
			}
			if gate.HealthPollInterval != 2*time.Second {
				t.Errorf("HealthPollInterval = %v, want 2s", gate.HealthPollInterval)
			}
			if checker.Server.ListenAddress != tt.wantAddress {
				t.Errorf("checker ListenAddress = %q, want %q", checker.Server.ListenAddress, tt.wantAddress)
			}
			if checker.Server.Port != 9091 {
				t.Errorf("checker Port = %d, want 9091", checker.Server.Port)
			}
			if checker.FailureThreshold != 2 {
				t.Errorf("FailureThreshold = %d, want 2", checker.FailureThreshold)
			}
			checkerURL, err := url.Parse(gate.CheckerURL)
			if err != nil {
				t.Fatalf("parsing checker_url: %v", err)
			}
			if checkerURL.Port() != strconv.Itoa(checker.Server.Port) {
				t.Errorf("checker_url has port %q, the checker listens on %d", checkerURL.Port(), checker.Server.Port)
			}
		})
	}
}

func TestShippedCheckerTargetsProbeTheRouteLocations(t *testing.T) {
	dirs := []string{
		filepath.Join("..", "..", "configs"),
		filepath.Join("..", "..", "examples", "compose"),
	}

	for _, dir := range dirs {
		t.Run(dir, func(t *testing.T) {
			gate, err := LoadYAML[GateConfig](filepath.Join(dir, "gate.yml"))
			if err != nil {
				t.Fatalf("LoadYAML(gate.yml) error = %v", err)
			}
			checker, err := LoadYAML[CheckerConfig](filepath.Join(dir, "checker.yml"))
			if err != nil {
				t.Fatalf("LoadYAML(checker.yml) error = %v", err)
			}
			if len(gate.Routes) == 0 {
				t.Fatal("no routes")
			}

			targets := make(map[string]string, len(checker.Targets))
			for _, target := range checker.Targets {
				if _, ok := targets[target.Name]; ok {
					t.Errorf("more than one target is named %q", target.Name)
				}
				targets[target.Name] = target.URL
				if target.ExpectedStatus != 200 {
					t.Errorf("target %q has expected_status %d, want 200", target.Name, target.ExpectedStatus)
				}
			}

			for _, route := range gate.Routes {
				target, ok := targets[route.Name]
				if !ok {
					t.Errorf("route %q has no checker target of the same name", route.Name)
					continue
				}
				location, err := url.Parse(route.Location)
				if err != nil {
					t.Errorf("route %q: parsing location: %v", route.Name, err)
					continue
				}
				probe, err := url.Parse(target)
				if err != nil {
					t.Errorf("target %q: parsing url: %v", route.Name, err)
					continue
				}
				if probe.Scheme != location.Scheme {
					t.Errorf("target %q has scheme %q, its route's location has %q", route.Name, probe.Scheme, location.Scheme)
				}
				if probe.Hostname() != location.Hostname() {
					t.Errorf("target %q has host %q, its route's location has %q", route.Name, probe.Hostname(), location.Hostname())
				}
				if probe.Port() != location.Port() {
					t.Errorf("target %q has port %q, its route's location has %q", route.Name, probe.Port(), location.Port())
				}
			}
		})
	}
}

func TestComposeDoesNotPublishTheCheckerPort(t *testing.T) {
	type composeFile struct {
		Services map[string]struct {
			Ports []any `yaml:"ports"`
		} `yaml:"services"`
	}

	got, err := LoadYAML[composeFile](filepath.Join("..", "..", "examples", "compose", "compose.yaml"))
	if err != nil {
		t.Fatalf("LoadYAML() error = %v", err)
	}
	checker, ok := got.Services["checker"]
	if !ok {
		t.Fatal("compose.yaml has no checker service")
	}
	if len(got.Services["gate"].Ports) == 0 {
		t.Fatal("the gate's ports did not load")
	}
	if len(checker.Ports) != 0 {
		t.Errorf("the checker publishes ports %v, want none", checker.Ports)
	}
	for name, service := range got.Services {
		for _, port := range service.Ports {
			if strings.Contains(fmt.Sprint(port), "9091") {
				t.Errorf("service %q publishes port 9091: %v", name, port)
			}
		}
	}
}

func TestLoadYAMLErrorsNameTheFileOnce(t *testing.T) {
	const base = "broken-settings.yml"
	isSyntaxError := func(err error) bool {
		_, ok := errors.AsType[*yaml.SyntaxError](err)
		return ok
	}
	isTypeError := func(err error) bool {
		_, ok := errors.AsType[*yaml.TypeError](err)
		return ok
	}
	writeContent := func(content string) func(*testing.T, string) {
		return func(t *testing.T, path string) {
			t.Helper()
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatalf("writing config: %v", err)
			}
		}
	}
	tests := []struct {
		name    string
		prepare func(*testing.T, string)
		wantIs  func(error) bool
	}{
		{
			name:    "missing file",
			prepare: func(*testing.T, string) {},
			wantIs:  func(err error) bool { return errors.Is(err, os.ErrNotExist) },
		},
		{
			name: "directory",
			prepare: func(t *testing.T, path string) {
				if err := os.Mkdir(path, 0o700); err != nil {
					t.Fatalf("creating directory: %v", err)
				}
			},
			wantIs: func(err error) bool {
				_, ok := errors.AsType[*os.PathError](err)
				return ok && !errors.Is(err, os.ErrNotExist)
			},
		},
		{
			name:    "malformed YAML",
			prepare: writeContent("server: [1, 2\n"),
			wantIs:  isSyntaxError,
		},
		{
			name:    "malformed YAML after valid keys",
			prepare: writeContent("interval: 5s\nserver:\n  port: 8080\n  listen_address: \"open\n"),
			wantIs:  isSyntaxError,
		},
		{
			name:    "text for a number",
			prepare: writeContent("server:\n  port: eighty\n"),
			wantIs:  isTypeError,
		},
		{
			name:    "map for a list",
			prepare: writeContent("targets:\n  name: users\n"),
			wantIs:  func(err error) bool { _, ok := errors.AsType[yaml.Error](err); return ok },
		},
		{
			name:    "text for a duration",
			prepare: writeContent("interval: soon\n"),
			wantIs:  func(err error) bool { return errors.Unwrap(err) != nil },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), base)
			tt.prepare(t, path)

			got, err := LoadYAML[CheckerConfig](path)
			if err == nil {
				t.Fatal("LoadYAML() error = nil, want an error")
			}
			if got != nil {
				t.Errorf("LoadYAML() = %+v, want nil with an error", got)
			}
			if n := strings.Count(err.Error(), path); n != 1 {
				t.Errorf("error names the path %d times, want once: %v", n, err)
			}
			if n := strings.Count(err.Error(), base); n != 1 {
				t.Errorf("error names the file %d times, want once: %v", n, err)
			}
			if !tt.wantIs(err) {
				t.Errorf("the cause cannot be unwrapped from %T: %v", err, err)
			}
		})
	}
}
