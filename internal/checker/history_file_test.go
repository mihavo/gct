package checker

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

const (
	openingFailed = "opening the history failed"
	storingFailed = "storing the history failed"
	notAvailable  = `{"now":"2026-05-20T12:00:00Z","available":false}`
)

func lockHistory(t *testing.T, path, mode string) (unlock func()) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("opening a second connection: %v", err)
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatalf("opening a second connection: %v", err)
	}
	for _, query := range []string{"PRAGMA busy_timeout = 5000", "BEGIN " + mode} {
		if _, err := conn.ExecContext(context.Background(), query); err != nil {
			t.Fatalf("locking the history: %v", err)
		}
	}
	locked := true
	unlock = func() {
		if locked {
			locked = false
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
			conn.Close()
			db.Close()
		}
	}
	t.Cleanup(unlock)
	return unlock
}

func (s *historyScene) crash() *historyScene {
	s.t.Helper()
	s.settle()
	dir := s.t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Dir(s.path))); err != nil {
		s.t.Fatalf("copying the history: %v", err)
	}
	s.path = filepath.Join(dir, filepath.Base(s.path))
	return s
}

func treeOf(t *testing.T, dir string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		content := ""
		if info.Mode().IsRegular() {
			before := info.Mode().Perm()
			if before&0o400 == 0 {
				if err := os.Chmod(path, 0o600); err != nil {
					return err
				}
				defer os.Chmod(path, before)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			content = string(data)
		}
		tree[path] = fmt.Sprintf("%s %s %q", info.Mode(), info.ModTime(), content)
		return nil
	})
	if err != nil {
		t.Fatalf("reading %s: %v", dir, err)
	}
	return tree
}

func recordedHistory(t *testing.T) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "recorded.db")
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.path = path
		s.start(1, "a", "b")
		for i := range 200 {
			s.at(time.Duration(i)*time.Second).report([]Outcome{OutcomeOK, OutcomeFail}[i%2], "a", "b")
		}
		s.stop()
	})
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading the history: %v", err)
	}
	return content
}

func otherDatabase(t *testing.T) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "other.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("creating a database: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE targets (id INTEGER PRIMARY KEY, name TEXT); INSERT INTO targets (name) VALUES ('precious')"); err != nil {
		t.Fatalf("creating a database: %v", err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading the database: %v", err)
	}
	return content
}

func requireOneError(t *testing.T, log *logRecorder, text string) {
	t.Helper()
	for part, want := range map[string]int{"ERROR": 1, "ERROR " + text: 1, "WARN": 0} {
		if got := log.with(part); len(got) != want {
			t.Fatalf("%d log lines with %q, want %d:\n%s", len(got), part, want, strings.Join(got, "\n"))
		}
	}
}

func TestAFileThatCannotBeUsedStaysAsItIsAndStopsNothing(t *testing.T) {
	recorded, other := recordedHistory(t), otherDatabase(t)
	changed := func(at int, with ...byte) []byte {
		content := bytes.Clone(recorded)
		copy(content[at:], with)
		return content
	}
	file := func(content []byte, mode os.FileMode) func(t *testing.T, path string) {
		return func(t *testing.T, path string) {
			if err := os.WriteFile(path, content, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, mode); err != nil {
				t.Fatal(err)
			}
		}
	}
	readOnlyFolder := func(content []byte) func(t *testing.T, path string) {
		return func(t *testing.T, path string) {
			if content != nil {
				file(content, 0o600)(t, path)
			}
			if err := os.Chmod(filepath.Dir(path), 0o500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(filepath.Dir(path), 0o700) })
		}
	}
	for _, tt := range []struct {
		name        string
		permissions bool
		prepare     func(t *testing.T, path string)
	}{
		{"a folder", false, func(t *testing.T, path string) {
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
		}},
		{"a named pipe", false, func(t *testing.T, path string) {
			if err := syscall.Mkfifo(path, 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"a missing folder", false, func(t *testing.T, path string) {
			if err := os.Remove(filepath.Dir(path)); err != nil {
				t.Fatal(err)
			}
		}},
		{"a file nobody may read", true, file(recorded, 0)},
		{"a file nobody may write", true, file(recorded, 0o400)},
		{"a folder nobody may write", true, readOnlyFolder(recorded)},
		{"an empty folder nobody may write", true, readOnlyFolder(nil)},
		{"one byte", false, file([]byte("x"), 0o600)},
		{"a text", false, file(bytes.Repeat([]byte("not a database\n"), 1000), 0o600)},
		{"zeros", false, file(make([]byte, 8192), 0o600)},
		{"a database of another program", false, file(other, 0o600)},
		{"cut off in the header", false, file(recorded[:50], 0o600)},
		{"cut off after the header", false, file(recorded[:100], 0o600)},
		{"cut off after a page", false, file(recorded[:4096], 0o600)},
		{"cut off in the middle", false, file(recorded[:len(recorded)/2], 0o600)},
		{"cut off by a page", false, file(recorded[:len(recorded)-4096], 0o600)},
		{"cut off in the last page", false, file(recorded[:len(recorded)-100], 0o600)},
		{"a broken header", false, file(changed(0, 'X'), 0o600)},
		{"a broken first page", false, file(changed(100, bytes.Repeat([]byte{0xff}, 500)...), 0o600)},
		{"a broken last page", false, file(changed(len(recorded)-4096, bytes.Repeat([]byte{0xff}, 4096)...), 0o600)},
	} {
		for _, neighbors := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, neighbors %t", tt.name, neighbors), func(t *testing.T) {
				if tt.permissions && os.Getuid() == 0 {
					t.Skip("root may read and write everything")
				}
				if neighbors && (tt.name == "a missing folder" || strings.HasPrefix(tt.name, "an empty folder")) {
					t.Skip("there is no file with neighbors")
				}
				log := recordLog(t, nil)
				inBubble(t, func(t *testing.T, s *historyScene) {
					parent := t.TempDir()
					dir := filepath.Join(parent, "data")
					if err := os.Mkdir(dir, 0o700); err != nil {
						t.Fatal(err)
					}
					s.path = filepath.Join(dir, "history.db")
					if neighbors {
						for _, suffix := range []string{"-journal", "-wal", "-shm", ".bak"} {
							if err := os.WriteFile(s.path+suffix, []byte("precious"+suffix), 0o600); err != nil {
								t.Fatal(err)
							}
						}
					}
					tt.prepare(t, s.path)
					before := treeOf(t, parent)

					s.start(1, "a").report(OutcomeFail, "a")
					if got := strings.TrimSpace(request(s.c, http.MethodGet, "/history").Body.String()); got != notAvailable {
						t.Fatalf("GET /history = %s, want %s", got, notAvailable)
					}
					requireHealth(t, s.c, "without a history", map[string]string{"a": down})
					if row := readTargets(t, s.c).row(t, "a"); row.Result != "FAIL" || row.Health != down {
						t.Fatalf("GET /targets = %+v, want one FAIL", row)
					}
					s.report(OutcomeOK, "a")
					requireHealth(t, s.c, "without a history", map[string]string{"a": up})
					if _, body := readHistoryBody(t, s.c); body != notAvailable {
						t.Fatalf("GET /history = %s later, want %s", body, notAvailable)
					}
					time.Sleep(time.Minute)
					stopped := time.Now()
					s.stop()
					if took := time.Since(stopped); took != 0 {
						t.Fatalf("the stop took %s", took)
					}
					if after := treeOf(t, parent); !maps.Equal(before, after) {
						t.Fatalf("the files changed from\n%.400v\nto\n%.400v", before, after)
					}
				})
				requireOneError(t, log, openingFailed)
			})
		}
	}
}

func TestAnEmptyFileBecomesTheHistory(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		if err := os.WriteFile(s.path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		s.start(1, "a").report(OutcomeFail, "a")
		s.at(time.Second).report(OutcomeFail, "a")
		s.restart(2*time.Second, 1, "a")
		s.requireTimeline("after a restart", "a", "0s FAIL", "1s not running", "2s now")
	})
}

func TestACrashLosesTenSecondsAtMost(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.clock.base = time.Now()
		tick := func(outcome Outcome) {
			time.Sleep(time.Second)
			s.at(time.Since(s.clock.base)).report(outcome, "a")
		}
		s.start(1, "a").report(OutcomeOK, "a")
		for range 34 {
			tick(OutcomeOK)
		}
		s.crash()
		s.at(time.Minute).start(1, "a")
		answer := s.read()
		if len(answer.Running) != 1 {
			t.Fatalf("running = %v after the crash, want one entry", answer.Running)
		}
		healthy := time.Duration(*answer.target(t, "a").Days[0].HealthyMS) * time.Millisecond
		if healthy < 23*time.Second || healthy > 34*time.Second {
			t.Fatalf("the crash after 34s left %s, want at least 23s", healthy)
		}
	})
}

func TestAChangeIsInTheFileAtOnce(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a").report(OutcomeOK, "a")
		s.at(5*time.Second).report(OutcomeTimeout, "a")
		s.crash().at(8*time.Second).start(1, "a")
		answer := s.requireTimeline("after a crash", "a", "0s healthy", "5s not running", "8s now")
		outages := answer.target(t, "a").Outages
		if len(outages) != 1 || *outages[0].Result != "TIMEOUT" || !outages[0].From.Equal(historyBase.Add(5*time.Second)) || outages[0].To == nil {
			t.Fatalf("outages = %+v, want one TIMEOUT from 5s on that has ended", outages)
		}
	})
}

func TestALostChangeNeverStretchesTheHealthBefore(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a", "b").report(OutcomeOK, "a", "b")
		s.at(4*time.Second).report(OutcomeOK, "a")
		s.at(5*time.Second).report(OutcomeFail, "b")
		synctest.Wait()
		unlock := lockHistory(t, s.path, "IMMEDIATE")
		s.at(8*time.Second).report(OutcomeOK, "a")
		s.at(9*time.Second).report(OutcomeFail, "a").report(OutcomeOK, "b")
		s.requireTimeline("while it can't be saved", "a", "0s healthy", "9s FAIL goes on", "9s now")
		s.requireTimeline("while it can't be saved", "b", "0s healthy", "5s FAIL", "9s now")
		s.settle = func() {}
		s.crash()
		unlock()
		s.settle = synctest.Wait

		s.at(12*time.Second).start(1, "a", "b")
		s.requireTimeline("after the crash", "a", "0s healthy", "4s no data", "5s not running", "12s now")
		s.at(13*time.Second).report(OutcomeFail, "a").report(OutcomeOK, "b")
		s.at(14 * time.Second)
		s.requireTimeline("with new results", "a", "0s healthy", "4s no data", "5s not running", "12s no data", "13s FAIL goes on", "14s now")
		s.requireTimeline("with new results", "b", "0s healthy", "5s not running", "12s no data", "13s healthy", "14s now")
	})
}

func TestFailedSavesLoseNothingWhenALaterOneWorks(t *testing.T) {
	log := recordLog(t, nil)
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a", "b").report(OutcomeOK, "a", "b")
		synctest.Wait()
		for series := range 2 {
			at := time.Duration(series) * 20 * time.Second
			unlock := lockHistory(t, s.path, "IMMEDIATE")
			for i := 1; i <= 5; i++ {
				s.at(at+time.Duration(2*i)*time.Second).report(OutcomeOK, "a").report([]Outcome{OutcomeOK, OutcomeFail}[i%2], "b")
			}
			time.Sleep(2500 * time.Millisecond)
			if got := log.with("ERROR " + storingFailed); len(got) != series+1 {
				t.Fatalf("%d errors in series %d, want one for each series:\n%s", len(got), series+1, strings.Join(got, "\n"))
			}
			s.requireTimeline("while it can't be saved", "a", "0s healthy", (at+10*time.Second).String()+" now")
			unlock()
			time.Sleep(2 * time.Second)
			synctest.Wait()
			s.at(at+20*time.Second).report(OutcomeOK, "a", "b")
			synctest.Wait()
		}
		s.crash()
		s.at(50*time.Second).start(1, "a", "b")
		s.requireTimeline("after a crash", "a", "0s healthy", "40s not running", "50s now")
		s.requireTimeline("after a crash", "b",
			"0s healthy", "2s FAIL", "4s healthy", "6s FAIL", "8s healthy", "10s FAIL",
			"20s healthy", "22s FAIL", "24s healthy", "26s FAIL", "28s healthy", "30s FAIL", "40s not running", "50s now")
	})
	if got := log.with("ERROR"); len(got) != 2 {
		t.Fatalf("%d errors, want 2:\n%s", len(got), strings.Join(got, "\n"))
	}
}

func TestChangesThatDoNotFitInMemoryAreNoData(t *testing.T) {
	const changes = 10_600
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "busy", "quiet").report(OutcomeOK, "busy", "quiet")
		s.at(time.Second).report(OutcomeFail, "busy")
		synctest.Wait()
		unlock := lockHistory(t, s.path, "IMMEDIATE")
		at := time.Second
		for i := range changes {
			at += 100 * time.Millisecond
			s.at(at).report([]Outcome{OutcomeOK, OutcomeFail}[i%2], "busy")
			if i%50 == 0 {
				s.report(OutcomeOK, "quiet")
			}
			if i%2000 == 1999 {
				time.Sleep(700 * time.Millisecond)
			}
		}
		s.report(OutcomeOK, "quiet")
		time.Sleep(700 * time.Millisecond)
		check := func(when string, now ...string) {
			t.Helper()
			s.requireTimeline(when, "quiet", append([]string{"0s healthy"}, now...)...)
			busy := s.read().target(t, "busy")
			if len(busy.NoData) != 1 || busy.NoData[0].From.Before(historyBase.Add(time.Second)) {
				t.Fatalf("%s: no data = %v, want one entry after the last save", when, busy.NoData)
			}
			if lost := busy.NoData[0].To.Sub(busy.NoData[0].From); lost > (changes-10_000+10)*100*time.Millisecond {
				t.Fatalf("%s: %s are lost although 10,000 changes fit", when, lost)
			}
			if len(busy.Outages) != 1000 {
				t.Fatalf("%s: %d outages, want 1000", when, len(busy.Outages))
			}
		}
		check("while it can't be saved", at.String()+" now")
		unlock()
		time.Sleep(3 * time.Second)
		synctest.Wait()
		check("after the save", at.String()+" now")
		s.restart(at+time.Second, 1, "busy", "quiet")
		check("after a restart", at.String()+" not running", (at+time.Second).String()+" now")
	})
}

func everyStack() string {
	buffer := make([]byte, 1<<20)
	return string(buffer[:runtime.Stack(buffer, true)])
}

func TestALockedFileDelaysNeitherProbesNorAnswersNorTheStop(t *testing.T) {
	for _, mode := range []string{"IMMEDIATE", "EXCLUSIVE"} {
		t.Run(mode, func(t *testing.T) {
			log := recordLog(t, nil)
			s := newHistoryScene(t)
			s.start(1, "a").report(OutcomeOK, "a")
			s.at(5*time.Second).report(OutcomeOK, "a")
			s.stop()
			s.at(10*time.Second).start(1, "a").report(OutcomeOK, "a")
			unlock := lockHistory(t, s.path, mode)

			began := time.Now()
			for i := range 20 {
				s.at(time.Duration(11+i)*time.Second).report([]Outcome{OutcomeFail, OutcomeOK}[i%2], "a")
				requireHealth(t, s.c, "while the file is locked", map[string]string{"a": []string{down, up}[i%2]})
				answer := s.read()
				if got := len(answer.target(t, "a").Outages); got != i/2+1 {
					t.Fatalf("%d outages after result %d, want %d", got, i, i/2+1)
				}
			}
			if took := time.Since(began); took > time.Second {
				t.Errorf("20 results and answers took %s while the file was locked", took)
			}
			began = time.Now()
			s.stop()
			if took := time.Since(began); took > outputTimeout {
				t.Errorf("the stop took %s, want %s at most", took, outputTimeout)
			}
			waitFor(t, "nothing of the history runs on after the stop", func() bool { return !strings.Contains(everyStack(), "checker.(*history)") })
			requireOneError(t, log, storingFailed)
			unlock()

			s.at(time.Hour).start(1, "a")
			answer := s.read()
			if got := stateAt(t, answer, "a", historyBase.Add(4*time.Second)); got != up {
				t.Errorf("the time before the lock is %s, want healthy", got)
			}
			if got := stateAt(t, answer, "a", historyBase.Add(8*time.Second)); got != "not running" {
				t.Errorf("the time between the runs is %s, want not running", got)
			}
		})
	}
}

func TestALockDuringTheStart(t *testing.T) {
	prepare := func(t *testing.T) *historyScene {
		s := newHistoryScene(t)
		s.start(1, "a").report(OutcomeOK, "a")
		s.at(5*time.Second).report(OutcomeOK, "a")
		s.stop()
		return s.at(10 * time.Second)
	}
	t.Run("others may read", func(t *testing.T) {
		log := recordLog(t, nil)
		s := prepare(t)
		unlock := lockHistory(t, s.path, "IMMEDIATE")
		s.start(1, "a").report(OutcomeFail, "a")
		s.requireTimeline("while the file is locked", "a", "0s healthy", "5s not running", "10s now")
		s.at(12 * time.Second)
		s.requireTimeline("while the file is locked", "a", "0s healthy", "5s not running", "10s FAIL goes on", "12s now")
		waitFor(t, "an error in the log", func() bool { return len(log.with("ERROR")) > 0 })
		unlock()
		s.report(OutcomeFail, "a")
		s.restart(13*time.Second, 1, "a")
		s.requireTimeline("after the lock", "a", "0s healthy", "5s not running", "10s FAIL", "12s not running", "13s now")
		requireOneError(t, log, storingFailed)
	})
	t.Run("nobody may read", func(t *testing.T) {
		log := recordLog(t, nil)
		s := prepare(t)
		unlock := lockHistory(t, s.path, "EXCLUSIVE")
		s.settle = func() {}
		s.start(1, "a")
		began := time.Now()
		s.report(OutcomeFail, "a")
		requireHealth(t, s.c, "while the start waits", map[string]string{"a": down})
		if took := time.Since(began); took > 400*time.Millisecond {
			t.Errorf("a result took %s while the file was locked", took)
		}
		if _, body := readHistoryBody(t, s.c); !strings.HasSuffix(body, `,"available":false}`) {
			t.Fatalf("GET /history = %s, want one that isn't available", body)
		}
		s.stop()
		unlock()
		requireOneError(t, log, openingFailed)
		s.settle = func() { readHistoryBody(t, s.c) }
		s.start(1, "a")
		s.requireTimeline("after the lock", "a", "0s healthy", "5s not running", "10s now")
	})
}

const tooManyChanges = 10_100

func (s *historyScene) sleepAndChangeTooOften(name string) time.Duration {
	at := 21 * time.Second
	for i := range tooManyChanges {
		s.at(at).report([]Outcome{OutcomeOK, OutcomeFail}[i%2], name)
		at += 100 * time.Millisecond
	}
	return at
}

func TestAHistoryThatDidNotFitInMemoryCanBeOpenedAgain(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a").report(OutcomeOK, "a")
		synctest.Wait()
		unlock := lockHistory(t, s.path, "IMMEDIATE")
		s.at(time.Second).report(OutcomeFail, "a")
		time.Sleep(time.Millisecond)
		at := s.sleepAndChangeTooOften("a")
		unlock()
		time.Sleep(3 * time.Second)
		synctest.Wait()
		s.read()
		s.restart(at, 1, "a")
		s.read()
	})
}

func TestRunningTimeThatDidNotFitInMemoryIsNoData(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "busy", "quiet").report(OutcomeOK, "busy", "quiet")
		synctest.Wait()
		unlock := lockHistory(t, s.path, "IMMEDIATE")
		s.at(time.Second).report(OutcomeFail, "busy")
		s.sleepAndChangeTooOften("busy")
		time.Sleep(700 * time.Millisecond)
		answer := s.read()
		unlock()
		for _, name := range []string{"busy", "quiet"} {
			if got := stateAt(t, answer, name, historyBase.Add(500*time.Millisecond)); got != unknown {
				t.Errorf("%q: half a second after the start is %q, want no data: the checker was running", name, got)
			}
		}
	})
}

func TestSleepingAgainAndAgainWhileNothingCanBeSavedKeepsTheRunningTime(t *testing.T) {
	const (
		sleeps = maxUnsavedRuns + 200
		cycle  = 20 * time.Second
	)
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a").report(OutcomeOK, "a")
		synctest.Wait()
		unlock := lockHistory(t, s.path, "IMMEDIATE")
		for i := range sleeps {
			at := time.Duration(i) * cycle
			s.at(at).report(OutcomeOK, "a")
			s.at(at+time.Second).report(OutcomeFail, "a")
			s.at(at+2*time.Second).report(OutcomeOK, "a")
		}
		s.at(sleeps * cycle)
		s.read()
		time.Sleep(700 * time.Millisecond)

		s.c.history.mu.Lock()
		runs := 0
		for _, unsaved := range slices.Concat(s.c.history.writing, s.c.history.pending) {
			if unsaved.target == runningChecker {
				runs++
			}
		}
		s.c.history.mu.Unlock()
		if runs != maxUnsavedRuns {
			t.Fatalf("%d running times in memory after %d sleeps and a failed save, want %d", runs, sleeps, maxUnsavedRuns)
		}

		for _, when := range []string{"before the save", "after the save", "after a restart"} {
			answer := s.read()
			if got, want := dayTotals(answer.target(t, "a")), fmt.Sprintf("2026-05-20 %s %s", sleeps*time.Second, sleeps*time.Second); got != want {
				t.Errorf("%s: days are %s, want %s", when, got, want)
			}
			if got := stateAt(t, answer, "a", historyBase.Add(cycle/2)); got != unknown {
				t.Errorf("%s: the oldest sleep is %q, want no data", when, got)
			}
			if got := stateAt(t, answer, "a", historyBase.Add(sleeps*cycle-cycle/2)); got != "not running" {
				t.Errorf("%s: the newest sleep is %q, want not running", when, got)
			}
			if when == "before the save" {
				unlock()
				time.Sleep(3 * time.Second)
				synctest.Wait()
			} else {
				s.restart(sleeps*cycle, 1, "a")
			}
		}
	})
}

func TestALeftoverOfAMissingOrEmptyFileStays(t *testing.T) {
	for name, leftover := range map[string]struct {
		suffix string
		empty  bool
	}{
		"missing file with a journal":         {suffix: "-journal"},
		"missing file with a write-ahead log": {suffix: "-wal"},
		"empty file with a write-ahead log":   {suffix: "-wal", empty: true},
	} {
		suffix := leftover.suffix
		t.Run(name, func(t *testing.T) {
			log := recordLog(t, nil)
			inBubble(t, func(t *testing.T, s *historyScene) {
				if err := os.WriteFile(s.path+suffix, []byte("the only copy of something"), 0o600); err != nil {
					t.Fatal(err)
				}
				if leftover.empty {
					if err := os.WriteFile(s.path, nil, 0o600); err != nil {
						t.Fatal(err)
					}
				}
				before := treeOf(t, filepath.Dir(s.path))
				s.start(1, "a").report(OutcomeOK, "a")
				if _, body := readHistoryBody(t, s.c); body != notAvailable {
					t.Errorf("GET /history = %s, want %s", body, notAvailable)
				}
				s.stop()
				if after := treeOf(t, filepath.Dir(s.path)); !maps.Equal(before, after) {
					t.Errorf("the directory has\n%v\nwant\n%v", after, before)
				}
			})
			requireOneError(t, log, openingFailed)
			if len(log.with("history.db"+suffix)) != 1 {
				t.Errorf("no log line names the leftover file history.db%s", suffix)
			}
		})
	}
}
