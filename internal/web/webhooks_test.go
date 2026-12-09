package web

import (
	"context"
	"database/sql"
	"errors"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/webhooks"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestWebhooksBrowserLifecycleAndRedaction(t *testing.T) {
	handler, db, auth, service, workspaceID, owner, _ := webhookWebTest(t)
	ctx := context.Background()
	token, err := auth.CreateAPIToken(ctx, mustPrincipal(t, auth, owner.UserID, workspaceID, "clients:read"), "webhook authority", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspaceID.String() + "/settings/webhooks"

	page := request(handler, http.MethodGet, base, nil, cookies, nil)
	if page.Code != http.StatusOK || page.Header().Get("Cache-Control") != "no-store" || strings.Contains(page.Body.String(), "data-webmcp-page") {
		t.Fatalf("webhooks page = %d, headers=%v, body=%s", page.Code, page.Header(), page.Body.String())
	}
	if !strings.Contains(page.Body.String(), token.ID.String()) || strings.Contains(page.Body.String(), token.Secret) {
		t.Fatalf("token selector missing metadata or exposed secret: %s", page.Body.String())
	}
	assertAccessiblePage(t, page.Body.String(), "HTTPS endpoint")
	if !strings.Contains(page.Body.String(), `<html lang="en">`) || !strings.Contains(page.Body.String(), `class="card"`) || !strings.Contains(page.Body.String(), `name="csrf"`) {
		t.Fatalf("webhooks page missing theme, card, or ordinary CSRF form: %s", page.Body.String())
	}
	if !strings.Contains(page.Body.String(), `for="webhook-name"`) || !strings.Contains(page.Body.String(), `id="webhook-name"`) || !strings.Contains(page.Body.String(), `class="input`) || !strings.Contains(page.Body.String(), `for="webhook-url"`) || !strings.Contains(page.Body.String(), `id="webhook-url"`) {
		t.Fatalf("webhook labels and input classes are not associated: %s", page.Body.String())
	}
	if strings.Contains(page.Body.String(), `aria-describedby=""`) {
		t.Fatalf("webhook page contains empty accessibility references: %s", page.Body.String())
	}
	spanishCookies := append(append([]*http.Cookie(nil), cookies...), &http.Cookie{Name: "locale", Value: "es"})
	spanish := request(handler, http.MethodGet, base, nil, spanishCookies, nil)
	if spanish.Code != http.StatusOK || spanish.Header().Get("Content-Language") != "es" || !hasHTMLRootLang(spanish.Body.String(), "es") || !strings.Contains(spanish.Body.String(), "Crear webhook") {
		t.Fatalf("Spanish webhook page = %d language=%q, %s", spanish.Code, spanish.Header().Get("Content-Language"), spanish.Body.String())
	}
	if !strings.Contains(page.Body.String(), `aria-current="page" href="`+base+`"`) {
		t.Fatalf("webhooks navigation missing current state: %s", page.Body.String())
	}

	withoutCSRF := request(handler, http.MethodPost, base, url.Values{
		"action": {"create"}, "name": {"blocked"}, "url": {"https://hooks.example.test"}, "events": {"client.created"},
	}, cookies, nil)
	if withoutCSRF.Code != http.StatusForbidden {
		t.Fatalf("missing webhook CSRF = %d", withoutCSRF.Code)
	}

	invalid := request(handler, http.MethodPost, base, url.Values{
		"action": {"create"}, "csrf": {session.CSRFSecret}, "name": {"invalid"}, "url": {"https://hooks.example.test"}, "events": {"unknown"},
	}, cookies, nil)
	if invalid.Code != http.StatusUnprocessableEntity || !strings.Contains(invalid.Body.String(), "webhook input is invalid") {
		t.Fatalf("invalid webhook = %d, %s", invalid.Code, invalid.Body.String())
	}

	createNonce := webhookFormNonce(t, page.Body.String(), base)
	created := request(handler, http.MethodPost, base, url.Values{
		"action": {"create"}, "csrf": {session.CSRFSecret}, "name": {"items"},
		"url": {"https://hooks.example.test/events"}, "events": {"client.created", "client.deleted"}, "token_id": {token.ID.String()}, "form_nonce": {createNonce},
	}, cookies, nil)
	if created.Code != http.StatusOK || created.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("create webhook = %d, headers=%v, body=%s", created.Code, created.Header(), created.Body.String())
	}
	secret := webhookSecret(t, created.Body.String())
	if !strings.Contains(created.Body.String(), "Copy this webhook secret now") || !strings.Contains(created.Body.String(), "rotate the secret") {
		t.Fatalf("create response lacks one-time secret warning: %s", created.Body.String())
	}
	listed := request(handler, http.MethodGet, base, nil, cookies, nil)
	if strings.Contains(listed.Body.String(), secret) || !strings.Contains(listed.Body.String(), "client.deleted") || !strings.Contains(listed.Body.String(), "Delivery authorization active") {
		t.Fatalf("webhook list secret/events = %s", listed.Body.String())
	}
	registered, err := service.List(ctx, mustPrincipal(t, auth, owner.UserID, workspaceID, identity.WebhooksRead), workspaceID)
	if err != nil || len(registered) != 1 {
		t.Fatalf("registered webhooks = %+v, %v", registered, err)
	}
	webhookID := registered[0].ID.String()
	rotateNonce := webhookFormNonce(t, created.Body.String(), base+"/"+webhookID)
	replayed := request(handler, http.MethodPost, base, url.Values{
		"action": {"create"}, "csrf": {session.CSRFSecret}, "name": {"items"},
		"url": {"https://hooks.example.test/events"}, "events": {"client.created", "client.deleted"}, "token_id": {token.ID.String()}, "form_nonce": {createNonce},
	}, cookies, nil)
	if replayed.Code != http.StatusConflict || strings.Contains(replayed.Body.String(), secret) {
		t.Fatalf("create replay = %d", replayed.Code)
	}
	changed := request(handler, http.MethodPost, base, url.Values{
		"action": {"create"}, "csrf": {session.CSRFSecret}, "name": {"changed"},
		"url": {"https://hooks.example.test/events"}, "events": {"client.created"}, "token_id": {token.ID.String()}, "form_nonce": {createNonce},
	}, cookies, nil)
	if changed.Code != http.StatusConflict {
		t.Fatalf("changed create replay = %d", changed.Code)
	}

	rotated := request(handler, http.MethodPost, base+"/"+webhookID, url.Values{
		"action": {"rotate"}, "csrf": {session.CSRFSecret}, "form_nonce": {rotateNonce},
	}, cookies, nil)
	if rotated.Code != http.StatusOK || rotated.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("rotate webhook = %d, headers=%v, body=%s", rotated.Code, rotated.Header(), rotated.Body.String())
	}
	rotatedSecret := webhookSecret(t, rotated.Body.String())
	if rotatedSecret == secret || strings.Contains(request(handler, http.MethodGet, base, nil, cookies, nil).Body.String(), rotatedSecret) {
		t.Fatalf("rotated secret was not one-time: %q", rotatedSecret)
	}
	rotationReplay := request(handler, http.MethodPost, base+"/"+webhookID, url.Values{
		"action": {"rotate"}, "csrf": {session.CSRFSecret}, "form_nonce": {rotateNonce},
	}, cookies, nil)
	if rotationReplay.Code != http.StatusConflict || strings.Contains(rotationReplay.Body.String(), rotatedSecret) {
		t.Fatalf("rotate replay = %d", rotationReplay.Code)
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	var eventKey int64
	if err := db.QueryRow(`INSERT INTO webhook_events (workspace_id, event_type, created_at)
		VALUES (?, ?, ?) RETURNING id`, registered[0].WorkspaceID, "client.created", now).Scan(&eventKey); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO webhook_deliveries (
		webhook_id, event_id, event_type, payload, attempt_count, status,
		next_attempt_at, last_status_code, last_error, created_at, delivered_at
	) VALUES (?, ?, ?, ?, ?, ?, NULL, ?, ?, ?, NULL)`,
		int64(registered[0].ID), eventKey, "client.created",
		`{"privatePayload":"must not render"}`, 3, "failed", 500, "network-error", now)
	if err != nil {
		t.Fatal(err)
	}
	history := request(handler, http.MethodGet, base+"/"+webhookID+"/deliveries", nil, cookies, nil)
	if history.Code != http.StatusOK || history.Header().Get("Cache-Control") != "no-store" || !strings.Contains(history.Body.String(), "Could not reach the endpoint. Check its address and network access.") || !strings.Contains(history.Body.String(), "500") || strings.Contains(history.Body.String(), "must not render") || strings.Contains(history.Body.String(), "network-error") {
		t.Fatalf("delivery history redaction = %d, %s", history.Code, history.Body.String())
	}
	if strings.Contains(history.Body.String(), `<html lang="en">`) == false || !strings.Contains(history.Body.String(), `<table class="table">`) {
		t.Fatalf("delivery history missing themed table: %s", history.Body.String())
	}
	spanishHistory := request(handler, http.MethodGet, base+"/"+webhookID+"/deliveries", nil, spanishCookies, nil)
	if !strings.Contains(spanishHistory.Body.String(), "No se pudo conectar con el endpoint.") {
		t.Fatalf("Spanish delivery history = %d, %s", spanishHistory.Code, spanishHistory.Body.String())
	}
	longError := strings.Repeat("hidden-internal-detail", 1000)
	if _, err := db.Exec(`UPDATE webhook_deliveries SET last_error = ? WHERE webhook_id = ?`, longError, registered[0].ID); err != nil {
		t.Fatal(err)
	}
	if response := request(handler, http.MethodGet, base+"/"+webhookID+"/deliveries", nil, cookies, nil); response.Code != http.StatusOK || strings.Contains(response.Body.String(), "hidden-internal-detail") || !strings.Contains(response.Body.String(), "Delivery failed. Check the endpoint and delivery settings.") {
		t.Fatalf("delivery history did not redact an unknown error: status %d", response.Code)
	}
	for _, state := range []struct {
		status, label string
		attempts      int
	}{
		{"pending", "Pending", 1},
		{"delivered", "Delivered", 2},
		{"failed", "Failed", 5},
	} {
		if _, err := db.Exec(`UPDATE webhook_deliveries SET status = ?, attempt_count = ? WHERE webhook_id = ?`, state.status, state.attempts, registered[0].ID); err != nil {
			t.Fatal(err)
		}
		response := request(handler, http.MethodGet, base+"/"+webhookID+"/deliveries", nil, cookies, nil)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), ">"+state.label+"<") || strings.Contains(response.Body.String(), "hidden-internal-detail") {
			t.Fatalf("delivery %s history status = %d or missing label or redaction", state.status, response.Code)
		}
	}
	if err := auth.RevokeAPIToken(ctx, mustPrincipal(t, auth, owner.UserID, workspaceID, "clients:read"), token.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	revoked := request(handler, http.MethodGet, base, nil, cookies, nil)
	if !strings.Contains(revoked.Body.String(), "Credential revoked.") || strings.Contains(revoked.Body.String(), token.Secret) {
		t.Fatalf("revoked webhook status = %d, %s", revoked.Code, revoked.Body.String())
	}
	revokedSpanish := request(handler, http.MethodGet, base, nil, spanishCookies, nil)
	if !strings.Contains(revokedSpanish.Body.String(), "Credencial revocada.") {
		t.Fatalf("Spanish revoked webhook status = %d, %s", revokedSpanish.Code, revokedSpanish.Body.String())
	}

	otherWorkspace := strings.Repeat("f", 32)
	if response := request(handler, http.MethodGet, "/workspaces/"+otherWorkspace+"/settings/webhooks", nil, cookies, nil); response.Code != http.StatusNotFound {
		t.Fatalf("wrong workspace webhook access = %d", response.Code)
	}
	principal := mustPrincipal(t, auth, owner.UserID, workspaceID, identity.InvitationsManage)
	roleID := fixtureWorkspaceRole(t, auth, principal)
	memberInvitation, err := auth.CreateInvitation(ctx, principal, "member@example.com", identity.Member, time.Hour, identity.AuditContext{}, roleID)
	if err != nil {
		t.Fatal(err)
	}
	memberID, _, err := auth.CreateInvitedLocalUser(ctx, fixtureInvitationProof(t, auth, memberInvitation.Secret), "long-enough-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	memberSession, err := auth.CreateSession(ctx, memberID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if response := request(handler, http.MethodGet, base, nil, []*http.Cookie{{Name: "session", Value: memberSession.Secret}, {Name: "csrf", Value: memberSession.CSRFSecret}}, nil); response.Code != http.StatusForbidden {
		t.Fatalf("member webhook access = %d", response.Code)
	}

	unconfirmedDelete := request(handler, http.MethodPost, base+"/"+webhookID, url.Values{
		"action": {"delete"}, "csrf": {session.CSRFSecret},
	}, spanishCookies, nil)
	if unconfirmedDelete.Code != http.StatusUnprocessableEntity || unconfirmedDelete.Header().Get("Content-Language") != "es" || !strings.Contains(unconfirmedDelete.Body.String(), "Confirma que quieres eliminar este webhook") {
		t.Fatalf("unconfirmed delete = %d, %s", unconfirmedDelete.Code, unconfirmedDelete.Body.String())
	}
	remaining, err := service.List(ctx, mustPrincipal(t, auth, owner.UserID, workspaceID, identity.WebhooksRead), workspaceID)
	if err != nil || len(remaining) != 1 || remaining[0].ID.String() != webhookID {
		t.Fatalf("unconfirmed delete registrations = %+v, %v", remaining, err)
	}
	deleted := request(handler, http.MethodPost, base+"/"+webhookID, url.Values{
		"action": {"delete"}, "csrf": {session.CSRFSecret}, "confirm_delete": {"yes"},
	}, cookies, nil)
	if deleted.Code != http.StatusSeeOther || deleted.Header().Get("Location") != base {
		t.Fatalf("delete webhook = %d, location=%q", deleted.Code, deleted.Header().Get("Location"))
	}
	if response := request(handler, http.MethodGet, base+"/"+webhookID+"/deliveries", nil, cookies, nil); response.Code != http.StatusNotFound {
		t.Fatalf("deleted webhook history = %d", response.Code)
	}
}

func TestWebhookSecretSurvivesReadbackFailure(t *testing.T) {
	handler, db, auth, service, workspaceID, owner, rawHandler := webhookWebTest(t)
	ctx := context.Background()
	token, err := auth.CreateAPIToken(ctx, mustPrincipal(t, auth, owner.UserID, workspaceID, "clients:read"), "webhook authority", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspaceID.String() + "/settings/webhooks"
	page := request(handler, http.MethodGet, base, nil, cookies, nil)
	createNonce := webhookFormNonce(t, page.Body.String(), base)
	rawHandler.webhooks = failingWebhookManager{service: service, listErr: errors.New("webhook list unavailable"), secretConfigured: true}
	created := request(handler, http.MethodPost, base, url.Values{
		"action": {"create"}, "csrf": {session.CSRFSecret}, "name": {"readback"},
		"url": {"https://hooks.example.test"}, "events": {"client.created"}, "token_id": {token.ID.String()}, "form_nonce": {createNonce},
	}, cookies, nil)
	if created.Code != http.StatusOK || !strings.Contains(created.Body.String(), "The webhook was saved") {
		t.Fatalf("create readback failure = %d, %s", created.Code, created.Body.String())
	}
	secret := webhookSecret(t, created.Body.String())
	if strings.Contains(created.Body.String(), "No webhooks yet.") || !strings.Contains(created.Body.String(), secret) {
		t.Fatalf("create readback fallback = %s", created.Body.String())
	}
	var webhookKey int64
	if err := db.QueryRow(`SELECT id FROM webhooks WHERE name = ?`, "readback").Scan(&webhookKey); err != nil {
		t.Fatal(err)
	}
	webhookID := webhooks.WebhookID(webhookKey).String()
	rawHandler.webhooks = failingWebhookManager{service: service, secretConfigured: true}
	rotatePage := request(handler, http.MethodGet, base, nil, cookies, nil)
	rotateNonce := webhookFormNonce(t, rotatePage.Body.String(), base+"/"+webhookID)
	rawHandler.webhooks = failingWebhookManager{service: service, listErr: errors.New("webhook list unavailable"), secretConfigured: true}

	rotated := request(handler, http.MethodPost, base+"/"+webhookID, url.Values{
		"action": {"rotate"}, "csrf": {session.CSRFSecret}, "form_nonce": {rotateNonce},
	}, cookies, nil)
	if rotated.Code != http.StatusOK || !strings.Contains(rotated.Body.String(), "The webhook was saved") {
		t.Fatalf("rotate readback failure = %d, %s", rotated.Code, rotated.Body.String())
	}
	rotatedSecret := webhookSecret(t, rotated.Body.String())
	if rotatedSecret == secret || !strings.Contains(rotated.Body.String(), rotatedSecret) {
		t.Fatalf("rotate readback fallback = %s", rotated.Body.String())
	}
}

func TestWebhookCreateFailureRetainsNonSecretDraft(t *testing.T) {
	handler, _, auth, service, workspaceID, owner, raw := webhookWebTest(t)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspaceID, identity.WebhooksRead)
	token, err := auth.CreateAPIToken(ctx, principal, "authority", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspaceID.String() + "/settings/webhooks"
	for _, tc := range []struct {
		name    string
		failure error
		message string
	}{
		{"invalid endpoint", nil, "The webhook input is invalid."},
		{"operational failure", errors.New("private failure detail"), "The webhook could not be created."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw.webhooks = webhookActionFailure{webhookManager: service, action: "create", err: tc.failure}
			if tc.failure == nil {
				raw.webhooks = service
			}
			page := request(handler, http.MethodGet, base, nil, cookies, nil)
			response := request(handler, http.MethodPost, base, url.Values{
				"action": {"create"}, "csrf": {session.CSRFSecret}, "form_nonce": {webhookFormNonce(t, page.Body.String(), base)},
				"name": {"Draft & name"}, "url": {"http://hooks.example.test/events"}, "events": {"client.created", "client.deleted"},
				"token_id": {token.ID.String()}, "secret": {"submitted-secret"}, "token": {"submitted-token"},
			}, cookies, nil)
			body := response.Body.String()
			if response.Code != http.StatusUnprocessableEntity || !strings.Contains(body, tc.message) {
				t.Fatalf("failure status = %d, expected %q", response.Code, tc.message)
			}
			for _, field := range []struct{ id, value string }{
				{"webhook-name", "Draft &amp; name"}, {"webhook-url", "http://hooks.example.test/events"},
			} {
				tag := regexp.MustCompile(`<input[^>]*id="` + field.id + `"[^>]*>`).FindString(body)
				if !strings.Contains(tag, `value="`+field.value+`"`) {
					t.Errorf("%s did not retain its value: %s", field.id, tag)
				}
			}
			for _, event := range []struct {
				name    string
				checked bool
			}{{"client.created", true}, {"client.updated", false}, {"client.archived", false}, {"client.deleted", true}} {
				tag := regexp.MustCompile(`<input[^>]*value="` + regexp.QuoteMeta(event.name) + `"[^>]*>`).FindString(body)
				if tag == "" || strings.Contains(tag, `checked="checked"`) != event.checked {
					t.Errorf("event %s has wrong selection: %s", event.name, tag)
				}
			}
			option := regexp.MustCompile(`<option[^>]*value="` + regexp.QuoteMeta(token.ID.String()) + `"[^>]*>`).FindString(body)
			if option == "" || strings.Contains(option, "selected") || strings.Contains(body, token.Secret) || strings.Contains(body, "submitted-secret") || strings.Contains(body, "submitted-token") || strings.Contains(body, "private failure detail") || strings.Contains(body, "Copy this webhook secret now") {
				t.Fatal("failure retained a token selection or exposed a secret")
			}
			registered, err := service.List(ctx, principal, workspaceID)
			if err != nil || len(registered) != 0 {
				t.Fatalf("failed create registered a webhook: %v, %v", registered, err)
			}
		})
	}
}

func TestWebhookSecretKeyErrorIsActionable(t *testing.T) {
	handler, _, auth, service, workspaceID, owner, rawHandler := webhookWebTest(t)
	ctx := context.Background()
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspaceID.String() + "/settings/webhooks"
	rawHandler.webhooks = failingWebhookManager{service: service, createErr: webhooks.ErrSecretKey}

	page := request(handler, http.MethodGet, base, nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `id="webhook-secret-key-warning"`) || !strings.Contains(page.Body.String(), "Webhook configuration required") || !strings.Contains(page.Body.String(), "ENCRYPTION_KEY") || !strings.Contains(page.Body.String(), `value="create"`) || !strings.Contains(page.Body.String(), `disabled`) {
		t.Fatalf("missing webhook secret key page = %d, %s", page.Code, page.Body.String())
	}

	response := request(handler, http.MethodPost, base, url.Values{
		"action": {"create"}, "csrf": {session.CSRFSecret}, "name": {"items"},
		"url": {"https://hooks.example.test"}, "events": {"client.created"},
	}, cookies, nil)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "ENCRYPTION_KEY") {
		t.Fatalf("webhook secret key error = %d, %s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "<h1>Request failed</h1>") || !strings.Contains(response.Body.String(), "<h1>Webhooks</h1>") {
		t.Fatalf("webhook secret key error left the settings page: %s", response.Body.String())
	}
}

func TestWebhookDeniedAndFailedActions(t *testing.T) {
	handler, _, auth, service, workspaceID, owner, raw := webhookWebTest(t)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspaceID, identity.WebhooksRead)
	token, err := auth.CreateAPIToken(ctx, principal, "authority", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	created, err := service.Create(ctx, principal, workspaceID, webhooks.CreateInput{
		Name: "history", URL: "https://hooks.example.test", Events: []string{"client.created"}, TokenID: token.ID,
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	base := "/workspaces/" + workspaceID.String() + "/settings/webhooks"
	target := base + "/" + created.ID.String()
	for _, tc := range []struct {
		name, path, action string
		err                error
		status             int
		message            string
	}{
		{"create denied", base, "create", identity.ErrForbidden, http.StatusForbidden, ""},
		{"create key failure", base, "create", webhooks.ErrSecretKey, http.StatusUnprocessableEntity, "Check the encryption key configuration."},
		{"rotate denied", target, "rotate", identity.ErrForbidden, http.StatusForbidden, ""},
		{"rotate key failure", target, "rotate", webhooks.ErrSecretKey, http.StatusUnprocessableEntity, "Check the encryption key configuration."},
		{"delete denied", target, "delete", identity.ErrForbidden, http.StatusForbidden, ""},
		{"delete failure", target, "delete", errors.New("private failure detail"), http.StatusUnprocessableEntity, "The webhook could not be deleted."},
		{"history denied", target + "/deliveries", "history", identity.ErrForbidden, http.StatusForbidden, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw.webhooks = webhookActionFailure{webhookManager: service, action: tc.action, err: tc.err}
			method := http.MethodPost
			if tc.action == "history" {
				method = http.MethodGet
			}
			response := request(handler, method, tc.path, url.Values{
				"csrf": {session.CSRFSecret}, "action": {tc.action}, "confirm_delete": {"yes"},
			}, cookies, nil)
			body := response.Body.String()
			if response.Code != tc.status || (tc.message != "" && !strings.Contains(body, tc.message)) {
				t.Fatalf("status = %d, want %d; expected message %q", response.Code, tc.status, tc.message)
			}
			if strings.Contains(body, "private failure detail") || strings.Contains(body, token.Secret) || strings.Contains(body, created.Secret) {
				t.Fatal("failure response exposed private data")
			}
		})
	}
}

type webhookActionFailure struct {
	webhookManager
	action string
	err    error
}

func (f webhookActionFailure) Create(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input webhooks.CreateInput, audit identity.AuditContext) (webhooks.NewWebhook, error) {
	if f.action == "create" {
		return webhooks.NewWebhook{}, f.err
	}
	return f.webhookManager.Create(ctx, actor, workspaceID, input, audit)
}

func (f webhookActionFailure) RotateSecretFromBrowser(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, webhookID webhooks.WebhookID, audit identity.AuditContext, browser webhooks.BrowserMutation) (string, error) {
	if f.action == "rotate" {
		return "", f.err
	}
	return f.webhookManager.RotateSecretFromBrowser(ctx, actor, workspaceID, webhookID, audit, browser)
}

func (f webhookActionFailure) Delete(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, webhookID webhooks.WebhookID, audit identity.AuditContext) error {
	if f.action == "delete" {
		return f.err
	}
	return f.webhookManager.Delete(ctx, actor, workspaceID, webhookID, audit)
}

func (f webhookActionFailure) ListDeliveries(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, webhookID webhooks.WebhookID) ([]webhooks.Delivery, error) {
	if f.action == "history" {
		return nil, f.err
	}
	return f.webhookManager.ListDeliveries(ctx, actor, workspaceID, webhookID)
}

type failingWebhookManager struct {
	service          *webhooks.Service
	listErr          error
	createErr        error
	secretConfigured bool
}

func (f failingWebhookManager) SecretKeyConfigured() bool {
	return f.secretConfigured
}

func (f failingWebhookManager) BrowserForm(sessionID string, workspaceID identity.WorkspaceID, action string, target webhooks.WebhookID) (string, error) {
	return f.service.BrowserForm(sessionID, workspaceID, action, target)
}

func (f failingWebhookManager) RotateSecretFromBrowser(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, webhookID webhooks.WebhookID, audit identity.AuditContext, browser webhooks.BrowserMutation) (string, error) {
	return f.service.RotateSecretFromBrowser(ctx, actor, workspaceID, webhookID, audit, browser)
}

func (f failingWebhookManager) List(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]webhooks.Webhook, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.service.List(ctx, actor, workspaceID)
}

func (f failingWebhookManager) ListDeliveries(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, webhookID webhooks.WebhookID) ([]webhooks.Delivery, error) {
	return f.service.ListDeliveries(ctx, actor, workspaceID, webhookID)
}

func (f failingWebhookManager) Create(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input webhooks.CreateInput, audit identity.AuditContext) (webhooks.NewWebhook, error) {
	if f.createErr != nil {
		return webhooks.NewWebhook{}, f.createErr
	}
	return f.service.Create(ctx, actor, workspaceID, input, audit)
}

func (f failingWebhookManager) RotateSecret(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, webhookID webhooks.WebhookID, audit identity.AuditContext) (string, error) {
	return f.service.RotateSecret(ctx, actor, workspaceID, webhookID, audit)
}

func (f failingWebhookManager) Delete(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, webhookID webhooks.WebhookID, audit identity.AuditContext) error {
	return f.service.Delete(ctx, actor, workspaceID, webhookID, audit)
}

func webhookWebTest(t *testing.T) (http.Handler, *sql.DB, *identity.Service, *webhooks.Service, identity.WorkspaceID, identity.BootstrapResult, *Handler) {
	t.Helper()
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, cfg.Database.Driver); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	service := webhooks.NewService(db, cfg.Database.Driver, auth, secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion), nil)
	handler, err := NewHandlerWithServices(auth, nil, nil, cfg.HTTP, "", "", nil, service)
	if err != nil {
		t.Fatal(err)
	}
	return handler.Routes(), db, auth, service, owner.WorkspaceID, owner, handler
}

func webhookFormNonce(t *testing.T, body, action string) string {
	t.Helper()
	re := regexp.MustCompile(`<form action="` + regexp.QuoteMeta(action) + `"[^>]*>[^<]*(?:<input[^>]*>[^<]*)*<input[^>]*name="form_nonce" value="([^"]+)"`)
	match := re.FindStringSubmatch(body)
	if len(match) != 2 {
		t.Fatalf("form nonce missing for %s", action)
	}
	return match[1]
}

func webhookSecret(t *testing.T, body string) string {
	t.Helper()
	start := strings.Index(body, "whsec_")
	if start < 0 {
		t.Fatalf("webhook secret missing: %s", body)
	}
	end := strings.IndexByte(body[start:], '<')
	if end < 0 {
		t.Fatalf("webhook secret is not bounded: %s", body)
	}
	return body[start : start+end]
}

func mustPrincipal(t *testing.T, auth *identity.Service, userID identity.UserID, workspaceID identity.WorkspaceID, permission identity.Permission) identity.Principal {
	t.Helper()
	principal, err := auth.Authorize(context.Background(), userID, workspaceID, permission)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}
