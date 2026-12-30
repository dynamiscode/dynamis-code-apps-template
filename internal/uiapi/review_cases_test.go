package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestReviewCasesUIRespectsConditionalClientScopeAndRevocation(t *testing.T) {
	f := newClientDetailFixture(t)
	ctx := context.Background()
	actor, err := f.auth.AuthenticateSessionForWorkspace(ctx, f.reader, f.owner.WorkspaceID, "")
	if err != nil {
		t.Fatal(err)
	}
	grants := `[{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"review_cases:read","Conditions":["assigned_to_current_member"]}]`
	if _, err = f.db.ExecContext(ctx, `UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'client-reader-full'`, grants, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	var ownClient appclients.ClientID
	err = f.db.QueryRowContext(ctx, `INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at) VALUES (?, ?, 'Own client', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') RETURNING id`, f.owner.WorkspaceID, actor.UserID).Scan(&ownClient)
	if err != nil {
		t.Fatal(err)
	}
	seed := func(client appclients.ClientID, assignee identity.UserID, reason, key string) appclients.ReviewCaseID {
		t.Helper()
		var id appclients.ReviewCaseID
		err := f.db.QueryRowContext(ctx, `INSERT INTO review_cases (workspace_id, client_id, assignee_id, created_by_user_id, reason, next_action, request_key, created_at) VALUES (?, ?, ?, ?, ?, 'Call', ?, '2026-01-01T00:00:00Z') RETURNING id`, f.owner.WorkspaceID, client, assignee, f.owner.UserID, reason, key).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	own := seed(ownClient, actor.UserID, "Own case", "own")
	otherClient := seed(f.client.ID, actor.UserID, "Hidden client case", "other-client")
	otherAssignee := seed(ownClient, f.owner.UserID, "Hidden assignee case", "other-assignee")
	base := fmt.Sprintf("/workspaces/%d/review-cases", f.owner.WorkspaceID)
	response := f.request(http.MethodGet, base, "", f.reader, "")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Own case") || !strings.Contains(response.Body.String(), `"clientName":"Own client"`) || strings.Contains(response.Body.String(), "Hidden") {
		t.Fatalf("scoped case list = %d %s", response.Code, response.Body.String())
	}
	for _, test := range []struct {
		id     appclients.ReviewCaseID
		status int
	}{{own, http.StatusOK}, {otherClient, http.StatusNotFound}, {otherAssignee, http.StatusNotFound}} {
		response = f.request(http.MethodGet, base+"/"+test.id.String(), "", f.reader, "")
		if response.Code != test.status {
			t.Fatalf("case %s status = %d, want %d", test.id, response.Code, test.status)
		}
	}
	owner, err := f.auth.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	otherWorkspace, err := f.auth.CreateWorkspace(ctx, owner, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	response = f.request(http.MethodGet, fmt.Sprintf("/workspaces/%d/review-cases/%s", otherWorkspace, own.String()), "", f.reader, "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("other workspace status = %d", response.Code)
	}
	if _, err = f.db.ExecContext(ctx, `DELETE FROM workspace_role_assignments WHERE workspace_id = ? AND member_id IN (SELECT id FROM workspace_members WHERE user_id = ?)`, f.owner.WorkspaceID, actor.UserID); err != nil {
		t.Fatal(err)
	}
	response = f.request(http.MethodGet, base+"/"+own.String(), "", f.reader, "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("revoked case status = %d", response.Code)
	}
}

func TestReviewCaseEndpoints(t *testing.T) {
	f := newClientDetailFixture(t)
	base := fmt.Sprintf("/workspaces/%d/review-cases", f.owner.WorkspaceID)
	choices := f.request(http.MethodGet, base+"?clientId="+f.client.ID.String(), "", f.secret, "")
	if choices.Code != http.StatusOK {
		t.Fatalf("assignee choices status = %d", choices.Code)
	}
	var available struct {
		Eligible []struct {
			ID string `json:"id"`
		} `json:"eligibleAssignees"`
	}
	if err := json.Unmarshal(choices.Body.Bytes(), &available); err != nil {
		t.Fatal(err)
	}
	if len(available.Eligible) != 1 || available.Eligible[0].ID != f.owner.UserID.String() {
		t.Fatalf("eligible assignees = %+v", available.Eligible)
	}
	body := fmt.Sprintf(`{"clientId":%q,"assigneeId":%q,"reason":"Question","nextAction":"Call","requestKey":"create-one"}`, f.client.ID.String(), f.owner.UserID.String())
	if response := f.request(http.MethodPost, base, body, f.reader, f.readerCSRF); response.Code != http.StatusForbidden {
		t.Fatalf("reader create status = %d", response.Code)
	}
	if response := f.request(http.MethodPost, base, body, f.secret, "wrong"); response.Code != http.StatusForbidden {
		t.Fatalf("invalid CSRF status = %d", response.Code)
	}
	response := f.request(http.MethodPost, base, body, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("create status = %d: %s", response.Code, response.Body.String())
	}
	var encoded struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &encoded); err != nil {
		t.Fatal(err)
	}
	if _, err := appclients.ParseReviewCaseID(encoded.ID); err != nil {
		t.Fatal(err)
	}
	if response := f.request(http.MethodGet, base+"/"+encoded.ID, "", f.reader, ""); response.Code != http.StatusForbidden {
		t.Fatalf("reader detail status = %d", response.Code)
	}
	if response := f.request(http.MethodPost, base+"/"+encoded.ID+"/resolve", `{"note":" ","requestKey":"resolve-one"}`, f.secret, f.csrf); response.Code != http.StatusBadRequest {
		t.Fatalf("empty note status = %d", response.Code)
	}
	response = f.request(http.MethodPost, base+"/"+encoded.ID+"/resolve", `{"note":"Answered","requestKey":"resolve-one"}`, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("resolve status = %d: %s", response.Code, response.Body.String())
	}
	response = f.request(http.MethodPost, base+"/"+encoded.ID+"/resolve", `{"note":"Another","requestKey":"resolve-one"}`, f.secret, f.csrf)
	if response.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d", response.Code)
	}
}
