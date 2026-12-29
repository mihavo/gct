package tailer

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mihavo/gct/internal/config"
)

const (
	testRun  = "0198f3c2"
	pollTime = 250 * time.Millisecond
)

var testZone = time.FixedZone("test", 5*3600+1800)

func testNow() time.Time {
	return time.Now().Add(123456789).In(testZone)
}

type pipeAddress struct{}

func (pipeAddress) Network() string { return "pipe" }
func (pipeAddress) String() string  { return "pipe" }

type pipeListener struct {
	conns  chan net.Conn
	broken chan error
	closed chan struct{}
	once   sync.Once
}

func newPipeListener() *pipeListener {
	return &pipeListener{
		conns:  make(chan net.Conn),
		broken: make(chan error, 1),
		closed: make(chan struct{}),
	}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case err := <-l.broken:
		return nil, err
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return pipeAddress{} }

type rig struct {
	t        *testing.T
	tailer   *Tailer
	out      *lockedBuffer
	paths    map[string]string
	listener *pipeListener
	cancel   context.CancelFunc
	done     chan struct{}
}

func newRig(t *testing.T, names ...string) *rig {
	t.Helper()
	dir := t.TempDir()
	paths := make(map[string]string)
	sources := make([]config.SourceConfig, len(names))
	for i, name := range names {
		path := filepath.Join(dir, strconv.Itoa(i)+".log")
		writeFile(t, path, "")
		paths[name] = path
		sources[i] = config.SourceConfig{Name: name, Path: path}
	}
	tl, err := NewTailer(config.TailerConfig{
		Sources: sources,
		Server:  &config.ServerConfig{ListenAddress: "127.0.0.1", Port: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tl.Close() })
	out := &lockedBuffer{}
	tl.Out = out
	tl.run = testRun
	tl.now = testNow
	return &rig{t: t, tailer: tl, out: out, paths: paths, listener: newPipeListener(), done: make(chan struct{})}
}

func (r *rig) start() {
	r.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	go func() {
		r.tailer.streamAndServe(ctx, r.tailer.newServer(), r.listener)
		close(r.done)
	}()
	r.t.Cleanup(func() {
		cancel()
		<-r.done
		time.Sleep(time.Second)
	})
}

func startRig(t *testing.T, names ...string) *rig {
	t.Helper()
	r := newRig(t, names...)
	r.start()
	return r
}

func (r *rig) write(source, content string) {
	r.t.Helper()
	appendToFile(r.t, r.paths[source], content)
}

func (r *rig) writeAndWait(source, content string) {
	r.t.Helper()
	r.write(source, content)
	time.Sleep(pollTime)
	synctest.Wait()
}

func (r *rig) stop() time.Duration {
	r.t.Helper()
	begin := time.Now()
	r.cancel()
	select {
	case <-r.done:
	case <-time.After(time.Hour):
		r.t.Fatal("the tailer doesn't stop")
	}
	if n := goroutinesIn("(*Tailer).stream"); n != 0 {
		r.t.Errorf("%d streams are open when the tailer has stopped", n)
	}
	return time.Since(begin)
}

func (r *rig) dial() net.Conn {
	r.t.Helper()
	client, server := net.Pipe()
	r.t.Cleanup(func() { client.Close() })
	select {
	case r.listener.conns <- server:
	case <-r.listener.closed:
		r.t.Fatal("the server takes no connections")
	}
	return client
}

func (r *rig) request(head string) (net.Conn, *http.Response) {
	r.t.Helper()
	conn := r.dial()
	if _, err := io.WriteString(conn, head); err != nil {
		r.t.Fatalf("sending the request: %v", err)
	}
	method, _, _ := strings.Cut(head, " ")
	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: method})
	if err != nil {
		r.t.Fatalf("reading the answer: %v", err)
	}
	return conn, response
}

type event struct {
	raw  string
	id   string
	name string
	data string
	at   time.Time
}

type linePayload struct {
	Source string `json:"source"`
	ReadAt string `json:"read_at"`
	Text   string `json:"text"`
	Cut    *bool  `json:"cut"`
}

func (e event) line(t *testing.T) linePayload {
	t.Helper()
	if e.name != "line" {
		t.Fatalf("event is %q, want a line", e.raw)
	}
	var l linePayload
	decoder := json.NewDecoder(strings.NewReader(e.data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&l); err != nil {
		t.Fatalf("data of %q: %v", e.raw, err)
	}
	return l
}

func (e event) number(t *testing.T) int {
	t.Helper()
	text, ok := strings.CutPrefix(e.id, testRun+"-")
	number, err := strconv.Atoi(text)
	if !ok || err != nil {
		t.Fatalf("id is %q, want %s- and a number", e.id, testRun)
	}
	return number
}

type client struct {
	t    *testing.T
	conn net.Conn
	body *bufio.Reader
	pace time.Duration

	mu     sync.Mutex
	events []event
	ended  time.Time
	reads  chan struct{}
}

func (r *rig) connect() *client {
	r.t.Helper()
	return r.connectTo("/lines")
}

func (r *rig) connectAfter(number int) *client {
	r.t.Helper()
	return r.connectTo(fmt.Sprintf("/lines?after=%s-%d", testRun, number))
}

func (r *rig) connectTo(target string) *client {
	r.t.Helper()
	return r.answer(target, r.ask(target))
}

func (r *rig) ask(target string) net.Conn {
	r.t.Helper()
	conn := r.dial()
	if _, err := io.WriteString(conn, "GET "+target+" HTTP/1.1\r\nHost: tailer\r\n\r\n"); err != nil {
		r.t.Fatalf("sending the request: %v", err)
	}
	return conn
}

func (r *rig) answer(target string, conn net.Conn) *client {
	r.t.Helper()
	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodGet})
	if err != nil {
		r.t.Fatalf("reading the answer to %s: %v", target, err)
	}
	if response.StatusCode != http.StatusOK {
		r.t.Fatalf("%s: status = %d, want 200", target, response.StatusCode)
	}
	if got := response.Header.Get("Content-Type"); got != "text/event-stream" {
		r.t.Errorf("Content-Type = %q, want text/event-stream", got)
	}
	return &client{t: r.t, conn: conn, body: bufio.NewReaderSize(response.Body, 16), reads: make(chan struct{})}
}

func (c *client) next() (event, error) {
	var raw strings.Builder
	e := event{}
	for {
		part, err := c.body.ReadString('\n')
		raw.WriteString(part)
		if err != nil {
			return event{raw: raw.String()}, err
		}
		if part == "\n" {
			e.raw = raw.String()
			e.at = time.Now()
			return e, nil
		}
		field, value, _ := strings.Cut(strings.TrimSuffix(part, "\n"), ": ")
		switch field {
		case "id":
			e.id = value
		case "event":
			e.name = value
		case "data":
			e.data = value
		}
	}
}

func (c *client) mustNext() event {
	c.t.Helper()
	e, err := c.next()
	if err != nil {
		c.t.Fatalf("the stream ended: %v", err)
	}
	return e
}

func (c *client) readAll() {
	go func() {
		defer close(c.reads)
		for {
			e, err := c.next()
			c.mu.Lock()
			if err != nil {
				c.ended = time.Now()
				c.mu.Unlock()
				if e.raw != "" {
					c.t.Errorf("the stream ends inside the event %.80q", e.raw)
				}
				return
			}
			c.events = append(c.events, e)
			c.mu.Unlock()
			if c.pace > 0 {
				time.Sleep(c.pace)
			}
		}
	}()
}

func (c *client) waitUntilEnded() {
	c.t.Helper()
	select {
	case <-c.reads:
	case <-time.After(time.Minute):
		c.t.Fatal("the page is still open")
	}
}

func (c *client) named(name string) []event {
	c.mu.Lock()
	defer c.mu.Unlock()
	var found []event
	for _, e := range c.events {
		if e.name == name {
			found = append(found, e)
		}
	}
	return found
}

func (c *client) isOpen() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ended.IsZero()
}

func (c *client) requireNumbers(first, last int) {
	c.t.Helper()
	lines := c.named("line")
	for i, e := range lines {
		if got := e.number(c.t); got != first+i {
			c.t.Fatalf("line %d on the page has number %d, want %d", i+1, got, first+i)
		}
	}
	if got := first + len(lines) - 1; got != last {
		c.t.Fatalf("the page's last line has number %d, want %d", got, last)
	}
}

type gap struct {
	first, lines int
}

func requireEveryLineOrGap(t *testing.T, events []event, first, last int) []gap {
	t.Helper()
	var gaps []gap
	next := first
	for i, e := range events {
		if e.name != "line" && i > 0 && events[i-1].name == "missing" {
			t.Fatalf("event %d after missing is %.200q, want a line", i, e.raw)
		}
		switch e.name {
		case "hello":
			if i != 0 {
				t.Fatalf("event %d is another hello", i)
			}
		case "alive":
		case "missing":
			var lines int
			if _, err := fmt.Sscanf(e.data, `{"lines":%d}`, &lines); err != nil || lines < 1 {
				t.Fatalf("event %d is %q, want a number of lines above 0", i, e.raw)
			}
			if want := fmt.Sprintf("event: missing\ndata: {\"lines\":%d}\n\n", lines); e.raw != want {
				t.Fatalf("event %d is %q, want %q", i, e.raw, want)
			}
			gaps = append(gaps, gap{next, lines})
			next += lines
		case "line":
			if got := e.number(t); got != next {
				t.Fatalf("event %d is line %d, want %d", i, got, next)
			}
			if got, want := e.line(t).Text, fmt.Sprintf("line %d", next); got != want {
				t.Fatalf("line %d has text %q, want %q", next, got, want)
			}
			next++
		default:
			t.Fatalf("event %d is unknown: %.200q", i, e.raw)
		}
	}
	if next-1 != last {
		t.Fatalf("lines and gaps end at %d, want %d", next-1, last)
	}
	return gaps
}

func (c *client) requireEveryLineOrGap(first, last int) []gap {
	c.t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.events) == 0 || c.events[0].name != "hello" {
		c.t.Fatal("the stream doesn't start with hello")
	}
	return requireEveryLineOrGap(c.t, c.events, first, last)
}

func (c *client) requireNoGap(first, last int) {
	c.t.Helper()
	if gaps := c.requireEveryLineOrGap(first, last); len(gaps) != 0 {
		c.t.Fatalf("gaps %v, want none", gaps)
	}
}

func numberedLines(first, last int) string {
	var b strings.Builder
	for i := first; i <= last; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

func goroutinesIn(function string) int {
	stacks := make([]byte, 1<<20)
	for {
		n := runtime.Stack(stacks, true)
		if n < len(stacks) {
			stacks = stacks[:n]
			break
		}
		stacks = make([]byte, 2*len(stacks))
	}
	count := 0
	for stack := range bytes.SplitSeq(stacks, []byte("\n\n")) {
		if bytes.Contains(stack, []byte("internal/tailer."+function+"(")) {
			count++
		}
	}
	return count
}

func openHandlers() int {
	synctest.Wait()
	return goroutinesIn("(*Tailer).handle")
}

func captureLog(t *testing.T) *lockedBuffer {
	t.Helper()
	logged := &lockedBuffer{}
	logger, writer, flags := slog.Default(), log.Writer(), log.Flags()
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, nil)))
	t.Cleanup(func() {
		slog.SetDefault(logger)
		log.SetOutput(writer)
		log.SetFlags(flags)
	})
	return logged
}
