package checker

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"modernc.org/sqlite"
)

var watchedHistories sync.Map

func init() {
	sqlite.RegisterConnectionHook(func(conn sqlite.ExecQuerierContext, dsn string) error {
		path, _, _ := strings.Cut(strings.TrimPrefix(dsn, "file:"), "?")
		if _, watched := watchedHistories.Load(path); watched {
			watchedHistories.Store(path, conn)
		}
		return nil
	})
}

func (s *historyScene) watchConnection() {
	watchedHistories.Store(s.path, nil)
	s.t.Cleanup(func() { watchedHistories.Delete(s.path) })
}

func (s *historyScene) setOnConnection(pragma string) {
	s.t.Helper()
	synctest.Wait()
	conn, _ := watchedHistories.Load(s.path)
	if conn == nil {
		s.t.Fatal("the checker hasn't opened its history through the driver")
	}
	if _, err := conn.(sqlite.ExecQuerierContext).ExecContext(context.Background(), pragma, nil); err != nil {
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
		names := []string{"a", "b"}
		p := recordProbes(s)
		p.watchConnection()
		p.begin(0, names...)
		p.result(0, OutcomeOK, names...)
		p.runUntil(25*time.Minute, 3*time.Second, names...)
		saveAndDelete()
		s.setOnConnection(diskIsFull)

		p.runUntil(28*time.Minute, 3*time.Second, names...)
		for range 4 {
			saveAndDelete()
		}
		firstLost := 25 * time.Minute
		for _, name := range names {
			kept, marks := p.everything(name, 0, time.Hour)
			p.requireHonest("with a full disk and a steady health", name, kept, marks)
			if len(kept) == 0 || kept[0].from != 0 || kept[0].to < firstLost {
				t.Fatalf("a steady health on a full disk cost stored target probes of %q: kept %v", name, kept)
			}
		}
		if len(log.with("ERROR "+storingFailed)) != 1 {
			t.Fatalf("the log has %v, want one error", log.with("ERROR"))
		}

		reference := newHistoryScene(t)
		reference.settle = synctest.Wait
		reference.start(1, names...)
		for _, mark := range p.marks["a"] {
			reference.at(mark.at).report(OutcomeOK, names...)
		}
		changes := 0
		oldest := time.Duration(0)
		for at := 28*time.Minute + time.Second; at < 36*time.Minute; at += time.Second {
			outcome := []Outcome{OutcomeOK, OutcomeTimeout}[int(at/time.Second)%2]
			p.result(at, outcome, "a")
			reference.at(at).report(outcome, "a")
			changes++
			if changes%240 != 0 {
				continue
			}
			synctest.Wait()
			_, got := readHistoryBody(t, s.c)
			if _, want := readHistoryBody(t, reference.c); got != want {
				t.Fatalf("on a full disk the history is\n%.2000s\nwant\n%.2000s", got, want)
			}
			later := time.Hour
			for _, name := range names {
				kept, marks := p.everything(name, 0, time.Hour)
				p.requireHonest("on a full disk", name, kept, marks)
				if len(kept) == 0 {
					t.Fatalf("nothing of %q is kept after %d changes", name, changes)
				}
				later = min(later, kept[0].from)
			}
			if later < oldest {
				t.Fatalf("kept begins at %s, and before it began at %s", later, oldest)
			}
			oldest = later
		}
		if oldest == 0 {
			t.Fatal("no target probe was deleted, so the disk was never too full for health")
		}
		keptA, _ := p.everything("a", 0, time.Hour)
		keptB, _ := p.everything("b", 0, time.Hour)
		if apart := (keptA[0].from - keptB[0].from).Abs(); apart > freedForHealth*3*time.Second {
			t.Fatalf("kept begins at %s and %s, so not the oldest were deleted first", keptA[0].from, keptB[0].from)
		}

		s.stop()
		reference.stop()
		_, want := readHistoryBody(t, reference.c)
		for _, when := range []string{"after the stop", "after a restart"} {
			if _, got := readHistoryBody(t, s.c); got != want {
				t.Fatalf("%s the history is\n%.2000s\nwant\n%.2000s", when, got, want)
			}
			s.start(1, names...)
			defer s.stop()
		}
		for _, name := range names {
			kept, marks := p.everything(name, 0, time.Hour)
			p.requireHonest("after a restart", name, kept, marks)
			if kept[0].from < oldest {
				t.Fatalf("after a restart kept begins at %s, before %s", kept[0].from, oldest)
			}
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
		p.runUntil(10*time.Minute, 2*time.Second, "a", "b")
		saveAndDelete()
		s.setOnConnection("PRAGMA query_only = 1")
		for at := 10*time.Minute + time.Second; at <= 15*time.Minute; at += time.Second {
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
