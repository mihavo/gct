package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func countConnections(t *testing.T) (string, *atomic.Int64) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}
	t.Cleanup(func() { listener.Close() })
	connections := &atomic.Int64{}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			conn.Close()
		}
	}()
	return listener.Addr().String(), connections
}

func startWithConfig(t *testing.T, path, redisAddr string) (int, string) {
	t.Helper()
	return runStartup(t, "GATE_CONFIG_PATH="+path, "REDIS_ADDR="+redisAddr, "REDIS_PASSWORD=", "REDIS_DB=0")
}

func TestTheGateRefusesMisleadingSettings(t *testing.T) {
	const valid = `server:
  listen_address: 127.0.0.1
  port: 8080
  enable_ssl: false
status_server:
  listen_address: 127.0.0.1
  port: 9092
  enable_ssl: false
limiter:
  bucket_size: 10
  refill_rate:
    tokens: 1
    per: 1s
issuer_url: http://127.0.0.1:1
routes:
  - name: orders
    prefix: /orders
    location: http://127.0.0.1:1
  - name: people
    prefix: /users
    location: http://127.0.0.1:1
`
	const ssl = "%s.enable_ssl is true, but the gate serves plain HTTP only: set it to false and put a proxy with TLS in front of the gate"
	tests := []struct {
		name, old, new, want string
	}{
		{"enable_ssl for clients", "port: 8080\n  enable_ssl: false", "port: 8080\n  enable_ssl: true", fmt.Sprintf(ssl, "server")},
		{"enable_ssl for the status", "port: 9092\n  enable_ssl: false", "port: 9092\n  enable_ssl: true", fmt.Sprintf(ssl, "status_server")},
		{"empty prefix", "prefix: /users", `prefix: ""`, `route "people": prefix must not be empty`},
		{"no prefix", "    prefix: /users\n", "", `route "people": prefix must not be empty`},
		{"prefix without a slash", "prefix: /users", "prefix: users", `route "people": prefix "users" must start with /`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if strings.Count(valid, tt.old) != 1 {
				t.Fatalf("the valid config doesn't have %q once", tt.old)
			}
			path := filepath.Join(t.TempDir(), "gate.yml")
			if err := os.WriteFile(path, []byte(strings.Replace(valid, tt.old, tt.new, 1)), 0o600); err != nil {
				t.Fatalf("writing config: %v", err)
			}
			redisAddr, connections := countConnections(t)

			code, output := startWithConfig(t, path, redisAddr)

			if code != 1 || !strings.Contains(output, "gate init failed: "+tt.want+"\n") {
				t.Errorf("exit code = %d, want 1 and %q:\n%s", code, tt.want, output)
			}
			if n := connections.Load(); n != 0 {
				t.Errorf("the gate connected to Redis %d times before it refused the config", n)
			}
		})
	}
}

func TestTheShippedConfigsPassTheChecks(t *testing.T) {
	for _, name := range []string{"configs/gate.yml", "examples/compose/gate.yml", "examples/deploy/gate.yml"} {
		t.Run(name, func(t *testing.T) {
			path, err := filepath.Abs(filepath.Join("..", "..", filepath.FromSlash(name)))
			if err != nil {
				t.Fatalf("finding the config: %v", err)
			}
			redisAddr, connections := countConnections(t)

			code, output := startWithConfig(t, path, redisAddr)

			if code != 1 || !strings.Contains(output, "gate init failed: ") {
				t.Errorf("exit code = %d, want 1 because Redis hangs up:\n%s", code, output)
			}
			if connections.Load() == 0 {
				t.Errorf("the gate stopped before it asked Redis, so a check refused the config:\n%s", output)
			}
		})
	}
}
