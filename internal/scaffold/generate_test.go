package scaffold

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateCreatesIndependentServicesAndRecordsSelection(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "ledger")
	input := Input{
		Destination:   destination,
		Name:          "Ledger",
		Module:        "example.com/acme/ledger",
		RepositoryURL: "https://github.com/acme/ledger",
		SecurityURL:   "https://github.com/acme/ledger/security/advisories/new",
		Maintainer:    "@acme/platform",
		SourceURL:     "https://github.com/dynamiscode/dynamis-code-apps-template",
		Version:       "0.1.0",
		Commit:        strings.Repeat("a", 40),
		Capabilities:  []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityTransactions},
	}
	if err := Generate(context.Background(), input); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		"go.mod", "cmd/server/main.go", "frontend/package.json", "frontend/package-lock.json",
		"frontend/.gitignore", "frontend/src/routes/__root.tsx", "frontend/src/routes/index.tsx",
		"capabilities/manifest.json", "template.lock",
	} {
		if _, err := os.Stat(filepath.Join(destination, path)); err != nil {
			t.Errorf("generated file %s: %v", path, err)
		}
	}
	for _, path := range []string{"internal/web", "cmd/template-init", "go.work"} {
		if _, err := os.Stat(filepath.Join(destination, path)); !os.IsNotExist(err) {
			t.Errorf("legacy or cross-service path %s exists", path)
		}
	}

	manifest, err := os.ReadFile(filepath.Join(destination, "capabilities/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var selected []string
	if err := json.Unmarshal(manifest, &selected); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(selected, ","), "Core,Identity,Agent,Clients,Transactions"; got != want {
		t.Fatalf("capabilities = %s, want %s", got, want)
	}
	lock, err := os.ReadFile(filepath.Join(destination, "template.lock"))
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{input.SourceURL, input.Version, input.Commit} {
		if !strings.Contains(string(lock), value) {
			t.Errorf("template.lock missing provenance %q", value)
		}
	}
}

func TestGenerateOmitsOptionalCapabilityFilesAndReferences(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "core")
	if err := Generate(context.Background(), validInput(destination)); err != nil {
		t.Fatal(err)
	}
	omitted := []string{"agent", "files", "clients", "catalog", "transactions"}
	for _, name := range omitted {
		for _, path := range []string{
			filepath.Join("internal", "capabilities", name),
			filepath.Join("capabilities", name),
		} {
			if _, err := os.Stat(filepath.Join(destination, path)); !os.IsNotExist(err) {
				t.Errorf("omitted capability path %s exists: %v", path, err)
			}
		}
	}
	err := filepath.WalkDir(destination, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if filepath.Base(path) == "package-lock.json" {
			return nil
		}
		switch filepath.Ext(path) {
		case ".go", ".json", ".mod", ".ts", ".tsx":
		default:
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, name := range omitted {
			if strings.Contains(strings.ToLower(string(content)), name) {
				t.Errorf("omitted capability %s remains referenced in %s", name, path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGenerateRejectsInvalidSelectionBeforeCreatingOutput(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "ledger")
	input := validInput(destination)
	input.Capabilities = []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityClients}
	if err := Generate(context.Background(), input); err == nil {
		t.Fatal("Generate accepted Clients without Agent")
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatalf("invalid generation created output: %v", err)
	}
}

func TestGenerateNeverOverwritesExistingOutput(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "ledger")
	if err := os.Mkdir(destination, 0o750); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(destination, "customized")
	if err := os.WriteFile(marker, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Generate(context.Background(), validInput(destination)); err == nil {
		t.Fatal("Generate accepted an existing destination")
	}
	got, err := os.ReadFile(marker)
	if err != nil || string(got) != "keep" {
		t.Fatalf("existing file changed: %q, %v", got, err)
	}
}

func validInput(destination string) Input {
	return Input{
		Destination:   destination,
		Name:          "Ledger",
		Module:        "example.com/acme/ledger",
		RepositoryURL: "https://github.com/acme/ledger",
		SecurityURL:   "https://github.com/acme/ledger/security/advisories/new",
		Maintainer:    "@acme/platform",
		SourceURL:     "https://github.com/dynamiscode/dynamis-code-apps-template",
		Version:       "0.1.0",
		Commit:        strings.Repeat("a", 40),
		Capabilities:  []CapabilityID{CapabilityCore, CapabilityIdentity},
	}
}
