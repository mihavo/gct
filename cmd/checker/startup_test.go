package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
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
	slog.SetLogLoggerLevel(slog.LevelDebug)
	main()
}

func runStartup(t *testing.T, env ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStartupHelperProcess$")
	cmd.Dir = t.TempDir()
	cmd.Env = append([]string{startupHelperEnv + "=1", "LOG_FILE="}, env...)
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

func TestStartupFailuresNameTheChecker(t *testing.T) {
	const defaultPath = "./configs/checker.yml"
	const loaded = "DEBUG checker config loaded config="
	others := []string{"gate", "tailer", "issuer"}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("taking a port: %v", err)
	}
	defer listener.Close()
	portTaken := fmt.Sprintf(`server:
  listen_address: "127.0.0.1"
  port: %d
interval: 1h
timeout: 100ms
workers: 1
targets:
  - name: users
    url: "http://%s/"
    expected_status: 200
`, listener.Addr().(*net.TCPAddr).Port, listener.Addr())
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
			want:    []string{"loading checker config: "},
		},
		{
			name:        "missing config at the default path",
			defaultPath: true,
			want:        []string{"loading checker config: "},
		},
		{
			name:    "malformed config",
			content: "targets: [1, 2\n",
			want:    []string{"loading checker config: "},
		},
		{
			name:    "wrong type in the config",
			content: "targets: 5\n",
			want:    []string{"loading checker config: "},
		},
		{
			name:    "no targets",
			content: "workers: 1\n",
			want:    []string{loaded, "creating checker: "},
		},
		{
			name:    "port already taken",
			content: portTaken,
			want:    []string{loaded, "checker server: "},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := defaultPath
			var env []string
			if !tt.defaultPath {
				path = filepath.Join(t.TempDir(), "settings.yml")
				env = append(env, "CHECKER_CONFIG_PATH="+path)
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
			if strings.Contains(output, "loading checker config: ") {
				if n := strings.Count(output, path); n != 1 {
					t.Errorf("output names %s %d times, want once:\n%s", path, n, output)
				}
			}
			messages := messagesOnly(output, path)
			for _, other := range others {
				if strings.Contains(messages, other) {
					t.Errorf("the checker says %q:\n%s", other, output)
				}
			}
		})
	}
}
