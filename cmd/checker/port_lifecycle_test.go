package main

import (
	"bytes"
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
	"syscall"
	"testing"
	"time"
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
	output  bytes.Buffer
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
		t.Fatalf("the program didn't stop by itself, output:\n%s", p.output.String())
	}
	return p.cmd.ProcessState.ExitCode(), strings.Split(strings.TrimSpace(p.output.String()), "\n")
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

func checkerPortEnv(t *testing.T, port int) []string {
	t.Helper()
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(target.Close)
	path := filepath.Join(t.TempDir(), "settings.yml")
	content := fmt.Sprintf(`server:
  listen_address: "127.0.0.1"
  port: %d
interval: 1h
timeout: 5s
workers: 1
targets:
  - name: users
    url: "%s/"
    expected_status: 200
`, port, target.URL)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}
	return []string{"CHECKER_CONFIG_PATH=" + path}
}

func TestCheckerNamesTheTakenPortAndStops(t *testing.T) {
	addr, port := takenPort(t)

	checker := startPortProcess(t, port, checkerPortEnv(t, port))
	if checker.reported(t, portOpened) {
		t.Error("the checker reports a port that someone else holds as its own")
	}
	code, lines := checker.wait(t)

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	want := fmt.Sprintf("checker server: serving on %[1]s: listen tcp %[1]s: bind: address already in use", addr)
	if last := lines[len(lines)-1]; !strings.HasSuffix(last, want) {
		t.Errorf("output is %q, want it to end with %q", lines, want)
	}
}

func TestCheckerStopsCleanlyWhenIdle(t *testing.T) {
	checker := startPortProcessUntilItServes(t, func(port int) []string { return checkerPortEnv(t, port) })

	checker.stop(t)
	code, lines := checker.wait(t)

	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if output := strings.Join(lines, "\n"); strings.Contains(output, "checker server: ") {
		t.Errorf("the checker logs a server error after a stop:\n%s", output)
	}
}
