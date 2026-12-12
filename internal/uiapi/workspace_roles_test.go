package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type workspaceRolesFixture struct {
	handler  http.Handler
	owner    identity.BootstrapResult
	secret   string
	viewer   string
	outsider string
}

func newWorkspaceRolesFixture(t *testing.T) workspaceRolesFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	insertUser := func(email string) identity.UserID {
		t.Helper()
		var id int64
		if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, email, "unused-hash", now).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return identity.UserID(id)
	}
	sessionFor := func(userID identity.UserID) string {
		t.Helper()
		session, err := service.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return session.Secret
	}
	viewerID := insertUser("viewer@example.com")
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, owner.WorkspaceID, viewerID, identity.Viewer, now); err != nil {
		t.Fatal(err)
	}
	ownerPrincipal, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	parentChange := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Parent", Grants: []identity.RoleGrant{{Permission: identity.WorkspaceRead}}}}
	preview, err := service.PreviewWorkspaceRoleChange(ctx, ownerPrincipal, parentChange, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyWorkspaceRoleChange(ctx, ownerPrincipal, parentChange, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var parentID string
	created, err := service.ListWorkspaceRoles(ctx, ownerPrincipal)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range created {
		if role.Name == "Parent" {
			parentID = string(role.ID)
		}
	}
	if parentID == "" {
		t.Fatal("created Parent role missing")
	}
	var viewerMemberID int64
	if err := db.QueryRow(`SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, owner.WorkspaceID, viewerID).Scan(&viewerMemberID); err != nil {
		t.Fatal(err)
	}
	if err := service.SetMemberWorkspaceRoles(ctx, ownerPrincipal, identity.MemberID(viewerMemberID), []identity.WorkspaceRoleID{identity.WorkspaceRoleID(parentID)}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	return workspaceRolesFixture{
		handler:  New(service, "service-secret", "https://app.example"),
		owner:    owner,
		secret:   sessionFor(owner.UserID),
		viewer:   sessionFor(viewerID),
		outsider: sessionFor(insertUser("outsider@example.com")),
	}
}

func (f workspaceRolesFixture) request(path, secret string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, prefix+path, nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func (f workspaceRolesFixture) path() string {
	return fmt.Sprintf("/workspaces/%d/settings/roles", f.owner.WorkspaceID)
}

func TestWorkspaceRolesList(t *testing.T) {
	fixture := newWorkspaceRolesFixture(t)
	response := fixture.request(fixture.path(), fixture.secret)
	if response.Code != http.StatusOK {
		t.Fatalf("owner roles list = %d, body=%s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("cache-control = %q, want private, no-store", got)
	}
	var body struct {
		WorkspaceID int64 `json:"workspaceId"`
		CanCreate   bool  `json:"canCreate"`
		CanUpdate   bool  `json:"canUpdate"`
		CanDelete   bool  `json:"canDelete"`
		Roles       []struct {
			ID          string   `json:"id"`
			Name        string   `json:"name"`
			Version     int64    `json:"version"`
			ParentIDs   []string `json:"parentIds"`
			GrantCount  int      `json:"grantCount"`
			MemberCount *int     `json:"memberCount"`
		} `json:"roles"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.WorkspaceID != int64(fixture.owner.WorkspaceID) {
		t.Fatalf("workspaceId = %d, want %d", body.WorkspaceID, fixture.owner.WorkspaceID)
	}
	if !body.CanCreate || !body.CanUpdate || !body.CanDelete {
		t.Fatalf("owner role facts = create:%v update:%v delete:%v, want all true", body.CanCreate, body.CanUpdate, body.CanDelete)
	}
	foundParent := false
	for _, role := range body.Roles {
		if role.Name == "Parent" {
			foundParent = true
			if role.MemberCount == nil || *role.MemberCount != 1 {
				t.Fatalf("Parent memberCount = %v, want direct assignment count 1", role.MemberCount)
			}
			if role.GrantCount != 1 {
				t.Fatalf("Parent grantCount = %d, want 1", role.GrantCount)
			}
		}
	}
	if !foundParent {
		t.Fatalf("Parent role missing from %+v", body.Roles)
	}
	for _, role := range body.Roles {
		if role.ID == "" || role.Name == "" {
			t.Fatalf("role missing id/name: %+v", role)
		}
		if role.ParentIDs == nil {
			t.Fatalf("role %q parentIds must be [] not null", role.ID)
		}
		// The owner can read members, so Go reports direct-assignment counts.
		if role.MemberCount == nil {
			t.Fatalf("role %q memberCount concealed from a member-reading owner", role.ID)
		}
	}
	if strings.Contains(response.Body.String(), "assignments") || strings.Contains(response.Body.String(), "previewToken") {
		t.Fatalf("roles list leaked assignment/preview internals: %s", response.Body.String())
	}

	if response := fixture.request(fixture.path(), fixture.viewer); response.Code != http.StatusForbidden {
		t.Fatalf("viewer roles list = %d, body=%s", response.Code, response.Body.String())
	}
	if response := fixture.request(fixture.path(), fixture.outsider); response.Code != http.StatusNotFound {
		t.Fatalf("outsider roles list = %d, body=%s", response.Code, response.Body.String())
	}
	if response := fixture.request(fixture.path(), ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out roles list = %d, body=%s", response.Code, response.Body.String())
	}
	if response := fixture.request("/workspaces/nope/settings/roles", fixture.secret); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid workspace roles list = %d, body=%s", response.Code, response.Body.String())
	}
}
