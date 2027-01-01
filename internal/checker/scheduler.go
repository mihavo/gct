package checker

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const (
	outputTimeout  = 2 * time.Second
	logGracePeriod = 250 * time.Millisecond
)

func (c *Checker) Schedule(ctx context.Context) {
	gathered := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.schedule(ctx, gathered)
	}()

	select {
	case <-done:
		return
	case <-ctx.Done():
	}

	timeout := time.NewTimer(outputTimeout)
	defer timeout.Stop()
	select {
	case <-done:
		return
	case <-timeout.C:
	}

	c.gaveUp.Store(true)
	select {
	case <-gathered:
	default:
		logGivingUp()
	}
}

func logGivingUp() {
	logWithGracePeriod(func() {
		slog.Warn("giving up on the last table, the output is blocked", "waited", outputTimeout)
	})
}

func logWithGracePeriod(log func()) {
	logged := make(chan struct{})
	go func() {
		defer close(logged)
		log()
	}()

	select {
	case <-logged:
	case <-time.After(logGracePeriod):
	}
}

func (c *Checker) schedule(ctx context.Context, gathered chan<- struct{}) {
	defer slog.Info("Shutting down scheduler...")
	ticker := time.NewTicker(c.Config.Interval)
	defer ticker.Stop()
	busy := map[string]struct{}{}
	var workers, gatherer sync.WaitGroup
	gatherer.Go(func() {
		defer close(gathered)
		c.GatherAndPresent(ctx)
	})
	for i := 0; i < c.Config.Workers; i++ {
		workers.Go(func() {
			c.Check(ctx)
		})
	}
	defer gatherer.Wait()
	defer close(c.results)
	defer workers.Wait()
	defer close(c.targets)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for i := 0; i < len(c.Config.Targets); i++ {
				if _, ok := busy[c.Config.Targets[i].Name]; ok {
					continue
				}
				select {
				case c.targets <- c.Config.Targets[i]:
					busy[c.Config.Targets[i].Name] = struct{}{}
				case target, ok := <-c.busy:
					if !ok {
						return
					}
					//got notified by gatherer that a target is unblockd, worker no longer busy
					delete(busy, target)
					i--
					continue
				case <-ctx.Done():
					return
				}
			}
		case target, ok := <-c.busy:
			if !ok {
				return
			}
			delete(busy, target)
		}
	}
}
