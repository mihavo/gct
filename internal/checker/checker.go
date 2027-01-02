package checker

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mihavo/gct/internal/config"
)

type Checker struct {
	Config  config.CheckerConfig
	Out     io.Writer
	Server  *http.Server
	client  *http.Client
	targets chan Target
	results chan Result
	busy    chan string
	health  atomic.Pointer[healthSnapshot]
	gaveUp  atomic.Bool
	history *history
	now     func() time.Time
}

type Target = config.TargetConfig

type Result struct {
	statusCode     int
	duration       time.Duration
	targetName     string
	errorData      error
	expectedStatus int
	outcome        Outcome
	endedAt        time.Time
}

type Outcome int

const (
	OutcomeUnknownError Outcome = iota
	OutcomeOK
	OutcomeFail
	OutcomeTimeout
	OutcomeUnreachable
	OutcomeInvalid
	OutcomePending
)

func NewChecker(cfg config.CheckerConfig) (*Checker, error) {

	if len(cfg.Targets) == 0 {
		return nil, errors.New("no targets defined")
	}

	if cfg.Workers <= 0 {
		return nil, errors.New("no workers amount defined")
	}

	if cfg.Interval <= 0 {
		return nil, errors.New("interval must be positive")
	}

	if cfg.Timeout <= 0 {
		return nil, errors.New("timeout must be positive")
	}

	if cfg.FailureThreshold < 0 {
		return nil, errors.New("failure_threshold must not be negative")
	}

	if cfg.FailureThreshold == 0 {
		cfg.FailureThreshold = defaultFailureThreshold
	}

	if cfg.History.RetentionDays < 0 {
		return nil, errors.New("history.retention_days must not be negative")
	}

	if cfg.History.RetentionDays == 0 {
		cfg.History.RetentionDays = defaultRetentionDays
	}

	if cfg.History.Path == "" {
		cfg.History.Path = defaultHistoryPath
	}

	names := make(map[string]struct{}, len(cfg.Targets))
	for i, target := range cfg.Targets {
		if target.Name == "" {
			return nil, fmt.Errorf("target %d: name must not be empty", i+1)
		}
		if strings.ContainsFunc(target.Name, unicode.IsControl) {
			return nil, fmt.Errorf("target %d: name %q must not contain control characters", i+1, target.Name)
		}
		if !utf8.ValidString(target.Name) {
			return nil, fmt.Errorf("target %d: name %q must be valid UTF-8", i+1, target.Name)
		}
		if _, ok := names[target.Name]; ok {
			return nil, fmt.Errorf("duplicate target name %q", target.Name)
		}
		names[target.Name] = struct{}{}
	}

	transport := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second,
		DisableKeepAlives:   true,
	}

	c := &Checker{
		Config:  cfg,
		Out:     os.Stdout,
		client:  &http.Client{Transport: transport},
		targets: make(chan Target),
		results: make(chan Result),
		busy:    make(chan string),
		now:     time.Now,
		history: newHistory(),
	}
	c.health.Store(newHealthSnapshot(cfg, nil, nil, nil, c.now()))

	if cfg.Server.Port != 0 {
		c.Server = c.newServer()
	}

	return c, nil
}
