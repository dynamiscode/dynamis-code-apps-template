package ai

import (
	"errors"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

type Services struct {
	Settings *workspaceai.Service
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
	return &Services{Settings: settings}, nil
}
