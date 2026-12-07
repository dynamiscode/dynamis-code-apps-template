package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

type memberResponse struct {
	ID        identity.MemberID `json:"id"`
	Email     string            `json:"email"`
	Role      identity.Role     `json:"role"`
	CreatedAt time.Time         `json:"createdAt"`
}

type invitationResponse struct {
	ID         identity.InvitationID      `json:"id"`
	Workspace  identity.WorkspaceID       `json:"workspaceId"`
	Email      string                     `json:"email"`
	Role       identity.Role              `json:"role"`
	RoleIDs    []identity.WorkspaceRoleID `json:"roleIds"`
	CreatedAt  time.Time                  `json:"createdAt"`
	ExpiresAt  time.Time                  `json:"expiresAt"`
	AcceptedAt *time.Time                 `json:"acceptedAt,omitempty"`
	ExpiredAt  *time.Time                 `json:"expiredAt,omitempty"`
	RevokedAt  *time.Time                 `json:"revokedAt,omitempty"`
}

type tokenResponse struct {
	ID          identity.APITokenID   `json:"id"`
	UserID      string                `json:"userId"`
	WorkspaceID identity.WorkspaceID  `json:"workspaceId"`
	Name        string                `json:"name"`
	Scopes      []identity.Permission `json:"scopes"`
	CreatedAt   time.Time             `json:"createdAt"`
	ExpiresAt   *time.Time            `json:"expiresAt,omitempty"`
	LastUsedAt  *time.Time            `json:"lastUsedAt,omitempty"`
	RevokedAt   *time.Time            `json:"revokedAt,omitempty"`
}

type sessionResponse struct {
	ID             string             `json:"id"`
	UserID         string             `json:"userId"`
	AuthMethod     string             `json:"authMethod"`
	AuthLevel      identity.AuthLevel `json:"authLevel"`
	OIDCProviderID string             `json:"oidcProviderId,omitempty"`
	CreatedAt      time.Time          `json:"createdAt"`
	ExpiresAt      time.Time          `json:"expiresAt"`
	RevokedAt      *time.Time         `json:"revokedAt,omitempty"`
}

type memberRoleRequest struct {
	Role identity.Role `json:"role"`
}

type ownershipRequest struct {
	MemberID   identity.MemberID `json:"memberId"`
	Credential string            `json:"credential"`
}

type createInvitationRequest struct {
	Email               string                     `json:"email"`
	Role                identity.Role              `json:"role"`
	RoleIDs             []identity.WorkspaceRoleID `json:"roleIds"`
	ReplaceInvitationID string                     `json:"replaceInvitationId"`
	LifetimeSeconds     int64                      `json:"lifetimeSeconds"`
}

type invitationLinkResponse struct {
	Invitation      invitationResponse `json:"invitation"`
	InvitationURL   string             `json:"invitationUrl"`
	EmailDelivered  bool               `json:"emailDelivered"`
	DeliveryWarning string             `json:"deliveryWarning,omitempty"`
}

type createTokenRequest struct {
	Name      string                `json:"name"`
	Scopes    []identity.Permission `json:"scopes"`
	ExpiresAt *time.Time            `json:"expiresAt"`
}

type tokenScopesRequest struct {
	Scopes []identity.Permission `json:"scopes"`
}

func (h *handler) workspaceBearer(
	writer http.ResponseWriter,
	request *http.Request,
	workspaceID identity.WorkspaceID,
	permission identity.Permission,
) (identity.Principal, bool) {
	principal, ok := h.bearerPrincipal(writer, request, permission)
	if !ok {
		return identity.Principal{}, false
	}
	if workspaceID == 0 || principal.WorkspaceID != workspaceID {
		writeProblem(writer, request, http.StatusNotFound, "not-found", "The workspace was not found.")
		return identity.Principal{}, false
	}
	return principal, true
}

func (h *handler) listMembers(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	if !onlyQuery(request, "limit", "page") {
		h.invalidRequest(writer, request, "The collection parameters are invalid.")
		return
	}
	query := request.URL.Query()
	limit := 0
	if raw := query.Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > h.cfg.MaxPageSize {
			h.invalidRequest(writer, request, "The page limit is invalid.")
			return
		}
		limit = value
	}
	pageNumber, ok := parsePage(query)
	if !ok {
		h.invalidRequest(writer, request, "The page is invalid.")
		return
	}
	if query.Get("page") != "" && limit == 0 {
		limit = h.cfg.DefaultPageSize
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, identity.MembersRead)
	if !ok {
		return
	}
	members, err := h.identity.ListMembers(request.Context(), principal)
	if err != nil {
		h.identityProblem(writer, request, err)
		return
	}
	total := len(members)
	if limit > 0 {
		start := min((pageNumber-1)*limit, len(members))
		end := min(start+limit, len(members))
		members = members[start:end]
	}
	result := make([]memberResponse, len(members))
	for index, member := range members {
		result[index] = memberResponse{ID: member.ID, Email: member.Email, Role: member.Role, CreatedAt: member.CreatedAt}
	}
	writeJSON(writer, http.StatusOK, map[string]any{"members": result, "total": total, "page": pageNumber})
}

func (h *handler) changeMemberRole(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	memberID, _ := identity.ParseMemberID(request.PathValue("memberId")) // malformed IDs match no member
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, identity.MembersManage)
	if !ok {
		return
	}
	var input memberRoleRequest
	if err := decodeJSON(request, &input); err != nil ||
		(input.Role != identity.Admin && input.Role != identity.Member) {
		h.badJSON(writer, request, errors.New("invalid member role"))
		return
	}
	err := h.identity.ChangeMemberRole(request.Context(), principal, memberID, input.Role, h.auditContext(request))
	if errors.Is(err, identity.ErrMembershipNotification) {
		writeJSON(writer, http.StatusOK, map[string]string{"status": "updated", "notificationWarning": "The member status changed, but the notification could not be delivered."})
		return
	}
	if err != nil {
		h.identityProblem(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (h *handler) removeMember(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	memberID, _ := identity.ParseMemberID(request.PathValue("memberId")) // malformed IDs match no member
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, identity.MembersDelete)
	if !ok {
		return
	}
	err := h.identity.RemoveMember(request.Context(), principal, memberID, h.auditContext(request))
	if errors.Is(err, identity.ErrMembershipNotification) {
		writeJSON(writer, http.StatusOK, map[string]string{"status": "removed", "notificationWarning": "The member was removed, but the notification could not be delivered."})
		return
	}
	if err != nil {
		h.identityProblem(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (h *handler) transferOwnership(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	_, ok := h.workspaceBearer(writer, request, workspaceID, identity.OwnershipTransfer)
	if !ok {
		return
	}
	var input ownershipRequest
	if err := decodeJSON(request, &input); err != nil {
		h.badJSON(writer, request, errors.New("invalid owner"))
		return
	}
	session, err := request.Cookie("session")
	if err != nil || session.Value == "" {
		h.unauthorized(writer, request)
		return
	}
	authSession, err := h.identity.AuthenticateSession(request.Context(), session.Value)
	if err != nil {
		h.identityProblem(writer, request, err)
		return
	}
	var credential identity.OwnershipReauthentication
	if authSession.AuthMethod == "oidc" {
		credential.OIDCProof = input.Credential
	} else {
		credential.Password = input.Credential
	}
	bearer := strings.Fields(request.Header.Get("Authorization"))[1]
	err = h.identity.ProposeOwnershipTransferWithAPIToken(request.Context(), bearer, session.Value, workspaceID, input.MemberID, credential, h.auditContext(request))
	if errors.Is(err, identity.ErrOwnershipNotification) {
		writeJSON(writer, http.StatusAccepted, map[string]string{"status": "pending", "notificationWarning": "The transfer was proposed, but the notification could not be delivered."})
		return
	}
	if err != nil {
		h.identityProblem(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusAccepted, map[string]string{"status": "pending"})
}

func (h *handler) listInvitations(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "invitations:read")
	if !ok {
		return
	}
	invitations, err := h.identity.ListInvitations(request.Context(), principal)
	if err != nil {
		h.identityProblem(writer, request, err)
		return
	}
	result := make([]invitationResponse, len(invitations))
	for index, invitation := range invitations {
		result[index] = invitationDTO(invitation)
	}
	available := make([]map[string]any, 0)
	if principal.Permissions["invitations:create"] {
		roles, err := h.identity.ListInvitationRoles(request.Context(), principal)
		if err != nil {
			h.identityProblem(writer, request, err)
			return
		}
		for _, role := range roles {
			available = append(available, map[string]any{"id": role.ID, "name": role.Name})
		}
	}
	writeJSON(writer, http.StatusOK, map[string]any{"invitations": result, "availableRoles": available})
}

func (h *handler) createInvitation(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "invitations:create")
	if !ok {
		return
	}
	var input createInvitationRequest
	if err := decodeJSON(request, &input); err != nil {
		h.badJSON(writer, request, err)
		return
	}
	lifetime, ok := invitationLifetime(input.LifetimeSeconds)
	if !ok {
		h.invalidRequest(writer, request, "The invitation lifetime is invalid.")
		return
	}
	var invit identity.NewInvitation
	var err error
	if input.ReplaceInvitationID != "" {
		if !principal.Permissions["invitations:delete"] {
			h.identityProblem(writer, request, identity.ErrForbidden)
			return
		}
		id, parseErr := identity.ParseInvitationID(input.ReplaceInvitationID)
		if parseErr != nil {
			if !principal.Permissions["invitations:read"] {
				writer.Header().Set("Cache-Control", "no-store")
				writer.WriteHeader(http.StatusNoContent)
				return
			}
			h.invalidRequest(writer, request, "The invitation to replace is invalid.")
			return
		}
		invit, err = h.identity.ReplaceInvitation(request.Context(), principal, id, input.Email, input.Role, lifetime, h.auditContext(request), input.RoleIDs...)
	} else {
		invit, err = h.identity.CreateInvitation(request.Context(), principal, input.Email, input.Role, lifetime, h.auditContext(request), input.RoleIDs...)
	}
	if err != nil {
		if h.blindInvitationError(writer, request, principal, "invitations:create", err, false) {
			return
		}
		h.identityProblem(writer, request, err)
		return
	}
	if !principal.Permissions["invitations:read"] {
		h.deliverInvitation(request, invit.WorkspaceID.String(), invit.Email, invitationURL(h.publicURL, invit.Secret))
		writer.Header().Set("Cache-Control", "no-store")
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	h.writeInvitation(writer, request, http.StatusCreated, invit)
}

func (h *handler) resendInvitation(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	invitationID, _ := identity.ParseInvitationID(request.PathValue("invitationId")) // malformed IDs match no invitation
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "invitations:resend")
	if !ok {
		return
	}
	secret, err := h.identity.ResendInvitation(request.Context(), principal, invitationID, 0, h.auditContext(request))
	if err != nil {
		if h.blindInvitationError(writer, request, principal, "invitations:resend", err, true) {
			return
		}
		h.identityProblem(writer, request, err)
		return
	}
	invitation, err := h.identity.InvitationForSecret(request.Context(), secret)
	if err != nil {
		h.identityProblem(writer, request, err)
		return
	}
	if !principal.Permissions["invitations:read"] {
		h.deliverInvitation(request, invitation.WorkspaceID.String(), invitation.Email, invitationURL(h.publicURL, secret))
		writer.Header().Set("Cache-Control", "no-store")
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	h.writeInvitationLink(writer, request, http.StatusOK, invitation, secret)
}

func (h *handler) revokeInvitation(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	invitationID, _ := identity.ParseInvitationID(request.PathValue("invitationId")) // malformed IDs match no invitation
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "invitations:delete")
	if !ok {
		return
	}
	if err := h.identity.RevokeInvitation(request.Context(), principal, invitationID, h.auditContext(request)); err != nil {
		if h.blindInvitationError(writer, request, principal, "invitations:delete", err, true) {
			return
		}
		h.identityProblem(writer, request, err)
		return
	}
	if !principal.Permissions["invitations:read"] {
		writer.Header().Set("Cache-Control", "no-store")
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (h *handler) blindInvitationError(writer http.ResponseWriter, request *http.Request, principal identity.Principal, permission identity.Permission, err error, hideForbidden bool) bool {
	if principal.Permissions["invitations:read"] {
		return false
	}
	if errors.Is(err, identity.ErrForbidden) && hideForbidden {
		if _, authErr := h.identity.AuthorizePrincipal(request.Context(), principal, principal.WorkspaceID, permission); authErr != nil {
			if errors.Is(authErr, identity.ErrForbidden) {
				h.identityProblem(writer, request, authErr)
			} else {
				h.internal(writer, request)
			}
			return true
		}
	} else if !errors.Is(err, identity.ErrActiveInvitation) && !errors.Is(err, identity.ErrInvalidInvitation) && !errors.Is(err, identity.ErrNotFound) && !errors.Is(err, identity.ErrInvalidRole) {
		return false
	}
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(http.StatusNoContent)
	return true
}

func (h *handler) writeInvitation(writer http.ResponseWriter, request *http.Request, status int, invitation identity.NewInvitation) {
	h.writeInvitationLink(writer, request, status, invitation.Invitation, invitation.Secret)
}

func (h *handler) writeInvitationLink(writer http.ResponseWriter, request *http.Request, status int, invitation identity.Invitation, secret string) {
	writer.Header().Set("Cache-Control", "no-store")
	link := invitationURL(h.publicURL, secret)
	delivered, warning := h.deliverInvitation(request, invitation.WorkspaceID.String(), invitation.Email, link)
	writeJSON(writer, status, invitationLinkResponse{
		Invitation: invitationDTO(invitation), InvitationURL: link,
		EmailDelivered: delivered, DeliveryWarning: warning,
	})
}

func (h *handler) deliverInvitation(request *http.Request, workspaceID, recipient, link string) (bool, string) {
	err := appmail.SendFor(request.Context(), h.mailer, workspaceID, recipient, "You are invited to Dynamis Code", "Open this invitation link: "+link)
	if errors.Is(err, appmail.ErrNotConfigured) {
		return false, ""
	}
	if err != nil {
		return false, "Invitation email could not be delivered. Share the invitation link manually."
	}
	return true, ""
}

func (h *handler) listTokens(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "")
	if !ok {
		return
	}
	tokens, err := h.identity.ListAPITokens(request.Context(), principal)
	if err != nil {
		h.identityProblem(writer, request, err)
		return
	}
	result := make([]tokenResponse, len(tokens))
	for index, token := range tokens {
		result[index] = tokenDTO(token)
	}
	writeJSON(writer, http.StatusOK, map[string]any{"tokens": result})
}

func (h *handler) createToken(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "")
	if !ok {
		return
	}
	var input createTokenRequest
	if err := decodeJSON(request, &input); err != nil {
		h.badJSON(writer, request, err)
		return
	}
	token, err := h.identity.CreateAPIToken(request.Context(), principal, input.Name, input.Scopes, input.ExpiresAt, h.auditContext(request))
	if err != nil {
		h.identityProblem(writer, request, err)
		return
	}
	writer.Header().Set("Cache-Control", "no-store")
	writeJSON(writer, http.StatusCreated, map[string]any{"token": tokenDTO(token.APIToken), "secret": token.Secret})
}

func (h *handler) updateToken(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	tokenID, _ := identity.ParseAPITokenID(request.PathValue("tokenId")) // malformed IDs match no token
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "")
	if !ok {
		return
	}
	var input tokenScopesRequest
	if err := decodeJSON(request, &input); err != nil {
		h.badJSON(writer, request, err)
		return
	}
	if err := h.identity.UpdateAPITokenScopes(request.Context(), principal, tokenID, input.Scopes, h.auditContext(request)); err != nil {
		h.identityProblem(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (h *handler) revokeToken(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	tokenID, _ := identity.ParseAPITokenID(request.PathValue("tokenId")) // malformed IDs match no token
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, "")
	if !ok {
		return
	}
	if err := h.identity.RevokeAPIToken(request.Context(), principal, tokenID, h.auditContext(request)); err != nil {
		h.identityProblem(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (h *handler) listSessions(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.bearerPrincipal(writer, request, identity.WorkspaceRead)
	if !ok {
		return
	}
	sessions, err := h.identity.ListSessions(request.Context(), principal.UserID)
	if err != nil {
		h.internal(writer, request)
		return
	}
	result := make([]sessionResponse, len(sessions))
	for index, session := range sessions {
		result[index] = sessionDTO(session)
	}
	writeJSON(writer, http.StatusOK, map[string]any{"sessions": result})
}

func (h *handler) revokeSession(writer http.ResponseWriter, request *http.Request) {
	sessionID := request.PathValue("sessionId")
	if !validID(sessionID) || len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The request parameters are invalid.")
		return
	}
	principal, ok := h.bearerPrincipal(writer, request, identity.WorkspaceRead)
	if !ok {
		return
	}
	if _, err := h.identity.RevokeSession(request.Context(), principal.UserID, sessionID, h.auditContext(request)); err != nil {
		h.identityProblem(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (h *handler) identityProblem(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(writer, request, http.StatusForbidden, "forbidden", "Access is denied.")
	case errors.Is(err, identity.ErrNotFound):
		notFoundProblem(writer, request)
	case errors.Is(err, identity.ErrActiveInvitation):
		writeProblem(writer, request, http.StatusConflict, "active-invitation", "An active invitation already exists.")
	case errors.Is(err, identity.ErrLastOwner):
		writeProblem(writer, request, http.StatusConflict, "last-owner", "The final owner cannot be changed.")
	case errors.Is(err, identity.ErrManagedWorkspaceCapacity):
		writeProblem(writer, request, http.StatusConflict, "capacity-reached", "Membership capacity is exhausted. Contact the managing workspace.")
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		writeProblem(writer, request, http.StatusServiceUnavailable, "capacity-unavailable", "Capacity cannot be verified. Contact an instance administrator.")
	case errors.Is(err, identity.ErrManagedWorkspaceAdmissionRetry):
		writeProblem(writer, request, http.StatusServiceUnavailable, "admission-retry", "Membership admission conflicted with another change. Try again.")
	case errors.Is(err, identity.ErrInvalidInvitation):
		writeProblem(writer, request, http.StatusConflict, "invalid-invitation", "The invitation is invalid or expired.")
	case errors.Is(err, identity.ErrInvalidToken):
		writeProblem(writer, request, http.StatusConflict, "invalid-token", "The token is invalid or expired.")
	case errors.Is(err, identity.ErrInvalidSession):
		writeProblem(writer, request, http.StatusConflict, "invalid-session", "The session is invalid or expired.")
	case errors.Is(err, identity.ErrMFARequired):
		writeProblem(writer, request, http.StatusUnauthorized, "mfa-required", "Multi-factor authentication is required.")
	default:
		writeProblem(writer, request, http.StatusBadRequest, "invalid-request", "The identity request is invalid.")
	}
}

func invitationDTO(value identity.Invitation) invitationResponse {
	return invitationResponse{
		ID: value.ID, Workspace: value.WorkspaceID, Email: value.Email, Role: value.Role, RoleIDs: value.RoleIDs,
		CreatedAt: value.CreatedAt, ExpiresAt: value.ExpiresAt,
		AcceptedAt: value.AcceptedAt, ExpiredAt: value.ExpiredAt, RevokedAt: value.RevokedAt,
	}
}

func tokenDTO(value identity.APIToken) tokenResponse {
	return tokenResponse{
		ID: value.ID, UserID: value.UserID.String(), WorkspaceID: value.WorkspaceID,
		Name: value.Name, Scopes: value.Scopes, CreatedAt: value.CreatedAt,
		ExpiresAt: value.ExpiresAt, LastUsedAt: value.LastUsedAt, RevokedAt: value.RevokedAt,
	}
}

func sessionDTO(value identity.Session) sessionResponse {
	return sessionResponse{
		ID: value.ID, UserID: value.UserID.String(), AuthMethod: value.AuthMethod,
		AuthLevel:      value.AuthLevel,
		OIDCProviderID: value.OIDCProviderID, CreatedAt: value.CreatedAt,
		ExpiresAt: value.ExpiresAt, RevokedAt: value.RevokedAt,
	}
}

func invitationLifetime(seconds int64) (time.Duration, bool) {
	if seconds == 0 {
		return 0, true
	}
	if seconds < 60 || seconds > int64((30*24*time.Hour)/time.Second) {
		return 0, false
	}
	return time.Duration(seconds) * time.Second, true
}

func invitationURL(publicURL, secret string) string {
	path := "/invitations/" + url.PathEscape(secret)
	if strings.TrimSpace(publicURL) == "" {
		return path
	}
	return strings.TrimRight(publicURL, "/") + path
}
