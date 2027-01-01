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
		q := recordProbes(newHistoryScene(t))
		q.settle = synctest.Wait
		q.begin(0, names...)
		q.result(0, OutcomeOK, names...)
		steadily := func(from, to time.Duration) {
			for at := from + 2*time.Second; at <= to; at += 2 * time.Second {
				p.recordQuickly(at, names...)
				q.recordQuickly(at, names...)
			}
			saveAndDelete()
		}
		const full = 20 * time.Minute
		steadily(0, full)
		s.setOnConnection(diskIsFull)

		firstKept := func(when string) (earliest, latest time.Duration) {
			t.Helper()
			earliest = time.Hour
			for _, name := range names {
				kept, marks := p.everything(name, 0, time.Hour)
				p.requireHonest(when, name, kept, marks)
				if len(kept) == 0 {
					t.Fatalf("%s: nothing of %q is kept", when, name)
				}
				earliest, latest = min(earliest, kept[0].from), max(latest, kept[0].from)
			}
			return earliest, latest
		}
		steadily(full, full+2*time.Minute)
		change := func(at time.Duration) {
			t.Helper()
			for _, scene := range []*probeScene{p, q} {
				scene.result(at, []Outcome{OutcomeOK, OutcomeTimeout}[int(at/time.Second)%2], "a")
			}
			synctest.Wait()
		}
		at := full + 2*time.Minute + time.Second
		change(at)
		if _, latest := firstKept("after a change that fits"); latest != 0 {
			t.Fatalf("a steady health and a change that fits cost target probes up to %s", latest)
		}
		if len(log.with("ERROR "+storingFailed)) != 1 {
			t.Fatalf("the log has %v, want one error", log.with("ERROR"))
		}
		latest := time.Duration(0)
		for changes := 1; latest == 0; changes++ {
			if changes > 400 {
				t.Fatal("no target probe was deleted, so the disk was never too full for health")
			}
			at += time.Second
			change(at)
			if changes%20 == 0 {
				_, got := readHistoryBody(t, s.c)
				if _, want := readHistoryBody(t, q.c); got != want {
					t.Fatalf("on a full disk the history is\n%.2000s\nwant\n%.2000s", got, want)
				}
				var earliest time.Duration
				if earliest, latest = firstKept("on a full disk"); latest-earliest > freedForHealth*2*time.Second {
					t.Fatalf("kept begins at %s and %s, so not the oldest were deleted first", earliest, latest)
				}
			}
		}
		s.crash()
		s.start(1, names...)
		got, wanted := s.read().target(t, "a").Outages, q.read().target(t, "a").Outages
		if len(got) != len(wanted) || len(got) < 10 {
			t.Fatalf("%d outages after a crash, want %d", len(got), len(wanted))
		}
		for i := range got {
			if !got[i].From.Equal(wanted[i].From) || *got[i].Result != *wanted[i].Result {
				t.Fatalf("outage %d after a crash is %s, want %s", i, describeSpan(got[i]), describeSpan(wanted[i]))
			}
		}
		if _, after := firstKept("after a crash"); after < latest {
			t.Fatalf("after a crash kept begins at %s, before %s", after, latest)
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
