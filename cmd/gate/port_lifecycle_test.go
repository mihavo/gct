package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/golang-jwt/jwt/v5"
)

const portLifecycleEnv = "GCT_PORT_LIFECYCLE_HELPER"

func TestPortLifecycleHelperProcess(t *testing.T) {
	if os.Getenv(portLifecycleEnv) != "1" {
		return
	}
	main()
	os.Exit(0)
}

type portProcess struct {
	cmd    *exec.Cmd
	addr   string
	output bytes.Buffer
	exited chan struct{}
}

func startPortProcess(t *testing.T, addr string, env []string) *portProcess {
	t.Helper()
	p := &portProcess{cmd: exec.Command(os.Args[0], "-test.run=^TestPortLifecycleHelperProcess$"), addr: addr, exited: make(chan struct{})}
	p.cmd.Dir = t.TempDir()
	p.cmd.Env = append([]string{portLifecycleEnv + "=1", "LOG_FILE="}, env...)
	p.cmd.Stdout = &p.output
	p.cmd.Stderr = &p.output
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

func (p *portProcess) wait(t *testing.T) (int, []string) {
	t.Helper()
	select {
	case <-p.exited:
	case <-time.After(20 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.exited
		t.Fatalf("the program didn't stop by itself, output:\n%s", p.output.String())
	}
	return p.cmd.ProcessState.ExitCode(), strings.Split(strings.TrimSpace(p.output.String()), "\n")
}

func (p *portProcess) accepts() bool {
	conn, err := net.DialTimeout("tcp", p.addr, time.Second)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func (p *portProcess) stop(t *testing.T) {
	t.Helper()
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("stopping the program: %v", err)
	}
}

func startPortProcessUntilItServes(t *testing.T, env func(port int) []string) *portProcess {
	t.Helper()
	for range 5 {
		free, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("finding a free port: %v", err)
		}
		addr := free.Addr().(*net.TCPAddr)
		free.Close()
		p := startPortProcess(t, addr.String(), env(addr.Port))
		if p.servesWithin(20 * time.Second) {
			return p
		}
		code, lines := p.wait(t)
		if !strings.Contains(strings.Join(lines, "\n"), "address already in use") {
			t.Fatalf("the program stopped with exit code %d before it served:\n%s", code, strings.Join(lines, "\n"))
		}
	}
	t.Fatal("every port was taken in the meantime")
	return nil
}

func (p *portProcess) servesWithin(limit time.Duration) bool {
	deadline := time.After(limit)
	for {
		select {
		case <-p.exited:
			return false
		case <-deadline:
			return false
		case <-time.After(5 * time.Millisecond):
			if p.accepts() {
				return true
			}
		}
	}
}

func requirePortReusable(t *testing.T, addr string) {
	t.Helper()
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("the port is still taken after the stop: %v", err)
	}
	listener.Close()
}

func takenPort(t *testing.T) (string, int) {
	t.Helper()
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("taking a port: %v", err)
	}
	t.Cleanup(func() { busy.Close() })
	return busy.Addr().String(), busy.Addr().(*net.TCPAddr).Port
}

type gateSurroundings struct {
	redis    string
	issuer   string
	upstream string
	token    string
}

func newGateSurroundings(t *testing.T, upstream http.HandlerFunc) gateSurroundings {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generating key: %v", err)
	}
	point, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatalf("encoding public key: %v", err)
	}
	x, y := base64.RawURLEncoding.EncodeToString(point[1:33]), base64.RawURLEncoding.EncodeToString(point[33:])
	issuerServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"keys":[{"kty":"EC","crv":"P-256","kid":"port-test","x":%q,"y":%q}]}`, x, y)
	}))
	t.Cleanup(issuerServer.Close)
	upstreamServer := httptest.NewServer(upstream)
	t.Cleanup(upstreamServer.Close)
	unsigned := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{"sub": "port-test", "exp": time.Now().Add(time.Hour).Unix()})
	unsigned.Header["kid"] = "port-test"
	token, err := unsigned.SignedString(key)
	if err != nil {
		t.Fatalf("signing token: %v", err)
	}
	return gateSurroundings{redis: miniredis.RunT(t).Addr(), issuer: issuerServer.URL, upstream: upstreamServer.URL, token: token}
}

func (s gateSurroundings) env(t *testing.T, port int) []string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.yml")
	content := fmt.Sprintf(`server:
  listen_address: "127.0.0.1"
  port: %d
limiter:
  bucket_size: 10
  refill_rate:
    tokens: 1
    per: 1s
jwks_refresh_interval_minutes: 5
issuer_url: "%s"
routes:
  - name: users
    prefix: /users
    location: "%s"
`, port, s.issuer, s.upstream)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}
	return []string{"GATE_CONFIG_PATH=" + path, "REDIS_ADDR=" + s.redis, "REDIS_PASSWORD=", "REDIS_DB=0"}
}

func TestGateNamesTheTakenPortAndStops(t *testing.T) {
	surroundings := newGateSurroundings(t, func(http.ResponseWriter, *http.Request) {})
	addr, port := takenPort(t)

	code, lines := startPortProcess(t, addr, surroundings.env(t, port)).wait(t)

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	want := fmt.Sprintf("gate server: serving on %[1]s: listen tcp %[1]s: bind: address already in use", addr)
	if len(lines) != 1 || !strings.HasSuffix(lines[0], want) {
		t.Errorf("output is %q, want one line that ends with %q", lines, want)
	}
}

func TestGateStopsCleanlyWhenIdle(t *testing.T) {
	surroundings := newGateSurroundings(t, func(http.ResponseWriter, *http.Request) {})
	gate := startPortProcessUntilItServes(t, func(port int) []string { return surroundings.env(t, port) })

	gate.stop(t)
	code, lines := gate.wait(t)

	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if len(lines) != 1 || !strings.HasSuffix(lines[0], "INFO gate server is down") {
		t.Errorf("output is %q, want only that the gate server is down", lines)
	}
	requirePortReusable(t, gate.addr)
}

func TestGateFinishesARequestInFlightBeforeItStops(t *testing.T) {
	arrived, release := make(chan struct{}, 1), make(chan struct{})
	releaseOnce := sync.OnceFunc(func() { close(release) })
	surroundings := newGateSurroundings(t, func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		<-release
		io.WriteString(w, "finished")
	})
	t.Cleanup(releaseOnce)
	gate := startPortProcessUntilItServes(t, func(port int) []string { return surroundings.env(t, port) })

	answer := make(chan string, 1)
	go func() {
		req, err := http.NewRequest(http.MethodGet, "http://"+gate.addr+"/users/1", nil)
		if err != nil {
			answer <- err.Error()
			return
		}
		req.Header.Set("Authorization", "Bearer "+surroundings.token)
		resp, err := (&http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{}}).Do(req)
		if err != nil {
			answer <- err.Error()
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		answer <- fmt.Sprintf("%d %s %v", resp.StatusCode, body, err)
	}()
	select {
	case <-arrived:
	case got := <-answer:
		t.Fatalf("answer = %q before the upstream was asked", got)
	case <-time.After(20 * time.Second):
		t.Fatal("the request didn't reach the upstream")
	}

	gate.stop(t)
	deadline := time.Now().Add(5 * time.Second)
	for gate.accepts() {
		if time.Now().After(deadline) {
			t.Fatal("the gate still accepts connections after the stop")
		}
		time.Sleep(5 * time.Millisecond)
	}
	select {
	case <-gate.exited:
		t.Fatalf("the gate stopped with a request in flight:\n%s", gate.output.String())
	default:
	}
	releaseOnce()

	if got, want := <-answer, "200 finished <nil>"; got != want {
		t.Errorf("answer = %q, want %q", got, want)
	}
	code, lines := gate.wait(t)
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if last := lines[len(lines)-1]; !strings.HasSuffix(last, "INFO gate server is down") {
		t.Errorf("output is %q, want it to end with the gate server is down", lines)
	}
}
