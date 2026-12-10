package root

import (
	"context"

	"example.com/dynamis-code/apps-template/internal/bootstrap"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type App = bootstrap.App

func New(ctx context.Context, cfg config.RootConfig) (*App, error) {
	return bootstrap.New(ctx, cfg.Config, Plan(cfg))
}
