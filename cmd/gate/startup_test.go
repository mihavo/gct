package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const startupHelperEnv = "GCT_STARTUP_HELPER"

func TestStartupHelperProcess(t *testing.T) {
	if os.Getenv(startupHelperEnv) != "1" {
		return
	}
	go exitWithTheParent()
	slog.SetLogLoggerLevel(slog.LevelDebug)
	main()
}

func exitWithTheParent() {
	_, _ = io.Copy(io.Discard, os.Stdin)
	os.Exit(3)
}

func runStartup(t *testing.T, env ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStartupHelperProcess$")
	cmd.Dir = t.TempDir()
	cmd.Env = append([]string{startupHelperEnv + "=1", "LOG_FILE="}, env...)
	if _, err := cmd.StdinPipe(); err != nil {
		t.Fatalf("creating a pipe: %v", err)
	}
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("the program did not stop by itself, output:\n%s", out)
	}
	if err == nil {
		return 0, string(out)
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode(), string(out)
	}
	t.Fatalf("starting the program: %v", err)
	return -1, ""
}

func messagesOnly(output, configPath string) string {
	lines := strings.Split(strings.ReplaceAll(output, configPath, "<config>"), "\n")
	for i, line := range lines {
		lines[i], _, _ = strings.Cut(line, " config=")
	}
	return strings.ToLower(strings.Join(lines, "\n"))
}

func TestStartupFailuresNameTheGate(t *testing.T) {
	const defaultPath = "./configs/gate.yml"
	const loaded = "DEBUG gate config loaded config="
	others := []string{"checker", "tailer", "issuer"}
	tests := []struct {
		name        string
		content     string
		missing     bool
		defaultPath bool
		env         []string
		want        []string
	}{
		{
			name:    "missing config",
			missing: true,
			want:    []string{"loading gate config: "},
		},
		{
			name:        "missing config at the default path",
			defaultPath: true,
			want:        []string{"loading gate config: "},
		},
		{
			name:    "malformed config",
			content: "routes: [1, 2\n",
			want:    []string{"loading gate config: "},
		},
		{
			name:    "wrong type in the config",
			content: "routes: 5\n",
			want:    []string{"loading gate config: "},
		},
		{
			name:    "no redis settings",
			content: "server:\n  port: 8080\n",
			want:    []string{loaded, "creating redis client: "},
		},
		{
			name:    "no routes",
			content: "server:\n  port: 8080\n",
			env:     []string{"REDIS_ADDR=127.0.0.1:1", "REDIS_PASSWORD=", "REDIS_DB=0"},
			want:    []string{loaded, "gate init failed: "},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := defaultPath
			env := slices.Clone(tt.env)
			if !tt.defaultPath {
				path = filepath.Join(t.TempDir(), "settings.yml")
				env = append(env, "GATE_CONFIG_PATH="+path)
			}
			if !tt.missing && !tt.defaultPath {
				if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
					t.Fatalf("writing config: %v", err)
				}
			}

			code, output := runStartup(t, env...)

			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			for _, want := range tt.want {
				if n := strings.Count(output, want); n != 1 {
					t.Errorf("output has %q %d times, want once:\n%s", want, n, output)
				}
			}
			if strings.Contains(output, "loading gate config: ") {
				if n := strings.Count(output, path); n != 1 {
					t.Errorf("output names %s %d times, want once:\n%s", path, n, output)
				}
			}
			messages := messagesOnly(output, path)
			for _, other := range others {
				if strings.Contains(messages, other) {
					t.Errorf("the gate says %q:\n%s", other, output)
				}
			}
		})
	}
}
