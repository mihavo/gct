package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	serverHelperEnv  = "GCT_TAILER_SERVER_HELPER"
	hangingLookupEnv = "GCT_TAILER_HANGING_LOOKUP"
	lookupStarted    = "the name lookup started"
	processLimit     = 20 * time.Second
	composeStopTime  = 5 * time.Second
)

func TestServerHelperProcess(t *testing.T) {
	if os.Getenv(serverHelperEnv) != "1" {
		return
	}
	go exitWithTheParent()
	if os.Getenv(hangingLookupEnv) == "1" {
		started := sync.OnceFunc(func() { fmt.Fprintln(os.Stderr, lookupStarted) })
		net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			started()
			<-ctx.Done()
			return nil, ctx.Err()
		}}
	}
	main()
	os.Exit(0)
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type tailerProcess struct {
	cmd    *exec.Cmd
	source string
	stdout syncBuffer
	stderr syncBuffer
	exited chan struct{}
}

func startTailer(t *testing.T, server string, env ...string) *tailerProcess {
	t.Helper()
	dir := t.TempDir()
	p := &tailerProcess{source: filepath.Join(dir, "gate.log"), exited: make(chan struct{})}
	if err := os.WriteFile(p.source, []byte("written before the start\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "settings.yml")
	content := fmt.Sprintf("sources:\n  - name: gate\n    path: %q\n%s", p.source, server)
	if err := os.WriteFile(configPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	p.cmd = exec.Command(os.Args[0], "-test.run=^TestServerHelperProcess$")
	p.cmd.Dir = dir
	p.cmd.Env = append([]string{serverHelperEnv + "=1", "TAILER_CONFIG_PATH=" + configPath}, env...)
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

func (p *tailerProcess) append(t *testing.T, content string) {
	t.Helper()
	f, err := os.OpenFile(p.source, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(content); err != nil {
		t.Fatal(err)
	}
}

func (p *tailerProcess) waitFor(t *testing.T, what string, check func() bool) {
	t.Helper()
	limit := time.After(processLimit)
	for !check() {
		select {
		case <-limit:
			t.Fatalf("timed out waiting for %s, log:\n%s", what, p.stderr.String())
		case <-p.exited:
			if !check() {
				t.Fatalf("the program stopped before %s, log:\n%s", what, p.stderr.String())
			}
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func (p *tailerProcess) exitCode(t *testing.T, limit time.Duration) int {
	t.Helper()
	select {
	case <-p.exited:
	case <-time.After(limit):
		t.Fatalf("the program didn't stop within %s, log:\n%s", limit, p.stderr.String())
	}
	return p.cmd.ProcessState.ExitCode()
}

func (p *tailerProcess) stop(t *testing.T) {
	t.Helper()
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("stopping the program: %v", err)
	}
	if code := p.exitCode(t, composeStopTime); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if log := p.stderr.String(); log != "" {
		t.Errorf("log = %q, want nothing", log)
	}
}

type lineStream struct {
	run    string
	reader *bufio.Reader
	close  func()
}

func openLines(addr string) (*lineStream, error) {
	response, err := (&http.Client{Timeout: processLimit, Transport: &http.Transport{DisableKeepAlives: true}}).Get("http://" + addr + "/lines")
	if err != nil {
		return nil, err
	}
	s := &lineStream{reader: bufio.NewReader(response.Body), close: func() { response.Body.Close() }}
	var hello struct {
		Run     string   `json:"run"`
		Sources []string `json:"sources"`
	}
	event, err := s.next()
	if err == nil {
		err = json.Unmarshal([]byte(event["data"]), &hello)
	}
	if err != nil || event["event"] != "hello" || len(hello.Sources) != 1 || hello.Sources[0] != "gate" {
		s.close()
		return nil, fmt.Errorf("first event = %v, error %v", event, err)
	}
	s.run = hello.Run
	return s, nil
}

func (s *lineStream) next() (map[string]string, error) {
	event := make(map[string]string)
	for {
		part, err := s.reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		part = strings.TrimSuffix(part, "\n")
		if part == "" {
			return event, nil
		}
		field, value, _ := strings.Cut(part, ": ")
		event[field] = value
	}
}

func (s *lineStream) nextLine(t *testing.T) (string, string) {
	t.Helper()
	for {
		event, err := s.next()
		if err != nil {
			t.Fatalf("the stream ended: %v", err)
		}
		if event["event"] != "line" {
			continue
		}
		var data struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(event["data"]), &data); err != nil {
			t.Fatalf("data %q: %v", event["data"], err)
		}
		return event["id"], data.Text
	}
}

func serverBlock(port int) string {
	return fmt.Sprintf("server:\n  listen_address: \"127.0.0.1\"\n  port: %d\n", port)
}

func startServingTailer(t *testing.T) (*tailerProcess, string, *lineStream) {
	t.Helper()
	for range 5 {
		free, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr, port := free.Addr().String(), free.Addr().(*net.TCPAddr).Port
		free.Close()
		p := startTailer(t, serverBlock(port))
		limit := time.Now().Add(processLimit)
		for time.Now().Before(limit) {
			if stream, err := openLines(addr); err == nil {
				t.Cleanup(stream.close)
				return p, addr, stream
			}
			select {
			case <-p.exited:
			case <-time.After(5 * time.Millisecond):
				continue
			}
			break
		}
		if !strings.Contains(p.stderr.String(), "address already in use") {
			t.Fatalf("the tailer doesn't serve, log:\n%s", p.stderr.String())
		}
	}
	t.Fatal("every port was taken in the meantime")
	return nil, "", nil
}

const (
	writtenLines = "plain\ncrlf\r\n\nbad \xff\xe2\x82 bytes\nend\n"
	printedLines = "[gate] plain\n[gate] crlf\r\n[gate] \n[gate] bad \xff\xe2\x82 bytes\n[gate] end\n"
)

func TestTheProgramWithoutABlockOnlyPrints(t *testing.T) {
	p := startTailer(t, "")
	p.waitFor(t, "the first line", func() bool {
		p.append(t, "started\n")
		return strings.Contains(p.stdout.String(), "[gate] started\n")
	})
	p.append(t, writtenLines)
	p.waitFor(t, "the last line", func() bool { return strings.HasSuffix(p.stdout.String(), "[gate] end\n") })
	p.stop(t)
	if got := strings.ReplaceAll(p.stdout.String(), "[gate] started\n", ""); got != printedLines {
		t.Errorf("output = %q, want %q", got, printedLines)
	}
}

func TestTheProgramServesWhatItPrintsAndStopsWithPagesOpen(t *testing.T) {
	p, addr, first := startServingTailer(t)
	second, err := openLines(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer second.close()
	if first.run != second.run {
		t.Errorf("two pages of one start got the runs %q and %q", first.run, second.run)
	}
	silent, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()

	p.append(t, writtenLines)
	for _, page := range []*lineStream{first, second} {
		for i, want := range []string{"plain", "crlf", "", "bad \ufffd\ufffd\ufffd bytes", "end"} {
			id, text := page.nextLine(t)
			if wantID := fmt.Sprintf("%s-%d", page.run, i+1); id != wantID || text != want {
				t.Errorf("line %d = %q %q, want %q %q", i+1, id, text, wantID, want)
			}
		}
	}
	p.stop(t)
	if got := p.stdout.String(); got != printedLines {
		t.Errorf("output = %q, want %q", got, printedLines)
	}
}

func TestTheRunDiffersAfterARestart(t *testing.T) {
	first, _, before := startServingTailer(t)
	first.stop(t)
	_, _, after := startServingTailer(t)
	if before.run == "" || before.run == after.run {
		t.Errorf("runs = %q and %q, want two different ones", before.run, after.run)
	}
}

func TestTheProgramDoesNotStartWithoutItsPort(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	tests := []struct{ name, server, want string }{
		{"no port", "server:\n  listen_address: \"127.0.0.1\"\n", "creating tailer: server.port is missing"},
		{"empty block", "server:\n", "creating tailer: server.port is missing"},
		{"taken port", serverBlock(busy.Addr().(*net.TCPAddr).Port), fmt.Sprintf("tailer server: serving on %[1]s: listen tcp %[1]s: bind: address already in use", busy.Addr())},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := startTailer(t, tt.server)
			if code := p.exitCode(t, processLimit); code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if log := p.stderr.String(); strings.Count(log, "\n") != 1 || !strings.HasSuffix(log, tt.want+"\n") {
				t.Errorf("log = %q, want one line that ends with %q", log, tt.want)
			}
			if out := p.stdout.String(); out != "" {
				t.Errorf("output = %q, want nothing", out)
			}
		})
	}
}

func TestAStopWhileThePortOpensIsClean(t *testing.T) {
	p := startTailer(t, "server:\n  listen_address: \"slow.example.com\"\n  port: 9093\n", hangingLookupEnv+"=1")
	p.waitFor(t, "the name lookup", func() bool { return strings.Contains(p.stderr.String(), lookupStarted+"\n") })
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if code := p.exitCode(t, composeStopTime); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if log := p.stderr.String(); log != lookupStarted+"\n" {
		t.Errorf("log = %q, want no error", log)
	}
}
