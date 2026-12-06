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
	handler, auth, workspace, owner := testWeb(t, 10)
	session, err := auth.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspace.String() + "/settings/managed-workspaces/presets"
	saved := request(handler, http.MethodPost, base, url.Values{"csrf": {session.CSRFSecret}, "action": {"save"}, "name": {"Small"}, "grants_action": {"set"}, "limits_exercise": {"yes"}, "memberships_action": {"set"}, "memberships_value": {"3"}}, cookies, nil)
	match := regexp.MustCompile(`\?preset=([a-z0-9]+)`).FindStringSubmatch(saved.Body.String())
	if saved.Code != http.StatusOK || len(match) != 2 {
		t.Fatalf("save = %d: %s", saved.Code, saved.Body.String())
	}
	path := base + "/invite"
	loaded := request(handler, http.MethodPost, path, url.Values{"csrf": {session.CSRFSecret}, "action": {"load"}, "selected_preset": {match[1]}, "confirm_replace": {"yes"}, "email": {"owner@example.com"}}, cookies, nil)
	if loaded.Code != http.StatusOK || !strings.Contains(loaded.Body.String(), `value="3"`) {
		t.Fatalf("load = %d: %s", loaded.Code, loaded.Body.String())
	}
	values := url.Values{"csrf": {session.CSRFSecret}, "action": {"review"}, "preset_id": {match[1]}, "email": {"owner@example.com"}, "grants_action": {"set"}, "limits_exercise": {"yes"}, "memberships_action": {"set"}, "memberships_value": {"3"}}
	reviewed := request(handler, http.MethodPost, path, values, cookies, nil)
	if reviewed.Code != http.StatusOK || !strings.Contains(reviewed.Body.String(), "Memberships") || !strings.Contains(reviewed.Body.String(), "Set 3") {
		t.Fatalf("review = %d: %s", reviewed.Code, reviewed.Body.String())
	}
	values.Set("action", "send")
	sent := request(handler, http.MethodPost, path, values, cookies, nil)
	link := regexp.MustCompile(`/managed-invitations/([A-Za-z0-9_-]+)`).FindStringSubmatch(sent.Body.String())
	if sent.Code != http.StatusOK || len(link) != 2 {
		t.Fatalf("send = %d: %s", sent.Code, sent.Body.String())
	}
	started := request(handler, http.MethodGet, link[0], nil, nil, nil)
	cookies = append(cookies, responseCookie(started, "managed_invitation_handoff"), responseCookie(started, "managed_invitation_binding"))
	offer := request(handler, http.MethodGet, managedInvitationContinuePath, nil, cookies, nil)
	if offer.Code != http.StatusOK || !strings.Contains(offer.Body.String(), "Set 3") {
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
	if preview.Code != http.StatusOK || len(token) != 2 || !strings.Contains(preview.Body.String(), "Set 4") {
		t.Fatalf("preview = %d: %s", preview.Code, preview.Body.String())
	}
	applyValues.Set("action", "apply")
	applyValues.Set("review_token", token[1])
	applied := request(handler, http.MethodPost, applyPath, applyValues, cookies, nil)
	if applied.Code != http.StatusOK || !strings.Contains(applied.Body.String(), "reviewed update was applied") {
		t.Fatalf("apply = %d: %s", applied.Code, applied.Body.String())
	}
	stale := request(handler, http.MethodPost, applyPath, applyValues, cookies, nil)
	if stale.Code != http.StatusOK || !strings.Contains(stale.Body.String(), "request or your authority changed") || !strings.Contains(stale.Body.String(), `value="4"`) {
		t.Fatalf("stale review = %d: %s", stale.Code, stale.Body.String())
	}
	expansion := url.Values{"csrf": {session.CSRFSecret}, "action": {"review"}, "preset_id": {match[1]}, "grants_action": {"set"}, "limits_exercise": {"yes"}, "features_exercise": {"yes"}, "memberships_action": {"set"}, "memberships_value": {"1"}}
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
	ownerPath := "/workspaces/" + target + "/settings/management"
	ownerReview := request(handler, http.MethodGet, ownerPath, nil, cookies, nil)
	proposal := regexp.MustCompile(`name="proposal" value="([^"]+)"`).FindStringSubmatch(ownerReview.Body.String())
	if ownerReview.Code != http.StatusOK || len(proposal) != 2 || !strings.Contains(ownerReview.Body.String(), "Set 1") {
		t.Fatalf("owner review = %d: %s", ownerReview.Code, ownerReview.Body.String())
	}
	rejected := request(handler, http.MethodPost, ownerPath, url.Values{"csrf": {session.CSRFSecret}, "action": {"reject"}, "proposal": {proposal[1]}}, cookies, nil)
	if rejected.Code != http.StatusOK || strings.Contains(rejected.Body.String(), "Set 1") {
		t.Fatalf("rejection = %d: %s", rejected.Code, rejected.Body.String())
	}
}
