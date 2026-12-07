package bootstrap

import (
	"context"
	"log/slog"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func startManagedInvitationCleanup(parent context.Context, service *identity.Service) func() {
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
			} else if !next.IsZero() && time.Until(next) < delay {
				delay = max(0, time.Until(next))
			}
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}()
	return func() { cancel(); <-done }
}
