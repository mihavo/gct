package checker

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"modernc.org/sqlite"
)

var watchedHistories, quickTests sync.Map

type watchedHistory struct {
	conn    atomic.Value
	opening atomic.Pointer[func()]
	commit  atomic.Pointer[func() bool]
}

func init() {
	sqlite.RegisterConnectionHook(func(conn sqlite.ExecQuerierContext, dsn string) error {
		name, isFile := strings.CutPrefix(dsn, "file:")
		path, _, _ := strings.Cut(name, "?")
		if !isFile {
			return nil
		}
		if _, quick := quickTests.Load(testDirectory(path)); quick {
			if _, err := conn.ExecContext(context.Background(), "PRAGMA busy_timeout = 0; PRAGMA synchronous = OFF", nil); err != nil {
				return err
			}
		}
		found, watched := watchedHistories.Load(path)
		if !watched {
			return nil
		}
		history := found.(*watchedHistory)
		if opening := history.opening.Load(); opening != nil {
			(*opening)()
		}
		history.conn.Store(conn)
		conn.(interface {
			RegisterCommitHook(sqlite.CommitHookFn)
		}).RegisterCommitHook(func() int32 {
			if commit := history.commit.Load(); commit != nil && !(*commit)() {
				return 1
			}
			return 0
		})
		return nil
	})
}

func testDirectory(path string) string {
	return filepath.Dir(filepath.Dir(path))
}

func (s *historyScene) withoutDiskWaits() {
	dir := testDirectory(s.path)
	quickTests.Store(dir, nil)
	s.t.Cleanup(func() { quickTests.Delete(dir) })
}

func (s *historyScene) withDiskWaits() {
	quickTests.Delete(testDirectory(s.path))
}

func (s *historyScene) watchConnection() {
	watchedHistories.Store(s.path, &watchedHistory{})
	s.t.Cleanup(func() { watchedHistories.Delete(s.path) })
}

func (s *historyScene) onOpening(opening func()) {
	found, _ := watchedHistories.Load(s.path)
	found.(*watchedHistory).opening.Store(&opening)
}

func (s *historyScene) onCommit(commit func() bool) {
	found, _ := watchedHistories.Load(s.path)
	found.(*watchedHistory).commit.Store(&commit)
}

func (s *historyScene) setOnConnection(pragma string) {
	s.t.Helper()
	synctest.Wait()
	found, _ := watchedHistories.Load(s.path)
	conn, opened := found.(*watchedHistory).conn.Load().(sqlite.ExecQuerierContext)
	if !opened {
		s.t.Fatal("the checker hasn't opened its history through the driver")
	}
	if _, err := conn.ExecContext(context.Background(), pragma, nil); err != nil {
		s.t.Fatalf("%s: %v", pragma, err)
	}
	readHistoryBody(s.t, s.c)
}

const (
	diskIsFull  = "PRAGMA max_page_count = 1"
	diskHasRoom = "PRAGMA max_page_count = 1000000"
)

func TestAFullDiskCostsTheOldestTargetProbesAndNoHealth(t *testing.T) {
	log := recordLog(t, nil)
	inBubble(t, func(t *testing.T, s *historyScene) {
		const (
			second = 10 * time.Minute
			full   = 12 * time.Minute
		)
		p, q := recordProbes(s), recordProbes(newHistoryScene(t))
		q.settle = synctest.Wait
		p.watchConnection()
		both := func(do func(scene *probeScene)) {
			do(p)
			do(q)
		}
		steadily := func(from, to time.Duration, names ...string) {
			both(func(scene *probeScene) {
				scene.result(from, OutcomeOK, names...)
				for at := from + time.Second; at <= to; at += time.Second {
					scene.recordQuickly(at, names...)
				}
			})
			saveAndDelete()
		}
		both(func(scene *probeScene) { scene.begin(0, "b") })
		steadily(0, second-time.Second, "b")
		both(func(scene *probeScene) {
			scene.stop()
			scene.begin(second, "a", "b")
		})
		steadily(second, full, "a", "b")
		s.setOnConnection(diskIsFull)

		firstKept := func(when, name string) time.Duration {
			t.Helper()
			kept, marks := p.everything(name, 0, time.Hour)
			p.requireHonest(when, name, kept, marks)
			if len(kept) == 0 {
				t.Fatalf("%s: nothing of %q is kept", when, name)
			}
			return kept[0].from
		}
		at := full
		for len(log.with("ERROR "+storingFailed)) == 0 {
			if at += 5 * time.Second; at > full+10*time.Minute {
				t.Fatal("the disk was never too full for target probes")
			}
			steadily(at-4*time.Second, at, "a", "b")
		}
		if first := firstKept("with a steady health", "b"); first != 0 {
			t.Fatalf("a steady health on a full disk cost target probes up to %s", first)
		}
		first := time.Duration(0)
		for changes := 1; first == 0; changes++ {
			if changes > 600 {
				t.Fatal("no target probe was deleted, so the disk was never too full for health")
			}
			at += time.Second
			both(func(scene *probeScene) {
				scene.result(at, []Outcome{OutcomeOK, OutcomeTimeout}[changes%2], "a")
			})
			if changes%20 == 0 {
				synctest.Wait()
				first = firstKept("on a full disk", "b")
			}
		}
		if first != freedForHealth*time.Second {
			t.Fatalf("kept of the oldest target begins at %s, want %d target probes deleted", first, freedForHealth)
		}
		if other := firstKept("on a full disk", "a"); other != second {
			t.Fatalf("kept of the other target begins at %s, want %s", other, second)
		}
		requireSameHealth := func(when string) {
			t.Helper()
			for _, path := range []string{"/history", "/health", "/targets"} {
				got, want := request(s.c, http.MethodGet, path).Body.String(), request(q.c, http.MethodGet, path).Body.String()
				if got != want {
					t.Fatalf("%s GET %s is\n%.2000s\nwant\n%.2000s", when, path, got, want)
				}
			}
		}
		requireSameHealth("on a full disk")
		saveAndDelete()
		both(func(scene *probeScene) { scene.crash().start(1, "a", "b") })
		requireSameHealth("after a crash")
		if outages := s.read().target(t, "a").Outages; len(outages) < 10 {
			t.Fatalf("%d outages after a crash, so this test shows nothing", len(outages))
		}
		if after := firstKept("after a crash", "b"); after != first {
			t.Fatalf("after a crash kept begins at %s, want %s", after, first)
		}
	})
}

func TestOnlyAFullDiskCostsStoredTargetProbes(t *testing.T) {
	log := recordLog(t, nil)
	inBubble(t, func(t *testing.T, s *historyScene) {
		p := recordProbes(s)
		p.watchConnection()
		p.begin(0, "a", "b")
		p.result(0, OutcomeOK, "a", "b")
		p.runUntil(4*time.Minute, 2*time.Second, "a", "b")
		saveAndDelete()
		s.setOnConnection("PRAGMA query_only = 1")
		for at := 4*time.Minute + time.Second; at <= 5*time.Minute; at += time.Second {
			p.result(at, []Outcome{OutcomeOK, OutcomeFail}[int(at/time.Second)%2], "a")
			p.result(at, OutcomeOK, "b")
		}
		for range 3 {
			saveAndDelete()
			p.requireAllRecorded("while every write fails")
		}
		if len(log.with("ERROR "+storingFailed)) != 1 {
			t.Fatalf("the log has %v, want one error", log.with("ERROR"))
		}
		s.setOnConnection("PRAGMA query_only = 0")
		saveAndDelete()
		p.requireAllRecorded("after the writes work again")
		s.crash().start(1, "a", "b")
		p.requireAllRecorded("after a crash")
	})
}

func TestTargetProbesAreStoredAgainWhenTheDiskHasRoom(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		p := recordProbes(s)
		p.watchConnection()
		p.begin(0, "a")
		p.result(0, OutcomeOK, "a")
		p.runUntil(10*time.Minute, time.Second, "a")
		saveAndDelete()
		s.setOnConnection(diskIsFull)
		p.runUntil(20*time.Minute, time.Second, "a")
		saveAndDelete()
		s.setOnConnection(diskHasRoom)
		saveAndDelete()
		p.requireAllRecorded("with room again")
		s.crash().start(1, "a")
		p.requireAllRecorded("after a crash")
	})
}

func TestTargetProbesThatAreStoredADayLateAreDeletedToo(t *testing.T) {
	log := recordLog(t, nil)
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.timeout = 30 * time.Minute
		p := recordProbes(s)
		p.watchConnection()
		p.begin(0, "a")
		p.result(0, OutcomeOK, "a")
		full := time.Hour
		for at := 10 * time.Second; at <= full; at += 10 * time.Second {
			p.result(at, []Outcome{OutcomeOK, OutcomeFail}[int(at/(5*time.Minute))%2], "a")
		}
		s.setOnConnection(diskIsFull)
		for len(log.with("ERROR "+storingFailed)) == 0 {
			for range 30 {
				full += 5 * time.Minute
				p.result(full, []Outcome{OutcomeFail, OutcomeOK}[int(full/(5*time.Minute))%2], "a")
				synctest.Wait()
			}
			saveAndDelete()
		}
		for hours := 6 * time.Hour; hours <= 36*time.Hour; hours += 6 * time.Hour {
			p.runUntil(full+hours, 20*time.Minute, "a")
			saveAndDelete()
		}
		if _, held := p.everything("a", full+4*time.Hour, full+8*time.Hour); len(held) != 12 {
			t.Fatalf("%d target probes are still in memory, so this test shows nothing", len(held))
		}
		s.setOnConnection(diskHasRoom)
		saveAndDelete()
		p.requireOldOnesDeleted("with room again")
	})
}

func TestHealthIsStoredOnAFullDiskWhateverIsOldest(t *testing.T) {
	for name, test := range map[string]struct {
		removedTarget bool
		each          bool
	}{
		"changes one by one":                            {each: true},
		"a removed target has the oldest target probes": {removedTarget: true, each: true},
		"many changes wait for the same write":          {},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				const changes = 1200
				p := recordProbes(s)
				p.watchConnection()
				if test.removedTarget {
					p.begin(0, "removed", "a")
					for i := range 10 {
						p.result(time.Duration(i)*time.Second, OutcomeOK, "removed", "a")
					}
					s.stop()
				}
				p.begin(time.Minute, "a")
				p.runUntil(time.Hour, time.Second, "a")
				saveAndDelete()
				s.setOnConnection(diskIsFull)
				for i := range changes {
					p.result(time.Hour+time.Duration(i+1)*time.Second, []Outcome{OutcomeFail, OutcomeOK}[i%2], "a")
					if test.each {
						synctest.Wait()
					}
				}
				for range 3 {
					saveAndDelete()
				}
				_, stored := p.everything("a", 0, time.Hour)
				s.crash().start(1, "a")
				if got := len(s.read().target(t, "a").Outages); got != changes/2 {
					t.Fatalf("%d of %d outages are stored, and %d target probes of the first hour are kept", got, changes/2, len(stored))
				}
				if len(stored) == 0 {
					t.Fatal("every target probe of the first hour was deleted, more than health needed")
				}
				kept, marks := p.everything("a", 0, 2*time.Hour)
				p.requireHonest("after a crash", "a", kept, marks)
			})
		})
	}
}

func TestACrashWhileRoomIsMadeForHealthLeavesKeptHonest(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		p := recordProbes(s)
		p.watchConnection()
		p.begin(0, "a", "b")
		p.result(0, OutcomeOK, "a", "b")
		p.runUntil(time.Hour, 2*time.Second, "a", "b")
		saveAndDelete()
		s.setOnConnection(diskIsFull)
		var allowed atomic.Int64
		s.onCommit(func() bool { return allowed.Add(-1) >= 0 })
		for i := range 1200 {
			p.result(time.Hour+time.Duration(i+1)*time.Second, []Outcome{OutcomeFail, OutcomeOK}[i%2], "a")
		}
		synctest.Wait()
		allowed.Store(3)
		saveAndDelete()
		if allowed.Load() >= 0 {
			t.Fatal("no deletion was cut off, so this test shows nothing")
		}
		s.crash()
		p.begin(2*time.Hour, "a", "b")
		for _, name := range p.names {
			kept, marks := p.everything(name, 0, time.Hour)
			p.requireHonest("after a crash", name, kept, marks)
			if len(marks) == 0 || len(marks) >= 1800 {
				t.Fatalf("%d target probes of %q are left, want a part of them", len(marks), name)
			}
		}
	})
}
