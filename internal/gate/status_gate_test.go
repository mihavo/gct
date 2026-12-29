package gate

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mihavo/gct/internal/config"
)

func withStatusServer(f *healthGate) *healthGate {
	f.cfg.StatusServer = &config.ServerConfig{ListenAddress: "127.0.0.1", Port: 9092}
	return f
}

func TestGateHasAStatusServerOnlyWithItsBlock(t *testing.T) {
	u := healthUpstream(t, http.StatusOK)
	for _, tt := range []struct {
		name     string
		block    *config.ServerConfig
		wantAddr string
	}{
		{"no block", nil, ""},
		{"an address", &config.ServerConfig{ListenAddress: "127.0.0.1", Port: 9092}, "127.0.0.1:9092"},
		{"an IPv6 address", &config.ServerConfig{ListenAddress: "::1", Port: 9092}, "[::1]:9092"},
		{"only a port", &config.ServerConfig{Port: 9092}, ":9092"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newHealthGate(t, healthRoute("orders", u))
			f.checker.answer(healthBody("orders", true))
			f.cfg.StatusServer = tt.block
			f.run(t, func(t *testing.T) {
				addr := ""
				if f.gate.StatusServer != nil {
					addr = f.gate.StatusServer.Addr
				}
				if addr != tt.wantAddr || (f.gate.StatusServer != nil) != (tt.block != nil) {
					t.Fatalf("status server %+v at %q, want %q", f.gate.StatusServer, addr, tt.wantAddr)
				}
			})
		})
	}
}

func TestGateWithoutAStatusPortDoesNotStart(t *testing.T) {
	f := newHealthGate(t, plainRoute("orders"))
	f.cfg.StatusServer = &config.ServerConfig{ListenAddress: "127.0.0.1"}
	g, err := NewGate(t.Context(), newClient(t, f.redis.Addr()), f.cfg)
	if err == nil || g != nil || !strings.Contains(err.Error(), "status_server.port") {
		t.Fatalf("NewGate() = %v, %v, want an error that names status_server.port", g, err)
	}
	if got := len(f.checker.requests()) + *f.issuerHits; got != 0 {
		t.Errorf("%d requests to the checker and the issuer, want none", got)
	}
}

func TestGateRefusesOnePortNumberForClientsAndStatus(t *testing.T) {
	addresses := []string{"", "0.0.0.0", "127.0.0.1", "127.0.0.2", "localhost", "::", "::1"}
	f := newHealthGate(t, plainRoute("orders"))
	for _, clients := range addresses {
		for _, status := range addresses {
			f.cfg.Server = config.ServerConfig{ListenAddress: clients, Port: 8080}
			f.cfg.StatusServer = &config.ServerConfig{ListenAddress: status, Port: 8080}
			g, err := NewGate(t.Context(), newClient(t, f.redis.Addr()), f.cfg)
			const want = "server.port and status_server.port are both 8080, but they must differ"
			if g != nil || err == nil || err.Error() != want {
				t.Errorf("clients on %q and status on %q: NewGate() = %v, %v, want %q", clients, status, g, err, want)
			}
		}
	}
	if got := len(f.checker.requests()) + *f.issuerHits + f.redis.TotalConnectionCount(); got != 0 {
		t.Errorf("%d requests to the checker and the issuer and connections to Redis, want none", got)
	}
}

func TestGateAcceptsTwoPortsOnOneAddress(t *testing.T) {
	for _, address := range []string{"", "127.0.0.1", "localhost", "::1"} {
		for _, status := range []*config.ServerConfig{nil, {ListenAddress: address, Port: 8079}, {ListenAddress: address, Port: 8081}} {
			f := newHealthGate(t, plainRoute("orders"))
			f.checker.answer(healthBody("orders", true))
			f.cfg.Server = config.ServerConfig{ListenAddress: address, Port: 8080}
			f.cfg.StatusServer = status
			f.run(t, func(t *testing.T) {
				if (f.gate.StatusServer != nil) != (status != nil) {
					t.Errorf("status server = %v with block %+v", f.gate.StatusServer, status)
				}
			})
		}
	}
}

func TestStatusServerDropsSlowRequestsWithinTheTimeToStop(t *testing.T) {
	const timeToStop = 8 * time.Second
	server := newStatusServer(config.ServerConfig{Port: 9092}, http.NewServeMux())
	for name, timeout := range map[string]time.Duration{"read": server.ReadTimeout, "write": server.WriteTimeout} {
		if timeout <= 0 || timeout >= timeToStop {
			t.Errorf("%s timeout = %v, want more than 0 and less than %v", name, timeout, timeToStop)
		}
	}
}

func TestStatusFollowsTheRunningGate(t *testing.T) {
	u := healthUpstream(t, http.StatusServiceUnavailable)
	orders := healthRoute("orders", u)
	orders.ProxyBreakerFailureThreshold, orders.ProxyBreakerOpenDuration = 2, 10*gateHealthInterval
	f := withStatusServer(newHealthGate(t, orders))
	f.checker.answer(healthBody("orders", true))
	f.run(t, func(t *testing.T) {
		check := func(state string, handling requestHandling, reason turnedAwayReason, health healthState) {
			t.Helper()
			got := statusOf(t, f.gate.StatusServer.Handler, "orders")
			if got.Breaker.State != state || got.Handling != handling || got.Reason != reason || got.Health != health {
				t.Fatalf("status = %+v, want %s, %s, %s and %s", got, state, handling, reason, health)
			}
		}
		check("closed", "forwarded", "", "healthy")
		f.get(t, "/orders/1")
		if got := *statusOf(t, f.gate.StatusServer.Handler, "orders").Breaker.FailedInARow; got != 1 {
			t.Fatalf("failed_in_a_row = %d after one failure", got)
		}
		f.get(t, "/orders/1")
		check("open", "turned_away", "breaker_open", "healthy")
		f.report(t, "orders", false)
		check("open", "turned_away", "unhealthy", "unhealthy")
		f.report(t, "orders", true)
		time.Sleep(8 * gateHealthInterval)
		synctest.Wait()
		check("open", "ready_to_test", "", "healthy")
		u.status.Store(http.StatusOK)
		checkPassedThrough(t, f.get(t, "/orders/1"), http.StatusOK)
		check("closed", "forwarded", "", "healthy")
		checkHits(t, u, 3)
	})
}

func TestStatusAnswersWithoutRedisAndShowsNoAddresses(t *testing.T) {
	const password = "s3cret-phrase"
	u := healthUpstream(t, http.StatusServiceUnavailable)
	orders := healthRoute("orders", u)
	orders.Location = withUser(t, orders.Location, "user:"+password)
	orders.ProxyBreakerFailureThreshold = 1
	f := withStatusServer(newHealthGate(t, orders, healthRoute("users", u)))
	f.cfg.CheckerURL = withUser(t, f.cfg.CheckerURL, "user:"+password)
	f.cfg.IssuerURL = withUser(t, f.cfg.IssuerURL, "user:"+password)
	f.checker.answer(healthBody("orders", true, "users", false))
	f.run(t, func(t *testing.T) {
		f.get(t, "/orders/1")
		f.redis.Close()
		body := statusBody(t, f.gate.StatusServer.Handler)
		if !strings.Contains(body, `"checker":"fresh"`) || strings.Count(body, `"handling":"turned_away"`) != 2 {
			t.Fatalf("answer without Redis: %s", body)
		}
		for _, secret := range []string{"s3c", "phr", "user:", "127.0.0.1", "192.0.2.1", "http", "@"} {
			if strings.Contains(body, secret) {
				t.Errorf("the answer has %q: %s", secret, body)
			}
		}
	})
}

func TestPortForClientsDoesNotKnowTheStatus(t *testing.T) {
	u := healthUpstream(t, http.StatusOK)
	for _, prefix := range []string{"/orders", "/routes"} {
		for _, block := range []*config.ServerConfig{nil, {Port: 9092}} {
			t.Run(fmt.Sprintf("route %s, status %t", prefix, block != nil), func(t *testing.T) {
				route := healthRoute("orders", u)
				route.Prefix = prefix
				f := newHealthGate(t, route)
				f.cfg.StatusServer = block
				f.checker.answer(healthBody("orders", true))
				f.run(t, func(t *testing.T) {
					if rec := breakerGet(f.gate.Server.Handler, "/routes"); rec.Code != http.StatusUnauthorized {
						t.Errorf("without a token: %d, want 401", rec.Code)
					}
					rec := f.get(t, "/routes")
					if prefix == "/routes" {
						checkPassedThrough(t, rec, http.StatusOK)
						return
					}
					if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "breaker") {
						t.Errorf("with a token: %d %q, want 404", rec.Code, rec.Body.String())
					}
				})
			})
		}
	}
}

func TestStatusPortServesOnlyItsStatus(t *testing.T) {
	u := healthUpstream(t, http.StatusOK)
	f := withStatusServer(newHealthGate(t, healthRoute("orders", u)))
	f.checker.answer(healthBody("orders", true))
	f.run(t, func(t *testing.T) {
		h := f.gate.StatusServer.Handler
		statusBody(t, h)
		for _, path := range []string{"/", "/orders", "/orders/1", "/routes/", "/routes/orders", "/Routes", "/health", "/targets", "/lines", "/metrics", "/debug/pprof/"} {
			if rec := breakerDo(h, f.request(t, http.MethodGet, path, nil)); rec.Code != http.StatusNotFound {
				t.Errorf("GET %s = %d, want 404", path, rec.Code)
			}
		}
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions} {
			if rec := breakerDo(h, f.request(t, method, "/routes", nil)); rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s /routes = %d, want 405", method, rec.Code)
			}
		}
		checkHits(t, u, 0)
	})
}

func TestStatusRequestsLeaveNothingInTheLog(t *testing.T) {
	u := healthUpstream(t, http.StatusOK)
	routes := []config.RoutesConfig{healthRoute("orders", u)}
	for i := range 200 {
		routes = append(routes, healthRoute(fmt.Sprintf("route-%d", i), u))
	}
	log := captureDefaultLog(t)
	_, table := newBreakerGate(t, routes...)
	status := newStatusHandler(table, mustHealthPoller(t, config.GateConfig{Routes: routes}), limiterConfig(1, 1, time.Second))
	srv := httptest.NewUnstartedServer(nil)
	arrived, written := make(chan struct{}, 1), make(chan error, 1)
	server := newStatusServer(config.ServerConfig{Port: 9092}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Test-Reader") == "leaves" {
			arrived <- struct{}{}
			<-r.Context().Done()
		}
		recorder := &writeRecorder{ResponseWriter: w}
		status.ServeHTTP(recorder, r)
		written <- recorder.err
	}))
	srv.Config = server
	srv.Start()
	t.Cleanup(srv.Close)

	open := func(request string) *net.TCPConn {
		conn, err := net.Dial("tcp", srv.Listener.Addr().String())
		if err != nil {
			t.Fatalf("connecting: %v", err)
		}
		if _, err := io.WriteString(conn, request); err != nil {
			t.Fatalf("asking: %v", err)
		}
		return conn.(*net.TCPConn)
	}
	const request = "GET /routes HTTP/1.1\r\nHost: gate\r\n\r\n"

	whole := open(request)
	response, err := http.ReadResponse(bufio.NewReader(whole), nil)
	if err != nil {
		t.Fatalf("reading: %v", err)
	}
	var got statusResponse
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil || len(got.Routes) != len(routes) {
		t.Fatalf("%d routes and %v, want %d", len(got.Routes), err, len(routes))
	}
	whole.Close()
	if err := <-written; err != nil {
		t.Fatalf("writing a whole answer: %v", err)
	}

	leaves := open("GET /routes HTTP/1.1\r\nHost: gate\r\nTest-Reader: leaves\r\n\r\n")
	<-arrived
	_ = leaves.SetLinger(0)
	leaves.Close()
	if err := <-written; err == nil {
		t.Fatal("the whole answer was written to a reader that left")
	}

	for _, broken := range []string{"nonsense\r\n\r\n", "GET /routes HTTP/1.1\r\nHo"} {
		conn := open(broken)
		if err := conn.CloseWrite(); err != nil {
			t.Fatalf("closing: %v", err)
		}
		_, _ = io.Copy(io.Discard, conn)
		conn.Close()
	}
	srv.Close()
	if got := log.String(); got != "" {
		t.Errorf("log after status requests:\n%s", got)
	}
}

type writeRecorder struct {
	http.ResponseWriter
	err error
}

func (w *writeRecorder) Write(b []byte) (int, error) {
	n, err := w.ResponseWriter.Write(b)
	w.err = err
	return n, err
}
