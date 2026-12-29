package tailer

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestAPageStartsWithTheNewestLines(t *testing.T) {
	for _, tt := range []struct{ written, first int }{
		{0, 1}, {1, 1}, {1999, 1}, {2000, 1}, {2001, 2}, {4000, 2001}, {4500, 2501},
	} {
		t.Run(fmt.Sprint(tt.written), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := startRig(t, "gate")
				r.writeAndWait("gate", numberedLines(1, tt.written))
				p := r.connect()
				p.readAll()
				synctest.Wait()
				p.requireNumbers(tt.first, tt.written)
				for next := tt.written + 1; next <= tt.written+3; next++ {
					r.writeAndWait("gate", numberedLines(next, next))
					p.requireNumbers(tt.first, next)
				}
				for _, e := range p.named("line") {
					if got, want := e.line(t).Text, fmt.Sprintf("line %d", e.number(t)); got != want {
						t.Fatalf("line %d has text %q, want %q", e.number(t), got, want)
					}
				}
			})
		})
	}
}

func TestPagesThatConnectWhileLinesArriveMissNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const batches, batch = 60, 15
		r := startRig(t, "gate", "checker")
		var writing sync.WaitGroup
		for _, source := range []string{"gate", "checker"} {
			writing.Go(func() {
				for i := range batches {
					r.write(source, numberedLines(i*batch+1, (i+1)*batch))
					time.Sleep(200 * time.Millisecond)
				}
			})
		}
		t.Cleanup(writing.Wait)
		var pages []*client
		for range 30 {
			time.Sleep(400 * time.Millisecond)
			p := r.connect()
			p.readAll()
			pages = append(pages, p)
		}
		writing.Wait()
		time.Sleep(time.Second)
		synctest.Wait()
		printed := strings.SplitAfter(strings.TrimSuffix(r.out.String(), "\n"), "\n")
		for i := range printed {
			printed[i] = strings.TrimSuffix(printed[i], "\n")
		}
		for _, p := range pages {
			p.requireNumbers(1, 2*batches*batch)
			for i, e := range p.named("line") {
				l := e.line(t)
				if got := "[" + l.Source + "] " + l.Text; got != printed[i] {
					t.Fatalf("line %d on a page is %q, but %q in the output", i+1, got, printed[i])
				}
			}
		}
	})
}

func TestReadersOfTheMemoryNeverMissALineSilently(t *testing.T) {
	const total = 20000
	m := newMemory()
	var readers sync.WaitGroup
	for range 4 {
		readers.Go(func() {
			last := uint64(0)
			for last < total {
				l, number, changed := m.next(last)
				if changed != nil {
					select {
					case <-changed:
					case <-time.After(10 * time.Second):
						t.Errorf("no sign of a new line after %d", last)
						return
					}
					continue
				}
				if number <= last || l.text != fmt.Sprint(number) {
					t.Errorf("after %d came number %d with text %q", last, number, l.text)
					return
				}
				last = number
			}
		})
	}
	for i := 1; i <= total; i++ {
		m.add(line{text: fmt.Sprint(i)})
	}
	readers.Wait()
}

func TestAPageThatSawAnEmptyMemoryNeverSkipsSilently(t *testing.T) {
	for _, tt := range []struct {
		written, last int
		open          bool
	}{{2000, 2000, true}, {2001, 0, false}, {5000, 0, false}} {
		t.Run(fmt.Sprint(tt.written), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := startRig(t, "gate")
				p := r.connect()
				p.mustNext()
				time.Sleep(defaultAliveInterval + time.Second)
				r.writeAndWait("gate", numberedLines(1, tt.written))
				p.readAll()
				synctest.Wait()
				p.requireNumbers(1, tt.last)
				if p.isOpen() != tt.open {
					t.Errorf("the page is open: %v, want %v", p.isOpen(), tt.open)
				}
				if n := openHandlers(); (n == 1) != tt.open {
					t.Errorf("%d streams are open", n)
				}
			})
		})
	}
}

func TestAPageThatFallsBehindTheMemoryNeverSkipsSilently(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate")
		r.writeAndWait("gate", numberedLines(1, 10))
		p := r.connect()
		for range 11 {
			p.mustNext()
		}
		r.writeAndWait("gate", numberedLines(11, 1000))
		r.writeAndWait("gate", numberedLines(1001, 4000))
		p.readAll()
		synctest.Wait()
		if p.isOpen() {
			t.Error("the page is still open after it missed lines")
		}
		lines := p.named("line")
		if len(lines) == 0 {
			t.Fatal("the page got none of the lines sent before it fell behind")
		}
		p.requireNumbers(11, 10+len(lines))
		if len(lines) > 990 {
			t.Errorf("the page got %d lines, more than were still there", len(lines))
		}
	})
}

func TestAQuietPageStaysOpenWithASignOfLifeEveryTwoSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate")
		begin := time.Now()
		p := r.connect()
		p.readAll()
		time.Sleep(10*time.Minute + time.Second)
		synctest.Wait()
		alive := p.named("alive")
		if len(alive) != 300 {
			t.Fatalf("%d signs of life in 10 minutes, want 300", len(alive))
		}
		for i, e := range alive {
			sent := begin.Add(time.Duration(i+1) * 2 * time.Second)
			want := fmt.Sprintf(`{"now":%q}`, sent.Add(123456789).UTC().Format(time.RFC3339Nano))
			if e.data != want || !e.at.Equal(sent) || e.id != "" {
				t.Fatalf("sign of life %d is %q at %s, want %s at %s", i+1, e.raw, e.at, want, sent)
			}
		}
		if !p.isOpen() {
			t.Error("a quiet page was disconnected")
		}
	})
}

func TestTheSignOfLifeAlsoComesWhileLinesArrive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate")
		p := r.connect()
		p.readAll()
		for i := range 200 {
			r.write("gate", numberedLines(i+1, i+1))
			time.Sleep(100 * time.Millisecond)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		p.requireNumbers(1, 200)
		if got := len(p.named("alive")); got != 10 {
			t.Errorf("%d signs of life in 21 seconds, want 10", got)
		}
	})
}

func TestTheSignOfLifeAlsoComesDuringALongBacklog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate")
		r.writeAndWait("gate", strings.Repeat(strings.Repeat("x", 1000)+"\n", 600))
		p := r.connect()
		begin, last := time.Now(), time.Now()
		for lines := 0; lines < 600; {
			time.Sleep(50 * time.Millisecond)
			e := p.mustNext()
			switch e.name {
			case "line":
				lines++
			case "alive":
				last = e.at
			}
			if gap := e.at.Sub(last); gap > 5*time.Second {
				t.Fatalf("no sign of life for %s, %s after the start", gap, e.at.Sub(begin))
			}
		}
	})
}

func TestAPageThatTakesNothingIsDroppedAndHoldsUpNobody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate")
		stuck, paused, healthy := r.connect(), r.connect(), r.connect()
		healthy.readAll()
		r.writeAndWait("gate", numberedLines(1, 1500))

		if got := r.out.String(); strings.Count(got, "\n") != 1500 {
			t.Errorf("the output has %d lines, want 1500", strings.Count(got, "\n"))
		}
		healthy.requireNumbers(1, 1500)

		time.Sleep(defaultStallLimit - 5*time.Second)
		if n := openHandlers(); n != 3 {
			t.Fatalf("%d streams are open before the limit, want 3", n)
		}
		paused.readAll()
		synctest.Wait()
		paused.requireNumbers(1, 1500)

		time.Sleep(10 * time.Second)
		if n := openHandlers(); n != 2 {
			t.Errorf("%d streams are open after the limit, want 2", n)
		}
		if n, err := stuck.conn.Read(make([]byte, 1)); n != 0 || err != io.EOF {
			t.Errorf("reading from the dropped connection = %d, %v, want EOF", n, err)
		}
		r.writeAndWait("gate", numberedLines(1501, 1501))
		healthy.requireNumbers(1, 1501)
		paused.requireNumbers(1, 1501)
	})
}

func TestASlowPageThatStillReadsIsNotDropped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate")
		p := r.connect()
		p.mustNext()
		text := strings.Repeat("0123456789abcdef", maxTextBytes/16)
		begin := time.Now()
		r.write("gate", text+"\n"+text+"\nlast\n")

		var got strings.Builder
		part := make([]byte, 100)
		for !strings.Contains(got.String(), `"last"`) {
			n, err := io.ReadFull(p.body, part)
			got.Write(part[:n])
			if err != nil {
				t.Fatalf("the page was dropped after %s: %v", time.Since(begin), err)
			}
			time.Sleep(time.Second)
		}
		if took := time.Since(begin); took < 4*defaultStallLimit {
			t.Fatalf("the page took %s, too fast for this test", took)
		}
		if n := strings.Count(got.String(), `"text":"`+text+`"}`); n != 2 {
			t.Errorf("%d of 2 long lines came whole", n)
		}
	})
}

func TestAConnectionWithoutAWholeRequestIsDropped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate")
		for _, sent := range []string{"", "GET /lines HTTP/1.1\r\nHost:"} {
			conn := r.dial()
			if _, err := io.WriteString(conn, sent); err != nil {
				t.Fatal(err)
			}
			if err := conn.SetReadDeadline(time.Now().Add(time.Minute)); err != nil {
				t.Fatal(err)
			}
			if _, err := io.ReadAll(conn); err != nil {
				t.Errorf("a connection that sent %q is still open after a minute: %v", sent, err)
			}
		}
	})
}

func TestAClosedPageLeavesNothingBehind(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate")
		r.writeAndWait("gate", numberedLines(1, 1000))
		idle, stuck, pipelined, other := r.connect(), r.connect(), r.connect(), r.connect()
		idle.readAll()
		pipelined.readAll()
		other.readAll()
		if _, err := io.WriteString(pipelined.conn, "G"); err != nil {
			t.Fatal(err)
		}
		if n := openHandlers(); n != 4 {
			t.Fatalf("%d streams are open, want 4", n)
		}

		idle.conn.Close()
		if n := openHandlers(); n != 3 {
			t.Errorf("%d streams are open after an idle page closed, want 3", n)
		}
		stuck.conn.Close()
		if n := openHandlers(); n != 2 {
			t.Errorf("%d streams are open after a stuck page closed, want 2", n)
		}
		pipelined.conn.Close()
		time.Sleep(defaultAliveInterval)
		if n := openHandlers(); n != 1 {
			t.Errorf("%d streams are open after a page that sent more closed, want 1", n)
		}
		if n := goroutinesIn("(*Tailer).stream"); n != 1 {
			t.Errorf("%d goroutines stream, want 1", n)
		}
		r.writeAndWait("gate", numberedLines(1001, 1001))
		other.requireNumbers(1, 1001)
	})
}
