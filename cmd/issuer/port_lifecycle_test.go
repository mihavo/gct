package main

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const portLifecycleEnv = "GCT_PORT_LIFECYCLE_HELPER"

func TestPortLifecycleHelperProcess(t *testing.T) {
	if os.Getenv(portLifecycleEnv) != "1" {
		return
	}
	os.Args = []string{"issuer", "serve"}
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

func issuerPortEnv(t *testing.T, port int) []string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.yml")
	content := fmt.Sprintf(`server:
  listen_address: "127.0.0.1"
  port: %d
token_expiration_delay_minutes: 1
`, port)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}
	return []string{"ISSUER_CONFIG_PATH=" + path, "ISSUER_KEYS_DIR=" + filepath.Join(dir, "keys"), "REDIS_ADDR=127.0.0.1:1", "REDIS_PASSWORD=", "REDIS_DB=0"}
}

func TestIssuerNamesTheTakenPortAndStops(t *testing.T) {
	addr, port := takenPort(t)

	code, lines := startPortProcess(t, addr, issuerPortEnv(t, port)).wait(t)

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	want := fmt.Sprintf("issuer server: serving on %[1]s: listen tcp %[1]s: bind: address already in use", addr)
	if last := lines[len(lines)-1]; !strings.HasSuffix(last, want) {
		t.Errorf("output is %q, want it to end with %q", lines, want)
	}
	if output := strings.Join(lines, "\n"); strings.Contains(output, "issuer server is down") {
		t.Errorf("the issuer logs a normal stop after a failed start:\n%s", output)
	}
}

func TestIssuerStopsCleanlyWhenIdle(t *testing.T) {
	issuer := startPortProcessUntilItServes(t, func(port int) []string { return issuerPortEnv(t, port) })
	client := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	resp, err := client.Get("http://" + issuer.addr + "/jwks")
	if err != nil {
		t.Fatalf("GET /jwks: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET /jwks status = %d, want 200", resp.StatusCode)
	}

	issuer.stop(t)
	code, lines := issuer.wait(t)

	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if last := lines[len(lines)-1]; !strings.HasSuffix(last, "INFO issuer server is down") {
		t.Errorf("output is %q, want it to end with the issuer server is down", lines)
	}
	requirePortReusable(t, issuer.addr)
}
