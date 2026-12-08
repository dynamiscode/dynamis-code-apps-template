package web

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestManagedFeatureControls(t *testing.T) {
	webHandler, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	handler := webHandler.Routes()
	ctx := context.Background()
	manager := mustPrincipal(t, auth, owner.UserID, workspace, identity.InvitationsManage)
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, manager, "owner@example.com", identity.ManagementGrants{Features: identity.ManagementRight{Exercise: true}}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := auth.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	target, err := auth.AcceptManagedWorkspaceInvitation(ctx, session.Secret, handoff.Token, handoff.Binding, identity.WorkspaceCreateInput{Name: "Feature target", Locale: "en"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces/" + target.String() + "/features"
	features, err := auth.InstalledManagedFeatures(ctx)
	if err != nil {
		t.Fatal(err)
	}
	feature := ""
	for _, installed := range features {
		if feature == "" || installed == "files" {
			feature = installed
		}
	}
	disabledFeature := "not-installed"
	if feature != "clients" {
		for _, installed := range features {
			if installed == "clients" {
				if _, err := db.ExecContext(ctx, `DELETE FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = ?`, database.MigrationClientsID); err != nil {
					t.Fatal(err)
				}
				disabledFeature = "clients"
			}
		}
	}
	post := func(feature, action, csrf string) *http.Response {
		t.Helper()
		_, revisions, err := auth.ManagedFeatureSnapshot(ctx, manager, target)
		if err != nil {
			t.Fatal(err)
		}
		return request(handler, http.MethodPost, path, url.Values{"csrf": {csrf}, "feature": {feature}, "action": {action}, "revision": {strconv.FormatInt(revisions[feature], 10)}}, cookies, nil).Result()
	}
	available := func(want bool) {
		t.Helper()
		got, err := auth.FeatureAvailable(ctx, target, feature)
		if err != nil || got != want {
			t.Fatalf("%s available = %v, err = %v; want %v", feature, got, err, want)
		}
	}

	page := request(handler, http.MethodGet, path, nil, cookies, nil)
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), `name="feature" value="`+disabledFeature+`"`) || (feature != "" && !strings.Contains(page.Body.String(), `name="feature" value="`+feature+`"`)) {
		t.Fatalf("installed feature controls: status %d", page.Code)
	}
	disabled := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "feature": {disabledFeature}, "action": {"restrict"}, "revision": {"0"}}, cookies, nil)
	if disabled.Code != http.StatusOK || !strings.Contains(disabled.Body.String(), "The restriction could not be changed.") {
		t.Fatalf("disabled feature request = %d or missing error", disabled.Code)
	}
	if got, err := auth.FeatureAvailable(ctx, target, disabledFeature); err != nil || !got {
		t.Fatalf("disabled feature was restricted: available=%v err=%v", got, err)
	}

	if feature != "" {
		restricted := post(feature, "restrict", session.CSRFSecret)
		defer restricted.Body.Close()
		if restricted.StatusCode != http.StatusOK {
			t.Fatalf("restrict = %d", restricted.StatusCode)
		}
		available(false)
		stale := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "feature": {feature}, "action": {"allow"}, "revision": {"0"}}, cookies, nil)
		if stale.Code != http.StatusOK || !strings.Contains(stale.Body.String(), "The reviewed settings or your authority changed. Review this update again before submitting.") {
			t.Fatalf("stale request did not offer recovery: status %d", stale.Code)
		}
		available(false)
		oldForm := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "feature": {feature}, "action": {"allow"}}, cookies, nil)
		if oldForm.Code != http.StatusOK || !strings.Contains(oldForm.Body.String(), "The reviewed settings or your authority changed.") {
			t.Fatalf("old form did not offer recovery: status %d", oldForm.Code)
		}
		available(false)
		invalidCSRF := post(feature, "allow", "invalid")
		defer invalidCSRF.Body.Close()
		if invalidCSRF.StatusCode != http.StatusForbidden {
			t.Fatalf("invalid CSRF = %d", invalidCSRF.StatusCode)
		}
		available(false)
		invalidAction := post(feature, "unknown", session.CSRFSecret)
		defer invalidAction.Body.Close()
		if invalidAction.StatusCode != http.StatusBadRequest {
			t.Fatalf("invalid action = %d", invalidAction.StatusCode)
		}
		available(false)
		failed := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "feature": {"not-installed"}, "action": {"allow"}, "revision": {"0"}}, cookies, nil)
		if failed.Code != http.StatusOK || !strings.Contains(failed.Body.String(), "The restriction could not be changed.") || strings.Contains(failed.Body.String(), "Feature restriction updated.") {
			t.Fatalf("failed save did not report failure: status %d", failed.Code)
		}
		available(false)
		allowed := post(feature, "allow", session.CSRFSecret)
		defer allowed.Body.Close()
		if allowed.StatusCode != http.StatusOK {
			t.Fatalf("allow = %d", allowed.StatusCode)
		}
		available(true)
	} else {
		t.Run("installed feature controls", func(t *testing.T) {
			t.Skip("no managed features installed")
		})
	}
	selfPath := "/workspaces/" + target.String() + "/settings/management/features"
	selfPage := request(handler, http.MethodGet, selfPath, nil, cookies, nil)
	if selfPage.Code != http.StatusOK || strings.Contains(selfPage.Body.String(), `name="feature"`) {
		t.Fatalf("managed workspace feature page exposed controls: %d", selfPage.Code)
	}
	selfPost := request(handler, http.MethodPost, selfPath, url.Values{"csrf": {session.CSRFSecret}, "feature": {feature}, "action": {"allow"}}, cookies, nil)
	if selfPost.Code != http.StatusMethodNotAllowed {
		t.Fatalf("managed workspace feature POST = %d", selfPost.Code)
	}

	if _, err := auth.UpdateManagedWorkspaceGrants(ctx, manager, target, 0, identity.ManagementGrants{}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	revoked := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "feature": {feature}, "action": {"restrict"}, "revision": {"0"}}, cookies, nil).Result()
	defer revoked.Body.Close()
	if revoked.StatusCode != http.StatusForbidden {
		t.Fatalf("revoked manager = %d", revoked.StatusCode)
	}
	if feature != "" {
		available(true)
	}
}
