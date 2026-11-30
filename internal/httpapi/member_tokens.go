package httpapi

import (
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func (h *handler) memberTokenActor(w http.ResponseWriter, r *http.Request) (identity.Principal, bool) {
	if len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The request parameters are invalid.")
		return identity.Principal{}, false
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	return h.workspaceBearer(w, r, workspaceID, "member_tokens:manage_others")
}

func (h *handler) listMemberTokens(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.memberTokenActor(w, r)
	if !ok {
		return
	}
	memberID, _ := identity.ParseMemberID(r.PathValue("memberId"))
	tokens, err := h.identity.ListMemberAPITokens(r.Context(), actor, memberID)
	if err != nil {
		h.identityProblem(w, r, err)
		return
	}
	result := make([]tokenResponse, len(tokens))
	for i, token := range tokens {
		result[i] = tokenDTO(token)
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": result})
}

func (h *handler) createMemberToken(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.memberTokenActor(w, r)
	if !ok {
		return
	}
	var input createTokenRequest
	if err := decodeJSON(r, &input); err != nil {
		h.badJSON(w, r, err)
		return
	}
	memberID, _ := identity.ParseMemberID(r.PathValue("memberId"))
	token, err := h.identity.CreateMemberAPIToken(r.Context(), actor, memberID, input.Name, input.Scopes, input.ExpiresAt, h.auditContext(r))
	if err != nil {
		h.identityProblem(w, r, err)
		return
	}
	if token.Secret == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"token": tokenDTO(token.APIToken), "secret": token.Secret})
}

func (h *handler) updateMemberToken(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.memberTokenActor(w, r)
	if !ok {
		return
	}
	var input tokenScopesRequest
	if err := decodeJSON(r, &input); err != nil {
		h.badJSON(w, r, err)
		return
	}
	memberID, _ := identity.ParseMemberID(r.PathValue("memberId"))
	tokenID, _ := identity.ParseAPITokenID(r.PathValue("tokenId"))
	if err := h.identity.UpdateMemberAPITokenScopes(r.Context(), actor, memberID, tokenID, input.Scopes, h.auditContext(r)); err != nil {
		h.identityProblem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) revokeMemberToken(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.memberTokenActor(w, r)
	if !ok {
		return
	}
	memberID, _ := identity.ParseMemberID(r.PathValue("memberId"))
	tokenID, _ := identity.ParseAPITokenID(r.PathValue("tokenId"))
	if err := h.identity.RevokeMemberAPIToken(r.Context(), actor, memberID, tokenID, h.auditContext(r)); err != nil {
		h.identityProblem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
