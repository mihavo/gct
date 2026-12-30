package main

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestARefusedConfigStopsTheGateBeforeItOpensAPort(t *testing.T) {
	const ssl = ".enable_ssl is true, but the gate serves plain HTTP only: set it to false and put a proxy with TLS in front of the gate"
	const portsReached = "gate server: status server: serving on STATUS: listen tcp STATUS: bind: address already in use"
	surroundings := newGateSurroundings(t, func(http.ResponseWriter, *http.Request) {})

	for _, tt := range []struct {
		name, server, status, prefix, want string
	}{
		{"true for clients", "enable_ssl: true", "", "/users", "gate init failed: server" + ssl},
		{"true for the status", "", "enable_ssl: true", "/users", "gate init failed: status_server" + ssl},
		{"true in both blocks and a bad prefix", "enable_ssl: true", "enable_ssl: true", "users", "gate init failed: server" + ssl},
		{"true with a capital letter", "enable_ssl: True", "", "/users", "gate init failed: server" + ssl},
		{"yes with a tag", "", "enable_ssl: !!bool yes", "/users", "gate init failed: status_server" + ssl},
		{"true from a merged block", "", "<<: *secure", "/users", "gate init failed: status_server" + ssl},
		{"yes", "enable_ssl: yes", "", "/users", "cannot unmarshal string into Go struct field GateConfig.Server of type bool"},
		{"true in quotes", "", `enable_ssl: "true"`, "/users", "cannot unmarshal string into Go struct field GateConfig.StatusServer of type bool"},
		{"a prefix with control characters", "", "", `"users\n\e[31mred"`, `gate init failed: route "users": prefix "users\n\x1b[31mred" must start with /`},
		{"false", "enable_ssl: False", "enable_ssl: false", "/users", portsReached},
		{"no value", "enable_ssl:", "enable_ssl: ~", "/", portsReached},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, clients := takenPort(t)
			statusAddr, status := takenPort(t)
			env := surroundings.env(t, clients)
			path := strings.TrimPrefix(env[0], "GATE_CONFIG_PATH=")
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("reading the config: %v", err)
			}
			for _, part := range []string{"server:\n", "prefix: /users"} {
				if strings.Count(string(content), part) != 1 {
					t.Fatalf("the config doesn't have %q once", part)
				}
			}
			edited := strings.NewReplacer("server:\n", "server:\n  "+tt.server+"\n", "prefix: /users", "prefix: "+tt.prefix).Replace(string(content))
			if err := os.WriteFile(path, []byte("defaults: &secure\n  enable_ssl: true\n"+edited), 0o600); err != nil {
				t.Fatalf("writing the config: %v", err)
			}
			block := statusBlock(status) + fmt.Sprintf("  %s\n", tt.status)

			code, lines := startPortProcess(t, clients, withStatusBlock(t, env, block)).wait(t)

			want := strings.ReplaceAll(tt.want, "STATUS", statusAddr)
			if code != 1 || len(lines) != 1 || !strings.HasSuffix(lines[0], want) {
				t.Errorf("exit code = %d and output %q, want 1 and one line that ends with %q", code, lines, want)
			}
		})
	}
}
