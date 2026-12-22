package ai

import (
	"context"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/aicatalog"
	"example.com/dynamis-code/apps-template/internal/aiproviders"
	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/assistant"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

type Services struct {
	Settings  *workspaceai.Service
	Assistant *assistant.Service
	Providers *aiproviders.Service
	Catalog   *aicatalog.Service
}

func Compose(shared *base.Services, cfg config.AIConfig) (*Services, error) {
	if shared == nil {
		return nil, errors.New("compose AI: nil base services")
	}
	settings := workspaceai.NewService(
		shared.DB, shared.Config.Database.Driver, shared.Identity,
		secretbox.New(shared.Config.Encryption.Keys, shared.Config.Encryption.Primary),
		cfg.ActivationVerified,
	)
	var dispatcher assistant.Dispatcher
	if cfg.AssistantWorkerURL != "" && cfg.WorkerServiceCredential != "" {
		dispatcher = assistant.NewHTTPDispatcher(cfg.AssistantWorkerURL, cfg.WorkerServiceCredential)
	}
	assistantService := assistant.NewService(
		shared.DB, shared.Config.Database.Driver, shared.Identity, settings,
		assistant.WithDispatcher(dispatcher),
		assistant.WithRestoreReplay(cfg.RestoreReplayRequired, cfg.RestoreReplayToken),
	)
	settings.SetPolicyEffects(assistantService)
	secrets := secretbox.New(shared.Config.Encryption.Keys, shared.Config.Encryption.Primary)
	providers := aiproviders.New(shared.DB, shared.Config.Database.Driver, secrets, nil, nil)
	providers.SetPrivacyEffects(settings.InvalidateProviderPrivacyForConnection, settings.CancelProviderPrivacyRuns)
	catalog := aicatalog.New(shared.DB, shared.Config.Database.Driver, aicatalog.Options{})
	catalog.SetPrivacyEffects(settings.InvalidateProviderPrivacyForConnection, settings.CancelProviderPrivacyRuns)
	if err := shared.RegisterWorker(assistantRetentionWorker(shared, assistantService)); err != nil {
		return nil, err
	}
	if err := shared.RegisterWorker(catalogWorker(shared, catalog)); err != nil {
		return nil, err
	}
	return &Services{Settings: settings, Assistant: assistantService, Providers: providers, Catalog: catalog}, nil
}

func catalogWorker(shared *base.Services, catalog *aicatalog.Service) base.Worker {
	return func(ctx context.Context) {
		if err := catalog.Start(ctx); err != nil && ctx.Err() == nil {
			shared.Logger.ErrorContext(ctx, "start model catalog sync", "error", err)
		}
	}
}

func assistantRetentionWorker(shared *base.Services, service *assistant.Service) base.Worker {
	return func(ctx context.Context) {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			if ctx.Err() != nil {
				return
			}
			if _, err := service.ReconcileRetention(ctx); err != nil && ctx.Err() == nil {
				shared.Logger.ErrorContext(ctx, "reconcile assistant retention", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}
}
