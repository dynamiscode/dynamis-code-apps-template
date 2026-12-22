package files

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	appfiles "example.com/dynamis-code/apps-template/internal/files"
	httpfiles "example.com/dynamis-code/apps-template/internal/httpapi/files"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type Services struct {
	Files *appfiles.Service
}

func Compose(shared *base.Services, cfg config.FilesConfig) (*Services, error) {
	if shared == nil {
		return nil, fmt.Errorf("compose files: nil base services")
	}
	if shared.Context == nil {
		return nil, fmt.Errorf("compose files: missing startup context")
	}
	if err := shared.Context.Err(); err != nil {
		return nil, fmt.Errorf("compose files: %w", err)
	}

	storage := cfg.Storage
	if storage.Driver == config.StorageLocal {
		storage.S3Prefix = ""
	}
	store, err := appfiles.NewStore(shared.Context, storage, shared.Logger)
	if err != nil {
		return nil, fmt.Errorf("compose files storage: %w", err)
	}
	service := appfiles.NewService(
		shared.DB,
		shared.Config.Database.Driver,
		shared.Identity,
		store,
		storage.MaxObjectBytes,
		storage.MaxWorkspaceBytes,
		storage.SignedURLTTL,
		storage.S3Prefix,
	)
	services := &Services{Files: service}

	if err := shared.RegisterWorker(fileCleanupWorker(service, shared.Logger)); err != nil {
		return nil, err
	}
	if err := httpfiles.Register(shared.Router, service); err != nil {
		return nil, fmt.Errorf("compose files HTTP: %w", err)
	}
	shared.Router.SetFileHandling(storage.MaxObjectBytes, storage.BrowserOrigin())
	return services, nil
}

func fileCleanupWorker(service *appfiles.Service, logger *slog.Logger) base.Worker {
	return func(ctx context.Context) {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			if _, err := service.CleanupScheduledFiles(ctx, time.Now().Add(-appfiles.UploadLeaseDuration)); err != nil && ctx.Err() == nil {
				logger.ErrorContext(ctx, "clean interrupted file uploads", "error", err)
			}
			if service.S3ReconciliationSupported() {
				if err := service.ReconcileConfirmedS3(ctx); err != nil && ctx.Err() == nil {
					logger.ErrorContext(ctx, "verify retained S3 object", "error", err)
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}
}
