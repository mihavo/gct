package tailer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	pieceBytes   = 4 * 1024
	readAtFormat = "2006-01-02T15:04:05.000Z"
)

type helloEvent struct {
	Run     string    `json:"run"`
	Now     time.Time `json:"now"`
	Sources []string  `json:"sources"`
}

type lineEvent struct {
	Source string `json:"source"`
	ReadAt string `json:"read_at"`
	Text   string `json:"text"`
	Cut    bool   `json:"cut,omitempty"`
}

type missingEvent struct {
	Lines uint64 `json:"lines"`
}

type aliveEvent struct {
	Now time.Time `json:"now"`
}

type page struct {
	writer     http.ResponseWriter
	controller *http.ResponseController
	stallLimit time.Duration
	buffer     bytes.Buffer
}

func (p *page) send(name, id string, data any) error {
	p.buffer.Reset()
	if id != "" {
		fmt.Fprintf(&p.buffer, "id: %s\n", id)
	}
	fmt.Fprintf(&p.buffer, "event: %s\ndata: ", name)
	encoder := json.NewEncoder(&p.buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(data); err != nil {
		return err
	}
	p.buffer.WriteByte('\n')

	for p.buffer.Len() > 0 {
		p.renewDeadline()
		if _, err := p.writer.Write(p.buffer.Next(pieceBytes)); err != nil {
			return err
		}
	}
	return nil
}

func (p *page) flush() error {
	p.renewDeadline()
	return p.controller.Flush()
}

func (p *page) renewDeadline() {
	_ = p.controller.SetWriteDeadline(time.Now().Add(p.stallLimit))
}

func (t *Tailer) handle(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/lines" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	if !t.pages.open() {
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return
	}
	defer t.pages.done()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	t.stream(w, r)
}

func (t *Tailer) stream(w http.ResponseWriter, r *http.Request) {
	p := &page{writer: w, controller: http.NewResponseController(w), stallLimit: t.stallLimit}
	alive := time.NewTicker(t.aliveInterval)
	defer alive.Stop()

	sources := make([]string, len(t.config.Sources))
	for i, source := range t.config.Sources {
		sources[i] = source.Name
	}
	last, started := t.startingPoint(r.URL.Query().Get("after"))
	if p.send("hello", "", helloEvent{Run: t.run, Now: t.now().UTC(), Sources: sources}) != nil || p.flush() != nil {
		return
	}
	_ = p.controller.SetReadDeadline(time.Time{})

	for r.Context().Err() == nil {
		select {
		case <-alive.C:
			if t.sendAlive(p) != nil {
				return
			}
		default:
		}

		next, number, changed := t.memory.next(last)
		skipped := started && number > last+1
		started = true
		if changed == nil {
			if skipped && p.send("missing", "", missingEvent{Lines: number - last - 1}) != nil {
				return
			}
			if t.sendLine(p, next, number) != nil {
				return
			}
			last = number
			continue
		}

		if p.flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
		case <-changed:
		case <-alive.C:
			if t.sendAlive(p) != nil {
				return
			}
		}
	}
}

func (t *Tailer) startingPoint(after string) (uint64, bool) {
	_, digits, _ := strings.Cut(after, "-")
	number, err := strconv.ParseUint(digits, 10, 64)
	if err != nil || t.lineID(number) != after || !t.memory.reached(number) {
		return 0, false
	}
	return number, true
}

func (t *Tailer) lineID(number uint64) string {
	return fmt.Sprintf("%s-%d", t.run, number)
}

func (t *Tailer) sendAlive(p *page) error {
	if err := p.send("alive", "", aliveEvent{Now: t.now().UTC()}); err != nil {
		return err
	}
	return p.flush()
}

func (t *Tailer) sendLine(p *page, l line, number uint64) error {
	return p.send("line", t.lineID(number), lineEvent{
		Source: l.source,
		ReadAt: l.readAt.UTC().Format(readAtFormat),
		Text:   l.text,
		Cut:    l.cut,
	})
}
