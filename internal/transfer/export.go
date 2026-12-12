package transfer

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type Exporter interface {
	Export(context.Context, identity.Principal, identity.WorkspaceID, identity.AuditContext) ([]byte, error)
}

type Handler struct {
	identity *identity.Service
	exporter Exporter
	logger   *slog.Logger
}

func New(identityService *identity.Service, exporter Exporter, logger *slog.Logger) *Handler {
	return &Handler{identity: identityService, exporter: exporter, logger: logger}
}

func (h *Handler) ExportWorkspace(w http.ResponseWriter, r *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, _, ok := h.workspaceSession(w, r, workspaceID, "exports:create")
	if !ok {
		return
	}
	if h.exporter == nil {
		http.NotFound(w, r)
		return
	}
	encoded, err := h.exporter.Export(r.Context(), principal, workspaceID, auditContext(r))
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrInvalidToken) {
			status = http.StatusNotFound
			if plan, readErr := h.identity.PlanResourceAccess(r.Context(), principal, workspaceID, identity.WorkspaceRead); readErr == nil && plan.Allows(identity.ResourceAttributes{}) {
				status = http.StatusForbidden
			}
		}
		http.Error(w, http.StatusText(status), status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="workspace-export.json"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(encoded)))
	w.WriteHeader(http.StatusOK)
	if n, err := w.Write(encoded); err != nil || n != len(encoded) {
		h.logger.ErrorContext(r.Context(), "workspace export download interrupted")
	}
}

func (h *Handler) workspaceSession(w http.ResponseWriter, r *http.Request, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Principal, identity.Session, bool) {
	secret, sessionErr := r.Cookie("session")
	csrf, csrfErr := r.Cookie("csrf")
	if sessionErr != nil || csrfErr != nil || secret.Value == "" || csrf.Value == "" {
		redirect(w, r, "/login")
		return identity.Principal{}, identity.Session{}, false
	}
	session, err := h.identity.AuthenticateSession(r.Context(), secret.Value)
	if err != nil {
		redirect(w, r, "/login")
		return identity.Principal{}, identity.Session{}, false
	}
	principal, err := h.identity.AuthenticateSessionForWorkspace(r.Context(), secret.Value, workspaceID, permission)
	if err != nil {
		if errors.Is(err, identity.ErrMFARequired) {
			challenge, challengeErr := h.identity.BeginMFALoginWithMethod(r.Context(), session.UserID, session.AuthMethod, session.OIDCProviderID, auditContext(r))
			if challengeErr != nil {
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return identity.Principal{}, identity.Session{}, false
			}
			returnTo := "/"
			if r.Method == http.MethodGet {
				returnTo = r.URL.RequestURI()
			}
			parsed, parseErr := url.Parse(strings.ReplaceAll(returnTo, "\\", "/"))
			if parseErr != nil || parsed.Path == "" || parsed.Path[0] != '/' || strings.HasPrefix(parsed.Path, "//") || parsed.Host != "" || parsed.Scheme != "" {
				returnTo = "/"
			} else {
				returnTo = parsed.RequestURI()
			}
			for _, cookie := range []struct{ name, value string }{{"mfa_challenge", challenge.Token}, {"mfa_return_to", returnTo}} {
				http.SetCookie(w, &http.Cookie{Name: cookie.name, Value: cookie.value, Path: "/", Expires: challenge.ExpiresAt, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
			}
			redirect(w, r, "/mfa")
			return identity.Principal{}, identity.Session{}, false
		}
		status := http.StatusNotFound
		if workspaces, listErr := h.identity.ListWorkspaces(r.Context(), session.UserID); listErr == nil {
			for _, workspace := range workspaces {
				if workspace.ID == workspaceID {
					status = http.StatusForbidden
					break
				}
			}
		}
		http.Error(w, http.StatusText(status), status)
		return identity.Principal{}, identity.Session{}, false
	}
	return principal, session, true
}

func auditContext(r *http.Request) identity.AuditContext {
	return identity.AuditContext{RequestID: r.Header.Get("X-Request-ID"), SourceAddress: r.RemoteAddr}
}

func redirect(w http.ResponseWriter, r *http.Request, target string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	http.Redirect(w, r, target, http.StatusSeeOther)
}
