package uiapi

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// requiredPermissionRoutes are the permission-sensitive private UI routes the
// source repository and generated scaffold apps must both register. The root
// and scaffold handlers are separate files, so a route added to one can be
// forgotten in the other; this matrix fails on either drift.
var requiredPermissionRoutes = []struct {
	scope   string
	method  string
	path    string
	handler string
}{
	{"review-cases", "GET", "/workspaces/{workspaceId}/review-cases", "reviewCasesList"},
	{"review-cases", "POST", "/workspaces/{workspaceId}/review-cases", "reviewCaseCreate"},
	{"review-cases", "GET", "/workspaces/{workspaceId}/review-cases/{caseId}", "reviewCaseGet"},
	{"review-cases", "POST", "/workspaces/{workspaceId}/review-cases/{caseId}/resolve", "reviewCaseResolve"},
	{"workspace-export", "GET", "/workspaces/{workspaceId}/settings/export", "workspaceExportSettings"},
	{"workspace-export", "GET", "/workspaces/{workspaceId}/settings/export/download", "workspaceExportDownload"},
	{"group-sessions", "GET", "/workspaces/{workspaceId}/scheduling/{resourceId}/group-sessions", "groupSchedule"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/{resourceId}/group-sessions", "createGroupSession"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/capacity", "setGroupCapacity"},
	{"group-sessions", "GET", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/roster", "groupRoster"},
	{"group-sessions", "GET", "/workspaces/{workspaceId}/clients/{clientId}/courtesy", "clientCourtesyStatus"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations", "reserveGroupSession"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations/{reservationId}/cancel", "cancelGroupReservation"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations/{reservationId}/attendance", "recordGroupAttendance"},
	{"group-sessions", "POST", "/workspaces/{workspaceId}/scheduling/group-sessions/{bookingId}/reservations/{reservationId}/attendance/corrections", "correctGroupAttendance"},
	{"customer-group-sessions", "GET", "/customer/workspaces", "customerWorkspaces"},
	{"customer-group-sessions", "GET", "/workspaces/{workspaceId}/customer/bookings", "customerGroupBookings"},
	{"customer-group-sessions", "GET", "/workspaces/{workspaceId}/customer/courtesy", "customerCourtesy"},
	{"customer-group-sessions", "POST", "/workspaces/{workspaceId}/customer/bookings/{bookingId}/reservations", "customerReserveGroupSession"},
	{"customer-group-sessions", "POST", "/workspaces/{workspaceId}/customer/bookings/{bookingId}/reservations/{reservationId}/cancel", "customerCancelGroupReservation"},
}

func TestPermissionMatrixRoutesRegisteredInRootAndScaffold(t *testing.T) {
	rootSource, err := os.ReadFile("handler.go")
	if err != nil {
		t.Fatal(err)
	}
	rootHandlers, err := handlerDefinitions(".", []string{".go"}, func(name string) bool {
		return !strings.HasSuffix(name, "_test.go")
	})
	if err != nil {
		t.Fatal(err)
	}
	scaffoldRoot := filepath.Join("..", "scaffold", "starter")
	scaffoldSource, err := os.ReadFile(filepath.Join(scaffoldRoot, "base", "internal", "uiapi", "handler.go.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	scaffoldHandlers, err := handlerDefinitions(scaffoldRoot, []string{".tmpl", ".go"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range requiredPermissionRoutes {
		route := route
		t.Run(route.scope+"/"+route.method+" "+route.path, func(t *testing.T) {
			registration := `mux.HandleFunc("` + route.method + ` "+prefix+"` + route.path + `", h.` + route.handler + `)`
			if !strings.Contains(string(rootSource), registration) {
				t.Errorf("root handler.go does not register %s", registration)
			}
			if !strings.Contains(string(scaffoldSource), registration) {
				t.Errorf("scaffold handler.go.tmpl does not register %s", registration)
			}
			if !rootHandlers[route.handler] {
				t.Errorf("root uiapi has no func (h *Handler) %s", route.handler)
			}
			if !scaffoldHandlers[route.handler] {
				t.Errorf("scaffold starter has no func (h *Handler) %s", route.handler)
			}
		})
	}
}

func handlerDefinitions(root string, suffixes []string, keep func(string) bool) (map[string]bool, error) {
	definitions := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		matched := false
		for _, suffix := range suffixes {
			if strings.HasSuffix(entry.Name(), suffix) {
				matched = true
				break
			}
		}
		if !matched || (keep != nil && !keep(entry.Name())) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "func (h *Handler) ") {
				name, _, found := strings.Cut(strings.TrimPrefix(line, "func (h *Handler) "), "(")
				if found {
					definitions[name] = true
				}
			}
		}
		return nil
	})
	return definitions, err
}
