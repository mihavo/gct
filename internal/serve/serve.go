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
	listener, err := Listen(server)
	if err != nil {
		return err
	}
	return Serve(ctx, server, listener, shutdownTimeout)
}

func Listen(server *http.Server) (net.Listener, error) {
	listener, err := net.Listen("tcp", cmp.Or(server.Addr, ":http"))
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
