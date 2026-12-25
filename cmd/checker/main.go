package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/mihavo/gct/internal/checker"
	"github.com/mihavo/gct/internal/config"
	"github.com/mihavo/gct/internal/logging"
	"github.com/mihavo/gct/internal/serve"
)

const shutdownTimeout = 8 * time.Second

func main() {
	ctx := context.Background()

	logOut, closeLogs, err := logging.Setup()
	if err != nil {
		log.Fatalf("setting up logging: %v", err)
	}
	defer closeLogs()

	configPath, ok := os.LookupEnv("CHECKER_CONFIG_PATH")
	if !ok {
		configPath = "./configs/checker.yml"
	}
	checkerConfig, err := config.LoadYAML[config.CheckerConfig](configPath)
	if err != nil {
		log.Fatalf("loading gate config: %v", err)
	}
	slog.Debug("gate config loaded: %+v", "config", checkerConfig)

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	chck, err := checker.NewChecker(*checkerConfig)

	if err != nil {
		log.Fatalf("Could not instantiate checker %v", err)
	}
	chck.Out = logOut
	if err := run(ctx, chck); err != nil {
		log.Fatalf("checker server: %v", err)
	}
}

func run(ctx context.Context, chck *checker.Checker) error {
	if chck.Server == nil {
		chck.Schedule(ctx)
		return nil
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	served := make(chan error, 1)
	go func() {
		defer cancel()
		served <- serve.Run(ctx, chck.Server, shutdownTimeout)
	}()

	chck.Schedule(ctx)
	return <-served
}
