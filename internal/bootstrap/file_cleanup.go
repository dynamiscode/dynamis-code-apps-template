package bootstrap

import (
	"context"
	"log/slog"
	"time"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
)

func startFileCleanup(parent context.Context, service *appfiles.Service) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			if _, err := service.CleanupScheduledFiles(ctx, time.Now().Add(-appfiles.UploadLeaseDuration)); err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "clean interrupted file uploads", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	s3Done := make(chan struct{})
	go func() {
		defer close(s3Done)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			if err := service.ReconcileConfirmedS3(ctx); err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "verify retained S3 object", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() { cancel(); <-done; <-s3Done }
}
