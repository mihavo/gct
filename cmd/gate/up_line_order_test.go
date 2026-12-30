package main

import (
	"bytes"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type pausedLog struct {
	arrived chan string
	release chan struct{}
}

func (l pausedLog) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte(upMessage)) {
		l.arrived <- string(p)
		<-l.release
	}
	return len(p), nil
}

func TestTheUpLineIsWrittenAfterThePortsOpenAndBeforeAnythingIsServed(t *testing.T) {
	for _, withStatus := range []bool{false, true} {
		name := "without a status server"
		if withStatus {
			name = "with a status server"
		}
		t.Run(name, func(t *testing.T) {
			log := pausedLog{arrived: make(chan string, 1), release: make(chan struct{})}
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(log, nil)))
			t.Cleanup(func() { slog.SetDefault(previous) })
			clients, status := watchServer(answerWith("client")), watchedServer{}
			keys := []string{" address="}
			if withStatus {
				status = watchServer(answerWith("status"))
				keys = append(keys, " status_address=")
			}

			runBoth(t, clients, status)
			t.Cleanup(func() { close(log.release) })
			line := within(t, "the up line", log.arrived)

			for _, key := range keys {
				_, rest, _ := strings.Cut(strings.TrimSpace(line), key)
				addr, _, _ := strings.Cut(rest, " ")
				conn, err := net.Dial("tcp", addr)
				if err != nil {
					t.Errorf("connecting to%s%s while the line is written: %v", key, addr, err)
					continue
				}
				conn.Close()
			}
			select {
			case <-clients.serving:
				t.Error("clients are served before the line is written")
			case <-status.serving:
				t.Error("the status is served before the line is written")
			case <-time.After(100 * time.Millisecond):
			}
		})
	}
}

func TestTheOnlyServerThatFailsLaterStopsTheGate(t *testing.T) {
	log := captureStatusTestLog(t)
	clients := watchServer(answerWith("client"))
	_, result := runBoth(t, clients, watchedServer{})
	within(t, "clients are served", clients.serving).Close()

	if err := within(t, "the end after the failure", result); !errors.Is(err, net.ErrClosed) {
		t.Errorf("run() = %v, want an error wrapping %v", err, net.ErrClosed)
	}
	if lines := log.lines(); len(lines) != 1 || !strings.Contains(lines[0], upMessage) {
		t.Errorf("log = %q, want only that the gate is up", lines)
	}
}

func TestTheUpLineGoesToTheLogFile(t *testing.T) {
	surroundings := newGateSurroundings(t, func(http.ResponseWriter, *http.Request) {})
	path := filepath.Join(t.TempDir(), "gate.log")
	p := startPortProcess(t, 0, append(surroundings.env(t, 0), "LOG_FILE="+path))
	read := func() string {
		content, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("reading the log file: %v", err)
		}
		return string(content)
	}
	for deadline := time.Now().Add(statusTestPatience); !strings.Contains(read(), upMessage); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("log file = %q, want %q in it", read(), upMessage)
		}
	}

	p.stop(t)
	code, output := p.wait(t)

	if code != 0 || strings.Join(output, "") != "" {
		t.Errorf("exit code = %d and output %q, want 0 and none", code, output)
	}
	lines := strings.Split(strings.TrimSpace(read()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "INFO gate server is up address=127.0.0.1:") || !strings.HasSuffix(lines[1], "INFO gate server is down") {
		t.Errorf("log file has %q, want only that the gate server is up, then down", lines)
	}
}
