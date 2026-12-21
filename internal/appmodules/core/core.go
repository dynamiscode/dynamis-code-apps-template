package core

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/currency"
	httpapicore "example.com/dynamis-code/apps-template/internal/httpapi/core"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/listviews"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	"example.com/dynamis-code/apps-template/internal/webhooks"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

type Services struct {
	Webhooks        *webhooks.Service
	Mailer          *workspaceemail.Service
	Portability     *portability.Service
	Scheduling      *scheduling.Service
	Currency        *currency.Service
	ListPreferences *listprefs.Service
	ListViews       *listviews.Service
}

func Compose(shared *base.Services) (*Services, error) {
	if shared == nil {
		return nil, errors.New("compose core: nil base services")
	}

	webhookService := webhooks.NewService(
		shared.DB, shared.Config.Database.Driver, shared.Identity,
		secretbox.New(shared.Config.Encryption.Keys, shared.Config.Encryption.Primary), shared.Jobs,
	)
	if err := shared.Jobs.Register(webhooks.JobKind, webhookService.HandleJob); err != nil {
		return nil, fmt.Errorf("register webhook job handler: %w", err)
	}
	if err := shared.Jobs.RegisterExhausted(webhooks.JobKind, webhookService.HandleExhaustedJob); err != nil {
		return nil, fmt.Errorf("register exhausted webhook job handler: %w", err)
	}

	mailer := workspaceemail.NewService(
		shared.DB, shared.Config.Database.Driver, shared.Identity,
		secretbox.New(shared.Config.Encryption.Keys, shared.Config.Encryption.Primary), shared.Mailer, shared.Logger,
	)
	mailer.SetPublicURL(shared.Config.PublicURL)
	if err := shared.Jobs.Register(jobs.EmailJobKind, jobs.EmailHandler(shared.Jobs, mailer, shared.Identity)); err != nil {
		return nil, fmt.Errorf("register email job handler: %w", err)
	}

	services := &Services{
		Webhooks: webhookService,
		Mailer:   mailer,
		Portability: portability.NewService(
			shared.DB, shared.Config.Database.Driver, shared.Identity,
			shared.Config.Data.ExportMaxRecords, shared.Config.Data.ExportMaxBytes, nil,
		),
		Scheduling:      scheduling.NewService(shared.DB, shared.Identity),
		Currency:        currency.NewService(shared.DB, shared.Identity),
		ListPreferences: listprefs.NewService(shared.DB, shared.Config.Database.Driver, shared.Identity),
		ListViews:       listviews.NewService(shared.DB, shared.Config.Database.Driver, shared.Identity),
	}
	services.Portability.AddSource(services.Currency)
	services.Portability.AddSource(services.Mailer)
	// Routes invitations through each workspace's SMTP and account email through the instance sender.
	if err := httpapicore.Register(shared.Router, shared.Identity, webhookService, services.Scheduling, services.Portability, services.Mailer); err != nil {
		return nil, fmt.Errorf("register Core HTTP routes: %w", err)
	}
	if err := shared.RegisterWorker(managedInvitationCleanup(shared.Identity, shared.Logger)); err != nil {
		return nil, fmt.Errorf("register managed invitation cleanup worker: %w", err)
	}
	return services, nil
}

func managedInvitationCleanup(service *identity.Service, logger *slog.Logger) base.Worker {
	return func(ctx context.Context) {
		for {
			delay := time.Minute
			if err := service.CleanupExpiredManagedWorkspaceInvitations(ctx); err != nil {
				if ctx.Err() == nil {
					logger.ErrorContext(ctx, "clean expired managed workspace invitations", "error", err)
				}
			} else if next, err := service.NextManagedWorkspaceCredentialExpiry(ctx); err != nil {
				if ctx.Err() == nil {
					logger.ErrorContext(ctx, "find next managed invitation expiry", "error", err)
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
	}
}
