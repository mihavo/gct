package tailer

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/mihavo/gct/internal/serve"
)

const (
	defaultAliveInterval = 2 * time.Second
	defaultStallLimit    = 10 * time.Minute
	defaultStopLimit     = 2 * time.Second
	requestTimeout       = 10 * time.Second
)

type openPages struct {
	mu      sync.Mutex
	stopped bool
	running sync.WaitGroup
}

func (o *openPages) open() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.stopped {
		return false
	}
	o.running.Add(1)
	return true
}

func (o *openPages) done() {
	o.running.Done()
}

func (o *openPages) stop() {
	o.mu.Lock()
	o.stopped = true
	o.mu.Unlock()
	o.running.Wait()
}

func (t *Tailer) Run(ctx context.Context) error {
	if t.config.Server == nil {
		t.StreamAll(ctx)
		return nil
	}

	server := t.newServer()
	listener, err := serve.Listen(ctx, server)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	t.streamAndServe(ctx, server, listener)
	return nil
}

func (t *Tailer) newServer() *http.Server {
	return &http.Server{
		Addr:                         net.JoinHostPort(t.config.Server.ListenAddress, strconv.Itoa(t.config.Server.Port)),
		Handler:                      http.HandlerFunc(t.handle),
		ReadTimeout:                  requestTimeout,
		WriteTimeout:                 t.stallLimit,
		DisableGeneralOptionsHandler: true,
	}
}

func (t *Tailer) streamAndServe(ctx context.Context, server *http.Server, listener net.Listener) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()

	var serving sync.WaitGroup
	serving.Go(func() {
		t.serve(ctx, server, listener)
	})
	t.StreamAll(ctx)
	stop()
	serving.Wait()
}

func (t *Tailer) serve(ctx context.Context, server *http.Server, listener net.Listener) {
	pagesCtx, endPages := context.WithCancel(ctx)
	defer endPages()
	server.BaseContext = func(net.Listener) context.Context { return pagesCtx }

	err := serve.Serve(ctx, server, listener, t.stopLimit)
	if err != nil && ctx.Err() == nil {
		slog.Error("Tailer server failed, lines are still printed", "error", err)
	}
	endPages()
	_ = server.Close()
	t.pages.stop()
}
