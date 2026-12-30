package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/golang-jwt/jwt/v5"
)

const portLifecycleEnv = "GCT_PORT_LIFECYCLE_PORT"

const (
	portOpened = 'o'
	portClosed = 'c'
)

func TestPortLifecycleHelperProcess(t *testing.T) {
	port, err := strconv.Atoi(os.Getenv(portLifecycleEnv))
	if err != nil {
		return
	}
	go exitWithTheParent()
	go reportOwnPort(port, os.NewFile(3, "reports"))
	main()
	os.Exit(0)
}

func reportOwnPort(port int, reports *os.File) {
	for !ownsOpenPort(port) || !accepts(port) {
		time.Sleep(time.Millisecond)
	}
	_, _ = reports.Write([]byte{portOpened})
	for ownsOpenPort(port) {
		time.Sleep(time.Millisecond)
	}
	_, _ = reports.Write([]byte{portClosed})
}

func ownsOpenPort(port int) bool {
	for fd := range 256 {
		if _, err := syscall.Getpeername(fd); err == nil {
			continue
		}
		addr, err := syscall.Getsockname(fd)
		if err != nil {
			continue
		}
		if addr, ok := addr.(*syscall.SockaddrInet4); ok && addr.Port == port {
			return true
		}
	}
	return false
}

func accepts(port int) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Second)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

type portProcess struct {
	cmd     *exec.Cmd
	addr    string
	output  statusTestLog
	reports *os.File
	exited  chan struct{}
}

func startPortProcess(t *testing.T, port int, env []string) *portProcess {
	t.Helper()
	reports, reportsEnd, err := os.Pipe()
	if err != nil {
		t.Fatalf("creating a pipe: %v", err)
	}
	t.Cleanup(func() { reports.Close() })
	defer reportsEnd.Close()
	p := &portProcess{
		cmd:     exec.Command(os.Args[0], "-test.run=^TestPortLifecycleHelperProcess$"),
		addr:    net.JoinHostPort("127.0.0.1", strconv.Itoa(port)),
		reports: reports,
		exited:  make(chan struct{}),
	}
	p.cmd.ExtraFiles = []*os.File{reportsEnd}
	p.cmd.Dir = t.TempDir()
	p.cmd.Env = append([]string{portLifecycleEnv + "=" + strconv.Itoa(port), "LOG_FILE="}, env...)
	p.cmd.Stdout = &p.output
	p.cmd.Stderr = &p.output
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

func (p *portProcess) wait(t *testing.T) (int, []string) {
	t.Helper()
	select {
	case <-p.exited:
	case <-time.After(20 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.exited
		t.Fatalf("the program didn't stop by itself, output:\n%s", strings.Join(p.output.lines(), "\n"))
	}
	return p.cmd.ProcessState.ExitCode(), p.output.lines()
}

func (p *portProcess) reported(t *testing.T, want byte) bool {
	t.Helper()
	if err := p.reports.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
		t.Fatalf("setting a deadline: %v", err)
	}
	report := make([]byte, 1)
	if _, err := io.ReadFull(p.reports, report); err != nil {
		if !errors.Is(err, io.EOF) {
			t.Fatalf("waiting for the program's report %q: %v", want, err)
		}
		return false
	}
	return report[0] == want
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
		port := free.Addr().(*net.TCPAddr).Port
		free.Close()
		p := startPortProcess(t, port, env(port))
		if p.reported(t, portOpened) {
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

	gate := startPortProcess(t, port, surroundings.env(t, port))
	if gate.reported(t, portOpened) {
		t.Error("the gate reports a port that someone else holds as its own")
	}
	code, lines := gate.wait(t)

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

	gate.output.waitFor(t, upMessage)
	gate.stop(t)
	code, lines := gate.wait(t)

	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if len(lines) != 2 || !strings.HasSuffix(lines[0], "INFO gate server is up address="+gate.addr) || !strings.HasSuffix(lines[1], "INFO gate server is down") {
		t.Errorf("output is %q, want only that the gate server is up on %s, then down", lines, gate.addr)
	}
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
	if !gate.reported(t, portClosed) {
		t.Fatal("the gate didn't close its port after the stop")
	}
	select {
	case <-gate.exited:
		t.Fatalf("the gate stopped with a request in flight:\n%s", strings.Join(gate.output.lines(), "\n"))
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
