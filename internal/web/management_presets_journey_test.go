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

func TestManagementPresetInvitationJourney(t *testing.T) {
	webHandler, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	var filesInstalled bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = '14a7899d-32f3-4281-b572-b8b1f4040613')`).Scan(&filesInstalled); err != nil {
		t.Fatal(err)
	}
	handler := webHandler.Routes()
	session, err := auth.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspace.String() + "/settings/managed-workspaces/presets"
	savedValues := url.Values{"csrf": {session.CSRFSecret}, "action": {"save"}, "name": {"Small"}, "grants_action": {"set"}, "limits_exercise": {"yes"}, "memberships_action": {"set"}, "memberships_value": {"3"}}
	if filesInstalled {
		savedValues.Set("file_bytes_action", "set")
		savedValues.Set("file_bytes_value", "1024")
	}
	saved := request(handler, http.MethodPost, base, savedValues, cookies, nil)
	match := regexp.MustCompile(`\?preset=([a-z0-9]+)`).FindStringSubmatch(saved.Body.String())
	if saved.Code != http.StatusOK || len(match) != 2 {
		t.Fatalf("save = %d: %s", saved.Code, saved.Body.String())
	}
	path := base + "/invite"
	unconfirmed := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"load"}, "selected_preset": {match[1]}, "email": {"owner@example.com"}, "memberships_value": {"7"}}, cookies, nil)
	selected := `<option value="` + match[1] + `" selected`
	if unconfirmed.Code != http.StatusOK || !strings.Contains(unconfirmed.Body.String(), "confirm before loading a preset") || !strings.Contains(unconfirmed.Body.String(), selected) || !strings.Contains(unconfirmed.Body.String(), `name="memberships_value" value="7"`) {
		t.Fatalf("unconfirmed load lost selection or edits: %d: %s", unconfirmed.Code, unconfirmed.Body.String())
	}
	for _, invalid := range []string{"", "invalid"} {
		refused := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"load"}, "selected_preset": {invalid}, "confirm_replace": {"yes"}, "email": {"owner@example.com"}}, cookies, nil)
		if refused.Code != http.StatusOK || !strings.Contains(refused.Body.String(), "confirm before loading a preset") || strings.Contains(refused.Body.String(), `name="review_token"`) {
			t.Fatalf("invalid preset %q was not refused: %d: %s", invalid, refused.Code, refused.Body.String())
		}
	}
	loaded := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"load"}, "selected_preset": {match[1]}, "confirm_replace": {"yes"}, "email": {"owner@example.com"}}, cookies, nil)
	if loaded.Code != http.StatusOK || !strings.Contains(loaded.Body.String(), `value="3"`) || filesInstalled && !strings.Contains(loaded.Body.String(), `value="1024"`) {
		t.Fatalf("load = %d: %s", loaded.Code, loaded.Body.String())
	}
	values := url.Values{"csrf": {session.CSRFSecret}, "action": {"review"}, "preset_id": {match[1]}, "email": {"owner@example.com"}, "grants_action": {"set"}, "limits_exercise": {"yes"}, "memberships_action": {"set"}, "memberships_value": {"3"}}
	if filesInstalled {
		values.Set("file_bytes_action", "set")
		values.Set("file_bytes_value", "1024")
	}
	reviewed := request(handler, http.MethodPost, path, values, cookies, nil)
	if reviewed.Code != http.StatusOK || !strings.Contains(reviewed.Body.String(), "Memberships") || !strings.Contains(reviewed.Body.String(), "Set 3") || filesInstalled && !strings.Contains(reviewed.Body.String(), "Set 1024") {
		t.Fatalf("review = %d: %s", reviewed.Code, reviewed.Body.String())
	}
	invitationToken := regexp.MustCompile(`name="review_token" value="([^"]+)"`).FindStringSubmatch(reviewed.Body.String())
	if len(invitationToken) != 2 {
		t.Fatalf("invitation review token missing: %s", reviewed.Body.String())
	}
	values.Set("review_token", invitationToken[1])
	values.Set("action", "send")
	values.Set("memberships_value", "4")
	refused := request(handler, http.MethodPost, path, values, cookies, nil)
	if refused.Code != http.StatusOK || !strings.Contains(refused.Body.String(), "reviewed settings or your authority changed") || !strings.Contains(refused.Body.String(), `value="4"`) {
		t.Fatalf("changed offer was not refused with edits preserved: %d %s", refused.Code, refused.Body.String())
	}
	values.Set("memberships_value", "3")
	values.Set("action", "review")
	reviewed = request(handler, http.MethodPost, path, values, cookies, nil)
	invitationToken = regexp.MustCompile(`name="review_token" value="([^"]+)"`).FindStringSubmatch(reviewed.Body.String())
	if len(invitationToken) != 2 {
		t.Fatalf("new invitation review token missing: %s", reviewed.Body.String())
	}
	values.Set("review_token", invitationToken[1])
	values.Set("action", "send")
	sent := request(handler, http.MethodPost, path, values, cookies, nil)
	link := regexp.MustCompile(`/managed-invitations/([A-Za-z0-9_-]+)`).FindStringSubmatch(sent.Body.String())
	if sent.Code != http.StatusOK || len(link) != 2 {
		t.Fatalf("send = %d: %s", sent.Code, sent.Body.String())
	}
	started := request(handler, http.MethodGet, link[0], nil, nil, nil)
	cookies = append(cookies, responseCookie(started, "managed_invitation_handoff"), responseCookie(started, "managed_invitation_binding"))
	offer := request(handler, http.MethodGet, managedInvitationContinuePath, nil, cookies, nil)
	if offer.Code != http.StatusOK || !strings.Contains(offer.Body.String(), "Set 3") || filesInstalled && !strings.Contains(offer.Body.String(), "Set 1024") {
		t.Fatalf("offer = %d: %s", offer.Code, offer.Body.String())
	}
	accepted := request(handler, http.MethodPost, managedInvitationContinuePath, url.Values{"csrf": {session.CSRFSecret}, "action": {"accept"}, "name": {"Child"}, "locale": {"en"}}, cookies, nil)
	if accepted.Code != http.StatusSeeOther {
		t.Fatalf("accept = %d: %s", accepted.Code, accepted.Body.String())
	}
	target := strings.TrimPrefix(accepted.Header().Get("Location"), "/workspaces/")
	target = strings.Split(target, "/")[0]
	applyPath := base + "/apply/" + target
	applyValues := url.Values{"csrf": {session.CSRFSecret}, "action": {"review"}, "preset_id": {match[1]}, "memberships_action": {"set"}, "memberships_value": {"4"}}
	preview := request(handler, http.MethodPost, applyPath, applyValues, cookies, nil)
	token := regexp.MustCompile(`name="review_token" value="([^"]+)"`).FindStringSubmatch(preview.Body.String())
	if preview.Code != http.StatusOK || len(token) != 2 || !strings.Contains(preview.Body.String(), "Set 4") || !strings.Contains(preview.Body.String(), "Target workspace: Child") {
		t.Fatalf("preview = %d: %s", preview.Code, preview.Body.String())
	}
	applyValues.Set("action", "apply")
	applyValues.Set("review_token", token[1])
	applied := request(handler, http.MethodPost, applyPath, applyValues, cookies, nil)
	if applied.Code != http.StatusOK || !strings.Contains(applied.Body.String(), "reviewed update was applied") {
		t.Fatalf("apply = %d: %s", applied.Code, applied.Body.String())
	}
	if filesInstalled {
		var retained int64
		if err := db.QueryRow(`SELECT retained_file_bytes_limit FROM managed_workspace_limits WHERE workspace_id = ?`, identity.ParseWorkspaceIDOrZero(target)).Scan(&retained); err != nil || retained != 1024 {
			t.Fatalf("omitted file limit changed: %d, %v", retained, err)
		}
	}
	stale := request(handler, http.MethodPost, applyPath, applyValues, cookies, nil)
	if stale.Code != http.StatusOK || !strings.Contains(stale.Body.String(), "reviewed settings or your authority changed") || !strings.Contains(stale.Body.String(), `value="4"`) {
		t.Fatalf("stale review = %d: %s", stale.Code, stale.Body.String())
	}
	var unset bool
	if filesInstalled {
		reset := url.Values{"csrf": {session.CSRFSecret}, "action": {"review"}, "file_bytes_action": {"reset"}}
		resetReview := request(handler, http.MethodPost, applyPath, reset, cookies, nil)
		resetToken := regexp.MustCompile(`name="review_token" value="([^"]+)"`).FindStringSubmatch(resetReview.Body.String())
		if len(resetToken) != 2 || !strings.Contains(resetReview.Body.String(), "Reset my control") {
			t.Fatalf("file reset review: %s", resetReview.Body.String())
		}
		reset.Set("action", "apply")
		reset.Set("review_token", resetToken[1])
		resetResult := request(handler, http.MethodPost, applyPath, reset, cookies, nil)
		if !strings.Contains(resetResult.Body.String(), "reviewed update was applied") {
			t.Fatalf("file reset: %s", resetResult.Body.String())
		}
		if err := db.QueryRow(`SELECT retained_file_bytes_limit IS NULL FROM managed_workspace_limits WHERE workspace_id = ?`, identity.ParseWorkspaceIDOrZero(target)).Scan(&unset); err != nil || !unset {
			t.Fatalf("file reset not applied: %v", err)
		}
	}
	expansion := url.Values{"csrf": {session.CSRFSecret}, "action": {"review"}, "preset_id": {match[1]}, "grants_action": {"set"}, "limits_exercise": {"yes"}, "features_exercise": {"yes"}, "memberships_action": {"set"}, "memberships_value": {"1"}}
	if filesInstalled {
		expansion.Set("file_bytes_action", "set")
		expansion.Set("file_bytes_value", "2048")
	}
	preview = request(handler, http.MethodPost, applyPath, expansion, cookies, nil)
	token = regexp.MustCompile(`name="review_token" value="([^"]+)"`).FindStringSubmatch(preview.Body.String())
	if preview.Code != http.StatusOK || len(token) != 2 || !strings.Contains(preview.Body.String(), "entire update awaits owner approval") {
		t.Fatalf("expansion preview = %d: %s", preview.Code, preview.Body.String())
	}
	expansion.Set("action", "apply")
	expansion.Set("review_token", token[1])
	pending := request(handler, http.MethodPost, applyPath, expansion, cookies, nil)
	if pending.Code != http.StatusOK || !strings.Contains(pending.Body.String(), "sent for owner approval") {
		t.Fatalf("pending = %d: %s", pending.Code, pending.Body.String())
	}
	if filesInstalled {
		if err := db.QueryRow(`SELECT retained_file_bytes_limit IS NULL FROM managed_workspace_limits WHERE workspace_id = ?`, identity.ParseWorkspaceIDOrZero(target)).Scan(&unset); err != nil || !unset {
			t.Fatalf("pending file limit applied prematurely: %v", err)
		}
	}
	ownerPath := "/workspaces/" + target + "/settings/management"
	ownerReview := request(handler, http.MethodGet, ownerPath, nil, cookies, nil)
	proposal := regexp.MustCompile(`name="proposal" value="([^"]+)"`).FindStringSubmatch(ownerReview.Body.String())
	if ownerReview.Code != http.StatusOK || len(proposal) != 2 || !strings.Contains(ownerReview.Body.String(), "Set 1") || filesInstalled && !strings.Contains(ownerReview.Body.String(), "Set 2048") {
		t.Fatalf("owner review = %d: %s", ownerReview.Code, ownerReview.Body.String())
	}
	rejected := request(handler, http.MethodPost, ownerPath, url.Values{"csrf": {session.CSRFSecret}, "action": {"reject"}, "proposal": {proposal[1]}}, cookies, nil)
	if rejected.Code != http.StatusOK || strings.Contains(rejected.Body.String(), "Set 1") {
		t.Fatalf("rejection = %d: %s", rejected.Code, rejected.Body.String())
	}
	if filesInstalled {
		if err := db.QueryRow(`SELECT retained_file_bytes_limit IS NULL FROM managed_workspace_limits WHERE workspace_id = ?`, identity.ParseWorkspaceIDOrZero(target)).Scan(&unset); err != nil || !unset {
			t.Fatalf("rejected file limit was applied: %v", err)
		}
	}
	expansion.Set("action", "review")
	preview = request(handler, http.MethodPost, applyPath, expansion, cookies, nil)
	token = regexp.MustCompile(`name="review_token" value="([^"]+)"`).FindStringSubmatch(preview.Body.String())
	if len(token) != 2 {
		t.Fatalf("second review failed: %s", preview.Body.String())
	}
	expansion.Set("action", "apply")
	expansion.Set("review_token", token[1])
	pending = request(handler, http.MethodPost, applyPath, expansion, cookies, nil)
	if !strings.Contains(pending.Body.String(), "sent for owner approval") {
		t.Fatalf("second request failed: %s", pending.Body.String())
	}
	if _, err := db.Exec(`UPDATE management_preset_proposals SET expires_at = '2000-01-01T00:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	expired := request(handler, http.MethodGet, ownerPath, nil, cookies, nil)
	if expired.Code != http.StatusOK || !strings.Contains(expired.Body.String(), "This request expired") || strings.Contains(expired.Body.String(), `value="approve"`) {
		t.Fatalf("expired review = %d: %s", expired.Code, expired.Body.String())
	}
}

func TestManagementPresetUnavailableFileLimitPreservesInvitation(t *testing.T) {
	webHandler, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	if _, err := db.Exec(`DELETE FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = '14a7899d-32f3-4281-b572-b8b1f4040613'`); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces/presets/invite"
	values := url.Values{"csrf": {session.CSRFSecret}, "action": {"review"}, "email": {"owner@example.com"}, "grants_action": {"set"}, "limits_exercise": {"yes"}, "file_bytes_action": {"set"}, "file_bytes_value": {"0"}}
	response := request(webHandler.Routes(), http.MethodPost, path, values, cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, "Files control is unavailable") || !strings.Contains(body, `value="owner@example.com"`) || !strings.Contains(body, `name="file_bytes_value" value="0"`) {
		t.Fatalf("unavailable file limit = %d: %s", response.Code, body)
	}
}

func TestManagementPresetDraftRecoveryAndAccess(t *testing.T) {
	webHandler, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	session, err := auth.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler := webHandler.Routes()
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspace.String() + "/settings/managed-workspaces/presets"
	draft := url.Values{"csrf": {session.CSRFSecret}, "action": {"save"}, "name": {"Draft"}, "description": {"Keep this description"}, "memberships_action": {"set"}, "memberships_value": {"-1"}}
	failed := request(handler, http.MethodPost, base, draft, cookies, nil)
	if failed.Code != http.StatusOK || !strings.Contains(failed.Body.String(), `value="Draft"`) || !strings.Contains(failed.Body.String(), "Keep this description") || !strings.Contains(failed.Body.String(), `name="memberships_value" value="-1"`) {
		t.Fatalf("invalid save lost draft: %d: %s", failed.Code, failed.Body.String())
	}
	draft.Set("memberships_value", "3")
	saved := request(handler, http.MethodPost, base, draft, cookies, nil)
	match := regexp.MustCompile(`\?preset=([a-z0-9]+)`).FindStringSubmatch(saved.Body.String())
	if saved.Code != http.StatusOK || len(match) != 2 {
		t.Fatalf("corrected save failed: %d: %s", saved.Code, saved.Body.String())
	}
	values := url.Values{"csrf": {session.CSRFSecret}, "action": {"review"}, "preset_id": {match[1]}, "email": {"owner@example.com"}, "grants_action": {"set"}, "limits_exercise": {"yes"}, "memberships_action": {"set"}, "memberships_value": {"3"}}
	reviewed := request(handler, http.MethodPost, base+"/invite", values, cookies, nil)
	token := regexp.MustCompile(`name="review_token" value="([^"]+)"`).FindStringSubmatch(reviewed.Body.String())
	if reviewed.Code != http.StatusOK || len(token) != 2 {
		t.Fatalf("review before delete failed: %d: %s", reviewed.Code, reviewed.Body.String())
	}
	deleted := request(handler, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {"delete"}, "preset_id": {match[1]}, "confirm_delete": {"yes"}}, cookies, nil)
	if deleted.Code != http.StatusOK || strings.Contains(deleted.Body.String(), "?preset="+match[1]) {
		t.Fatalf("delete failed: %d: %s", deleted.Code, deleted.Body.String())
	}
	stale := request(handler, http.MethodPost, base+"/invite", url.Values{"csrf": {session.CSRFSecret}, "action": {"load"}, "selected_preset": {match[1]}, "confirm_replace": {"yes"}, "email": {"owner@example.com"}, "memberships_value": {"7"}}, cookies, nil)
	if stale.Code != http.StatusOK || !strings.Contains(stale.Body.String(), `value="owner@example.com"`) || !strings.Contains(stale.Body.String(), `name="memberships_value" value="7"`) || strings.Contains(stale.Body.String(), `name="review_token"`) {
		t.Fatalf("stale selection lost draft: %d: %s", stale.Code, stale.Body.String())
	}
	failedReview := request(handler, http.MethodPost, base+"/invite", values, cookies, nil)
	if failedReview.Code != http.StatusOK || strings.Contains(failedReview.Body.String(), `name="review_token"`) || !strings.Contains(failedReview.Body.String(), `value="detach"`) || !strings.Contains(failedReview.Body.String(), `name="memberships_value" value="3"`) {
		t.Fatalf("deleted preset review lost draft or recovery: %d: %s", failedReview.Code, failedReview.Body.String())
	}
	values.Set("action", "detach")
	detached := request(handler, http.MethodPost, base+"/invite", values, cookies, nil)
	if detached.Code != http.StatusOK || !strings.Contains(detached.Body.String(), `name="preset_id" value=""`) || !strings.Contains(detached.Body.String(), `value="owner@example.com"`) || !strings.Contains(detached.Body.String(), `name="memberships_value" value="3"`) {
		t.Fatalf("detach lost draft: %d: %s", detached.Code, detached.Body.String())
	}
	values.Del("preset_id")
	values.Set("action", "send")
	values.Set("review_token", token[1])
	refused := request(handler, http.MethodPost, base+"/invite", values, cookies, nil)
	if refused.Code != http.StatusOK || strings.Contains(refused.Body.String(), "/managed-invitations/") {
		t.Fatalf("old review authorized detached draft: %d: %s", refused.Code, refused.Body.String())
	}
	values.Set("action", "review")
	values.Del("review_token")
	recovered := request(handler, http.MethodPost, base+"/invite", values, cookies, nil)
	newToken := regexp.MustCompile(`name="review_token" value="([^"]+)"`).FindStringSubmatch(recovered.Body.String())
	if recovered.Code != http.StatusOK || len(newToken) != 2 || !strings.Contains(recovered.Body.String(), "Set 3") {
		t.Fatalf("detached draft could not be reviewed: %d: %s", recovered.Code, recovered.Body.String())
	}
	values.Set("action", "send")
	values.Set("review_token", newToken[1])
	sent := request(handler, http.MethodPost, base+"/invite", values, cookies, nil)
	if sent.Code != http.StatusOK || !strings.Contains(sent.Body.String(), "/managed-invitations/") {
		t.Fatalf("detached draft could not be sent: %d: %s", sent.Code, sent.Body.String())
	}
	if got := request(handler, http.MethodGet, base+"?preset="+match[1], nil, cookies, nil); got.Code != http.StatusNotFound {
		t.Fatalf("deleted preset = %d", got.Code)
	}
	if got := request(handler, http.MethodGet, base+"/apply/invalid", nil, cookies, nil); got.Code != http.StatusBadRequest {
		t.Fatalf("invalid target = %d", got.Code)
	}
	if got := request(handler, http.MethodGet, base+"/apply/"+workspace.String(), nil, cookies, nil); got.Code != http.StatusForbidden {
		t.Fatalf("unmanaged target = %d", got.Code)
	}
	if _, err := db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, identity.Viewer, workspace, owner.UserID); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{base, base + "/invite", base + "/apply/" + workspace.String()} {
		if got := request(handler, http.MethodGet, path, nil, cookies, nil); got.Code != http.StatusForbidden {
			t.Fatalf("viewer access to %s = %d", path, got.Code)
		}
	}
}
