package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGeneratedMigrationStreams(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	repo := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	source := t.TempDir()
	const database = "internal/platform/database/"
	files := []string{
		database + "migrate.go",
		database + "migration_identity.go",
		database + "migration_reviews.json",
		database + "migrations/template_20200101000103_2a1c66a9-5f36-442c-8849-387cf5ca964b_workspace_currencies.sql",
		database + "migrations/template_20200101000022_7d1ad34f-e1f3-47a1-8e7a-5df7ff3d41a2_clients.sql",
		database + "migrations/template_20200101000014_14a7899d-32f3-4281-b572-b8b1f4040613_files.sql",
		database + "migrations/template_20200101000040_90700a5c-1541-42b5-b18d-7be054e90bb7_catalog.sql",
		database + "migrations/template_20200101000057_cb3f0c0c-154c-45a7-8e85-ba634ef71ba9_transactions.sql",
	}
	for _, path := range files {
		content, err := os.ReadFile(filepath.Join(repo, path))
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(source, path)
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	streams := map[string]string{
		database + "migrations/template_20260101000000_11111111-1111-4111-8111-111111111111_example.sql": "SELECT 1;\n",
		database + "migrations/company_20260101000000_22222222-2222-4222-8222-222222222222_example.sql":  "SELECT 2;\n",
	}
	for path, content := range streams {
		if err := os.WriteFile(filepath.Join(source, path), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for _, enabled := range []bool{false, true} {
		name := "pruned"
		if enabled {
			name = "all-profiles"
		}
		t.Run(name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "app")
			if err := copyTemplate(source, output, nil, "apps-template", "generated", true, enabled, enabled, enabled, enabled); err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{database + "migration_identity.go", database + "migration_reviews.json", database + "migrations/template_20200101000103_2a1c66a9-5f36-442c-8849-387cf5ca964b_workspace_currencies.sql"} {
				want, err := os.ReadFile(filepath.Join(source, path))
				if err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(filepath.Join(output, path))
				if err != nil || !bytes.Equal(got, want) {
					t.Errorf("%s: generated content differs: %v", path, err)
				}
			}
			for path, want := range streams {
				got, err := os.ReadFile(filepath.Join(output, path))
				if err != nil || string(got) != want {
					t.Errorf("%s: got %q, %v", path, got, err)
				}
			}
			for _, path := range files[4:] {
				_, err := os.Stat(filepath.Join(output, path))
				if enabled && err != nil || !enabled && !os.IsNotExist(err) {
					t.Errorf("%s: enabled=%v, error=%v", path, enabled, err)
				}
			}
			runner, err := os.ReadFile(filepath.Join(output, database+"migrate.go"))
			if err != nil {
				t.Fatal(err)
			}
			for _, required := range []string{"//go:embed migrations/*.sql migration_reviews.json", "2a1c66a9-5f36-442c-8849-387cf5ca964b", "backfillWorkspaceCurrencies(ctx, tx,", "SELECT id, 'USD', 2, TRUE FROM workspaces"} {
				if !strings.Contains(string(runner), required) {
					t.Errorf("generated runner missing %q", required)
				}
			}
			if strings.Contains(string(runner), "fe3aa7cf-8c2e-4c3a-a717-71ca34327861") != enabled {
				t.Errorf("client migration hook: enabled=%v", enabled)
			}
		})
	}
}
