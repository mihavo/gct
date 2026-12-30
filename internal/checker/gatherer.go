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
	defer func() {
		if c.gaveUp.Load() {
			return
		}
		table.lastLines = 0
		present()
	}()
	defer close(c.busy)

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
				results[result.targetName] = result
				if result.outcome == OutcomeOK {
					failures[result.targetName] = 0
					states[result.targetName] = healthHealthy
				} else {
					failures[result.targetName]++
					if failures[result.targetName] >= c.Config.FailureThreshold {
						states[result.targetName] = healthUnhealthy
					}
				}
				c.health.Store(newHealthSnapshot(c.Config, states, results, failures, c.now()))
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
