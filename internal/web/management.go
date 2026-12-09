package web

import (
	"context"
	"errors"
	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type exporter interface {
	Export(context.Context, identity.Principal, identity.WorkspaceID, identity.AuditContext) ([]byte, error)
}

func (h *Handler) createWorkspace(writer http.ResponseWriter, request *http.Request) {
	if err := request.ParseForm(); err != nil {
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	session, csrf, ok := h.session(writer, request)
	if !ok {
		return
	}
	if !h.identity.VerifyCSRF(request.Context(), session.ID, request.FormValue("csrf")) {
		h.renderError(writer, http.StatusForbidden)
		return
	}
	_, err := h.identity.CreateWorkspace(request.Context(), identity.Principal{
		UserID: session.UserID, AuthMethod: session.AuthMethod, AuthLevel: session.AuthLevel,
	}, identity.WorkspaceCreateInput{
		Name: request.FormValue("name"), Locale: request.FormValue("locale"),
	}, auditContext(request))
	if err != nil {
		if errors.Is(err, identity.ErrMFARequired) {
			h.beginMFALogin(writer, request, session, "/")
			return
		}
		key := "creator_admin.creation_failed"
		status := http.StatusServiceUnavailable
		var values map[string]any
		var allowance *identity.WorkspaceCreatorAllowanceError
		switch {
		case errors.As(err, &allowance):
			key, status = "managed.allowance_reached", http.StatusUnprocessableEntity
			values = map[string]any{"count": allowance.Count, "limit": allowance.Limit}
		case errors.Is(err, identity.ErrWorkspaceCreatorUnknown):
			key, status = "managed.attribution_unknown", http.StatusUnprocessableEntity
		case errors.Is(err, identity.ErrWorkspaceCreationDisabled):
			key, status = "creator_admin.creation_disabled", http.StatusForbidden
		case errors.Is(err, identity.ErrInvalidWorkspaceName):
			key, status = "creator_admin.invalid_name", http.StatusUnprocessableEntity
		case errors.Is(err, identity.ErrInvalidLocale):
			key, status = "creator_admin.invalid_locale", http.StatusUnprocessableEntity
		}
		message := h.catalog.Translate(h.pageLocale(writer, viewmodel.PageData{}), key, values)
		h.renderHome(writer, request, session, csrf, status, viewmodel.PageData{
			Error: message, WorkspaceName: request.FormValue("name"), WorkspaceLocale: request.FormValue("locale"),
		})
		return
	}
	h.redirect(writer, request, "/")
}

func (h *Handler) managementPrincipal(
	writer http.ResponseWriter,
	request *http.Request,
	workspaceID identity.WorkspaceID,
	permission identity.Permission,
) (identity.Principal, identity.Session, string, bool) {
	if err := request.ParseForm(); err != nil {
		h.renderError(writer, http.StatusBadRequest)
		return identity.Principal{}, identity.Session{}, "", false
	}
	principal, session, csrf, ok := h.workspaceSession(writer, request, workspaceID, permission)
	if !ok {
		return identity.Principal{}, identity.Session{}, "", false
	}
	if !h.identity.VerifyCSRF(request.Context(), session.ID, request.FormValue("csrf")) {
		h.renderError(writer, http.StatusForbidden)
		return identity.Principal{}, identity.Session{}, "", false
	}
	return principal, session, csrf, true
}

func (h *Handler) settingsPage(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	if _, _, _, ok := h.workspaceSession(writer, request, workspaceID, identity.MembersRead); !ok {
		return
	}
	h.redirect(writer, request, "/workspaces/"+workspaceID.String()+"/settings/members")
}

func (h *Handler) membersPage(writer http.ResponseWriter, request *http.Request) {
	if request.URL.Query().Has("workspace_roles") {
		h.memberWorkspaceRolesPage(writer, request)
		return
	}
	h.renderMembersList(writer, request)
}

func (h *Handler) memberMutation(writer http.ResponseWriter, request *http.Request) {
	if request.FormValue("action") == "workspace_roles" {
		h.memberWorkspaceRolesMutation(writer, request)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	permission := identity.MembersManage
	if request.FormValue("action") == "remove" {
		permission = identity.MembersDelete
	}
	principal, session, csrf, ok := h.managementPrincipal(writer, request, workspaceID, permission)
	if !ok {
		return
	}
	memberID, _ := identity.ParseMemberID(request.FormValue("member_id")) // malformed IDs match no member
	var err error
	switch request.FormValue("action") {
	case "role":
		role := identity.Role(request.FormValue("role"))
		if role != identity.Admin && role != identity.Member {
			h.memberMutationError(writer, request, principal, session, csrf, memberID, "The member role is invalid.")
			return
		}
		if request.FormValue("confirm_role") != "yes" {
			h.memberMutationError(writer, request, principal, session, csrf, memberID, "Confirm the member status change to continue.")
			return
		}
		err = h.identity.ChangeMemberRole(request.Context(), principal, memberID, role, auditContext(request))
	case "remove":
		if request.FormValue("confirm_remove") != "yes" {
			h.memberMutationError(writer, request, principal, session, csrf, memberID, "Confirm member removal to continue.")
			return
		}
		err = h.identity.RemoveMember(request.Context(), principal, memberID, auditContext(request))
	case "transfer":
		h.redirect(writer, request, "/workspaces/"+workspaceID.String()+"/ownership?member_id="+url.QueryEscape(memberID.String()))
		return
	default:
		h.memberMutationError(writer, request, principal, session, csrf, memberID, "The requested member action is invalid.")
		return
	}
	notificationFailed := errors.Is(err, identity.ErrMembershipNotification)
	if notificationFailed {
		err = nil
	}
	if err != nil {
		if errors.Is(err, identity.ErrLastOwner) {
			h.memberMutationError(writer, request, principal, session, csrf, memberID, "The final owner cannot be changed.")
			return
		}
		h.memberMutationError(writer, request, principal, session, csrf, memberID, "The member action could not be completed.")
		return
	}
	if request.FormValue("action") == "remove" {
		if !principal.Permissions[identity.MembersRead] {
			h.redirect(writer, request, "/?member_action=processed")
			return
		}
		if _, authErr := h.identity.AuthenticateSessionForWorkspace(request.Context(), cookieValue(request, "session"), workspaceID, ""); authErr != nil {
			target := "/?membership=left"
			if notificationFailed {
				target += "&notification=failed"
			}
			h.redirect(writer, request, target)
			return
		}
	}
	if notificationFailed {
		h.redirect(writer, request, "/workspaces/"+workspaceID.String()+"/settings/members?notification_warning=1")
		return
	}
	h.redirect(writer, request, "/workspaces/"+workspaceID.String()+"/settings/members")
}

func (h *Handler) invitationsPage(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	h.renderInvitationResult(writer, request, workspaceID, "", "", "", "")
}

func (h *Handler) invitationMutation(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	var permission identity.Permission
	switch request.FormValue("action") {
	case "create":
		permission = "invitations:create"
	case "resend":
		permission = "invitations:resend"
	case "revoke":
		permission = "invitations:delete"
	default:
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	principal, _, csrf, ok := h.managementPrincipal(writer, request, workspaceID, permission)
	if !ok {
		return
	}
	canRead := principal.Permissions["invitations:read"]
	if request.FormValue("action") == "create" {
		lifetime, valid := invitationFormLifetime(request.FormValue("lifetime"))
		if !valid {
			h.renderInvitationResult(writer, request, workspaceID, csrf, "", "", "The invitation lifetime is invalid.")
			return
		}
		roleIDs := make([]identity.WorkspaceRoleID, 0, len(request.Form["role_ids"]))
		for _, id := range request.Form["role_ids"] {
			roleIDs = append(roleIDs, identity.WorkspaceRoleID(id))
		}
		if request.FormValue("role") == string(identity.Member) && len(roleIDs) == 0 &&
			(request.FormValue("replace_invitation_id") == "" || canRead) {
			h.renderInvitationResult(writer, request, workspaceID, csrf, "", "", "invitations.role_required")
			return
		}
		var invitation identity.NewInvitation
		var err error
		if replace := request.FormValue("replace_invitation_id"); replace != "" {
			id, parseErr := identity.ParseInvitationID(replace)
			if parseErr != nil {
				h.renderInvitationResult(writer, request, workspaceID, csrf, "", "", "The invitation to replace is invalid.")
				return
			}
			invitation, err = h.identity.ReplaceInvitation(request.Context(), principal, id, request.FormValue("email"), identity.Role(request.FormValue("role")), lifetime, auditContext(request), roleIDs...)
		} else {
			invitation, err = h.identity.CreateInvitation(request.Context(), principal, request.FormValue("email"), identity.Role(request.FormValue("role")), lifetime, auditContext(request), roleIDs...)
		}
		if err != nil {
			if !canRead && (errors.Is(err, identity.ErrActiveInvitation) || errors.Is(err, identity.ErrInvalidInvitation) || errors.Is(err, identity.ErrInvalidRole) || errors.Is(err, identity.ErrForbidden)) {
				h.renderInvitationResult(writer, request, workspaceID, csrf, "", "", "")
				return
			}
			h.renderInvitationResult(writer, request, workspaceID, csrf, "", "", "The invitation could not be created.")
			return
		}
		link := invitationURL(h.publicURL, invitation.Secret)
		workspaceLocale, _ := h.identity.GetWorkspaceLocale(request.Context(), workspaceID)
		_, warning := h.deliverInvitation(request, workspaceID.String(), invitation.Email, link, workspaceLocale)
		if !canRead {
			link, warning = "", ""
		}
		h.renderInvitationResult(writer, request, workspaceID, csrf, link, warning, "")
		return
	}
	invitationID, _ := identity.ParseInvitationID(request.FormValue("invitation_id")) // malformed IDs match no invitation
	switch request.FormValue("action") {
	case "resend":
		secret, err := h.identity.ResendInvitation(request.Context(), principal, invitationID, 0, auditContext(request))
		if err != nil {
			if !canRead && (errors.Is(err, identity.ErrInvalidInvitation) || errors.Is(err, identity.ErrNotFound) || errors.Is(err, identity.ErrActiveInvitation) || errors.Is(err, identity.ErrForbidden)) {
				h.renderInvitationResult(writer, request, workspaceID, csrf, "", "", "")
				return
			}
			h.managementError(writer, request, workspaceID, "The invitation could not be resent.")
			return
		}
		invitation, err := h.identity.InvitationForSecret(request.Context(), secret)
		if err != nil {
			if !canRead && errors.Is(err, identity.ErrInvalidInvitation) {
				h.renderInvitationResult(writer, request, workspaceID, csrf, "", "", "")
				return
			}
			h.managementError(writer, request, workspaceID, "The invitation could not be found.")
			return
		}
		link := invitationURL(h.publicURL, secret)
		workspaceLocale, _ := h.identity.GetWorkspaceLocale(request.Context(), workspaceID)
		_, warning := h.deliverInvitation(request, workspaceID.String(), invitation.Email, link, workspaceLocale)
		if !canRead {
			link, warning = "", ""
		}
		h.renderInvitationResult(writer, request, workspaceID, csrf, link, warning, "")
		return
	case "revoke":
		if request.FormValue("confirm_revoke") != "yes" {
			h.managementError(writer, request, workspaceID, "Confirm invitation revocation to continue.")
			return
		}
		if err := h.identity.RevokeInvitation(request.Context(), principal, invitationID, auditContext(request)); err != nil {
			if !canRead && (errors.Is(err, identity.ErrInvalidInvitation) || errors.Is(err, identity.ErrNotFound) || errors.Is(err, identity.ErrForbidden)) {
				h.renderInvitationResult(writer, request, workspaceID, csrf, "", "", "")
				return
			}
			h.managementError(writer, request, workspaceID, "The invitation could not be revoked.")
			return
		}
		if !canRead {
			h.renderInvitationResult(writer, request, workspaceID, csrf, "", "", "")
			return
		}
		h.redirect(writer, request, "/workspaces/"+workspaceID.String()+"/settings/invitations")
	default:
		h.managementError(writer, request, workspaceID, "The requested invitation action is invalid.")
	}
}

func (h *Handler) renderInvitationResult(writer http.ResponseWriter, request *http.Request, workspaceID identity.WorkspaceID, csrf, link, warning, errorKey string) {
	principal, session, currentCSRF, ok := h.workspaceSession(writer, request, workspaceID, "")
	if !ok {
		return
	}
	canRead := principal.Permissions["invitations:read"]
	canCreate := principal.Permissions["invitations:create"]
	canResend := principal.Permissions["invitations:resend"]
	canDelete := principal.Permissions["invitations:delete"]
	if !canRead && !canCreate && !canResend && !canDelete {
		h.renderError(writer, http.StatusForbidden)
		return
	}
	if csrf == "" {
		csrf = currentCSRF
	}
	var invitations []identity.Invitation
	var roles []identity.WorkspaceRole
	var err error
	if canRead {
		invitations, err = h.identity.ListInvitations(request.Context(), principal)
		if err != nil {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
	}
	if canCreate {
		roles, err = h.identity.ListInvitationRoles(request.Context(), principal)
		if err != nil {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
	}
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	status := http.StatusOK
	data := viewmodel.PageData{
		Title: "Invitations", NavPage: "invitations", NavSection: "settings", CSRF: csrf, Workspace: workspaceByID(workspaces, workspaceID),
		Workspaces: workspaces, Invitations: invitations, InvitationRoles: roles, InvitationCanAdmin: principal.Role == identity.Owner, InvitationURL: link,
		InvitationProcessed: request.Method == http.MethodPost && !canRead && errorKey == "",
		InvitationCanRead:   canRead, InvitationCanCreate: canCreate, InvitationCanResend: canResend, InvitationCanDelete: canDelete,
		DeliveryWarning: warning, ErrorKey: errorKey,
	}
	if errorKey != "" {
		if !strings.HasPrefix(errorKey, "invitations.") {
			data.Error = errorKey
			data.ErrorKey = "errors.request_failed"
		}
		status = http.StatusUnprocessableEntity
		data.InvitationEmail = request.FormValue("email")
		data.InvitationLifetime = request.FormValue("lifetime")
		data.InvitationReplacement = request.FormValue("replace_invitation_id")
		data.InvitationDraftRole = identity.Role(request.FormValue("role"))
		data.InvitationDraftRoleIDs = make(map[identity.WorkspaceRoleID]bool, len(request.Form["role_ids"]))
		for _, roleID := range request.Form["role_ids"] {
			data.InvitationDraftRoleIDs[identity.WorkspaceRoleID(roleID)] = true
		}
	}
	h.renderInvitationComponent(writer, request, status, data, invitationManagementView)
}

func (h *Handler) tokensPage(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, _, csrf, ok := h.workspaceSession(writer, request, workspaceID, "")
	if !ok {
		return
	}
	h.renderTokenSettingsPage(writer, request, principal, csrf, http.StatusOK, "", "")
}

func (h *Handler) tokenMutation(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, _, csrf, ok := h.managementPrincipal(writer, request, workspaceID, "")
	if !ok {
		return
	}
	if request.FormValue("action") == "create" {
		var expiresAt *time.Time
		if raw := strings.TrimSpace(request.FormValue("expires_at")); raw != "" {
			value, err := time.Parse("2006-01-02", raw)
			if err != nil {
				h.renderTokenSettingsPage(writer, request, principal, csrf, http.StatusUnprocessableEntity, "", "errors.invalid_token_expiration")
				return
			}
			expiresAt = &value
		}
		scopes := make([]identity.Permission, 0, len(request.Form["scope"]))
		for _, scope := range request.Form["scope"] {
			scopes = append(scopes, identity.Permission(scope))
		}
		if len(scopes) == 0 {
			h.renderTokenSettingsPage(writer, request, principal, csrf, http.StatusUnprocessableEntity, "", "tokens.scope_required")
			return
		}
		token, err := h.identity.CreateAPIToken(request.Context(), principal, request.FormValue("name"), scopes, expiresAt, auditContext(request))
		if err != nil {
			if errors.Is(err, identity.ErrInvalidTokenExpiration) {
				h.renderTokenSettingsPage(writer, request, principal, csrf, http.StatusUnprocessableEntity, "", "errors.invalid_token_expiration")
				return
			}
			h.renderTokenSettingsPage(writer, request, principal, csrf, http.StatusUnprocessableEntity, "", "The token could not be created.")
			return
		}
		h.renderTokenSettingsPage(writer, request, principal, csrf, http.StatusOK, token.Secret, "")
		return
	}
	tokenID, _ := identity.ParseAPITokenID(request.PathValue("tokenId")) // malformed IDs match no token
	if request.FormValue("action") == "revoke" {
		if err := h.identity.RevokeAPIToken(request.Context(), principal, tokenID, auditContext(request)); err != nil {
			h.renderTokenSettingsPage(writer, request, principal, csrf, http.StatusUnprocessableEntity, "", "The token could not be revoked.")
			return
		}
		h.redirect(writer, request, "/workspaces/"+workspaceID.String()+"/settings/tokens")
		return
	}
	h.renderTokenSettingsPage(writer, request, principal, csrf, http.StatusUnprocessableEntity, "", "The requested token action is invalid.")
}

func (h *Handler) renderTokenSettingsPage(
	writer http.ResponseWriter,
	request *http.Request,
	principal identity.Principal,
	csrf string,
	status int,
	secret string,
	errorMessage string,
) {
	workspaces, err := h.identity.ListWorkspaces(request.Context(), principal.UserID)
	if err != nil {
		if secret != "" {
			h.renderCredentialReadback(writer, request, principal, csrf, secret, false)
			return
		}
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	tokens, err := h.identity.ListAPITokens(request.Context(), principal)
	if err != nil {
		if secret != "" && !errors.Is(err, identity.ErrForbidden) {
			h.renderCredentialReadback(writer, request, principal, csrf, secret, false)
			return
		}
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	scopes, err := h.identity.AvailableAPITokenScopes(request.Context(), principal)
	if err != nil {
		if secret != "" && !errors.Is(err, identity.ErrForbidden) {
			h.renderCredentialReadback(writer, request, principal, csrf, secret, false)
			return
		}
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	data := viewmodel.PageData{
		Title: "API tokens", NavPage: "tokens", NavSection: "settings", CSRF: csrf,
		Workspace: workspaceByID(workspaces, principal.WorkspaceID), Workspaces: workspaces,
		Tokens: tokens, TokenScopes: scopes, TokenSecret: secret, Error: errorMessage,
	}
	if errorMessage == "tokens.scope_required" || errorMessage == "errors.invalid_token_expiration" {
		data.Error, data.ErrorKey = "", errorMessage
	}
	if status == http.StatusUnprocessableEntity && request.FormValue("action") == "create" {
		data.TokenDraft = true
		data.TokenName = request.FormValue("name")
		data.TokenExpiry = request.FormValue("expires_at")
		data.TokenSelectedScopes = make(map[identity.Permission]bool)
		for _, scope := range request.Form["scope"] {
			data.TokenSelectedScopes[identity.Permission(scope)] = true
		}
	}
	h.renderSettingsPage(writer, request, status, data, apiTokenSettingsPage)
}

func (h *Handler) provisioningPage(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, session, csrf, ok := h.workspaceSession(writer, request, workspaceID, identity.SCIMManage)
	if !ok {
		return
	}
	h.renderProvisioningPage(writer, request, principal, session, csrf, http.StatusOK, "", "")
}

func (h *Handler) provisioningMutation(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, session, csrf, ok := h.managementPrincipal(writer, request, workspaceID, identity.SCIMManage)
	if !ok {
		return
	}
	switch request.FormValue("action") {
	case "create":
		token, err := h.identity.CreateSCIMToken(request.Context(), principal, auditContext(request))
		if err != nil {
			h.renderProvisioningPage(writer, request, principal, session, csrf, http.StatusUnprocessableEntity, "", "The SCIM credential could not be created.")
			return
		}
		h.renderProvisioningPage(writer, request, principal, session, csrf, http.StatusOK, token.Secret, "")
	case "revoke":
		if err := h.identity.RevokeSCIMToken(request.Context(), principal, auditContext(request)); err != nil {
			h.renderProvisioningPage(writer, request, principal, session, csrf, http.StatusUnprocessableEntity, "", "The SCIM credential could not be revoked.")
			return
		}
		h.redirect(writer, request, "/workspaces/"+workspaceID.String()+"/settings/provisioning")
	case "default_role":
		if err := h.identity.SetSCIMDefaultRole(request.Context(), principal, identity.WorkspaceRoleID(request.FormValue("role_id")), auditContext(request)); err != nil {
			h.renderProvisioningPage(writer, request, principal, session, csrf, http.StatusUnprocessableEntity, "", "The requested SCIM action is invalid.")
			return
		}
		h.redirect(writer, request, "/workspaces/"+workspaceID.String()+"/settings/provisioning?saved=1")
	default:
		h.renderProvisioningPage(writer, request, principal, session, csrf, http.StatusUnprocessableEntity, "", "The requested SCIM action is invalid.")
	}
}

func (h *Handler) renderProvisioningPage(
	writer http.ResponseWriter,
	request *http.Request,
	principal identity.Principal,
	session identity.Session,
	csrf string,
	status int,
	secret string,
	errorMessage string,
) {
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		if secret != "" {
			h.renderCredentialReadback(writer, request, principal, csrf, secret, true)
			return
		}
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	defaultRole, err := h.identity.GetSCIMDefaultRole(request.Context(), principal)
	if err != nil {
		if secret != "" && !errors.Is(err, identity.ErrForbidden) {
			h.renderCredentialReadback(writer, request, principal, csrf, secret, true)
			return
		}
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	defaultRoles, err := h.identity.ListSCIMDefaultRoles(request.Context(), principal)
	if err != nil {
		if secret != "" && !errors.Is(err, identity.ErrForbidden) {
			h.renderCredentialReadback(writer, request, principal, csrf, secret, true)
			return
		}
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	workspaceID := principal.WorkspaceID
	h.renderSettingsPage(writer, request, status, viewmodel.PageData{
		Title: "SCIM provisioning", NavPage: "provisioning", NavSection: "settings", CSRF: csrf,
		Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces,
		SCIMEndpoint: scimEndpoint(h.publicURL, h.cfg.Secure, request, workspaceID), SCIMTokenSecret: secret, Error: errorMessage,
		SCIMDefaultRole: defaultRole, SCIMDefaultRoles: defaultRoles, Saved: request.Method == http.MethodGet && request.URL.Query().Get("saved") == "1",
	}, scimProvisioningSettingsPage)
}

func (h *Handler) renderCredentialReadback(writer http.ResponseWriter, request *http.Request, principal identity.Principal, csrf, secret string, scim bool) {
	data := viewmodel.PageData{
		Title: "API tokens", NavPage: "tokens", NavSection: "settings", CSRF: csrf,
		Workspace: workspaceByID(nil, principal.WorkspaceID), TokenSecret: secret,
	}
	if scim {
		data.Title, data.NavPage = "SCIM provisioning", "provisioning"
		data.TokenSecret, data.SCIMTokenSecret = "", secret
	}
	h.renderSettingsPage(writer, request, http.StatusOK, data, credentialReadbackPage)
}

func scimEndpoint(publicURL string, secure bool, request *http.Request, workspaceID identity.WorkspaceID) string {
	base := strings.TrimRight(strings.TrimSpace(publicURL), "/")
	if base == "" {
		scheme := request.URL.Scheme
		if scheme == "" {
			scheme = "http"
			if secure {
				scheme = "https"
			}
		}
		base = scheme + "://" + request.Host
	}
	return base + "/scim/v2/" + url.PathEscape(workspaceID.String())
}

func (h *Handler) sessionsPage(request *http.Request) authPageOutput {
	session, csrf, ok := h.checkSession(request)
	if !ok {
		return authSessionFailure(http.StatusSeeOther)
	}
	sessions, err := h.identity.ListSessions(request.Context(), session.UserID)
	if err != nil {
		return authPageOutput{status: http.StatusInternalServerError}
	}
	return authPageOutput{kind: authPageSessions, data: viewmodel.PageData{Title: "Sessions", NavPage: "sessions", CSRF: csrf, Sessions: sessions, CurrentSessionID: session.ID, Saved: request.URL.Query().Get("revoked") == "1"}}
}

func (h *Handler) sessionMutation(request *http.Request) authPageOutput {
	session, status := h.checkCSRFSession(request)
	if status != http.StatusOK {
		return authSessionFailure(status)
	}
	if _, err := h.identity.RevokeSession(request.Context(), session.UserID, request.PathValue("sessionId"), auditContext(request)); err != nil {
		if errors.Is(err, identity.ErrInvalidSession) {
			return authPageOutput{kind: authPageSessionsConflict, status: http.StatusConflict, data: viewmodel.PageData{Title: "Sessions", NavPage: "sessions", ErrorKey: "sessions.revoke_unavailable"}}
		}
		return authPageOutput{status: http.StatusInternalServerError}
	}
	return authPageOutput{kind: authPageRedirect, target: "/sessions?revoked=1"}
}

func (h *Handler) exportPage(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	_, session, csrf, ok := h.workspaceSession(writer, request, workspaceID, identity.Permission("exports:create"))
	if !ok {
		return
	}
	if h.exporter == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	h.renderSettingsPage(writer, request, http.StatusOK, viewmodel.PageData{
		Title: "Export", NavPage: "export", NavSection: "settings", CSRF: csrf,
		Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces,
		DefaultWorkspaceHref: h.defaultHomeHref(request.Context(), session.UserID),
	}, exportSettingsView)
}

func (h *Handler) auditHistoryPage(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, session, csrf, ok := h.workspaceSession(writer, request, workspaceID, identity.AuditRead)
	if !ok {
		return
	}
	// The page shell renders first and forms.js fetches the table as a fragment
	// (lazy loading). Without JavaScript, the placeholder links to ?all=1, which
	// renders the table inline.
	fragment := request.Header.Get("HX-Request") == "true" && request.URL.Query().Get("part") == "table"
	lazy := !fragment && request.URL.Query().Get("all") != "1"
	var history []identity.AuditHistoryEntry
	if !lazy {
		var err error
		history, err = h.identity.ListAuditHistory(request.Context(), principal, workspaceID)
		if err != nil {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
	}
	// Emails name actors in history rows only, so the member lookup is skipped for an empty or lazy table.
	var emails map[identity.UserID]string
	if len(history) > 0 {
		emails = h.auditActorEmails(request.Context(), principal)
	}
	if fragment {
		locale, err := h.identity.GetWorkspaceLocale(request.Context(), workspaceID)
		if err != nil {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
		data := viewmodel.PageData{Workspace: identity.WorkspaceSummary{Locale: locale}, AuditHistory: history, AuditActorEmails: emails}
		h.render(writer, http.StatusOK, "audit-table", data)
		return
	}
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	data := viewmodel.PageData{
		Title: "Audit history", NavPage: "audit", NavSection: "settings", CSRF: csrf,
		Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces,
		AuditHistory: history, AuditActorEmails: emails, AuditLazy: lazy, CurrentPath: request.URL.Path,
		DefaultWorkspaceHref: h.defaultHomeHref(request.Context(), session.UserID),
	}
	h.render(writer, http.StatusOK, "audit-history", data)
}

// auditActorEmails maps workspace users to their emails so the audit table can name actors. A user who has left
// the workspace is absent, and the table falls back to the user ID. A caller without member read access gets none.
func (h *Handler) auditActorEmails(ctx context.Context, principal identity.Principal) map[identity.UserID]string {
	members, err := h.identity.ListMembers(ctx, principal)
	if err != nil {
		return nil
	}
	emails := make(map[identity.UserID]string, len(members))
	for _, member := range members {
		emails[member.UserID] = member.Email
	}
	return emails
}

func (h *Handler) exportWorkspace(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, _, _, ok := h.workspaceSession(writer, request, workspaceID, identity.Permission("exports:create"))
	if !ok {
		return
	}
	if h.exporter == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	encoded, err := h.exporter.Export(request.Context(), principal, workspaceID, auditContext(request))
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrInvalidToken) {
			status = http.StatusNotFound
			if plan, readErr := h.identity.PlanResourceAccess(request.Context(), principal, workspaceID, identity.WorkspaceRead); readErr == nil && plan.Allows(identity.ResourceAttributes{}) {
				status = http.StatusForbidden
			}
		}
		h.renderError(writer, status)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("Content-Disposition", `attachment; filename="workspace-export.json"`)
	writer.Header().Set("Content-Length", strconv.Itoa(len(encoded)))
	writer.WriteHeader(http.StatusOK)
	if n, err := writer.Write(encoded); err != nil || n != len(encoded) {
		h.logger.ErrorContext(request.Context(), "workspace export download interrupted")
	}
}

func (h *Handler) securityPage(request *http.Request) authPageOutput {
	session, csrf, ok := h.checkSession(request)
	if !ok {
		return authSessionFailure(http.StatusSeeOther)
	}
	status, _ := h.identity.MFAStatus(request.Context(), session.UserID)
	passkeys, _ := h.identity.ListPasskeys(request.Context(), session.UserID)
	return authPageOutput{kind: authPageSecurity, status: http.StatusOK, data: viewmodel.PageData{
		Title: "Security", NavPage: "security", CSRF: csrf, OIDCProviders: h.providers(),
		Error: request.URL.Query().Get("error"), Email: session.UserID.String(), MFAStatus: status, Passkeys: passkeys,
	}}
}

func (h *Handler) securityMutation(request *http.Request) authPageOutput {
	if err := request.ParseForm(); err != nil {
		return authPageOutput{status: http.StatusBadRequest}
	}
	session, _, ok := h.checkSession(request)
	if !ok {
		return authSessionFailure(http.StatusSeeOther)
	}
	if !h.identity.VerifyCSRF(request.Context(), session.ID, request.FormValue("csrf")) {
		return authPageOutput{status: http.StatusForbidden}
	}
	failure := func(status int, message string) authPageOutput {
		output := h.securityPage(request)
		if output.kind == authPageSecurity {
			output.status = status
			output.data.Error = message
		}
		return output
	}
	if h.oidc == nil || len(h.providers()) == 0 || request.FormValue("provider") == "" {
		return failure(http.StatusUnprocessableEntity, "No OIDC provider is configured.")
	}
	if err := h.identity.ReauthenticateLocal(request.Context(), session.UserID, request.FormValue("password")); err != nil {
		return failure(http.StatusUnauthorized, "Reauthentication failed.")
	}
	transaction, loginURL, err := h.oidc.BeginLink(request.Context(), h.identity, request.FormValue("provider"), session.ID, session.UserID)
	if err != nil {
		return failure(http.StatusUnprocessableEntity, "The OIDC link could not be started.")
	}
	return authPageOutput{kind: authPageOIDCLink, target: loginURL, oidcTransaction: transaction}
}

func (h *Handler) invitationPage(request *http.Request) invitationOutput {
	return h.invitationPageResult(request, http.StatusOK, "")
}

func (h *Handler) invitationPageResult(request *http.Request, status int, errorKey string) invitationOutput {
	secret := request.PathValue("secret")
	invitation, err := h.identity.InvitationForSecret(request.Context(), secret)
	if err != nil {
		if status == http.StatusOK {
			status = http.StatusNotFound
			errorKey = "invitations.unavailable"
		}
		if errorKey == "" {
			errorKey = "invitations.unavailable"
		}
		return invitationOutput{kind: invitationPageMarkup, status: status, data: viewmodel.PageData{
			Title: "Workspace invitation", InvitationSecret: secret,
			ErrorKey: errorKey,
		}}
	}
	newCSRF := ""
	csrf := ""
	authenticated := false
	if session, err := h.identity.AuthenticateSession(request.Context(), cookieValue(request, "session")); err == nil {
		csrf = cookieValue(request, "csrf")
		_ = session
		authenticated = csrf != ""
	} else {
		csrf = cookieValue(request, "invitation_csrf")
		if csrf == "" {
			csrf, err = id.New()
			if err != nil {
				return invitationOutput{status: http.StatusInternalServerError}
			}
			newCSRF = csrf
		}
	}
	return invitationOutput{kind: invitationPageMarkup, status: status, newCSRF: newCSRF, data: viewmodel.PageData{
		Title: "Workspace invitation", CSRF: csrf, Invitation: invitation,
		InvitationSecret: secret, InvitationAuthenticated: authenticated,
		ErrorKey: errorKey,
	}}
}

func (h *Handler) invitationPost(request *http.Request) invitationOutput {
	if err := request.ParseForm(); err != nil {
		return invitationOutput{status: http.StatusBadRequest}
	}
	secret := request.PathValue("secret")
	if request.FormValue("action") == "register" {
		if !sameValue(cookieValue(request, "invitation_csrf"), request.FormValue("csrf")) {
			return invitationOutput{status: http.StatusForbidden}
		}
		invitation, err := h.identity.InvitationForSecret(request.Context(), secret)
		if err != nil {
			return h.invitationPageResult(request, http.StatusUnprocessableEntity, "invitations.registration_failed")
		}
		verification, err := h.identity.BeginInvitationEmailVerification(request.Context(), secret)
		if err != nil {
			return h.invitationPageResult(request, http.StatusUnprocessableEntity, "invitations.registration_failed")
		}
		locale, ok := i18n.ParseLocale(invitation.WorkspaceLocale)
		if !ok {
			locale = i18n.English
		}
		link := accountURL(h.publicURL, "/invitations/", verification.Secret) + "/verify"
		subject := h.catalog.Translate(locale, "email.verification_subject", nil)
		body := h.catalog.Translate(locale, "email.verification_body", map[string]any{"link": link})
		if !appmail.Enabled(h.mailer) {
			return h.invitationPageResult(request, http.StatusServiceUnavailable, "invitations.verification_delivery_failed")
		}
		if err := h.mailer.Send(request.Context(), verification.Email, subject, body); err != nil {
			return h.invitationPageResult(request, http.StatusServiceUnavailable, "invitations.verification_delivery_failed")
		}
		return invitationOutput{kind: invitationProofSent, status: http.StatusOK, data: viewmodel.PageData{
			Title: "Workspace invitation", Invitation: invitation, InvitationSecret: secret,
		}}
	}
	session, status := h.checkCSRFSession(request)
	if status != http.StatusOK {
		if status == http.StatusSeeOther {
			return invitationOutput{kind: invitationRedirect, target: "/login"}
		}
		return invitationOutput{status: status}
	}
	if request.FormValue("action") == "verify" {
		handoff, err := h.identity.BeginInvitationReturn(request.Context(), secret)
		if err != nil {
			return h.invitationPageResult(request, http.StatusUnprocessableEntity, "invitations.unavailable")
		}
		return invitationOutput{kind: invitationHandoff, handoff: handoff, target: "/account"}
	}
	workspaceID, err := h.identity.AcceptInvitation(request.Context(), secret, session.UserID, auditContext(request))
	if errors.Is(err, identity.ErrMembershipNotification) {
		return invitationOutput{kind: invitationNotice, target: h.invitationDestination(request.Context(), cookieValue(request, "session"), workspaceID)}
	}
	if err != nil {
		return h.invitationPageResult(request, http.StatusUnprocessableEntity, invitationAdmissionErrorKey(err, "invitations.accept_failed"))
	}
	return invitationOutput{kind: invitationRedirect, target: h.invitationDestination(request.Context(), cookieValue(request, "session"), workspaceID)}
}

func invitationFormLifetime(raw string) (time.Duration, bool) {
	if strings.TrimSpace(raw) == "" {
		return 0, true
	}
	minutes, err := strconv.Atoi(raw)
	if err != nil || minutes < 1 || minutes > 30*24*60 {
		return 0, false
	}
	return time.Duration(minutes) * time.Minute, true
}

func (h *Handler) managementError(writer http.ResponseWriter, request *http.Request, workspaceID identity.WorkspaceID, message string) {
	workspaces, err := h.identity.ListWorkspaces(request.Context(), cookieUserID(request, h.identity))
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	h.render(writer, http.StatusUnprocessableEntity, "error.html", viewmodel.PageData{
		Title: "Request failed", Error: message, Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces,
	})
}

func (h *Handler) providers() []identity.OIDCProviderInfo {
	if h.oidc == nil {
		return nil
	}
	return h.oidc.Providers()
}

func (h *Handler) deliverInvitation(request *http.Request, workspaceID, recipient, link, workspaceLocale string) (bool, string) {
	locale, ok := i18n.ParseLocale(workspaceLocale)
	if !ok {
		locale = i18n.English
	}
	subject := h.catalog.Translate(locale, "email.invitation_subject", nil)
	body := h.catalog.Translate(locale, "email.invitation_body", map[string]any{"link": link})
	if err := appmail.SendFor(request.Context(), h.mailer, workspaceID, recipient, subject, body); err != nil {
		if errors.Is(err, appmail.ErrNotConfigured) {
			return false, ""
		}
		return false, "Invitation email could not be delivered. Share the invitation link manually."
	}
	return true, ""
}

func (h *Handler) setOIDCCookies(writer http.ResponseWriter, purpose string, transaction identity.OIDCTransaction) {
	expires := transaction.ExpiresAt
	h.setCookie(writer, "oidc_flow", purpose, expires, true)
	h.setCookie(writer, "oidc_state", transaction.State, expires, true)
	h.setCookie(writer, "oidc_verifier", transaction.PKCEVerifier, expires, true)
	h.setCookie(writer, "oidc_nonce", transaction.Nonce, expires, true)
}

func (h *Handler) redirectURL(writer http.ResponseWriter, request *http.Request, target string) {
	http.Redirect(writer, request, target, http.StatusFound)
}

func safeReturnTo(value string) string {
	if !isValidRedirect(value) {
		return "/"
	}
	value = strings.ReplaceAll(value, "\\", "/")
	parsed, err := url.Parse(value)
	if err != nil {
		return "/"
	}
	return parsed.RequestURI()
}

func isValidRedirect(value string) bool {
	value = strings.ReplaceAll(value, "\\", "/")
	parsed, err := url.Parse(value)
	return err == nil && parsed.Path != "" && parsed.Path[0] == '/' &&
		!strings.HasPrefix(parsed.Path, "//") && !strings.HasPrefix(parsed.Path, "/\\") &&
		parsed.Host == "" && parsed.Scheme == ""
}

func sameValue(a, b string) bool {
	return a != "" && b != "" && a == b
}

func invitationURL(publicURL, secret string) string {
	path := "/invitations/" + url.PathEscape(secret)
	if strings.TrimSpace(publicURL) == "" {
		return path
	}
	return strings.TrimRight(publicURL, "/") + path
}

func cookieUserID(request *http.Request, service *identity.Service) identity.UserID {
	session, err := service.AuthenticateSession(request.Context(), cookieValue(request, "session"))
	if err != nil {
		return 0
	}
	return session.UserID
}
