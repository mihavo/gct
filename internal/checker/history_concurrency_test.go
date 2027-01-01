package checker

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAnswersStaySoundWhileResultsSavesAndTheStopGoOn(t *testing.T) {
	targets := []Target{
		{Name: "steady", URL: "http://steady.internal/", ExpectedStatus: 200},
		{Name: "changing", URL: "http://changing.internal/", ExpectedStatus: 200},
		{Name: "down", URL: "http://down.internal/", ExpectedStatus: 200},
	}
	c := newHealthChecker(t, 1, targets...)
	c.Config.Timeout = 600 * time.Millisecond
	c.Config.Interval = 20 * time.Millisecond
	var probes atomic.Int64
	c.client.Transport = scriptedTransport(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.URL.Host == "down.internal", r.URL.Host == "changing.internal" && probes.Add(1)%6 < 3:
			return scripted(http.StatusBadGateway, 0)
		default:
			return scripted(http.StatusOK, 0)
		}
	})
	stop := startSchedule(t, c)

	const readers = 3
	stopped := make(chan struct{})
	bodies := make([][][]byte, readers)
	var reading sync.WaitGroup
	stopReading := sync.OnceFunc(func() {
		close(stopped)
		reading.Wait()
	})
	t.Cleanup(stopReading)
	for i := range readers {
		reading.Go(func() {
			for {
				select {
				case <-stopped:
					return
				default:
				}
				if got := request(c, http.MethodGet, "/health").Code; got != http.StatusOK && got != http.StatusServiceUnavailable {
					t.Errorf("GET /health = %d", got)
				}
				if got := request(c, http.MethodGet, "/targets").Code; got != http.StatusOK {
					t.Errorf("GET /targets = %d", got)
				}
				rec := request(c, http.MethodGet, "/history")
				if rec.Code != http.StatusOK {
					t.Errorf("GET /history = %d", rec.Code)
				}
				bodies[i] = append(bodies[i], rec.Body.Bytes())
				time.Sleep(3 * time.Millisecond)
			}
		})
	}
	for range 3 {
		reached := probes.Load() + 12
		waitFor(t, "more probes", func() bool { return probes.Load() >= reached })
		unlock := lockHistory(t, c.Config.History.Path, "IMMEDIATE")
		reached = probes.Load() + 12
		waitFor(t, "more probes while the file is locked", func() bool { return probes.Load() >= reached })
		unlock()
	}
	stop()
	last, _ := readHistoryBody(t, c)
	stopReading()

	for i := range bodies {
		if len(bodies[i]) == 0 {
			t.Fatalf("reader %d has no answer", i)
		}
		var before historyAnswer
		for _, body := range bodies[i] {
			var answer historyAnswer
			if err := json.Unmarshal(body, &answer); err != nil {
				t.Fatalf("decoding %q: %v", body, err)
			}
			requireSoundHistory(t, c, answer)
			if answer.Now.Before(before.Now) {
				t.Fatalf("an answer from %s came after one from %s", answer.Now, before.Now)
			}
			for _, target := range before.Targets {
				later := answer.target(t, target.Name).Outages
				for n, outage := range target.Outages {
					if n >= len(later) || !later[n].From.Equal(outage.From) || *later[n].Result != *outage.Result {
						t.Fatalf("outage %s of %q is gone or different in the next answer", describeSpan(outage), target.Name)
					}
				}
			}
			before = answer
		}
	}

	again := newHealthChecker(t, 1, targets...)
	again.Config.Timeout, again.Config.Interval = c.Config.Timeout, c.Config.Interval
	again.Config.History.Path = c.Config.History.Path
	startGatherer(t, again)
	answer, _ := readHistoryBody(t, again)
	requireSoundHistory(t, again, answer)
	for _, target := range last.Targets {
		if got, want := fmt.Sprint(describeAll(answer.target(t, target.Name).Outages)), fmt.Sprint(describeAll(target.Outages)); got != want {
			t.Fatalf("outages of %q after the restart are\n%s\nwant\n%s", target.Name, got, want)
		}
	}
}

func describeAll(spans []historySpan) (lines []string) {
	for _, span := range spans {
		lines = append(lines, describeSpan(span)+" "+*span.Result)
	}
	return lines
}

func TestAReaderThatNeverReadsTheHistoryHoldsUpNothing(t *testing.T) {
	s := newHistoryScene(t)
	s.start(1, "a").report(OutcomeOK, "a")
	const stuck = 8
	writing, release := make(chan struct{}, stuck), make(chan struct{})
	var handlers sync.WaitGroup
	free := sync.OnceFunc(func() {
		close(release)
		handlers.Wait()
	})
	t.Cleanup(free)
	for range stuck {
		handlers.Go(func() {
			w := &stuckWriter{header: http.Header{}, writing: writing, release: release}
			s.c.Server.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/history", nil))
		})
	}
	for range stuck {
		awaitProbe(t, writing)
	}

	s.at(2*time.Second).report(OutcomeFail, "a")
	requireHealth(t, s.c, "with stuck readers", map[string]string{"a": down})
	s.requireTimeline("with stuck readers", "a", "0s healthy", "2s FAIL goes on", "2s now")
	s.at(4*time.Second).report(OutcomeOK, "a")
	began := time.Now()
	s.stop()
	if took := time.Since(began); took > time.Second {
		t.Errorf("the stop took %s with stuck readers", took)
	}
	s.at(5*time.Second).start(1, "a")
	s.requireTimeline("after a restart", "a", "0s healthy", "2s FAIL", "4s not running", "5s now")
}

func TestARequestBeforeTheStartWaitsForTheHistory(t *testing.T) {
	c := newHealthChecker(t, 1, Target{Name: "a", URL: "http://localhost"})
	now, asked := c.now, make(chan struct{})
	signal := sync.OnceFunc(func() { close(asked) })
	c.now = func() time.Time {
		signal()
		return now()
	}
	answered := make(chan string, 1)
	go func() { answered <- request(c, http.MethodGet, "/history").Body.String() }()
	awaitProbe(t, asked)
	startGatherer(t, c)
	select {
	case body := <-answered:
		var answer historyAnswer
		if err := json.Unmarshal([]byte(body), &answer); err != nil || !answer.Available {
			t.Fatalf("GET /history = %s, want an available history", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no answer although the checker has started")
	}
}

func TestResultsAfterTheStopAreNotRecorded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	checkResultsAfterCancel(t, OutcomeFail,
		func() *Checker {
			c := newHealthChecker(t, 1, Target{Name: "a", URL: "http://localhost"})
			c.Config.History.Path = path
			return c
		},
		func(run int, _ *Checker) {
			if run%50 != 49 {
				return
			}
			again := newHealthChecker(t, 1, Target{Name: "a", URL: "http://localhost"})
			again.Config.History.Path = path
			stop := startGatherer(t, again)
			answer, _ := readHistoryBody(t, again)
			if outages := answer.target(t, "a").Outages; len(outages) != 0 {
				t.Fatalf("up to run %d: a result after the stop is in the history: %v", run, describeAll(outages))
			}
			stop()
		},
	)
}
