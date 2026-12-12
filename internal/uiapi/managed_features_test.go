package uiapi

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func (f presetApplyFixture) featuresPath() string {
	return fmt.Sprintf("/workspaces/%d/settings/managed-workspaces/%d/features", f.owner.WorkspaceID, f.target)
}

func featureEntry(t *testing.T, body map[string]any, name string) map[string]any {
	t.Helper()
	for _, item := range body["features"].([]any) {
		entry := item.(map[string]any)
		if entry["name"] == name {
			return entry
		}
	}
	t.Fatalf("feature %q missing in %v", name, body["features"])
	return nil
}

func TestManagedFeaturesToggleStaleAndDenied(t *testing.T) {
	f := newPresetApplyFixture(t)
	ctx := context.Background()
	path := f.featuresPath()

	response := f.request(http.MethodGet, path, "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("load status = %d: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["targetId"] != float64(f.target) || body["targetName"] != "Managed WS" || body["manager"] != true {
		t.Fatalf("load context: %v", body)
	}
	installed, err := f.service.InstalledManagedFeatures(ctx)
	if err != nil || len(installed) == 0 {
		t.Fatalf("installed features: %v %v", installed, err)
	}
	feature := installed[0]
	entry := featureEntry(t, body, feature)
	if entry["restricted"] != false || entry["revision"] != float64(0) {
		t.Fatalf("initial entry: %v", entry)
	}

	// Mutation without CSRF is denied and changes nothing.
	response = f.request(http.MethodPost, path, fmt.Sprintf(`{"feature":%q,"restricted":true,"revision":0}`, feature), f.secret, "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("restrict without CSRF status = %d: %s", response.Code, response.Body.String())
	}

	// Missing revision is the legacy stale state.
	response = f.request(http.MethodPost, path, fmt.Sprintf(`{"feature":%q,"restricted":true}`, feature), f.secret, f.csrf)
	if response.Code != http.StatusConflict || problemCode(t, response) != "managed-feature-stale" {
		t.Fatalf("restrict without revision status = %d: %s", response.Code, response.Body.String())
	}

	// Restrict succeeds and returns the refreshed context.
	response = f.request(http.MethodPost, path, fmt.Sprintf(`{"feature":%q,"restricted":true,"revision":0}`, feature), f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("restrict status = %d: %s", response.Code, response.Body.String())
	}
	body = decodeJSON(t, response)
	entry = featureEntry(t, body, feature)
	restrictions := entry["restrictions"].([]any)
	restrictedRevision := entry["revision"].(float64)
	if entry["restricted"] != true || entry["direct"] != true || restrictedRevision <= 0 || len(restrictions) != 1 {
		t.Fatalf("restricted entry: %v", entry)
	}
	restriction := restrictions[0].(map[string]any)
	if restriction["managingWorkspaceName"] != "Alpha" || restriction["direct"] != true {
		t.Fatalf("restriction source: %v", restriction)
	}
	if available, err := f.service.FeatureAvailable(ctx, f.target, feature); err != nil || available {
		t.Fatalf("feature available after restrict = %v err=%v", available, err)
	}

	// Stale revision is rejected without changing state.
	response = f.request(http.MethodPost, path, fmt.Sprintf(`{"feature":%q,"restricted":false,"revision":0}`, feature), f.secret, f.csrf)
	if response.Code != http.StatusConflict || problemCode(t, response) != "managed-feature-stale" {
		t.Fatalf("stale allow status = %d: %s", response.Code, response.Body.String())
	}
	if available, _ := f.service.FeatureAvailable(ctx, f.target, feature); available {
		t.Fatal("stale allow changed the restriction")
	}

	// Unknown (not installed) features fail closed without state change.
	response = f.request(http.MethodPost, path, `{"feature":"not-installed","restricted":true,"revision":0}`, f.secret, f.csrf)
	if response.Code != http.StatusConflict || problemCode(t, response) != "managed-feature-unavailable" {
		t.Fatalf("uninstalled restrict status = %d: %s", response.Code, response.Body.String())
	}
	if available, err := f.service.FeatureAvailable(ctx, f.target, "not-installed"); err != nil || !available {
		t.Fatalf("uninstalled feature state = %v err=%v", available, err)
	}

	// Allowing with the current revision clears the direct restriction.
	response = f.request(http.MethodPost, path, fmt.Sprintf(`{"feature":%q,"restricted":false,"revision":%d}`, feature, int64(restrictedRevision)), f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("allow status = %d: %s", response.Code, response.Body.String())
	}
	entry = featureEntry(t, decodeJSON(t, response), feature)
	if entry["restricted"] != false || entry["revision"].(float64) <= restrictedRevision {
		t.Fatalf("allowed entry: %v", entry)
	}

	// Non-manager viewer in the managing workspace is denied on read.
	viewerID := insertHomeViewer(t, f.db, f.owner.WorkspaceID, "viewer2@example.com", []identity.Permission{identity.WorkspaceRead})
	viewerSession, err := f.service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	response = f.request(http.MethodGet, path, "", viewerSession.Secret, "")
	if response.Code != http.StatusForbidden || problemCode(t, response) != "managed-features-denied" {
		t.Fatalf("viewer status = %d: %s", response.Code, response.Body.String())
	}

	// Signed out is 401.
	response = f.request(http.MethodGet, path, "", "", "")
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d: %s", response.Code, response.Body.String())
	}
}
