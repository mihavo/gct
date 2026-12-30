package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/mihavo/gct/internal/gate"
)

const (
	startupArgsEnv  = "GCT_STARTUP_ARGS"
	startupDebugEnv = "GCT_STARTUP_DEBUG"
	sslMessage      = "server.enable_ssl is true, but the issuer serves plain HTTP only: set it to false and put a proxy with TLS in front of the issuer"
)

func TestStartupHelperProcess(t *testing.T) {
	args, ok := os.LookupEnv(startupArgsEnv)
	if !ok {
		return
	}
	go exitWithTheParent()
	if os.Getenv(startupDebugEnv) == "1" {
		slog.SetLogLoggerLevel(slog.LevelDebug)
	}
	os.Args = append([]string{"issuer"}, strings.Fields(args)...)
	main()
	os.Exit(0)
}

type environment map[string]string

func (e environment) with(name, value string) environment {
	changed := maps.Clone(e)
	changed[name] = value
	return changed
}

func (e environment) without(names ...string) environment {
	changed := maps.Clone(e)
	for _, name := range names {
		delete(changed, name)
	}
	return changed
}

type program struct {
	cmd            *exec.Cmd
	stdout, stderr bytes.Buffer
	exited         chan struct{}
}

func startProgram(t *testing.T, args string, env environment) *program {
	t.Helper()
	p := &program{
		cmd:    exec.Command(os.Args[0], "-test.run=^TestStartupHelperProcess$"),
		exited: make(chan struct{}),
	}
	p.cmd.Dir = t.TempDir()
	p.cmd.Env = []string{startupArgsEnv + "=" + args, "GORACE=atexit_sleep_ms=10"}
	for name, value := range env {
		p.cmd.Env = append(p.cmd.Env, name+"="+value)
	}
	p.cmd.Stdout = &p.stdout
	p.cmd.Stderr = &p.stderr
	if _, err := p.cmd.StdinPipe(); err != nil {
		t.Fatalf("creating a pipe: %v", err)
	}
	if err := p.cmd.Start(); err != nil {
		t.Fatalf("starting the program: %v", err)
	}
	go func() {
		_ = p.cmd.Wait()
		close(p.exited)
	}()
	t.Cleanup(func() {
		_ = p.cmd.Process.Kill()
		<-p.exited
	})
	return p
}

func (p *program) wait(t *testing.T) (code int, stdout, stderr string) {
	t.Helper()
	select {
	case <-p.exited:
	case <-time.After(20 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.exited
		t.Fatalf("the program didn't stop by itself, output:\n%s%s", p.stdout.String(), p.stderr.String())
	}
	return p.cmd.ProcessState.ExitCode(), p.stdout.String(), p.stderr.String()
}

func (p *program) terminate(t *testing.T) (code int, stdout, stderr string) {
	t.Helper()
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("stopping the program: %v", err)
	}
	return p.wait(t)
}

func runProgram(t *testing.T, args string, env environment) (code int, stdout, stderr string) {
	t.Helper()
	return startProgram(t, args, env).wait(t)
}

func writeSettings(t *testing.T, port int, extra string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.yml")
	content := fmt.Sprintf("token_expiration_delay_minutes: 1\nserver:\n  listen_address: \"127.0.0.1\"\n  port: %d\n  health_probe_timeout: 5s\n%s", port, extra)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}
	return path
}

func serveEnv(t *testing.T, configPath string) environment {
	t.Helper()
	return environment{
		"ISSUER_CONFIG_PATH": configPath,
		"ISSUER_KEYS_DIR":    filepath.Join(t.TempDir(), "keys"),
		"REDIS_ADDR":         "127.0.0.1:1",
		"REDIS_PASSWORD":     "",
		"REDIS_DB":           "0",
	}
}

func startServing(t *testing.T, extra string, change func(environment) environment) (*program, string) {
	t.Helper()
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	for range 5 {
		free, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("finding a free port: %v", err)
		}
		addr := free.Addr().(*net.TCPAddr)
		free.Close()
		env := change(serveEnv(t, writeSettings(t, addr.Port, extra)))
		p := startProgram(t, "serve", env)
		base := "http://" + addr.String()
		deadline := time.Now().Add(20 * time.Second)
		for running := true; running; {
			select {
			case <-p.exited:
				running = false
				continue
			default:
			}
			resp, err := client.Get(base + "/jwks")
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("GET /jwks status = %d, want 200", resp.StatusCode)
				}
				return p, base
			}
			if time.Now().After(deadline) {
				t.Fatalf("the issuer doesn't serve: %v", err)
			}
			time.Sleep(5 * time.Millisecond)
		}
		output := p.stdout.String() + p.stderr.String()
		if path := env["LOG_FILE"]; path != "" {
			output += readLog(t, path)
		}
		if !strings.Contains(output, "address already in use") {
			t.Fatalf("the issuer stopped before it served:\n%s", output)
		}
	}
	t.Fatal("every port was taken in the meantime")
	return nil, ""
}

func requestToken(t *testing.T, base, key string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, base+"/token", nil)
	if err != nil {
		t.Fatalf("creating the request: %v", err)
	}
	req.Header.Set(gate.AuthKeyHeader, key)
	client := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST /token: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading the answer: %v", err)
	}
	return resp.StatusCode, string(body)
}

func readLog(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("reading the log file: %v", err)
	}
	return string(data)
}

var timestamp = regexp.MustCompile(`(?m)^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d `)

func withoutTimestamps(log string) string {
	return timestamp.ReplaceAllString(log, "")
}

func checkInOrder(t *testing.T, log string, wants ...string) {
	t.Helper()
	rest := log
	for _, want := range wants {
		_, after, found := strings.Cut(rest, want)
		if !found {
			t.Errorf("the log lacks %q in the order %q:\n%s", want, wants, log)
			return
		}
		rest = after
	}
}

func checkSilent(t *testing.T, stdout, stderr string) {
	t.Helper()
	if stdout != "" || stderr != "" {
		t.Errorf("the terminal shows output, want none\nstdout: %q\nstderr: %q", stdout, stderr)
	}
}

func checkNoKeys(t *testing.T, env environment) {
	t.Helper()
	if _, err := os.Lstat(env["ISSUER_KEYS_DIR"]); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("looking for the keys directory gives %v, want it not to exist", err)
	}
}

func TestServeAppendsItsWholeLogToTheLogFile(t *testing.T) {
	const earlier = "an earlier line\nand one without an end"
	path := filepath.Join(t.TempDir(), "issuer.log")
	if err := os.WriteFile(path, []byte(earlier), 0o600); err != nil {
		t.Fatalf("writing the log file: %v", err)
	}
	issuer, base := startServing(t, "", func(env environment) environment { return env.with("LOG_FILE", path) })
	if log := readLog(t, path); !strings.Contains(log, "INFO signing keys loaded ") {
		t.Errorf("the start isn't in the file while the issuer serves:\n%s", log)
	}
	if status, body := requestToken(t, base, "made-up-key"); status != http.StatusInternalServerError {
		t.Errorf("POST /token without Redis = %d %s, want 500", status, body)
	}

	code, stdout, stderr := issuer.terminate(t)

	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	checkSilent(t, stdout, stderr)
	log, kept := strings.CutPrefix(readLog(t, path), earlier)
	if !kept {
		t.Errorf("the earlier content is gone:\n%s", log)
	}
	checkInOrder(t, log,
		"INFO no signing key found, generated the first one ",
		"INFO signing keys loaded ",
		"WARN redis: connection pool: failed to dial ",
		"ERROR redis lookup error ",
		"INFO issuer server is down\n")
	if strings.Contains(log, "pool.go:") {
		t.Errorf("the Redis library still writes with its own logger:\n%s", log)
	}
}

func TestServeLogsToStderrWithoutALogFile(t *testing.T) {
	redisLine := regexp.MustCompile(`(?m)^redis: \d{4}/\d\d/\d\d \d\d:\d\d:\d\d pool\.go:\d+: redis: connection pool: failed to dial `)
	tests := []struct {
		name   string
		change func(environment) environment
	}{
		{"unset", func(env environment) environment { return env.without("LOG_FILE") }},
		{"empty", func(env environment) environment { return env.with("LOG_FILE", "") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			issuer, base := startServing(t, "", tt.change)
			requestToken(t, base, "made-up-key")

			code, stdout, stderr := issuer.terminate(t)

			if code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want none", stdout)
			}
			checkInOrder(t, stderr,
				"INFO no signing key found, generated the first one ",
				"INFO signing keys loaded ",
				"ERROR redis lookup error ",
				"INFO issuer server is down\n")
			if !redisLine.MatchString(stderr) || strings.Contains(stderr, "WARN redis: ") {
				t.Errorf("the Redis library's own line changed:\n%s", stderr)
			}
			if entries, err := os.ReadDir(issuer.cmd.Dir); err != nil || len(entries) != 0 {
				t.Errorf("the issuer left %v in its working directory (%v), want nothing", entries, err)
			}
		})
	}
}

func TestServeWritesAFailedStartToTheLogFile(t *testing.T) {
	_, port := takenPort(t)
	settings := func(content string) string {
		path := filepath.Join(t.TempDir(), "settings.yml")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("writing config: %v", err)
		}
		return path
	}
	notADirectory := settings("")
	env := serveEnv(t, writeSettings(t, port, ""))
	tests := []struct {
		name string
		env  environment
		want string
	}{
		{"missing config", env.with("ISSUER_CONFIG_PATH", filepath.Join(t.TempDir(), "missing.yml")), "loading issuer config: "},
		{"missing config at the default path", env.without("ISSUER_CONFIG_PATH"), "loading issuer config: open ./configs/issuer.yml: "},
		{"malformed config", env.with("ISSUER_CONFIG_PATH", settings("server: [1, 2\n")), "loading issuer config: "},
		{"enable_ssl", env.with("ISSUER_CONFIG_PATH", writeSettings(t, port, "  enable_ssl: true\n")), sslMessage},
		{"keys directory is a file", env.with("ISSUER_KEYS_DIR", notADirectory), "preparing signing keys: "},
		{"missing Redis variable", env.without("REDIS_ADDR"), "creating redis client: "},
		{"no listen address", env.with("ISSUER_CONFIG_PATH", settings("server:\n  port: 1\n")), "creating issuer: no listen address provided"},
		{"port taken", env, "issuer server: serving on "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logFile := filepath.Join(t.TempDir(), "issuer.log")
			plain := tt.env.with("LOG_FILE", "")
			logged := tt.env.with("LOG_FILE", logFile)
			if tt.env["ISSUER_KEYS_DIR"] != notADirectory {
				plain["ISSUER_KEYS_DIR"] = filepath.Join(t.TempDir(), "keys")
				logged["ISSUER_KEYS_DIR"] = filepath.Join(t.TempDir(), "keys")
			}

			plainCode, plainStdout, plainStderr := runProgram(t, "serve", plain)
			code, stdout, stderr := runProgram(t, "serve", logged)

			if plainCode != 1 || code != 1 {
				t.Errorf("exit codes = %d without and %d with LOG_FILE, want 1", plainCode, code)
			}
			if plainStdout != "" {
				t.Errorf("stdout without LOG_FILE = %q, want none", plainStdout)
			}
			checkSilent(t, stdout, stderr)
			log := withoutTimestamps(readLog(t, logFile))
			if strings.Count(log, tt.want) != 1 {
				t.Errorf("the file doesn't have %q once:\n%s", tt.want, log)
			}
			terminal := strings.ReplaceAll(withoutTimestamps(plainStderr), plain["ISSUER_KEYS_DIR"], logged["ISSUER_KEYS_DIR"])
			if log != terminal {
				t.Errorf("the file has\n%s\nbut the terminal shows without LOG_FILE\n%s", log, terminal)
			}
		})
	}
}

func TestServeStopsWhenItCannotOpenTheLogFile(t *testing.T) {
	_, port := takenPort(t)
	dir := t.TempDir()
	for _, tt := range []struct{ name, path string }{
		{"missing directory", filepath.Join(dir, "missing", "issuer.log")},
		{"a directory", dir},
	} {
		for _, ssl := range []string{"false", "true"} {
			t.Run(tt.name+" with enable_ssl "+ssl, func(t *testing.T) {
				env := serveEnv(t, writeSettings(t, port, "  enable_ssl: "+ssl+"\n")).with("LOG_FILE", tt.path)

				code, stdout, stderr := runProgram(t, "serve", env)

				if code != 1 {
					t.Errorf("exit code = %d, want 1", code)
				}
				if stdout != "" {
					t.Errorf("stdout = %q, want none", stdout)
				}
				line := withoutTimestamps(stderr)
				if !strings.HasPrefix(line, "setting up logging: ") || !strings.Contains(line, tt.path) || strings.Count(line, "\n") != 1 {
					t.Errorf("stderr = %q, want one line about the log file %s", stderr, tt.path)
				}
				checkNoKeys(t, env)
			})
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("looking for the log file's directory gives %v, want it not to exist", err)
	}
}

func countConnections(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}
	var count atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			count.Add(1)
			conn.Close()
		}
	}()
	t.Cleanup(func() {
		listener.Close()
		<-done
	})
	return listener.Addr().String(), &count
}

func TestServeRefusesEnableSslBeforeAnythingElse(t *testing.T) {
	redisAddr, connections := countConnections(t)
	_, port := takenPort(t)
	env := serveEnv(t, writeSettings(t, port, "  enable_ssl: true\n")).with("REDIS_ADDR", redisAddr)
	invalid := filepath.Join(t.TempDir(), "settings.yml")
	if err := os.WriteFile(invalid, []byte("server:\n  enable_ssl: true\n"), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}
	for _, tt := range []struct {
		name string
		env  environment
	}{
		{"port taken", env},
		{"no Redis variables", env.without("REDIS_ADDR", "REDIS_PASSWORD", "REDIS_DB")},
		{"other settings missing", env.with("ISSUER_CONFIG_PATH", invalid)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := runProgram(t, "serve", tt.env)

			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want none", stdout)
			}
			if line := withoutTimestamps(stderr); line != sslMessage+"\n" {
				t.Errorf("stderr = %q, want only %q", line, sslMessage)
			}
			checkNoKeys(t, tt.env)
		})
	}
	if n := connections.Load(); n != 0 {
		t.Errorf("the issuer opened %d connections to Redis, want none", n)
	}
}

func TestServeStartsWithEnableSslFalse(t *testing.T) {
	redisAddr, connections := countConnections(t)
	issuer, base := startServing(t, "  enable_ssl: false\n", func(env environment) environment { return env.with("REDIS_ADDR", redisAddr) })
	requestToken(t, base, "made-up-key")

	if code, _, stderr := issuer.terminate(t); code != 0 || strings.Contains(stderr, "enable_ssl") {
		t.Errorf("exit code = %d, want 0 and nothing about enable_ssl:\n%s", code, stderr)
	}
	if connections.Load() == 0 {
		t.Error("the issuer never connected to Redis, so counting connections proves nothing")
	}
}

func TestTheShippedConfigsPassTheEnableSslCheck(t *testing.T) {
	for _, name := range []string{"configs/issuer.yml", "examples/compose/issuer.yml", "examples/deploy/issuer.yml"} {
		t.Run(name, func(t *testing.T) {
			path, err := filepath.Abs(filepath.Join("..", "..", filepath.FromSlash(name)))
			if err != nil {
				t.Fatalf("finding the config: %v", err)
			}
			env := serveEnv(t, path).without("REDIS_ADDR", "REDIS_PASSWORD", "REDIS_DB")

			code, _, stderr := runProgram(t, "serve", env)

			if code != 1 || !strings.Contains(stderr, "creating redis client: missing redis options: ") {
				t.Errorf("exit code = %d, want 1 because only the Redis variables are missing:\n%s", code, stderr)
			}
		})
	}
}

func TestTheOtherCommandsLeaveTheLogFileAlone(t *testing.T) {
	const earlier = "an earlier line\n"
	dir := t.TempDir()
	present := filepath.Join(dir, "present.log")
	absent := filepath.Join(dir, "absent.log")
	if err := os.WriteFile(present, []byte(earlier), 0o600); err != nil {
		t.Fatalf("writing the log file: %v", err)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(present, old, old); err != nil {
		t.Fatalf("setting the file's time: %v", err)
	}
	healthy, base := startServing(t, "", func(env environment) environment { return env })
	_, healthyPort, err := net.SplitHostPort(strings.TrimPrefix(base, "http://"))
	if err != nil {
		t.Fatalf("splitting %s: %v", base, err)
	}
	var port int
	if _, err := fmt.Sscan(healthyPort, &port); err != nil {
		t.Fatalf("reading the port: %v", err)
	}
	nothingListens := environment{"ISSUER_CONFIG_PATH": writeSettings(t, 1, "")}

	tests := []struct {
		name, args     string
		env            environment
		code           int
		stdout, stderr string
	}{
		{"keygen", "keygen", nil, 0, `^kid=[0-9a-f]{32}\npath=\S+\.pem\n$`, `^$`},
		{"keygen fails", "keygen", environment{"ISSUER_KEYS_DIR": present}, 1, `^$`, `^\S+ \S+ generating signing key: .+\n$`},
		{"healthcheck", "healthcheck", environment{"ISSUER_CONFIG_PATH": writeSettings(t, port, "")}, 0, `^$`, `^$`},
		{"healthcheck with enable_ssl", "healthcheck", environment{"ISSUER_CONFIG_PATH": writeSettings(t, port, "  enable_ssl: true\n")}, 0, `^$`, `^$`},
		{"healthcheck finds nothing", "healthcheck", nothingListens, 255, `^$`, `^\S+ \S+ ERROR Could not healthcheck .+\n$`},
		{"healthcheck without a config", "healthcheck", nil, 1, `^$`, `^\S+ \S+ loading issuer config: .+\n$`},
		{"unknown command", "unknown", nil, 2, `^$`, `^usage: issuer .+\n$`},
	}
	for _, tt := range tests {
		for _, logFile := range []string{absent, present, dir} {
			t.Run(tt.name+" with "+filepath.Base(logFile), func(t *testing.T) {
				env := environment{"ISSUER_KEYS_DIR": filepath.Join(t.TempDir(), "keys")}
				maps.Copy(env, tt.env)

				code, stdout, stderr := runProgram(t, tt.args, env.with("LOG_FILE", logFile))

				if code != tt.code {
					t.Errorf("exit code = %d, want %d", code, tt.code)
				}
				if !regexp.MustCompile(tt.stdout).MatchString(stdout) {
					t.Errorf("stdout = %q, want %q", stdout, tt.stdout)
				}
				if !regexp.MustCompile(tt.stderr).MatchString(stderr) {
					t.Errorf("stderr = %q, want %q", stderr, tt.stderr)
				}
				if _, err := os.Lstat(absent); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("looking for the log file gives %v, want it not to exist", err)
				}
				info, err := os.Stat(present)
				if err != nil {
					t.Fatalf("looking at the log file: %v", err)
				}
				if content := readLog(t, present); content != earlier || !info.ModTime().Equal(old) {
					t.Errorf("the log file was touched at %v and has %q", info.ModTime(), content)
				}
			})
		}
	}
	healthy.terminate(t)
}

func TestServeKeepsSecretsOutOfTheLog(t *testing.T) {
	password := rand.Text()
	const known, unknown = "known-made-up-key", "unknown-made-up-key"
	redis := miniredis.RunT(t)
	redis.RequireAuth(password)
	if err := redis.Set(gate.AuthKeyPrefix+gate.GenerateKeyHash(known), "orders"); err != nil {
		t.Fatalf("storing the key: %v", err)
	}
	for _, tt := range []struct {
		name, password           string
		knownStatus, otherStatus int
	}{
		{"right Redis password", password, http.StatusCreated, http.StatusUnauthorized},
		{"wrong Redis password", rand.Text(), http.StatusInternalServerError, http.StatusInternalServerError},
	} {
		for _, toFile := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, log file %t", tt.name, toFile), func(t *testing.T) {
				path := ""
				if toFile {
					path = filepath.Join(t.TempDir(), "issuer.log")
				}
				issuer, base := startServing(t, "", func(env environment) environment {
					return env.with("LOG_FILE", path).with("REDIS_ADDR", redis.Addr()).with("REDIS_PASSWORD", tt.password).with(startupDebugEnv, "1")
				})
				status, answer := requestToken(t, base, known)
				if status != tt.knownStatus {
					t.Errorf("POST /token with a known key = %d %s, want %d", status, answer, tt.knownStatus)
				}
				if status, body := requestToken(t, base, unknown); status != tt.otherStatus {
					t.Errorf("POST /token with an unknown key = %d %s, want %d", status, body, tt.otherStatus)
				}

				_, stdout, stderr := issuer.terminate(t)

				output := stdout + stderr
				if toFile {
					checkSilent(t, stdout, stderr)
					output += readLog(t, path)
				}
				if !strings.Contains(output, "DEBUG issuer config loaded ") {
					t.Errorf("the log lacks the debug lines:\n%s", output)
				}
				secrets := []string{known, unknown, gate.GenerateKeyHash(known), gate.GenerateKeyHash(unknown), password, tt.password, "eyJ", "PRIVATE KEY"}
				if i := slices.IndexFunc(secrets, func(secret string) bool { return strings.Contains(output, secret) }); i >= 0 {
					t.Errorf("the log shows %q:\n%s", secrets[i], output)
				}
				if status == http.StatusCreated && !strings.Contains(answer, "eyJ") {
					t.Errorf("the answer has no token: %s", answer)
				}
			})
		}
	}
}
