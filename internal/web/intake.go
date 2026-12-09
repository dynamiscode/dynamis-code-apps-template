package web

import (
	"crypto/aes"
	"errors"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
)

func (h *Handler) EnableIntake(service *intake.Service) { h.intake = service }

func (h *Handler) intakePage(w http.ResponseWriter, r *http.Request) {
	h.renderIntake(w, r, http.StatusOK, "", "")
}

func (h *Handler) renderIntake(w http.ResponseWriter, r *http.Request, status int, message, token string) {
	if h.intake == nil {
		h.renderError(w, http.StatusNotFound)
		return
	}
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	actor, session, csrf, ok := h.workspaceSession(w, r, workspace, "public_intake:manage")
	if !ok {
		return
	}
	settings, err := h.intake.GetSettings(r.Context(), actor, workspace)
	if errors.Is(err, identity.ErrForbidden) {
		h.renderError(w, http.StatusForbidden)
		return
	}
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	if _, submitted := r.PostForm["consent"]; submitted && (message != "" || r.FormValue("action") == "cancel") {
		settings.ConsentText = r.FormValue("consent")
	}
	linkMessage := ""
	if settings.Active && token == "" {
		token, err = h.intake.GetToken(r.Context(), actor, workspace)
		var keySizeError aes.KeySizeError
		switch {
		case err == nil:
		case errors.Is(err, identity.ErrForbidden):
			h.renderError(w, http.StatusForbidden)
			return
		case errors.Is(err, intake.ErrNotFound):
			linkMessage = "intake.link_unavailable"
		case errors.Is(err, secretbox.ErrUnknownKey), errors.Is(err, secretbox.ErrInvalidValue), errors.Is(err, secretbox.ErrNoPrimaryKey), errors.As(err, &keySizeError):
			linkMessage = "intake.link_key_unavailable"
		default:
			h.renderError(w, http.StatusInternalServerError)
			return
		}
	}
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	path := "/workspaces/" + workspace.String() + "/intake"
	data := viewmodel.PageData{Title: "Public intake", CSRF: csrf, Workspace: workspaceByID(workspaces, workspace), Workspaces: workspaces, NavPage: "intake", NavSection: "settings", CurrentPath: path, FilesEnabled: h.filesEnabled, ClientsEnabled: h.clients != nil, SingleWorkspace: h.workspaceMode == config.WorkspaceModeSingle}
	h.localizePage(w, &data)
	data.Title = data.T("intake.title")
	data.Saved = r.URL.Query().Get("saved") == "1"
	link := ""
	if token != "" {
		link = strings.TrimRight(h.publicURL, "/") + "/intake/" + token
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	action := r.FormValue("action")
	if r.Method == http.MethodPost && message == "" && r.FormValue("confirmed") != "1" && (action == "rotate" || action == "disable") {
		_ = intakeConfirmationPage(data, action, r.FormValue("consent")).Render(r.Context(), w)
		return
	}
	_ = intakeSettingsPage(data, settings, message, link, linkMessage).Render(r.Context(), w)
}

func (h *Handler) intakeMutation(w http.ResponseWriter, r *http.Request) {
	if h.intake == nil {
		h.renderError(w, http.StatusNotFound)
		return
	}
	if err := r.ParseForm(); err != nil {
		h.renderError(w, http.StatusBadRequest)
		return
	}
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	actor, session, _, ok := h.workspaceSession(w, r, workspace, "public_intake:manage")
	if !ok {
		return
	}
	if !h.identity.VerifyCSRF(r.Context(), session.ID, r.FormValue("csrf")) {
		h.renderError(w, http.StatusForbidden)
		return
	}
	var token string
	var err error
	action := r.FormValue("action")
	if action == "cancel" {
		h.renderIntake(w, r, http.StatusOK, "", "")
		return
	}
	if (action == "rotate" || action == "disable") && r.FormValue("confirmed") != "1" {
		h.renderIntake(w, r, http.StatusOK, "", "")
		return
	}
	switch action {
	case "create":
		token, err = h.intake.Create(r.Context(), actor, workspace, r.FormValue("consent"), auditContext(r))
	case "rotate":
		token, err = h.intake.Rotate(r.Context(), actor, workspace, r.FormValue("consent"), auditContext(r))
	case "disable":
		err = h.intake.Disable(r.Context(), actor, workspace, auditContext(r))
	case "consent":
		err = h.intake.SetConsent(r.Context(), actor, workspace, r.FormValue("consent"), auditContext(r))
	default:
		h.renderError(w, http.StatusBadRequest)
		return
	}
	if errors.Is(err, identity.ErrForbidden) {
		h.renderError(w, http.StatusForbidden)
		return
	}
	if errors.Is(err, intake.ErrInvalidInput) {
		h.renderIntake(w, r, http.StatusUnprocessableEntity, "intake.invalid", "")
		return
	}
	if errors.Is(err, intake.ErrActive) || errors.Is(err, intake.ErrNotFound) {
		h.renderIntake(w, r, http.StatusUnprocessableEntity, "intake.conflict", "")
		return
	}
	if errors.Is(err, secretbox.ErrNoPrimaryKey) {
		h.renderIntake(w, r, http.StatusServiceUnavailable, "errors.email_secret_key", "")
		return
	}
	if err != nil {
		h.renderIntake(w, r, http.StatusInternalServerError, "errors.generic", "")
		return
	}
	if token != "" {
		h.renderIntake(w, r, http.StatusOK, "", token)
		return
	}
	path := "/workspaces/" + workspace.String() + "/intake"
	if r.FormValue("action") == "consent" {
		path += "?saved=1"
	}
	h.redirect(w, r, path)
}
