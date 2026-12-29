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

func TestTheCheckerStartsWithoutPrintingAPassword(t *testing.T) {
	const targets = `workers: 0
targets:
  - {name: a, url: "http://user:s3kr3t@host:bad/"}
  - {name: b, url: "http://user:s3/kr3t@host/"}
  - {name: c, url: "user:s3kr3t@host/x"}
  - {name: d, url: http://user:s3k,r3t@host}
  - {name: e, url: "http://localhost:8081/x"}
`
	const shown = "Targets:[" +
		"{Name:a URL:http://user:***@host:*** ExpectedStatus:0} " +
		"{Name:b URL:http://user:***@host/ ExpectedStatus:0} " +
		"{Name:c URL:user:***@host/x ExpectedStatus:0} " +
		"{Name:d URL:http://user:*** ExpectedStatus:0} " +
		"{Name:e URL:http://localhost:8081/x ExpectedStatus:0}]}"
	tests := []struct {
		name, content string
		want          []string
	}{
		{"debug line", targets, []string{"DEBUG checker config loaded config=", shown, "creating checker: "}},
		{"stray alias", fmt.Sprintf("targets:\n  - url: *%s\n", "http://user:s3kr3t@host:bad/"), []string{"[2:11] could not find alias (not shown, because it can hold a password)"}},
		{"stray header", fmt.Sprintf("targets:\n  - url: |%q\n", "http://user:s3/kr3t@host/"), []string{"[2:10] invalid header option: (not shown, because it can hold a password)"}},
		{"duration", "interval: user:s3kr3t@host/x\n", []string{"invalid duration (not shown, because it can hold a password)"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.yml")
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatalf("writing config: %v", err)
			}
			code, output := runStartup(t, "CHECKER_CONFIG_PATH="+path)
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			for _, want := range tt.want {
				if strings.Count(output, want) != 1 {
					t.Errorf("the output doesn't have %q once:\n%s", want, output)
				}
			}
			checkNoPassword(t, output)
		})
	}
}
