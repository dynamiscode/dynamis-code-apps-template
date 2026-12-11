package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const permissionMemberTokensManageOthers identity.Permission = "member_tokens:manage_others"

type memberTokenJSON struct {
	ID        int64    `json:"id"`
	ShortID   string   `json:"shortId"`
	Name      string   `json:"name"`
	Scopes    []string `json:"scopes"`
	CreatedAt string   `json:"createdAt"`
	ExpiresAt string   `json:"expiresAt"`
	RevokedAt string   `json:"revokedAt"`
}

func memberTokenOf(token identity.APIToken) memberTokenJSON {
	scopes := make([]string, 0, len(token.Scopes))
	for _, scope := range token.Scopes {
		scopes = append(scopes, string(scope))
	}
	result := memberTokenJSON{
		ID:        int64(token.ID),
		ShortID:   token.ID.String(),
		Name:      token.Name,
		Scopes:    scopes,
		CreatedAt: token.CreatedAt.Format(time.RFC3339),
	}
	if token.ExpiresAt != nil {
		result.ExpiresAt = token.ExpiresAt.Format(time.RFC3339)
	}
	if token.RevokedAt != nil {
		result.RevokedAt = token.RevokedAt.Format(time.RFC3339)
	}
	return result
}

type memberTokenMemberJSON struct {
	ID      int64  `json:"id"`
	ShortID string `json:"shortId"`
	Email   string `json:"email"`
	Role    string `json:"role"`
}

type workspaceMemberTokensContextJSON struct {
	WorkspaceID      int64                   `json:"workspaceId"`
	CurrentUserID    int64                   `json:"currentUserId"`
	Blind            bool                    `json:"blind"`
	Members          []memberTokenMemberJSON `json:"members"`
	SelectedMemberID int64                   `json:"selectedMemberId"`
	Tokens           []memberTokenJSON       `json:"tokens"`
}

type memberTokenActionResultJSON struct {
	OK        bool             `json:"ok"`
	Processed bool             `json:"processed"`
	Secret    string           `json:"secret"`
	Token     *memberTokenJSON `json:"token"`
}

// memberTokenActor rechecks the legacy gates for every operation: a valid
// session, member_tokens:manage_others, and (for mutations) CSRF. Member
// read access only decides whether the manager is blind (write-only).
func (h *Handler) memberTokenActor(w http.ResponseWriter, r *http.Request, mutation bool) (identity.Session, identity.Principal, bool, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Session{}, identity.Principal{}, false, false
	}
	workspaceID, ok := membersWorkspaceID(w, r)
	if !ok {
		return identity.Session{}, identity.Principal{}, false, false
	}
	if mutation && !h.accountCSRF(w, r, session) {
		return identity.Session{}, identity.Principal{}, false, false
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permissionMemberTokensManageOthers)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "member-tokens-denied", "The requested workspace is not available.", requestID(r))
		return identity.Session{}, identity.Principal{}, false, false
	}
	_, readErr := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.MembersRead)
	return session, principal, readErr == nil, true
}

func parseMemberTokenScopes(raw string) []identity.Permission {
	scopes := []identity.Permission{}
	for _, scope := range strings.Fields(raw) {
		scopes = append(scopes, identity.Permission(scope))
	}
	return scopes
}

func (h *Handler) workspaceMemberTokens(w http.ResponseWriter, r *http.Request) {
	session, principal, canRead, ok := h.memberTokenActor(w, r, false)
	if !ok {
		return
	}
	var memberID int64
	for key, values := range r.URL.Query() {
		if key != "member_id" || len(values) != 1 {
			writeProblem(w, http.StatusBadRequest, "invalid-member-tokens-query", "The member token selection is invalid.", requestID(r))
			return
		}
		parsed, err := strconv.ParseInt(values[0], 10, 64)
		if err != nil || parsed <= 0 {
			writeProblem(w, http.StatusBadRequest, "invalid-member-tokens-query", "The member token selection is invalid.", requestID(r))
			return
		}
		memberID = parsed
	}
	result := workspaceMemberTokensContextJSON{
		WorkspaceID:   int64(principal.WorkspaceID),
		CurrentUserID: int64(session.UserID),
		Blind:         !canRead,
		Members:       []memberTokenMemberJSON{},
		Tokens:        []memberTokenJSON{},
	}
	if !canRead {
		writeJSON(w, http.StatusOK, result)
		return
	}
	members, err := h.identity.ListMembers(r.Context(), principal)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "member-tokens-failed", "Member tokens could not be loaded.", requestID(r))
		return
	}
	for _, member := range members {
		if member.UserID != principal.UserID && member.Role != identity.Owner && (member.Role != identity.Admin || principal.Role == identity.Owner) {
			result.Members = append(result.Members, memberTokenMemberJSON{ID: int64(member.ID), ShortID: member.ID.String(), Email: member.Email, Role: string(member.Role)})
		}
	}
	if memberID > 0 {
		tokens, err := h.identity.ListMemberAPITokens(r.Context(), principal, identity.MemberID(memberID))
		if err != nil {
			switch {
			case errors.Is(err, identity.ErrNotFound), errors.Is(err, identity.ErrForbidden):
				writeProblem(w, http.StatusNotFound, "member-token-not-found", "The requested member was not found.", requestID(r))
			default:
				writeProblem(w, http.StatusInternalServerError, "member-tokens-failed", "Member tokens could not be loaded.", requestID(r))
			}
			return
		}
		result.SelectedMemberID = memberID
		for _, token := range tokens {
			result.Tokens = append(result.Tokens, memberTokenOf(token))
		}
	}
	writeJSON(w, http.StatusOK, result)
}

func decodeMemberTokenBody(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	if err := decoder.Decode(target); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "member-token-invalid", "The member token request is invalid.", requestID(r))
		return false
	}
	return true
}

func writeMemberTokenServiceError(w http.ResponseWriter, r *http.Request, err error, failedCode, failedDetail string) {
	switch {
	case errors.Is(err, identity.ErrNotFound), errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusUnprocessableEntity, failedCode, failedDetail, requestID(r))
	default:
		writeProblem(w, http.StatusUnprocessableEntity, "member-token-invalid", "The member token request is invalid.", requestID(r))
	}
}

type memberTokenCreateRequestJSON struct {
	MemberID  int64  `json:"memberId"`
	Name      string `json:"name"`
	Scopes    string `json:"scopes"`
	ExpiresAt string `json:"expiresAt"`
}

func (h *Handler) createWorkspaceMemberToken(w http.ResponseWriter, r *http.Request) {
	_, principal, _, ok := h.memberTokenActor(w, r, true)
	if !ok {
		return
	}
	var body memberTokenCreateRequestJSON
	if !decodeMemberTokenBody(w, r, &body) {
		return
	}
	if body.MemberID <= 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "member-token-invalid", "The member token request is invalid.", requestID(r))
		return
	}
	var expiresAt *time.Time
	if raw := strings.TrimSpace(body.ExpiresAt); raw != "" {
		value, err := time.Parse("2006-01-02", raw)
		if err != nil {
			writeProblem(w, http.StatusUnprocessableEntity, "member-token-invalid", "The member token expiry is invalid.", requestID(r))
			return
		}
		expiresAt = &value
	}
	created, err := h.identity.CreateMemberAPIToken(r.Context(), principal, identity.MemberID(body.MemberID), body.Name, parseMemberTokenScopes(body.Scopes), expiresAt, identity.AuditContext{RequestID: requestID(r)})
	if err != nil {
		writeMemberTokenServiceError(w, r, err, "member-token-create-failed", "Could not create the token. Check the member, name and future expiry. Each scope must be held by both you and the member, and listed only once.")
		return
	}
	result := memberTokenActionResultJSON{OK: true, Processed: created.Secret == ""}
	if created.Secret != "" {
		token := memberTokenOf(created.APIToken)
		result.Secret = created.Secret
		result.Token = &token
	}
	writeJSON(w, http.StatusOK, result)
}

type memberTokenUpdateRequestJSON struct {
	MemberID int64  `json:"memberId"`
	TokenID  int64  `json:"tokenId"`
	Scopes   string `json:"scopes"`
}

func (h *Handler) updateWorkspaceMemberToken(w http.ResponseWriter, r *http.Request) {
	_, principal, _, ok := h.memberTokenActor(w, r, true)
	if !ok {
		return
	}
	var body memberTokenUpdateRequestJSON
	if !decodeMemberTokenBody(w, r, &body) {
		return
	}
	if body.MemberID <= 0 || body.TokenID <= 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "member-token-invalid", "The member token request is invalid.", requestID(r))
		return
	}
	err := h.identity.UpdateMemberAPITokenScopes(r.Context(), principal, identity.MemberID(body.MemberID), identity.APITokenID(body.TokenID), parseMemberTokenScopes(body.Scopes), identity.AuditContext{RequestID: requestID(r)})
	if err != nil {
		writeMemberTokenServiceError(w, r, err, "member-token-update-failed", "Could not update the token. Check the member and active token ID. Each scope must be held by both you and the member, and listed only once.")
		return
	}
	writeJSON(w, http.StatusOK, memberTokenActionResultJSON{OK: true})
}

type memberTokenRevokeRequestJSON struct {
	MemberID int64 `json:"memberId"`
	TokenID  int64 `json:"tokenId"`
}

func (h *Handler) revokeWorkspaceMemberToken(w http.ResponseWriter, r *http.Request) {
	_, principal, _, ok := h.memberTokenActor(w, r, true)
	if !ok {
		return
	}
	var body memberTokenRevokeRequestJSON
	if !decodeMemberTokenBody(w, r, &body) {
		return
	}
	if body.MemberID <= 0 || body.TokenID <= 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "member-token-invalid", "The member token request is invalid.", requestID(r))
		return
	}
	err := h.identity.RevokeMemberAPIToken(r.Context(), principal, identity.MemberID(body.MemberID), identity.APITokenID(body.TokenID), identity.AuditContext{RequestID: requestID(r)})
	if err != nil {
		writeMemberTokenServiceError(w, r, err, "member-token-revoke-failed", "Could not revoke the token. Check the member and active token ID, then try again.")
		return
	}
	writeJSON(w, http.StatusOK, memberTokenActionResultJSON{OK: true})
}
