package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type workspaceCreatorAccountJSON struct {
	UserID int64  `json:"userId"`
	Email  string `json:"email"`
	Limit  *int64 `json:"limit"`
	Count  int64  `json:"count"`
}

type workspaceAllowanceResultJSON struct {
	Status     string                      `json:"status"`
	Account    workspaceCreatorAccountJSON `json:"account"`
	Incomplete bool                        `json:"incomplete"`
}

func (h *Handler) allowanceAdmin(w http.ResponseWriter, r *http.Request) (identity.Session, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Session{}, false
	}
	if !h.identity.IsInstanceAdmin(r.Context(), session.UserID) {
		writeProblem(w, http.StatusForbidden, "forbidden", "Instance administrator access is required.", requestID(r))
		return identity.Session{}, false
	}
	if err := h.identity.RequireInstanceAdminMFA(r.Context(), session.UserID, session.AuthLevel); err != nil {
		if errors.Is(err, identity.ErrMFARequired) {
			writeProblem(w, http.StatusForbidden, "mfa-required", "Multi-factor authentication is required.", requestID(r))
		} else {
			writeProblem(w, http.StatusInternalServerError, "allowance-failed", "Unable to load workspace allowances.", requestID(r))
		}
		return identity.Session{}, false
	}
	return session, true
}

func allowanceAccountJSON(account identity.WorkspaceCreatorAccount) workspaceCreatorAccountJSON {
	var limit *int64
	if account.Limit != nil {
		v := *account.Limit
		limit = &v
	}
	return workspaceCreatorAccountJSON{UserID: int64(account.UserID), Email: account.Email, Limit: limit, Count: account.Count}
}

func (h *Handler) writeAllowanceProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "forbidden", "Instance administrator access is required.", requestID(r))
	case errors.Is(err, identity.ErrMFARequired):
		writeProblem(w, http.StatusForbidden, "mfa-required", "Multi-factor authentication is required.", requestID(r))
	case errors.Is(err, identity.ErrInvalidProfile):
		writeProblem(w, http.StatusUnprocessableEntity, "allowance-invalid", "Enter a non-negative whole number or leave the allowance blank for unlimited.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "allowance-failed", "Unable to update workspace allowances.", requestID(r))
	}
}

func (h *Handler) allowanceAccounts(w http.ResponseWriter, r *http.Request, actor identity.UserID) ([]identity.WorkspaceCreatorAccount, bool, bool) {
	accounts, err := h.identity.ListWorkspaceCreatorAccounts(r.Context(), actor)
	if err != nil {
		h.writeAllowanceProblem(w, r, err)
		return nil, false, false
	}
	incomplete, err := h.identity.WorkspaceCreatorAttributionIncomplete(r.Context(), actor)
	if err != nil {
		h.writeAllowanceProblem(w, r, err)
		return nil, false, false
	}
	return accounts, incomplete, true
}

func (h *Handler) workspaceAllowances(w http.ResponseWriter, r *http.Request) {
	session, ok := h.allowanceAdmin(w, r)
	if !ok {
		return
	}
	accounts, incomplete, ok := h.allowanceAccounts(w, r, session.UserID)
	if !ok {
		return
	}
	listed := make([]workspaceCreatorAccountJSON, 0, len(accounts))
	for _, a := range accounts {
		listed = append(listed, allowanceAccountJSON(a))
	}
	writeJSON(w, http.StatusOK, struct {
		Accounts   []workspaceCreatorAccountJSON `json:"accounts"`
		Incomplete bool                          `json:"incomplete"`
	}{listed, incomplete})
}

func (h *Handler) setWorkspaceAllowance(w http.ResponseWriter, r *http.Request) {
	session, ok := h.allowanceAdmin(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	var input struct {
		Limit            *int64 `json:"limit"`
		Confirm          bool   `json:"confirm"`
		ReviewCount      *int64 `json:"reviewCount"`
		ReviewIncomplete *bool  `json:"reviewIncomplete"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	if input.Limit != nil && *input.Limit < 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "allowance-invalid", "Enter a non-negative whole number or leave the allowance blank for unlimited.", requestID(r))
		return
	}
	targetID, err := strconv.ParseInt(r.PathValue("userId"), 10, 64)
	if err != nil || targetID <= 0 {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	accounts, incomplete, ok := h.allowanceAccounts(w, r, session.UserID)
	if !ok {
		return
	}
	var account *identity.WorkspaceCreatorAccount
	for i := range accounts {
		if int64(accounts[i].UserID) == targetID {
			account = &accounts[i]
			break
		}
	}
	if account == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	actor := identity.Principal{UserID: session.UserID, AuthMethod: session.AuthMethod, AuthLevel: session.AuthLevel}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	target := identity.UserID(targetID)
	review := func(cur identity.WorkspaceCreatorAccount, inc bool) {
		writeJSON(w, http.StatusOK, workspaceAllowanceResultJSON{Status: "review-required", Account: allowanceAccountJSON(cur), Incomplete: inc})
	}
	if input.Limit != nil {
		if input.Confirm {
			if input.ReviewCount == nil || input.ReviewIncomplete == nil {
				review(*account, incomplete)
				return
			}
			expected := identity.WorkspaceCreatorReview{Count: *input.ReviewCount, Incomplete: *input.ReviewIncomplete}
			err := h.identity.SetWorkspaceCreatorAllowance(r.Context(), actor, target, input.Limit, audit, expected)
			var stale *identity.StaleWorkspaceCreatorReviewError
			if errors.As(err, &stale) {
				cur := *account
				cur.Count = stale.Current.Count
				review(cur, stale.Current.Incomplete)
				return
			}
			if err != nil {
				h.writeAllowanceProblem(w, r, err)
				return
			}
		} else if *input.Limit < account.Count || incomplete {
			review(*account, incomplete)
			return
		} else if err := h.identity.SetWorkspaceCreatorAllowance(r.Context(), actor, target, input.Limit, audit); err != nil {
			h.writeAllowanceProblem(w, r, err)
			return
		}
	} else if err := h.identity.SetWorkspaceCreatorAllowance(r.Context(), actor, target, nil, audit); err != nil {
		h.writeAllowanceProblem(w, r, err)
		return
	}
	accounts, incomplete, ok = h.allowanceAccounts(w, r, session.UserID)
	if !ok {
		return
	}
	for _, updated := range accounts {
		if int64(updated.UserID) == targetID {
			writeJSON(w, http.StatusOK, workspaceAllowanceResultJSON{Status: "saved", Account: allowanceAccountJSON(updated), Incomplete: incomplete})
			return
		}
	}
	writeProblem(w, http.StatusInternalServerError, "allowance-failed", "Unable to update workspace allowances.", requestID(r))
}

func (h *Handler) attestWorkspaceCreator(w http.ResponseWriter, r *http.Request) {
	session, ok := h.allowanceAdmin(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	var input struct {
		WorkspaceID int64  `json:"workspaceId"`
		UserID      int64  `json:"userId"`
		Reference   string `json:"reference"`
		Attested    bool   `json:"attested"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	actor := identity.Principal{UserID: session.UserID, AuthMethod: session.AuthMethod, AuthLevel: session.AuthLevel}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	err := h.identity.AttestWorkspaceCreator(r.Context(), actor, identity.WorkspaceID(input.WorkspaceID), identity.UserID(input.UserID), input.Reference, input.Attested, audit)
	if err != nil {
		if errors.Is(err, identity.ErrInvalidCreatorEvidence) || errors.Is(err, identity.ErrNotFound) {
			writeProblem(w, http.StatusUnprocessableEntity, "creator-evidence-invalid", "Creator evidence was not recorded. Check the workspace ID, user, reference and attestation.", requestID(r))
			return
		}
		h.writeAllowanceProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Recorded bool `json:"recorded"`
	}{true})
}
