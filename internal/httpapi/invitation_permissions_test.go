package httpapi_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
	httpcore "example.com/dynamis-code/apps-template/internal/httpapi/core"
	"example.com/dynamis-code/apps-template/internal/identity"
	identityusecases "example.com/dynamis-code/apps-template/internal/identity/usecases"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

type invitationCaptureMailer struct {
	count int
	body  string
}

func (m *invitationCaptureMailer) Send(_ context.Context, _, _, body string) error {
	m.count++
	m.body = body
	return nil
}

func TestInvitationRESTNarrowTokenScopes(t *testing.T) {
	_, db, workspace, ownerToken := testHandler(t)
	ctx := context.Background()
	workspaceID := identity.ParseWorkspaceIDOrZero(workspace)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	mailer := &invitationCaptureMailer{}
	managedEmail := workspaceemail.NewService(db, config.SQLite, auth,
		secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion),
		mailer, slog.Default())
	router := httpapi.NewRouter(httpapi.Core{DB: db, Identity: auth, Mailer: mailer, Config: config.HTTP{
		RequestsPerMinute: 1000, AuthRequestsPerMin: 100, MaxConcurrent: 10, MaxBodyBytes: 1024, RequestTimeout: time.Second,
	}})
	if err := httpcore.Register(router, auth, nil, scheduling.NewService(db, auth), nil, managedEmail); err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	descriptors, err := identityusecases.UseCases(auth)
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, auth, usecases.WithIdempotencyStore(usecases.NewMemoryIdempotencyStore(nil), time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := httpapi.MountUseCaseAPIRoutes(router, registry, kernel, usecases.Exposure{}); err != nil {
		t.Fatal(err)
	}
	mux := router.Handler()
	for _, role := range []struct{ id, grants string }{
		{"manager", `[{"Permission":"invitations:read"},{"Permission":"invitations:create"},{"Permission":"invitations:resend"},{"Permission":"invitations:delete"}]`},
		{"offered", `[]`},
	} {
		if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id,id,version,name,parents,grants) VALUES (?,?,1,?,'[]',?)`, workspaceID, role.id, role.id, role.grants); err != nil {
			t.Fatal(err)
		}
	}
	var manager identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email,created_at) VALUES ('manager@example.com',?) RETURNING id`, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES (?,?,'member',?) RETURNING id`, workspaceID, manager, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id,member_id,role_id) VALUES (?,?,'manager')`, workspaceID, member); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, manager, workspaceID, "invitations:create")
	if err != nil {
		t.Fatal(err)
	}
	tokens := map[identity.Permission]string{}
	for _, permission := range []identity.Permission{"invitations:read", "invitations:create", "invitations:resend", "invitations:delete"} {
		token, err := auth.CreateAPIToken(ctx, actor, string(permission), []identity.Permission{permission}, nil, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		tokens[permission] = token.Secret
	}
	replaceToken, err := auth.CreateAPIToken(ctx, actor, "replace", []identity.Permission{"invitations:create", "invitations:delete"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + workspace + "/invitations"
	body := `{"email":"invitee@example.com","role":"member","roleIds":["offered"]}`
	assertBlind := func(label string, response *httptest.ResponseRecorder) {
		t.Helper()
		if response.Code != http.StatusNoContent || response.Body.Len() != 0 || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s status = %d, body length = %d", label, response.Code, response.Body.Len())
		}
	}
	created := serveAuthorized(mux, http.MethodPost, path, body, tokens["invitations:create"], nil)
	assertBlind("create", created)
	if mailer.count != 1 || !strings.Contains(mailer.body, "/invitations/") {
		t.Fatal("blind creation did not deliver invitation")
	}
	assertBlind("duplicate", serveAuthorized(mux, http.MethodPost, path, body, tokens["invitations:create"], nil))
	if mailer.count != 1 {
		t.Fatal("duplicate creation sent another invitation")
	}
	if got := serveAuthorized(mux, http.MethodPost, path, body, ownerToken, nil); got.Code != http.StatusConflict {
		t.Fatalf("readable duplicate status = %d", got.Code)
	}
	if got := serveAuthorized(mux, http.MethodGet, path, "", tokens["invitations:create"], nil); got.Code != http.StatusForbidden {
		t.Fatalf("create token read = %d", got.Code)
	}
	listed := serveAuthorized(mux, http.MethodGet, path, "", tokens["invitations:read"], nil)
	var page struct {
		Invitations []struct {
			ID string `json:"id"`
		} `json:"invitations"`
	}
	if listed.Code != http.StatusOK || json.Unmarshal(listed.Body.Bytes(), &page) != nil || len(page.Invitations) != 1 {
		t.Fatalf("read token list = %d", listed.Code)
	}
	id := page.Invitations[0].ID
	resendPath := path + "/" + id + "/resend"
	if got := serveAuthorized(mux, http.MethodPost, resendPath, "", tokens["invitations:create"], nil); got.Code != http.StatusForbidden {
		t.Fatalf("create token resend = %d", got.Code)
	}
	assertBlind("resend", serveAuthorized(mux, http.MethodPost, resendPath, "", tokens["invitations:resend"], nil))
	if mailer.count != 2 || !strings.Contains(mailer.body, "/invitations/") {
		t.Fatal("blind resend did not deliver invitation")
	}
	secret := mailer.body[strings.LastIndex(mailer.body, "/")+1:]
	assertBlind("missing resend", serveAuthorized(mux, http.MethodPost, path+"/invalid/resend", "", tokens["invitations:resend"], nil))
	if got := serveAuthorized(mux, http.MethodPost, path+"/invalid/resend", "", ownerToken, nil); got.Code != http.StatusNotFound {
		t.Fatalf("readable missing resend status = %d", got.Code)
	}
	if got := serveAuthorized(mux, http.MethodDelete, path+"/"+id, "", tokens["invitations:read"], nil); got.Code != http.StatusForbidden {
		t.Fatalf("read token revoke = %d", got.Code)
	}
	assertBlind("missing revoke", serveAuthorized(mux, http.MethodDelete, path+"/invalid", "", tokens["invitations:delete"], nil))
	visible := serveAuthorized(mux, http.MethodPost, path, `{"email":"visible@example.com","role":"member","roleIds":["offered"]}`, ownerToken, nil)
	var visibleInvitation struct {
		Invitation struct {
			ID string `json:"id"`
		} `json:"invitation"`
	}
	if visible.Code != http.StatusCreated || json.Unmarshal(visible.Body.Bytes(), &visibleInvitation) != nil || visibleInvitation.Invitation.ID == "" {
		t.Fatalf("readable create status = %d", visible.Code)
	}
	detailed := serveAuthorized(mux, http.MethodPost, path+"/"+visibleInvitation.Invitation.ID+"/resend", "", ownerToken, nil)
	if detailed.Code != http.StatusOK || !strings.Contains(detailed.Body.String(), `"invitationUrl"`) {
		t.Fatalf("readable resend status = %d", detailed.Code)
	}
	var ownerID identity.UserID
	if err := db.QueryRow(`SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'`, workspaceID).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, ownerID, workspaceID, "invitations:create")
	if err != nil {
		t.Fatal(err)
	}
	admin, err := auth.CreateInvitation(ctx, owner, "admin@example.com", identity.Admin, 0, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	replacement := `{"email":"different@example.com","role":"member","roleIds":["offered"],"replaceInvitationId":"` + admin.ID.String() + `"}`
	assertBlind("missing replacement", serveAuthorized(mux, http.MethodPost, path, replacement, replaceToken.Secret, nil))
	if got := serveAuthorized(mux, http.MethodPost, path, replacement, tokens["invitations:create"], nil); got.Code != http.StatusForbidden {
		t.Fatalf("replace without delete scope = %d", got.Code)
	}
	assertBlind("unauthorized target", serveAuthorized(mux, http.MethodPost, path+"/"+admin.ID.String()+"/resend", "", tokens["invitations:resend"], nil))
	assertBlind("revoke", serveAuthorized(mux, http.MethodDelete, path+"/"+admin.ID.String(), "", tokens["invitations:delete"], nil))
	assertBlind("already revoked", serveAuthorized(mux, http.MethodDelete, path+"/"+admin.ID.String(), "", tokens["invitations:delete"], nil))
	if _, err := db.Exec(`CREATE TRIGGER fail_invitation_resend BEFORE UPDATE OF secret_hash ON invitations BEGIN SELECT RAISE(FAIL, 'storage unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	if got := serveAuthorized(mux, http.MethodPost, resendPath, "", tokens["invitations:resend"], nil); got.Code == http.StatusNoContent {
		t.Fatal("storage failure reported as successful blind resend")
	}
	if _, err := db.Exec(`DROP TRIGGER fail_invitation_resend`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"invitations:resend"}]' WHERE workspace_id = ? AND id = 'manager'`, workspaceID); err != nil {
		t.Fatal(err)
	}
	var recipient identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email,email_verified_at,created_at) VALUES ('invitee@example.com',?,?) RETURNING id`, time.Now().UTC().Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano)).Scan(&recipient); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.AcceptInvitation(ctx, secret, recipient, identity.AuditContext{}); err != nil {
		t.Fatalf("resend issuer acceptance: %v", err)
	}
}
