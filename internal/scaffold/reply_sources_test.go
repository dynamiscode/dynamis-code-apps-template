package scaffold

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGenerateReplySourceProfiles(t *testing.T) {
	for _, withCatalog := range []bool{false, true} {
		name := "clients"
		if withCatalog {
			name = "clients-catalog"
		}
		t.Run(name, func(t *testing.T) {
			destination := filepath.Join(t.TempDir(), "app")
			input := validInput(destination)
			input.Capabilities = []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients}
			if withCatalog {
				input.Capabilities = append(input.Capabilities, CapabilityCatalog)
			}
			if err := Generate(context.Background(), input); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(destination, "internal", "replysources", "reply_sources.go")); err != nil {
				t.Fatal(err)
			}
			_, err := os.Stat(filepath.Join(destination, "internal", "appmodules", "catalog", "clients", "reply_facts.go"))
			if withCatalog && err != nil || !withCatalog && !os.IsNotExist(err) {
				t.Fatalf("catalog fact adapter: %v", err)
			}
			command := exec.Command("go", "test", "./internal/appmodules/generated", "-run", "^$")
			command.Dir = destination
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("compile generated profile: %v\n%s", err, output)
			}
		})
	}
}
