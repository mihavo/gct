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

const (
	shutdownTimeout = 8 * time.Second
	logGracePeriod  = 250 * time.Millisecond
)

func main() {
	ctx := context.Background()

	logOut, _, err := logging.Setup()
	if err != nil {
		log.Fatalf("setting up logging: %v", err)
	}

	configPath, ok := os.LookupEnv("CHECKER_CONFIG_PATH")
	if !ok {
		configPath = "./configs/checker.yml"
	}
	checkerConfig, err := config.LoadYAML[config.CheckerConfig](configPath)
	if err != nil {
		log.Fatalf("loading checker config: %v", err)
	}
	slog.Debug("checker config loaded", "config", checkerConfig)

	chck, err := checker.NewChecker(*checkerConfig)
	if err != nil {
		log.Fatalf("creating checker: %v", err)
	}
	chck.Out = logOut

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, chck); err != nil {
		logServerError(err)
		os.Exit(1)
	}
}

func logServerError(err error) {
	logged := make(chan struct{})
	go func() {
		defer close(logged)
		log.Printf("checker server: %v", err)
	}()

	select {
	case <-logged:
	case <-time.After(logGracePeriod):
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
