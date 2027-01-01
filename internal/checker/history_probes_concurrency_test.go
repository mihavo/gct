package checker

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestReadersOfTargetProbesHoldUpNothingAndMissNothing(t *testing.T) {
	const (
		step    = 100 * time.Millisecond
		results = 900
	)
	s := newHistoryScene(t)
	s.start(1, "a", "b")
	db, err := sql.Open("sqlite", s.path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	watcher, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { watcher.Close() })
	if _, err := watcher.ExecContext(context.Background(), "PRAGMA busy_timeout = 2000"); err != nil {
		t.Fatal(err)
	}
	commits := func() (version int64) {
		if err := watcher.QueryRowContext(context.Background(), "PRAGMA data_version").Scan(&version); err != nil {
			t.Fatalf("watching the file: %v", err)
		}
		return version
	}

	var reported, answers atomic.Int64
	stopped := make(chan struct{})
	var reading sync.WaitGroup
	stopReading := sync.OnceFunc(func() {
		close(stopped)
		reading.Wait()
	})
	t.Cleanup(stopReading)
	for range 4 {
		reading.Go(func() {
			for {
				select {
				case <-stopped:
					return
				default:
				}
				low := reported.Load()
				rec := request(s.c, http.MethodGet, probesPath("a", 0, time.Hour))
				high := reported.Load() + 1
				var answer probesAnswerBody
				if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil || !answer.Available {
					t.Errorf("GET /history/probes = %.300s", rec.Body)
					return
				}
				answers.Add(1)
				if got := int64(len(answer.Probes)); got < low || got > high {
					t.Errorf("%d target probes in an answer, want %d to %d", got, low, high)
					return
				}
				for i, probe := range answer.Probes {
					if probe.At.Sub(historyBase) != time.Duration(i+1)*step {
						t.Errorf("target probe %d is from %s, so one is missing or doubled", i, probe.At)
						return
					}
				}
			}
		})
	}

	var longest time.Duration
	for i := 1; i <= results; i++ {
		s.at(time.Duration(i) * step)
		outcome, changes := OutcomeOK, i%300 == 0 || i%300 == 1 && i > 1
		if i%300 == 0 {
			outcome = OutcomeFail
		}
		before := int64(0)
		if changes {
			before = commits()
		}
		began := time.Now()
		s.report(outcome, "a")
		longest = max(longest, time.Since(began))
		reported.Store(int64(i))
		if i%45 == 0 {
			seen := answers.Load()
			waitFor(t, "another answer", func() bool { return answers.Load() > seen || t.Failed() })
		}
		if changes {
			waitFor(t, "a change is saved while others read", func() bool { return commits() != before })
		}
	}
	if longest > time.Second {
		t.Errorf("a result took %s while others read", longest)
	}
	stopReading()
	s.restart(results*step, 1, "a", "b")
	if kept, marks := s.everything("a", 0, time.Hour); len(marks) != results || len(kept) != 1 {
		t.Errorf("%d target probes and kept %v after the restart, want %d", len(marks), kept, results)
	}
}
