package json

import (
	"bytes"
	"context"
	"errors"
	"log"
	"log/slog"
	"maps"
	"net/http"
	"sync"
	"testing"
)

var (
	_ func(http.ResponseWriter, int, any)    = Write
	_ func(http.ResponseWriter, string, int) = WriteError
)

type recordingHandler struct {
	mu      sync.Mutex
	records []slog.Record
}

func (h *recordingHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *recordingHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, r.Clone())
	return nil
}

func (h *recordingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h *recordingHandler) WithGroup(string) slog.Handler { return h }

func (h *recordingHandler) all() []slog.Record {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]slog.Record(nil), h.records...)
}

func captureLogs(t *testing.T) *recordingHandler {
	t.Helper()
	previous, output, flags := slog.Default(), log.Writer(), log.Flags()
	h := &recordingHandler{}
	slog.SetDefault(slog.New(h))
	t.Cleanup(func() {
		slog.SetDefault(previous)
		log.SetOutput(output)
		log.SetFlags(flags)
	})
	return h
}

type clientView struct {
	header   http.Header
	statuses []int
	sent     http.Header
	body     bytes.Buffer
	limit    int
	err      error
}

func (c *clientView) Header() http.Header { return c.header }

func (c *clientView) WriteHeader(status int) {
	c.statuses = append(c.statuses, status)
	if c.sent == nil {
		c.sent = c.header.Clone()
	}
}

func (c *clientView) Write(p []byte) (int, error) {
	if len(c.statuses) == 0 {
		c.WriteHeader(http.StatusOK)
	}
	if c.err == nil {
		return c.body.Write(p)
	}
	n, _ := c.body.Write(p[:min(c.limit, len(p))])
	return n, c.err
}

func TestResponsesAndTheirLogLines(t *testing.T) {
	errGone := errors.New("client is gone")
	unencodable := map[string]any{"status": "ok", "broken": make(chan int)}
	write := func(status int, data any) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) { Write(w, status, data) }
	}
	writeError := func(message string, status int) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) { WriteError(w, message, status) }
	}
	tests := []struct {
		name       string
		call       func(http.ResponseWriter)
		writeErr   error
		limit      int
		wantStatus int
		wantBody   string
		wantWarn   bool
	}{
		{
			name:       "Write succeeds",
			call:       write(http.StatusCreated, map[string]string{"token": "abc"}),
			wantStatus: http.StatusCreated,
			wantBody:   "{\"token\":\"abc\"}\n",
		},
		{
			name:       "Write of nil succeeds",
			call:       write(http.StatusOK, nil),
			wantStatus: http.StatusOK,
			wantBody:   "null\n",
		},
		{
			name:       "WriteError succeeds",
			call:       writeError("invalid api key", http.StatusUnauthorized),
			wantStatus: http.StatusUnauthorized,
			wantBody:   "{\"error\":\"invalid api key\"}\n",
		},
		{
			name:       "WriteError replaces invalid UTF-8",
			call:       writeError("bad \xff byte", http.StatusNotFound),
			wantStatus: http.StatusNotFound,
			wantBody:   "{\"error\":\"bad \ufffd byte\"}\n",
		},
		{
			name:       "Write to a client that is gone",
			call:       write(http.StatusOK, map[string]string{"status": "ok"}),
			writeErr:   errGone,
			wantStatus: http.StatusOK,
			wantWarn:   true,
		},
		{
			name:       "Write to a client that leaves halfway",
			call:       write(http.StatusOK, map[string]string{"status": "ok"}),
			writeErr:   errGone,
			limit:      5,
			wantStatus: http.StatusOK,
			wantBody:   "{\"sta",
			wantWarn:   true,
		},
		{
			name:       "WriteError to a client that is gone",
			call:       writeError("service unavailable", http.StatusBadGateway),
			writeErr:   errGone,
			wantStatus: http.StatusBadGateway,
			wantWarn:   true,
		},
		{
			name:       "WriteError to a client that leaves halfway",
			call:       writeError("service unavailable", http.StatusBadGateway),
			writeErr:   errGone,
			limit:      8,
			wantStatus: http.StatusBadGateway,
			wantBody:   "{\"error\"",
			wantWarn:   true,
		},
		{
			name:       "Write of a value that has no JSON form",
			call:       write(http.StatusAccepted, unencodable),
			wantStatus: http.StatusAccepted,
			wantWarn:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLogs(t)
			client := &clientView{
				header: http.Header{"X-Request-Id": {"42"}},
				limit:  tt.limit,
				err:    tt.writeErr,
			}

			tt.call(client)

			if len(client.statuses) != 1 || client.statuses[0] != tt.wantStatus {
				t.Errorf("statuses sent = %v, want only %d", client.statuses, tt.wantStatus)
			}
			wantHeader := http.Header{"X-Request-Id": {"42"}, "Content-Type": {"application/json"}}
			sameValues := func(a, b []string) bool { return len(a) == 1 && len(b) == 1 && a[0] == b[0] }
			if !maps.EqualFunc(client.sent, wantHeader, sameValues) {
				t.Errorf("headers sent = %v, want %v", client.sent, wantHeader)
			}
			if !maps.EqualFunc(client.header, wantHeader, sameValues) {
				t.Errorf("headers after the call = %v, want %v", client.header, wantHeader)
			}
			if got := client.body.String(); got != tt.wantBody {
				t.Errorf("body = %q, want %q", got, tt.wantBody)
			}

			records := logs.all()
			if !tt.wantWarn {
				if len(records) != 0 {
					t.Fatalf("%d log lines for a successful write, want none: %v", len(records), records)
				}
				return
			}
			if len(records) != 1 {
				t.Fatalf("%d log lines, want exactly one: %v", len(records), records)
			}
			if records[0].Level != slog.LevelWarn {
				t.Errorf("level = %v, want WARN", records[0].Level)
			}
			var logged error
			records[0].Attrs(func(a slog.Attr) bool {
				if err, ok := a.Value.Any().(error); ok {
					logged = err
				}
				return true
			})
			if logged == nil {
				t.Fatal("the log line does not carry the error")
			}
			if tt.writeErr != nil && !errors.Is(logged, tt.writeErr) {
				t.Errorf("logged error = %v, want %v", logged, tt.writeErr)
			}
		})
	}
}
