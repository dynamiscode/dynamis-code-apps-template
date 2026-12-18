package root

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestPrivateUIWorkspaceRequiresMFA(t *testing.T) {
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	cfg.PrivateUIServiceCredential = "matrix-service-secret"
	cfg.PublicURL = "https://matrix.example"
	cfg.MFA = config.MFA{Enabled: true, EncryptionKey: []byte("01234567890123456789012345678901"), RelyingPartyID: "matrix.example", Origins: []string{"https://matrix.example"}, DisplayName: "Test", RequireForAdmins: true}
	app, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	boot, err := app.Identity.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "mfa-owner@example.com", Password: matrixPassword, WorkspaceName: "MFA"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := app.Identity.CreateSession(ctx, boot.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB.ExecContext(ctx, `INSERT INTO mfa_totp (user_id, encrypted_secret, created_at, updated_at) VALUES (?, ?, ?, ?)`, boot.UserID, "fixture", "2026-01-01", "2026-01-01"); err != nil {
		t.Fatal(err)
	}
	actor := matrixActor{cookies: []*http.Cookie{{Name: "session", Value: session.Secret}}, csrf: session.CSRFSecret}
	base := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/clients", boot.WorkspaceID)
	for _, req := range []matrixRequest{
		{method: http.MethodGet, path: base},
		{method: http.MethodPost, path: base + "/new", body: `{"displayName":"Blocked"}`},
	} {
		response := serveMatrixWeb(app.Handler, actor, req)
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "mfa-required") {
			t.Fatalf("%s: %d %s", req.method, response.Code, response.Body.String())
		}
	}
}

func TestScopedPrivateUIRoutes(t *testing.T) {
	for _, driver := range []config.DatabaseDriver{config.SQLite, config.Postgres} {
		t.Run(string(driver), func(t *testing.T) {
			if driver == config.Postgres && os.Getenv("POSTGRES_TEST_URL") == "" {
				t.Skip("POSTGRES_TEST_URL is not set")
			}
			ctx := context.Background()
			cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
			if err != nil {
				t.Fatal(err)
			}
			cfg.Database.Driver = driver
			cfg.Database.SQLitePath = ":memory:"
			cfg.Database.URL = os.Getenv("POSTGRES_TEST_URL")
			cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
			cfg.WorkspaceMode = config.WorkspaceModeMulti
			cfg.PrivateUIServiceCredential = "matrix-service-secret"
			cfg.PublicURL = "https://matrix.example"
			app, err := New(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer app.Close()
			auth := app.Identity
			audit := identity.AuditContext{}
			boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "scoped-owner@example.com", Password: matrixPassword, WorkspaceName: "Scoped"}, audit)
			if err != nil {
				t.Fatal(err)
			}
			owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.RolesCreate)
			if err != nil {
				t.Fatal(err)
			}
			user := matrixInvite(t, auth, boot.UserID, boot.WorkspaceID, "scoped-member@example.com", identity.Member)
			member, err := auth.Authorize(ctx, user, boot.WorkspaceID, "clients:create")
			if err != nil {
				t.Fatal(err)
			}
			clientService := clients.NewService(app.DB, driver, auth, cfg.ClientFieldsMaxPerWorkspace)
			owned, err := clientService.Create(ctx, member, boot.WorkspaceID, clients.Input{DisplayName: "Owned Client"}, audit)
			if err != nil {
				t.Fatal(err)
			}
			foreign, err := clientService.Create(ctx, owner, boot.WorkspaceID, clients.Input{DisplayName: "Foreign Client"}, audit)
			if err != nil {
				t.Fatal(err)
			}
			otherWorkspace, err := auth.CreateWorkspace(ctx, owner, identity.WorkspaceCreateInput{Name: "Other"}, audit)
			if err != nil {
				t.Fatal(err)
			}
			engagementService := engagement.NewService(app.DB, driver, auth)
			stage, err := engagementService.CreateStage(ctx, owner, boot.WorkspaceID, engagement.StageInput{Name: "Open", Kind: "open"}, audit)
			if err != nil {
				t.Fatal(err)
			}
			assigned, err := engagementService.Create(ctx, owner, boot.WorkspaceID, engagement.Input{Name: "Assigned Work", ClientID: owned.ID, StageID: stage.ID}, audit)
			if err != nil {
				t.Fatal(err)
			}
			if err := engagementService.SetAssignee(ctx, owner, boot.WorkspaceID, assigned.ID, user, audit); err != nil {
				t.Fatal(err)
			}
			unassigned, err := engagementService.Create(ctx, owner, boot.WorkspaceID, engagement.Input{Name: "Foreign Work", ClientID: owned.ID, StageID: stage.ID}, audit)
			if err != nil {
				t.Fatal(err)
			}
			condition := []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}
			change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Scoped role", Grants: []identity.RoleGrant{
				{Permission: identity.WorkspaceRead}, {Permission: "clients:read", Conditions: condition}, {Permission: "clients:update", Conditions: condition},
				{Permission: "clients:archive", Conditions: condition}, {Permission: "engagements:read", Conditions: []identity.RoleCondition{identity.RoleConditionAssignedToCurrentMember}}, {Permission: "engagement_stages:read"},
			}}}
			preview, err := auth.PreviewWorkspaceRoleChange(ctx, owner, change, identity.RoleImpactQuery{})
			if err != nil {
				t.Fatal(err)
			}
			if err := auth.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, audit); err != nil {
				t.Fatal(err)
			}
			roles, err := auth.ListWorkspaceRoles(ctx, owner)
			if err != nil {
				t.Fatal(err)
			}
			var roleID identity.WorkspaceRoleID
			for _, role := range roles {
				if role.Name == "Scoped role" {
					roleID = role.ID
				}
			}
			members, err := auth.ListMembers(ctx, owner)
			if err != nil {
				t.Fatal(err)
			}
			var memberID identity.MemberID
			for _, item := range members {
				if item.UserID == user {
					memberID = item.ID
				}
			}
			if roleID == "" || memberID == 0 {
				t.Fatal("missing role or member")
			}
			if err := auth.SetMemberWorkspaceRoles(ctx, owner, memberID, []identity.WorkspaceRoleID{roleID}, audit); err != nil {
				t.Fatal(err)
			}
			session, err := auth.CreateSession(ctx, user, "local", "", time.Hour, audit)
			if err != nil {
				t.Fatal(err)
			}
			actor := matrixActor{cookies: []*http.Cookie{{Name: "session", Value: session.Secret}}, csrf: session.CSRFSecret}
			base := fmt.Sprintf("/_internal/ui/v1/workspaces/%d", boot.WorkspaceID)
			request := func(method, path, body string, want int) string {
				t.Helper()
				response := serveMatrixWeb(app.Handler, actor, matrixRequest{method: method, path: path, body: body})
				if response.Code != want {
					t.Fatalf("%s %s: status %d, want %d: %s", method, path, response.Code, want, response.Body.String())
				}
				return response.Body.String()
			}
			list := request(http.MethodGet, base+"/clients", "", http.StatusOK)
			if !strings.Contains(list, "Owned Client") || strings.Contains(list, "Foreign Client") {
				t.Fatalf("client list leaked or omitted records: %s", list)
			}
			detail := request(http.MethodGet, base+"/clients/"+owned.ID.String()+"/detail", "", http.StatusOK)
			if !strings.Contains(detail, "Assigned Work") || strings.Contains(detail, "Foreign Work") {
				t.Fatalf("client detail engagement scope: %s", detail)
			}
			request(http.MethodGet, base+"/clients/"+foreign.ID.String()+"/detail", "", http.StatusNotFound)
			list = request(http.MethodGet, base+"/engagements", "", http.StatusOK)
			if !strings.Contains(list, "Assigned Work") || strings.Contains(list, "Foreign Work") {
				t.Fatalf("engagement list scope: %s", list)
			}
			request(http.MethodGet, base+"/engagements/"+assigned.ID.String()+"/detail", "", http.StatusOK)
			request(http.MethodGet, base+"/engagements/"+unassigned.ID.String()+"/detail", "", http.StatusNotFound)
			request(http.MethodGet, fmt.Sprintf("/_internal/ui/v1/workspaces/%d/clients", otherWorkspace), "", http.StatusNotFound)
			request(http.MethodPost, base+"/clients/"+owned.ID.String()+"/detail", fmt.Sprintf(`{"displayName":"Updated Client","version":%d}`, owned.Version), http.StatusOK)
			request(http.MethodPost, base+"/clients/"+foreign.ID.String()+"/detail", fmt.Sprintf(`{"displayName":"Forbidden","version":%d}`, foreign.Version), http.StatusNotFound)
			request(http.MethodPost, base+"/clients/"+owned.ID.String()+"/detail/timeline", `{"type":"note","text":"Scoped note"}`, http.StatusCreated)
			request(http.MethodPost, base+"/clients/"+foreign.ID.String()+"/detail/timeline", `{"type":"note","text":"Forbidden note"}`, http.StatusForbidden)
			request(http.MethodPost, base+"/clients/bulk-archive", fmt.Sprintf(`{"items":[{"clientId":%q}]}`, owned.ID.String()), http.StatusForbidden)
			noCSRF := actor
			noCSRF.csrf = ""
			response := serveMatrixWeb(app.Handler, noCSRF, matrixRequest{method: http.MethodPost, path: base + "/clients/" + owned.ID.String() + "/detail/timeline", body: `{"type":"note","text":"No CSRF"}`})
			if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "csrf-invalid") {
				t.Fatalf("missing CSRF: %d %s", response.Code, response.Body.String())
			}
			if err := auth.SetMemberWorkspaceRoles(ctx, owner, memberID, nil, audit); err != nil {
				t.Fatal(err)
			}
			request(http.MethodGet, base+"/clients/"+owned.ID.String()+"/detail", "", http.StatusForbidden)
			request(http.MethodPost, base+"/clients/"+owned.ID.String()+"/detail/timeline", `{"type":"note","text":"Revoked"}`, http.StatusForbidden)
		})
	}
}
