package scaffold

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestGroupSessionsProfileBoundaries(t *testing.T) {
	base := []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityCatalog}
	for _, test := range []struct {
		name     string
		selected []CapabilityID
		enabled  bool
	}{
		{"without", base, false},
		{"with", append(append([]CapabilityID{}, base...), CapabilityGroupSessions), true},
	} {
		t.Run(test.name, func(t *testing.T) {
			destination := filepath.Join(t.TempDir(), "app")
			input := validInput(destination)
			input.Capabilities = test.selected
			if err := Generate(context.Background(), input); err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{"internal/scheduling/catalog/group.go", "internal/uiapi/group_scheduling.go", "internal/appmodules/groupsessions/migrations/migrations.go", "frontend/src/components/GroupSessionViews.tsx"} {
				_, err := os.Stat(filepath.Join(destination, path))
				if test.enabled && err != nil {
					t.Errorf("missing %s: %v", path, err)
				}
				if !test.enabled && !os.IsNotExist(err) {
					t.Errorf("unexpected %s: %v", path, err)
				}
			}
		})
	}
	for _, selected := range [][]CapabilityID{
		{CapabilityCore, CapabilityIdentity, CapabilityCatalog, CapabilityGroupSessions},
		{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityGroupSessions},
	} {
		if _, err := resolve(selected); err == nil {
			t.Fatalf("accepted missing group dependency: %v", selected)
		}
	}
}
