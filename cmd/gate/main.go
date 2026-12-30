package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/mihavo/gct/internal/config"
	"github.com/mihavo/gct/internal/gate"
	"github.com/mihavo/gct/internal/logging"
	"github.com/mihavo/gct/internal/serve"
)

const shutdownTimeout = 8 * time.Second

func main() {
	ctx := context.Background()

	_, closeLogs, err := logging.Setup()
	if err != nil {
		log.Fatalf("setting up logging: %v", err)
	}
	defer closeLogs()
	gate.RouteRedisLogsToSlog()

	configPath, ok := os.LookupEnv("GATE_CONFIG_PATH")
	if !ok {
		configPath = "./configs/gate.yml"
	}
	gateConfig, err := config.LoadYAML[config.GateConfig](configPath)
	if err != nil {
		log.Fatalf("loading gate config: %v", err)
	}
	slog.Debug("gate config loaded", "config", gateConfig)

	redisClient, err := gate.NewRedisClient()
	if err != nil {
		log.Fatalf("creating redis client: %v", err)
	}
	defer redisClient.Close()

	notifyCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	gateInstance, err := gate.NewGate(notifyCtx, redisClient, *gateConfig)
	if err != nil {
		log.Fatalf("gate init failed: %v", err)
	}
	slog.Debug("Gate: ", "gate", gateInstance)

	if err := run(notifyCtx, gateInstance); err != nil {
		log.Fatalf("gate server: %v", err)
	}
	slog.Info("gate server is down")
}

func run(ctx context.Context, gateInstance *gate.Gate) error {
	if gateInstance.StatusServer == nil {
		listener, err := serve.Listen(ctx, gateInstance.Server)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		slog.Info("gate server is up", "address", listener.Addr().String())
		return serve.Serve(ctx, gateInstance.Server, listener, shutdownTimeout)
	}

	statusListener, err := serve.Listen(ctx, gateInstance.StatusServer)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("status server: %w", err)
	}

	ctx, cancel := context.WithCancel(ctx)
	listener, err := serve.Listen(ctx, gateInstance.Server)
	if err != nil {
		stopped := ctx.Err() != nil
		cancel()
		statusListener.Close()
		if stopped {
			return nil
		}
		return err
	}

	slog.Info("gate server is up", "address", listener.Addr().String(), "status_address", statusListener.Addr().String())

	var status sync.WaitGroup
	defer status.Wait()
	defer cancel()
	status.Go(func() {
		if err := serve.Serve(ctx, gateInstance.StatusServer, statusListener, shutdownTimeout); err != nil {
			slog.Error("status server failed", "err", err)
		}
	})
	return serve.Serve(ctx, gateInstance.Server, listener, shutdownTimeout)
}
