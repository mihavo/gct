package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/mihavo/gct/internal/gate"
)

const statusTestPatience = 20 * time.Second

type statusTestLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *statusTestLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *statusTestLog) lines() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Split(strings.TrimSuffix(l.buf.String(), "\n"), "\n")
}

func (l *statusTestLog) waitFor(t *testing.T, text string) {
	t.Helper()
	deadline := time.Now().Add(statusTestPatience)
	for !strings.Contains(strings.Join(l.lines(), "\n"), text) {
		if time.Now().After(deadline) {
			t.Fatalf("log = %q, want %q in it", l.lines(), text)
		}
		time.Sleep(time.Millisecond)
	}
}

func captureStatusTestLog(t *testing.T) *statusTestLog {
	t.Helper()
	log := &statusTestLog{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return log
}

func checkOneStatusError(t *testing.T, log *statusTestLog) {
	t.Helper()
	lines := log.lines()
	if len(lines) != 2 || !strings.Contains(lines[0], upMessage) || !strings.Contains(lines[1], `level=ERROR msg="status server failed"`) {
		t.Errorf("log = %q, want that the gate is up and one error about the status server", lines)
	}
}

type watchedServer struct {
	server  *http.Server
	serving chan net.Listener
}

func watchServer(handler http.HandlerFunc) watchedServer {
	serving := make(chan net.Listener, 1)
	return watchedServer{serving: serving, server: &http.Server{Addr: "127.0.0.1:0", Handler: handler, BaseContext: func(l net.Listener) context.Context {
		serving <- l
		return context.Background()
	}}}
}

func within[T any](t *testing.T, what string, happened <-chan T) T {
	t.Helper()
	select {
	case value := <-happened:
		return value
	case <-time.After(statusTestPatience):
		t.Fatalf("timed out waiting: %s", what)
	}
	panic("unreachable")
}

func answerWith(text string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, text) }
}

func askOnce(addr, path, token string) string {
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+path, nil)
	if err != nil {
		return err.Error()
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: statusTestPatience, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Do(req)
	if err != nil {
		return err.Error()
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err.Error()
	}
	return fmt.Sprintf("%d %s", resp.StatusCode, strings.TrimSpace(string(body)))
}

func runBoth(t *testing.T, clients, status watchedServer) (stop func(), result <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done, ended := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(ended)
		done <- run(ctx, &gate.Gate{Server: clients.server, StatusServer: status.server})
	}()
	t.Cleanup(func() {
		cancel()
		within(t, "the end of the gate", ended)
	})
	return cancel, done
}

func waitUntilRefused(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(statusTestPatience)
	for {
		conn, err := net.Dial("tcp", addr)
		if errors.Is(err, syscall.ECONNREFUSED) {
			return
		}
		if err == nil {
			conn.Close()
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s stays open, last dial: %v", addr, err)
		}
		time.Sleep(time.Millisecond)
	}
}

func openTestPorts() map[int]bool {
	ports := make(map[int]bool)
	for fd := range 256 {
		if addr, err := syscall.Getsockname(fd); err == nil {
			if addr, ok := addr.(*syscall.SockaddrInet4); ok {
				ports[addr.Port] = true
			}
		}
	}
	return ports
}

func TestStatusServerThatFailsLaterLeavesClientsAlone(t *testing.T) {
	log := captureStatusTestLog(t)
	clients, status := watchServer(answerWith("client")), watchServer(answerWith("status"))
	stop, result := runBoth(t, clients, status)
	clientAddr := within(t, "clients are served", clients.serving).Addr().String()
	statusListener := within(t, "the status is served", status.serving)
	if got := askOnce(statusListener.Addr().String(), "/", ""); got != "200 status" {
		t.Fatalf("status answer = %q", got)
	}

	statusListener.Close()
	log.waitFor(t, "status server failed")
	checkOneStatusError(t, log)
	for range 3 {
		if got := askOnce(clientAddr, "/", ""); got != "200 client" {
			t.Fatalf("client answer after the status server failed = %q", got)
		}
	}
	select {
	case err := <-result:
		t.Fatalf("run() = %v after the status server failed, want it to go on", err)
	default:
	}
	stop()
	if err := within(t, "the end after a stop", result); err != nil {
		t.Errorf("run() = %v, want nil", err)
	}
	checkOneStatusError(t, log)
}

func TestStatusServerThatDoesNotCloseInTimeIsOnlyLogged(t *testing.T) {
	log := captureStatusTestLog(t)
	arrived, release := make(chan struct{}, 1), make(chan struct{})
	t.Cleanup(sync.OnceFunc(func() { close(release) }))
	clients := watchServer(answerWith("client"))
	status := watchServer(func(http.ResponseWriter, *http.Request) {
		arrived <- struct{}{}
		<-release
	})
	stop, result := runBoth(t, clients, status)
	within(t, "clients are served", clients.serving)
	statusAddr := within(t, "the status is served", status.serving).Addr().String()
	go askOnce(statusAddr, "/", "")
	within(t, "the status request", arrived)

	stopped := time.Now()
	stop()
	if err := within(t, "the end after a stop", result); err != nil {
		t.Errorf("run() = %v, want nil", err)
	}
	if took := time.Since(stopped); took < shutdownTimeout || took > shutdownTimeout+4*time.Second {
		t.Errorf("run() ended %v after the stop, want about %v", took, shutdownTimeout)
	}
	checkOneStatusError(t, log)
}

func TestStatusRequestInFlightIsAnsweredBeforeTheGateStops(t *testing.T) {
	log := captureStatusTestLog(t)
	arrived, release := make(chan struct{}, 1), make(chan struct{})
	releaseOnce := sync.OnceFunc(func() { close(release) })
	t.Cleanup(releaseOnce)
	clients := watchServer(answerWith("client"))
	status := watchServer(func(w http.ResponseWriter, _ *http.Request) {
		arrived <- struct{}{}
		<-release
		io.WriteString(w, "finished")
	})
	stop, result := runBoth(t, clients, status)
	clientAddr := within(t, "clients are served", clients.serving).Addr().String()
	statusAddr := within(t, "the status is served", status.serving).Addr().String()
	answer := make(chan string, 1)
	go func() { answer <- askOnce(statusAddr, "/", "") }()
	within(t, "the status request", arrived)

	stop()
	waitUntilRefused(t, clientAddr)
	waitUntilRefused(t, statusAddr)
	select {
	case err := <-result:
		t.Fatalf("run() = %v with a status request in flight", err)
	default:
	}
	releaseOnce()
	if got := within(t, "the status answer", answer); got != "200 finished" {
		t.Errorf("status answer = %q, want 200 finished", got)
	}
	if err := within(t, "the end after a stop", result); err != nil {
		t.Errorf("run() = %v, want nil", err)
	}
	if lines := log.lines(); len(lines) != 1 || !strings.Contains(lines[0], upMessage) {
		t.Errorf("log = %q, want only that the gate is up", lines)
	}
}

func TestServerForClientsThatFailsLaterStopsTheGate(t *testing.T) {
	log := captureStatusTestLog(t)
	clients, status := watchServer(answerWith("client")), watchServer(answerWith("status"))
	_, result := runBoth(t, clients, status)
	statusAddr := within(t, "the status is served", status.serving).Addr().String()
	within(t, "clients are served", clients.serving).Close()

	if err := within(t, "the end after the failure", result); err == nil {
		t.Error("run() = nil after the server for clients failed, want an error")
	}
	if got := askOnce(statusAddr, "/", ""); !strings.Contains(got, "connection refused") {
		t.Errorf("the status port still answers %q", got)
	}
	if lines := log.lines(); len(lines) != 1 || !strings.Contains(lines[0], upMessage) {
		t.Errorf("log = %q, want only that the gate is up", lines)
	}
}

func TestStopWhileAPortOpens(t *testing.T) {
	for _, hanging := range []string{"status", "clients", "the only port"} {
		t.Run(hanging, func(t *testing.T) {
			log := captureStatusTestLog(t)
			asked, released := make(chan struct{}, 16), make(chan struct{})
			saved := net.DefaultResolver
			net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
				asked <- struct{}{}
				select {
				case <-ctx.Done():
				case <-released:
				}
				return nil, errors.New("no name server")
			}}
			t.Cleanup(func() {
				close(released)
				net.DefaultResolver = saved
			})
			clients, status := watchServer(answerWith("client")), watchServer(answerWith("status"))
			slow := status
			if hanging != "status" {
				slow = clients
			}
			if hanging == "the only port" {
				status = watchedServer{}
			}
			slow.server.Addr = "slow.example.com:9092"
			before := openTestPorts()

			stop, result := runBoth(t, clients, status)
			within(t, "the name lookup", asked)
			opened := 0
			for port := range openTestPorts() {
				if !before[port] {
					opened++
				}
			}
			if want := map[string]int{"status": 0, "clients": 1, "the only port": 0}[hanging]; opened != want {
				t.Errorf("%d ports are open during the lookup, want %d", opened, want)
			}
			stop()
			if err := within(t, "the end after a stop", result); err != nil {
				t.Errorf("run() = %v, want nil", err)
			}
			for port := range openTestPorts() {
				if !before[port] {
					t.Errorf("port %d stays open after a stop", port)
				}
			}
			if len(clients.serving)+len(status.serving) != 0 {
				t.Error("a server served before both ports were open")
			}
			if lines := log.lines(); lines[0] != "" {
				t.Errorf("log = %q, want nothing", lines)
			}
		})
	}
}

func withStatusBlock(t *testing.T, env []string, block string) []string {
	t.Helper()
	path := strings.TrimPrefix(env[0], "GATE_CONFIG_PATH=")
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("opening the config: %v", err)
	}
	defer file.Close()
	if _, err := io.WriteString(file, "status_server:\n"+block); err != nil {
		t.Fatalf("writing the config: %v", err)
	}
	return env
}

func statusBlock(port int) string {
	return fmt.Sprintf("  listen_address: \"127.0.0.1\"\n  port: %d\n", port)
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("finding a free port: %v", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func TestGateDoesNotStartWithoutBothPorts(t *testing.T) {
	surroundings := newGateSurroundings(t, func(http.ResponseWriter, *http.Request) {})
	for _, tt := range []struct {
		name  string
		ports func(t *testing.T) (clients int, block string)
		want  string
	}{
		{"block without a port", func(t *testing.T) (int, string) { return freePort(t), "  listen_address: \"127.0.0.1\"\n" },
			"gate init failed: status_server.port is missing"},
		{"empty block", func(t *testing.T) (int, string) { return freePort(t), "" },
			"gate init failed: status_server.port is missing"},
		{"status port taken", func(t *testing.T) (int, string) {
			_, port := takenPort(t)
			return freePort(t), statusBlock(port)
		}, "gate server: status server: serving on STATUS: listen tcp STATUS: bind: address already in use"},
		{"port for clients taken", func(t *testing.T) (int, string) {
			_, port := takenPort(t)
			return port, statusBlock(freePort(t))
		}, "gate server: serving on CLIENTS: listen tcp CLIENTS: bind: address already in use"},
		{"the same port twice", func(t *testing.T) (int, string) {
			_, port := takenPort(t)
			return port, statusBlock(port)
		}, "gate init failed: server.port and status_server.port are both PORT, but they must differ"},
		{"the same port on every address", func(t *testing.T) (int, string) {
			_, port := takenPort(t)
			return port, fmt.Sprintf("  port: %d\n", port)
		}, "gate init failed: server.port and status_server.port are both PORT, but they must differ"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			clients, block := tt.ports(t)
			p := startPortProcess(t, clients, withStatusBlock(t, surroundings.env(t, clients), block))
			code, lines := p.wait(t)
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			_, statusPort, _ := strings.Cut(block, "port: ")
			want := strings.NewReplacer("STATUS", "127.0.0.1:"+strings.TrimSpace(statusPort), "CLIENTS", p.addr, "PORT", strconv.Itoa(clients)).Replace(tt.want)
			if len(lines) != 1 || !strings.HasSuffix(lines[0], want) {
				t.Errorf("output is %q, want one line that ends with %q", lines, want)
			}
		})
	}
}

func TestGateServesItsStatusAlsoWithoutRedisAndLogsNoStatusRequest(t *testing.T) {
	surroundings := newGateSurroundings(t, answerWith("upstream"))
	redis := miniredis.RunT(t)
	surroundings.redis = redis.Addr()
	statusPort := 0
	p := startPortProcessUntilItServes(t, func(port int) []string {
		statusPort = freePort(t)
		return withStatusBlock(t, surroundings.env(t, port), statusBlock(statusPort))
	})
	statusAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(statusPort))
	if got := askOnce(p.addr, "/users/1", surroundings.token); got != "200 upstream" {
		t.Fatalf("client answer = %q", got)
	}
	redis.Close()
	for range 5 {
		got := askOnce(statusAddr, "/routes", "")
		body, ok := strings.CutPrefix(got, "200 ")
		var status struct {
			Checker string
			Routes  []struct{ Name, Handling string }
		}
		if err := json.Unmarshal([]byte(body), &status); !ok || err != nil {
			t.Fatalf("status answer = %q: %v", got, err)
		}
		if status.Checker != "not_used" || len(status.Routes) != 1 || status.Routes[0].Name != "users" || status.Routes[0].Handling != "forwarded" {
			t.Errorf("status answer = %s", body)
		}
	}
	if got := askOnce(statusAddr, "/users/1", surroundings.token); !strings.HasPrefix(got, "404 ") {
		t.Errorf("a route on the status port = %q, want 404", got)
	}
	if got := askOnce(p.addr, "/routes", ""); !strings.HasPrefix(got, "401 ") {
		t.Errorf("the status on the port for clients = %q, want 401", got)
	}

	p.stop(t)
	code, lines := p.wait(t)
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	requests := 0
	for _, line := range lines {
		if strings.Contains(line, "Request Details") {
			requests++
		}
	}
	if requests != 2 || !strings.HasSuffix(lines[len(lines)-1], "INFO gate server is down") {
		t.Errorf("%d requests in the log, want the 2 of clients, and the end last:\n%s", requests, strings.Join(lines, "\n"))
	}
}
