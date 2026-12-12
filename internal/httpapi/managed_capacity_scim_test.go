package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestSCIMMembershipCapacityIsEnforced(t *testing.T) {
	handler, db, workspaceID, apiToken := testHandler(t)
	workspace, err := identity.ParseWorkspaceID(workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'scim-capacity', 1, 'SCIM', '[]', '[]')`, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO scim_workspace_settings (workspace_id, default_role_id) VALUES (?, 'scim-capacity')`, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 1)`, workspace); err != nil {
		t.Fatal(err)
	}
	response := serveAuthorized(handler, http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/scim-token", "", apiToken, nil)
	var token struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &token); err != nil || token.Secret == "" {
		t.Fatalf("SCIM token = %d %s", response.Code, response.Body.String())
	}
	path := "/scim/v2/" + workspaceID + "/Users"
	body := `{"externalId":"limited","userName":"limited@example.com"}`
	blocked := serveSCIM(handler, http.MethodPost, path, body, token.Secret, nil)
	if blocked.Code != http.StatusConflict || !strings.Contains(blocked.Body.String(), "Membership capacity is exhausted") {
		t.Fatalf("capacity response = %d %s", blocked.Code, blocked.Body.String())
	}
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET membership_limit = 2 WHERE workspace_id = ?`, workspace); err != nil {
		t.Fatal(err)
	}
	created := serveSCIM(handler, http.MethodPost, path, body, token.Secret, nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("capacity retry = %d %s", created.Code, created.Body.String())
	}
}
