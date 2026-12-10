package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/webhooks"
)

// webhookService is the slice of the legacy webhooks service the private UI
// adapter drives. Plain (non-browser) Create/RotateSecret are used: the BFF
// session + CSRF + exact-origin checks replace the legacy browser form nonce,
// and the service still re-authorizes every operation inside its transaction.
type webhookService interface {
	SecretKeyConfigured() bool
	List(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]webhooks.Webhook, error)
	Create(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input webhooks.CreateInput, audit identity.AuditContext) (webhooks.NewWebhook, error)
	Delete(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, id webhooks.WebhookID, audit identity.AuditContext) error
	RotateSecret(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, id webhooks.WebhookID, audit identity.AuditContext) (string, error)
	ListDeliveries(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, id webhooks.WebhookID) ([]webhooks.Delivery, error)
}

const (
	permissionWebhooksCreate identity.Permission = "webhooks:create"
	permissionWebhooksDelete identity.Permission = "webhooks:delete"
	permissionWebhooksRotate identity.Permission = "webhooks:rotate"
)

type webhookTokenJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// webhookItemJSON flattens the legacy webhook and adds the delivery
// authority status the legacy page shows per webhook.
type webhookItemJSON struct {
	webhooks.Webhook
	AuthorityStatus string `json:"authorityStatus"`
}

type webhooksContextJSON struct {
	WorkspaceID         int64              `json:"workspaceId"`
	CanCreate           bool               `json:"canCreate"`
	CanRead             bool               `json:"canRead"`
	CanDelete           bool               `json:"canDelete"`
	CanRotate           bool               `json:"canRotate"`
	SecretKeyConfigured bool               `json:"secretKeyConfigured"`
	SupportedEvents     []string           `json:"supportedEvents"`
	Webhooks            []webhookItemJSON  `json:"webhooks"`
	Tokens              []webhookTokenJSON `json:"tokens"`
}

func (h *Handler) webhookProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "forbidden", "The requested webhook action is not available.", requestID(r))
	case errors.Is(err, webhooks.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "webhook-not-found", "The webhook was not found.", requestID(r))
	case errors.Is(err, webhooks.ErrSecretKey):
		writeProblem(w, http.StatusUnprocessableEntity, "webhook-secret-key-missing", "The webhook secret could not be encrypted. Check the encryption key configuration.", requestID(r))
	case errors.Is(err, webhooks.ErrLimit):
		writeProblem(w, http.StatusUnprocessableEntity, "webhook-limit-reached", "The workspace webhook limit was reached. Delete one before retrying.", requestID(r))
	case errors.Is(err, webhooks.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "webhook-invalid", "The webhook input is invalid.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "webhook-failed", "Unable to complete the webhook request.", requestID(r))
	}
}

func parseWebhookWorkspaceID(w http.ResponseWriter, r *http.Request) (identity.WorkspaceID, bool) {
	parsed, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return 0, false
	}
	return identity.WorkspaceID(parsed), true
}

func (h *Handler) webhookActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permission)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

// workspaceWebhooks serves the legacy webhook-administration read: any one of
// the four webhook permissions opens the page, the list only loads for
// readers, and token choices only for creators. Secrets never leave Go here:
// a secret is returned only by the create and rotate mutations.
func (h *Handler) workspaceWebhooks(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseWebhookWorkspaceID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var principal identity.Principal
	canRead, canCreate, canDelete, canRotate := false, false, false, false
	for _, fact := range []struct {
		permission identity.Permission
		grant      *bool
	}{
		{identity.WebhooksRead, &canRead},
		{permissionWebhooksCreate, &canCreate},
		{permissionWebhooksDelete, &canDelete},
		{permissionWebhooksRotate, &canRotate},
	} {
		if authorized, err := h.identity.Authorize(ctx, session.UserID, workspaceID, fact.permission); err == nil {
			*fact.grant = true
			principal = authorized
		}
	}
	if !canRead && !canCreate && !canDelete && !canRotate {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	items := []webhookItemJSON{}
	if canRead {
		listed, err := h.webhooks.List(ctx, principal, workspaceID)
		if err != nil {
			h.webhookProblem(w, r, err)
			return
		}
		for _, webhook := range listed {
			items = append(items, webhookItemJSON{Webhook: webhook, AuthorityStatus: webhook.AuthorityStatus})
		}
	}
	tokens := []webhookTokenJSON{}
	if canCreate {
		creator, ok := h.webhookActor(w, r, session, workspaceID, permissionWebhooksCreate)
		if !ok {
			return
		}
		active, err := activeAPITokens(ctx, h.identity, creator)
		if err != nil {
			h.webhookProblem(w, r, err)
			return
		}
		for _, token := range active {
			tokens = append(tokens, webhookTokenJSON{ID: token.ID.String(), Name: token.Name})
		}
	}
	writeJSON(w, http.StatusOK, webhooksContextJSON{
		WorkspaceID: int64(workspaceID),
		CanCreate:   canCreate, CanRead: canRead, CanDelete: canDelete, CanRotate: canRotate,
		SecretKeyConfigured: h.webhooks.SecretKeyConfigured(),
		SupportedEvents:     webhooks.SupportedEvents,
		Webhooks:            items, Tokens: tokens,
	})
}

func activeAPITokens(ctx context.Context, auth *identity.Service, principal identity.Principal) ([]identity.APIToken, error) {
	all, err := auth.ListAPITokens(ctx, principal)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	active := make([]identity.APIToken, 0, len(all))
	for _, token := range all {
		if token.RevokedAt == nil && (token.ExpiresAt == nil || token.ExpiresAt.After(now)) {
			active = append(active, token)
		}
	}
	return active, nil
}

type createWebhookInput struct {
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Events  []string `json:"events"`
	TokenID string   `json:"tokenId"`
}

func (h *Handler) createWebhook(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseWebhookWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.webhookActor(w, r, session, workspaceID, permissionWebhooksCreate)
	if !ok {
		return
	}
	var input createWebhookInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	if fields := webhooks.InputFieldErrors(input.Name, input.URL, input.Events); len(fields) > 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "webhook-"+fields[0]+"-invalid", "Check the highlighted fields, then try again.", requestID(r))
		return
	}
	if !h.webhooks.SecretKeyConfigured() {
		writeProblem(w, http.StatusUnprocessableEntity, "webhook-secret-key-missing", "The webhook secret could not be encrypted. Check the encryption key configuration.", requestID(r))
		return
	}
	tokenID, err := identity.ParseAPITokenID(strings.TrimSpace(input.TokenID))
	if err != nil || tokenID == 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "webhook-token-invalid", "Select a valid API token for this webhook.", requestID(r))
		return
	}
	active, err := activeAPITokens(r.Context(), h.identity, principal)
	if err != nil {
		h.webhookProblem(w, r, err)
		return
	}
	found := false
	for _, token := range active {
		if token.ID == tokenID {
			found = true
			break
		}
	}
	if !found {
		writeProblem(w, http.StatusUnprocessableEntity, "webhook-token-invalid", "Select a valid API token for this webhook.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	created, err := h.webhooks.Create(r.Context(), principal, workspaceID, webhooks.CreateInput{
		Name: input.Name, URL: input.URL, Events: input.Events, TokenID: tokenID,
	}, audit)
	if err != nil {
		h.webhookProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		Webhook webhooks.Webhook `json:"webhook"`
		Secret  string           `json:"secret"`
	}{Webhook: created.Webhook, Secret: created.Secret})
}

func (h *Handler) rotateWebhookSecret(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseWebhookWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.webhookActor(w, r, session, workspaceID, permissionWebhooksRotate)
	if !ok {
		return
	}
	var body struct{}
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	secret, err := h.webhooks.RotateSecret(r.Context(), principal, workspaceID, webhooks.ParseWebhookIDOrZero(r.PathValue("webhookId")), audit)
	if err != nil {
		h.webhookProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Secret string `json:"secret"`
	}{Secret: secret})
}

func (h *Handler) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseWebhookWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.webhookActor(w, r, session, workspaceID, permissionWebhooksDelete)
	if !ok {
		return
	}
	var input struct {
		Confirm bool `json:"confirm"`
	}
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	if !input.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "webhook-delete-confirmation-required", "Confirm the deletion before continuing.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if err := h.webhooks.Delete(r.Context(), principal, workspaceID, webhooks.ParseWebhookIDOrZero(r.PathValue("webhookId")), audit); err != nil {
		h.webhookProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Deleted bool `json:"deleted"`
	}{Deleted: true})
}
