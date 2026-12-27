package checker

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync/atomic"
	"time"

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

	names := make(map[string]struct{}, len(config.Targets))
	for _, target := range config.Targets {
		if _, ok := names[target.Name]; ok {
			return nil, fmt.Errorf("duplicate target name %q", target.Name)
		}
		names[target.Name] = struct{}{}
	}

	transport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("http.DefaultTransport is %T, want *http.Transport", http.DefaultTransport)
	}
	transport = transport.Clone()
	transport.DisableKeepAlives = true
	transport.Protocols = new(http.Protocols)
	transport.Protocols.SetHTTP1(true)

	c := &Checker{
		Config:  config,
		Out:     os.Stdout,
		client:  &http.Client{Transport: transport},
		targets: make(chan Target),
		results: make(chan Result),
		busy:    make(chan string),
		now:     time.Now,
	}
	c.health.Store(newHealthSnapshot(config, nil, c.now()))

	if config.Server.Port != 0 {
		c.Server = c.newServer()
	}

	return c, nil
}
