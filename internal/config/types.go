package config

import "time"

type GateConfig struct {
	Server                     ServerConfig   `yaml:"server"`
	Limiter                    LimiterConfig  `yaml:"limiter"`
	JWKSRefreshIntervalMinutes int            `yaml:"jwks_refresh_interval_minutes"`
	IssuerURL                  string         `yaml:"issuer_url"`
	CheckerURL                 string         `yaml:"checker_url"`
	HealthPollInterval         time.Duration  `yaml:"health_poll_interval"`
	Routes                     []RoutesConfig `yaml:"routes"`
	StatusServer               *ServerConfig  `yaml:"status_server"`
}

type IssuerConfig struct {
	Server                      ServerConfig `yaml:"server"`
	TokenExpirationDelayMinutes int          `yaml:"token_expiration_delay_minutes"`
}

type ServerConfig struct {
	ListenAddress      string        `yaml:"listen_address"`
	Port               int           `yaml:"port"`
	EnableSsl          bool          `yaml:"enable_ssl"`
	HealthProbeTimeout time.Duration `yaml:"health_probe_timeout"`
}

type RoutesConfig struct {
	Name                         string        `yaml:"name"`
	Prefix                       string        `yaml:"prefix"`
	Location                     string        `yaml:"location"`
	ProxyUpstreamTimeout         time.Duration `yaml:"proxy_upstream_timeout"`
	ProxyRetryAttempts           int           `yaml:"proxy_retry_attempts"`
	ProxyRetryBaseDelay          time.Duration `yaml:"proxy_retry_base_delay"`
	ProxyBreakerFailureThreshold int           `yaml:"proxy_breaker_failure_threshold"`
	ProxyBreakerOpenDuration     time.Duration `yaml:"proxy_breaker_open_duration"`
}

type LimiterConfig struct {
	BucketSize int        `yaml:"bucket_size"`
	RefillRate RefillRate `yaml:"refill_rate"`
}

type RefillRate struct {
	Tokens int           `yaml:"tokens"`
	Per    time.Duration `yaml:"per"`
}

type CheckerConfig struct {
	Server           ServerConfig   `yaml:"server"`
	Interval         time.Duration  `yaml:"interval"`
	Timeout          time.Duration  `yaml:"timeout"`
	Workers          int            `yaml:"workers"`
	FailureThreshold int            `yaml:"failure_threshold"`
	History          HistoryConfig  `yaml:"history"`
	Targets          []TargetConfig `yaml:"targets"`
}

type HistoryConfig struct {
	Path          string `yaml:"path"`
	RetentionDays int    `yaml:"retention_days"`
}

type TargetConfig struct {
	Name           string `yaml:"name"`
	URL            string `yaml:"url"`
	ExpectedStatus int    `yaml:"expected_status"`
}

type TailerConfig struct {
	Sources []SourceConfig `yaml:"sources"`
	Out     string         `yaml:"out"`
	Server  *ServerConfig  `yaml:"server"`
}

type SourceConfig struct {
	Name string `yaml:"name"`
	Path string `yaml:"path"`
}
