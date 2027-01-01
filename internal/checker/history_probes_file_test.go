package checker

import (
	"bytes"
	"database/sql"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func versionOneHistory(t *testing.T) (content []byte, answer string) {
	t.Helper()
	content, err := os.ReadFile("testdata/history-version-1")
	if err != nil {
		t.Fatal(err)
	}
	wanted, err := os.ReadFile("testdata/history-version-1.json")
	if err != nil {
		t.Fatal(err)
	}
	return content, strings.TrimSpace(string(wanted))
}

func TestAVersionOneHistoryGoesOnWithTargetProbes(t *testing.T) {
	const start = time.Hour
	for _, how := range []string{"free", "locked at first", "locked until the stop"} {
		t.Run(how, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *historyScene) {
				content, want := versionOneHistory(t)
				if err := os.WriteFile(s.path, content, 0o600); err != nil {
					t.Fatal(err)
				}
				unlock := func() {}
				if how != "free" {
					unlock = lockHistory(t, s.path, "IMMEDIATE")
				}
				p := recordProbes(s)
				p.begin(start, "a", "b")
				p.ran[0].from += time.Millisecond
				if _, got := readHistoryBody(t, s.c); got != want {
					t.Fatalf("the history of the old file is\n%s\nwant\n%s", got, want)
				}
				p.requireExact("before the first target probe", "a", nil, nil)
				p.result(start+time.Second, OutcomeOK, "a", "b")
				p.runUntil(start+time.Minute, time.Second, "a", "b")
				p.requireAllRecorded("before the restart")
				if how == "locked until the stop" {
					time.Sleep(time.Minute)
					s.stop()
					time.Sleep(time.Second)
					unlock()
					if now, err := os.ReadFile(s.path); err != nil || !bytes.Equal(now, content) {
						t.Fatalf("the locked file changed, or can't be read: %v", err)
					}
					s.at(start).start(1, "a", "b")
					if _, got := readHistoryBody(t, s.c); got != want {
						t.Fatalf("after the lock the history is\n%s\nwant\n%s", got, want)
					}
					return
				}
				unlock()
				saveAndDelete()
				s.stop()
				_, before := readHistoryBody(t, s.c)
				s.start(1, "a", "b")
				if _, after := readHistoryBody(t, s.c); after != before || strings.Count(after, `"result":"FAIL"`) != 4 {
					t.Fatalf("after the restart the history is\n%s\nwant\n%s", after, before)
				}
				p.requireAllRecorded("after the restart")
			})
		})
	}
}

func withVersion(t *testing.T, content []byte, version int) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "changed.db")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		t.Fatal(err)
	}
	changed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return changed
}

func TestDamagedFilesOfBothVersionsStayAsTheyAre(t *testing.T) {
	old, _ := versionOneHistory(t)
	recorded := recordedHistory(t)
	files := map[string][]byte{
		"version 2 without its tables": withVersion(t, old, 2),
		"version 3":                    withVersion(t, recorded, 3),
		"version 0":                    withVersion(t, old, 0),
	}
	for version, content := range map[string][]byte{"version 1": old, "version 2": recorded} {
		broken := bytes.Clone(content)
		copy(broken[len(broken)-4096:], bytes.Repeat([]byte{0xff}, 4096))
		files[version+" with a broken page"] = broken
		files[version+" cut off by a page"] = content[:len(content)-4096]
		files[version+" cut off in a page"] = content[:len(content)-100]
		files[version+" cut off after the first page"] = content[:4096]
	}
	for name, content := range files {
		t.Run(name, func(t *testing.T) {
			log := recordLog(t, nil)
			inBubble(t, func(t *testing.T, s *historyScene) {
				if err := os.WriteFile(s.path, content, 0o600); err != nil {
					t.Fatal(err)
				}
				before := treeOf(t, filepath.Dir(s.path))
				s.start(1, "a").report(OutcomeFail, "a")
				if _, body := s.ask("a", 0, time.Hour); body != notAvailable {
					t.Errorf("GET /history/probes = %s, want %s", body, notAvailable)
				}
				if got := request(s.c, http.MethodGet, probesPath("b", 0, time.Hour)).Code; got != http.StatusNotFound {
					t.Errorf("an unknown target gets %d without a history, want 404", got)
				}
				if got := request(s.c, http.MethodGet, probesPath("a", 0, day)).Code; got != http.StatusBadRequest {
					t.Errorf("a wrong period gets %d without a history, want 400", got)
				}
				requireHealth(t, s.c, "without a history", map[string]string{"a": down})
				s.stop()
				if after := treeOf(t, filepath.Dir(s.path)); !maps.Equal(before, after) {
					t.Error("the file changed")
				}
			})
			requireOneError(t, log, openingFailed)
		})
	}
}

func TestResultsDuringAFailingSaveAreKeptOnce(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		p := recordProbes(s)
		p.begin(0, "a", "b", "c")
		p.result(0, OutcomeOK, "a", "b", "c")
		synctest.Wait()
		unlock := lockHistory(t, s.path, "IMMEDIATE")
		at := time.Duration(0)
		for i := range 900 {
			if i%3 == 0 {
				at += 50 * time.Millisecond
			}
			p.recordQuickly(at, "a", "b")
			if i%100 == 0 {
				p.result(at, []Outcome{OutcomeFail, OutcomeOK}[i/100%2], "c")
				time.Sleep(300 * time.Millisecond)
			}
		}
		p.requireAllRecorded("while the file is locked")
		unlock()
		s.stop()
		s.start(1, "a", "b", "c")
		p.requireAllRecorded("after a stop with a backlog")
	})
}

func TestACrashNeverLeavesAHoleInWhatIsKept(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		p := recordProbes(s)
		p.begin(0, "a")
		lost := 0
		for crash := range 6 {
			from := p.ran[len(p.ran)-1].from
			p.result(from, OutcomeOK, "a")
			p.runUntil(from+20*time.Second, 700*time.Millisecond, "a")
			saveAndDelete()
			saved := len(p.marks["a"])
			p.runUntil(from+time.Duration(20+crash)*time.Second, 300*time.Millisecond, "a")
			unsaved := len(p.marks["a"]) - saved
			s.crash()
			p.begin(p.ran[len(p.ran)-1].to+time.Duration(crash*9+1)*time.Second, "a")
			kept, marks := p.everything("a", 0, time.Hour)
			p.requireHonest("after a crash", "a", kept, marks)
			if len(marks) < saved-lost {
				t.Fatalf("%d target probes after the crash, want the %d that were saved", len(marks), saved-lost)
			}
			lost += unsaved
		}
		if lost == 0 {
			t.Fatal("no target probe was lost, so this test shows nothing")
		}
	})
}

func TestTargetProbesThatDoNotFitInMemoryCostNoHealth(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		names := []string{"a", "b"}
		p := recordProbes(s)
		p.begin(0, names...)
		p.result(0, OutcomeOK, names...)
		p.runUntil(time.Minute, time.Second, names...)
		saveAndDelete()
		unlock := lockHistory(t, s.path, "IMMEDIATE")
		for at := time.Minute + 60*time.Millisecond; at <= 27*time.Minute; at += 60 * time.Millisecond {
			p.recordQuickly(at, names...)
		}
		p.result(27*time.Minute+time.Second, OutcomeFail, "b")
		p.result(27*time.Minute+10*time.Second, OutcomeOK, "a")
		p.result(27*time.Minute+10*time.Second, OutcomeFail, "b")
		last := p.ran[0].to
		for _, name := range names {
			kept, marks := p.everything(name, 0, time.Hour)
			p.requireHonest("while the file is locked", name, kept, marks)
			if len(kept) != 2 || kept[0] != (timeSpan{0, time.Minute}) || kept[1].to != last || len(marks) == len(p.marks[name]) {
				t.Fatalf("kept of %q is %v with %d of %d target probes, want a hole after the last save", name, kept, len(marks), len(p.marks[name]))
			}
			if len(marks) < maxUnsavedProbes/2 {
				t.Fatalf("only %d target probes of %q are left", len(marks), name)
			}
		}
		s.requireTimeline("while the file is locked", "a", "0s healthy", "27m10s now")
		s.requireTimeline("while the file is locked", "b", "0s healthy", "27m1s FAIL goes on", "27m10s now")
		requireHealth(t, s.c, "while the file is locked", map[string]string{"a": up, "b": down})
		if row := readTargets(t, s.c).row(t, "b"); row.Result != "FAIL" || *row.FailedInARow != 2 {
			t.Fatalf("GET /targets has %+v", row)
		}
		s.settle = func() {}
		s.crash()
		s.stop()
		time.Sleep(time.Second)
		unlock()
		s.settle = synctest.Wait
		s.at(28*time.Minute).start(1, names...)
		for _, name := range names {
			p.requireExact("after a crash", name, []timeSpan{{0, time.Minute}}, p.marks[name][:61])
		}
	})
}

func TestALockedFileNeitherHangsNorCostsATargetProbe(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		p := recordProbes(s)
		s.withDiskWaits()
		p.begin(0, "a")
		p.result(0, OutcomeOK, "a")
		p.runUntil(time.Minute, time.Second, "a")
		saveAndDelete()
		unlock := lockHistory(t, s.path, "EXCLUSIVE")
		for i := range 2 {
			p.result(time.Minute+time.Duration(i)*time.Second, []Outcome{OutcomeFail, OutcomeOK}[i%2], "a")
			began := time.Now()
			answer, body := s.ask("a", 0, time.Hour)
			if took := time.Since(began); answer.Available || took > historyReadTimeout+historyBusyTimeout {
				t.Fatalf("with a locked file the answer took %s: %s", took, body)
			}
			if strings.Count(body, `"`) != 6 {
				t.Fatalf("more than now and available in %s", body)
			}
		}
		unlock()
		saveAndDelete()
		p.requireAllRecorded("after the lock")
		s.restart(p.ran[0].to, 1, "a")
		p.requireAllRecorded("after a restart")
		s.stop()
		if answer, body := s.ask("a", 0, time.Hour); answer.Available {
			t.Fatalf("after the stop the answer is %s", body)
		}
	})
}

func TestTargetProbesOfTooManySleepsAreNotKept(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		p := recordProbes(s)
		p.begin(0, "a")
		p.result(0, OutcomeOK, "a")
		synctest.Wait()
		unlock := lockHistory(t, s.path, "IMMEDIATE")
		const cycle = 14 * time.Second
		for i := range maxUnsavedRuns + 100 {
			at := time.Duration(i) * cycle
			if i > 0 {
				p.ran = append(p.ran, timeSpan{at, at})
			}
			p.recordQuickly(at, "a")
			p.recordQuickly(at+500*time.Millisecond, "a")
		}
		for _, when := range []string{"while the file is locked", "after the save"} {
			kept, marks := p.everything("a", 0, 5*time.Hour)
			p.requireHonest(when, "a", kept, marks)
			if len(kept) < maxUnsavedRuns-1 || len(kept) > maxUnsavedRuns+1 {
				t.Fatalf("%s: %d times are kept, want about %d", when, len(kept), maxUnsavedRuns)
			}
			if when == "while the file is locked" {
				unlock()
				saveAndDelete()
				s.restart(p.ran[len(p.ran)-1].to, 1, "a")
			}
		}
	})
}

func TestReplacedTargetProbesAreGoneAfterARestart(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a")
		for at := time.Duration(0); at <= time.Minute; at += 2 * time.Second {
			s.at(at).report(OutcomeFail, "a")
		}
		saveAndDelete()
		for _, at := range []time.Duration{40 * time.Second, 50 * time.Second, time.Minute - time.Millisecond} {
			s.at(at).report(OutcomeOK, "a")
		}
		saveAndDelete()
		s.restart(time.Minute-time.Millisecond, 1, "a")
		s.at(70*time.Second).report(OutcomeOK, "a")
		saveAndDelete()
		_, marks := s.everything("a", 50*time.Second, time.Hour)
		requireMarks(t, "after a restart", marks, []probeMark{
			{50 * time.Second, "OK 0"}, {time.Minute - time.Millisecond, "OK 0"}, {70 * time.Second, "OK 0"},
		})
	})
}

func TestReplacedHealthIsGoneAfterARestart(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a", "b")
		for at := time.Duration(0); at < time.Minute; at += 10 * time.Second {
			s.at(at).report(OutcomeOK, "a", "b")
		}
		s.at(time.Minute).report(OutcomeFail, "a")
		saveAndDelete()
		for _, at := range []time.Duration{40 * time.Second, 50 * time.Second, time.Minute - time.Millisecond} {
			s.at(at).report(OutcomeOK, "b")
		}
		saveAndDelete()
		s.restart(time.Minute-time.Millisecond, 1, "a", "b")
		s.at(70*time.Second).report(OutcomeOK, "b")
		saveAndDelete()
		s.restart(71*time.Second, 1, "a", "b")
		if outages := s.read().target(t, "a").Outages; len(outages) != 0 {
			t.Fatalf("a replaced outage is back: %s", describeAll(outages))
		}
	})
}

func TestKeptHasNoLostMomentAfterACrashWhileWaiting(t *testing.T) {
	inBubble(t, func(t *testing.T, s *historyScene) {
		s.start(1, "a").report(OutcomeOK, "a")
		s.at(20*time.Second).report(OutcomeOK, "a")
		saveAndDelete()
		s.at(10*time.Second).report(OutcomeOK, "a")
		s.at(12*time.Second).report(OutcomeOK, "a")
		_, before := s.everything("a", 20*time.Second, time.Hour)
		s.crash().at(15*time.Second).start(1, "a")
		s.at(30 * time.Second)
		kept, after := s.everything("a", 20*time.Second, time.Hour)
		if len(after) != len(before) && len(kept) > 0 && kept[0].from == 20*time.Second {
			t.Fatalf("kept is %v, but only %d of the %d target probes at 20 s are there", kept, len(after), len(before))
		}
	})
}
