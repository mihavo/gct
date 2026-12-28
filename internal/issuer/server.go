package issuer

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/mihavo/gct/internal/config"
	"github.com/mihavo/gct/internal/keystore"
	"github.com/redis/go-redis/v9"
)

type Issuer struct {
	Config config.IssuerConfig
	Server *http.Server
}

func NewIssuer(redisClient *redis.Client, cfg config.IssuerConfig, keys []keystore.Key) (*Issuer, error) {

	if redisClient == nil {
		return nil, errors.New("no redis instance provided")
	}

	if cfg.Server.ListenAddress == "" {
		return nil, errors.New("no listen address provided")
	}

	if cfg.Server.Port < 1 || cfg.Server.Port > 65535 {
		return nil, fmt.Errorf("invalid port %d: must be between 1 and 65535", cfg.Server.Port)
	}

	if cfg.TokenExpirationDelayMinutes < 1 {
		return nil, fmt.Errorf("invalid token expiration delay %d: must be at least 1 minute", cfg.TokenExpirationDelayMinutes)
	}

	if len(keys) == 0 {
		return nil, errors.New("no keys present for issuer")
	}

	server := &http.Server{
		Addr:    net.JoinHostPort(cfg.Server.ListenAddress, strconv.Itoa(cfg.Server.Port)),
		Handler: NewHandler(redisClient, keys, time.Duration(cfg.TokenExpirationDelayMinutes)*time.Minute).Routes(),
	}

	return &Issuer{
		Config: cfg,
		Server: server,
	}, nil
}
