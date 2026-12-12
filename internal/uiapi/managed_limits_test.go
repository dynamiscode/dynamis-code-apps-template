package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type managedLimitsFixture struct {
	handler http.Handler
	service *identity.Service
	db      *sql.DB
	owner   identity.BootstrapResult
	target  identity.WorkspaceID
	denied  identity.WorkspaceID
	secret  string
	csrf    string
}

func seedManagedTargetGrants(t *testing.T, db *sql.DB, manager identity.WorkspaceID, name, grants string) identity.WorkspaceID {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var target identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, name, now).Scan(&target); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, target, manager, now, grants); err != nil {
		t.Fatal(err)
	}
	return target
}

const limitsExerciseGrants = `{"limits":{"exercise":true,"delegate":false},"features":{"exercise":false,"delegate":false},"connections":{"exercise":false,"delegate":false}}`
const limitsDeniedGrants = `{"limits":{"exercise":false,"delegate":false},"features":{"exercise":false,"delegate":false},"connections":{"exercise":false,"delegate":false}}`

func newManagedLimitsFixture(t *testing.T) managedLimitsFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	target := seedManagedTargetGrants(t, db, owner.WorkspaceID, "Managed WS", limitsExerciseGrants)
	denied := seedManagedTargetGrants(t, db, owner.WorkspaceID, "Denied WS", limitsDeniedGrants)
	return managedLimitsFixture{
		handler: New(service, "service-secret", "https://app.example"),
		service: service, db: db, owner: owner, target: target, denied: denied,
		secret: session.Secret, csrf: session.CSRFSecret,
	}
}

func (f managedLimitsFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	reader := strings.NewReader(body)
	request := httptest.NewRequest(method, prefix+path, reader)
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func (f managedLimitsFixture) limitsPath(target identity.WorkspaceID) string {
	return fmt.Sprintf("/workspaces/%d/settings/managed-workspaces/%d/limits", f.owner.WorkspaceID, target)
}

func (f managedLimitsFixture) actor(t *testing.T) identity.Principal {
	t.Helper()
	actor, err := f.service.Authorize(context.Background(), f.owner.UserID, f.owner.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	return actor
}

func TestManagedLimitsLoadSaveValidationStaleAndDenied(t *testing.T) {
	f := newManagedLimitsFixture(t)
	ctx := context.Background()
	path := f.limitsPath(f.target)

	response := f.request(http.MethodGet, path, "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("load status = %d: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["targetId"] != float64(f.target) || body["targetName"] != "Managed WS" || body["editable"] != true {
		t.Fatalf("load = %v", body)
	}
	direct, _ := body["direct"].(map[string]any)
	if direct == nil || direct["descendants"] != nil || direct["memberships"] != nil {
		t.Fatalf("direct = %v, want unlimited nils", body["direct"])
	}
	if body["revision"] != float64(0) {
		t.Fatalf("revision = %v, want 0", body["revision"])
	}

	// Per-field validation from Go parsing.
	response = f.request(http.MethodPost, path, `{"descendants":"-1","memberships":"1.5","revision":0}`, f.secret, f.csrf)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid status = %d: %s", response.Code, response.Body.String())
	}
	var problem map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	fields, _ := problem["fields"].(map[string]any)
	if fields["descendants"] == nil || fields["memberships"] == nil {
		t.Fatalf("fields = %v, want descendants and memberships", problem)
	}
	view, err := f.service.ManagedLimits(ctx, f.actor(t), f.target)
	if err != nil || view.Direct.Descendants != nil || view.Direct.Memberships != nil {
		t.Fatalf("invalid save changed limits: %+v %v", view.Direct, err)
	}

	// Missing CSRF is forbidden.
	response = f.request(http.MethodPost, path, `{"descendants":"3","memberships":"5","revision":0}`, f.secret, "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("no-csrf status = %d: %s", response.Code, response.Body.String())
	}

	// Valid save: blank memberships means unlimited.
	response = f.request(http.MethodPost, path, `{"descendants":"3","memberships":"","revision":0}`, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("save status = %d: %s", response.Code, response.Body.String())
	}
	saved := decodeJSON(t, response)
	savedDirect, _ := saved["direct"].(map[string]any)
	if savedDirect["descendants"] != float64(3) || savedDirect["memberships"] != nil {
		t.Fatalf("saved direct = %v", saved["direct"])
	}
	if saved["revision"] == float64(0) {
		t.Fatalf("saved revision = %v, want bumped", saved["revision"])
	}

	// Stale revision cannot revert the newer change.
	response = f.request(http.MethodPost, path, `{"descendants":"8","memberships":"9","revision":0}`, f.secret, f.csrf)
	if response.Code != http.StatusConflict {
		t.Fatalf("stale status = %d: %s", response.Code, response.Body.String())
	}
	var stale map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &stale); err != nil {
		t.Fatal(err)
	}
	if stale["code"] != "limits-stale" {
		t.Fatalf("stale code = %v", stale)
	}
	view, err = f.service.ManagedLimits(ctx, f.actor(t), f.target)
	if err != nil || view.Direct.Descendants == nil || *view.Direct.Descendants != 3 {
		t.Fatalf("stale save changed limits: %+v %v", view.Direct, err)
	}

	// Missing revision is stale, like the legacy page.
	response = f.request(http.MethodPost, path, `{"descendants":"4","memberships":"5"}`, f.secret, f.csrf)
	if response.Code != http.StatusConflict {
		t.Fatalf("missing-revision status = %d: %s", response.Code, response.Body.String())
	}

	// No applicable limits grant: denied on load and save.
	deniedPath := f.limitsPath(f.denied)
	response = f.request(http.MethodGet, deniedPath, "", f.secret, "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("denied load status = %d: %s", response.Code, response.Body.String())
	}
	response = f.request(http.MethodPost, deniedPath, `{"descendants":"3","memberships":"5","revision":0}`, f.secret, f.csrf)
	if response.Code != http.StatusForbidden {
		t.Fatalf("denied save status = %d: %s", response.Code, response.Body.String())
	}
}

func TestManagedLimitsPreviewApplyToken(t *testing.T) {
	f := newManagedLimitsFixture(t)
	ctx := context.Background()
	path := f.limitsPath(f.target)
	previewPath := path + "/preview"
	applyPath := path + "/apply"
	body := `{"descendants":"3","memberships":"","revision":0}`

	// Preview without CSRF is denied, like grants preview.
	if response := f.request(http.MethodPost, previewPath, body, f.secret, ""); response.Code != http.StatusForbidden {
		t.Fatalf("preview without CSRF status = %d: %s", response.Code, response.Body.String())
	}
	// Stale revision at preview is the existing 409 limits-stale.
	response := f.request(http.MethodPost, previewPath, `{"descendants":"3","revision":9}`, f.secret, f.csrf)
	if response.Code != http.StatusConflict {
		t.Fatalf("stale preview status = %d: %s", response.Code, response.Body.String())
	}
	// Invalid fields are the existing 422 field errors.
	response = f.request(http.MethodPost, previewPath, `{"descendants":"-1","revision":0}`, f.secret, f.csrf)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid preview status = %d: %s", response.Code, response.Body.String())
	}

	response = f.request(http.MethodPost, previewPath, body, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("preview status = %d: %s", response.Code, response.Body.String())
	}
	preview := decodeJSON(t, response)
	token, _ := preview["reviewToken"].(string)
	if token == "" || preview["expiresAt"] == nil || preview["revision"] != float64(0) {
		t.Fatalf("preview = %v", preview)
	}
	previewLimits, _ := preview["limits"].(map[string]any)
	if previewLimits["descendants"] != float64(3) || previewLimits["memberships"] != nil {
		t.Fatalf("preview limits = %v", preview["limits"])
	}

	apply := func(payload string) *httptest.ResponseRecorder {
		return f.request(http.MethodPost, applyPath, payload, f.secret, f.csrf)
	}
	// Missing token mirrors grants apply: 400, review first.
	if response := apply(body); response.Code != http.StatusBadRequest {
		t.Fatalf("apply without token status = %d: %s", response.Code, response.Body.String())
	}
	// Tampered signature is stale, and changes nothing.
	tampered := token[:len(token)-1]
	if token[len(token)-1] == 'A' {
		tampered += "B"
	} else {
		tampered += "A"
	}
	if response := apply(`{"descendants":"3","memberships":"","revision":0,"reviewToken":"` + tampered + `"}`); response.Code != http.StatusConflict {
		t.Fatalf("tampered apply status = %d: %s", response.Code, response.Body.String())
	}
	// Altered draft against the token is stale too.
	if response := apply(`{"descendants":"4","memberships":"","revision":0,"reviewToken":"` + token + `"}`); response.Code != http.StatusConflict {
		t.Fatalf("altered apply status = %d: %s", response.Code, response.Body.String())
	}
	view, err := f.service.ManagedLimits(ctx, f.actor(t), f.target)
	if err != nil || view.Direct.Descendants != nil {
		t.Fatalf("rejected applies changed limits: %+v %v", view.Direct, err)
	}

	// Reviewed apply persists and bumps the revision, like the legacy save.
	response = apply(`{"descendants":"3","memberships":"","revision":0,"reviewToken":"` + token + `"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("apply status = %d: %s", response.Code, response.Body.String())
	}
	applied := decodeJSON(t, response)
	appliedDirect, _ := applied["direct"].(map[string]any)
	if appliedDirect["descendants"] != float64(3) || applied["revision"] == float64(0) {
		t.Fatalf("applied = %v", applied)
	}
	revision := int64(applied["revision"].(float64))

	// Replaying the token at the old revision is stale.
	if response := apply(`{"descendants":"3","memberships":"","revision":0,"reviewToken":"` + token + `"}`); response.Code != http.StatusConflict {
		t.Fatalf("replay apply status = %d: %s", response.Code, response.Body.String())
	}

	// An expired token is stale even at the current revision.
	handler := &Handler{secret: "service-secret"}
	three := int64(5)
	expired := handler.issueManagedLimitsReviewToken(f.actor(t), f.target, identity.ManagedWorkspaceLimits{Descendants: &three}, revision, time.Now().UTC().Add(-time.Hour))
	payload := fmt.Sprintf(`{"descendants":"5","revision":%d,"reviewToken":%q}`, revision, expired)
	if response := apply(payload); response.Code != http.StatusConflict {
		t.Fatalf("expired apply status = %d: %s", response.Code, response.Body.String())
	}

	// No applicable limits grant: preview is denied.
	deniedPreview := f.limitsPath(f.denied) + "/preview"
	if response := f.request(http.MethodPost, deniedPreview, body, f.secret, f.csrf); response.Code != http.StatusForbidden {
		t.Fatalf("denied preview status = %d: %s", response.Code, response.Body.String())
	}
}
