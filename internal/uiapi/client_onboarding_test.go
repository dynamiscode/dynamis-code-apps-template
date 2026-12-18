package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestClientOnboardingScopedAccess(t *testing.T) {
	f := newClientDetailFixture(t)
	ctx := context.Background()
	grants := `[{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"onboarding:read","Conditions":["created_by_current_member"]},{"Permission":"onboarding:update","Conditions":["created_by_current_member"]}]`
	if _, err := f.db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'client-reader-full'`, grants, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE clients SET created_by_user_id = (SELECT id FROM users WHERE email = 'reader@example.com') WHERE id = ?`, f.client.ID); err != nil {
		t.Fatal(err)
	}
	owner, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, "clients:create")
	if err != nil {
		t.Fatal(err)
	}
	other, err := appclients.NewService(f.db, config.SQLite, f.auth, 50).Create(ctx, owner, f.owner.WorkspaceID, appclients.Input{DisplayName: "Other client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherPath := fmt.Sprintf("/workspaces/%d/clients/%s/detail", f.owner.WorkspaceID, other.ID.String())
	body := `{"action":"agreement","evidenceType":"external","evidenceReference":"verified reference"}`
	if got := f.request(http.MethodGet, f.path(), "", f.reader, ""); got.Code != http.StatusOK {
		t.Fatalf("own read: %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodPost, f.path()+"/onboarding", body, f.reader, f.readerCSRF); got.Code != http.StatusOK {
		t.Fatalf("own mutation: %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodGet, otherPath, "", f.reader, ""); got.Code != http.StatusNotFound {
		t.Fatalf("other read: %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodPost, otherPath+"/onboarding", body, f.reader, f.readerCSRF); got.Code != http.StatusNotFound {
		t.Fatalf("other mutation: %d %s", got.Code, got.Body.String())
	}
	sessionOwner, err := f.auth.AuthenticateSessionForWorkspace(ctx, f.secret, f.owner.WorkspaceID, "")
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := f.auth.CreateWorkspace(ctx, sessionOwner, identity.WorkspaceCreateInput{Name: "Other workspace"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	foreignPath := fmt.Sprintf("/workspaces/%d/clients/%s/detail/onboarding", workspace, f.client.ID.String())
	if got := f.request(http.MethodPost, foreignPath, body, f.reader, f.readerCSRF); got.Code != http.StatusNotFound {
		t.Fatalf("foreign workspace: %d %s", got.Code, got.Body.String())
	}
	if _, err := f.db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"onboarding:read","Conditions":["created_by_current_member"]}]' WHERE workspace_id = ? AND id = 'client-reader-full'`, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if got := f.request(http.MethodPost, f.path()+"/onboarding", body, f.reader, f.readerCSRF); got.Code != http.StatusForbidden {
		t.Fatalf("revoked mutation: %d %s", got.Code, got.Body.String())
	}
}

func TestClientOnboardingContextAndMutation(t *testing.T) {
	f := newClientDetailFixture(t)
	response := f.request(http.MethodGet, f.path(), "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("context: %d %s", response.Code, response.Body.String())
	}
	var context struct {
		Onboarding *struct {
			Status string `json:"status"`
		} `json:"onboarding"`
		CanUpdate bool `json:"canUpdateOnboarding"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &context); err != nil {
		t.Fatal(err)
	}
	if context.Onboarding == nil || context.Onboarding.Status != "not_started" || !context.CanUpdate {
		t.Fatalf("missing onboarding: %s", response.Body.String())
	}
	response = f.request(http.MethodPost, f.path()+"/onboarding", `{"action":"agreement","evidenceType":"external","evidenceReference":"agreement"}`, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("mutation: %d %s", response.Code, response.Body.String())
	}
	response = f.request(http.MethodPost, f.path()+"/onboarding", `{"action":"payment","evidenceType":"external","evidenceReference":"receipt"}`, f.reader, f.readerCSRF)
	if response.Code != http.StatusForbidden {
		t.Fatalf("unauthorized mutation: %d %s", response.Code, response.Body.String())
	}
}
