package scaffold

import (
	"context"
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
			selected, err := resolve(input.Capabilities)
			if err != nil {
				t.Fatal(err)
			}
			if got := templateDataFor(Input{}, selected); !got.Clients || got.Catalog != withCatalog {
				t.Fatalf("composition flags = Clients %t, Catalog %t; want Clients true, Catalog %t", got.Clients, got.Catalog, withCatalog)
			}
			assertPathPresence(t, destination, "internal/replysources/reply_sources.go", true)
			assertPathPresence(t, destination, "internal/replysources/reply_source_usecases.go", true)
			assertPathPresence(t, destination, "internal/appmodules/catalog/clients/reply_facts.go", withCatalog)
		})
	}
}
