package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

type historyPeriod struct {
	From   time.Time  `json:"from"`
	To     *time.Time `json:"to"`
	Result string     `json:"result"`
}

type historyBody struct {
	Now       time.Time       `json:"now"`
	Available bool            `json:"available"`
	Running   []historyPeriod `json:"running"`
	Targets   []struct {
		Name    string          `json:"name"`
		Outages []historyPeriod `json:"outages"`
		NoData  []historyPeriod `json:"no_data"`
	} `json:"targets"`
}

func getHistory(t *testing.T, port int) (historyBody, bool) {
	t.Helper()
	client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/history", port))
	if err != nil {
		return historyBody{}, false
	}
	defer resp.Body.Close()
	var body historyBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /history = %d, error %v", resp.StatusCode, err)
	}
	return body, true
}

func awaitHistory(t *testing.T, p *checkerProcess, port int, what string, condition func(historyBody) bool) historyBody {
	t.Helper()
	var body historyBody
	deadline := time.Now().Add(10 * time.Second)
	for {
		var ok bool
		if body, ok = getHistory(t, port); ok && condition(body) {
			return body
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting: %s, last answer %+v, log:\n%s", what, body, p.log)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func historySettings(port int, url, history string) string {
	settings := fmt.Sprintf("interval: 20ms\ntimeout: 5s\nworkers: 1\nfailure_threshold: 1\ntargets:\n  - name: a\n    url: %q\n    expected_status: 200\nhistory:\n  path: %q\n", url, history)
	if port != 0 {
		settings += fmt.Sprintf("server:\n  listen_address: \"127.0.0.1\"\n  port: %d\n", port)
	}
	return settings
}

func switchedServer(t *testing.T) (*httptest.Server, *atomic.Bool) {
	t.Helper()
	broken := new(atomic.Bool)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if broken.Load() {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, broken
}

func awaitSaved(t *testing.T, path string, change time.Time) {
	t.Helper()
	var saved, since time.Time
	waitFor(t, "the change of health is in the file", func() bool {
		info, err := os.Stat(path)
		_, journal := os.Stat(path + "-journal")
		if err != nil || !os.IsNotExist(journal) || !info.ModTime().After(change) || !info.ModTime().Equal(saved) {
			since = time.Now()
			if err == nil {
				saved = info.ModTime()
			}
			return false
		}
		return time.Since(since) > 150*time.Millisecond
	})
}

func TestTheHistorySurvivesKillsAndStops(t *testing.T) {
	srv, broken := switchedServer(t)
	path := filepath.Join(t.TempDir(), "history.db")
	var outages, ends []time.Time
	for round, sig := range []syscall.Signal{syscall.SIGKILL, syscall.SIGKILL, syscall.SIGTERM, syscall.SIGKILL} {
		broken.Store(false)
		port := freePort(t)
		p := startChecker(t, checkerSetup{stage: readyWhenWorking, settings: historySettings(port, srv.URL, path)})
		p.waitUntilReady(t)
		body := awaitHistory(t, p, port, "a healthy target", func(b historyBody) bool {
			return b.Available && len(b.Running) == round+1 && b.Now.Sub(b.Running[round].From) > 50*time.Millisecond
		})
		requireEarlierRounds(t, body, outages, ends)

		broken.Store(true)
		body = awaitHistory(t, p, port, "an outage", func(b historyBody) bool { return len(b.Targets[0].Outages) == round+1 })
		outage := body.Targets[0].Outages[round]
		if outage.Result != "FAIL" || outage.To != nil {
			t.Fatalf("round %d: outage = %+v, want one with FAIL that goes on", round, outage)
		}
		outages = append(outages, outage.From)
		if sig == syscall.SIGKILL {
			awaitSaved(t, path, outage.From)
		}
		p.signal(t, sig)
		p.wait(t)
		ends = append(ends, p.ended)
		if strings.Contains(p.log.String(), "the history failed") {
			t.Fatalf("round %d: the log has an error about the history:\n%s", round, p.log)
		}
	}
}

func requireEarlierRounds(t *testing.T, body historyBody, outages, ends []time.Time) {
	t.Helper()
	got := body.Targets[0].Outages
	if len(got) != len(outages) {
		t.Fatalf("%d outages after the start, want %d", len(got), len(outages))
	}
	for i, from := range outages {
		if !got[i].From.Equal(from) || got[i].Result != "FAIL" || got[i].To == nil || got[i].To.After(ends[i]) {
			t.Fatalf("outage %d = %+v, want one with FAIL from %s that ended before %s", i, got[i], from, ends[i])
		}
		if run := body.Running[i]; run.To.After(ends[i]) || run.To.Before(from) {
			t.Fatalf("run %d = %+v, want one that ended between %s and %s", i, run, from, ends[i])
		}
	}
}

func TestTheCheckerWithoutAPortRecordsItsHistoryToo(t *testing.T) {
	srv, broken := switchedServer(t)
	broken.Store(true)
	path := filepath.Join(t.TempDir(), "history.db")
	p := startChecker(t, checkerSetup{stage: readyWhenWorking, settings: historySettings(0, srv.URL, path)})
	p.waitUntilReady(t)
	time.Sleep(200 * time.Millisecond)
	p.signal(t, syscall.SIGTERM)
	if code, _ := p.wait(t); code != 0 {
		t.Fatalf("exit code %d, want 0, log:\n%s", code, p.log)
	}

	port := freePort(t)
	p = startChecker(t, checkerSetup{stage: readyWhenWorking, settings: historySettings(port, srv.URL, path)})
	p.waitUntilReady(t)
	body := awaitHistory(t, p, port, "the history", func(b historyBody) bool { return b.Available && len(b.Running) > 1 })
	if outages := body.Targets[0].Outages; len(outages) == 0 || outages[0].Result != "FAIL" || outages[0].To == nil {
		t.Fatalf("outages = %+v, want the one from the run without a port first", outages)
	}
}

func TestTheCheckerRunsAndStopsWithoutAUsableHistoryFile(t *testing.T) {
	srv, _ := switchedServer(t)
	path := t.TempDir()
	port := freePort(t)
	p := startChecker(t, checkerSetup{stage: readyWhenWorking, settings: historySettings(port, srv.URL, path)})
	p.waitUntilReady(t)
	awaitHistory(t, p, port, "an answer without a history", func(b historyBody) bool { return !b.Available })
	waitFor(t, "a healthy target", func() bool {
		health, err := getHealth(t, fmt.Sprintf("127.0.0.1:%d", port))
		return err == nil && health["a"] == "healthy"
	})
	p.signal(t, syscall.SIGTERM)
	code, took := p.wait(t)
	if code != 0 || took > tableLimit {
		t.Fatalf("exit code %d after %s, want 0 within %s, log:\n%s", code, took, tableLimit, p.log)
	}
	requireCount(t, "errors about the history", p.log.String(), "opening the history failed", 1)
}

func TestStartupStopsOnANegativeRetentionTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.yml")
	settings := historySettings(0, "http://localhost:1", "history.db") + "  retention_days: -1\n"
	if err := os.WriteFile(path, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	code, output := runStartup(t, "CHECKER_CONFIG_PATH="+path)
	if code != 1 || !strings.Contains(output, "history.retention_days must not be negative") {
		t.Fatalf("exit code %d, output:\n%s", code, output)
	}
}
