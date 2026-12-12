package bootstrap

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestNewRejectsCanceledContextBeforeComposition(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	composed := false
	_, err = New(ctx, cfg.Config, Plan{Compose: func(*base.Services) error {
		composed = true
		return nil
	}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("New() error = %v, want context.Canceled", err)
	}
	if composed {
		t.Fatal("New() composed modules with a canceled context")
	}
}
