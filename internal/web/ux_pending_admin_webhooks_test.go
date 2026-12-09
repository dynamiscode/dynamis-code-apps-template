package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/webhooks"
)

func TestAdminWebhookCreateFailureCanRetryWithoutLeakingDetails(t *testing.T) {
	handler, _, auth, service, workspace, owner, raw := webhookWebTest(t)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, "clients:read")
	token, err := auth.CreateAPIToken(ctx, principal, "delivery authority", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/webhooks"
	page := request(handler, http.MethodGet, path, nil, cookies, nil)
	form := url.Values{
		"csrf": {csrf}, "action": {"create"}, "name": {"retry hook"},
		"url": {"https://hooks.example.test/events"}, "events": {"client.created"},
		"token_id": {token.ID.String()}, "form_nonce": {webhookFormNonce(t, page.Body.String(), path)},
	}
	raw.webhooks = failingWebhookManager{service: service, secretConfigured: true, createErr: errors.New("private failure detail")}
	failed := request(handler, http.MethodPost, path, form, cookies, nil)
	if failed.Code != http.StatusUnprocessableEntity || !strings.Contains(failed.Body.String(), "The webhook could not be created.") {
		t.Fatalf("failed create status = %d or missing error", failed.Code)
	}
	if strings.Contains(failed.Body.String(), "private failure detail") || strings.Contains(failed.Body.String(), token.Secret) {
		t.Fatal("failed create exposed private information")
	}
	raw.webhooks = service
	retried := request(handler, http.MethodPost, path, form, cookies, nil)
	if retried.Code != http.StatusOK || !strings.Contains(retried.Body.String(), "Copy this webhook secret now") {
		t.Fatalf("retry status = %d or missing one-time secret prompt", retried.Code)
	}
	if strings.Contains(retried.Body.String(), token.Secret) {
		t.Fatal("retry exposed delivery token secret")
	}
}

type adminDeliveryFailure struct {
	webhookManager
}

func (f adminDeliveryFailure) ListDeliveries(context.Context, identity.Principal, identity.WorkspaceID, webhooks.WebhookID) ([]webhooks.Delivery, error) {
	return nil, errors.New("private delivery failure")
}

func TestAdminWebhookHistoryFailureCanRetry(t *testing.T) {
	handler, _, auth, service, workspace, owner, raw := webhookWebTest(t)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WebhooksRead)
	token, err := auth.CreateAPIToken(ctx, principal, "history authority", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	created, err := service.Create(ctx, principal, workspace, webhooks.CreateInput{
		Name: "history hook", URL: "https://hooks.example.test/events",
		Events: []string{"client.created"}, TokenID: token.ID,
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies, _ := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/webhooks/" + created.ID.String() + "/deliveries"
	raw.webhooks = adminDeliveryFailure{webhookManager: service}
	failed := request(handler, http.MethodGet, path, nil, cookies, nil)
	if failed.Code != http.StatusInternalServerError || strings.Contains(failed.Body.String(), "private delivery failure") || strings.Contains(failed.Body.String(), token.Secret) {
		t.Fatalf("history failure status = %d or exposed private information", failed.Code)
	}
	raw.webhooks = service
	retried := request(handler, http.MethodGet, path, nil, cookies, nil)
	if retried.Code != http.StatusOK || !strings.Contains(retried.Body.String(), "No deliveries yet.") {
		t.Fatalf("history retry status = %d or missing empty state", retried.Code)
	}
}
