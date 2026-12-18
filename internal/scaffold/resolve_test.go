package scaffold

import (
	"reflect"
	"testing"
)

func TestResolveAllCapabilityCombinations(t *testing.T) {
	optional := []CapabilityID{
		CapabilityAgent, CapabilityFiles, CapabilityClients, CapabilityCatalog, CapabilityTransactions, CapabilityFinance, CapabilityInventory,
	}
	validCount := 0
	for mask := range 1 << len(optional) {
		requested := []CapabilityID{CapabilityCore, CapabilityIdentity}
		selected := make(map[CapabilityID]bool, len(optional))
		for index, id := range optional {
			if mask&(1<<index) != 0 {
				requested = append(requested, id)
				selected[id] = true
			}
		}
		wantValid := (!selected[CapabilityClients] || selected[CapabilityAgent]) &&
			(!selected[CapabilityTransactions] || selected[CapabilityClients]) &&
			(!selected[CapabilityFinance] || selected[CapabilityTransactions]) &&
			(!selected[CapabilityInventory] || (selected[CapabilityCatalog] && selected[CapabilityFinance]))
		got, err := resolve(requested)
		if !wantValid {
			if err == nil {
				t.Errorf("resolve(%v) accepted a selection with missing dependencies", requested)
			}
			continue
		}
		validCount++
		if err != nil {
			t.Errorf("resolve(%v): %v", requested, err)
			continue
		}
		if !reflect.DeepEqual(got, selection(requested)) {
			t.Errorf("resolve(%v) = %v, want canonical selection %v", requested, got, requested)
		}
	}
	if validCount != 22 {
		t.Fatalf("supported selection count = %d, want 22", validCount)
	}
}

func TestResolveRejectsInvalidOrNonSelectableCapabilities(t *testing.T) {
	for _, selected := range [][]CapabilityID{
		{CapabilityIdentity},
		{CapabilityCore, CapabilityIdentity, CapabilityClients},
		{CapabilityCore, CapabilityIdentity, CapabilityTransactions},
		{CapabilityCore, CapabilityIdentity, CapabilityOnboarding},
		{CapabilityCore, CapabilityIdentity, CapabilityFinance},
		{CapabilityCore, CapabilityIdentity, CapabilityInventory},
		{CapabilityCore, CapabilityIdentity, "CompanySite"},
		{CapabilityCore, CapabilityIdentity, "Integrations"},
		{CapabilityCore, CapabilityCore, CapabilityIdentity},
	} {
		if _, err := resolve(selected); err == nil {
			t.Errorf("resolve(%v) accepted invalid selection", selected)
		}
	}
}

func TestOnboardingIsOptionalAndRequiresClients(t *testing.T) {
	selected, err := resolve([]CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityOnboarding})
	if err != nil || !reflect.DeepEqual(selected, selection{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityOnboarding}) {
		t.Fatalf("onboarding selection = %v, %v", selected, err)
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
