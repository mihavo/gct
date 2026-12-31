package gate

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mihavo/gct/internal/config"
)

func TestParallelRequestsKeepTheirOwnRequestID(t *testing.T) {
	const (
		workers = 8
		rounds  = 5
	)
	echo := newStreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-Id", "from-upstream")
		io.WriteString(w, strings.Join(r.Header.Values("X-Request-Id"), ","))
	}))
	f := newHealthGate(t,
		config.RoutesConfig{Name: "ok", Prefix: "/ok", Location: echo.URL},
		config.RoutesConfig{Name: "dead", Prefix: "/dead", Location: deadUpstreamURL(t), ProxyBreakerFailureThreshold: 1000, ProxyRetryBaseDelay: time.Millisecond},
		config.RoutesConfig{Name: "stalled", Prefix: "/stalled", Location: newStalledUpstream(t).URL, ProxyBreakerFailureThreshold: 1000, ProxyUpstreamTimeout: 30 * time.Millisecond},
	)
	f.checker.answer(healthBody("ok", true, "dead", true, "stalled", true))
	f.start(t)
	srv := newStreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = net.JoinHostPort("10.0.0."+strings.Split(r.URL.Path, "/")[2], "5000")
		f.gate.Server.Handler.ServeHTTP(w, r)
	}))
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: workers}}
	t.Cleanup(client.CloseIdleConnections)
	signed := f.request(t, http.MethodGet, "/", nil).Header

	kinds := []struct {
		prefix, explained string
		status            int
	}{
		{"/ok", "", http.StatusOK},
		{"/anonymous", "", http.StatusUnauthorized},
		{"/nowhere", "", http.StatusNotFound},
		{"/dead", "upstream unreachable", http.StatusBadGateway},
		{"/stalled", "upstream timed out", http.StatusGatewayTimeout},
	}
	var (
		mu       sync.Mutex
		answered = map[string]string{}
		explains = map[string][]string{}
		wg       sync.WaitGroup
	)
	for worker := range workers {
		wg.Go(func() {
			for round := range rounds {
				for _, kind := range kinds {
					path := fmt.Sprintf("%s/%d/%d", kind.prefix, worker, round)
					req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+path, nil)
					if err != nil {
						t.Error(err)
						return
					}
					if kind.status != http.StatusUnauthorized {
						req.Header = signed.Clone()
					}
					res, err := client.Do(req)
					if err != nil {
						t.Error(err)
						return
					}
					body, err := io.ReadAll(res.Body)
					res.Body.Close()
					ids := res.Header.Values("X-Request-Id")
					if err != nil || res.StatusCode != kind.status || len(ids) != 1 {
						t.Errorf("%s = %d with X-Request-Id %q, %v, want %d with one ID", path, res.StatusCode, ids, err, kind.status)
						return
					}
					if kind.status == http.StatusOK && string(body) != ids[0] {
						t.Errorf("%s: the upstream got X-Request-Id %q, the client %q", path, body, ids[0])
					}
					mu.Lock()
					answered[path] = ids[0]
					if kind.explained != "" {
						explains[kind.explained] = append(explains[kind.explained], ids[0])
					}
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	srv.Close()

	seen := map[string]string{}
	lines := logLinesWith(t, f.log, "Request Details: ")
	if len(lines) != len(answered) {
		t.Errorf("%d requests in the log, want %d", len(lines), len(answered))
	}
	for _, line := range lines {
		path, _ := line["path"].(string)
		id, _ := line["RequestID"].(string)
		if id == "" || answered[path] != id {
			t.Errorf("%s has the ID %q in the log and %q in its answer", path, id, answered[path])
		}
		if other, ok := seen[id]; ok {
			t.Errorf("%s and %s share the ID %q", other, path, id)
		}
		seen[id] = path
	}
	for message, want := range explains {
		var got []string
		for _, line := range logLinesWith(t, f.log, message) {
			id, _ := line["RequestID"].(string)
			got = append(got, id)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("IDs of the %q lines = %q, want those of the answers %q", message, got, want)
		}
	}
}

func TestRequestIDNamedInConnectionStillArrives(t *testing.T) {
	buf := captureDefaultLog(t)
	received := make(chan []string, 1)
	gate := newStreamGate(t, func(w http.ResponseWriter, r *http.Request) {
		received <- r.Header.Values("X-Request-Id")
		w.Header().Set("Connection", "X-Request-Id, X-Hop")
		w.Header().Set("X-Hop", "up")
		w.Header().Set("X-Request-Id", "up-1")
		io.WriteString(w, "body")
	})
	res, _ := streamDo(t, gate, http.MethodGet, "/stream", map[string]string{"Connection": "X-Request-Id", "X-Request-Id": "from-client"})
	id := checkOneRequestID(t, buf, res.Header)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 from the upstream", res.StatusCode)
	}
	if got := <-received; !slices.Equal(got, []string{id}) {
		t.Errorf("the upstream got X-Request-Id %q, want [%q]", got, id)
	}
	for _, name := range []string{"Connection", "X-Hop"} {
		if got := res.Header.Values(name); len(got) != 0 {
			t.Errorf("the client got %s %q, want none", name, got)
		}
	}
}

func TestRequestsAnsweredBeforeTheGateHaveNoRequestID(t *testing.T) {
	buf := captureDefaultLog(t)
	gate := newStreamGate(t, func(http.ResponseWriter, *http.Request) { t.Error("the request reached the upstream") })
	for _, tt := range []struct {
		name, request string
		status        int
	}{
		{"not HTTP", "garbage\r\n\r\n", http.StatusBadRequest},
		{"large headers", "GET /stream HTTP/1.1\r\nHost: gate\r\nX-Large: " + strings.Repeat("x", 2<<20) + "\r\n\r\n", http.StatusRequestHeaderFieldsTooLarge},
		{"unknown Expect", "GET /stream HTTP/1.1\r\nHost: gate\r\nExpect: tea\r\n\r\n", http.StatusExpectationFailed},
		{"OPTIONS *", "OPTIONS * HTTP/1.1\r\nHost: gate\r\n\r\n", http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			conn, err := new(net.Dialer).DialContext(ctx, "tcp", gate.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(5 * time.Second))
			go io.WriteString(conn, tt.request)
			res, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if ids := res.Header.Values("X-Request-Id"); res.StatusCode != tt.status || len(ids) != 0 {
				t.Errorf("answer = %d with X-Request-Id %q, want %d with none", res.StatusCode, ids, tt.status)
			}
		})
	}
	gate.Close()
	if ids := loggedRequestIDs(t, buf); len(ids) != 0 {
		t.Errorf("request IDs in the log = %q, want none", ids)
	}
}
