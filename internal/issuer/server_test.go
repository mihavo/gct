package issuer

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"testing"
	"time"

	"github.com/mihavo/gct/internal/config"
	"github.com/mihavo/gct/internal/keystore"
	"github.com/redis/go-redis/v9"
)

func testKeys(t *testing.T) []keystore.Key {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generating key: %v", err)
	}
	kid, err := keystore.KeyID(&private.PublicKey)
	if err != nil {
		t.Fatalf("computing kid: %v", err)
	}
	return []keystore.Key{{Kid: kid, Key: private}}
}

func TestNewIssuerConfig(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "localhost:0"})
	t.Cleanup(func() { client.Close() })

	keys := testKeys(t)
	fullServer := config.ServerConfig{ListenAddress: "localhost", Port: 9090, EnableSsl: true, HealthProbeTimeout: 3 * time.Second}
	valid := config.IssuerConfig{Server: config.ServerConfig{ListenAddress: "localhost", Port: 9090}, TokenExpirationDelayMinutes: 60}

	tests := []struct {
		name    string
		client  *redis.Client
		cfg     config.IssuerConfig
		keys    []keystore.Key
		wantErr string
	}{
		{"valid", client, valid, keys, ""},
		{"nil redis", nil, valid, keys, "no redis instance provided"},
		{"nil keys", client, valid, nil, "no keys present for issuer"},
		{"empty keys", client, valid, []keystore.Key{}, "no keys present for issuer"},
		{"empty listen address", client, config.IssuerConfig{Server: config.ServerConfig{Port: 9090}, TokenExpirationDelayMinutes: 60}, keys, "no listen address provided"},
		{"zero value config", client, config.IssuerConfig{}, keys, "no listen address provided"},
		{"no delay", client, config.IssuerConfig{Server: config.ServerConfig{ListenAddress: "localhost", Port: 9090}}, keys, "invalid token expiration delay 0: must be at least 1 minute"},
		{"negative delay", client, config.IssuerConfig{Server: config.ServerConfig{ListenAddress: "localhost", Port: 9090}, TokenExpirationDelayMinutes: -5}, keys, "invalid token expiration delay -5: must be at least 1 minute"},
		{"smallest delay", client, config.IssuerConfig{Server: config.ServerConfig{ListenAddress: "localhost", Port: 9090}, TokenExpirationDelayMinutes: 1}, keys, ""},
		{"port zero", client, config.IssuerConfig{Server: config.ServerConfig{ListenAddress: "localhost"}, TokenExpirationDelayMinutes: 60}, keys, "invalid port 0: must be between 1 and 65535"},
		{"negative port", client, config.IssuerConfig{Server: config.ServerConfig{ListenAddress: "localhost", Port: -1}, TokenExpirationDelayMinutes: 60}, keys, "invalid port -1: must be between 1 and 65535"},
		{"port above range", client, config.IssuerConfig{Server: config.ServerConfig{ListenAddress: "localhost", Port: 65536}, TokenExpirationDelayMinutes: 60}, keys, "invalid port 65536: must be between 1 and 65535"},
		{"lowest port", client, config.IssuerConfig{Server: config.ServerConfig{ListenAddress: "localhost", Port: 1}, TokenExpirationDelayMinutes: 60}, keys, ""},
		{"highest port", client, config.IssuerConfig{Server: config.ServerConfig{ListenAddress: "localhost", Port: 65535}, TokenExpirationDelayMinutes: 60}, keys, ""},
		{"every server field", client, config.IssuerConfig{Server: fullServer, TokenExpirationDelayMinutes: 60}, keys, ""},
		{"redis is checked before the address", nil, config.IssuerConfig{}, nil, "no redis instance provided"},
		{"address is checked before the port", client, config.IssuerConfig{Server: config.ServerConfig{Port: -1}, TokenExpirationDelayMinutes: 60}, keys, "no listen address provided"},
		{"port is checked before the delay", client, config.IssuerConfig{Server: config.ServerConfig{ListenAddress: "localhost", Port: 70000}}, keys, "invalid port 70000: must be between 1 and 65535"},
		{"delay is checked before the keys", client, config.IssuerConfig{Server: config.ServerConfig{ListenAddress: "localhost", Port: 9090}}, nil, "invalid token expiration delay 0: must be at least 1 minute"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewIssuer(tt.client, tt.cfg, tt.keys)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("NewIssuer() error = %v, want %q", err, tt.wantErr)
				}
				if got != nil {
					t.Fatalf("NewIssuer() returned an issuer together with an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("NewIssuer() unexpected error: %v", err)
			}
			if got == nil || got.Server == nil || got.Server.Handler == nil {
				t.Fatalf("NewIssuer() returned an incomplete issuer: %+v", got)
			}
			if got.Config != tt.cfg {
				t.Fatalf("Config = %+v, want %+v", got.Config, tt.cfg)
			}
		})
	}
}

func TestNewIssuerAddr(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "localhost:0"})
	t.Cleanup(func() { client.Close() })

	cfg := config.IssuerConfig{Server: config.ServerConfig{ListenAddress: "0.0.0.0", Port: 9090}, TokenExpirationDelayMinutes: 60}
	got, err := NewIssuer(client, cfg, testKeys(t))
	if err != nil {
		t.Fatalf("NewIssuer() unexpected error: %v", err)
	}
	if got.Server.Addr != "0.0.0.0:9090" {
		t.Fatalf("Server.Addr = %q, want %q", got.Server.Addr, "0.0.0.0:9090")
	}
}
