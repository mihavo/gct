package main

import (
	"bufio"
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
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/mihavo/gct/internal/checker"
	"github.com/mihavo/gct/internal/logging"
)

const (
	blockedOutputEnv = "GCT_BLOCKED_OUTPUT_HELPER"
	readyWhenWorking = "working"
	readyWhenWriting = "writing"
	readyWhenOpening = "opening the log"

	reachedMain   = "reached main\n"
	reachedStage  = "ready\n"
	readyLimit    = 20 * time.Second
	stacksAfter   = 15 * time.Second
	quitLimit     = 3 * time.Second
	stageInterval = 50 * time.Millisecond

	tableLimit      = 2 * time.Second
	wideMargin      = 5 * time.Second
	givingUpText    = "giving up on the last table, the output is blocked"
	longTargetBytes = 300 << 10
)

func TestBlockedOutputHelperProcess(t *testing.T) {
	stage := os.Getenv(blockedOutputEnv)
	if stage == "" {
		return
	}
	reports := os.NewFile(3, "reports")
	go exitWithTheParent()
	stacks := time.AfterFunc(stacksAfter, func() {
		_, _ = fmt.Fprintf(reports, "not %q after %s, goroutines:\n%s\n", stage, stacksAfter, allStacks())
	})
	_, _ = io.WriteString(reports, reachedMain)
	go func() {
		waitForStage(stage)
		stacks.Stop()
		_, _ = io.WriteString(reports, reachedStage)
		reports.Close()
	}()
	main()
	os.Exit(0)
}

func waitForStage(stage string) {
	reached := map[string]func() bool{
		readyWhenWorking: func() bool { return len(goroutinesMatching(funcName((*checker.Checker).Check)+"(")) > 0 },
		readyWhenOpening: func() bool { return len(goroutinesMatching(funcName(logging.Setup)+"(")) > 0 },
		readyWhenWriting: func() bool {
			for _, stack := range goroutinesMatching(funcName((*checker.Checker).GatherAndPresent) + "(") {
				if strings.Contains(stack, "os.(*File).Write(") {
					return true
				}
			}
			return false
		},
	}[stage]
	for !reached() {
		time.Sleep(stageInterval)
	}
}

type lockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

type checkerSetup struct {
	stage    string
	settings string
	env      []string
	stdout   *os.File
	stderr   *os.File
}

type checkerProcess struct {
	cmd     *exec.Cmd
	log     *lockedBuffer
	since   time.Time
	ended   time.Time
	exited  chan struct{}
	reports *os.File
}

func startChecker(t *testing.T, setup checkerSetup) *checkerProcess {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.yml")
	if err := os.WriteFile(path, []byte(setup.settings), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}
	reports, reportsEnd, err := os.Pipe()
	if err != nil {
		t.Fatalf("creating a pipe: %v", err)
	}
	defer reportsEnd.Close()
	t.Cleanup(func() { reports.Close() })

	p := &checkerProcess{
		cmd:     exec.Command(os.Args[0], "-test.run=^TestBlockedOutputHelperProcess$"),
		log:     &lockedBuffer{},
		exited:  make(chan struct{}),
		reports: reports,
	}
	p.cmd.Dir = t.TempDir()
	p.cmd.ExtraFiles = []*os.File{reportsEnd}
	p.cmd.Env = append([]string{blockedOutputEnv + "=" + setup.stage, "GORACE=atexit_sleep_ms=0", "LOG_FILE=", "CHECKER_CONFIG_PATH=" + path}, setup.env...)
	p.cmd.Stdout, p.cmd.Stderr = p.log, p.log
	if setup.stdout != nil {
		p.cmd.Stdout = setup.stdout
	}
	if setup.stderr != nil {
		p.cmd.Stderr = setup.stderr
	}
	if _, err := p.cmd.StdinPipe(); err != nil {
		t.Fatalf("creating a pipe: %v", err)
	}
	p.since = time.Now()
	if err := p.cmd.Start(); err != nil {
		t.Fatalf("starting the program: %v", err)
	}
	go func() {
		_ = p.cmd.Wait()
		p.ended = time.Now()
		close(p.exited)
	}()
	t.Cleanup(func() {
		_ = p.cmd.Process.Kill()
		<-p.exited
	})
	return p
}

func (p *checkerProcess) waitUntilReady(t *testing.T) {
	t.Helper()
	if err := p.reports.SetReadDeadline(time.Now().Add(readyLimit)); err != nil {
		t.Fatalf("setting a deadline: %v", err)
	}
	reports := bufio.NewReader(p.reports)
	reported := ""
	for {
		line, err := reports.ReadString('\n')
		if line == reachedStage {
			return
		}
		reported += line
		if err != nil {
			p.failNotReady(t, err, reported)
		}
	}
}

func (p *checkerProcess) failNotReady(t *testing.T, err error, reported string) {
	t.Helper()
	stacks, inMain := strings.CutPrefix(reported, reachedMain)
	progress := "it had not reached main"
	if inMain {
		progress = "it had reached main but not the state the test waits for"
	}
	if stacks == "" {
		_ = p.cmd.Process.Signal(syscall.SIGQUIT)
		select {
		case <-p.exited:
			stacks = fmt.Sprintf("it ended with %q, and any goroutines are in the log\n", p.cmd.ProcessState)
		case <-time.After(quitLimit):
			stacks = fmt.Sprintf("it gave no goroutines and did not end within %s of SIGQUIT\n", quitLimit)
		}
	}
	t.Fatalf("the program did not get ready: %v, %s\n%slog:\n%s", err, progress, stacks, p.log)
}

func (p *checkerProcess) signal(t *testing.T, sig syscall.Signal) {
	t.Helper()
	p.since = time.Now()
	if err := p.cmd.Process.Signal(sig); err != nil {
		t.Fatalf("sending %s: %v", sig, err)
	}
}

func (p *checkerProcess) wait(t *testing.T) (int, time.Duration) {
	t.Helper()
	select {
	case <-p.exited:
	case <-time.After(20 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.exited
		t.Fatalf("the program didn't stop by itself, log:\n%s", p.log)
	}
	return p.cmd.ProcessState.ExitCode(), p.ended.Sub(p.since)
}

func checkerSettings(port int, interval string, targets ...string) string {
	settings := fmt.Sprintf("server:\n  listen_address: \"127.0.0.1\"\n  port: %d\ninterval: %s\ntimeout: 1h\nworkers: %d\ntargets:\n", port, interval, len(targets)/2)
	for i := 0; i < len(targets); i += 2 {
		settings += fmt.Sprintf("  - name: %s\n    url: \"%s/\"\n    expected_status: 200\n", targets[i], targets[i+1])
	}
	return settings
}

type testPipe struct {
	r, w   *os.File
	filled int
}

func newPipe(t *testing.T) *testPipe {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("creating a pipe: %v", err)
	}
	t.Cleanup(func() {
		r.Close()
		w.Close()
	})
	return &testPipe{r: r, w: w}
}

func newFullPipe(t *testing.T) *testPipe {
	t.Helper()
	p := newPipe(t)
	p.filled = fill(t, int(p.w.Fd()))
	return p
}

func fill(t *testing.T, fd int) int {
	t.Helper()
	if err := syscall.SetNonblock(fd, true); err != nil {
		t.Fatalf("filling a pipe: %v", err)
	}
	written := 0
	for _, size := range []int{4096, 1} {
		for {
			n, err := syscall.Write(fd, bytes.Repeat([]byte("#"), size))
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			if errors.Is(err, syscall.EAGAIN) {
				break
			}
			if err != nil {
				t.Fatalf("filling a pipe: %v", err)
			}
			written += n
		}
	}
	if err := syscall.SetNonblock(fd, false); err != nil {
		t.Fatalf("filling a pipe: %v", err)
	}
	return written
}

func (p *testPipe) readRest(chunk int, pause time.Duration) (string, error) {
	p.w.Close()
	if err := p.r.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
		return "", fmt.Errorf("setting a deadline: %w", err)
	}
	var all []byte
	buffer := make([]byte, chunk)
	for {
		n, err := p.r.Read(buffer)
		all = append(all, buffer[:n]...)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("reading the output: %w", err)
		}
		time.Sleep(pause)
	}
	if len(all) < p.filled {
		return "", fmt.Errorf("the pipe had %d bytes, want at least the %d it was filled with", len(all), p.filled)
	}
	return string(all[p.filled:]), nil
}

func (p *testPipe) rest(t *testing.T, chunk int, pause time.Duration) string {
	t.Helper()
	output, err := p.readRest(chunk, pause)
	if err != nil {
		t.Fatal(err)
	}
	return output
}

func newFullFIFO(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "log")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("creating a FIFO: %v", err)
	}
	for _, mode := range []int{syscall.O_RDONLY | syscall.O_NONBLOCK, syscall.O_WRONLY} {
		fd, err := syscall.Open(path, mode|syscall.O_CLOEXEC, 0)
		if err != nil {
			t.Fatalf("opening a FIFO: %v", err)
		}
		t.Cleanup(func() { syscall.Close(fd) })
		if mode == syscall.O_WRONLY {
			fill(t, fd)
		}
	}
	return path
}

var wholeTable = regexp.MustCompile(`round at [^\n]+\nTARGET [^\n]+\n(?:[^\n]+ (?:OK|PENDING) [^\n]*\n)+[0-9]+ targets, [0-9]+ ok, [0-9]+ not ok\n`)

func requireOnlyWholeTables(t *testing.T, output string) []string {
	t.Helper()
	tables := wholeTable.FindAllString(output, -1)
	if len(tables) == 0 || strings.Join(tables, "") != output {
		t.Fatalf("the output of %d bytes is not a row of whole tables, it has %d and ends with %q", len(output), len(tables), output[max(0, len(output)-300):])
	}
	return tables
}

func requireCount(t *testing.T, what, text, part string, want int) {
	t.Helper()
	if got := strings.Count(text, part); got != want {
		t.Errorf("%s has %q %d times, want %d:\n%s", what, part, got, want, text)
	}
}

func TestCheckerStopsTwoSecondsAfterTheSignalWhenNobodyReads(t *testing.T) {
	target, _ := countingServer(t)
	hanging, _ := hangingServer(t)
	users := []string{"users", target.URL, "stuck", hanging.URL}
	big := []string{strings.Repeat("x", longTargetBytes), target.URL}

	type running struct {
		*checkerProcess
		out *testPipe
	}
	tests := []struct {
		name     string
		start    func(t *testing.T) running
		stop     []syscall.Signal
		wantCode int
		check    func(t *testing.T, p running)
	}{
		{
			name: "every table blocks",
			start: func(t *testing.T) running {
				out := newFullPipe(t)
				return running{startChecker(t, checkerSetup{stage: readyWhenWriting, stdout: out.w, settings: checkerSettings(0, "5ms", users...)}), out}
			},
			stop: []syscall.Signal{syscall.SIGTERM},
		},
		{
			name: "every table blocks, with a server",
			start: func(t *testing.T) running {
				out := newFullPipe(t)
				return running{startChecker(t, checkerSetup{stage: readyWhenWriting, stdout: out.w, settings: checkerSettings(freePort(t), "5ms", users...)}), out}
			},
			stop: []syscall.Signal{syscall.SIGINT},
		},
		{
			name: "only the last table blocks",
			start: func(t *testing.T) running {
				out := newFullPipe(t)
				return running{startChecker(t, checkerSetup{stage: readyWhenWorking, stdout: out.w, settings: checkerSettings(0, "1h", users...)}), out}
			},
			stop: []syscall.Signal{syscall.SIGINT},
		},
		{
			name: "only the last table blocks, with a server",
			start: func(t *testing.T) running {
				out := newFullPipe(t)
				return running{startChecker(t, checkerSetup{stage: readyWhenWorking, stdout: out.w, settings: checkerSettings(freePort(t), "1h", users...)}), out}
			},
			stop: []syscall.Signal{syscall.SIGTERM},
		},
		{
			name: "the last table blocks in the middle",
			start: func(t *testing.T) running {
				out := newPipe(t)
				return running{startChecker(t, checkerSetup{stage: readyWhenWorking, stdout: out.w, settings: checkerSettings(0, "1h", big...)}), out}
			},
			stop: []syscall.Signal{syscall.SIGTERM},
			check: func(t *testing.T, p running) {
				got := p.out.rest(t, 64<<10, 0)
				if !strings.HasPrefix(got, "round at ") || strings.Contains(got, " not ok\n") {
					t.Errorf("the output has %d bytes, want the start of a table that is cut off", len(got))
				}
			},
		},
		{
			name: "an earlier table blocks in the middle",
			start: func(t *testing.T) running {
				out := newPipe(t)
				return running{startChecker(t, checkerSetup{stage: readyWhenWriting, stdout: out.w, settings: checkerSettings(0, "50ms", big...)}), out}
			},
			stop: []syscall.Signal{syscall.SIGINT},
			check: func(t *testing.T, p running) {
				if got := strings.Count(p.out.rest(t, 64<<10, 0), "round at "); got != 1 {
					t.Errorf("%d tables begun, want only the one that was cut off", got)
				}
			},
		},
		{
			name: "a second signal",
			start: func(t *testing.T) running {
				out := newFullPipe(t)
				return running{startChecker(t, checkerSetup{stage: readyWhenWriting, stdout: out.w, settings: checkerSettings(0, "5ms", users...)}), out}
			},
			stop: []syscall.Signal{syscall.SIGINT, syscall.SIGINT},
		},
		{
			name: "the log goes to the same pipe",
			start: func(t *testing.T) running {
				out := newFullPipe(t)
				return running{startChecker(t, checkerSetup{stage: readyWhenWriting, stdout: out.w, stderr: out.w, settings: checkerSettings(0, "5ms", users...)}), out}
			},
			stop: []syscall.Signal{syscall.SIGTERM},
		},
		{
			name: "LOG_FILE is a FIFO that is open but unread",
			start: func(t *testing.T) running {
				return running{startChecker(t, checkerSetup{stage: readyWhenWriting, env: []string{"LOG_FILE=" + newFullFIFO(t)}, settings: checkerSettings(freePort(t), "5ms", users...)}), nil}
			},
			stop: []syscall.Signal{syscall.SIGINT},
		},
		{
			name: "only the log is blocked",
			start: func(t *testing.T) running {
				out := newPipe(t)
				return running{startChecker(t, checkerSetup{stage: readyWhenWorking, stdout: out.w, stderr: newFullPipe(t).w, settings: checkerSettings(0, "1h", users...)}), out}
			},
			stop: []syscall.Signal{syscall.SIGTERM},
		},
		{
			name: "the port is taken",
			start: func(t *testing.T) running {
				out := newFullPipe(t)
				_, port := takenPort(t)
				return running{startChecker(t, checkerSetup{stage: readyWhenWorking, stdout: out.w, settings: checkerSettings(port, "1h", users...)}), out}
			},
			wantCode: 1,
			check: func(t *testing.T, p running) {
				requireCount(t, "the log", p.log.String(), "checker server: serving on ", 1)
				requireCount(t, "the log", p.log.String(), "address already in use", 1)
			},
		},
		{
			name: "the port is taken and the log goes to the same pipe",
			start: func(t *testing.T) running {
				out := newFullPipe(t)
				_, port := takenPort(t)
				return running{startChecker(t, checkerSetup{stage: readyWhenWorking, stdout: out.w, stderr: out.w, settings: checkerSettings(port, "1h", users...)}), out}
			},
			wantCode: 1,
		},
	}

	processes := make([]running, len(tests))
	for i, tt := range tests {
		processes[i] = tt.start(t)
	}
	for i, tt := range tests {
		if len(tt.stop) > 0 {
			processes[i].waitUntilReady(t)
			processes[i].signal(t, tt.stop[0])
		}
	}
	for i, tt := range tests {
		for _, again := range tt.stop[min(1, len(tt.stop)):] {
			waitFor(t, "the first signal arrives", func() bool {
				return strings.Contains(processes[i].log.String(), "Shutting down worker")
			})
			if err := processes[i].cmd.Process.Signal(again); err != nil {
				t.Errorf("%s: the program was gone before the second signal: %v", tt.name, err)
			}
		}
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := processes[i]
			code, elapsed := p.wait(t)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d, log:\n%s", code, tt.wantCode, p.log)
			}
			if elapsed < tableLimit || elapsed > tableLimit+wideMargin {
				t.Errorf("the program ended after %s, want about %s", elapsed, tableLimit)
			}
			if p.cmd.Stderr == p.log && p.out != nil {
				requireCount(t, "the log", p.log.String(), givingUpText, 1)
				requireCount(t, "the log", p.log.String(), "WARN "+givingUpText+" waited=2s\n", 1)
			}
			if tt.check != nil {
				tt.check(t, p)
			} else if p.out != nil && p.out.filled > 0 {
				if got := p.out.rest(t, 64<<10, 0); got != "" {
					t.Errorf("the full pipe took %q", got)
				}
			}
		})
	}
}

func TestCheckerFinishesARunningAnswerWhileItWaitsForItsOutput(t *testing.T) {
	target, _ := countingServer(t)
	out := newFullPipe(t)
	port := freePort(t)
	name := strings.Repeat("x", 4<<20)
	p := startChecker(t, checkerSetup{stage: readyWhenWriting, stdout: out.w, settings: checkerSettings(port, "500ms", name, target.URL)})
	p.waitUntilReady(t)
	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatalf("connecting: %v", err)
	}
	defer conn.Close()
	if err := conn.(*net.TCPConn).SetReadBuffer(256 << 10); err != nil {
		t.Fatalf("setting the read buffer: %v", err)
	}
	if err := conn.SetDeadline(time.Now().Add(20 * time.Second)); err != nil {
		t.Fatalf("setting a deadline: %v", err)
	}
	if _, err := io.WriteString(conn, "GET /targets HTTP/1.1\r\nHost: checker\r\n\r\n"); err != nil {
		t.Fatalf("sending a request: %v", err)
	}
	answer := bufio.NewReader(conn)
	if _, err := answer.Peek(1); err != nil {
		t.Fatalf("waiting for the start of the answer: %v", err)
	}

	p.signal(t, syscall.SIGTERM)
	waitFor(t, "the signal arrives", func() bool { return strings.Contains(p.log.String(), "Shutting down worker") })
	resp, err := http.ReadResponse(answer, nil)
	if err != nil {
		t.Fatalf("GET /targets while the checker waits: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"name":"`+name+`"`) {
		t.Errorf("GET /targets while the checker waits = %d with %d bytes, %v", resp.StatusCode, len(body), err)
	}

	code, elapsed := p.wait(t)
	if code != 0 || elapsed < tableLimit || elapsed > tableLimit+wideMargin {
		t.Errorf("the program ended after %s with exit code %d, want about %s and 0", elapsed, code, tableLimit)
	}
	requireCount(t, "the log", p.log.String(), givingUpText, 1)
}

func TestCheckerWritesTheWholeLastTableWhenSomeoneReads(t *testing.T) {
	const shutdownEnd = "INFO Shutting down scheduler...\n"
	target, _ := countingServer(t)

	t.Run("a normal reader", func(t *testing.T) {
		for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
			hanging, inFlight := hangingServer(t)
			out := newPipe(t)
			p := startChecker(t, checkerSetup{stage: readyWhenWorking, stdout: out.w, settings: checkerSettings(0, "20ms", "users", target.URL, "stuck", hanging.URL)})
			type result struct {
				output string
				err    error
			}
			read := make(chan result, 1)
			go func() {
				output, err := out.readRest(64<<10, 0)
				read <- result{output, err}
			}()
			p.waitUntilReady(t)
			waitFor(t, "a probe hangs", func() bool { return inFlight.Load() == 1 })

			p.signal(t, sig)
			code, _ := p.wait(t)
			if code != 0 {
				t.Errorf("%s: exit code = %d, want 0", sig, code)
			}
			got := <-read
			if got.err != nil {
				t.Fatal(got.err)
			}
			tables := requireOnlyWholeTables(t, got.output)
			if last := tables[len(tables)-1]; !strings.Contains(last, "PENDING") || strings.Contains(last, "canceled") {
				t.Errorf("%s: the last table shows the probe that was cut off:\n%s", sig, last)
			}
			requireCount(t, "the log", p.log.String(), "giving up", 0)
			if !strings.HasSuffix(p.log.String(), shutdownEnd) {
				t.Errorf("%s: the log does not end with the scheduler's last line:\n%s", sig, p.log)
			}
			waitFor(t, "the hanging probe is cut off", func() bool { return inFlight.Load() == 0 })
		}
	})

	t.Run("before the first round", func(t *testing.T) {
		out := newPipe(t)
		p := startChecker(t, checkerSetup{stage: readyWhenWorking, stdout: out.w, settings: checkerSettings(0, "1h", "users", target.URL)})
		p.waitUntilReady(t)
		p.signal(t, syscall.SIGTERM)
		if code, _ := p.wait(t); code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
		tables := requireOnlyWholeTables(t, out.rest(t, 64<<10, 0))
		if len(tables) != 1 || !strings.Contains(tables[0], "PENDING") {
			t.Errorf("the output is %q, want one table with a pending target", tables)
		}
		requireCount(t, "the log", p.log.String(), "giving up", 0)
	})

	t.Run("a reader that starts again", func(t *testing.T) {
		out := newFullPipe(t)
		p := startChecker(t, checkerSetup{stage: readyWhenWriting, stdout: out.w, settings: checkerSettings(0, "20ms", "users", target.URL)})
		p.waitUntilReady(t)
		p.signal(t, syscall.SIGTERM)
		waitFor(t, "the signal arrives", func() bool { return strings.Contains(p.log.String(), "Shutting down worker") })
		tables := requireOnlyWholeTables(t, out.rest(t, 64<<10, 0))
		if len(tables) != 2 {
			t.Errorf("%d tables, want the blocked one and the last one", len(tables))
		}
		if code, _ := p.wait(t); code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
		requireCount(t, "the log", p.log.String(), "giving up", 0)
	})

	t.Run("a slow reader", func(t *testing.T) {
		out := newPipe(t)
		p := startChecker(t, checkerSetup{stage: readyWhenWorking, stdout: out.w, settings: checkerSettings(0, "1h", strings.Repeat("x", longTargetBytes), target.URL)})
		p.waitUntilReady(t)
		p.signal(t, syscall.SIGINT)
		if tables := requireOnlyWholeTables(t, out.rest(t, 16<<10, 5*time.Millisecond)); len(tables) != 1 {
			t.Errorf("%d tables, want 1", len(tables))
		}
		if code, _ := p.wait(t); code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
		requireCount(t, "the log", p.log.String(), "giving up", 0)
	})

	t.Run("the port is taken", func(t *testing.T) {
		out := newPipe(t)
		_, port := takenPort(t)
		p := startChecker(t, checkerSetup{stage: readyWhenWorking, stdout: out.w, settings: checkerSettings(port, "1h", "users", target.URL)})
		if code, _ := p.wait(t); code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		if tables := requireOnlyWholeTables(t, out.rest(t, 64<<10, 0)); len(tables) != 1 {
			t.Errorf("%d tables, want 1", len(tables))
		}
		requireCount(t, "the log", p.log.String(), "checker server: serving on ", 1)
		requireCount(t, "the log", p.log.String(), "giving up", 0)
	})
}

func TestASignalDuringTheStartEndsTheCheckerAtOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("creating a FIFO: %v", err)
	}
	p := startChecker(t, checkerSetup{stage: readyWhenOpening, env: []string{"LOG_FILE=" + path}})
	p.waitUntilReady(t)
	p.signal(t, syscall.SIGTERM)
	p.wait(t)
	if status, ok := p.cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || status.Signal() != syscall.SIGTERM {
		t.Errorf("the program ended with %s, want it ended by the signal", p.cmd.ProcessState)
	}
}

func TestLogFileHasEverythingUntilTheEnd(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer target.Close()
	_, taken := takenPort(t)
	tests := []struct {
		name       string
		settings   string
		stop       bool
		wantCode   int
		wantLast   string
		wantTables int
	}{
		{"a normal stop", checkerSettings(0, "1h", "users", target.URL), true, 0, "Shutting down scheduler...", 1},
		{"a normal stop with a server", checkerSettings(freePort(t), "1h", "users", target.URL), true, 0, "Shutting down scheduler...", 1},
		{"a failed start", "workers: 1\n", false, 1, "creating checker: no targets defined", 0},
		{"a config that can't be read", "targets: 5\n", false, 1, "", 0},
		{"a server error", checkerSettings(taken, "1h", "users", target.URL), false, 1, "address already in use", 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "checker.log")
			p := startChecker(t, checkerSetup{stage: readyWhenWorking, env: []string{"LOG_FILE=" + path}, settings: tt.settings})
			if tt.stop {
				p.waitUntilReady(t)
				p.signal(t, syscall.SIGTERM)
			}
			if code, _ := p.wait(t); code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if p.log.String() != "" {
				t.Errorf("output = %q, want none with LOG_FILE set", p.log)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("reading the log file: %v", err)
			}
			lines := strings.SplitAfter(string(data), "\n")
			if len(lines) < 2 || lines[len(lines)-1] != "" || !strings.Contains(lines[len(lines)-2], tt.wantLast) {
				t.Errorf("the log file is %q, want it to end with a line with %q", data, tt.wantLast)
			}
			if got := len(wholeTable.FindAllString(string(data), -1)); got != tt.wantTables {
				t.Errorf("the log file has %d whole tables, want %d:\n%s", got, tt.wantTables, data)
			}
		})
	}
}
