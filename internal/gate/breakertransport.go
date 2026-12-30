package gate

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"
)

var errBreakerOpen = errors.New("circuit breaker is open")

type breakerTransport struct {
	next    http.RoundTripper
	breaker *breaker
}

func (bt *breakerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	ticket, ok := bt.breaker.Allow()
	if !ok {
		if r.Body != nil {
			r.Body.Close()
		}
		return nil, errBreakerOpen
	}
	var result Result
	defer func() {
		bt.breaker.Report(ticket, result)
	}()
	res, err := bt.next.RoundTrip(r)
	result = breakerResult(r, res, err)
	return res, err
}

func breakerResult(r *http.Request, res *http.Response, err error) Result {
	if errors.Is(err, errSwitchingProtocols) {
		return ResultSuccess
	}
	if err != nil || res == nil {
		if errors.Is(r.Context().Err(), context.Canceled) {
			return ResultIgnored
		}
		return ResultFailure
	}
	if res.StatusCode == http.StatusServiceUnavailable {
		return ResultFailure
	}
	return ResultSuccess
}

func logBreakerChange(route string) func(from, to breakerState) {
	return func(from, to breakerState) {
		level := slog.LevelInfo
		if to == stateOpen {
			level = slog.LevelWarn
		}
		slog.Default().Log(context.Background(), level, "circuit breaker state changed", "route", route, "from", from.String(), "to", to.String())
	}
}

func retryAfterSeconds(d time.Duration) string {
	seconds := d / time.Second
	if d%time.Second != 0 {
		seconds++
	}
	return strconv.FormatInt(int64(seconds), 10)
}
