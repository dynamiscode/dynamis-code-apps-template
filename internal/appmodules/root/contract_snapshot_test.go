package root

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/bootstrap"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/usecases/contractgen"
)

func TestComposedContractsMatchSnapshots(t *testing.T) {
	t.Setenv("USECASE_EXPOSURE_JSON", "")
	t.Setenv("USECASE_EXPOSURE_FILE", "")
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns = 1
	cfg.Database.MaxIdleConns = 1
	cfg.Storage.LocalPath = t.TempDir()
	capture := &composedUseCaseCapture{}
	ctx := context.WithValue(context.Background(), composedUseCaseCaptureKey{}, capture)
	app, err := bootstrap.New(ctx, cfg.Config, Plan(cfg))
	if err != nil {
		t.Fatalf("compose application: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	if capture.Registry == nil {
		t.Fatal("root composition did not capture the use-case registry")
	}
	if got, want := len(capture.Registry.Permissions()), len(identity.PermissionDeclarations()); got != want {
		t.Errorf("composed permission catalog = %d permissions, want %d declared", got, want)
	}
	if got, want := len(capture.Registry.RoleCatalog()), len(identity.GrantablePermissionDeclarations()); got != want {
		t.Errorf("composed role catalog = %d entries, want %d grantable", got, want)
	}
	artifacts, err := contractgen.GenerateArtifacts(capture.Registry, capture.Exposure)
	if err != nil {
		t.Fatalf("generate composed contracts: %v", err)
	}
	dir := filepath.Join("testdata", "contracts")
	if os.Getenv("UPDATE_CONTRACT_SNAPSHOTS") == "1" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, file := range artifacts.Files() {
			if err := os.WriteFile(filepath.Join(dir, file.Name), file.Content, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, file := range artifacts.Files() {
		want, err := os.ReadFile(filepath.Join(dir, file.Name))
		if errors.Is(err, os.ErrNotExist) {
			t.Fatalf("composed contract snapshot %s is missing; run UPDATE_CONTRACT_SNAPSHOTS=1 go test ./internal/appmodules/root -run TestComposedContractsMatchSnapshots", file.Name)
		}
		if err != nil {
			t.Fatal(err)
		}
		if string(want) != string(file.Content) {
			t.Errorf("%s drifted from the composed registry contract\n%s", file.Name, firstContractDifference(string(want), string(file.Content)))
		}
	}
}

func firstContractDifference(want, got string) string {
	wantLines := strings.Split(want, "\n")
	gotLines := strings.Split(got, "\n")
	limit := min(len(wantLines), len(gotLines))
	for index := range limit {
		if wantLines[index] != gotLines[index] {
			return "line " + strconv.Itoa(index+1) + ":\n- " + wantLines[index] + "\n+ " + gotLines[index]
		}
	}
	if len(wantLines) != len(gotLines) {
		return "line count differs: snapshot " + strconv.Itoa(len(wantLines)) + ", generated " + strconv.Itoa(len(gotLines))
	}
	return "content differs"
}
