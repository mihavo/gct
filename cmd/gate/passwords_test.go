package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkNoPassword(t *testing.T, output string) {
	t.Helper()
	for _, part := range []string{"s3k", "3kr", "kr3", "r3t"} {
		if strings.Contains(output, part) {
			t.Errorf("the output shows %q of a password:\n%s", part, output)
		}
	}
}

func TestTheGateStartsWithoutPrintingAPassword(t *testing.T) {
	const wordNotShown = "(not shown, because it can hold a password)"
	tests := []struct{ name, raw, shown, reason string }{
		{"wrong port", "http://user:s3kr3t@host:bad/", "http://user:***@host:***", `parsing location: parse "http://user:***@host:***": invalid port ":***" after host`},
		{"slash in the password", "http://user:s3/kr3t@host/", "http://user:***@host/", `parsing location: parse "http://user:***@host/": reason not shown`},
		{"no scheme", "user:s3kr3t@host/x", "user:***@host/x", `location "user:***@host/x" must be an absolute URL`},
	}
	start := func(t *testing.T, content string, wants ...string) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "settings.yml")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("writing config: %v", err)
		}
		code, output := runStartup(t, "GATE_CONFIG_PATH="+path, "REDIS_ADDR=127.0.0.1:1", "REDIS_PASSWORD=", "REDIS_DB=0")
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		for _, want := range wants {
			if strings.Count(output, want) != 1 {
				t.Errorf("the output doesn't have %q once:\n%s", want, output)
			}
		}
		checkNoPassword(t, output)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start(t, fmt.Sprintf("issuer_url: %[1]q\nchecker_url: %[1]q\nroutes:\n  - {name: orders, prefix: /orders, location: %[1]q}\n", tt.raw),
				"DEBUG gate config loaded config=",
				" IssuerURL:"+tt.shown+" CheckerURL:"+tt.shown+" ",
				" Location:"+tt.shown+" ",
				`gate init failed: route "orders": `+tt.reason)
			start(t, fmt.Sprintf("checker_url: *%s\n", tt.raw), "loading gate config: parsing ", "[1:15] could not find alias "+wordNotShown)
			start(t, fmt.Sprintf("issuer_url: > %q\n", tt.raw), "loading gate config: parsing ", "[1:13] invalid header option: "+wordNotShown)
		})
	}
}
