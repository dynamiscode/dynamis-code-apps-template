package files

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestComposeHonorsCanceledStartupContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := Compose(&base.Services{Context: ctx}, config.FilesConfig{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Compose error = %v, want context.Canceled", err)
	}
}
