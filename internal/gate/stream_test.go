package gate

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mihavo/gct/internal/config"
)

func newStreamServer(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func newStreamGate(t *testing.T, upstream http.HandlerFunc) *httptest.Server {
	t.Helper()
	up := newStreamServer(t, upstream)
	table, err := buildRoutingTable([]config.RoutesConfig{{Name: "stream", Prefix: "/stream", Location: up.URL}})
	if err != nil {
		t.Fatalf("building routing table: %v", err)
	}
	return newStreamServer(t, Chain(&Handler{Routes: &table}, &LoggingMiddleware{}, &RecoveryMiddleware{}))
}

func streamDo(t *testing.T, srv *httptest.Server, method, path string, header map[string]string) (*http.Response, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, method, srv.URL+path, nil)
	if err != nil {
		t.Fatalf("building request: %v", err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s got no response: %v", method, path, err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res, cancel
}

func readStreamEvent(t *testing.T, res *http.Response, want string) {
	t.Helper()
	got := make([]byte, len(want))
	n, err := io.ReadFull(res.Body, got)
	if err != nil {
		t.Fatalf("read %q while the upstream holds the stream open, want %q: %v", got[:n], want, err)
	}
	if string(got) != want {
		t.Fatalf("read %q, want %q", got, want)
	}
}

func accessLogStatuses(buf *syncBuffer, path string) []int {
	var out []int
	for line := range strings.Lines(buf.String()) {
		var entry struct {
			Msg    string `json:"msg"`
			Path   string `json:"path"`
			Status int    `json:"status"`
		}
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		if entry.Msg == "Request Details: " && entry.Path == path {
			out = append(out, entry.Status)
		}
	}
	return out
}

func checkOneAccessLogLine(t *testing.T, gate *httptest.Server, buf *syncBuffer, path string, want int) {
	t.Helper()
	waitUntil(t, "the access log line for "+path, func() bool { return len(accessLogStatuses(buf, path)) > 0 })
	gate.Close()
	if got := accessLogStatuses(buf, path); len(got) != 1 || got[0] != want {
		t.Fatalf("access log statuses for %s = %v, want exactly [%d]", path, got, want)
	}
}

func TestStreamReachesTheClientAsItIsFlushed(t *testing.T) {
	events := []string{"data: one\n\n", "data: two\n\n", "data: three\n\n"}

	tests := []struct {
		name         string
		contentType  string
		status       int
		declared     bool
		headersFirst bool
	}{
		{name: "event stream", contentType: "text/event-stream", status: http.StatusOK},
		{name: "event stream with a charset", contentType: "text/event-stream; charset=utf-8", status: http.StatusAccepted},
		{name: "event stream with a declared length", contentType: "text/event-stream", status: http.StatusAccepted, declared: true},
		{name: "event stream with headers first", contentType: "text/event-stream", status: http.StatusAccepted, headersFirst: true},
		{name: "event stream with a declared length and headers first", contentType: "text/event-stream", status: http.StatusOK, declared: true, headersFirst: true},
		{name: "no declared length", contentType: "application/x-ndjson", status: http.StatusAccepted},
		{name: "no declared length with headers first", contentType: "application/x-ndjson", status: http.StatusAccepted, headersFirst: true},
		{name: "error status without a declared length", contentType: "text/plain", status: http.StatusInternalServerError, headersFirst: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureDefaultLog(t)
			received := make(chan struct{}, len(events)+1)
			gate := newStreamGate(t, func(w http.ResponseWriter, r *http.Request) {
				flushAndHold := func() bool {
					if err := http.NewResponseController(w).Flush(); err != nil {
						t.Errorf("upstream flush: %v", err)
						return false
					}
					select {
					case <-received:
						return true
					case <-r.Context().Done():
						return false
					}
				}
				w.Header().Set("Content-Type", tt.contentType)
				w.Header().Set("X-Stream", "yes")
				if tt.declared {
					w.Header().Set("Content-Length", strconv.Itoa(len(strings.Join(events, ""))))
				}
				w.WriteHeader(tt.status)
				if tt.headersFirst && !flushAndHold() {
					return
				}
				for _, event := range events {
					io.WriteString(w, event)
					if !flushAndHold() {
						return
					}
				}
			})

			res, _ := streamDo(t, gate, http.MethodGet, "/stream/events", nil)
			if res.StatusCode != tt.status {
				t.Fatalf("status = %d, want %d", res.StatusCode, tt.status)
			}
			if got := res.Header.Get("Content-Type"); got != tt.contentType {
				t.Errorf("Content-Type = %q, want %q", got, tt.contentType)
			}
			if got := res.Header.Get("X-Stream"); got != "yes" {
				t.Errorf("X-Stream = %q, want yes", got)
			}
			if tt.headersFirst {
				received <- struct{}{}
			}
			for _, event := range events {
				readStreamEvent(t, res, event)
				received <- struct{}{}
			}
			if rest, err := io.ReadAll(res.Body); err != nil || len(rest) != 0 {
				t.Fatalf("after the last event read %q, %v, want a clean end", rest, err)
			}
			checkOneAccessLogLine(t, gate, buf, "/stream/events", tt.status)
		})
	}
}

func TestStreamCutShortIsLoggedOnce(t *testing.T) {
	const event = "data: one\n\n"

	tests := []struct {
		name         string
		status       int
		clientLeaves bool
	}{
		{name: "client leaves", status: http.StatusOK, clientLeaves: true},
		{name: "client leaves a stream that is not 200", status: http.StatusAccepted, clientLeaves: true},
		{name: "upstream breaks off", status: http.StatusAccepted},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureDefaultLog(t)
			breakOff := make(chan struct{})
			ended := make(chan struct{})
			gate := newStreamGate(t, func(w http.ResponseWriter, r *http.Request) {
				defer close(ended)
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(tt.status)
				io.WriteString(w, event)
				http.NewResponseController(w).Flush()
				select {
				case <-breakOff:
					panic(http.ErrAbortHandler)
				case <-r.Context().Done():
				}
			})

			res, leave := streamDo(t, gate, http.MethodGet, "/stream/events", nil)
			if res.StatusCode != tt.status {
				t.Fatalf("status = %d, want %d", res.StatusCode, tt.status)
			}
			readStreamEvent(t, res, event)
			if tt.clientLeaves {
				leave()
			} else {
				close(breakOff)
				if rest, err := io.ReadAll(res.Body); !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Errorf("after the upstream broke off read %q, %v, want %v", rest, err, io.ErrUnexpectedEOF)
				}
			}
			waitClosed(t, ended, "the upstream handler ends")
			checkOneAccessLogLine(t, gate, buf, "/stream/events", tt.status)
		})
	}
}

func TestAccessLogHasTheStatusTheClientGot(t *testing.T) {
	flush := func(w http.ResponseWriter) { http.NewResponseController(w).Flush() }

	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    int
	}{
		{name: "flush only", want: http.StatusOK, handler: func(w http.ResponseWriter, r *http.Request) {
			flush(w)
		}},
		{name: "flush then body", want: http.StatusOK, handler: func(w http.ResponseWriter, r *http.Request) {
			flush(w)
			io.WriteString(w, "late")
		}},
		{name: "status then flush", want: http.StatusAccepted, handler: func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusAccepted)
			flush(w)
		}},
		{name: "early hints then status then flush", want: http.StatusAccepted, handler: func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusEarlyHints)
			w.WriteHeader(http.StatusAccepted)
			flush(w)
		}},
		{name: "flush then a status that is too late", want: http.StatusOK, handler: func(w http.ResponseWriter, r *http.Request) {
			flush(w)
			w.WriteHeader(http.StatusInternalServerError)
		}},
		{name: "flush then panic", want: http.StatusOK, handler: func(w http.ResponseWriter, r *http.Request) {
			flush(w)
			panic("after the flush")
		}},
		{name: "status then panic", want: http.StatusAccepted, handler: func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusAccepted)
			panic("after the status")
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureDefaultLog(t)
			gate := newStreamServer(t, Chain(tt.handler, &LoggingMiddleware{}, &RecoveryMiddleware{}))

			res, _ := streamDo(t, gate, http.MethodGet, "/flush", nil)
			if _, err := io.Copy(io.Discard, res.Body); err != nil {
				t.Fatalf("reading body: %v", err)
			}
			if res.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d", res.StatusCode, tt.want)
			}
			checkOneAccessLogLine(t, gate, buf, "/flush", res.StatusCode)
		})
	}
}

func TestUpgradeAcceptedByTheUpstreamIsRefused(t *testing.T) {
	for _, protocol := range []string{"websocket", "custom/1"} {
		t.Run(protocol, func(t *testing.T) {
			buf := captureDefaultLog(t)
			var accepted atomic.Int64
			gate := newStreamGate(t, func(w http.ResponseWriter, r *http.Request) {
				if got := r.Header.Get("Upgrade"); got != protocol {
					t.Errorf("upstream got Upgrade %q, want %q", got, protocol)
				}
				conn, _, err := http.NewResponseController(w).Hijack()
				if err != nil {
					t.Errorf("upstream hijack: %v", err)
					return
				}
				defer conn.Close()
				accepted.Add(1)
				if _, err := io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: "+protocol+"\r\n\r\n"); err != nil {
					t.Errorf("upstream writing 101: %v", err)
				}
			})

			res, _ := streamDo(t, gate, http.MethodGet, "/stream/socket", map[string]string{"Connection": "Upgrade", "Upgrade": protocol})
			if res.StatusCode != http.StatusBadGateway {
				t.Fatalf("status = %d, want 502", res.StatusCode)
			}
			if got := res.Header.Get("Upgrade"); got != "" {
				t.Errorf("Upgrade = %q on a refused upgrade, want none", got)
			}
			if _, err := io.Copy(io.Discard, res.Body); err != nil {
				t.Fatalf("reading body: %v", err)
			}
			checkOneAccessLogLine(t, gate, buf, "/stream/socket", http.StatusBadGateway)
			if got := accepted.Load(); got != 1 {
				t.Fatalf("upstream accepted %d upgrades, want 1", got)
			}
		})
	}
}

func TestDeclaredLengthResponseIsUnchanged(t *testing.T) {
	tests := []struct {
		name   string
		method string
		status int
		body   string
	}{
		{name: "ok", method: http.MethodGet, status: http.StatusOK, body: `{"id":1}`},
		{name: "created by a post", method: http.MethodPost, status: http.StatusCreated, body: `{"id":2}`},
		{name: "not found", method: http.MethodGet, status: http.StatusNotFound, body: `{"error":"no such item"}`},
		{name: "upstream error", method: http.MethodGet, status: http.StatusInternalServerError, body: `{"error":"broken"}`},
		{name: "empty body", method: http.MethodGet, status: http.StatusOK},
		{name: "body larger than the copy buffer", method: http.MethodGet, status: http.StatusOK, body: strings.Repeat("0123456789abcde\n", 8192)},
		{name: "head", method: http.MethodHead, status: http.StatusOK, body: `{"id":1}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureDefaultLog(t)
			length := strconv.Itoa(len(tt.body))
			gate := newStreamGate(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Content-Length", length)
				w.Header().Set("Etag", `"v1"`)
				w.Header().Add("X-Many", "a")
				w.Header().Add("X-Many", "b")
				w.WriteHeader(tt.status)
				if r.Method != http.MethodHead {
					io.WriteString(w, tt.body)
				}
			})

			res, _ := streamDo(t, gate, tt.method, "/stream/item", nil)
			if res.StatusCode != tt.status {
				t.Fatalf("status = %d, want %d", res.StatusCode, tt.status)
			}
			if got := res.Header.Values("Content-Length"); len(got) != 1 || got[0] != length {
				t.Errorf("Content-Length = %q, want [%s]", got, length)
			}
			if len(res.TransferEncoding) != 0 {
				t.Errorf("Transfer-Encoding = %q, want none", res.TransferEncoding)
			}
			if got := res.Header.Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
			if got := res.Header.Get("Etag"); got != `"v1"` {
				t.Errorf("Etag = %q, want %q", got, `"v1"`)
			}
			if got := strings.Join(res.Header.Values("X-Many"), ","); got != "a,b" {
				t.Errorf("X-Many = %q, want a,b", got)
			}
			body, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatalf("reading body: %v", err)
			}
			want := tt.body
			if tt.method == http.MethodHead {
				want = ""
			}
			if string(body) != want {
				t.Errorf("body has %d bytes, want the upstream's %d unchanged", len(body), len(want))
			}
			checkOneAccessLogLine(t, gate, buf, "/stream/item", tt.status)
		})
	}
}
