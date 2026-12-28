package checker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

type targetRow struct {
	Name         string     `json:"name"`
	Health       string     `json:"health"`
	Result       string     `json:"result"`
	Status       *int       `json:"status"`
	DurationMS   *int64     `json:"duration_ms"`
	FailedInARow *int       `json:"failed_in_a_row"`
	ProbedAt     *time.Time `json:"probed_at"`
}

type targetsAnswer struct {
	Now              *time.Time  `json:"now"`
	Stale            *bool       `json:"stale"`
	FailureThreshold *int        `json:"failure_threshold"`
	Targets          []targetRow `json:"targets"`
}

func (a targetsAnswer) row(t *testing.T, name string) targetRow {
	t.Helper()
	for _, row := range a.Targets {
		if row.Name == name {
			return row
		}
	}
	t.Fatalf("no row for %q", name)
	return targetRow{}
}

func decodeTargets(c *Checker, rec *httptest.ResponseRecorder) (targetsAnswer, error) {
	var answer targetsAnswer
	if rec.Code != http.StatusOK {
		return answer, fmt.Errorf("GET /targets = %d, want 200", rec.Code)
	}
	if got := rec.Result().Header.Get("Content-Type"); got != "application/json" {
		return answer, fmt.Errorf("Content-Type = %q, want application/json", got)
	}
	decoder := json.NewDecoder(bytes.NewReader(rec.Body.Bytes()))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&answer); err != nil {
		return answer, fmt.Errorf("decoding %s: %w", rec.Body, err)
	}
	if answer.Now == nil || answer.Stale == nil || answer.FailureThreshold == nil {
		return answer, fmt.Errorf("now, stale or failure_threshold is missing in %s", rec.Body)
	}
	if len(answer.Targets) != len(c.Config.Targets) {
		return answer, fmt.Errorf("%d targets served, want %d in %s", len(answer.Targets), len(c.Config.Targets), rec.Body)
	}
	for i, row := range answer.Targets {
		if want := c.Config.Targets[i].Name; row.Name != want {
			return answer, fmt.Errorf("target %d is %q, want %q", i, row.Name, want)
		}
		if row.FailedInARow == nil {
			return answer, fmt.Errorf("failed_in_a_row of %q is missing in %s", row.Name, rec.Body)
		}
		probed := row.Result != "PENDING"
		if (row.DurationMS != nil) != probed || (row.ProbedAt != nil) != probed {
			return answer, fmt.Errorf("duration_ms and probed_at of %q don't fit its result in %s", row.Name, rec.Body)
		}
		if answered := row.Result == "OK" || row.Result == "FAIL"; (row.Status != nil) != answered {
			return answer, fmt.Errorf("status of %q doesn't fit its result in %s", row.Name, rec.Body)
		}
		if probed && answer.Now.Before(*row.ProbedAt) {
			return answer, fmt.Errorf("%q was probed after now in %s", row.Name, rec.Body)
		}
		if (row.Health == down) != (*row.FailedInARow >= *answer.FailureThreshold) {
			return answer, fmt.Errorf("health of %q doesn't fit its failed count in %s", row.Name, rec.Body)
		}
		if (row.Result == "OK") != (probed && *row.FailedInARow == 0) {
			return answer, fmt.Errorf("result of %q doesn't fit its failed count in %s", row.Name, rec.Body)
		}
	}
	return answer, nil
}

func readTargets(t *testing.T, c *Checker) targetsAnswer {
	t.Helper()
	answer, err := decodeTargets(c, request(c, http.MethodGet, "/targets"))
	if err != nil {
		t.Fatal(err)
	}
	return answer
}

func requireSameHealth(t *testing.T, c *Checker, answer targetsAnswer) {
	t.Helper()
	for name, health := range readHealth(t, c) {
		if got := answer.row(t, name).Health; got != health {
			t.Fatalf("%q is %s in /targets and %s in /health", name, got, health)
		}
	}
}

func requireStale(t *testing.T, c *Checker, when string, want bool) targetsAnswer {
	t.Helper()
	answer := readTargets(t, c)
	if *answer.Stale != want {
		t.Fatalf("%s: stale = %t, want %t", when, *answer.Stale, want)
	}
	health := http.StatusOK
	if want {
		health = http.StatusServiceUnavailable
	}
	requireStatus(t, c, when, health)
	return answer
}

func requireJSON(t *testing.T, got, want string) {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal([]byte(got), &gotValue); err != nil {
		t.Fatalf("decoding %s: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("decoding %s: %v", want, err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("body = %s\nwant   %s", got, want)
	}
}

func scripted(status int, delay time.Duration) (*http.Response, error) {
	time.Sleep(delay)
	return &http.Response{StatusCode: status, Body: http.NoBody, Header: http.Header{}}, nil
}

func TestTargetsAnswerIsExact(t *testing.T) {
	c := newHealthChecker(t, 0,
		Target{Name: "orders", URL: "http://orders.internal:81/secret", ExpectedStatus: 200},
		Target{Name: "inventory", URL: "http://inventory.internal:82/", ExpectedStatus: 200},
		Target{Name: "search", URL: "http://search.internal:83/", ExpectedStatus: 204},
	)
	c.Config.Timeout = 10 * time.Second
	c.Config.Interval = 2 * time.Second
	zone := time.FixedZone("ahead", 5*60*60+30*60)
	at := func(second int) time.Time { return time.Date(2026, 12, 28, 19, 32, second, 0, zone) }
	clock := &fakeClock{base: at(0)}
	c.now = clock.now
	startGatherer(t, c)

	deliver(t, c, Result{targetName: "inventory", outcome: OutcomeOK, statusCode: 200, duration: time.Millisecond, endedAt: at(1)})
	for range 30 {
		deliver(t, c, Result{
			targetName: "orders",
			outcome:    OutcomeUnreachable,
			errorData:  errors.New("dial tcp orders.internal:81: connect: connection refused"),
			duration:   300 * time.Microsecond,
			endedAt:    at(7),
		})
	}
	deliver(t, c, Result{targetName: "inventory", outcome: OutcomeFail, statusCode: 503, duration: 4100 * time.Microsecond, endedAt: at(8)})
	clock.set(9 * time.Second)

	rec := request(c, http.MethodGet, "/targets")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Result().Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	requireJSON(t, rec.Body.String(), `{
		"now": "2026-12-28T14:02:09Z",
		"stale": false,
		"failure_threshold": 2,
		"targets": [
			{"name": "orders", "health": "unhealthy", "result": "UNREACHABLE", "duration_ms": 1, "failed_in_a_row": 30, "probed_at": "2026-12-28T14:02:07Z"},
			{"name": "inventory", "health": "healthy", "result": "FAIL", "status": 503, "duration_ms": 5, "failed_in_a_row": 1, "probed_at": "2026-12-28T14:02:08Z"},
			{"name": "search", "health": "unknown", "result": "PENDING", "failed_in_a_row": 0}
		]
	}`)
}

func TestTargetsBeforeTheFirstResult(t *testing.T) {
	tests := []struct {
		threshold int
		want      int
	}{{0, 2}, {1, 1}, {5, 5}}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("threshold %d", tt.threshold), func(t *testing.T) {
			c, clock := newClockedChecker(t, tt.threshold, 7*time.Second, 2*time.Second,
				Target{Name: "zulu", URL: "http://localhost/zulu"},
				Target{Name: "alpha", URL: "http://localhost/alpha"},
			)
			body := `{"now": %q, "stale": %t, "failure_threshold": %d, "targets": [
				{"name": "zulu", "health": "unknown", "result": "PENDING", "failed_in_a_row": 0},
				{"name": "alpha", "health": "unknown", "result": "PENDING", "failed_in_a_row": 0}
			]}`
			requireJSON(t, request(c, http.MethodGet, "/targets").Body.String(), fmt.Sprintf(body, clock.now().UTC().Format(time.RFC3339Nano), false, tt.want))
			clock.set(14 * time.Second)
			requireJSON(t, request(c, http.MethodGet, "/targets").Body.String(), fmt.Sprintf(body, clock.now().UTC().Format(time.RFC3339Nano), true, tt.want))
		})
	}
}

func TestTargetsDescribeTheLatestProbeOfEachTarget(t *testing.T) {
	names := []string{"d", "a", "c", "b"}
	outcomes := []Outcome{OutcomeOK, OutcomeFail, OutcomeTimeout, OutcomeUnreachable, OutcomeInvalid, OutcomeUnknownError}
	results := []string{"OK", "FAIL", "TIMEOUT", "UNREACHABLE", "INVALID", "ERROR"}

	for _, threshold := range []int{1, 2, 3} {
		t.Run(fmt.Sprintf("threshold %d", threshold), func(t *testing.T) {
			var targets []Target
			want := map[string]targetRow{}
			for _, name := range names {
				targets = append(targets, Target{Name: name, URL: "http://localhost/" + name})
				want[name] = targetRow{Name: name, Health: unknown, Result: "PENDING", FailedInARow: new(0)}
			}
			c, clock := newClockedChecker(t, threshold, time.Hour, time.Hour, targets...)
			startGatherer(t, c)

			random := rand.New(rand.NewPCG(118, uint64(threshold)))
			history := map[string][]Outcome{}
			for step := range 1000 {
				clock.set(time.Duration(step+1) * time.Second)
				name := names[random.IntN(len(names))]
				kind := random.IntN(len(outcomes))
				if random.IntN(4) == 0 {
					kind = 0
				}
				result := Result{
					targetName: name,
					outcome:    outcomes[kind],
					duration:   time.Duration(random.IntN(5000)+1) * time.Millisecond,
					endedAt:    clock.now().Add(-time.Duration(random.IntN(1000)) * time.Millisecond),
				}
				if kind <= 1 {
					result.statusCode = 200 + random.IntN(300)
				}
				deliver(t, c, result)
				history[name] = append(history[name], outcomes[kind])

				failed := *want[name].FailedInARow + 1
				if kind == 0 {
					failed = 0
				}
				row := targetRow{
					Name:         name,
					Health:       wantedHealth(history[name], threshold),
					Result:       results[kind],
					DurationMS:   new(result.duration.Milliseconds()),
					FailedInARow: &failed,
					ProbedAt:     new(result.endedAt.Round(0).UTC()),
				}
				if kind <= 1 {
					row.Status = &result.statusCode
				}
				want[name] = row

				got := readTargets(t, c)
				for _, name := range names {
					if row := got.row(t, name); !reflect.DeepEqual(row, want[name]) {
						t.Fatalf("step %d: row of %q = %s, want %s", step, name, asJSON(t, row), asJSON(t, want[name]))
					}
				}
				requireSameHealth(t, c, got)
			}
		})
	}
}

func asJSON(t *testing.T, value any) string {
	t.Helper()
	text, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func TestTargetsRoundTheDurationUp(t *testing.T) {
	tests := []struct {
		duration time.Duration
		want     int64
	}{
		{0, 1},
		{1, 1},
		{999 * time.Microsecond, 1},
		{time.Millisecond, 1},
		{time.Millisecond + 1, 2},
		{1500 * time.Millisecond, 1500},
		{10*time.Second + 100*time.Microsecond, 10001},
	}

	c := newHealthChecker(t, 1, Target{Name: "a", URL: "http://localhost"})
	startGatherer(t, c)
	for _, tt := range tests {
		t.Run(tt.duration.String(), func(t *testing.T) {
			deliver(t, c, Result{targetName: "a", outcome: OutcomeTimeout, duration: tt.duration, endedAt: time.Now()})
			if got := *readTargets(t, c).Targets[0].DurationMS; got != tt.want {
				t.Fatalf("duration_ms = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestTargetsShowEveryKindOfRealProbeWithoutAddressesOrErrors(t *testing.T) {
	fine := okServer(t)
	dropping := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	}))
	t.Cleanup(dropping.Close)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	moved := httptest.NewServer(http.RedirectHandler(closed.URL+"/hidden", http.StatusFound))
	t.Cleanup(moved.Close)
	looping := httptest.NewServer(http.RedirectHandler("/hidden", http.StatusFound))
	t.Cleanup(looping.Close)
	hanging := blockingServer(t)

	c := newHealthChecker(t, 2,
		Target{Name: "good", URL: fine.URL + "/hidden", ExpectedStatus: 200},
		Target{Name: "wrong", URL: fine.URL + "/hidden", ExpectedStatus: 418},
		Target{Name: "gone", URL: closed.URL + "/hidden", ExpectedStatus: 200},
		Target{Name: "moved", URL: moved.URL, ExpectedStatus: 200},
		Target{Name: "looping", URL: looping.URL, ExpectedStatus: 200},
		Target{Name: "dropped", URL: dropping.URL + "/hidden", ExpectedStatus: 200},
		Target{Name: "slow", URL: hanging.URL + "/hidden", ExpectedStatus: 200},
		Target{Name: "malformed", URL: "http://hid den.internal", ExpectedStatus: 200},
		Target{Name: "schemeless", URL: "hidden.internal/path", ExpectedStatus: 200},
	)
	c.Config.Timeout = 500 * time.Millisecond
	c.Config.Interval = 20 * time.Millisecond
	out := &tableRecorder{}
	c.Out = out
	want := map[string]string{
		"good": "OK", "wrong": "FAIL", "gone": "UNREACHABLE", "moved": "UNREACHABLE", "looping": "ERROR",
		"dropped": "ERROR", "slow": "TIMEOUT", "malformed": "INVALID", "schemeless": "ERROR",
	}
	hidden := []string{"127.0.0.1", "http", "hid", "internal", "tcp", "dial", "refused", "EOF", "deadline", "invalid", "unsupported", "redirect"}
	for _, srv := range []*httptest.Server{fine, dropping, closed, moved, looping, hanging} {
		hidden = append(hidden, srv.URL[strings.LastIndex(srv.URL, ":"):])
	}

	before := time.Now()
	stop := startSchedule(t, c)
	read := func() targetsAnswer {
		t.Helper()
		rec := request(c, http.MethodGet, "/targets")
		answer, err := decodeTargets(c, rec)
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range hidden {
			if strings.Contains(rec.Body.String(), text) || strings.Contains(fmt.Sprint(rec.Result().Header), text) {
				t.Fatalf("the answer contains %q: %s", text, rec.Body)
			}
		}
		return answer
	}
	waitFor(t, "three probes of every target", func() bool {
		answer := read()
		for _, row := range answer.Targets {
			if row.Result != "PENDING" && row.Result != want[row.Name] {
				t.Fatalf("result of %q = %s, want %s", row.Name, row.Result, want[row.Name])
			}
			if row.ProbedAt != nil && row.ProbedAt.Before(before.Round(0)) {
				t.Fatalf("%q was probed at %s, before the checker started at %s", row.Name, row.ProbedAt, before)
			}
			if row.Result == "PENDING" || (row.Name != "good" && *row.FailedInARow < 3) {
				return false
			}
		}
		return true
	})
	stop()

	answer := read()
	requireSameHealth(t, c, answer)
	table, printed := out.last(t)
	for _, row := range answer.Targets {
		if printed[row.Name] != row.Result {
			t.Errorf("%q is %s in the table and %s in the answer", row.Name, printed[row.Name], row.Result)
		}
	}
	for _, text := range []string{"refused", "deadline", "invalid character", "unsupported protocol"} {
		if !strings.Contains(table, text) {
			t.Errorf("the table has no error with %q, so its absence from the answer proves nothing:\n%s", text, table)
		}
	}
	if got := *answer.row(t, "good").Status; got != 200 {
		t.Errorf("status of the good target = %d, want 200", got)
	}
	if got := *answer.row(t, "wrong").Status; got != 200 {
		t.Errorf("status of the target with a wrong status = %d, want the received 200", got)
	}
	if got := *answer.row(t, "slow").DurationMS; got < 500 {
		t.Errorf("duration_ms of the slow target = %d, want at least the timeout of 500", got)
	}
}

func TestProbeTimeIsWhenTheProbeEnded(t *testing.T) {
	tests := []struct {
		name         string
		url          string
		transport    scriptedTransport
		wantResult   string
		wantDuration int64
		wantElapsed  time.Duration
	}{
		{"answered", "http://a.internal", func(*http.Request) (*http.Response, error) {
			return scripted(200, 1500*time.Millisecond+1)
		}, "OK", 1501, 1500*time.Millisecond + 1},
		{"refused", "http://a.internal", func(*http.Request) (*http.Response, error) {
			time.Sleep(2 * time.Second)
			return nil, &net.OpError{Op: "dial", Err: errors.New("refused")}
		}, "UNREACHABLE", 2000, 2 * time.Second},
		{"timed out", "http://a.internal", (&hangingTransport{}).RoundTrip, "TIMEOUT", 10000, 10 * time.Second},
		{"malformed url", "http://a b.internal", nil, "INVALID", 1, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c := newHealthChecker(t, 1, Target{Name: "a", URL: tt.url, ExpectedStatus: 200})
				skew := 72 * time.Hour
				c.now = func() time.Time { return time.Now().Add(skew) }
				c.client.Transport = tt.transport
				startWorkers(t, c, 1)

				time.Sleep(time.Second)
				ended := c.now().Add(tt.wantElapsed).Round(0)
				send(t, c, c.Config.Targets[0])
				time.Sleep(time.Minute)
				synctest.Wait()

				startGatherer(t, c)
				select {
				case <-c.busy:
				case <-time.After(time.Second):
					t.Fatal("the gatherer got no result")
				}
				time.Sleep(3 * time.Second)

				answer := readTargets(t, c)
				row := answer.Targets[0]
				if row.Result != tt.wantResult || *row.DurationMS != tt.wantDuration {
					t.Errorf("result %s after %d ms, want %s after %d ms", row.Result, *row.DurationMS, tt.wantResult, tt.wantDuration)
				}
				if !row.ProbedAt.Equal(ended) {
					t.Errorf("probed_at = %s, want the end of the probe at %s", row.ProbedAt, ended)
				}
				if want := c.now(); !answer.Now.Equal(want) {
					t.Errorf("now = %s, want the time of the answer, %s", answer.Now, want)
				}
			})
		})
	}
}

func TestTargetsAnswerWithinTheLimitAndStaleJustPastIt(t *testing.T) {
	tests := []struct {
		name     string
		timeout  time.Duration
		interval time.Duration
		limit    time.Duration
	}{
		{"timeout longer than the interval", 7 * time.Second, 2 * time.Second, 13 * time.Second},
		{"interval longer than the timeout", time.Second, 5 * time.Second, 16 * time.Second},
		{"compose settings", 10 * time.Second, 2 * time.Second, 16 * time.Second},
	}
	outcomes := []Outcome{OutcomeOK, OutcomeFail, OutcomeTimeout, OutcomeUnreachable, OutcomeInvalid, OutcomeUnknownError}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, clock := newClockedChecker(t, 2, tt.timeout, tt.interval,
				Target{Name: "a", URL: "http://localhost/a"},
				Target{Name: "never", URL: "http://localhost/never"},
			)
			requireStale(t, c, "at the start", false)
			clock.set(tt.limit)
			requireStale(t, c, "at the limit without a result", false)
			clock.set(tt.limit + 1)
			requireStale(t, c, "just past the limit without a result", true)

			startGatherer(t, c)
			last := tt.limit
			for _, outcome := range outcomes {
				last += 2 * tt.limit
				clock.set(last)
				deliver(t, c, Result{targetName: "a", outcome: outcome, statusCode: 200, endedAt: clock.now()})
				fresh := requireStale(t, c, "after a new "+outcome.String(), false)
				if got := fresh.row(t, "a").Result; got != outcome.String() {
					t.Fatalf("result = %s, want %s", got, outcome)
				}
				for _, step := range []struct {
					when  string
					age   time.Duration
					stale bool
				}{
					{"at the limit", tt.limit, false},
					{"just past the limit", tt.limit + 1, true},
					{"long past the limit", 1000 * tt.limit, true},
				} {
					clock.set(last + step.age)
					answer := requireStale(t, c, step.when, step.stale)
					if !reflect.DeepEqual(answer.Targets, fresh.Targets) {
						t.Fatalf("%s: rows = %s, want the last ones, %s", step.when, asJSON(t, answer.Targets), asJSON(t, fresh.Targets))
					}
					if !answer.Now.Equal(clock.now()) {
						t.Fatalf("%s: now = %s, want %s", step.when, answer.Now, clock.now())
					}
				}
				last += 1000 * tt.limit
			}
		})
	}
}

func TestOneHangingTargetDoesNotMakeTheAnswerStale(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newHealthChecker(t, 1,
			Target{Name: "hangs", URL: "http://hangs.internal", ExpectedStatus: 200},
			Target{Name: "good", URL: "http://good.internal", ExpectedStatus: 200},
		)
		c.Config.Timeout = time.Second
		c.Config.Interval = 2 * time.Second
		var probes atomic.Int64
		release := make(chan struct{})
		c.client.Transport = scriptedTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Hostname() == "hangs.internal" && probes.Add(1) == 2 {
				<-release
			}
			return scripted(200, 0)
		})
		startSchedule(t, c)
		defer close(release)

		time.Sleep(3 * time.Second)
		synctest.Wait()
		first := requireStale(t, c, "after the first probes", false)
		time.Sleep(time.Hour)
		synctest.Wait()
		later := requireStale(t, c, "an hour into the hanging probe", false)
		if got, want := later.row(t, "hangs"), first.row(t, "hangs"); !reflect.DeepEqual(got, want) {
			t.Errorf("row of the hanging target = %s, want the last one, %s", asJSON(t, got), asJSON(t, want))
		}
		if age := later.Now.Sub(*later.row(t, "hangs").ProbedAt); age != time.Hour+time.Second {
			t.Errorf("the latest probe of the hanging target is %s old, want 1h0m1s", age)
		}
		if age := later.Now.Sub(*later.row(t, "good").ProbedAt); age > 2*time.Second {
			t.Errorf("the latest probe of the good target is %s old, want at most one interval", age)
		}
	})
}

func TestBlockedOutputKeepsTheLastRowsAsStaleUntilItIsReleased(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newHealthChecker(t, 1, Target{Name: "a", URL: "http://a.internal", ExpectedStatus: 200})
		c.Config.Timeout = 7 * time.Second
		c.Config.Interval = 2 * time.Second
		var broken atomic.Bool
		c.client.Transport = scriptedTransport(func(*http.Request) (*http.Response, error) {
			if broken.Load() {
				return scripted(500, 0)
			}
			return scripted(200, 0)
		})
		out := &blockingOutput{entered: make(chan struct{}, 1), release: make(chan struct{})}
		c.Out = out
		startSchedule(t, c)
		release := sync.OnceFunc(func() { close(out.release) })
		defer release()

		time.Sleep(5 * time.Second)
		synctest.Wait()
		out.armed.Store(true)
		<-out.entered
		synctest.Wait()
		broken.Store(true)
		before := requireStale(t, c, "when the output blocks", false)
		if before.Targets[0].Result != "OK" {
			t.Fatalf("result = %s before the output blocks, want OK", before.Targets[0].Result)
		}

		for range 3 {
			time.Sleep(time.Minute)
			answer := requireStale(t, c, "while the output is blocked", true)
			if !reflect.DeepEqual(answer.Targets, before.Targets) {
				t.Fatalf("rows = %s, want the last ones, %s", asJSON(t, answer.Targets), asJSON(t, before.Targets))
			}
			if !answer.Now.Equal(time.Now()) {
				t.Fatalf("now = %s, want %s", answer.Now, time.Now())
			}
		}

		release()
		time.Sleep(5 * time.Second)
		synctest.Wait()
		after := requireStale(t, c, "after the release", false)
		if row := after.Targets[0]; row.Health != down || row.Result != "FAIL" || *row.Status != 500 {
			t.Errorf("row after the release = %s, want the failed probe", asJSON(t, row))
		}
	})
}

func TestNowIsNeverBeforeAProbeThatEndsDuringTheRequest(t *testing.T) {
	c := newHealthChecker(t, 1, Target{Name: "a", URL: "http://localhost"})
	clock := &fakeClock{base: time.Now().Round(0)}
	var armed atomic.Bool
	c.now = func() time.Time {
		now := clock.now()
		if armed.CompareAndSwap(true, false) {
			clock.set(time.Minute)
			deliver(t, c, Result{targetName: "a", outcome: OutcomeOK, statusCode: 200, endedAt: clock.now()})
		}
		return now
	}
	startGatherer(t, c)
	deliver(t, c, Result{targetName: "a", outcome: OutcomeFail, statusCode: 500, endedAt: clock.now()})

	armed.Store(true)
	readTargets(t, c)
	if armed.Load() {
		t.Fatal("the request never read the clock, so nothing was tested")
	}
	if got := readTargets(t, c).Targets[0].Result; got != "OK" {
		t.Fatalf("result = %s after the request, want OK", got)
	}
}

func TestConcurrentReadersOfTargetsSeeOneProbePerRow(t *testing.T) {
	codes := []int{200, 500, 501, 502}
	health := []string{up, up, down, down}
	url, arrived, statuses := steppedServer(t)
	c := newHealthChecker(t, 2, Target{Name: "a", URL: url, ExpectedStatus: 200})
	startSchedule(t, c)
	awaitProbe(t, arrived)
	statuses <- codes[0]
	awaitProbe(t, arrived)

	compare := func() (targetRow, error) {
		recs := [3]*httptest.ResponseRecorder{}
		for i, path := range []string{"/targets", "/health", "/targets"} {
			recs[i] = request(c, http.MethodGet, path)
		}
		first, err := decodeTargets(c, recs[0])
		if err != nil {
			return targetRow{}, err
		}
		second, err := decodeTargets(c, recs[2])
		if err != nil {
			return targetRow{}, err
		}
		before, after := first.Targets[0], second.Targets[0]
		step := slices.Index(codes, *before.Status)
		if step < 0 || *before.FailedInARow != step || before.Health != health[step] {
			return before, fmt.Errorf("status, count and health are from different probes in %s", recs[0].Body)
		}
		if after.ProbedAt.Before(*before.ProbedAt) {
			return before, fmt.Errorf("probed_at went back from %s to %s", before.ProbedAt, after.ProbedAt)
		}
		want := fmt.Sprintf(`{"targets":[{"name":"a","health":%q}]}`, health[step])
		if got := strings.TrimSpace(recs[1].Body.String()); reflect.DeepEqual(before, after) && got != want {
			return before, fmt.Errorf("/health = %s between two answers with %s", got, recs[0].Body)
		}
		return after, nil
	}

	stop := make(chan struct{})
	var readers sync.WaitGroup
	defer readers.Wait()
	defer close(stop)
	for range 4 {
		readers.Go(func() {
			for {
				select {
				case <-stop:
					return
				case <-time.After(3 * time.Millisecond):
				}
				if _, err := compare(); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}

	for probe := 1; probe <= 100; probe++ {
		statuses <- codes[probe%len(codes)]
		deadline := time.Now().Add(5 * time.Second)
		for released := false; !released; {
			select {
			case <-arrived:
				released = true
			default:
				if time.Now().After(deadline) {
					t.Fatal("the target was not probed again")
				}
				time.Sleep(50 * time.Microsecond)
			}
			row, err := compare()
			if err != nil {
				t.Fatal(err)
			}
			if released && *row.Status != codes[probe%len(codes)] {
				t.Fatalf("status = %d after probe %d, want %d", *row.Status, probe, codes[probe%len(codes)])
			}
		}
	}
}

func TestAReaderThatNeverReadsTargetsHoldsUpNothing(t *testing.T) {
	url, arrived, statuses := steppedServer(t)
	c := newHealthChecker(t, 1, Target{Name: "a", URL: url, ExpectedStatus: 200})
	startSchedule(t, c)
	awaitProbe(t, arrived)

	writing, release := make(chan struct{}, 8), make(chan struct{})
	var handlers sync.WaitGroup
	t.Cleanup(func() {
		close(release)
		handlers.Wait()
	})
	for range 8 {
		handlers.Go(func() {
			stuck := &stuckWriter{header: http.Header{}, writing: writing, release: release}
			c.Server.Handler.ServeHTTP(stuck, httptest.NewRequest(http.MethodGet, "/targets", nil))
		})
	}
	for range 8 {
		awaitProbe(t, writing)
	}

	for i := range 6 {
		status, wantResult, wantHealth := http.StatusOK, "OK", up
		if i%2 == 0 {
			status, wantResult, wantHealth = http.StatusBadGateway, "FAIL", down
		}
		select {
		case statuses <- status:
		case <-time.After(2 * time.Second):
			t.Fatalf("round %d: the probe did not take its answer", i)
		}
		awaitProbe(t, arrived)

		got := make(chan [2]*httptest.ResponseRecorder, 1)
		go func() {
			got <- [2]*httptest.ResponseRecorder{request(c, http.MethodGet, "/targets"), request(c, http.MethodGet, "/health")}
		}()
		select {
		case recs := <-got:
			answer, err := decodeTargets(c, recs[0])
			if err != nil {
				t.Fatal(err)
			}
			if row := answer.Targets[0]; row.Result != wantResult || *row.Status != status || row.Health != wantHealth {
				t.Fatalf("round %d: row = %s, want %s with status %d", i, asJSON(t, row), wantResult, status)
			}
			if want := fmt.Sprintf(`{"targets":[{"name":"a","health":%q}]}`, wantHealth); strings.TrimSpace(recs[1].Body.String()) != want {
				t.Fatalf("round %d: /health = %s, want %s", i, recs[1].Body, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("round %d: an endpoint is locked by a stuck reader of /targets", i)
		}
	}
}

func TestResultsAfterTheCancelChangeNeitherEndpoint(t *testing.T) {
	before := map[string][]Outcome{
		"nothing":        nil,
		"a good probe":   {OutcomeOK},
		"a failed probe": {OutcomeOK, OutcomeFail},
		"two failed":     {OutcomeFail, OutcomeTimeout},
	}
	late := []Result{
		{outcome: OutcomeOK, statusCode: 200},
		{outcome: OutcomeFail, statusCode: 500},
		{outcome: OutcomeUnknownError, errorData: context.Canceled},
	}

	for name, outcomes := range before {
		for _, result := range late {
			for _, age := range []time.Duration{time.Second, time.Hour} {
				t.Run(fmt.Sprintf("%s then %s after %s", name, result.outcome, age), func(t *testing.T) {
					c, clock := newClockedChecker(t, 2, 7*time.Second, 2*time.Second,
						Target{Name: "a", URL: "http://localhost/a"},
						Target{Name: "b", URL: "http://localhost/b"},
					)
					ctx := &switchedContext{Context: context.Background()}
					done := make(chan struct{})
					go func() {
						defer close(done)
						c.GatherAndPresent(ctx)
					}()
					for _, outcome := range outcomes {
						deliver(t, c, Result{targetName: "a", outcome: outcome, statusCode: 200, endedAt: clock.now()})
					}
					clock.set(age)
					targets := request(c, http.MethodGet, "/targets").Body.String()
					health := request(c, http.MethodGet, "/health").Body.String()

					ctx.canceled.Store(true)
					result.endedAt = clock.now()
					for _, name := range []string{"a", "b", "a"} {
						result.targetName = name
						deliver(t, c, result)
					}
					close(c.results)
					<-done

					if got := request(c, http.MethodGet, "/targets").Body.String(); got != targets {
						t.Errorf("/targets = %s after a late result, want %s", got, targets)
					}
					if got := request(c, http.MethodGet, "/health").Body.String(); got != health {
						t.Errorf("/health = %s after a late result, want %s", got, health)
					}
				})
			}
		}
	}
}

func TestCancelDuringProbesLeavesTheRowsAlone(t *testing.T) {
	for range 20 {
		synctest.Test(t, func(t *testing.T) {
			var targets []Target
			for _, name := range strings.Split("abcdefgh", "") {
				targets = append(targets, Target{Name: name, URL: "http://" + name + ".internal", ExpectedStatus: 200})
			}
			c := newHealthChecker(t, 1, targets...)
			c.Config.Timeout = time.Minute
			c.Config.Interval = 2 * time.Second
			var probes atomic.Int64
			hanging := &hangingTransport{}
			c.client.Transport = scriptedTransport(func(r *http.Request) (*http.Response, error) {
				if probes.Add(1) <= int64(len(targets)) {
					return scripted(200, time.Second)
				}
				return hanging.RoundTrip(r)
			})
			stop := startSchedule(t, c)
			time.Sleep(5 * time.Second)
			synctest.Wait()
			if got := probes.Load(); got != int64(2*len(targets)) {
				t.Fatalf("%d probes started, want %d", got, 2*len(targets))
			}
			before := readTargets(t, c)
			for _, row := range before.Targets {
				if row.Result != "OK" || !row.ProbedAt.Equal(before.Now.Add(-2*time.Second)) {
					t.Fatalf("row before the cancel = %s, want a good probe that ended 2s ago", asJSON(t, row))
				}
			}

			stop()
			after := readTargets(t, c)
			if !reflect.DeepEqual(after.Targets, before.Targets) {
				t.Fatalf("rows after the cancel = %s, want %s", asJSON(t, after.Targets), asJSON(t, before.Targets))
			}
			requireSameHealth(t, c, after)
		})
	}
}

func TestTargetsAreServedOnlyToGetOnTheirPath(t *testing.T) {
	c := newHealthChecker(t, 0, Target{Name: "alpha", URL: "http://localhost"})
	tests := []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodPost, "/targets", http.StatusMethodNotAllowed},
		{http.MethodPut, "/targets", http.StatusMethodNotAllowed},
		{http.MethodPatch, "/targets", http.StatusMethodNotAllowed},
		{http.MethodDelete, "/targets", http.StatusMethodNotAllowed},
		{http.MethodOptions, "/targets", http.StatusMethodNotAllowed},
		{http.MethodGet, "/targets/", http.StatusNotFound},
		{http.MethodGet, "/targets/alpha", http.StatusNotFound},
		{http.MethodGet, "/Targets", http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			rec := request(c, tt.method, tt.path)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
			if body := rec.Body.String(); strings.Contains(body, "alpha") || strings.Contains(body, "PENDING") {
				t.Errorf("a target leaked: %s", body)
			}
		})
	}
}

func TestTheTableKeepsItsColumnsAndErrors(t *testing.T) {
	c := newHealthChecker(t, 1,
		Target{Name: "wrong", URL: "http://localhost/wrong", ExpectedStatus: 200},
		Target{Name: "gone", URL: "http://localhost/gone", ExpectedStatus: 204},
		Target{Name: "waiting", URL: "http://localhost/waiting", ExpectedStatus: 200},
		Target{Name: "good", URL: "http://localhost/good", ExpectedStatus: 200},
	)
	c.Config.Interval = time.Hour
	out := &tableRecorder{}
	c.Out = out
	stop := startGatherer(t, c)
	ended := time.Now()
	deliver(t, c, Result{targetName: "wrong", outcome: OutcomeFail, statusCode: 503, expectedStatus: 200, duration: 4100 * time.Microsecond, endedAt: ended})
	deliver(t, c, Result{targetName: "gone", outcome: OutcomeUnreachable, expectedStatus: 204, duration: time.Millisecond, errorData: errors.New("connection refused"), endedAt: ended})
	deliver(t, c, Result{targetName: "good", outcome: OutcomeOK, statusCode: 200, expectedStatus: 200, duration: 2 * time.Second, endedAt: ended})
	stop()

	table, _ := out.last(t)
	_, got, _ := strings.Cut(table, "\n")
	want := strings.Join([]string{
		"TARGET   STATUS  EXPECTED  RESULT       DURATION  ERROR",
		"gone     -       204       UNREACHABLE  1ms       connection refused",
		"good     200     200       OK           2s        ",
		"waiting  -       200       PENDING      0s        ",
		"wrong    503     200       FAIL         4.1ms     ",
		"4 targets, 1 ok, 3 not ok",
		"",
	}, "\n")
	if got != want {
		t.Errorf("the table is\n%s\nwant\n%s", got, want)
	}
}
