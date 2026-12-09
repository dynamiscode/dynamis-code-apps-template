package web

import (
	"context"
	"errors"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"example.com/dynamis-code/apps-template/internal/webhooks"
	"net/http"
	"time"
)

type webhookManager interface {
	SecretKeyConfigured() bool
	List(context.Context, identity.Principal, identity.WorkspaceID) ([]webhooks.Webhook, error)
	ListDeliveries(context.Context, identity.Principal, identity.WorkspaceID, webhooks.WebhookID) ([]webhooks.Delivery, error)
	Create(context.Context, identity.Principal, identity.WorkspaceID, webhooks.CreateInput, identity.AuditContext) (webhooks.NewWebhook, error)
	Delete(context.Context, identity.Principal, identity.WorkspaceID, webhooks.WebhookID, identity.AuditContext) error
	BrowserForm(string, identity.WorkspaceID, string, webhooks.WebhookID) (string, error)
	RotateSecretFromBrowser(context.Context, identity.Principal, identity.WorkspaceID, webhooks.WebhookID, identity.AuditContext, webhooks.BrowserMutation) (string, error)
}

func (h *Handler) webhooksPage(writer http.ResponseWriter, request *http.Request) {
	if h.webhooks == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	h.renderWebhooksPage(writer, request, "", "")
}

func (h *Handler) webhookDeliveriesPage(writer http.ResponseWriter, request *http.Request) {
	if h.webhooks == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	h.renderWebhooksPage(writer, request, request.PathValue("webhookId"), "")
}

func (h *Handler) renderWebhooksPage(writer http.ResponseWriter, request *http.Request, selectedID, secret string) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	permission := identity.WebhooksRead
	if selectedID == "" {
		if session, _, ok := h.checkSession(request); ok {
			for _, candidate := range []identity.Permission{identity.WebhooksRead, "webhooks:create", "webhooks:delete", "webhooks:rotate"} {
				if _, err := h.identity.Authorize(request.Context(), session.UserID, workspaceID, candidate); err == nil {
					permission = candidate
					break
				}
			}
		}
	}
	principal, session, csrf, ok := h.workspaceSession(writer, request, workspaceID, permission)
	if !ok {
		return
	}
	h.renderWebhooksPageForPrincipal(writer, request, workspaceID, principal, session, csrf, selectedID, secret)
}

func (h *Handler) renderWebhooksPageForPrincipal(
	writer http.ResponseWriter,
	request *http.Request,
	workspaceID identity.WorkspaceID,
	principal identity.Principal,
	session identity.Session,
	csrf, selectedID, secret string,
) {
	h.renderWebhooksPageForPrincipalWithStatus(writer, request, workspaceID, principal, session, csrf, selectedID, secret, "", "", http.StatusOK)
}

func (h *Handler) renderWebhookMutationError(
	writer http.ResponseWriter,
	request *http.Request,
	workspaceID identity.WorkspaceID,
	principal identity.Principal,
	session identity.Session,
	csrf, message string,
) {
	h.renderWebhooksPageForPrincipalWithStatus(writer, request, workspaceID, principal, session, csrf, "", "", message, "", http.StatusUnprocessableEntity)
}

func (h *Handler) renderWebhooksPageForPrincipalWithStatus(
	writer http.ResponseWriter,
	request *http.Request,
	workspaceID identity.WorkspaceID,
	principal identity.Principal,
	session identity.Session,
	csrf, selectedID, secret, message, errorKey string,
	status int,
) {
	data := viewmodel.PageData{
		Title: "Webhooks", NavPage: "webhooks", NavSection: "settings", Error: message, ErrorKey: errorKey, CSRF: csrf,
		Workspace: workspaceByID(nil, workspaceID), WebhookSecret: secret,
		CanCreateWebhook: principal.Permissions["webhooks:create"], CanDeleteWebhook: principal.Permissions["webhooks:delete"],
		CanRotateWebhook: principal.Permissions["webhooks:rotate"], WebhookSecretKeyConfigured: h.webhooks.SecretKeyConfigured(),
		CanReadWebhook: principal.Permissions[identity.WebhooksRead],
	}
	if status != http.StatusOK && request.Method == http.MethodPost && request.PostForm.Get("action") == "create" && data.CanCreateWebhook {
		data.WebhookDraftName = request.PostForm.Get("name")
		data.WebhookDraftURL = request.PostForm.Get("url")
		data.WebhookDraftEvents = make(map[string]bool, len(request.PostForm["events"]))
		for _, event := range request.PostForm["events"] {
			data.WebhookDraftEvents[event] = true
		}
	}
	if h.webhooks.SecretKeyConfigured() {
		var err error
		if data.CanCreateWebhook {
			data.WebhookCreateNonce, err = h.webhooks.BrowserForm(session.ID, workspaceID, "create", 0)
		}
		if err == nil && data.CanRotateWebhook && !data.CanReadWebhook {
			data.WebhookRotateNonce, err = h.webhooks.BrowserForm(session.ID, workspaceID, "rotate", 0)
		}
		if err != nil {
			if secret == "" {
				h.renderError(writer, http.StatusInternalServerError)
				return
			}
			data.CanCreateWebhook, data.CanRotateWebhook = false, false
			data.WebhookReadbackFailed = true
		}
	}
	if data.CanCreateWebhook {
		tokens, err := h.identity.ListAPITokens(request.Context(), principal)
		if err != nil {
			if secret == "" {
				h.renderError(writer, http.StatusInternalServerError)
				return
			}
			data.WebhookReadbackFailed = true
		}
		for _, token := range tokens {
			if token.RevokedAt == nil && (token.ExpiresAt == nil || token.ExpiresAt.After(time.Now())) {
				data.Tokens = append(data.Tokens, token)
			}
		}
	}
	var registered []webhooks.Webhook
	if data.CanReadWebhook {
		var err error
		registered, err = h.webhooks.List(request.Context(), principal, workspaceID)
		if err != nil {
			if secret != "" {
				data.WebhookReadbackFailed = true
				h.render(writer, status, "webhooks.html", data)
				return
			}
			if errors.Is(err, identity.ErrForbidden) {
				h.renderError(writer, http.StatusForbidden)
				return
			}
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
		data.Webhooks = registered
		if data.CanRotateWebhook && data.CanReadWebhook && h.webhooks.SecretKeyConfigured() {
			data.WebhookRotateNonces = make(map[webhooks.WebhookID]string, len(registered))
			for _, webhook := range registered {
				nonce, err := h.webhooks.BrowserForm(session.ID, workspaceID, "rotate", webhook.ID)
				if err != nil {
					if secret == "" {
						h.renderError(writer, http.StatusInternalServerError)
						return
					}
					data.CanRotateWebhook = false
					data.WebhookReadbackFailed = true
					break
				}
				data.WebhookRotateNonces[webhook.ID] = nonce
			}
		}
	}
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		if secret != "" {
			data.WebhookReadbackFailed = true
			h.render(writer, status, "webhooks.html", data)
			return
		}
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	data.Workspace = workspaceByID(workspaces, workspaceID)
	data.Workspaces = workspaces
	if selectedID != "" {
		selected := webhooks.ParseWebhookIDOrZero(selectedID)
		for _, webhook := range registered {
			if webhook.ID == selected {
				data.SelectedWebhook = webhook
				break
			}
		}
		if data.SelectedWebhook.ID == 0 {
			h.renderError(writer, http.StatusNotFound)
			return
		}
		data.WebhookDeliveries, err = h.webhooks.ListDeliveries(request.Context(), principal, workspaceID, selected)
		if err != nil {
			if errors.Is(err, webhooks.ErrNotFound) {
				h.renderError(writer, http.StatusNotFound)
				return
			}
			if errors.Is(err, identity.ErrForbidden) {
				h.renderError(writer, http.StatusForbidden)
				return
			}
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
	}
	h.render(writer, status, "webhooks.html", data)
}

func (h *Handler) webhookMutation(writer http.ResponseWriter, request *http.Request) {
	if h.webhooks == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	action := request.FormValue("action")
	var permission identity.Permission
	switch action {
	case "create":
		permission = "webhooks:create"
	case "delete":
		permission = "webhooks:delete"
	case "rotate":
		permission = "webhooks:rotate"
	default:
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	principal, session, csrf, ok := h.managementPrincipal(writer, request, workspaceID, permission)
	if !ok {
		return
	}
	webhookPath := request.PathValue("webhookId")
	if webhookPath == "" && action != "create" {
		webhookPath = request.FormValue("webhook_id")
	}
	webhookID := webhooks.ParseWebhookIDOrZero(webhookPath)
	switch action {
	case "create":
		if webhookPath != "" {
			h.renderWebhookMutationError(writer, request, workspaceID, principal, session, csrf, "The requested webhook action is invalid.")
			return
		}
		tokenID, _ := identity.ParseAPITokenID(request.FormValue("token_id"))
		browser := &webhooks.BrowserMutation{Token: request.FormValue("form_nonce"), SessionID: session.ID}
		created, err := h.webhooks.Create(request.Context(), principal, workspaceID, webhooks.CreateInput{
			Name: request.FormValue("name"), URL: request.FormValue("url"), Events: request.Form["events"], TokenID: tokenID, Browser: browser,
		}, auditContext(request))
		if err != nil {
			switch {
			case errors.Is(err, identity.ErrForbidden):
				h.renderError(writer, http.StatusForbidden)
			case errors.Is(err, webhooks.ErrBrowserReplay):
				h.renderWebhooksPageForPrincipalWithStatus(writer, request, workspaceID, principal, session, csrf, "", "", "This form has expired or was already submitted. Reload the page before trying again.", "", http.StatusConflict)
			case errors.Is(err, webhooks.ErrInvalidInput):
				h.renderWebhookMutationError(writer, request, workspaceID, principal, session, csrf, "The webhook input is invalid.")
			case errors.Is(err, webhooks.ErrLimit):
				h.renderWebhookMutationError(writer, request, workspaceID, principal, session, csrf, "The workspace webhook limit was reached. Delete one before retrying.")
			case errors.Is(err, webhooks.ErrSecretKey):
				h.renderWebhookMutationError(writer, request, workspaceID, principal, session, csrf, "The webhook secret could not be encrypted. Check the encryption key configuration.")
			default:
				h.renderWebhookMutationError(writer, request, workspaceID, principal, session, csrf, "The webhook could not be created.")
			}
			return
		}
		h.renderWebhooksPageForPrincipal(writer, request, workspaceID, principal, session, csrf, "", created.Secret)
	case "rotate":
		if webhookPath == "" {
			h.renderWebhookMutationError(writer, request, workspaceID, principal, session, csrf, "The requested webhook action is invalid.")
			return
		}
		if !principal.Permissions[identity.WebhooksRead] && request.FormValue("confirm_rotate") != "yes" {
			h.renderWebhookMutationError(writer, request, workspaceID, principal, session, csrf, "Confirm that the replacement secret will not be shown.")
			return
		}
		secret, err := h.webhooks.RotateSecretFromBrowser(request.Context(), principal, workspaceID, webhookID, auditContext(request), webhooks.BrowserMutation{Token: request.FormValue("form_nonce"), SessionID: session.ID})
		_, readErr := h.identity.AuthorizePrincipal(request.Context(), principal, workspaceID, identity.WebhooksRead)
		if errors.Is(err, webhooks.ErrBrowserReplay) {
			h.renderWebhooksPageForPrincipalWithStatus(writer, request, workspaceID, principal, session, csrf, "", "", "This form has expired or was already submitted. Reload the page before trying again.", "", http.StatusConflict)
			return
		}
		if readErr != nil && (err == nil || errors.Is(err, webhooks.ErrNotFound)) {
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		if err != nil {
			switch {
			case errors.Is(err, identity.ErrForbidden):
				h.renderError(writer, http.StatusForbidden)
			case errors.Is(err, webhooks.ErrNotFound):
				h.renderWebhookMutationError(writer, request, workspaceID, principal, session, csrf, "The webhook could not be found.")
			case errors.Is(err, webhooks.ErrSecretKey):
				h.renderWebhookMutationError(writer, request, workspaceID, principal, session, csrf, "The webhook secret could not be encrypted. Check the encryption key configuration.")
			default:
				h.renderWebhookMutationError(writer, request, workspaceID, principal, session, csrf, "The webhook could not be rotated.")
			}
			return
		}
		h.renderWebhooksPageForPrincipal(writer, request, workspaceID, principal, session, csrf, "", secret)
	case "delete":
		if webhookPath == "" {
			h.renderWebhookMutationError(writer, request, workspaceID, principal, session, csrf, "The requested webhook action is invalid.")
			return
		}
		if request.FormValue("confirm_delete") != "yes" {
			h.renderWebhooksPageForPrincipalWithStatus(
				writer, request, workspaceID, principal, session, csrf,
				"", "", "", "webhooks.delete_confirmation_required", http.StatusUnprocessableEntity,
			)
			return
		}
		err := h.webhooks.Delete(request.Context(), principal, workspaceID, webhookID, auditContext(request))
		_, readErr := h.identity.AuthorizePrincipal(request.Context(), principal, workspaceID, identity.WebhooksRead)
		if err != nil {
			if errors.Is(err, identity.ErrForbidden) {
				h.renderError(writer, http.StatusForbidden)
				return
			}
			if readErr != nil && errors.Is(err, webhooks.ErrNotFound) {
				writer.WriteHeader(http.StatusNoContent)
				return
			}
			if errors.Is(err, webhooks.ErrNotFound) {
				h.renderWebhookMutationError(writer, request, workspaceID, principal, session, csrf, "The webhook could not be found.")
				return
			}
			h.renderWebhookMutationError(writer, request, workspaceID, principal, session, csrf, "The webhook could not be deleted.")
			return
		}
		if readErr != nil {
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		h.redirect(writer, request, "/workspaces/"+workspaceID.String()+"/settings/webhooks")
	default:
		h.renderWebhookMutationError(writer, request, workspaceID, principal, session, csrf, "The requested webhook action is invalid.")
	}
}
