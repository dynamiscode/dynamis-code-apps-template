package uiapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type ownershipMemberJSON struct {
	MemberID int64  `json:"memberId"`
	Email    string `json:"email"`
	Role     string `json:"role"`
}

type ownershipPendingJSON struct {
	TargetMemberID int64     `json:"targetMemberId"`
	TargetEmail    string    `json:"targetEmail"`
	ExpiresAt      time.Time `json:"expiresAt"`
	ViewerRole     string    `json:"viewerRole"`
}

type ownershipContextJSON struct {
	WorkspaceID   int64                 `json:"workspaceId"`
	WorkspaceName string                `json:"workspaceName"`
	Role          string                `json:"role"`
	AuthMethod    string                `json:"authMethod"`
	ProofReady    bool                  `json:"proofReady"`
	Members       []ownershipMemberJSON `json:"members"`
	Pending       *ownershipPendingJSON `json:"pending"`
}

// ownershipSessionCookie resolves the session secret by cookie name. Unlike
// sessionSecret it tolerates the extra ownership_reauth proof cookie the BFF
// forwards alongside the session for ownership mutations.
func (h *Handler) ownershipSession(w http.ResponseWriter, r *http.Request) (identity.Session, string, bool) {
	secret, ok := cookieValue(r, "session")
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return identity.Session{}, "", false
	}
	session, err := h.identity.AuthenticateSession(r.Context(), secret)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return identity.Session{}, "", false
	}
	return session, secret, true
}

func ownershipWorkspaceID(w http.ResponseWriter, r *http.Request) (identity.WorkspaceID, bool) {
	parsed, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return 0, false
	}
	return identity.WorkspaceID(parsed), true
}

func ownershipProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrMFARequired):
		writeProblem(w, http.StatusForbidden, "mfa-required", "Multi-factor authentication is required before this action. Complete it and try again.", requestID(r))
	case errors.Is(err, identity.ErrInvalidCredentials):
		writeProblem(w, http.StatusUnprocessableEntity, "reauthentication-failed", "Reauthentication failed. Check your credentials and try again.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "ownership-forbidden", "This action is not available with your current permissions.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "ownership-target-not-found", "That workspace member is no longer available.", requestID(r))
	case errors.Is(err, identity.ErrInvalidOwnershipTransfer):
		writeProblem(w, http.StatusConflict, "ownership-transfer-invalid", "This request could not be completed. Check the current owner before trying again.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "ownership-failed", "Unable to complete the ownership request.", requestID(r))
	}
}

// ownershipContext serves the ownership page read: the viewer's workspace
// role, fresh-authentication method, eligible members for an owner, and any
// pending transfer involving the viewer. Membership is the gate (every
// member may view: owners propose, targets accept, others may leave);
// non-members are denied like the deletion preview.
func (h *Handler) ownershipContext(w http.ResponseWriter, r *http.Request) {
	session, _, ok := h.ownershipSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := ownershipWorkspaceID(w, r)
	if !ok {
		return
	}
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "ownership-failed", "Unable to load ownership.", requestID(r))
		return
	}
	var workspace identity.WorkspaceSummary
	for _, candidate := range workspaces {
		if candidate.ID == workspaceID {
			workspace = candidate
			break
		}
	}
	if workspace.ID == 0 {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	_, proofReady := cookieValue(r, "ownership_reauth")
	result := ownershipContextJSON{
		WorkspaceID: int64(workspaceID), WorkspaceName: workspace.Name, Role: string(workspace.Role),
		AuthMethod: session.AuthMethod, ProofReady: proofReady, Members: []ownershipMemberJSON{},
	}
	members := h.ownershipMembers(r, session, workspaceID)
	targetEmail := ""
	for _, member := range members {
		if workspace.Role == identity.Owner && member.UserID != session.UserID {
			result.Members = append(result.Members, ownershipMemberJSON{MemberID: int64(member.ID), Email: member.Email, Role: string(member.Role)})
		}
	}
	pending, pendingErr := h.identity.PendingOwnershipTransfer(r.Context(), session.UserID, workspaceID)
	switch {
	case pendingErr == nil:
		viewerRole := ""
		if pending.TargetUserID == session.UserID {
			viewerRole = "target"
		} else if pending.OwnerUserID == session.UserID {
			viewerRole = "owner"
		}
		for _, member := range members {
			if member.ID == pending.TargetMemberID {
				targetEmail = member.Email
				break
			}
		}
		result.Pending = &ownershipPendingJSON{
			TargetMemberID: int64(pending.TargetMemberID), TargetEmail: targetEmail,
			ExpiresAt: pending.ExpiresAt, ViewerRole: viewerRole,
		}
	case errors.Is(pendingErr, identity.ErrNotFound):
	default:
		writeProblem(w, http.StatusInternalServerError, "ownership-failed", "Unable to load ownership.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// ownershipMembers lists members when the viewer holds members:read. A
// viewer without it simply gets no list; the pending target email then stays
// empty and the page shows the unavailable state, matching legacy behavior.
func (h *Handler) ownershipMembers(r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) []identity.MemberSummary {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.MembersRead)
	if err != nil {
		return nil
	}
	members, err := h.identity.ListMembers(r.Context(), principal)
	if err != nil {
		return nil
	}
	return members
}

type ownershipMutationInput struct {
	Confirm  bool   `json:"confirm"`
	MemberID int64  `json:"memberId"`
	Password string `json:"password"`
}

// ownershipMutation runs one confirmed ownership command through the existing
// identity service. Session and CSRF are checked before the body; the
// service rechecks owner authority, target eligibility, and fresh
// authentication (password, or the single-use OIDC proof cookie) inside its
// own transaction. Notification failures after a committed transition are
// reported as success with notificationFailed, as in the legacy page.
func (h *Handler) ownershipMutation(w http.ResponseWriter, r *http.Request, command string) {
	session, secret, ok := h.ownershipSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := ownershipWorkspaceID(w, r)
	if !ok {
		return
	}
	var input ownershipMutationInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	if !input.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "confirmation-required", "Confirm that you understand the consequences to continue.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	var err error
	switch command {
	case "propose":
		if input.MemberID <= 0 {
			writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
			return
		}
		err = h.identity.ProposeOwnershipTransfer(r.Context(), secret, workspaceID, identity.MemberID(input.MemberID), h.ownershipCredential(r, session, input), audit)
	case "accept":
		err = h.identity.AcceptOwnershipTransfer(r.Context(), secret, workspaceID, h.ownershipCredential(r, session, input), audit)
	case "cancel":
		err = h.identity.CancelOwnershipTransfer(r.Context(), secret, workspaceID, audit)
	case "leave":
		err = h.identity.LeaveWorkspace(r.Context(), secret, workspaceID, audit)
	}
	if err == nil {
		writeJSON(w, http.StatusOK, map[string]any{"workspaceId": int64(workspaceID), "notificationFailed": false})
		return
	}
	if errors.Is(err, identity.ErrOwnershipNotification) || errors.Is(err, identity.ErrMembershipNotification) {
		writeJSON(w, http.StatusOK, map[string]any{"workspaceId": int64(workspaceID), "notificationFailed": true})
		return
	}
	ownershipProblem(w, r, err)
}

func (h *Handler) ownershipCredential(r *http.Request, session identity.Session, input ownershipMutationInput) identity.OwnershipReauthentication {
	if session.AuthMethod == "oidc" {
		proof, _ := cookieValue(r, "ownership_reauth")
		return identity.OwnershipReauthentication{OIDCProof: proof}
	}
	return identity.OwnershipReauthentication{Password: input.Password}
}

func (h *Handler) proposeOwnership(w http.ResponseWriter, r *http.Request) {
	h.ownershipMutation(w, r, "propose")
}

func (h *Handler) acceptOwnership(w http.ResponseWriter, r *http.Request) {
	h.ownershipMutation(w, r, "accept")
}

func (h *Handler) cancelOwnership(w http.ResponseWriter, r *http.Request) {
	h.ownershipMutation(w, r, "cancel")
}

func (h *Handler) leaveWorkspace(w http.ResponseWriter, r *http.Request) {
	h.ownershipMutation(w, r, "leave")
}

type ownershipOIDCBeginInput struct {
	Operation string `json:"operation"`
	MemberID  int64  `json:"memberId"`
}

type ownershipOIDCBeginResult struct {
	AuthorizeURL   string    `json:"authorizeUrl"`
	BrowserSession string    `json:"browserSession"`
	State          string    `json:"state"`
	PKCEVerifier   string    `json:"pkceVerifier"`
	Nonce          string    `json:"nonce"`
	ReturnTo       string    `json:"returnTo"`
	ExpiresAt      time.Time `json:"expiresAt"`
}

// ownershipOIDCBegin starts the existing session-bound OIDC reauthentication
// transaction for one propose/accept operation. The BFF sets the short-lived
// flow cookies and redirects; the proof itself is minted only by the
// ownership callback completion below.
func (h *Handler) ownershipOIDCBegin(w http.ResponseWriter, r *http.Request) {
	if h.oidc == nil {
		writeProblem(w, http.StatusNotFound, "oidc-provider-unavailable", "The identity provider is unavailable.", requestID(r))
		return
	}
	session, secret, ok := h.ownershipSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := ownershipWorkspaceID(w, r)
	if !ok {
		return
	}
	var input ownershipOIDCBeginInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil ||
		(input.Operation != "propose" && input.Operation != "accept") {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	transaction, authorizeURL, err := h.oidc.BeginOwnershipReauthentication(r.Context(), h.identity, secret, workspaceID, input.Operation, identity.MemberID(input.MemberID))
	if err != nil {
		ownershipProblem(w, r, err)
		return
	}
	returnTo := "/workspaces/" + strconv.FormatInt(int64(workspaceID), 10) + "/settings/ownership"
	if input.Operation == "propose" && input.MemberID > 0 {
		returnTo += "?memberId=" + strconv.FormatInt(input.MemberID, 10)
	}
	writeJSON(w, http.StatusOK, ownershipOIDCBeginResult{
		AuthorizeURL:   authorizeURL,
		BrowserSession: transaction.BrowserSession,
		State:          transaction.State,
		PKCEVerifier:   transaction.PKCEVerifier,
		Nonce:          transaction.Nonce,
		ReturnTo:       safeReturnTo(returnTo),
		ExpiresAt:      transaction.ExpiresAt,
	})
}

type ownershipOIDCCallbackResult struct {
	Proof     string    `json:"proof"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// ownershipOIDCCallback completes one ownership reauthentication transaction
// through the existing registry and returns the single-use, session-bound
// proof only to the BFF, which holds it in a short-lived cookie. The BFF
// forwards the provider code/state in the JSON body plus the flow cookies set
// at initiation; state is compared against its cookie before any exchange.
// Like the login callback, the provider redirect is a cross-site GET, so the
// state-cookie comparison is the CSRF defense and no CSRF header is required.
func (h *Handler) ownershipOIDCCallback(w http.ResponseWriter, r *http.Request) {
	fail := func() {
		writeProblem(w, http.StatusUnauthorized, "oidc-callback-failed", oidcCallbackFailedDetail, requestID(r))
	}
	if h.oidc == nil {
		fail()
		return
	}
	_, secret, ok := h.ownershipSession(w, r)
	if !ok {
		fail()
		return
	}
	var input struct {
		Code  string `json:"code"`
		State string `json:"state"`
		Error string `json:"error"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	flow, flowOK := cookieValue(r, "oidc_flow")
	stateCookie, stateOK := cookieValue(r, "oidc_state")
	verifier, verifierOK := cookieValue(r, "oidc_verifier")
	nonce, nonceOK := cookieValue(r, "oidc_nonce")
	if !flowOK || flow != "ownership" || input.Error != "" || input.Code == "" || input.State == "" ||
		!stateOK || !verifierOK || !nonceOK ||
		subtle.ConstantTimeCompare([]byte(stateCookie), []byte(input.State)) != 1 {
		fail()
		return
	}
	proof, err := h.oidc.CompleteOwnershipReauthentication(r.Context(), h.identity, secret, input.State, verifier, nonce, input.Code)
	if err != nil {
		fail()
		return
	}
	writeJSON(w, http.StatusOK, ownershipOIDCCallbackResult{Proof: proof, ExpiresAt: time.Now().UTC().Add(2 * time.Minute)})
}
