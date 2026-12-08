package web

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

type memberTokenPageData struct {
	Members        []identity.MemberSummary
	MemberID       identity.MemberID
	Tokens         []identity.APIToken
	CanRead        bool
	Secret         string
	Message        string
	FailedAction   string
	Name           string
	CreateScopes   string
	ExpiresAt      string
	UpdateScopes   string
	UpdateTokenID  string
	RevokeTokenID  string
	ReadbackFailed bool
}

func (h *Handler) memberTokensPage(w http.ResponseWriter, r *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, session, csrf, ok := h.workspaceSession(w, r, workspaceID, "member_tokens:manage_others")
	if !ok {
		return
	}
	memberID, _ := identity.ParseMemberID(r.URL.Query().Get("member_id"))
	h.renderMemberTokens(w, r, principal, session, csrf, memberID, "", "", http.StatusOK)
}

func (h *Handler) memberTokensMutation(w http.ResponseWriter, r *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, session, csrf, ok := h.managementPrincipal(w, r, workspaceID, "member_tokens:manage_others")
	if !ok {
		return
	}
	memberID, _ := identity.ParseMemberID(r.FormValue("member_id"))
	tokenID, _ := identity.ParseAPITokenID(r.FormValue("token_id"))
	var scopes []identity.Permission
	for _, scope := range strings.Fields(r.FormValue("scopes")) {
		scopes = append(scopes, identity.Permission(scope))
	}
	var secret string
	var err error
	switch r.FormValue("action") {
	case "create":
		var expiresAt *time.Time
		if raw := strings.TrimSpace(r.FormValue("expires_at")); raw != "" {
			value, parseErr := time.Parse("2006-01-02", raw)
			if parseErr != nil {
				err = parseErr
			} else {
				expiresAt = &value
			}
		}
		if err == nil {
			var created identity.NewAPIToken
			created, err = h.identity.CreateMemberAPIToken(r.Context(), principal, memberID, r.FormValue("name"), scopes, expiresAt, auditContext(r))
			secret = created.Secret
		}
	case "update":
		err = h.identity.UpdateMemberAPITokenScopes(r.Context(), principal, memberID, tokenID, scopes, auditContext(r))
	case "revoke":
		err = h.identity.RevokeMemberAPIToken(r.Context(), principal, memberID, tokenID, auditContext(r))
	default:
		h.renderError(w, http.StatusBadRequest)
		return
	}
	_, readErr := h.identity.AuthorizePrincipal(r.Context(), principal, workspaceID, identity.MembersRead)
	if readErr != nil && (err == nil || errors.Is(err, identity.ErrNotFound) || errors.Is(err, identity.ErrForbidden)) {
		h.renderMemberTokens(w, r, principal, session, csrf, 0, "", "member_tokens.processed", http.StatusOK)
		return
	}
	if err != nil {
		if readErr != nil {
			h.renderError(w, http.StatusUnprocessableEntity)
			return
		}
		h.renderMemberTokens(w, r, principal, session, csrf, memberID, "", "", http.StatusUnprocessableEntity)
		return
	}
	h.renderMemberTokens(w, r, principal, session, csrf, memberID, secret, "member_tokens.saved", http.StatusOK)
}

func (h *Handler) renderMemberTokens(w http.ResponseWriter, r *http.Request, principal identity.Principal, session identity.Session, csrf string, memberID identity.MemberID, secret, message string, status int) {
	page := memberTokenPageData{Message: message}
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		if secret == "" {
			h.renderError(w, http.StatusInternalServerError)
			return
		}
		page.ReadbackFailed = true
	}
	if _, err := h.identity.AuthorizePrincipal(r.Context(), principal, principal.WorkspaceID, identity.MembersRead); err == nil {
		page.CanRead = true
		if status == http.StatusUnprocessableEntity && r.Method == http.MethodPost {
			page.FailedAction = r.FormValue("action")
			switch page.FailedAction {
			case "create":
				page.Name = r.FormValue("name")
				page.CreateScopes = r.FormValue("scopes")
				page.ExpiresAt = r.FormValue("expires_at")
			case "update":
				page.UpdateTokenID = r.FormValue("token_id")
				page.UpdateScopes = r.FormValue("scopes")
			case "revoke":
				page.RevokeTokenID = r.FormValue("token_id")
			}
		}
		page.Members, err = h.identity.ListMembers(r.Context(), principal)
		if err != nil {
			if secret == "" {
				h.renderError(w, http.StatusInternalServerError)
				return
			}
			page.ReadbackFailed = true
		} else {
			members := page.Members[:0]
			for _, member := range page.Members {
				if member.UserID != principal.UserID && member.Role != identity.Owner && (member.Role != identity.Admin || principal.Role == identity.Owner) {
					members = append(members, member)
				}
			}
			page.Members = members
		}
		if err == nil && memberID != 0 {
			page.Tokens, err = h.identity.ListMemberAPITokens(r.Context(), principal, memberID)
			if err != nil {
				if secret == "" && status != http.StatusUnprocessableEntity {
					if errors.Is(err, identity.ErrNotFound) || errors.Is(err, identity.ErrForbidden) {
						h.renderError(w, http.StatusNotFound)
					} else {
						h.renderError(w, http.StatusInternalServerError)
					}
					return
				}
				if secret != "" {
					page.ReadbackFailed = true
				}
			} else {
				page.MemberID = memberID
			}
		}
		if secret != "" {
			if _, err := h.identity.AuthorizePrincipal(r.Context(), principal, principal.WorkspaceID, identity.MembersRead); err != nil {
				h.renderError(w, http.StatusForbidden)
				return
			}
			if _, err := h.identity.AuthorizePrincipal(r.Context(), principal, principal.WorkspaceID, "member_tokens:manage_others"); err != nil {
				h.renderError(w, http.StatusForbidden)
				return
			}
			page.Secret = secret
		}
	}
	data := viewmodel.PageData{Title: "Member API tokens", NavPage: "member_tokens", NavSection: "settings", CSRF: csrf,
		Workspace: workspaceByID(workspaces, principal.WorkspaceID), Workspaces: workspaces}
	h.renderSettingsPage(w, r, status, data, func(data viewmodel.PageData) templ.Component {
		return memberTokensView(data, page)
	})
}
