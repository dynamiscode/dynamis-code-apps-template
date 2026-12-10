package scaffold

import (
	"reflect"
	"testing"
)

func TestSupportedSelectionsRespectCapabilityDependencies(t *testing.T) {
	for _, selected := range supportedSelections() {
		set := make(map[CapabilityID]bool, len(selected))
		for _, id := range selected {
			set[id] = true
		}
		for _, definition := range capabilityCatalog {
			if !set[definition.id] {
				continue
			}
			for _, dependency := range definition.requires {
				if !set[dependency] {
					t.Errorf("selection %v omits dependency %s required by %s", selected, dependency, definition.id)
				}
			}
		}
	}
	if got := len(supportedSelections()); got != 16 {
		t.Fatalf("supported selection count = %d, want 16", got)
	}
}

func TestResolveRejectsInvalidOrNonSelectableCapabilities(t *testing.T) {
	for _, selected := range [][]CapabilityID{
		{CapabilityIdentity},
		{CapabilityCore, CapabilityIdentity, CapabilityClients},
		{CapabilityCore, CapabilityIdentity, CapabilityTransactions},
		{CapabilityCore, CapabilityIdentity, "CompanySite"},
		{CapabilityCore, CapabilityIdentity, "Integrations"},
		{CapabilityCore, CapabilityCore, CapabilityIdentity},
	} {
		if _, err := resolve(selected); err == nil {
			t.Errorf("resolve(%v) accepted invalid selection", selected)
		}
	}
}

func TestResolveReturnsCanonicalCapabilityOrder(t *testing.T) {
	got, err := resolve([]CapabilityID{CapabilityTransactions, CapabilityClients, CapabilityAgent, CapabilityIdentity, CapabilityCore})
	if err != nil {
		t.Fatal(err)
	}
	want := selection{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityTransactions}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("resolve() = %v, want %v", got, want)
	}
}
