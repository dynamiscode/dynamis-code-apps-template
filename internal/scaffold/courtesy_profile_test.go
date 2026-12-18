package scaffold

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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
			destination := filepath.Join(t.TempDir(), "app")
			input := validInput(destination)
			input.Capabilities = test.selected
			if err := Generate(context.Background(), input); err != nil {
				t.Fatal(err)
			}
			handler, err := os.ReadFile(filepath.Join(destination, "internal/uiapi/handler.go"))
			if err != nil {
				t.Fatal(err)
			}
			hasCustomerRoutes := strings.Contains(string(handler), "h.customerWorkspaces")
			if hasCustomerRoutes != test.customerBookings {
				t.Fatalf("customer routes = %v, want %v", hasCustomerRoutes, test.customerBookings)
			}
			for _, path := range []string{"frontend/src/routes/my-bookings.tsx", "frontend/src/server/customer-bookings.ts", "internal/uiapi/customer_bookings.go"} {
				_, err := os.Stat(filepath.Join(destination, path))
				if (err == nil) != test.customerBookings {
					t.Errorf("%s present = %v, want %v (%v)", path, err == nil, test.customerBookings, err)
				}
			}
			clientPage, err := os.ReadFile(filepath.Join(destination, "frontend/src/routes/workspaces/$workspaceId/clients/$clientId.tsx"))
			if err != nil {
				t.Fatal(err)
			}
			hasCourtesyView := strings.Contains(string(clientPage), "CourtesyStatus")
			if hasCourtesyView != test.courtesyStaffView {
				t.Fatalf("courtesy staff view = %v, want %v", hasCourtesyView, test.courtesyStaffView)
			}
		})
	}
}
