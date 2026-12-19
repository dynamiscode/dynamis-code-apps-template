package scaffold

import (
	"context"
	"path/filepath"
	"testing"
)

func TestCustomerGrantCapabilityGeneration(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		name := "without"
		if enabled {
			name = "with"
		}
		t.Run(name, func(t *testing.T) {
			caps := []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients}
			if enabled {
				caps = append(caps, CapabilityCustomerGrants)
			}
			selected, err := resolve(caps)
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(t.TempDir(), "app")
			input := validInput(dir)
			input.Capabilities = selected
			if err := Generate(context.Background(), input); err != nil {
				t.Fatal(err)
			}
			if got := templateDataFor(Input{}, selected).CustomerGrants; got != enabled {
				t.Fatalf("customer grants flag = %t, want %t", got, enabled)
			}
			assertPathPresence(t, dir, "internal/clients/customer_grant.go", enabled)
			assertPathPresence(t, dir, "internal/uiapi/customer_grant.go", enabled)
			assertPathPresence(t, dir, "internal/appmodules/clients/migrations/migrations/template_20200101000257_61100000-0000-4000-8000-000000000470_customer_grants.sql", enabled)
		})
	}
}
