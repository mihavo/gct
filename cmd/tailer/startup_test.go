package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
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

func TestStartupFailuresNameTheTailer(t *testing.T) {
	const defaultPath = "./configs/tailer.yml"
	const loaded = "DEBUG tailer config loaded config="
	others := []string{"gate", "checker", "issuer"}
	tests := []struct {
		name        string
		content     string
		missing     bool
		defaultPath bool
		want        []string
	}{
		{
			name:    "missing config",
			missing: true,
			want:    []string{"loading tailer config: "},
		},
		{
			name:        "missing config at the default path",
			defaultPath: true,
			want:        []string{"loading tailer config: "},
		},
		{
			name:    "malformed config",
			content: "sources: [1, 2\n",
			want:    []string{"loading tailer config: "},
		},
		{
			name:    "wrong type in the config",
			content: "sources: 5\n",
			want:    []string{"loading tailer config: "},
		},
		{
			name:    "no sources",
			content: "out: \"\"\n",
			want:    []string{loaded, "creating tailer: "},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := defaultPath
			var env []string
			if !tt.defaultPath {
				path = filepath.Join(t.TempDir(), "settings.yml")
				env = append(env, "TAILER_CONFIG_PATH="+path)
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
			if strings.Contains(output, "loading tailer config: ") {
				if n := strings.Count(output, path); n != 1 {
					t.Errorf("output names %s %d times, want once:\n%s", path, n, output)
				}
			}
			messages := messagesOnly(output, path)
			for _, other := range others {
				if strings.Contains(messages, other) {
					t.Errorf("the tailer says %q:\n%s", other, output)
				}
			}
		})
	}
}
