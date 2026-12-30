package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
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

func TestStartupStopsOnATargetWithoutAName(t *testing.T) {
	target, hits := countingServer(t)
	port := freePort(t)
	path := filepath.Join(t.TempDir(), "settings.yml")
	content := fmt.Sprintf(`server:
  listen_address: "127.0.0.1"
  port: %d
interval: 10ms
timeout: 1s
workers: 2
targets:
  - name: users
    url: "%[2]s/"
    expected_status: 200
  - url: "%[2]s/"
    expected_status: 200
`, port, target.URL)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}

	code, output := runStartup(t, "CHECKER_CONFIG_PATH="+path)

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	var lines []string
	for line := range strings.Lines(output) {
		if !strings.Contains(line, "DEBUG checker config loaded config=") {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	const want = "creating checker: target 2: name must not be empty"
	if len(lines) != 1 || !strings.HasSuffix(lines[0], want) {
		t.Errorf("output is %q, want one line that ends with %q", lines, want)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("the checker sent %d target probes, want none", n)
	}
}

func TestStartupStopsOnANameThatBreaksTheTable(t *testing.T) {
	target, hits := countingServer(t)
	const configFormat = `interval: 10ms
timeout: 1s
workers: 1
targets:
  - name: %s
    url: "%s/"
    expected_status: 200
`
	const control = `creating checker: target 1: name "a\nb\x1b[31m\u0085" must not contain control characters`
	const invalid = `creating checker: target 1: name "a\xffb" must be valid UTF-8`

	for _, tt := range []struct {
		name, target, want string
		toFile             bool
	}{
		{"control characters without LOG_FILE", `"a\nb\e[31m\u0085"`, control, false},
		{"control characters with LOG_FILE", `"a\nb\e[31m\u0085"`, control, true},
		{"invalid UTF-8 without LOG_FILE", "!!binary Yf9i", invalid, false},
		{"invalid UTF-8 with LOG_FILE", "!!binary Yf9i", invalid, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "settings.yml")
			if err := os.WriteFile(path, fmt.Appendf(nil, configFormat, tt.target, target.URL), 0o600); err != nil {
				t.Fatalf("writing config: %v", err)
			}
			logFile := ""
			if tt.toFile {
				logFile = filepath.Join(dir, "checker.log")
			}

			code, output := runStartup(t, "CHECKER_CONFIG_PATH="+path, "LOG_FILE="+logFile)

			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			log := output
			if logFile != "" {
				data, err := os.ReadFile(logFile)
				if err != nil {
					t.Fatalf("reading the log file: %v", err)
				}
				log = string(data)
				if output != "" {
					t.Errorf("output = %q, want none with LOG_FILE set", output)
				}
			}
			if !utf8.ValidString(log) {
				t.Errorf("log isn't valid UTF-8: %q", log)
			}
			lines := strings.Split(strings.TrimSuffix(log, "\n"), "\n")
			if !strings.HasSuffix(lines[len(lines)-1], tt.want) {
				t.Errorf("last line is %q, want it to end with %q", lines[len(lines)-1], tt.want)
			}
			for _, line := range lines {
				if strings.ContainsFunc(line, unicode.IsControl) {
					t.Errorf("line has a control character: %q", line)
				}
				if !strings.Contains(line, "checker config loaded") && !strings.HasSuffix(line, tt.want) {
					t.Errorf("unexpected line %q", line)
				}
			}
		})
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("the checker sent %d target probes, want none", n)
	}
}

func TestStartupKeepsATargetURLOutOfAConfigError(t *testing.T) {
	const password = "probe-password"
	target := url.URL{Scheme: "http", User: url.UserPassword("probe-user", password), Host: "localhost:8081"}
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.yml")
	content := "targets:\n  - name: []\n    url: \"" + target.String() + "\"\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}
	want := "loading checker config: parsing " + path + ": [2:11] cannot unmarshal "

	for _, tt := range []struct{ name, logFile string }{
		{"without LOG_FILE", ""},
		{"with LOG_FILE", filepath.Join(dir, "checker.log")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code, output := runStartup(t, "CHECKER_CONFIG_PATH="+path, "LOG_FILE="+tt.logFile)

			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			log := output
			if tt.logFile != "" {
				data, err := os.ReadFile(tt.logFile)
				if err != nil {
					t.Fatalf("reading the log file: %v", err)
				}
				log = string(data)
				if output != "" {
					t.Errorf("output = %q, want none with LOG_FILE set", output)
				}
			}
			if n := strings.Count(log, "\n"); n != 1 || !strings.Contains(log, want) {
				t.Errorf("log is %q, want one line with %q", log, want)
			}
			if strings.Contains(output+log, password) {
				t.Errorf("the target URL's password was printed:\n%s%s", output, log)
			}
		})
	}
}
