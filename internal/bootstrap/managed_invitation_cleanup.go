package bootstrap

import (
	"context"
	"log/slog"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type managedInvitationCleanupOptions struct {
	now  func() time.Time
	wait func(context.Context, time.Duration) bool
}

func waitForManagedInvitationCleanup(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func startManagedInvitationCleanup(parent context.Context, service *identity.Service, options ...managedInvitationCleanupOptions) func() {
	opts := managedInvitationCleanupOptions{now: time.Now, wait: waitForManagedInvitationCleanup}
	if len(options) > 0 {
		if options[0].now != nil {
			opts.now = options[0].now
		}
		if options[0].wait != nil {
			opts.wait = options[0].wait
		}
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			delay := time.Minute
			if err := service.CleanupExpiredManagedWorkspaceInvitations(ctx); err != nil {
				if ctx.Err() == nil {
					slog.ErrorContext(ctx, "clean expired managed workspace invitations", "error", err)
				}
			} else if next, err := service.NextManagedWorkspaceCredentialExpiry(ctx); err != nil {
				if ctx.Err() == nil {
					slog.ErrorContext(ctx, "find next managed invitation expiry", "error", err)
				}
			} else if !next.IsZero() {
				if remaining := next.Sub(opts.now()); remaining < delay {
					delay = max(0, remaining)
				}
			}
			if !opts.wait(ctx, delay) {
				return
			}
		}
	}()
	return func() { cancel(); <-done }
}
