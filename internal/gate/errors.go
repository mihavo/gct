package gate

import "errors"

var (
	ErrRateLimited     = errors.New("Too many requests, try again later")
	ErrRetriesExceeded = errors.New("Too many retries for rate limiting")

	errSwitchingProtocols = errors.New("upstream answered 101 Switching Protocols, but the gate doesn't support protocol upgrades")
)
