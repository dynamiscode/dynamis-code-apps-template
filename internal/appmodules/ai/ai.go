package ai

import (
	"context"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/assistant"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

type Services struct {
	Settings  *workspaceai.Service
	Assistant *assistant.Service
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
	if err := shared.RegisterWorker(assistantRetentionWorker(shared, assistantService)); err != nil {
		return nil, err
	}
	return &Services{Settings: settings, Assistant: assistantService}, nil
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
