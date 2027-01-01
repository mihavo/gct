package config

import (
	"path/filepath"
	"slices"
	"testing"
)

func loadShipped[T any](t *testing.T, path ...string) *T {
	t.Helper()
	file := filepath.Join(append([]string{"..", ".."}, path...)...)
	got, err := LoadYAML[T](file)
	if err != nil {
		t.Fatalf("LoadYAML(%s) error = %v", file, err)
	}
	return got
}

func TestDefaultConfigsWorkTogetherOnOneMachineAndOnlyThere(t *testing.T) {
	gate := loadShipped[GateConfig](t, "configs", "gate.yml")
	checker := loadShipped[CheckerConfig](t, "configs", "checker.yml")
	issuer := loadShipped[IssuerConfig](t, "configs", "issuer.yml")
	tailer := loadShipped[TailerConfig](t, "configs", "tailer.yml")

	servers := []struct {
		name   string
		server *ServerConfig
		port   int
	}{
		{"gate.yml server", &gate.Server, 8080},
		{"issuer.yml server", &issuer.Server, 9090},
		{"checker.yml server", &checker.Server, 9091},
		{"gate.yml status_server", gate.StatusServer, 9092},
		{"tailer.yml server", tailer.Server, 9093},
	}
	for _, s := range servers {
		if s.server == nil {
			t.Errorf("%s: the block is missing, so its dashboard page has no data", s.name)
			continue
		}
		if s.server.Port != s.port {
			t.Errorf("%s: port = %d, want %d as in the docs", s.name, s.server.Port, s.port)
		}
		if s.server.ListenAddress != "localhost" {
			t.Errorf("%s: listen_address = %q, want localhost, so that other machines can't connect", s.name, s.server.ListenAddress)
		}
	}
}

func TestDeployGateServesNoStatus(t *testing.T) {
	gate := loadShipped[GateConfig](t, "examples", "deploy", "gate.yml")
	if len(gate.Routes) == 0 {
		t.Fatal("no routes, so the file did not load")
	}
	if gate.StatusServer != nil {
		t.Errorf("status_server = %+v, want none", *gate.StatusServer)
	}
}

func TestComposePublishesTheDashboardOnThisMachineOnly(t *testing.T) {
	type composeFile struct {
		Services map[string]struct {
			Ports []any `yaml:"ports"`
		} `yaml:"services"`
	}
	compose := loadShipped[composeFile](t, "examples", "compose", "compose.yaml")
	want := []any{"127.0.0.1:3000:3000"}
	if got := compose.Services["dashboard"].Ports; !slices.Equal(got, want) {
		t.Errorf("the dashboard publishes ports %v, want %v", got, want)
	}
}
