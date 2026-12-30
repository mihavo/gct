package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/mihavo/gct/internal/config"
	"github.com/mihavo/gct/internal/gate"
	"github.com/mihavo/gct/internal/issuer"
	"github.com/mihavo/gct/internal/keystore"
	"github.com/mihavo/gct/internal/logging"
	"github.com/mihavo/gct/internal/serve"
)

const (
	shutdownTimeout = 8 * time.Second
	defaultKeysDir  = "./keys"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}

	switch os.Args[1] {
	case "serve":
		runServe()
	case "keygen":
		runKeygen(os.Args[2:])
	case "healthcheck":
		runHealthCheck()
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: issuer <serve|keygen|healthcheck> [flags]")
	os.Exit(2)
}

func keysDirFromEnv() string {
	keysDir, ok := os.LookupEnv("ISSUER_KEYS_DIR")
	if !ok {
		return defaultKeysDir
	}
	return keysDir
}

func runKeygen(args []string) {
	flags := flag.NewFlagSet("keygen", flag.ExitOnError)
	dir := flags.String("dir", keysDirFromEnv(), "directory to write the new private key into")
	flags.Parse(args)

	kid, path, err := keystore.Generate(*dir)
	if err != nil {
		log.Fatalf("generating signing key: %v", err)
	}
	fmt.Printf("kid=%s\npath=%s\n", kid, path)
}

func runServe() {
	ctx := context.Background()

	_, closeLogs, err := logging.Setup()
	if err != nil {
		log.Fatalf("setting up logging: %v", err)
	}
	defer closeLogs()
	if os.Getenv(logging.EnvLogFile) != "" {
		gate.RouteRedisLogsToSlog()
	}

	configPath, ok := os.LookupEnv("ISSUER_CONFIG_PATH")
	if !ok {
		configPath = "./configs/issuer.yml"
	}
	cfg, err := config.LoadYAML[config.IssuerConfig](configPath)
	if err != nil {
		log.Fatalf("loading issuer config: %v", err)
	}
	slog.Debug("issuer config loaded", "config", cfg)
	if cfg.Server.EnableSsl {
		log.Fatal("server.enable_ssl is true, but the issuer serves plain HTTP only: set it to false and put a proxy with TLS in front of the issuer")
	}

	keysDir := keysDirFromEnv()
	created, err := keystore.EnsureKey(keysDir)
	if err != nil {
		log.Fatalf("preparing signing keys: %v", err)
	}
	if created {
		slog.Info("no signing key found, generated the first one", "dir", keysDir)
	}

	keys, err := keystore.Load(keysDir)
	if err != nil {
		log.Fatalf("loading signing keys: %v", err)
	}
	slog.Info("signing keys loaded", "dir", keysDir, "count", len(keys))

	redisClient, err := gate.NewRedisClient()
	if err != nil {
		log.Fatalf("creating redis client: %v", err)
	}
	defer redisClient.Close()

	iss, err := issuer.NewIssuer(redisClient, *cfg, keys)

	if err != nil {
		log.Fatalf("creating issuer: %v", err)
	}
	notifyCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := serve.Run(notifyCtx, iss.Server, shutdownTimeout); err != nil {
		log.Fatalf("issuer server: %v", err)
	}
	slog.Info("issuer server is down")
}

func runHealthCheck() {
	configPath, ok := os.LookupEnv("ISSUER_CONFIG_PATH")
	if !ok {
		configPath = "./configs/issuer.yml"
	}
	cfg, err := config.LoadYAML[config.IssuerConfig](configPath)
	if err != nil {
		log.Fatalf("loading issuer config: %v", err)
	}
	slog.Debug("issuer config loaded", "config", cfg)
	reqCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.HealthProbeTimeout)
	defer cancel()

	base := &url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort(cfg.Server.ListenAddress, strconv.Itoa(cfg.Server.Port)),
	}
	jwksURL := base.JoinPath(gate.JWKSPath).String()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, jwksURL, nil)
	if err != nil {
		slog.Error("Could not create request for health probe", "error", err)
		os.Exit(255)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		slog.Error("Could not healthcheck", "error", err)
		os.Exit(255)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		slog.Error("Could not read health probe response", "error", err)
		os.Exit(255)
	}
	if resp.StatusCode != http.StatusOK {
		slog.Error("Issuer is unhealthy", "status", resp.StatusCode, "body", string(body))
		os.Exit(255)
	}
	os.Exit(0)
}
