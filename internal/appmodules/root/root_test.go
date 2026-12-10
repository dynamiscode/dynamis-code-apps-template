package root

import (
	"context"

	"example.com/dynamis-code/apps-template/internal/bootstrap"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type App = bootstrap.App

func New(ctx context.Context, cfg config.Config) (*App, error) {
	return bootstrap.New(ctx, cfg, Plan())
}
