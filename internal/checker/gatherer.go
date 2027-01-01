package checker

import (
	"context"
	"log/slog"
	"time"
)

func (c *Checker) GatherAndPresent(ctx context.Context) {

	results := make(map[string]Result, len(c.Config.Targets))
	failures := make(map[string]int, len(c.Config.Targets))
	states := make(map[string]healthState, len(c.Config.Targets))
	table := newTableWriter(c.Out)
	c.startHistory(ctx)
	present := func() {
		rows := make([]Result, 0, len(c.Config.Targets))
		for _, target := range c.Config.Targets {
			row, ok := results[target.Name]
			if !ok {
				row = Result{
					targetName:     target.Name,
					expectedStatus: target.ExpectedStatus,
					outcome:        OutcomePending,
				}
			}
			rows = append(rows, row)
		}

		if err := table.render(rows); err != nil {
			slog.Error("rendering results", "error", err)
		}
	}

	ticker := time.NewTicker(c.Config.Interval)
	defer ticker.Stop()
	defer c.history.wait()
	defer func() {
		if c.gaveUp.Load() {
			return
		}
		table.lastLines = 0
		present()
	}()
	defer close(c.busy)
	defer func() { c.history.stop(c.now()) }()

	for {
		select {
		case <-ctx.Done():
			slog.Info("Shutting down gatherer:")
			return
		case result, ok := <-c.results:
			if !ok {
				slog.Info("Shutting down gatherer, results channel closed")
				return
			}
			if ctx.Err() == nil {
				failed, state := 0, healthHealthy
				if result.outcome != OutcomeOK {
					failed, state = failures[result.targetName]+1, states[result.targetName]
					if failed >= c.Config.FailureThreshold {
						state = healthUnhealthy
					}
				}
				now := c.now()
				if c.history.record(now, result.targetName, state, result.outcome) {
					results[result.targetName] = result
					failures[result.targetName] = failed
					if state != "" {
						states[result.targetName] = state
					}
					c.health.Store(newHealthSnapshot(c.Config, states, results, failures, now))
				}
			}
			select {
			case c.busy <- result.targetName:
			case <-ctx.Done():
				slog.Info("Shutting down gatherer:")
				return
			}
		case <-ticker.C:
			if ctx.Err() == nil {
				present()
			}
		}
	}

}
