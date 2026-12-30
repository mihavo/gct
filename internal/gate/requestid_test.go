package gate

import (
	"context"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"reflect"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
	"github.com/mihavo/gct/internal/config"
)

func loggedRequestIDs(t *testing.T, buf *syncBuffer) []string {
	t.Helper()
	var ids []string
	for _, line := range logLinesWith(t, buf, "Request Details: ") {
		id, _ := line["RequestID"].(string)
		ids = append(ids, id)
	}
	return ids
}

func checkOneRequestID(t *testing.T, buf *syncBuffer, header http.Header) string {
	t.Helper()
	waitUntil(t, "the request's log line", func() bool { return len(loggedRequestIDs(t, buf)) > 0 })
	logged := loggedRequestIDs(t, buf)
	if len(logged) != 1 || logged[0] == "" {
		t.Fatalf("request IDs in the log = %q, want exactly one", logged)
	}
	if got := header.Values("X-Request-Id"); !slices.Equal(got, logged) {
		t.Fatalf("X-Request-Id = %q, want %q as in the log", got, logged)
	}
	return logged[0]
}

func TestOwnAnswersCarryTheRequestID(t *testing.T) {
	const unavailable = `{"error":"service unavailable"}` + "\n"
	ok := newStreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "fine") }))
	dead := deadUpstreamURL(t)

	for _, tt := range []struct {
		name, path  string
		noToken     bool
		emptyBucket bool
		openBreaker bool
		status      int
		body        string
	}{
		{name: "upstream answer", path: "/ok", status: http.StatusOK, body: "fine"},
		{name: "no token", path: "/ok", noToken: true, status: http.StatusUnauthorized, body: `{"error":"no auth token present"}` + "\n"},
		{name: "no route", path: "/nowhere", status: http.StatusNotFound, body: `{"error":"Requested path /nowhere not found"}` + "\n"},
		{name: "empty bucket", path: "/ok", emptyBucket: true, status: http.StatusTooManyRequests, body: `{"error":"Too many requests, try again later"}` + "\n"},
		{name: "refused", path: "/dead", status: http.StatusBadGateway, body: unavailable},
		{name: "open breaker", path: "/dead", openBreaker: true, status: http.StatusServiceUnavailable, body: unavailable},
		{name: "unhealthy", path: "/sick", status: http.StatusServiceUnavailable, body: unavailable},
		{name: "timed out", path: "/stalled", status: http.StatusGatewayTimeout, body: `{"error":"upstream timed out"}` + "\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newHealthGate(t,
				config.RoutesConfig{Name: "ok", Prefix: "/ok", Location: ok.URL},
				config.RoutesConfig{Name: "dead", Prefix: "/dead", Location: dead, ProxyBreakerFailureThreshold: 1, ProxyRetryBaseDelay: time.Millisecond},
				config.RoutesConfig{Name: "sick", Prefix: "/sick", Location: ok.URL},
				config.RoutesConfig{Name: "stalled", Prefix: "/stalled", Location: newStalledUpstream(t).URL, ProxyUpstreamTimeout: 30 * time.Millisecond},
			)
			f.checker.answer(healthBody("ok", true, "dead", true, "sick", false, "stalled", true))
			if tt.emptyBucket {
				f.cfg.Limiter = limiterConfig(1, 1, time.Hour)
			}
			f.start(t)
			waitUntil(t, "the first health answer", func() bool { return len(logLinesWith(t, f.log, "route is unhealthy")) > 0 })
			earlier := 0
			if tt.emptyBucket || tt.openBreaker {
				f.get(t, tt.path)
				earlier = 1
			}

			req := f.request(t, http.MethodGet, tt.path, nil)
			if tt.noToken {
				req.Header.Del("Authorization")
			}
			rec := breakerDo(f.gate.Server.Handler, req)

			if rec.Code != tt.status || rec.Body.String() != tt.body {
				t.Fatalf("answer = %d %q, want %d %q", rec.Code, rec.Body, tt.status, tt.body)
			}
			logged := loggedRequestIDs(t, f.log)
			if len(logged) != earlier+1 || logged[earlier] == "" {
				t.Fatalf("request IDs in the log = %q, want %d", logged, earlier+1)
			}
			if got := rec.Result().Header.Values("X-Request-Id"); !slices.Equal(got, logged[earlier:]) {
				t.Errorf("X-Request-Id = %q, want %q as in the log", got, logged[earlier:])
			}
		})
	}
}

func TestInvalidTokenAnswerCarriesTheRequestID(t *testing.T) {
	buf := captureDefaultLog(t)
	key := newTestKey(t)
	h := Chain(http.NotFoundHandler(), &LoggingMiddleware{}, &RecoveryMiddleware{}, newP256Auth(t, key))
	rec := authRequest(h, "Bearer "+signToken(t, jwt.SigningMethodES256, newTestKey(t), testKid, validClaims("client")))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	checkOneRequestID(t, buf, rec.Result().Header)
}

func TestPanicAnswerCarriesTheRequestID(t *testing.T) {
	buf := captureDefaultLog(t)
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Request-Id", "other")
		panic("broken")
	}), &LoggingMiddleware{}, &RecoveryMiddleware{})
	rec := breakerGet(h, "/x")
	id := checkOneRequestID(t, buf, rec.Result().Header)
	if want := `{"error":"error in request: ` + id + `"}` + "\n"; rec.Code != http.StatusInternalServerError || rec.Body.String() != want {
		t.Errorf("answer = %d %q, want %d %q", rec.Code, rec.Body, http.StatusInternalServerError, want)
	}
}

func TestRequestIDIsAVersion7UUID(t *testing.T) {
	captureDefaultLog(t)
	h := Chain(http.NotFoundHandler(), &LoggingMiddleware{})
	before := time.Now().UnixMilli()
	header := breakerGet(h, "/x").Result().Header.Get("X-Request-Id")
	after := time.Now().UnixMilli()
	id, err := uuid.Parse(header)
	if err != nil {
		t.Fatalf("X-Request-Id %q is not a UUID: %v", header, err)
	}
	if version := id[6] >> 4; version != 7 {
		t.Fatalf("X-Request-Id %q has version %d, want 7", header, version)
	}
	var made int64
	for _, b := range id[:6] {
		made = made<<8 | int64(b)
	}
	if made < before || made > after {
		t.Errorf("X-Request-Id %q has the time %d, want %d to %d", header, made, before, after)
	}
}

func TestAnswerWithoutWriteHeaderCarriesTheRequestID(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"nothing written": func(http.ResponseWriter, *http.Request) {},
		"body only":       func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "x") },
		"flush only":      func(w http.ResponseWriter, _ *http.Request) { w.(http.Flusher).Flush() },
	} {
		t.Run(name, func(t *testing.T) {
			buf := captureDefaultLog(t)
			srv := newStreamServer(t, Chain(handler, &LoggingMiddleware{}, &RecoveryMiddleware{}))
			res, _ := streamDo(t, srv, http.MethodGet, "/x", nil)
			checkOneRequestID(t, buf, res.Header)
		})
	}
}

func TestUpstreamRequestIDIsReplaced(t *testing.T) {
	for _, tt := range []struct {
		name, method string
		upstream     []string
		status       int
	}{
		{"none", http.MethodGet, nil, http.StatusOK},
		{"one", http.MethodGet, []string{"up-1"}, http.StatusOK},
		{"two", http.MethodGet, []string{"up-1", "up-2"}, http.StatusCreated},
		{"on an error", http.MethodPost, []string{"up-1"}, http.StatusServiceUnavailable},
		{"without a body", http.MethodGet, []string{"up-1"}, http.StatusNotModified},
		{"on HEAD", http.MethodHead, []string{"up-1"}, http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureDefaultLog(t)
			received := make(chan []string, 1)
			gate := newStreamGate(t, func(w http.ResponseWriter, r *http.Request) {
				received <- r.Header.Values("X-Request-Id")
				for _, id := range tt.upstream {
					w.Header().Add("X-Request-Id", id)
				}
				w.Header().Set("X-Other", "kept")
				w.WriteHeader(tt.status)
			})
			res, _ := streamDo(t, gate, tt.method, "/stream", map[string]string{"X-Request-Id": "from-client"})
			if res.StatusCode != tt.status || res.Header.Get("X-Other") != "kept" {
				t.Fatalf("answer = %d with X-Other %q, want %d with %q", res.StatusCode, res.Header.Get("X-Other"), tt.status, "kept")
			}
			id := checkOneRequestID(t, buf, res.Header)
			if got := <-received; !slices.Equal(got, []string{id}) {
				t.Errorf("the upstream got X-Request-Id %q, want [%q]", got, id)
			}
		})
	}
}

func TestInformationalAnswersCarryTheRequestID(t *testing.T) {
	for _, tt := range []struct {
		name   string
		abort  bool
		status int
	}{
		{"then an answer", false, http.StatusOK},
		{"then a broken connection", true, http.StatusBadGateway},
	} {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureDefaultLog(t)
			gate := newStreamGate(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Link", "</a.css>; rel=preload")
				w.Header()["X-Request-Id"] = []string{"up-1", "up-2"}
				w.WriteHeader(http.StatusEarlyHints)
				w.WriteHeader(http.StatusEarlyHints)
				if tt.abort {
					panic(http.ErrAbortHandler)
				}
			})
			var hints []http.Header
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
				Got1xxResponse: func(_ int, header textproto.MIMEHeader) error {
					hints = append(hints, http.Header(header).Clone())
					return nil
				},
			})
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, gate.URL+"/stream", nil)
			if err != nil {
				t.Fatal(err)
			}
			res, err := gate.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tt.status {
				t.Fatalf("status = %d, want %d", res.StatusCode, tt.status)
			}
			id := checkOneRequestID(t, buf, res.Header)
			want := http.Header{"Link": {"</a.css>; rel=preload"}, "X-Request-Id": {id}}
			if !reflect.DeepEqual(hints, []http.Header{want, want}) {
				t.Errorf("early hints = %v, want two times %v", hints, want)
			}
		})
	}
}

func TestUpstreamRequestIDInTrailersIsRemoved(t *testing.T) {
	for _, tt := range []struct {
		name     string
		announce []string
		send     []string
		want     http.Header
	}{
		{"announced", []string{"X-Request-Id"}, []string{"X-Request-Id"}, nil},
		{"announced with another", []string{"X-Request-Id", "X-Sum"}, []string{"X-Request-Id", "X-Sum"}, http.Header{"X-Sum": {"up"}}},
		{"announced and not sent", []string{"X-Request-Id", "X-Sum"}, []string{"X-Sum"}, http.Header{"X-Sum": {"up"}}},
		{"not announced", nil, []string{"X-Request-Id", "X-Sum"}, http.Header{"X-Sum": {"up"}}},
		{"not announced next to an announced one", []string{"X-Sum"}, []string{"X-Request-Id", "X-Sum"}, http.Header{"X-Sum": {"up"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureDefaultLog(t)
			gate := newStreamGate(t, func(w http.ResponseWriter, _ *http.Request) {
				for _, name := range tt.announce {
					w.Header().Add("Trailer", name)
				}
				io.WriteString(w, "body")
				w.(http.Flusher).Flush()
				for _, name := range tt.send {
					if !slices.Contains(tt.announce, name) {
						name = http.TrailerPrefix + name
					}
					w.Header().Set(name, "up")
				}
			})
			res, _ := streamDo(t, gate, http.MethodGet, "/stream", nil)
			body, err := io.ReadAll(res.Body)
			if err != nil || string(body) != "body" {
				t.Fatalf("body = %q, %v, want %q", body, err, "body")
			}
			checkOneRequestID(t, buf, res.Header)
			if len(res.Trailer) != len(tt.want) || len(tt.want) > 0 && !reflect.DeepEqual(res.Trailer, tt.want) {
				t.Errorf("trailers = %v, want %v", res.Trailer, tt.want)
			}
		})
	}
}

func TestStreamCarriesTheRequestIDFromTheStart(t *testing.T) {
	buf := captureDefaultLog(t)
	received := make(chan string, 1)
	next := make(chan struct{})
	gate := newStreamGate(t, func(w http.ResponseWriter, r *http.Request) {
		received <- r.Header.Get("X-Request-Id")
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Request-Id", "up-1")
		w.(http.Flusher).Flush()
		select {
		case <-next:
		case <-r.Context().Done():
			return
		}
		io.WriteString(w, "data: one\n\n")
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	})
	res, _ := streamDo(t, gate, http.MethodGet, "/stream", nil)
	id := <-received
	if got := res.Header.Values("X-Request-Id"); !slices.Equal(got, []string{id}) {
		t.Fatalf("X-Request-Id at the start of the stream = %q, want [%q]", got, id)
	}
	if got := loggedRequestIDs(t, buf); len(got) != 0 {
		t.Fatalf("the request is already in the log: %q", got)
	}
	close(next)
	readStreamEvent(t, res, "data: one\n\n")
	if _, err := io.ReadAll(res.Body); err == nil {
		t.Error("the broken stream ended without an error")
	}
	if got := checkOneRequestID(t, buf, res.Header); got != id {
		t.Errorf("request ID in the log = %q, want %q", got, id)
	}
}
