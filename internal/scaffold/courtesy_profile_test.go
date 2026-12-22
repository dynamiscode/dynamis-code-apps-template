package scaffold

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestCourtesyCapabilityComposition(t *testing.T) {
	for _, test := range []struct {
		name              string
		selected          []CapabilityID
		customerBookings  bool
		courtesyStaffView bool
	}{
		{
			name:              "both",
			selected:          []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityCustomerGrants, CapabilityCatalog, CapabilityGroupSessions},
			customerBookings:  true,
			courtesyStaffView: true,
		},
		{
			name:              "group-sessions-only",
			selected:          []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityCatalog, CapabilityGroupSessions},
			customerBookings:  false,
			courtesyStaffView: true,
		},
		{
			name:              "customer-grants-only",
			selected:          []CapabilityID{CapabilityCore, CapabilityIdentity, CapabilityAgent, CapabilityClients, CapabilityCustomerGrants},
			customerBookings:  false,
			courtesyStaffView: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			selected, err := resolve(test.selected)
			if err != nil {
				t.Fatal(err)
			}
			destination := filepath.Join(t.TempDir(), "app")
			input := validInput(destination)
			input.Capabilities = selected
			if err := Generate(context.Background(), input); err != nil {
				t.Fatal(err)
			}
			data := templateDataFor(Input{}, selected)
			if data.GroupSessions != test.courtesyStaffView {
				t.Fatalf("courtesy staff view flag = %t, want %t", data.GroupSessions, test.courtesyStaffView)
			}
			if (data.CustomerGrants && data.GroupSessions) != test.customerBookings {
				t.Fatalf("customer bookings flag = %t, want %t", data.CustomerGrants && data.GroupSessions, test.customerBookings)
			}
			for _, path := range []string{"frontend/src/routes/my-bookings.tsx", "frontend/src/server/customer-bookings.ts", "internal/uiapi/customer_bookings.go"} {
				assertPathPresence(t, destination, path, test.customerBookings)
			}
			assertGeneratedFrontendDependency(t, destination, "qrcode.react", test.customerBookings)
			assertPathPresence(t, destination, "frontend/src/components/CourtesyStatus.tsx", test.courtesyStaffView)
			if got := clientPageRendersCourtesyStatus(t, destination); got != test.courtesyStaffView {
				t.Fatalf("generated client page renders CourtesyStatus = %t, want %t", got, test.courtesyStaffView)
			}
		})
	}
}

var (
	courtesyStatusImport  = regexp.MustCompile(`(?m)^import \{ CourtesyStatus \} from '\.\./\.\./\.\./\.\./components/CourtesyStatus'$`)
	courtesyStatusElement = regexp.MustCompile(`<CourtesyStatus\b`)
)

func assertGeneratedFrontendDependency(t *testing.T, destination, name string, want bool) {
	t.Helper()
	manifestBytes, err := os.ReadFile(filepath.Join(destination, "frontend/package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatalf("frontend/package.json: %v", err)
	}
	if _, got := manifest.Dependencies[name]; got != want {
		t.Errorf("frontend/package.json dependency %s present = %t, want %t", name, got, want)
	}

	lockBytes, err := os.ReadFile(filepath.Join(destination, "frontend/package-lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	var lock struct {
		Packages map[string]struct {
			Dependencies map[string]string `json:"dependencies"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(lockBytes, &lock); err != nil {
		t.Fatalf("frontend/package-lock.json: %v", err)
	}
	root, ok := lock.Packages[""]
	if !ok {
		t.Fatal("frontend/package-lock.json missing root package entry")
	}
	if _, got := root.Dependencies[name]; got != want {
		t.Errorf("frontend/package-lock.json root dependency %s present = %t, want %t", name, got, want)
	}
	if _, got := lock.Packages["node_modules/"+name]; got != want {
		t.Errorf("frontend/package-lock.json package entry %s present = %t, want %t", name, got, want)
	}
}

func clientPageRendersCourtesyStatus(t *testing.T, destination string) bool {
	t.Helper()
	source, err := os.ReadFile(filepath.Join(destination, "frontend/src/routes/workspaces/$workspaceId/clients/$clientId.tsx"))
	if err != nil {
		t.Fatal(err)
	}
	return courtesyStatusImport.Match(source) && courtesyStatusElement.Match(source)
}
