package gate

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
	"unsafe"
)

type settableClock struct {
	start   time.Time
	passed  time.Duration
	shifted int64
}

func (c *settableClock) now() time.Time {
	return shiftWallClock(c.start.Add(c.passed), c.shifted)
}

func shiftWallClock(t time.Time, seconds int64) time.Time {
	const nanosecondBits = 30
	wall := (*uint64)(unsafe.Pointer(&t))
	*wall += uint64(seconds) << nanosecondBits
	return t
}

func newSettableClock(t *testing.T) *settableClock {
	t.Helper()
	c := &settableClock{start: time.Now()}
	for _, seconds := range []int64{-3600, 3600} {
		shifted := shiftWallClock(c.start, seconds)
		if shifted.Sub(c.start) != 0 || shifted.Round(0).Sub(c.start.Round(0)) != time.Duration(seconds)*time.Second {
			t.Fatalf("shifting %v by %d s gives %v", c.start, seconds, shifted)
		}
	}
	return c
}

func newClockedStatus(t *testing.T, openDuration time.Duration) (*statusFixture, *settableClock, *scriptedRoundTripper) {
	t.Helper()
	captureDefaultLog(t)
	route := plainRoute("orders")
	route.ProxyBreakerFailureThreshold, route.ProxyBreakerOpenDuration = 1, openDuration
	f := newStatusFixture(t, "http://checker", limiterConfig(1, 1, time.Second), route)
	c := newSettableClock(t)
	f.health.now = c.now
	routeBreaker(t, f.table, "orders").now = c.now
	return f, c, scriptRoute(t, f.table, "orders", stepStatus(http.StatusServiceUnavailable))
}

func checkOpenFor(t *testing.T, f *statusFixture, c *settableClock, openFor time.Duration, handling requestHandling, reason turnedAwayReason) {
	t.Helper()
	var got statusResponse
	if err := json.Unmarshal([]byte(statusBody(t, f.status)), &got); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	if want := c.now().Round(0); !got.Now.Equal(want) {
		t.Errorf("now = %v, want %v", got.Now, want)
	}
	route := got.Routes[0]
	if route.Breaker.State != "open" || route.Breaker.OpenedAt == nil {
		t.Fatalf("breaker = %+v, want open", route.Breaker)
	}
	if shown := got.Now.Sub(*route.Breaker.OpenedAt); shown != openFor {
		t.Errorf("the answer shows %v since the breaker opened, want %v", shown, openFor)
	}
	if route.Handling != handling || route.Reason != reason {
		t.Errorf("handling %q and reason %q after %v, want %q and %q", route.Handling, route.Reason, openFor, handling, reason)
	}
}

func TestStatusFitsTogetherAfterTheSystemClockIsSet(t *testing.T) {
	for _, openDuration := range []time.Duration{breakerTestOpen, 1500*time.Microsecond + time.Nanosecond} {
		for _, seconds := range []int64{0, -1, 1, -3600, 3600, -86400 * 365, 86400 * 365} {
			for _, openFor := range []time.Duration{0, 1, openDuration / 3, openDuration - 1, openDuration, openDuration + 1, 1000 * openDuration} {
				t.Run(fmt.Sprintf("open %v, clock set by %d s after %v", openDuration, seconds, openFor), func(t *testing.T) {
					f, c, upstream := newClockedStatus(t, openDuration)
					breakerGet(f.client, "/orders")
					c.passed = openFor
					c.shifted = seconds

					handling, reason, calls := handlingTurnedAway, reasonBreakerOpen, 1
					if openFor >= openDuration {
						handling, reason, calls = handlingReadyToTest, "", 2
					}
					checkOpenFor(t, f, c, openFor, handling, reason)
					breakerGet(f.client, "/orders")
					if got := upstream.callCount(); got != calls {
						t.Fatalf("%d calls to the upstream, want %d after %q", got, calls, handling)
					}
				})
			}
		}
	}
}

func TestStatusShowsTheLatestOpeningOfABreaker(t *testing.T) {
	for _, seconds := range []int64{0, -3600, 3600} {
		t.Run(fmt.Sprintf("clock set by %d s", seconds), func(t *testing.T) {
			f, c, upstream := newClockedStatus(t, breakerTestOpen)
			breakerGet(f.client, "/orders")
			c.passed = 10 * time.Second
			checkOpenFor(t, f, c, 10*time.Second, handlingTurnedAway, reasonBreakerOpen)

			c.passed = breakerTestOpen
			breakerGet(f.client, "/orders")
			checkOpenFor(t, f, c, 0, handlingTurnedAway, reasonBreakerOpen)
			c.shifted = seconds
			c.passed += 5 * time.Second
			checkOpenFor(t, f, c, 5*time.Second, handlingTurnedAway, reasonBreakerOpen)
			c.passed += breakerTestOpen - 5*time.Second
			checkOpenFor(t, f, c, breakerTestOpen, handlingReadyToTest, "")
			if got := upstream.callCount(); got != 2 {
				t.Fatalf("%d calls to the upstream, want 2", got)
			}
		})
	}
}

func TestCheckerStaysFreshWhenTheSystemClockIsSet(t *testing.T) {
	f, c, _ := newClockedStatus(t, breakerTestOpen)
	f.report(t, healthBody("orders", "unhealthy"))
	for _, seconds := range []int64{-3600, 3600} {
		c.shifted = seconds
		for _, step := range []struct {
			passed  time.Duration
			checker checkerState
			want    int
		}{
			{3*statusTestInterval - 1, checkerFresh, http.StatusServiceUnavailable},
			{3 * statusTestInterval, checkerLost, http.StatusOK},
		} {
			c.passed = step.passed
			var got statusResponse
			if err := json.Unmarshal([]byte(statusBody(t, f.status)), &got); err != nil {
				t.Fatalf("decoding: %v", err)
			}
			if got.Checker != step.checker {
				t.Errorf("clock set by %d s, %v after the answer: checker %q, want %q", seconds, step.passed, got.Checker, step.checker)
			}
			scriptRoute(t, f.table, "orders", stepStatus(http.StatusOK))
			if rec := breakerGet(f.client, "/orders"); rec.Code != step.want {
				t.Errorf("clock set by %d s, %v after the answer: client got %d, want %d", seconds, step.passed, rec.Code, step.want)
			}
		}
	}
}
