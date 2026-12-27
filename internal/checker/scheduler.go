package checker

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

func (c *Checker) Schedule(ctx context.Context) {
	defer slog.Info("Shutting down scheduler...")
	ticker := time.NewTicker(c.Config.Interval)
	defer ticker.Stop()
	busy := map[string]struct{}{}
	var workers, gatherer sync.WaitGroup
	gatherer.Go(func() { c.GatherAndPresent(ctx) })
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
