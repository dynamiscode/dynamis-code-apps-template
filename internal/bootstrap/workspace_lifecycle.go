package bootstrap

import (
	"context"
	"log/slog"
	"time"
)

func startWorkspaceLifecycle(parent context.Context, deleteScheduled, warnExpiring, beginCleanup, cleanup, finalize func(context.Context) error, interval time.Duration) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			for _, task := range []struct {
				name string
				run  func(context.Context) error
			}{
				{"process scheduled workspace deletions", deleteScheduled},
				{"warn expiring workspace recoveries", warnExpiring},
				{"begin expired workspace cleanup", beginCleanup},
				{"clean deleted workspaces", cleanup},
				{"finalize expired workspace cleanup", finalize},
			} {
				if task.run == nil {
					continue
				}
				if ctx.Err() != nil {
					return
				}
				if err := task.run(ctx); err != nil && ctx.Err() == nil {
					slog.ErrorContext(ctx, task.name, "error", err)
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() { cancel(); <-done }
}
