package gate

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/textproto"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mihavo/gct/internal/config"
)

const (
	overHTTP1    = "HTTP/1.1"
	overTLSHTTP1 = "HTTP/1.1 with TLS"
	overHTTP2    = "HTTP/2"
)

type upgradeGate struct {
	srv       *httptest.Server
	upstream  *httptest.Server
	transport *http.Transport
	breaker   *breaker
	conns     *trackedConns
	log       *syncBuffer
}

func newUpgradeGate(t *testing.T, protocol string, route config.RoutesConfig, handler http.HandlerFunc) *upgradeGate {
	t.Helper()
	wantMajor := 1
	if protocol == overHTTP2 {
		wantMajor = 2
	}
	upstream := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != wantMajor {
			t.Errorf("the upstream was called over %s, want HTTP/%d", r.Proto, wantMajor)
		}
		handler(w, r)
	}))
	upstream.Config.ErrorLog = log.New(io.Discard, "", 0)
	if protocol == overHTTP1 {
		upstream.Start()
	} else {
		upstream.EnableHTTP2 = protocol == overHTTP2
		upstream.StartTLS()
	}
	t.Cleanup(upstream.Close)

	route.Name, route.Prefix, route.Location = "switch", "/switch", withUser(t, upstream.URL, "user:phony-pw")
	h, table := newBreakerGate(t, route)
	retry, ok := routeTransport(t, table, route.Name).next.(*retryTransport)
	if !ok {
		t.Fatalf("the breaker wraps %T, want *retryTransport", routeTransport(t, table, route.Name).next)
	}
	transport, ok := retry.transport.(*http.Transport)
	if !ok {
		t.Fatalf("the route's transport is %T, want *http.Transport", retry.transport)
	}
	if upstream.TLS != nil {
		roots := x509.NewCertPool()
		roots.AddCert(upstream.Certificate())
		transport.TLSClientConfig = &tls.Config{RootCAs: roots}
	}
	conns := &trackedConns{}
	dial := transport.DialContext
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return conns.track(conn), nil
	}
	t.Cleanup(transport.CloseIdleConnections)

	buf := captureDefaultLog(t)
	return &upgradeGate{
		srv:       newStreamServer(t, Chain(h, &LoggingMiddleware{}, &RecoveryMiddleware{})),
		upstream:  upstream,
		transport: transport,
		breaker:   routeBreaker(t, table, route.Name),
		conns:     conns,
		log:       buf,
	}
}

type upgradeAnswer struct {
	code   int
	header http.Header
	body   string
	hints  []int
}

func (g *upgradeGate) do(t *testing.T, method, path, protocol, body string) upgradeAnswer {
	t.Helper()
	var hints []int
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		Got1xxResponse: func(code int, _ textproto.MIMEHeader) error {
			hints = append(hints, code)
			return nil
		},
	})
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.srv.URL+path, reader)
	if err != nil {
		t.Fatalf("building request: %v", err)
	}
	if protocol != "" {
		req.Header.Set("Connection", "Upgrade")
		req.Header.Set("Upgrade", protocol)
	}
	res, err := g.srv.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s got no response: %v", method, path, err)
	}
	defer res.Body.Close()
	got, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("reading body: %v", err)
	}
	return upgradeAnswer{code: res.StatusCode, header: res.Header, body: string(got), hints: hints}
}

func checkSwitchRefused(t *testing.T, got upgradeAnswer, method string) {
	t.Helper()
	if got.code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502; body %q", got.code, got.body)
	}
	want := `{"error":"service unavailable"}`
	if method == http.MethodHead {
		want = ""
	}
	if strings.TrimSpace(got.body) != want {
		t.Errorf("body = %q, want %q", got.body, want)
	}
	if ct := got.header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if ids := got.header.Values("X-Request-Id"); len(ids) != 1 || ids[0] == "" {
		t.Errorf("X-Request-Id = %q, want exactly one", ids)
	}
	for name := range got.header {
		if !slices.Contains([]string{"Content-Type", "Content-Length", "Date", "X-Request-Id"}, name) {
			t.Errorf("the 502 has the header %s: %q", name, got.header[name])
		}
	}
}

func (g *upgradeGate) checkNoConnectionLeft(t *testing.T, protocol string, wantOpened int) {
	t.Helper()
	wantOpen := 0
	if protocol == overHTTP2 {
		wantOpened, wantOpen = 1, 1
	}
	waitUntil(t, fmt.Sprintf("the gate has %d upstream connections open", wantOpen), func() bool {
		_, open, _ := g.conns.counts()
		return open == wantOpen
	})
	if opened, _, _ := g.conns.counts(); opened != wantOpened {
		t.Errorf("the gate opened %d upstream connections, want %d", opened, wantOpened)
	}
}

func switchProtocols(t *testing.T, w http.ResponseWriter, r *http.Request, header http.Header) {
	t.Helper()
	if r.ProtoMajor == 2 {
		maps.Copy(w.Header(), header)
		w.WriteHeader(http.StatusSwitchingProtocols)
		<-r.Context().Done()
		return
	}
	conn, _, err := http.NewResponseController(w).Hijack()
	if err != nil {
		t.Errorf("upstream hijack: %v", err)
		return
	}
	defer conn.Close()
	var answer strings.Builder
	answer.WriteString("HTTP/1.1 101 Switching Protocols\r\n")
	header.Write(&answer)
	answer.WriteString("\r\n")
	io.WriteString(conn, answer.String())
	io.Copy(io.Discard, conn)
}

func switchTo(protocol string) http.Header {
	return http.Header{"Connection": {"Upgrade"}, "Upgrade": {protocol}}
}

func TestUpgradeNeverReachesTheUpstream(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
	}{
		{"websocket", []string{"Connection: Upgrade", "Upgrade: websocket"}},
		{"mixed case", []string{"cOnNeCtIoN: uPgRaDe", "uPGRADE: WebSocket"}},
		{"several protocols", []string{"Connection: Upgrade", "Upgrade: h2c, websocket, custom/1"}},
		{"several lines", []string{"Connection: keep-alive", "Upgrade: h2c", "Connection: Upgrade", "Upgrade: websocket"}},
		{"empty value", []string{"Connection: Upgrade", "Upgrade:"}},
		{"empty value before another", []string{"Connection: Upgrade", "Upgrade:", "Upgrade: websocket"}},
		{"value that is not ASCII", []string{"Connection: Upgrade", "Upgrade: h\xc3\xa9"}},
		{"value that is not UTF-8", []string{"Connection: Upgrade", "Upgrade: \xff"}},
		{"value with a tab", []string{"Connection: Upgrade", "Upgrade: a\tb"}},
		{"connection only", []string{"Connection: Upgrade"}},
		{"upgrade only", []string{"Upgrade: websocket"}},
		{"other tokens", []string{"Connection: keep-alive, X-Hop , upgrade,HTTP2-Settings", "Upgrade: h2c", "X-Hop: 1", "HTTP2-Settings: AAMAAABk"}},
		{"token listed twice", []string{"Connection: Upgrade, upgrade", "Upgrade: websocket"}},
	}
	bodies := []struct {
		name, lines, sent, want string
	}{
		{name: "no body"},
		{name: "declared length", lines: "Content-Length: 7\r\n", sent: "payload", want: "payload"},
		{name: "chunked", lines: "Transfer-Encoding: chunked\r\n", sent: "3\r\npay\r\n4\r\nload\r\n0\r\n\r\n", want: "payload"},
	}

	for _, protocol := range []string{overHTTP1, overHTTP2} {
		t.Run(protocol, func(t *testing.T) {
			type received struct {
				method, uri, body string
				header            http.Header
			}
			requests := make(chan received, 1)
			g := newUpgradeGate(t, protocol, config.RoutesConfig{}, func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Errorf("upstream reading the body: %v", err)
				}
				requests <- received{r.Method, r.RequestURI, string(body), r.Header.Clone()}
				io.WriteString(w, "plain answer")
			})
			conn, err := net.Dial("tcp", g.srv.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(20 * time.Second))
			answers := bufio.NewReader(conn)

			send := func(t *testing.T, lines, body string) received {
				t.Helper()
				method := http.MethodPost
				if body == "" {
					method = http.MethodGet
				}
				fmt.Fprintf(conn, "%s /switch/a%%2Fb?q=1 HTTP/1.1\r\nHost: gate\r\nSec-WebSocket-Key: key\r\nSec-WebSocket-Version: 13\r\nAccept: a/b\r\nAccept: c/d\r\nCookie: k=v\r\nX-Upgrade: kept\r\n%s\r\n%s", method, lines, body)
				res, err := http.ReadResponse(answers, nil)
				if err != nil {
					t.Fatalf("reading the answer: %v", err)
				}
				got, err := io.ReadAll(res.Body)
				if err != nil {
					t.Fatalf("reading the answer's body: %v", err)
				}
				if res.StatusCode != http.StatusOK || string(got) != "plain answer" {
					t.Fatalf("answer = %d %q, want the upstream's 200", res.StatusCode, got)
				}
				in := <-requests
				if in.header.Get("X-Request-Id") == "" {
					t.Error("the upstream got no X-Request-Id")
				}
				in.header.Del("X-Request-Id")
				return in
			}

			for i, tt := range tests {
				body := bodies[i%len(bodies)]
				t.Run(tt.name+" with "+body.name, func(t *testing.T) {
					plain := send(t, body.lines, body.sent)
					if plain.body != body.want || plain.header.Get("X-Upgrade") != "kept" || len(plain.header["Accept"]) != 2 {
						t.Fatalf("without an upgrade the upstream got %+v", plain)
					}
					got := send(t, body.lines+strings.Join(tt.lines, "\r\n")+"\r\n", body.sent)
					for _, name := range []string{"Upgrade", "Connection"} {
						if values, ok := got.header[name]; ok {
							t.Errorf("the upstream got %s: %q, want none", name, values)
						}
					}
					if !maps.EqualFunc(got.header, plain.header, slices.Equal) {
						t.Errorf("the upstream got the headers\n%v, want those of the request without the upgrade\n%v", got.header, plain.header)
					}
					if got.method != plain.method || got.uri != plain.uri || got.body != plain.body {
						t.Errorf("the upstream got %s %s with %q, want %s %s with %q", got.method, got.uri, got.body, plain.method, plain.uri, plain.body)
					}
				})
			}
			if lines := upstreamErrorLines(t, g.log); len(lines) != 0 {
				t.Errorf("the gate logged %v, want no failed request", lines)
			}
		})
	}
}

func TestForwardingAnUpgradeRequestKeepsTheIncomingRequest(t *testing.T) {
	upstream := newBreakerUpstream(t, http.StatusOK)
	h, _ := newBreakerGate(t, config.RoutesConfig{Name: "r", Prefix: "/r", Location: upstream.srv.URL})
	req := httptest.NewRequest(http.MethodGet, "/r/x", nil)
	req.Header = http.Header{"Connection": {"Upgrade"}, "Upgrade": {"websocket"}, "X-Keep": {"1"}}
	before := req.Header.Clone()

	checkPassedThrough(t, breakerDo(h, req), http.StatusOK)

	if !maps.EqualFunc(req.Header, before, slices.Equal) {
		t.Errorf("the incoming request has the headers %v after it was forwarded, want %v", req.Header, before)
	}
}

func TestAnswersToAnUpgradeRequestReachTheClient(t *testing.T) {
	for _, protocol := range []string{overHTTP1, overHTTP2} {
		for _, status := range []int{http.StatusUpgradeRequired, http.StatusBadRequest, http.StatusOK} {
			t.Run(fmt.Sprintf("%s/%d", protocol, status), func(t *testing.T) {
				g := newUpgradeGate(t, protocol, config.RoutesConfig{}, func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/plain")
					w.Header().Add("X-Many", "a")
					w.Header().Add("X-Many", "b")
					w.Header().Set("Sec-WebSocket-Version", "13")
					w.WriteHeader(status)
					io.WriteString(w, "what the upstream says")
				})
				got := g.do(t, http.MethodGet, "/switch/x", "websocket", "")
				if got.code != status || got.body != "what the upstream says" {
					t.Fatalf("answer = %d %q, want the upstream's %d", got.code, got.body, status)
				}
				if ct, many, version := got.header.Get("Content-Type"), got.header["X-Many"], got.header.Get("Sec-WebSocket-Version"); ct != "text/plain" || !slices.Equal(many, []string{"a", "b"}) || version != "13" {
					t.Errorf("headers = %v, want the upstream's", got.header)
				}
				checkOneAccessLogLine(t, g.srv, g.log, "/switch/x", status)
			})
		}

		t.Run(protocol+"/early hints", func(t *testing.T) {
			g := newUpgradeGate(t, protocol, config.RoutesConfig{}, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Link", "</a.css>")
				w.WriteHeader(http.StatusEarlyHints)
				w.WriteHeader(http.StatusEarlyHints)
				w.WriteHeader(http.StatusAccepted)
				io.WriteString(w, "final")
			})
			got := g.do(t, http.MethodGet, "/switch/x", "websocket", "")
			if got.code != http.StatusAccepted || got.body != "final" || !slices.Equal(got.hints, []int{103, 103}) {
				t.Fatalf("answer = %v then %d %q, want two 103 and 202", got.hints, got.code, got.body)
			}
			checkOneAccessLogLine(t, g.srv, g.log, "/switch/x", http.StatusAccepted)
		})

		t.Run(protocol+"/stream with a trailer", func(t *testing.T) {
			received := make(chan struct{})
			g := newUpgradeGate(t, protocol, config.RoutesConfig{}, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Set("Trailer", "X-Sum")
				for _, event := range []string{"data: one\n\n", "data: two\n\n"} {
					io.WriteString(w, event)
					http.NewResponseController(w).Flush()
					select {
					case <-received:
					case <-r.Context().Done():
						return
					}
				}
				w.Header().Set("X-Sum", "2")
			})
			res, _ := streamDo(t, g.srv, http.MethodGet, "/switch/x", map[string]string{"Connection": "Upgrade", "Upgrade": "h2c"})
			for _, event := range []string{"data: one\n\n", "data: two\n\n"} {
				readStreamEvent(t, res, event)
				received <- struct{}{}
			}
			if rest, err := io.ReadAll(res.Body); err != nil || len(rest) != 0 {
				t.Fatalf("after the last event read %q, %v, want a clean end", rest, err)
			}
			if got := res.Trailer.Get("X-Sum"); got != "2" {
				t.Errorf("trailer X-Sum = %q, want 2", got)
			}
			checkOneAccessLogLine(t, g.srv, g.log, "/switch/x", http.StatusOK)
		})
	}
}

func TestSwitchingProtocolsIsAnsweredWith502(t *testing.T) {
	const requests = 2
	payload := strings.Repeat("0123456789abcde\n", 6000)
	secretive := switchTo("phony-protocol")
	secretive.Set("Set-Cookie", "session=phony-cookie")
	secretive.Set("X-Token", "phony-token")

	tests := []struct {
		name, method, asked, body string
		header                    http.Header
		hint, readBody            bool
	}{
		{name: "the protocol the client asked for", asked: "websocket", header: switchTo("websocket")},
		{name: "another protocol", asked: "websocket", header: secretive},
		{name: "no protocol", asked: "websocket"},
		{name: "not asked for", header: switchTo("websocket")},
		{name: "not asked for and no protocol"},
		{name: "after early hints", asked: "websocket", header: secretive, hint: true},
		{name: "head", method: http.MethodHead, header: switchTo("websocket")},
		{name: "post with a body the upstream read", method: http.MethodPost, body: payload, header: switchTo("websocket"), readBody: true},
		{name: "post with a body the upstream didn't read", method: http.MethodPost, asked: "websocket", body: payload, header: switchTo("websocket")},
	}

	for _, protocol := range []string{overHTTP1, overTLSHTTP1, overHTTP2} {
		for _, tt := range tests {
			t.Run(protocol+"/"+tt.name, func(t *testing.T) {
				method := tt.method
				if method == "" {
					method = http.MethodGet
				}
				var calls atomic.Int64
				ended := make(chan struct{}, 10)
				g := newUpgradeGate(t, protocol, config.RoutesConfig{}, func(w http.ResponseWriter, r *http.Request) {
					defer func() { ended <- struct{}{} }()
					calls.Add(1)
					if tt.readBody {
						if body, err := io.ReadAll(r.Body); err != nil || string(body) != tt.body {
							t.Errorf("the upstream read %d bytes, %v, want %d", len(body), err, len(tt.body))
						}
					}
					if tt.hint {
						w.Header().Set("Link", "</a.css>")
						w.WriteHeader(http.StatusEarlyHints)
						w.Header().Del("Link")
					}
					switchProtocols(t, w, r, tt.header)
				})

				for range requests {
					got := g.do(t, method, "/switch/x", tt.asked, tt.body)
					checkSwitchRefused(t, got, method)
					var wantHints []int
					if tt.hint {
						wantHints = []int{http.StatusEarlyHints}
					}
					if !slices.Equal(got.hints, wantHints) {
						t.Errorf("early answers = %v, want %v", got.hints, wantHints)
					}
					waitSignal(t, ended, "the upstream sees the end of the request")
				}
				g.checkNoConnectionLeft(t, protocol, requests)
				if got := calls.Load(); got != requests {
					t.Errorf("the upstream was called %d times for %d requests", got, requests)
				}

				waitUntil(t, "the access log lines", func() bool { return len(accessLogStatuses(g.log, "/switch/x")) >= requests })
				g.srv.Close()
				if got := accessLogStatuses(g.log, "/switch/x"); !slices.Equal(got, []int{502, 502}) {
					t.Errorf("access log statuses = %v, want [502 502]", got)
				}
				line := wantUpstreamLine{
					level:    "ERROR",
					msg:      "upstream request failed",
					route:    "switch",
					upstream: strings.Replace(withUser(t, g.upstream.URL, "user:x"), ":x@", ":***@", 1),
					err:      errSwitchingProtocols.Error(),
					attrs:    []string{"RequestID", "route", "upstream", "err"},
				}
				checkUpstreamErrorLines(t, g.log, line, line)
				if !strings.Contains(line.err, "101") {
					t.Errorf("the log says %q, want it to name the 101", line.err)
				}
				if got := strings.Count(g.log.String(), "\n"); got != 2*requests {
					t.Errorf("the log has %d lines, want %d: %s", got, 2*requests, g.log)
				}
				if strings.Contains(g.log.String(), "phony") {
					t.Errorf("the log shows a secret: %s", g.log)
				}
			})
		}
	}
}

func TestAnswerAfterSwitchingProtocolsOverHTTP2IsNotPassedOn(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			g := newUpgradeGate(t, overHTTP2, config.RoutesConfig{ProxyBreakerFailureThreshold: 1}, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusSwitchingProtocols)
				w.WriteHeader(status)
				io.WriteString(w, "after the switch")
			})
			for range 3 {
				checkSwitchRefused(t, g.do(t, http.MethodGet, "/switch/x", "websocket", ""), http.MethodGet)
			}
			checkBreakerState(t, g.breaker, stateClosed, 0)
			g.checkNoConnectionLeft(t, overHTTP2, 1)
		})
	}
}

func TestSwitchingProtocolsOverHTTP2LeavesOtherRequestsAlone(t *testing.T) {
	received := make(chan struct{})
	ended := make(chan struct{}, 3)
	g := newUpgradeGate(t, overHTTP2, config.RoutesConfig{}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/upgrade" {
			switchProtocols(t, w, r, nil)
			ended <- struct{}{}
			return
		}
		io.WriteString(w, "first")
		http.NewResponseController(w).Flush()
		select {
		case <-received:
			io.WriteString(w, "second")
		case <-r.Context().Done():
			t.Error("the gate ended a request that didn't switch protocols")
		}
	})

	res, _ := streamDo(t, g.srv, http.MethodGet, "/switch/stream", nil)
	readStreamEvent(t, res, "first")
	for range 3 {
		checkSwitchRefused(t, g.do(t, http.MethodGet, "/switch/upgrade", "websocket", ""), http.MethodGet)
		waitSignal(t, ended, "the refused stream ends")
	}
	received <- struct{}{}
	readStreamEvent(t, res, "second")
	if rest, err := io.ReadAll(res.Body); err != nil || len(rest) != 0 {
		t.Fatalf("after the last part read %q, %v, want a clean end", rest, err)
	}
	g.checkNoConnectionLeft(t, overHTTP2, 1)
}

func TestClientLeavesAsTheUpstreamSwitchesProtocols(t *testing.T) {
	const requests = 6
	for _, protocol := range []string{overHTTP1, overHTTP2} {
		for _, when := range []string{"before the 101", "around the 101"} {
			t.Run(protocol+"/"+when, func(t *testing.T) {
				var leave atomic.Pointer[context.CancelFunc]
				var status, attempt atomic.Int64
				ended := make(chan struct{}, requests)
				g := newUpgradeGate(t, protocol, config.RoutesConfig{ProxyBreakerFailureThreshold: 1}, func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/plain" {
						w.WriteHeader(int(status.Load()))
						return
					}
					defer func() { ended <- struct{}{} }()
					cancel := *leave.Load()
					if when == "before the 101" {
						cancel()
					} else {
						defer time.AfterFunc(time.Duration(attempt.Add(1)-1)*40*time.Microsecond, cancel).Stop()
					}
					switchProtocols(t, w, r, switchTo("websocket"))
				})
				clock := freezeBreakerClock(g.breaker)

				for i := range requests {
					status.Store(http.StatusServiceUnavailable)
					if got := g.do(t, http.MethodGet, "/switch/plain", "", ""); got.code != http.StatusServiceUnavailable {
						t.Fatalf("status = %d, want the upstream's 503", got.code)
					}
					checkBreakerState(t, g.breaker, stateOpen, 0)
					clock.advance(time.Minute)

					ctx, cancel := context.WithCancel(t.Context())
					leave.Store(&cancel)
					req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.srv.URL+"/switch/upgrade", nil)
					if err != nil {
						t.Fatal(err)
					}
					req.Header = switchTo("websocket")
					if res, err := g.srv.Client().Do(req); err == nil {
						if res.StatusCode != http.StatusBadGateway {
							t.Errorf("status = %d, want 502", res.StatusCode)
						}
						res.Body.Close()
					}
					cancel()
					waitSignal(t, ended, "the upstream sees the end of the request")
					waitUntil(t, "the access log line", func() bool { return len(accessLogStatuses(g.log, "/switch/upgrade")) == i+1 })
					if state := snapshotBreaker(g.breaker).state; state == stateOpen {
						t.Fatal("the breaker opened when the client left")
					}

					status.Store(http.StatusOK)
					if got := g.do(t, http.MethodGet, "/switch/plain", "", ""); got.code != http.StatusOK {
						t.Fatalf("status of the next request = %d, want the upstream's 200", got.code)
					}
					checkBreakerState(t, g.breaker, stateClosed, 0)
				}
				for _, got := range accessLogStatuses(g.log, "/switch/upgrade") {
					if got != http.StatusBadGateway {
						t.Errorf("access log status = %d, want 502", got)
					}
				}
				g.transport.CloseIdleConnections()
				waitUntil(t, "no upstream connection is open", func() bool {
					_, open, _ := g.conns.counts()
					return open == 0
				})
			})
		}
	}
}

func TestSwitchingProtocolsIsASuccessForTheBreaker(t *testing.T) {
	for _, protocol := range []string{overHTTP1, overHTTP2} {
		t.Run(protocol, func(t *testing.T) {
			var calls atomic.Int64
			g := newUpgradeGate(t, protocol, config.RoutesConfig{ProxyBreakerFailureThreshold: 2}, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.URL.Path == "/fail" {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				switchProtocols(t, w, r, switchTo("websocket"))
			})
			clock := freezeBreakerClock(g.breaker)
			fail := func() {
				t.Helper()
				if got := g.do(t, http.MethodGet, "/switch/fail", "", ""); got.code != http.StatusServiceUnavailable {
					t.Fatalf("status = %d, want 503", got.code)
				}
			}
			refuse := func() {
				t.Helper()
				before := calls.Load()
				checkSwitchRefused(t, g.do(t, http.MethodGet, "/switch/x", "websocket", ""), http.MethodGet)
				if got := calls.Load() - before; got != 1 {
					t.Fatalf("the upstream was called %d times, want 1", got)
				}
				checkBreakerState(t, g.breaker, stateClosed, 0)
			}

			fail()
			checkBreakerState(t, g.breaker, stateClosed, 1)
			for range 3 {
				refuse()
			}
			fail()
			fail()
			checkBreakerState(t, g.breaker, stateOpen, 0)
			clock.advance(time.Minute)
			refuse()
			refuse()
		})
	}
}

func TestRefusedConnectionBeforeSwitchingProtocolsIsRetried(t *testing.T) {
	for _, protocol := range []string{overHTTP1, overHTTP2} {
		t.Run(protocol, func(t *testing.T) {
			var calls, dials atomic.Int64
			g := newUpgradeGate(t, protocol, config.RoutesConfig{ProxyRetryAttempts: 2, ProxyRetryBaseDelay: time.Millisecond, ProxyBreakerFailureThreshold: 1}, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				switchProtocols(t, w, r, switchTo("websocket"))
			})
			dial := g.transport.DialContext
			g.transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				if dials.Add(1) <= 2 {
					return nil, refusedError()
				}
				return dial(ctx, network, addr)
			}

			checkSwitchRefused(t, g.do(t, http.MethodGet, "/switch/x", "websocket", ""), http.MethodGet)

			if d, c := dials.Load(), calls.Load(); d != 3 || c != 1 {
				t.Errorf("the gate dialed %d times and called the upstream %d times, want 3 and 1", d, c)
			}
			checkBreakerState(t, g.breaker, stateClosed, 0)
			g.checkNoConnectionLeft(t, protocol, 1)
			lines := upstreamErrorLines(t, g.log)
			if len(lines) != 1 || lines[0].str(t, "err") != errSwitchingProtocols.Error() {
				t.Errorf("upstream error lines = %v, want one about the 101", lines)
			}
		})
	}
}

func TestSwitchingProtocolsLeavesNoGoroutine(t *testing.T) {
	const requests = 20
	for _, protocol := range []string{overHTTP1, overHTTP2} {
		t.Run(protocol, func(t *testing.T) {
			ended := make(chan struct{}, requests)
			g := newUpgradeGate(t, protocol, config.RoutesConfig{}, func(w http.ResponseWriter, r *http.Request) {
				switchProtocols(t, w, r, switchTo("websocket"))
				ended <- struct{}{}
			})
			refuse := func() {
				t.Helper()
				checkSwitchRefused(t, g.do(t, http.MethodPost, "/switch/x", "websocket", "payload"), http.MethodPost)
				waitSignal(t, ended, "the upstream sees the end of the request")
			}
			refuse()
			g.checkNoConnectionLeft(t, protocol, 1)
			before := runtime.NumGoroutine()
			for range requests {
				refuse()
			}
			g.checkNoConnectionLeft(t, protocol, requests+1)
			waitUntil(t, "no goroutine is left per request", func() bool { return runtime.NumGoroutine() < before+requests/4 })
		})
	}
}

type informationalWriter struct {
	header http.Header
	early  []int
	code   int
	body   strings.Builder
}

func (w *informationalWriter) Header() http.Header { return w.header }

func (w *informationalWriter) WriteHeader(code int) {
	if code < http.StatusOK {
		w.early = append(w.early, code)
		return
	}
	w.code = code
}

func (w *informationalWriter) Write(b []byte) (int, error) { return w.body.Write(b) }

func TestParallelRequestsDoNotShareASwitch(t *testing.T) {
	buf := captureDefaultLog(t)
	errBroken := errors.New("the stream broke")
	kinds := []struct {
		name  string
		early []int
		fails error
		want  int
		log   string
	}{
		{name: "switch", early: []int{101}, fails: errBroken, want: 502, log: errSwitchingProtocols.Error()},
		{name: "plain", want: 200},
		{name: "hints then switch", early: []int{103, 101}, fails: errBroken, want: 502, log: errSwitchingProtocols.Error()},
		{name: "hints", early: []int{103, 103}, want: 200},
		{name: "broken after hints", early: []int{103}, fails: errBroken, want: 502, log: errBroken.Error()},
	}
	const rounds = 8
	attempts := make([]atomic.Int64, len(kinds)*rounds)
	answered := make([]chan struct{}, len(attempts))
	for i := range answered {
		answered[i] = make(chan struct{})
	}

	h, table := newBreakerGate(t, config.RoutesConfig{Name: "r", Prefix: "/r", Location: "http://upstream.test", ProxyRetryBaseDelay: time.Microsecond, ProxyBreakerFailureThreshold: 1000})
	var late sync.WaitGroup
	scriptRoute(t, table, "r", func(r *http.Request) (*http.Response, error) {
		i, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/"))
		if err != nil {
			t.Errorf("path %q: %v", r.URL.Path, err)
			return nil, err
		}
		if attempts[i].Add(1) <= int64(i/len(kinds)%3) {
			return nil, refusedError()
		}
		kind := kinds[i%len(kinds)]
		got1xx := httptrace.ContextClientTrace(r.Context()).Got1xxResponse
		done := make(chan struct{})
		late.Go(func() {
			func() {
				defer close(done)
				for _, code := range kind.early {
					if err := got1xx(code, textproto.MIMEHeader{"Link": {r.URL.Path}}); (err != nil) != (code == 101) {
						t.Errorf("request %d: an early %d gave the error %v", i, code, err)
						return
					}
				}
			}()
			if kind.fails != nil && kind.log == errBroken.Error() {
				<-answered[i]
			}
			got1xx(http.StatusSwitchingProtocols, nil)
		})
		<-done
		if kind.fails != nil {
			return nil, kind.fails
		}
		return stepStatus(http.StatusOK)(r)
	})

	var sharedHints atomic.Int64
	shared := &httptrace.ClientTrace{Got1xxResponse: func(code int, _ textproto.MIMEHeader) error {
		if code == http.StatusEarlyHints {
			sharedHints.Add(1)
		}
		return nil
	}}
	parent := httptrace.WithClientTrace(t.Context(), shared)
	start := make(chan struct{})
	var clients sync.WaitGroup
	for i := range attempts {
		clients.Go(func() {
			<-start
			kind := kinds[i%len(kinds)]
			w := &informationalWriter{header: http.Header{}}
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/r/%d", i), nil).WithContext(parent))
			close(answered[i])
			wantEarly := slices.DeleteFunc(slices.Clone(kind.early), func(code int) bool { return code == 101 })
			if w.code != kind.want || !slices.Equal(w.early, wantEarly) {
				t.Errorf("request %d (%s) got %v then %d, want %v then %d", i, kind.name, w.early, w.code, wantEarly, kind.want)
			}
			if want := int64(i/len(kinds)%3) + 1; attempts[i].Load() != want {
				t.Errorf("request %d (%s) took %d attempts, want %d", i, kind.name, attempts[i].Load(), want)
			}
		})
	}
	close(start)
	clients.Wait()
	late.Wait()

	logged := map[string]int{}
	for _, line := range upstreamErrorLines(t, buf) {
		logged[line.str(t, "err")]++
	}
	if want := map[string]int{errSwitchingProtocols.Error(): 2 * rounds, errBroken.Error(): rounds}; !maps.Equal(logged, want) {
		t.Errorf("logged reasons = %v, want %v", logged, want)
	}
	if got := sharedHints.Load(); got != 4*rounds {
		t.Errorf("the trace the requests share got %d early hints, want %d", got, 4*rounds)
	}
	if err := shared.Got1xxResponse(http.StatusSwitchingProtocols, nil); err != nil {
		t.Errorf("the trace the requests share now refuses a 101: %v", err)
	}
	if state := snapshotBreaker(routeBreaker(t, table, "r")).state; state != stateClosed {
		t.Errorf("the breaker is %v, want closed", state)
	}
}
