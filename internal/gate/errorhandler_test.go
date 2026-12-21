package gate

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/mihavo/gct/internal/config"
)

var upstreamErrorMessages = []string{"upstream unreachable", "upstream request failed", "upstream timed out"}

type upstreamErrorLine struct {
	attrs []string
	entry map[string]any
}

func (l upstreamErrorLine) str(t *testing.T, key string) string {
	t.Helper()
	s, ok := l.entry[key].(string)
	if !ok {
		t.Errorf("log line %v: %s is %T, want a string", l.entry, key, l.entry[key])
	}
	return s
}

func logLineKeys(t *testing.T, line string) []string {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(line))
	if _, err := dec.Token(); err != nil {
		t.Fatalf("log line %q: %v", line, err)
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		key, ok := tok.(string)
		if !ok {
			t.Fatalf("log line %q: key %v is %T, want a string", line, tok, tok)
		}
		keys = append(keys, key)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			t.Fatalf("log line %q: value of %s: %v", line, key, err)
		}
	}
	return keys
}

func upstreamErrorLines(t *testing.T, buf *syncBuffer) []upstreamErrorLine {
	t.Helper()
	var out []upstreamErrorLine
	for line := range strings.Lines(buf.String()) {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		msg, _ := entry["msg"].(string)
		if !slices.Contains(upstreamErrorMessages, msg) {
			continue
		}
		keys := logLineKeys(t, line)
		i := slices.Index(keys, "msg")
		if i != 2 || keys[0] != "time" || keys[1] != "level" {
			t.Fatalf("log line %q keys %v, want time, level and msg first", line, keys)
		}
		out = append(out, upstreamErrorLine{attrs: keys[i+1:], entry: entry})
	}
	return out
}

type wantUpstreamLine struct {
	level, msg, route, upstream, err string
	attrs                            []string
	timeout                          time.Duration
	errWrapped                       bool
}

func checkUpstreamErrorLines(t *testing.T, buf *syncBuffer, want ...wantUpstreamLine) {
	t.Helper()
	got := upstreamErrorLines(t, buf)
	if len(got) != len(want) {
		t.Fatalf("got %d upstream error log lines %v, want %d", len(got), got, len(want))
	}
	for i, w := range want {
		g := got[i]
		if !slices.Equal(g.attrs, w.attrs) {
			t.Errorf("line %d attributes %v, want %v in that order", i, g.attrs, w.attrs)
		}
		if l := g.str(t, "level"); l != w.level {
			t.Errorf("line %d level = %q, want %q", i, l, w.level)
		}
		if m := g.str(t, "msg"); m != w.msg {
			t.Errorf("line %d msg = %q, want %q", i, m, w.msg)
		}
		if r := g.str(t, "route"); r != w.route {
			t.Errorf("line %d route = %q, want %q", i, r, w.route)
		}
		if u := g.str(t, "upstream"); u != w.upstream {
			t.Errorf("line %d upstream = %q, want %q", i, u, w.upstream)
		}
		if e := g.str(t, "err"); w.errWrapped && !strings.HasSuffix(e, w.err) {
			t.Errorf("line %d err = %q, want it to end with %q", i, e, w.err)
		} else if !w.errWrapped && e != w.err {
			t.Errorf("line %d err = %q, want %q", i, e, w.err)
		}
		if w.timeout != 0 {
			if d, ok := g.entry["timeout"].(float64); !ok || time.Duration(d) != w.timeout {
				t.Errorf("line %d timeout = %v (%T), want %d nanoseconds", i, g.entry["timeout"], g.entry["timeout"], w.timeout)
			}
		}
	}
}

func checkGatewayError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantBody string) {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body %q", rec.Code, wantStatus, rec.Body.String())
	}
	if got := rec.Result().Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if got := rec.Result().Header.Values("Retry-After"); len(got) != 0 {
		t.Errorf("Retry-After = %q on a %d, want none", got, wantStatus)
	}
	if got := errorBody(t, rec); got != wantBody {
		t.Errorf("error body = %q, want %q", got, wantBody)
	}
}

type fakeTimeoutError struct{ msg string }

func (e fakeTimeoutError) Error() string   { return e.msg }
func (e fakeTimeoutError) Timeout() bool   { return true }
func (e fakeTimeoutError) Temporary() bool { return false }

func stepError(err error) func(*http.Request) (*http.Response, error) {
	return func(*http.Request) (*http.Response, error) {
		return nil, err
	}
}

func TestErrorHandlerLogsTheRouteOfEachUpstreamError(t *testing.T) {
	ordersURL := deadUpstreamURL(t)
	billingURL := deadUpstreamURL(t)
	ordersTimeout := 3 * time.Second
	billingTimeout := 7 * time.Second

	tests := []struct {
		name         string
		ordersErr    error
		billingErr   error
		errWrapped   bool
		wantStatus   int
		wantBody     string
		level, msg   string
		attrs        []string
		wantTimeouts bool
	}{
		{
			name:       "unreachable",
			ordersErr:  refusedError(),
			billingErr: refusedError(),
			errWrapped: true,
			wantStatus: http.StatusBadGateway,
			wantBody:   "service unavailable",
			level:      "ERROR",
			msg:        "upstream unreachable",
			attrs:      []string{"route", "upstream", "err"},
		},
		{
			name:       "request failed",
			ordersErr:  errors.New("orders broke"),
			billingErr: errors.New("billing broke"),
			wantStatus: http.StatusBadGateway,
			wantBody:   "service unavailable",
			level:      "ERROR",
			msg:        "upstream request failed",
			attrs:      []string{"route", "upstream", "err"},
		},
		{
			name:         "timed out",
			ordersErr:    fakeTimeoutError{"orders too slow"},
			billingErr:   fakeTimeoutError{"billing too slow"},
			wantStatus:   http.StatusGatewayTimeout,
			wantBody:     "upstream timed out",
			level:        "WARN",
			msg:          "upstream timed out",
			attrs:        []string{"route", "upstream", "timeout", "err"},
			wantTimeouts: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, table := newBreakerGate(t,
				config.RoutesConfig{Name: "orders-svc", Prefix: "/o", Location: ordersURL, ProxyUpstreamTimeout: ordersTimeout, ProxyRetryBaseDelay: time.Millisecond},
				config.RoutesConfig{Name: "billing-svc", Prefix: "/billing", Location: billingURL, ProxyUpstreamTimeout: billingTimeout, ProxyRetryBaseDelay: time.Millisecond},
			)
			if table.routes[0].Name != "billing-svc" {
				t.Fatalf("first route after sorting = %q, want billing-svc so the order differs from the config", table.routes[0].Name)
			}
			scriptRoute(t, table, "orders-svc", stepError(tt.ordersErr))
			scriptRoute(t, table, "billing-svc", stepError(tt.billingErr))
			buf := captureDefaultLog(t)

			checkGatewayError(t, breakerGet(h, "/o/x"), tt.wantStatus, tt.wantBody)
			checkGatewayError(t, breakerGet(h, "/billing/x"), tt.wantStatus, tt.wantBody)
			checkGatewayError(t, breakerGet(h, "/o/y"), tt.wantStatus, tt.wantBody)

			orders := wantUpstreamLine{level: tt.level, msg: tt.msg, route: "orders-svc", upstream: ordersURL, err: tt.ordersErr.Error(), attrs: tt.attrs, errWrapped: tt.errWrapped}
			billing := wantUpstreamLine{level: tt.level, msg: tt.msg, route: "billing-svc", upstream: billingURL, err: tt.billingErr.Error(), attrs: tt.attrs, errWrapped: tt.errWrapped}
			if tt.wantTimeouts {
				orders.timeout = ordersTimeout
				billing.timeout = billingTimeout
			}
			checkUpstreamErrorLines(t, buf, orders, billing, orders)
		})
	}
}

func TestErrorHandlerKeepsTheRouteAfterTheRequestID(t *testing.T) {
	location := deadUpstreamURL(t)
	h, table := newBreakerGate(t, config.RoutesConfig{Name: "orders-svc", Prefix: "/orders", Location: location, ProxyRetryBaseDelay: time.Millisecond})
	scriptRoute(t, table, "orders-svc", stepRefused)
	buf := captureDefaultLog(t)

	id := uuid.New()
	req := httptest.NewRequest(http.MethodGet, "/orders/x", nil)
	req = req.WithContext(context.WithValue(req.Context(), RequestID{}, id))
	checkGatewayError(t, breakerDo(h, req), http.StatusBadGateway, "service unavailable")

	checkUpstreamErrorLines(t, buf, wantUpstreamLine{
		level: "ERROR", msg: "upstream unreachable", route: "orders-svc", upstream: location,
		err: refusedError().Error(), errWrapped: true, attrs: []string{"RequestID", "route", "upstream", "err"},
	})
	if got := upstreamErrorLines(t, buf)[0].str(t, "RequestID"); got != id.String() {
		t.Errorf("RequestID = %q, want %q", got, id.String())
	}
}

func TestErrorHandlerLogsNothingWhenTheBreakerRejects(t *testing.T) {
	up := newBreakerUpstream(t, http.StatusServiceUnavailable)
	h, table := newBreakerGate(t, config.RoutesConfig{
		Name: "orders-svc", Prefix: "/orders", Location: up.srv.URL,
		ProxyBreakerFailureThreshold: 1, ProxyBreakerOpenDuration: 10 * time.Second,
	})
	b := routeBreaker(t, table, "orders-svc")
	c := freezeBreakerClock(b)

	checkPassedThrough(t, breakerGet(h, "/orders/x"), http.StatusServiceUnavailable)
	checkBreakerState(t, b, stateOpen, 0)

	buf := captureDefaultLog(t)
	checkRejectedByBreaker(t, breakerGet(h, "/orders/x"), "10")
	checkRejectedByBreaker(t, breakerDo(h, httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(`{"item":1}`))), "10")
	id := uuid.New()
	req := httptest.NewRequest(http.MethodGet, "/orders/x", nil)
	checkRejectedByBreaker(t, breakerDo(h, req.WithContext(context.WithValue(req.Context(), RequestID{}, id))), "10")
	if got := buf.String(); got != "" {
		t.Fatalf("rejected requests logged %q, want nothing", got)
	}
	checkHits(t, up, 1)

	c.advance(10 * time.Second)
	up.status.Store(http.StatusOK)
	checkPassedThrough(t, breakerGet(h, "/orders/x"), http.StatusOK)
	if len(breakerLogLines(t, buf)) == 0 {
		t.Fatal("no breaker state-change line after the clock moved, so the capture was not live")
	}
}
