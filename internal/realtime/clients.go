package realtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func (h *Handler) Clients(service *clients.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if service == nil {
			streamError(w, r, http.StatusNotFound, "not-found")
			return
		}
		session, ok := h.session(r)
		if !ok {
			h.sessionFailure(w, r)
			return
		}
		workspaceID := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
		if strings.HasPrefix(r.URL.Path, "/_internal/ui/v1/") {
			value, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
			if err != nil || value <= 0 {
				streamError(w, r, http.StatusBadRequest, "workspace-invalid")
				return
			}
			workspaceID = identity.WorkspaceID(value)
		}
		cookie, _ := r.Cookie("session")
		secret := cookie.Value
		_, err := h.identity.AuthenticateSessionForWorkspace(r.Context(), secret, workspaceID, "clients:read")
		if err != nil {
			if errors.Is(err, identity.ErrMFARequired) && !strings.HasPrefix(r.URL.Path, "/_internal/ui/v1/") {
				challenge, challengeErr := h.identity.BeginMFALoginWithMethod(r.Context(), session.UserID, session.AuthMethod, session.OIDCProviderID, identity.AuditContext{RequestID: r.Header.Get("X-Request-ID"), SourceAddress: r.RemoteAddr})
				if challengeErr != nil {
					streamError(w, r, http.StatusInternalServerError, "internal-error")
					return
				}
				target := strings.ReplaceAll(r.URL.RequestURI(), "\\", "/")
				parsed, parseErr := url.Parse(target)
				if parseErr != nil || parsed.Path == "" || parsed.Path[0] != '/' || strings.HasPrefix(parsed.Path, "//") || parsed.Host != "" || parsed.Scheme != "" {
					target = "/"
				} else {
					target = parsed.RequestURI()
				}
				for name, value := range map[string]string{"mfa_challenge": challenge.Token, "mfa_return_to": target} {
					http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", Expires: challenge.ExpiresAt, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
				}
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				http.Redirect(w, r, "/mfa", http.StatusSeeOther)
				return
			}
			status := http.StatusNotFound
			workspaces, listErr := h.identity.ListWorkspaces(r.Context(), session.UserID)
			if listErr == nil {
				for _, workspace := range workspaces {
					if workspace.ID == workspaceID {
						status = http.StatusForbidden
						break
					}
				}
			}
			streamError(w, r, status, "workspace-unavailable")
			return
		}
		cursor := r.Header.Get("Last-Event-ID")
		if cursor == "" {
			if values, present := r.URL.Query()["after"]; present {
				if len(values) == 1 {
					cursor = values[0]
				} else {
					cursor = "invalid"
				}
			}
		}
		h.stream(w, r, session.UserID, cursor, func(cursor string) (string, bool) {
			current, err := h.identity.AuthenticateSessionForWorkspace(r.Context(), secret, workspaceID, "clients:read")
			if err != nil || current.UserID != session.UserID {
				return cursor, false
			}
			page, err := service.Changes(r.Context(), current, workspaceID, cursor, 100)
			if errors.Is(err, clients.ErrInvalidChangeID) {
				page, err = service.Changes(r.Context(), current, workspaceID, "", 100)
			}
			if err != nil {
				return cursor, false
			}
			if page.Resync {
				if page.Next != "" {
					_, _ = fmt.Fprintf(w, "id: %s\n", page.Next)
				}
				_, _ = fmt.Fprint(w, "event: resync\ndata: {\"reason\":\"cursor\"}\n\n")
				return page.Next, true
			}
			for _, change := range page.Changes {
				data, err := json.Marshal(change)
				if err != nil {
					return cursor, false
				}
				_, _ = fmt.Fprintf(w, "id: %s\nevent: client.changed\ndata: %s\n\n", change.ID, data)
				cursor = change.ID.String()
			}
			return cursor, true
		})
	}
}
