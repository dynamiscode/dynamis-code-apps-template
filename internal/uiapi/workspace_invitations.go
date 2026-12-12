package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

const (
	permissionInvitationsRead   identity.Permission = "invitations:read"
	permissionInvitationsCreate identity.Permission = "invitations:create"
	permissionInvitationsResend identity.Permission = "invitations:resend"
	permissionInvitationsDelete identity.Permission = "invitations:delete"
)

type workspaceInvitationItemJSON struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	RoleIDs   []string  `json:"roleIds"`
	Status    string    `json:"status"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type workspaceInvitationRoleJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type workspaceInvitationsJSON struct {
	WorkspaceID   int64                         `json:"workspaceId"`
	WorkspaceName string                        `json:"workspaceName"`
	Role          string                        `json:"role"`
	CanRead       bool                          `json:"canRead"`
	CanCreate     bool                          `json:"canCreate"`
	CanResend     bool                          `json:"canResend"`
	CanDelete     bool                          `json:"canDelete"`
	CanAdmin      bool                          `json:"canAdmin"`
	Invitations   []workspaceInvitationItemJSON `json:"invitations"`
	Roles         []workspaceInvitationRoleJSON `json:"roles"`
}

type workspaceInvitationResultJSON struct {
	InvitationID    string `json:"invitationId,omitempty"`
	Email           string `json:"email,omitempty"`
	Link            string `json:"link,omitempty"`
	DeliveryWarning string `json:"deliveryWarning,omitempty"`
	Revoked         bool   `json:"revoked,omitempty"`
}

func parseInvitationWorkspaceID(w http.ResponseWriter, r *http.Request) (identity.WorkspaceID, bool) {
	parsed, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return 0, false
	}
	return identity.WorkspaceID(parsed), true
}

// invitationActor resolves one permission fact for the session workspace.
// Go recomputes current membership and permissions on this request; the
// identity service rechecks the same permission inside each mutation.
func (h *Handler) invitationActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permission)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

func writeInvitationFields(w http.ResponseWriter, r *http.Request, fields map[string]string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "urn:dynamis-code:problem:invitation-invalid", "title": http.StatusText(http.StatusUnprocessableEntity),
		"status": http.StatusUnprocessableEntity, "detail": "Check the highlighted fields, then try again.", "instance": "urn:request:" + requestID(r),
		"code": "invitation-invalid", "requestId": requestID(r), "fields": fields,
	})
}

func (h *Handler) invitationProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "forbidden", "The requested invitation action is not available.", requestID(r))
	case errors.Is(err, identity.ErrActiveInvitation):
		writeProblem(w, http.StatusConflict, "invitation-active", "An active invitation already exists for this email.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "invitation-not-found", "The invitation was not found.", requestID(r))
	case errors.Is(err, identity.ErrInvalidInvitation):
		writeProblem(w, http.StatusConflict, "invitation-conflict", "The invitation is no longer available for this action.", requestID(r))
	case errors.Is(err, identity.ErrInvalidRole):
		writeInvitationFields(w, r, map[string]string{"roleIds": "The selected workspace role is unavailable."})
	default:
		writeProblem(w, http.StatusInternalServerError, "invitation-failed", "Unable to complete the invitation request.", requestID(r))
	}
}

// workspaceInvitations serves the legacy invitation-administration read: any
// one of the four invitation permissions opens the page, the list only loads
// for readers, and offerable roles only for creators.
func (h *Handler) workspaceInvitations(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseInvitationWorkspaceID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var principal identity.Principal
	canRead := false
	canCreate := false
	canResend := false
	canDelete := false
	for _, fact := range []struct {
		permission identity.Permission
		grant      *bool
	}{
		{permissionInvitationsRead, &canRead},
		{permissionInvitationsCreate, &canCreate},
		{permissionInvitationsResend, &canResend},
		{permissionInvitationsDelete, &canDelete},
	} {
		authorized, err := h.identity.Authorize(ctx, session.UserID, workspaceID, fact.permission)
		if err == nil {
			*fact.grant = true
			principal = authorized
		}
	}
	if !canRead && !canCreate && !canResend && !canDelete {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	workspaceName := ""
	if summaries, err := h.identity.ListWorkspaces(ctx, session.UserID); err == nil {
		for _, summary := range summaries {
			if summary.ID == workspaceID {
				workspaceName = summary.Name
			}
		}
	}
	invitations := []workspaceInvitationItemJSON{}
	if canRead {
		listed, err := h.identity.ListInvitations(ctx, principal)
		if err != nil {
			h.invitationProblem(w, r, err)
			return
		}
		now := time.Now().UTC()
		for _, invitation := range listed {
			roleIDs := make([]string, 0, len(invitation.RoleIDs))
			for _, roleID := range invitation.RoleIDs {
				roleIDs = append(roleIDs, string(roleID))
			}
			invitations = append(invitations, workspaceInvitationItemJSON{
				ID: invitation.ID.String(), Email: invitation.Email, Role: string(invitation.Role),
				RoleIDs: roleIDs, Status: string(invitation.Status(now)), ExpiresAt: invitation.ExpiresAt,
			})
		}
	}
	roles := []workspaceInvitationRoleJSON{}
	if canCreate {
		listed, err := h.identity.ListInvitationRoles(ctx, principal)
		if err != nil {
			h.invitationProblem(w, r, err)
			return
		}
		for _, role := range listed {
			roles = append(roles, workspaceInvitationRoleJSON{ID: string(role.ID), Name: role.Name})
		}
	}
	writeJSON(w, http.StatusOK, workspaceInvitationsJSON{
		WorkspaceID: int64(workspaceID), WorkspaceName: workspaceName, Role: string(principal.Role),
		CanRead: canRead, CanCreate: canCreate, CanResend: canResend, CanDelete: canDelete,
		CanAdmin: principal.Role == identity.Owner, Invitations: invitations, Roles: roles,
	})
}

func (h *Handler) decodeInvitationBody(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return false
	}
	return true
}

func (h *Handler) invitationLink(secret string) string {
	path := "/invitations/" + url.PathEscape(secret)
	if strings.TrimSpace(h.invitePublicURL) == "" {
		return path
	}
	return strings.TrimRight(h.invitePublicURL, "/") + path
}

// deliverWorkspaceInvitation mirrors the legacy page mail: an unconfigured
// mailer is silent, a send failure warns the manager to share the link.
func (h *Handler) deliverWorkspaceInvitation(ctx context.Context, workspaceID identity.WorkspaceID, recipient, link string) string {
	if h.inviteMailer == nil || h.inviteCatalog == nil || !appmail.Enabled(h.inviteMailer) {
		return ""
	}
	locale := i18n.English
	if workspaceLocale, err := h.identity.GetWorkspaceLocale(ctx, workspaceID); err == nil {
		if parsed, ok := i18n.ParseLocale(workspaceLocale); ok {
			locale = parsed
		}
	}
	subject := h.inviteCatalog.Translate(locale, "email.invitation_subject", nil)
	body := h.inviteCatalog.Translate(locale, "email.invitation_body", map[string]any{"link": link})
	err := appmail.SendFor(ctx, h.inviteMailer, workspaceID.String(), recipient, subject, body)
	if errors.Is(err, appmail.ErrNotConfigured) {
		return ""
	}
	if err != nil {
		return "Invitation email could not be delivered. Share the invitation link manually."
	}
	return ""
}

func (h *Handler) invitationResult(w http.ResponseWriter, r *http.Request, principal identity.Principal, invitation identity.Invitation, secret string) {
	result := workspaceInvitationResultJSON{InvitationID: invitation.ID.String(), Email: invitation.Email}
	link := h.invitationLink(secret)
	warning := h.deliverWorkspaceInvitation(r.Context(), principal.WorkspaceID, invitation.Email, link)
	// Only invitation readers may copy the link, matching the legacy page.
	if principal.Permissions[permissionInvitationsRead] {
		result.Link = link
		result.DeliveryWarning = warning
	}
	writeJSON(w, http.StatusOK, result)
}

type createWorkspaceInvitationInput struct {
	Email               string   `json:"email"`
	Role                string   `json:"role"`
	RoleIDs             []string `json:"roleIds"`
	LifetimeMinutes     *int     `json:"lifetimeMinutes"`
	ReplaceInvitationID string   `json:"replaceInvitationId"`
}

func (h *Handler) createWorkspaceInvitation(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseInvitationWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.invitationActor(w, r, session, workspaceID, permissionInvitationsCreate)
	if !ok {
		return
	}
	var input createWorkspaceInvitationInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	fields := map[string]string{}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if parsed, err := mail.ParseAddress(email); err != nil || parsed.Address != email || len(email) > 320 {
		fields["email"] = "Enter a valid email address."
	}
	role := identity.Role(input.Role)
	if role != identity.Member && role != identity.Admin {
		fields["role"] = "Choose a member or admin status."
	}
	if role == identity.Member && len(input.RoleIDs) == 0 {
		fields["roleIds"] = "Select at least one workspace role for a member."
	}
	var lifetime time.Duration
	if input.LifetimeMinutes != nil {
		if *input.LifetimeMinutes < 1 || *input.LifetimeMinutes > 30*24*60 {
			fields["lifetime"] = "The invitation lifetime is invalid."
		} else {
			lifetime = time.Duration(*input.LifetimeMinutes) * time.Minute
		}
	}
	var replaceID identity.InvitationID
	if input.ReplaceInvitationID != "" {
		parsed, err := identity.ParseInvitationID(input.ReplaceInvitationID)
		if err != nil {
			fields["replaceInvitationId"] = "The invitation to replace is invalid."
		} else {
			replaceID = parsed
		}
	}
	if len(fields) > 0 {
		writeInvitationFields(w, r, fields)
		return
	}
	roleIDs := make([]identity.WorkspaceRoleID, 0, len(input.RoleIDs))
	for _, id := range input.RoleIDs {
		roleIDs = append(roleIDs, identity.WorkspaceRoleID(id))
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	var invitation identity.NewInvitation
	var err error
	if replaceID != 0 {
		invitation, err = h.identity.ReplaceInvitation(r.Context(), principal, replaceID, email, role, lifetime, audit, roleIDs...)
	} else {
		invitation, err = h.identity.CreateInvitation(r.Context(), principal, email, role, lifetime, audit, roleIDs...)
	}
	if err != nil {
		h.invitationProblem(w, r, err)
		return
	}
	h.invitationResult(w, r, principal, invitation.Invitation, invitation.Secret)
}

type resendWorkspaceInvitationInput struct {
	InvitationID string `json:"invitationId"`
}

func (h *Handler) resendWorkspaceInvitation(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseInvitationWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.invitationActor(w, r, session, workspaceID, permissionInvitationsResend)
	if !ok {
		return
	}
	var input resendWorkspaceInvitationInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	invitationID, err := identity.ParseInvitationID(input.InvitationID)
	if err != nil {
		writeProblem(w, http.StatusNotFound, "invitation-not-found", "The invitation was not found.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	secret, err := h.identity.ResendInvitation(r.Context(), principal, invitationID, 0, audit)
	if err != nil {
		h.invitationProblem(w, r, err)
		return
	}
	invitation, err := h.identity.InvitationForSecret(r.Context(), secret)
	if err != nil {
		h.invitationProblem(w, r, err)
		return
	}
	h.invitationResult(w, r, principal, invitation, secret)
}

type revokeWorkspaceInvitationInput struct {
	InvitationID string `json:"invitationId"`
	Confirm      bool   `json:"confirm"`
}

func (h *Handler) revokeWorkspaceInvitation(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseInvitationWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.invitationActor(w, r, session, workspaceID, permissionInvitationsDelete)
	if !ok {
		return
	}
	var input revokeWorkspaceInvitationInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	invitationID, err := identity.ParseInvitationID(input.InvitationID)
	if err != nil {
		writeProblem(w, http.StatusNotFound, "invitation-not-found", "The invitation was not found.", requestID(r))
		return
	}
	if !input.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "confirmation-required", "Confirm invitation revocation to continue.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if err := h.identity.RevokeInvitation(r.Context(), principal, invitationID, audit); err != nil {
		h.invitationProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, workspaceInvitationResultJSON{InvitationID: invitationID.String(), Revoked: true})
}
