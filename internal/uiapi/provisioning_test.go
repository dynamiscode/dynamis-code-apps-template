package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type provisioningTestRoleJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type provisioningTestContextJSON struct {
	WorkspaceID  int64                      `json:"workspaceId"`
	Endpoint     string                     `json:"endpoint"`
	DefaultRole  string                     `json:"defaultRoleId"`
	CanViewRoles bool                       `json:"canViewRoles"`
	Roles        []provisioningTestRoleJSON `json:"roles"`
}

type provisioningTestResultJSON struct {
	Secret        string `json:"secret"`
	Revoked       bool   `json:"revoked"`
	DefaultRoleID string `json:"defaultRoleId"`
}

func provisioningFixtureRole(t *testing.T, service *identity.Service, actor identity.Principal) identity.WorkspaceRoleID {
	t.Helper()
	ctx := context.Background()
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{
		Name:   "Provisioned member",
		Grants: []identity.RoleGrant{{Permission: identity.WorkspaceRead}},
	}}
	preview, err := service.PreviewWorkspaceRoleChange(ctx, actor, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ApplyWorkspaceRoleChange(ctx, actor, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := service.ListWorkspaceRoles(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range roles {
		if role.Name == "Provisioned member" {
			return role.ID
		}
	}
	t.Fatalf("fixture role missing from %v", roles)
	return ""
}

func TestWorkspaceProvisioningLifecycleAndGates(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	wsID := strconv.FormatInt(int64(owner.WorkspaceID), 10)
	base := "/workspaces/" + wsID + "/settings/provisioning"
	handler := New(service, "service-secret", "https://app.example")

	ownerPrincipal, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.SCIMManage)
	if err != nil {
		t.Fatal(err)
	}
	roleID := provisioningFixtureRole(t, service, ownerPrincipal)

	ownerSession, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	viewerID := insertGeneralUser(t, db, owner.WorkspaceID, "viewer@example.com", "provisioning-viewer", []identity.Permission{identity.WorkspaceRead})
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}

	do := func(method, target string, sess identity.NewSession, csrf, body string) *httptest.ResponseRecorder {
		var req *http.Request
		if body != "" {
			req = httptest.NewRequest(method, prefix+target, strings.NewReader(body))
		} else {
			req = httptest.NewRequest(method, prefix+target, nil)
		}
		req.Header.Set("Authorization", "Bearer service-secret")
		if sess.Secret != "" {
			req.AddCookie(&http.Cookie{Name: "session", Value: sess.Secret})
		}
		if method != http.MethodGet {
			req.Header.Set("Origin", "https://app.example")
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		return recorder
	}
	load := func() provisioningTestContextJSON {
		t.Helper()
		response := do(http.MethodGet, base, ownerSession, "", "")
		if response.Code != http.StatusOK {
			t.Fatalf("GET provisioning status = %d: %s", response.Code, response.Body.String())
		}
		var out provisioningTestContextJSON
		if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	post := func(suffix string, sess identity.NewSession, csrf, body string) *httptest.ResponseRecorder {
		return do(http.MethodPost, base+suffix, sess, csrf, body)
	}
	mutate := func(suffix, body string) provisioningTestResultJSON {
		t.Helper()
		response := post(suffix, ownerSession, ownerSession.CSRFSecret, body)
		if response.Code != http.StatusOK {
			t.Fatalf("POST %s status = %d: %s", suffix, response.Code, response.Body.String())
		}
		var out provisioningTestResultJSON
		if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	if response := do(http.MethodGet, base, identity.NewSession{}, "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out read status = %d, want 401", response.Code)
	}
	if response := do(http.MethodGet, base, viewerSession, "", ""); response.Code != http.StatusForbidden {
		t.Fatalf("unauthorized read status = %d, want 403", response.Code)
	}
	if response := post("/create", viewerSession, viewerSession.CSRFSecret, `{}`); response.Code != http.StatusForbidden {
		t.Fatalf("unauthorized create status = %d, want 403", response.Code)
	}
	if response := do(http.MethodGet, "/workspaces/0/settings/provisioning", ownerSession, "", ""); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid workspace status = %d, want 400", response.Code)
	}

	context := load()
	wantEndpoint := "https://app.example/scim/v2/" + owner.WorkspaceID.String()
	if context.WorkspaceID != int64(owner.WorkspaceID) || context.Endpoint != wantEndpoint || context.DefaultRole != "" || !context.CanViewRoles {
		t.Fatalf("context = %+v, want endpoint %q", context, wantEndpoint)
	}
	foundRole := false
	for _, role := range context.Roles {
		if role.ID == string(roleID) && role.Name == "Provisioned member" {
			foundRole = true
		}
	}
	if !foundRole {
		t.Fatalf("roles = %+v, want fixture role %q", context.Roles, roleID)
	}

	if response := post("/create", ownerSession, "", `{}`); response.Code != http.StatusForbidden {
		t.Fatalf("create without CSRF status = %d, want 403", response.Code)
	}

	created := mutate("/create", `{}`)
	if created.Secret == "" {
		t.Fatal("create returned no secret")
	}
	if _, err := service.AuthenticateSCIMToken(ctx, created.Secret, owner.WorkspaceID); err != nil {
		t.Fatalf("created SCIM credential = %v", err)
	}
	if again := load(); strings.Contains(strconv.Quote(again.Endpoint), created.Secret) {
		t.Fatal("read leaked the credential")
	}
	if response := do(http.MethodGet, base, ownerSession, "", ""); strings.Contains(response.Body.String(), created.Secret) {
		t.Fatal("read leaked the credential")
	}

	rotated := mutate("/create", `{}`)
	if rotated.Secret == "" || rotated.Secret == created.Secret {
		t.Fatal("rotation did not mint a new credential")
	}
	if _, err := service.AuthenticateSCIMToken(ctx, created.Secret, owner.WorkspaceID); !errors.Is(err, identity.ErrInvalidToken) {
		t.Fatalf("previous credential after rotation = %v, want ErrInvalidToken", err)
	}
	if _, err := service.AuthenticateSCIMToken(ctx, rotated.Secret, owner.WorkspaceID); err != nil {
		t.Fatalf("rotated SCIM credential = %v", err)
	}

	if response := post("/default-role", ownerSession, ownerSession.CSRFSecret, `{"roleId":"not-a-role"}`); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid default role status = %d: %s, want 422", response.Code, response.Body.String())
	}
	saved := mutate("/default-role", `{"roleId":`+strconv.Quote(string(roleID))+`}`)
	if saved.DefaultRoleID != string(roleID) {
		t.Fatalf("saved default role = %q, want %q", saved.DefaultRoleID, roleID)
	}
	if context := load(); context.DefaultRole != string(roleID) {
		t.Fatalf("read default role = %q, want %q", context.DefaultRole, roleID)
	}

	if response := post("/revoke", ownerSession, ownerSession.CSRFSecret, `{"confirm":false}`); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed revoke status = %d: %s, want 422", response.Code, response.Body.String())
	}
	if _, err := service.AuthenticateSCIMToken(ctx, rotated.Secret, owner.WorkspaceID); err != nil {
		t.Fatalf("credential after unconfirmed revoke = %v", err)
	}
	revoked := mutate("/revoke", `{"confirm":true}`)
	if !revoked.Revoked {
		t.Fatal("revoke result missing revoked=true")
	}
	if _, err := service.AuthenticateSCIMToken(ctx, rotated.Secret, owner.WorkspaceID); !errors.Is(err, identity.ErrInvalidToken) {
		t.Fatalf("credential after revoke = %v, want ErrInvalidToken", err)
	}
}
