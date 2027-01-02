package gate

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	appjson "github.com/mihavo/gct/internal/core/json"
	redis "github.com/redis/go-redis/v9"
)

func limiterHandler(t *testing.T, l *Limiter) (http.Handler, *int) {
	t.Helper()
	calls := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	})
	return (&LimiterMiddleware{limiter: l}).Process(next), &calls
}

func serve(h http.Handler, remoteAddr string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/auth/login", nil)
	req.RemoteAddr = remoteAddr
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func errorBody(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body appjson.ErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decoding body %q: %v", rec.Body.String(), err)
	}
	return body.Error
}

func TestLimiterMiddlewareFloodFromOneCallerDoesNotAffectAnother(t *testing.T) {
	l, _ := mustLimiter(t, 3, 1, time.Hour)
	h, calls := limiterHandler(t, l)

	for i := range 3 {
		if rec := serve(h, "10.0.0.1:5000"); rec.Code != http.StatusOK {
			t.Fatalf("request %d from the first caller: status = %d, want 200", i, rec.Code)
		}
	}

	rec := serve(h, "10.0.0.1:5000")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("request past the bucket size: status = %d, want 429", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	if got := errorBody(t, rec); got != ErrRateLimited.Error() {
		t.Fatalf("error body = %q, want %q", got, ErrRateLimited.Error())
	}

	if rec := serve(h, "10.0.0.2:5000"); rec.Code != http.StatusOK {
		t.Fatalf("second caller: status = %d, want 200 while the first is limited", rec.Code)
	}
	if *calls != 4 {
		t.Fatalf("next handler ran %d times, want 4 (3 from the first caller, 1 from the second)", *calls)
	}
}

func TestLimiterMiddlewareSharesABucketAcrossPorts(t *testing.T) {
	tests := []struct {
		name  string
		first string
		same  string
		other string
	}{
		{"ipv4", "10.0.0.1:1111", "10.0.0.1:2222", "10.0.0.2:1111"},
		{"ipv6", "[2001:db8::1]:1111", "[2001:db8::1]:2222", "[2001:db8::2]:1111"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, mr := mustLimiter(t, 1, 1, time.Hour)
			h, _ := limiterHandler(t, l)

			if rec := serve(h, tt.first); rec.Code != http.StatusOK {
				t.Fatalf("first request: status = %d, want 200", rec.Code)
			}
			if rec := serve(h, tt.same); rec.Code != http.StatusTooManyRequests {
				t.Fatalf("same address from another port: status = %d, want 429", rec.Code)
			}
			if rec := serve(h, tt.other); rec.Code != http.StatusOK {
				t.Fatalf("different address: status = %d, want 200", rec.Code)
			}
			if got := mr.Keys(); len(got) != 2 {
				t.Fatalf("keys = %v, want one per address", got)
			}
		})
	}
}

func TestLimiterMiddlewareTreatsEquivalentAddressesAsOneCaller(t *testing.T) {
	tests := []struct {
		name  string
		first string
		same  string
		key   string
	}{
		{"ipv4-mapped ipv6", "10.0.0.1:1111", "[::ffff:10.0.0.1]:2222", redisKeyPrefix + "10.0.0.1"},
		{"ipv6 spelling", "[2001:db8::1]:1111", "[2001:0db8:0:0:0:0:0:1]:2222", redisKeyPrefix + "2001:db8::1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, mr := mustLimiter(t, 1, 1, time.Hour)
			h, _ := limiterHandler(t, l)

			if rec := serve(h, tt.first); rec.Code != http.StatusOK {
				t.Fatalf("first request: status = %d, want 200", rec.Code)
			}
			if rec := serve(h, tt.same); rec.Code != http.StatusTooManyRequests {
				t.Fatalf("equivalent address: status = %d, want 429", rec.Code)
			}
			if got := mr.Keys(); len(got) != 1 || got[0] != tt.key {
				t.Fatalf("keys = %v, want exactly [%s]", got, tt.key)
			}
		})
	}
}

func TestLimiterMiddlewareRejectsAHostThatIsNotAnIP(t *testing.T) {
	l, mr := mustLimiter(t, 3, 1, time.Hour)
	h, calls := limiterHandler(t, l)

	rec := serve(h, "example.com:8080")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if got := errorBody(t, rec); got != "unexpected error" {
		t.Fatalf("error body = %q, want the generic message", got)
	}
	if *calls != 0 {
		t.Fatalf("next handler ran %d times, want 0", *calls)
	}
	if got := mr.Keys(); len(got) != 0 {
		t.Fatalf("keys = %v, want none written for a host that is not an IP", got)
	}
}

func TestLimiterMiddlewareRejectsAnAddressWithoutAPort(t *testing.T) {
	l, mr := mustLimiter(t, 3, 1, time.Hour)
	h, calls := limiterHandler(t, l)

	rec := serve(h, "not-an-address")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if got := errorBody(t, rec); got != "unexpected error" {
		t.Fatalf("error body = %q, want the generic message", got)
	}
	if *calls != 0 {
		t.Fatalf("next handler ran %d times, want 0", *calls)
	}
	if got := mr.Keys(); len(got) != 0 {
		t.Fatalf("keys = %v, want none written for an unparsable address", got)
	}
}

func TestLimiterMiddlewareFailsOpenWhenRedisIsDown(t *testing.T) {
	l, mr := mustLimiter(t, 3, 1, time.Hour)
	h, calls := limiterHandler(t, l)
	mr.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/auth/login", nil).WithContext(ctx)
	req.RemoteAddr = "10.0.0.1:5000"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 when the limiter cannot decide", rec.Code)
	}
	if *calls != 1 {
		t.Fatalf("next handler ran %d times, want 1", *calls)
	}
}

type deadlineRecorder struct {
	atLeast, atMost time.Duration
	started         time.Time
	calls           int
}

func (d *deadlineRecorder) DialHook(next redis.DialHook) redis.DialHook { return next }

func (d *deadlineRecorder) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if deadline, ok := ctx.Deadline(); ok && d.calls == 0 {
			d.atLeast, d.atMost = time.Until(deadline), deadline.Sub(d.started)
		}
		d.calls++
		return next(ctx, cmd)
	}
}

func (d *deadlineRecorder) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func TestLimiterMiddlewareStopsWaitingForARedisItCannotReach(t *testing.T) {
	buf := captureDefaultLog(t)
	release := make(chan struct{})
	client := redis.NewClient(&redis.Options{
		MaxRetries:  -1,
		DialTimeout: time.Minute,
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			<-release
			return nil, errors.New("released")
		},
	})
	t.Cleanup(func() {
		close(release)
		client.Close()
	})
	recorder := &deadlineRecorder{}
	client.AddHook(recorder)
	h, calls := limiterHandler(t, &Limiter{redis: client, config: limiterConfig(3, 1, time.Hour), ttl: time.Hour})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/auth/login", nil).WithContext(ctx)
	req.RemoteAddr = "10.0.0.1:5000"
	recorder.started = time.Now()
	rec := breakerDo(h, req)

	if ctx.Err() != nil {
		t.Fatal("the limiter waited until the request itself was over")
	}
	if rec.Code != http.StatusOK || *calls != 1 {
		t.Errorf("status = %d and next handler ran %d times, want 200 and once", rec.Code, *calls)
	}
	if recorder.calls == 0 {
		t.Fatal("the limiter sent no command")
	}
	if recorder.atLeast > 100*time.Millisecond || recorder.atMost < 100*time.Millisecond {
		t.Errorf("limiter timeout is between %v and %v, want 100ms", recorder.atLeast, recorder.atMost)
	}
	lines := logLinesWith(t, buf, "rate limiter failed")
	if len(lines) != 1 {
		t.Fatalf("%d log lines about the limiter, want 1: %v", len(lines), lines)
	}
	if lines[0]["level"] != "ERROR" || lines[0]["error"] != context.DeadlineExceeded.Error() || lines[0]["ip"] != "10.0.0.1" {
		t.Errorf("log line = %v, want ERROR with the passed deadline and the caller's IP", lines[0])
	}
}

func TestRecoveryMiddlewareLogsThePanic(t *testing.T) {
	broken := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("broken") })

	for _, tt := range []struct {
		name        string
		middlewares []Middleware
		withID      bool
	}{
		{name: "with a request ID", middlewares: []Middleware{&LoggingMiddleware{}, &RecoveryMiddleware{}}, withID: true},
		{name: "without a request ID", middlewares: []Middleware{&RecoveryMiddleware{}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureDefaultLog(t)
			rec := breakerGet(Chain(broken, tt.middlewares...), "/x")

			lines := logLinesWith(t, buf, "panic while serving request")
			if len(lines) != 1 {
				t.Fatalf("%d log lines about the panic, want 1: %v", len(lines), lines)
			}
			if lines[0]["level"] != "ERROR" || lines[0]["error"] != "broken" {
				t.Errorf("log line = %v, want ERROR with the panic's value", lines[0])
			}
			message := "unexpected error"
			id, logged := lines[0]["RequestID"]
			if logged != tt.withID {
				t.Errorf("RequestID in the log line = %v, want %v", logged, tt.withID)
			}
			if tt.withID {
				header := rec.Result().Header.Get("X-Request-Id")
				if header == "" || id != header {
					t.Errorf("RequestID = %v, want %q as in the header", id, header)
				}
				message = "error in request: " + header
			}
			if got := errorBody(t, rec); rec.Code != http.StatusInternalServerError || got != message {
				t.Errorf("answer = %d %q, want 500 %q", rec.Code, got, message)
			}
		})
	}
}

func TestRequestLogLineKeepsItsKeys(t *testing.T) {
	buf := captureDefaultLog(t)
	breakerGet((&LoggingMiddleware{}).Process(http.NotFoundHandler()), "/x")

	lines := logLinesWith(t, buf, "Request Details: ")
	if len(lines) != 1 {
		t.Fatalf("%d request log lines, want 1", len(lines))
	}
	want := []string{"RequestID", "duration:", "level", "method", "msg", "path", "status", "time"}
	if got := slices.Sorted(maps.Keys(lines[0])); !slices.Equal(got, want) {
		t.Errorf("keys = %q, want %q", got, want)
	}
	if lines[0]["level"] != "INFO" {
		t.Errorf("level = %v, want INFO", lines[0]["level"])
	}
}
