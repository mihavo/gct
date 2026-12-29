package tailer

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestAPageContinuesAfterItsLastLine(t *testing.T) {
	for _, tt := range []struct{ written, after, missing int }{
		{1, 1, 0},
		{5, 5, 0},
		{5, 4, 0},
		{5, 1, 0},
		{2000, 2000, 0},
		{2000, 1, 0},
		{2001, 1, 0},
		{2002, 1, 1},
		{2002, 2, 0},
		{5000, 5000, 0},
		{5000, 4999, 0},
		{5000, 3001, 0},
		{5000, 3000, 0},
		{5000, 2999, 1},
		{5000, 2998, 2},
		{5000, 1, 2999},
	} {
		t.Run(fmt.Sprintf("%d of %d", tt.after, tt.written), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := startRig(t, "gate")
				r.writeAndWait("gate", numberedLines(1, tt.written))
				p := r.connectAfter(tt.after)
				p.readAll()
				synctest.Wait()

				var want []gap
				if tt.missing > 0 {
					want = []gap{{tt.after + 1, tt.missing}}
				}
				for last := tt.written; last <= tt.written+2; last++ {
					if last > tt.written {
						r.writeAndWait("gate", numberedLines(last, last))
					}
					if gaps := p.requireEveryLineOrGap(tt.after+1, last); !slices.Equal(gaps, want) {
						t.Fatalf("gaps %v, want %v", gaps, want)
					}
				}
			})
		})
	}
}

func TestAnIDIsReadHoweverTheAddressEncodesIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate")
		r.writeAndWait("gate", numberedLines(1, 5))
		for _, query := range []string{
			"after=0198f3c2-3",
			"x=1&after=0198f3c2-3&y=2",
			"after=%30198f3c2%2D%33",
			"%61fter=0198f3c2%2d3",
		} {
			t.Logf("query %s", query)
			p := r.connectTo("/lines?" + query)
			p.readAll()
			synctest.Wait()
			p.requireNoGap(4, 5)
			p.conn.Close()
		}
	})
}

func TestAnIDThatDoesNotFitGetsEverything(t *testing.T) {
	for _, tt := range []struct{ written, first int }{{0, 1}, {5, 1}, {5000, 3001}} {
		t.Run(fmt.Sprint(tt.written), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := startRig(t, "gate")
				r.writeAndWait("gate", numberedLines(1, tt.written))
				for _, query := range []string{
					"",
					"after",
					"after=",
					"After=0198f3c2-3",
					"after=0198f3c3-3",
					"after=0198F3C2-3",
					"after=0198f3c-3",
					"after=0198f3c2",
					"after=0198f3c23",
					"after=3",
					"after=-",
					"after=-3",
					"after=0198f3c2-",
					"after=0198f3c2--3",
					"after=0198f3c2-3-",
					"after=0198f3c2-3-3",
					"after=0198f3c2-0198f3c2-3",
					"after=0198f3c2-03",
					"after=0198f3c2-00000000000000000000003",
					"after=0198f3c2-+3",
					"after=0198f3c2-%2B3",
					"after=%200198f3c2-3",
					"after=0198f3c2-3+",
					"after=0198f3c2-3%0A",
					"after=0198f3c2-3%00",
					"after=0198f3c2%00-3",
					"after=0198f3c2-3.0",
					"after=0198f3c2-3e0",
					"after=0198f3c2-0x3",
					"after=0198f3c2-0_3",
					"after=0198f3c2-%EF%BC%93",
					"after=0198f3c2%E2%80%913",
					"after=0198f3c2-%FF",
					"after=0198f3c2-%zz",
					"after=0198f3c2-3;x=1",
					"after=%220198f3c2-3%22",
					fmt.Sprintf("after=0198f3c2-%d", tt.written+1),
					fmt.Sprintf("after=0198f3c2-%d", tt.written+maxLines),
					"after=0198f3c2-9223372036854775808",
					"after=0198f3c2-18446744073709551615",
					"after=0198f3c2-18446744073709551616",
					"after=0198f3c2-18446744073709551619",
					"after=0198f3c2-" + strings.Repeat("9", 5000),
				} {
					t.Logf("query %.60s", query)
					p := r.connectTo("/lines?" + query)
					p.readAll()
					synctest.Wait()
					p.requireNoGap(tt.first, tt.written)
					p.conn.Close()
				}
			})
		})
	}
}

func TestLinesThatArriveBeforeTheFirstReadAreSentOrCounted(t *testing.T) {
	for _, tt := range []struct {
		name           string
		before, during int
		target         string
		first          int
		gaps           []gap
	}{
		{"after the newest line", 10, 5, "/lines?after=0198f3c2-10", 11, nil},
		{"the next line is still there", 2000, 2, "/lines?after=0198f3c2-2", 3, nil},
		{"the next line is just gone", 2000, 2, "/lines?after=0198f3c2-1", 2, []gap{{2, 1}}},
		{"after the newest line, far behind", 10, 3000, "/lines?after=0198f3c2-10", 11, []gap{{11, 1000}}},
		{"already behind", 3000, 500, "/lines?after=0198f3c2-900", 901, []gap{{901, 600}}},
		{"an id that was too high", 10, 5, "/lines?after=0198f3c2-11", 1, nil},
		{"a first connection", 10, 3000, "/lines", 1011, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := startRig(t, "gate")
				r.writeAndWait("gate", numberedLines(1, tt.before))
				conn := r.ask(tt.target)
				synctest.Wait()
				last := tt.before + tt.during
				r.writeAndWait("gate", numberedLines(tt.before+1, last))
				p := r.answer(tt.target, conn)
				p.readAll()
				synctest.Wait()
				if gaps := p.requireEveryLineOrGap(tt.first, last); !slices.Equal(gaps, tt.gaps) {
					t.Errorf("gaps %v, want %v", gaps, tt.gaps)
				}
			})
		})
	}
}

func TestPagesOfDifferentSpeedsGetEveryLineOrItsNumber(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const rounds, batch = 60, 500
		r := startRig(t, "gate")
		var pages []*client
		for _, pace := range []time.Duration{0, 0, 400 * time.Microsecond, 3 * time.Millisecond, 15 * time.Millisecond, 40 * time.Millisecond} {
			p := r.connect()
			p.pace = pace
			p.readAll()
			pages = append(pages, p)
		}
		paused := r.connect()

		for round := range rounds {
			last := (round + 1) * batch
			r.writeAndWait("gate", numberedLines(round*batch+1, last))
			if got := strings.Count(r.out.String(), "\n"); got != last {
				t.Fatalf("the output has %d lines, want %d", got, last)
			}
			for _, fast := range pages[:2] {
				if got := len(fast.named("line")); got != last {
					t.Fatalf("a fast page has %d lines, want %d", got, last)
				}
			}
		}
		paused.readAll()
		time.Sleep(3 * time.Minute)
		synctest.Wait()

		const total = rounds * batch
		if want := strings.ReplaceAll(numberedLines(1, total), "line", "[gate] line"); r.out.String() != want {
			t.Error("the output doesn't have every line in order")
		}
		for i, p := range append(pages, paused) {
			gaps := p.requireEveryLineOrGap(1, total)
			t.Logf("page %d with a pace of %s has %d gaps", i, p.pace, len(gaps))
			switch {
			case p == paused && len(gaps) != 1:
				t.Errorf("a page that paused has the gaps %v, want one", gaps)
			case i < 2 && len(gaps) != 0:
				t.Errorf("a fast page has the gaps %v", gaps)
			case p.pace >= 3*time.Millisecond && len(gaps) < 3:
				t.Errorf("a page with a pace of %s fell behind %d times, too seldom for this test", p.pace, len(gaps))
			}
			if !p.isOpen() {
				t.Errorf("page %d was disconnected", i)
			}
			if p.pace > 15*time.Millisecond || p == paused {
				continue
			}
			before := p.named("hello")[0].at
			if len(p.named("alive")) == 0 {
				t.Errorf("page %d had no sign of life", i)
			}
			for _, e := range p.named("alive") {
				if wait := e.at.Sub(before); wait > 5*time.Second {
					t.Errorf("page %d had no sign of life for %s", i, wait)
				}
				before = e.at
			}
		}
	})
}

type returningPage struct {
	r       *rig
	last    int
	journal []event
}

func (p *returningPage) visit(events int, cutInside bool) {
	p.r.t.Helper()
	target := "/lines"
	if p.last > 0 {
		target = fmt.Sprintf("/lines?after=%s-%d", testRun, p.last)
	}
	c := p.r.connectTo(target)
	if e := c.mustNext(); e.name != "hello" {
		p.r.t.Fatalf("first event is %.200q, want hello", e.raw)
	}
	var got []event
	for range events {
		got = append(got, c.mustNext())
	}
	if cutInside {
		if _, err := c.body.ReadString('\n'); err != nil {
			p.r.t.Fatal(err)
		}
	}
	c.conn.Close()
	if n := len(got); n > 0 && got[n-1].name == "missing" {
		got = got[:n-1]
	}
	for _, e := range got {
		if e.name == "line" {
			p.last = e.number(p.r.t)
		}
	}
	p.journal = append(p.journal, got...)
}

func TestAPageThatKeepsReconnectingLosesAndRepeatsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate")
		r.writeAndWait("gate", numberedLines(1, 3))
		p := &returningPage{r: r}
		p.visit(3, false)
		written := 3
		for _, step := range []struct {
			more, events int
			cutInside    bool
		}{
			{0, 0, false},
			{1, 1, false},
			{7, 3, true},
			{0, 0, true},
			{0, 4, false},
			{1999, 1999, false},
			{2000, 2000, false},
			{2001, 1, false},
			{0, 2, false},
			{0, 1999, false},
			{4500, 1, true},
			{100, 51, true},
			{0, 1950, false},
		} {
			if step.more > 0 {
				r.writeAndWait("gate", numberedLines(written+1, written+step.more))
				written += step.more
			}
			p.visit(step.events, step.cutInside)
			if n := openHandlers(); n != 0 {
				t.Fatalf("%d streams are open after the page left", n)
			}
		}
		want := []gap{{4011, 1}, {6012, 2600}}
		if gaps := requireEveryLineOrGap(t, p.journal, 1, written); !slices.Equal(gaps, want) {
			t.Errorf("gaps %v, want %v", gaps, want)
		}
	})
}

func TestAPageThatReconnectsWhileLinesArriveLosesAndRepeatsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const batches, batch = 300, 150
		r := startRig(t, "gate")
		r.writeAndWait("gate", numberedLines(1, batch))
		writing := make(chan struct{})
		go func() {
			defer close(writing)
			for i := 1; i < batches; i++ {
				r.write("gate", numberedLines(i*batch+1, (i+1)*batch))
				time.Sleep(50 * time.Millisecond)
			}
		}()
		p := &returningPage{r: r}
		for visit := range 60 {
			p.visit(1+visit*37%400, visit%3 == 0)
			time.Sleep(time.Duration(visit%7) * 90 * time.Millisecond)
		}
		<-writing
		time.Sleep(time.Second)
		synctest.Wait()
		c := r.connectAfter(p.last)
		c.readAll()
		synctest.Wait()
		c.mu.Lock()
		p.journal = append(p.journal, c.events[1:]...)
		c.mu.Unlock()
		gaps := requireEveryLineOrGap(t, p.journal, 1, batches*batch)
		t.Logf("%d gaps", len(gaps))
		if len(gaps) < 3 {
			t.Errorf("the page fell behind %d times, too seldom for this test", len(gaps))
		}
	})
}

func TestMissingLinesAreReportedWhileTheOutputIsBlocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "gate")
		out := newGatedWriter()
		r.tailer.Out = out
		for i := range 3000 {
			r.tailer.memory.add(line{source: "gate", text: fmt.Sprintf("line %d", i+1)})
		}
		r.start()
		t.Cleanup(out.open)
		r.write("gate", numberedLines(3001, 3001))
		out.waitUntilBlocked(t)

		p := r.connectAfter(1)
		p.readAll()
		time.Sleep(time.Minute + time.Second)
		synctest.Wait()
		want := []gap{{2, 999}}
		if gaps := p.requireEveryLineOrGap(2, 3000); !slices.Equal(gaps, want) {
			t.Errorf("gaps %v, want %v", gaps, want)
		}
		if n := len(p.named("alive")); n != 30 {
			t.Errorf("%d signs of life in a minute, want 30", n)
		}

		out.open()
		synctest.Wait()
		if gaps := p.requireEveryLineOrGap(2, 3001); !slices.Equal(gaps, want) {
			t.Errorf("gaps %v after the output takes data again, want %v", gaps, want)
		}
	})
}
