package scaffold

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCustomerGrantCapabilityGeneration(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		name := "without"
		if enabled {
			name = "with"
		}
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "app")
			caps := []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients}
			if enabled {
				caps = append(caps, CapabilityCustomerGrants)
			}
			err := Generate(context.Background(), Input{Destination: dir, Name: "Test", Module: "example.com/test", RepositoryURL: "https://example.com/repo", SecurityURL: "https://example.com/security", SourceURL: "https://example.com/source", Maintainer: "@test", Version: "0.1.0", Commit: strings.Repeat("a", 40), Capabilities: caps})
			if err != nil {
				t.Fatal(err)
			}
			_, err = os.Stat(filepath.Join(dir, "internal/clients/customer_grant.go"))
			if (err == nil) != enabled {
				t.Fatalf("grant service present: %v", err == nil)
			}
			source, err := os.ReadFile(filepath.Join(dir, "internal/uiapi/handler.go"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(source), "h.customerGrantStatus") != enabled {
				t.Fatal("grant routes do not match capability")
			}
		})
	}
}
