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

func NewChecker(config config.CheckerConfig) (*Checker, error) {

	if len(config.Targets) == 0 {
		return nil, errors.New("No targets defined")
	}

	if config.Workers <= 0 {
		return nil, errors.New("No workers amount defined")
	}

	if config.Interval <= 0 {
		return nil, errors.New("interval must be positive")
	}

	if config.Timeout <= 0 {
		return nil, errors.New("timeout must be positive")
	}

	if config.FailureThreshold < 0 {
		return nil, errors.New("failure_threshold must not be negative")
	}

	if config.FailureThreshold == 0 {
		config.FailureThreshold = defaultFailureThreshold
	}

	if config.History.RetentionDays < 0 {
		return nil, errors.New("history.retention_days must not be negative")
	}

	if config.History.RetentionDays == 0 {
		config.History.RetentionDays = defaultRetentionDays
	}

	if config.History.Path == "" {
		config.History.Path = defaultHistoryPath
	}

	names := make(map[string]struct{}, len(config.Targets))
	for i, target := range config.Targets {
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
		Config:  config,
		Out:     os.Stdout,
		client:  &http.Client{Transport: transport},
		targets: make(chan Target),
		results: make(chan Result),
		busy:    make(chan string),
		now:     time.Now,
		history: newHistory(),
	}
	c.health.Store(newHealthSnapshot(config, nil, nil, nil, c.now()))

	if config.Server.Port != 0 {
		c.Server = c.newServer()
	}

	return c, nil
}
