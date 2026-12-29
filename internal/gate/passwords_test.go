package gate

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/mihavo/gct/internal/config"
)

const reasonNotShown = "reason not shown, because it can hold a part of the password (percent-encode special characters in it)"

func passwordPart(text string, passwords ...string) string {
	const size = 3
	for _, password := range passwords {
		for i := 0; i+size <= len(password); i++ {
			part := password[i : i+size]
			quoted := strconv.Quote(part)
			if strings.Contains(text, part) || strings.Contains(text, quoted[1:len(quoted)-1]) {
				return part
			}
		}
	}
	return ""
}

func withUser(t *testing.T, address, userinfo string) string {
	t.Helper()
	scheme, host, ok := strings.Cut(address, "://")
	if !ok {
		t.Fatalf("address %q has no scheme", address)
	}
	return scheme + "://" + userinfo + "@" + host
}

func logLinesWith(t *testing.T, buf *syncBuffer, message string) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for line := range strings.Lines(buf.String()) {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if entry["msg"] == message {
			lines = append(lines, entry)
		}
	}
	return lines
}

type invalidURL struct{ raw, shown, reason string }

func urlsThatDontParse() []invalidURL {
	return []invalidURL{
		{"http://user:s3cret@host:bad/", "http://user:***@host:***", `invalid port ":***" after host`},
		{"http://user:s3/cret@host/", "http://user:***@host/", reasonNotShown},
		{"http://user:s3", "http://user:***", `invalid port ":***" after host`},
		{"http://user:s3%zzcret@host", "http://user:***@host", reasonNotShown},
		{"http://localhost:80a/", "http://localhost:***", `invalid port ":***" after host`},
		{"http://local host/", "http://local host/", `invalid character " " in host name`},
	}
}

func TestStartupErrorAboutALocationHasNoPassword(t *testing.T) {
	check := func(location, want string) {
		t.Helper()
		_, err := NewGate(t.Context(), nil, config.GateConfig{Routes: []config.RoutesConfig{
			{Name: "users", Prefix: "/users", Location: "http://user:s3cret@localhost:8081"},
			{Name: "orders", Prefix: "/orders", Location: location},
		}})
		if err == nil || err.Error() != want {
			t.Errorf("location %q: error = %v, want %s", location, err, want)
		}
	}
	for _, u := range urlsThatDontParse() {
		check(u.raw, `route "orders": parsing location: parse "`+u.shown+`": `+u.reason)
	}
	const notAbsolute = " must be an absolute URL such as http://host:port/path"
	check("user:s3cret@host/x", `route "orders": location "user:***@host/x"`+notAbsolute)
	check("//user:s3cret@host/x", `route "orders": location "//user:***@host/x"`+notAbsolute)
	check("localhost:8081", `route "orders": location "localhost:8081"`+notAbsolute)
	check("", `route "orders": location ""`+notAbsolute)
}

func TestStartupErrorAboutTheCheckerURLHasNoPassword(t *testing.T) {
	check := func(checkerURL, want string) {
		t.Helper()
		cfg := gateConfigFor("http://localhost", "http://localhost")
		cfg.CheckerURL = checkerURL
		_, err := NewGate(t.Context(), nil, cfg)
		if err == nil || err.Error() != want {
			t.Errorf("checker_url %q: error = %v, want %s", checkerURL, err, want)
		}
	}
	for _, u := range urlsThatDontParse() {
		check(u.raw, `parsing checker_url: parse "`+u.shown+`": `+u.reason)
	}
	const notAbsolute = " must be an absolute http or https URL such as http://host:port"
	check("user:s3cret@host/x", `checker_url "user:***@host/x"`+notAbsolute)
	check("ftp://localhost:21", `checker_url "ftp://localhost:21"`+notAbsolute)
	check("localhost:8082", `checker_url "localhost:8082"`+notAbsolute)
}

func TestStartupErrorAboutTheIssuerURLHasNoPassword(t *testing.T) {
	mr := miniredis.RunT(t)
	client := newClient(t, mr.Addr())
	start := func(issuerURL string) error {
		t.Helper()
		_, err := NewGate(t.Context(), client, gateConfigFor(issuerURL, "http://localhost"))
		if err == nil {
			t.Fatalf("issuer_url %q: the gate started, want an error", issuerURL)
		}
		return err
	}
	for _, u := range urlsThatDontParse() {
		if got, want := start(u.raw).Error(), `parsing issuer_url: parse "`+u.shown+`": `+u.reason; got != want {
			t.Errorf("issuer_url %q: error = %q, want %q", u.raw, got, want)
		}
	}

	dead := deadUpstreamURL(t)
	_, deadHost, _ := strings.Cut(dead, "://")
	for _, tt := range []struct{ raw, shown, reason string }{
		{withUser(t, dead, "user:pa55w0rd"), "http://user:***@" + deadHost, "connection refused"},
		{withUser(t, dead, "user:pa55%2Fw0rd"), "http://user:***@" + deadHost, "connection refused"},
		{"user:pa55w0rd@host/x", "user:***@host/x", `unsupported protocol scheme "user"`},
		{dead + "/pa55w0rd@host", "http://127.0.0.1:***@host", reasonNotShown},
		{dead, dead, "connection refused"},
		{dead + "/phony/sample@" + deadHost + "/..", `Get "http://127.0.0.1:***@` + deadHost + `/..": `, "connection refused"},
		{dead + "/phony/sample@users/..", `Get "http://127.0.0.1:***@users/..": `, reasonNotShown},
		{dead + "/phony/./sample@users/a", `Get "http://127.0.0.1:***@users/a": `, reasonNotShown},
		{dead + "/a/..", `Get "` + dead + `/jwks": `, "connection refused"},
		{"ftp://user@host/x", `Get "ftp:***@host/x/jwks": `, `unsupported protocol scheme "ftp"`},
		{"ftp://user:pa55w0rd@host/x", `Get "ftp:***@host/x": `, `unsupported protocol scheme "ftp"`},
	} {
		err := start(tt.raw)
		if part := passwordPart(err.Error(), "pa55w0rd", "pa55%2Fw0rd", "phony/sample"); part != "" {
			t.Errorf("issuer_url %q: error shows %q of the password: %v", tt.raw, part, err)
		}
		if !strings.Contains(err.Error(), tt.shown) || !strings.Contains(err.Error(), tt.reason) {
			t.Errorf("issuer_url %q: error = %q, want it to have %q and %q", tt.raw, err, tt.shown, tt.reason)
		}
		if _, ok := errors.AsType[*url.Error](err); !ok {
			t.Errorf("issuer_url %q: errors.As finds no *url.Error in %v", tt.raw, err)
		}
	}
}

func abortingUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestUpstreamErrorLinesHaveNoPassword(t *testing.T) {
	dead := deadUpstreamURL(t)
	failures := []struct {
		name, address, level, msg, body, reason string
		status                                  int
		timeout                                 time.Duration
	}{
		{name: "unreachable", address: dead, level: "ERROR", msg: "upstream unreachable", body: "service unavailable", reason: "connect: connection refused", status: http.StatusBadGateway},
		{name: "request failed", address: abortingUpstream(t).URL, level: "ERROR", msg: "upstream request failed", body: "service unavailable", reason: "EOF", status: http.StatusBadGateway},
		{name: "timed out", address: newStalledUpstream(t).URL, level: "WARN", msg: "upstream timed out", body: "upstream timed out", reason: "timeout awaiting response headers", status: http.StatusGatewayTimeout, timeout: 30 * time.Millisecond},
	}
	for _, failure := range failures {
		_, host, _ := strings.Cut(failure.address, "://")
		for _, u := range []struct{ name, location, shown, reason string }{
			{"password", withUser(t, failure.address, "user:s3cret") + "/api", "http://user:***@" + host + "/api", failure.reason},
			{"encoded password", withUser(t, failure.address, "user:s3%2Fcret%22") + "/api", "http://user:***@" + host + "/api", failure.reason},
			{"password like the host", withUser(t, failure.address, "127.0.0.1:s3cret") + "/api", "http://127.0.0.1:***@" + host + "/api", failure.reason},
			{"looks like a password", failure.address + "/s3cret@users/api", "http://127.0.0.1:***@users/api", reasonNotShown},
			{"no password", failure.address + "/api?a=1", failure.address + "/api?a=1", failure.reason},
			{"user only", withUser(t, failure.address, "user") + "/api", "http://user@" + host + "/api", failure.reason},
		} {
			t.Run(failure.name+"/"+u.name, func(t *testing.T) {
				h, _ := newBreakerGate(t, config.RoutesConfig{Name: "orders-svc", Prefix: "/orders", Location: u.location, ProxyUpstreamTimeout: cmpOr(failure.timeout, 10*time.Second), ProxyRetryBaseDelay: time.Millisecond})
				buf := captureDefaultLog(t)

				checkGatewayError(t, breakerGet(h, "/orders/x"), failure.status, failure.body)

				want := wantUpstreamLine{level: failure.level, msg: failure.msg, route: "orders-svc", upstream: u.shown, err: u.reason, errWrapped: true, attrs: []string{"route", "upstream", "err"}}
				if failure.timeout != 0 {
					want.attrs = []string{"route", "upstream", "timeout", "err"}
					want.timeout = failure.timeout
				}
				checkUpstreamErrorLines(t, buf, want)
				if part := passwordPart(buf.String(), "s3cret", "s3%2Fcret%22", `s3/cret"`); part != "" {
					t.Errorf("the log shows %q of the password: %s", part, buf)
				}
			})
		}
	}
}

func TestUpstreamLineNamesAnUnsupportedScheme(t *testing.T) {
	for _, u := range []struct{ location, shown string }{
		{"ftp://user@host/x", "ftp:***@host/x"},
		{"ftp://user:phony-pw@host/x", "ftp:***@host/x"},
		{"ftp://host/x", "ftp://host/x"},
	} {
		h, _ := newBreakerGate(t, config.RoutesConfig{Name: "orders-svc", Prefix: "/orders", Location: u.location, ProxyUpstreamTimeout: 10 * time.Second, ProxyRetryBaseDelay: time.Millisecond})
		buf := captureDefaultLog(t)
		checkGatewayError(t, breakerGet(h, "/orders/x"), http.StatusBadGateway, "service unavailable")
		checkUpstreamErrorLines(t, buf, wantUpstreamLine{level: "ERROR", msg: "upstream request failed", route: "orders-svc", upstream: u.shown, err: `unsupported protocol scheme "ftp"`, errWrapped: true, attrs: []string{"route", "upstream", "err"}})
		if part := passwordPart(buf.String(), "phony-pw"); part != "" {
			t.Errorf("the log shows %q of the password: %s", part, buf)
		}
	}
}

func cmpOr(value, fallback time.Duration) time.Duration {
	if value != 0 {
		return value
	}
	return fallback
}

func TestPollLineHasNoPassword(t *testing.T) {
	dead := deadUpstreamURL(t)
	stalled := newStalledUpstream(t).URL
	_, deadHost, _ := strings.Cut(dead, "://")
	_, stalledHost, _ := strings.Cut(stalled, "://")
	for _, tt := range []struct {
		name, checkerURL, want string
		interval               time.Duration
	}{
		{"password", withUser(t, dead, "user:s3cret"), `Get "http://user:***@` + deadHost + `/health": dial tcp ` + deadHost + ": connect: connection refused", time.Minute},
		{"encoded password", withUser(t, dead, "user:s3%2Fcret") + "/x", `Get "http://user:***@` + deadHost + `/x/health": dial tcp ` + deadHost + ": connect: connection refused", time.Minute},
		{"looks like a password", dead + "/s3cret@checker", `Get "http://127.0.0.1:***@checker/health": ` + reasonNotShown, time.Minute},
		{"timeout", withUser(t, stalled, "user:s3cret"), `Get "http://user:***@` + stalledHost + `/health": context deadline exceeded`, 250 * time.Millisecond},
		{"no password", dead, `Get "` + dead + `/health": dial tcp ` + deadHost + ": connect: connection refused", time.Minute},
		{"dots at the end", dead + "/phony/sample@" + deadHost + "/..", `Get "http://127.0.0.1:***@` + deadHost + `/..": dial tcp ` + deadHost + ": connect: connection refused", time.Minute},
		{"dots at the end and another host", dead + "/phony/sample@users/..", `Get "http://127.0.0.1:***@users/..": ` + reasonNotShown, time.Minute},
		{"encoded dots at the end", dead + "/phony/sample@users/%2e%2e", `Get "http://127.0.0.1:***@users/%2e%2e/health": ` + reasonNotShown, time.Minute},
		{"dots in the middle", dead + "/phony/../sample@users/a", `Get "http://127.0.0.1:***@users/a": ` + reasonNotShown, time.Minute},
		{"query", dead + "/a?phony/sample@users/..", `Get "http://127.0.0.1:***@users/..": ` + reasonNotShown, time.Minute},
		{"password and dots", withUser(t, dead, "user:s3cret") + "/a/..", `Get "http://user:***@` + deadHost + `/health": dial tcp ` + deadHost + ": connect: connection refused", time.Minute},
		{"dots without a password", dead + "/a/..", `Get "` + dead + `/health": dial tcp ` + deadHost + ": connect: connection refused", time.Minute},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := mustHealthPoller(t, healthConfig(tt.checkerURL, tt.interval, "orders"))
			buf := captureDefaultLog(t)
			p.poll(t.Context())
			lines := logLinesWith(t, buf, "polling the checker failed")
			if len(lines) != 1 {
				t.Fatalf("got %d lines about the poll, want 1: %s", len(lines), buf)
			}
			if lines[0]["level"] != "WARN" || lines[0]["err"] != tt.want {
				t.Errorf("line = %v, want WARN with err %q", lines[0], tt.want)
			}
			if part := passwordPart(buf.String(), "s3cret", "s3%2Fcret", "phony/sample"); part != "" {
				t.Errorf("the log shows %q of the password: %s", part, buf)
			}
		})
	}
}

type refusingTransport struct{}

func (refusingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("connection refused")
}

func TestPollLineOfAnEmptyPortNamesTheJoinedURL(t *testing.T) {
	for _, tt := range []struct{ checkerURL, want string }{
		{"http://host:", `Get "http://host/health": connection refused`},
		{"http://host:80", `Get "http://host:80/health": connection refused`},
	} {
		p := mustHealthPoller(t, healthConfig(tt.checkerURL, time.Minute, "orders"))
		p.client.Transport = refusingTransport{}
		buf := captureDefaultLog(t)
		p.poll(t.Context())
		lines := logLinesWith(t, buf, "polling the checker failed")
		if len(lines) != 1 || lines[0]["err"] != tt.want {
			t.Errorf("checker_url %q: lines = %v, want one with err %q", tt.checkerURL, lines, tt.want)
		}
	}
}

func TestFailedPollKeepsItsCause(t *testing.T) {
	p := mustHealthPoller(t, healthConfig(withUser(t, newStalledUpstream(t).URL, "user:s3cret"), 250*time.Millisecond, "orders"))
	_, err := p.fetch(t.Context())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("errors.Is doesn't find the deadline in %v", err)
	}
	if netErr, ok := errors.AsType[net.Error](err); !ok || !netErr.Timeout() {
		t.Errorf("the timeout isn't found in %v", err)
	}
}

func TestPollSendsThePasswordFromTheConfig(t *testing.T) {
	checker := newHealthChecker(t)
	var user, password string
	checker.handle(func(w http.ResponseWriter, r *http.Request) {
		user, password, _ = r.BasicAuth()
		_, _ = io.WriteString(w, healthBody("orders", "healthy"))
	})
	p := mustHealthPoller(t, healthConfig(withUser(t, checker.srv.URL, "us%40er:s3%2Fcret%3A"), time.Minute, "orders"))
	if _, err := p.fetch(t.Context()); err != nil {
		t.Fatalf("fetch() error = %v", err)
	}
	if user != "us@er" || password != "s3/cret:" {
		t.Errorf("the checker got %q and %q, want %q and %q", user, password, "us@er", "s3/cret:")
	}
}

type passwordGate struct {
	gate   *Gate
	key    *ecdsa.PrivateKey
	log    *syncBuffer
	shown  string
	fail   func()
	logins func() []string
}

func startPasswordGate(t *testing.T, path, userinfo string) passwordGate {
	t.Helper()
	key := newTestKey(t)
	body := jwkSetJSON(t, map[string]*ecdsa.PublicKey{testKid: &key.PublicKey})
	var mu sync.Mutex
	failing := false
	var logins []string
	issuer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		user, password, _ := r.BasicAuth()
		logins = append(logins, user+" "+password)
		if failing {
			panic(http.ErrAbortHandler)
		}
		_, _ = w.Write(body)
	}))
	issuer.Config.SetKeepAlivesEnabled(false)
	issuer.Start()
	t.Cleanup(issuer.Close)
	path = strings.ReplaceAll(path, "HOST", strings.TrimPrefix(issuer.URL, "http://"))
	issuerURL := issuer.URL
	if userinfo != "" {
		issuerURL = withUser(t, issuer.URL, userinfo)
	}
	upstream, _ := newHeaderEchoUpstream(t)
	mr := miniredis.RunT(t)
	buf := captureDefaultLog(t)
	cfg := gateConfigFor(issuerURL+path, withUser(t, upstream.URL, "user:phony-pw"))
	cfg.CheckerURL = "http://user:phony-pw@" + strings.TrimPrefix(deadUpstreamURL(t), "http://")
	cfg.HealthPollInterval = time.Hour
	g, err := NewGate(t.Context(), newClient(t, mr.Addr()), cfg)
	if err != nil {
		t.Fatalf("NewGate() error = %v", err)
	}
	return passwordGate{
		gate:  g,
		key:   key,
		log:   buf,
		shown: strings.TrimPrefix(issuer.URL, "http://"),
		fail: func() {
			mu.Lock()
			defer mu.Unlock()
			failing = true
		},
		logins: func() []string {
			mu.Lock()
			defer mu.Unlock()
			return slices.Clone(logins)
		},
	}
}

func (g passwordGate) request(t *testing.T, kid string) int {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/auth/x", nil)
	request.Header.Set("Authorization", "Bearer "+signToken(t, jwt.SigningMethodES256, g.key, kid, validClaims("client")))
	rec := httptest.NewRecorder()
	g.gate.Server.Handler.ServeHTTP(rec, request)
	return rec.Code
}

func TestRefreshLineOfTheKeyLibraryHasNoPassword(t *testing.T) {
	const message = "Failed to refresh HTTP JWK Set from remote HTTP resource."
	const cause = "failed to perform HTTP request for JWK Set refresh: "
	for _, tt := range []struct {
		name, path, userinfo string
		login                string
		wantURL, wantReason  string
	}{
		{"password", "", "user:phony-pw", "user phony-pw", "http://user:***@HOST" + JWKSPath, "EOF"},
		{"encoded password", "", "us%40er:phony%2Fpw", "us@er phony/pw", "http://us%40er:***@HOST" + JWKSPath, "EOF"},
		{"looks like a password", "/phony-pw@keys", "", " ", "http://127.0.0.1:***@keys" + JWKSPath, reasonNotShown},
		{"no password", "", "", " ", "http://HOST" + JWKSPath, "EOF"},
		{"dots at the end", "/phony/sample@HOST/..", "", " ", "http://127.0.0.1:***@HOST/..", "EOF"},
		{"dots at the end and another host", "/phony/sample@keys/..", "", " ", "http://127.0.0.1:***@keys/..", reasonNotShown},
		{"password and dots", "/a/..", "user:phony-pw", "user phony-pw", "http://user:***@HOST" + JWKSPath, "EOF"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := startPasswordGate(t, tt.path, tt.userinfo)
			g.fail()
			if code := g.request(t, "unknown-kid"); code != http.StatusUnauthorized {
				t.Errorf("status with an unknown key = %d, want 401", code)
			}

			lines := logLinesWith(t, g.log, message)
			if len(lines) != 1 {
				t.Fatalf("got %d refresh lines, want 1: %s", len(lines), g.log)
			}
			wantURL := strings.ReplaceAll(tt.wantURL, "HOST", g.shown)
			if got := lines[0]["url"]; got != wantURL {
				t.Errorf("url = %q, want %q", got, wantURL)
			}
			text, _ := lines[0]["error"].(string)
			if !strings.HasSuffix(text, tt.wantReason) || tt.wantReason == "EOF" && !strings.HasPrefix(text, cause+`Get "`) {
				t.Errorf("error = %q, want the library's text with the reason %q", text, tt.wantReason)
			}
			if named := strings.ReplaceAll(wantURL, "%40", "@"); !strings.Contains(text, `Get "`+named+`": `) {
				t.Errorf("error = %q, want it to name %q", text, named)
			}
			if lines[0]["level"] != "ERROR" {
				t.Errorf("level = %v, want ERROR", lines[0]["level"])
			}
			for line := range strings.Lines(g.log.String()) {
				if strings.Contains(line, message) {
					if keys := logLineKeys(t, line); !slices.Equal(keys, []string{"time", "level", "msg", "error", "url"}) {
						t.Errorf("fields = %v, want time, level, msg, error and url", keys)
					}
				}
			}
			if part := passwordPart(g.log.String(), "phony-pw", "phony%2Fpw", "phony/pw", "phony/sample"); part != "" {
				t.Errorf("the log shows %q of the password: %s", part, g.log)
			}
			if got, want := g.logins(), []string{tt.login, tt.login}; !slices.Equal(got, want) {
				t.Errorf("the issuer got the logins %q, want %q", got, want)
			}
		})
	}
}

func TestALoggedGateHasNoPasswordsWhileItServes(t *testing.T) {
	g := startPasswordGate(t, "", "user:phony-pw")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 5 {
				slog.Debug("Gate: ", "gate", g.gate)
				slog.Debug("Gate by config: ", "config", g.gate.Config)
			}
		})
		wg.Go(func() {
			for range 2 {
				if code := g.request(t, testKid); code != http.StatusOK && code != http.StatusTooManyRequests {
					t.Errorf("status = %d, want 200", code)
				}
			}
		})
	}
	wg.Wait()
	if part := passwordPart(g.log.String(), "phony-pw"); part != "" {
		t.Errorf("the log shows %q of the password: %s", part, g.log)
	}
	if got := g.gate.Config.Routes[0].Location; !strings.HasPrefix(got, "http://user:phony-pw@") {
		t.Errorf("the gate's location is %q after logging it, want its password kept", got)
	}

	var text strings.Builder
	slog.New(slog.NewTextHandler(&text, nil)).Info("Gate: ", "gate", g.gate)
	shown := g.gate.Config.WithoutPasswords()
	for _, want := range []string{"IssuerURL:" + shown.IssuerURL, "CheckerURL:" + shown.CheckerURL, "Location:" + shown.Routes[0].Location, "Name:auth", "Server:0x"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("the line about the gate is %s, want it to have %q", text.String(), want)
		}
	}
	if part := passwordPart(text.String(), "phony-pw"); part != "" {
		t.Errorf("the line about the gate shows %q of the password: %s", part, text.String())
	}
}
