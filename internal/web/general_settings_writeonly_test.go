package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestGeneralSettingsWriteOnlyConcealsExistingValues(t *testing.T) {
	ctx := context.Background()
	handler, db, auth, _, workspace, owner := emailWebTest(t)
	writer := writeOnlySession(t, auth, owner, identity.WorkspaceUpdate)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := db.Exec(`UPDATE workspaces SET locale = ? WHERE id = ?`, "es", workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_notification_preferences (workspace_id, user_id, notification_type, enabled, updated_at) VALUES (?, ?, ?, ?, ?)`, workspace, writer.UserID, "private-preference-marker", true, now); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: writer.Secret}, {Name: "csrf", Value: writer.CSRFSecret}, {Name: "locale", Value: "en"}}
	base := "/workspaces/" + workspace.String() + "/settings/general"
	page := request(handler, http.MethodGet, base, nil, cookies, nil)
	selectedSpanish := regexp.MustCompile(`<option[^>]*(value="es"[^>]*selected|selected[^>]*value="es")`)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `name="locale"`) || selectedSpanish.MatchString(page.Body.String()) || strings.Contains(page.Body.String(), "private-preference-marker") || strings.Contains(page.Body.String(), "settings-records") {
		t.Fatalf("write-only general settings = %d, %s", page.Code, page.Body.String())
	}
	response := request(handler, http.MethodPost, base, url.Values{"csrf": {writer.CSRFSecret}, "locale": {"en"}}, cookies, nil)
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
		t.Fatalf("write-only locale update = %d, %s", response.Code, response.Body.String())
	}
	var locale string
	if err := db.QueryRow(`SELECT locale FROM workspaces WHERE id = ?`, workspace).Scan(&locale); err != nil || locale != "en" {
		t.Fatalf("workspace locale = %q, %v", locale, err)
	}
	var deniedUser identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "denied-general@example.com", now).Scan(&deniedUser); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, workspace, deniedUser, identity.Member, now); err != nil {
		t.Fatal(err)
	}
	denied, err := auth.CreateSession(ctx, deniedUser, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	deniedCookies := []*http.Cookie{{Name: "session", Value: denied.Secret}, {Name: "csrf", Value: denied.CSRFSecret}}
	if got := request(handler, http.MethodGet, base, nil, deniedCookies, nil); got.Code != http.StatusForbidden {
		t.Fatalf("general settings without permission = %d", got.Code)
	}
	if got := request(handler, http.MethodPost, base, url.Values{"csrf": {denied.CSRFSecret}, "locale": {"es"}}, deniedCookies, nil); got.Code != http.StatusForbidden {
		t.Fatalf("locale update without permission = %d", got.Code)
	}
}
