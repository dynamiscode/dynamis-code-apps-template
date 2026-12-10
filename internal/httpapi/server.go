package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func Wrap(next http.Handler, cfg config.HTTP, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return middleware(next, cfg, newRateLimiter(cfg.RequestsPerMinute, cfg.AuthRequestsPerMin), logger)
}

func NewServer(cfg config.HTTP, handler http.Handler) *http.Server {
	return &http.Server{
		Addr: cfg.Address, Handler: handler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    cfg.MaxHeaderBytes,
	}
}
