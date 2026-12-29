package serve

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

func Run(ctx context.Context, server *http.Server, shutdownTimeout time.Duration) error {
	listener, err := Listen(ctx, server)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	return Serve(ctx, server, listener, shutdownTimeout)
}

func Listen(ctx context.Context, server *http.Server) (net.Listener, error) {
	var config net.ListenConfig
	listener, err := config.Listen(ctx, "tcp", cmp.Or(server.Addr, ":http"))
	if ctx.Err() != nil {
		if listener != nil {
			listener.Close()
		}
		return nil, fmt.Errorf("serving on %s: %w", server.Addr, ctx.Err())
	}
	if err != nil {
		return nil, fmt.Errorf("serving on %s: %w", server.Addr, err)
	}
	return listener, nil
}

func Serve(ctx context.Context, server *http.Server, listener net.Listener, shutdownTimeout time.Duration) error {
	defer listener.Close()
	errCh := make(chan error, 1)

	go func() {
		errCh <- server.Serve(listener)
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("serving on %s: %w", server.Addr, err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutting down %s: %w", server.Addr, err)
	}

	return nil
}
