package tailer

import (
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/mihavo/gct/internal/config"
)

func TestTheStreamIsExactlyAsDocumented(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate", "quiet", "checker")
		p := r.connect()
		p.readAll()
		time.Sleep(950 * time.Millisecond)
		r.write("gate", "2026/12/29 14:02:07 WARN route is unhealthy route=orders\n")
		time.Sleep(500 * time.Millisecond)
		r.write("checker", strings.Repeat("x", maxTextBytes+1)+"\n")
		time.Sleep(600 * time.Millisecond)
		synctest.Wait()

		want := []string{
			"event: hello\ndata: {\"run\":\"0198f3c2\",\"now\":\"2000-01-01T00:00:00.123456789Z\",\"sources\":[\"gate\",\"quiet\",\"checker\"]}\n\n",
			"id: 0198f3c2-1\nevent: line\ndata: {\"source\":\"gate\",\"read_at\":\"2000-01-01T00:00:01.123Z\",\"text\":\"2026/12/29 14:02:07 WARN route is unhealthy route=orders\"}\n\n",
			"id: 0198f3c2-2\nevent: line\ndata: {\"source\":\"checker\",\"read_at\":\"2000-01-01T00:00:01.723Z\",\"text\":\"" + strings.Repeat("x", maxTextBytes) + "\",\"cut\":true}\n\n",
			"event: alive\ndata: {\"now\":\"2000-01-01T00:00:02.123456789Z\"}\n\n",
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if len(p.events) != len(want) {
			t.Fatalf("got %d events, want %d", len(p.events), len(want))
		}
		for i, e := range p.events {
			if e.raw != want[i] {
				t.Errorf("event %d = %.300q, want %.300q", i, e.raw, want[i])
			}
		}
	})
}

func TestReadAtAlwaysHasMilliseconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "gate")
		r.tailer.now = func() time.Time { return time.Date(2026, 12, 29, 19, 32, 7, 0, testZone) }
		r.start()
		r.writeAndWait("gate", "on the second\n")
		p := r.connect()
		p.mustNext()
		if got := p.mustNext().line(t).ReadAt; got != "2026-12-29T14:02:07.000Z" {
			t.Errorf("read_at = %q, want 2026-12-29T14:02:07.000Z", got)
		}
	})
}

func TestNoTextBreaksTheStream(t *testing.T) {
	texts := []struct{ written, want string }{
		{"\n", ""},
		{"\r\n", ""},
		{"ends in crlf\r\n", "ends in crlf"},
		{"a\rb\rdata: c\n", "a\rb\rdata: c"},
		{"\rstarts with cr\n", "\rstarts with cr"},
		{"  spaces stay \t \n", "  spaces stay \t "},
		{"data: {\"lines\":1}\n", "data: {\"lines\":1}"},
		{"event: missing\n", "event: missing"},
		{"id: 0198f3c2-9\n", "id: 0198f3c2-9"},
		{": comment\n", ": comment"},
		{"a\u2028b\u2029c\u0085d\n", "a\u2028b\u2029c\u0085d"},
		{"a\x00b\x1b[31mred\x7f\n", "a\x00b\x1b[31mred\x7f"},
		{`quote " backslash \ and \n` + "\n", `quote " backslash \ and \n`},
		{"<script>&amp;</script>\n", "<script>&amp;</script>"},
		{"[checker] not from the checker\n", "[checker] not from the checker"},
		{"bad \xff\xfe and \xe2\x82 cut\n", "bad \ufffd\ufffd and \ufffd\ufffd cut"},
		{"\ufeffbom and \U0001f600\n", "\ufeffbom and \U0001f600"},
	}
	synctest.Test(t, func(t *testing.T) {
		const source = "a\"b\r\nevent: x\u2028"
		r := startRig(t, source)
		var written strings.Builder
		for _, text := range texts {
			written.WriteString(text.written)
		}
		r.writeAndWait(source, written.String())
		p := r.connect()
		if hello := p.mustNext(); hello.name != "hello" {
			t.Fatalf("first event is %q, want hello", hello.raw)
		}
		for i, text := range texts {
			e := p.mustNext()
			if strings.Count(e.raw, "\n") != 4 || strings.ContainsAny(e.raw, "\r\u2028\u2029\x00") {
				t.Errorf("event of %q isn't four plain lines: %q", text.written, e.raw)
			}
			if !strings.HasPrefix(e.raw, fmt.Sprintf("id: %s-%d\nevent: line\ndata: ", testRun, i+1)) {
				t.Errorf("event of %q starts wrong: %q", text.written, e.raw)
			}
			l := e.line(t)
			if l.Text != text.want {
				t.Errorf("text of %q = %q, want %q", text.written, l.Text, text.want)
			}
			if l.Source != source {
				t.Errorf("source = %q, want %q", l.Source, source)
			}
			if l.Cut != nil {
				t.Errorf("%q is marked as cut", text.written)
			}
		}
	})
}

func TestALongTextIsCutBetweenTwoCharacters(t *testing.T) {
	type cutCase struct {
		name, text, want string
		cut              bool
	}
	at := func(n int) string { return strings.Repeat("a", n) }
	tests := []cutCase{
		{"exactly at the limit", at(maxTextBytes), at(maxTextBytes), false},
		{"exactly at the limit with a carriage return", at(maxTextBytes) + "\r", at(maxTextBytes), false},
		{"one over", at(maxTextBytes + 1), at(maxTextBytes), true},
		{"one over with a carriage return", at(maxTextBytes+1) + "\r", at(maxTextBytes), true},
		{"carriage return inside at the limit", at(maxTextBytes-1) + "\rb", at(maxTextBytes-1) + "\r", true},
		{"far over", at(5 * maxTextBytes), at(maxTextBytes), true},
		{"three byte characters that fill it", strings.Repeat("€", maxTextBytes/3) + "a", strings.Repeat("€", maxTextBytes/3) + "a", false},
		{"only invalid bytes", strings.Repeat("\xff", maxTextBytes+9), strings.Repeat("\ufffd", maxTextBytes), true},
		{"only continuation bytes", strings.Repeat("\x80", maxTextBytes+9), strings.Repeat("\ufffd", maxTextBytes), true},
		{"unfinished character before the limit", at(maxTextBytes-2) + "\xf0\x9f" + "zz", at(maxTextBytes-2) + "\ufffd\ufffd", true},
	}
	for _, char := range []string{"é", "€", "\U0001f600"} {
		for before := 0; before <= utf8.UTFMax; before++ {
			start := maxTextBytes - before
			tt := cutCase{name: fmt.Sprintf("%d byte character %d before the limit", len(char), before), text: at(start) + char + "zzzz", cut: true}
			if before >= len(char) {
				tt.want = tt.text[:maxTextBytes]
			} else {
				tt.want = at(start)
			}
			tests = append(tests, tt)
		}
	}
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate")
		var written, printed strings.Builder
		for _, tt := range tests {
			written.WriteString(tt.text + "\n")
			printed.WriteString("[gate] " + tt.text + "\n")
		}
		r.writeAndWait("gate", written.String())
		p := r.connect()
		p.mustNext()
		for _, tt := range tests {
			l := p.mustNext().line(t)
			if l.Text != tt.want {
				t.Errorf("%s: text has %d bytes and ends in %q, want %d and %q", tt.name, len(l.Text), l.Text[len(l.Text)-8:], len(tt.want), tt.want[len(tt.want)-8:])
			}
			if cut := l.Cut != nil && *l.Cut; cut != tt.cut || (l.Cut != nil && !cut) {
				t.Errorf("%s: cut is %v, want %v and left out when false", tt.name, cut, tt.cut)
			}
		}
		if r.out.String() != printed.String() {
			t.Error("the output doesn't have the long lines in full")
		}
	})
}

func TestTheRestOfALongLineIsNotKeptInMemory(t *testing.T) {
	const lines, size = 40, 1 << 20
	tl, _ := newTestTailer(t, config.SourceConfig{Name: "gate", Path: "/dev/null"})
	tl.Out = io.Discard
	tl.memory = newMemory()
	startPrinter(t, tl)

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for range lines {
		tl.lines <- line{source: "gate", text: strings.Repeat("x", size) + "\n"}
	}
	eventually(t, "every line in memory", func() bool {
		tl.memory.mu.Lock()
		defer tl.memory.mu.Unlock()
		return tl.memory.newest == lines
	})
	runtime.GC()
	runtime.ReadMemStats(&after)
	if grown := int64(after.HeapAlloc) - int64(before.HeapAlloc); grown > lines*size/4 {
		t.Errorf("%d long lines hold %d bytes, want about %d", lines, grown, lines*maxTextBytes)
	}
	runtime.KeepAlive(tl)
}

func TestEveryStartHasItsOwnRun(t *testing.T) {
	seen := make(map[string]bool)
	for range 50 {
		tl, err := NewTailer(config.TailerConfig{
			Sources: []config.SourceConfig{{Name: "gate", Path: "/dev/null"}},
			Server:  &config.ServerConfig{Port: 1},
		})
		if err != nil {
			t.Fatal(err)
		}
		tl.Close()
		if tl.run == "" || strings.ContainsAny(tl.run, "-\r\n") {
			t.Fatalf("run = %q can't be the start of an id", tl.run)
		}
		if seen[tl.run] {
			t.Fatalf("run %q came twice", tl.run)
		}
		seen[tl.run] = true
	}
}

func TestOnlyGetLinesIsAnswered(t *testing.T) {
	tests := []struct {
		request string
		status  int
	}{
		{"GET / HTTP/1.1", 404},
		{"GET /lines/ HTTP/1.1", 404},
		{"GET /Lines HTTP/1.1", 404},
		{"GET //lines HTTP/1.1", 404},
		{"GET /lines/../lines HTTP/1.1", 404},
		{"GET /health HTTP/1.1", 404},
		{"GET /debug/pprof/ HTTP/1.1", 404},
		{"POST /other HTTP/1.1", 404},
		{"OPTIONS * HTTP/1.1", 404},
		{"HEAD /lines HTTP/1.1", 405},
		{"POST /lines HTTP/1.1", 405},
		{"PUT /lines HTTP/1.1", 405},
		{"DELETE /lines HTTP/1.1", 405},
		{"OPTIONS /lines HTTP/1.1", 405},
		{"get /lines HTTP/1.1", 405},
		{"GET /lines?x=1 HTTP/1.1", 200},
		{"GET http://tailer/lines HTTP/1.1", 200},
	}
	synctest.Test(t, func(t *testing.T) {
		r := startRig(t, "gate")
		r.writeAndWait("gate", "a secret line\n")
		for _, tt := range tests {
			conn, response := r.request(tt.request + "\r\nHost: tailer\r\nContent-Length: 0\r\n\r\n")
			if response.StatusCode != tt.status {
				t.Errorf("%s: status = %d, want %d", tt.request, response.StatusCode, tt.status)
				conn.Close()
				continue
			}
			if tt.status == 405 && response.Header.Get("Allow") != "GET" {
				t.Errorf("%s: Allow = %q, want GET", tt.request, response.Header.Get("Allow"))
			}
			if tt.status != 200 {
				body, err := io.ReadAll(response.Body)
				if err != nil {
					t.Errorf("%s: reading the answer: %v", tt.request, err)
				}
				if strings.Contains(string(body), "secret") {
					t.Errorf("%s: answer has a line: %q", tt.request, body)
				}
			}
			conn.Close()
		}
		if n := openHandlers(); n != 0 {
			t.Errorf("%d requests are still open", n)
		}
	})
}
