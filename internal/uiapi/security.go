package uiapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type securityContextJSON struct {
	Status   identity.MFAStatus `json:"status"`
	Passkeys []identity.Passkey `json:"passkeys"`
}

// securityContext serves the authenticated security-settings read: MFA
// status plus the user's active (non-revoked) passkeys, mirroring the
// legacy /security page facts.
func (h *Handler) securityContext(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	status, err := h.identity.MFAStatus(r.Context(), session.UserID)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "security-load-failed", "Security details could not be loaded.", requestID(r))
		return
	}
	passkeys, err := h.identity.ListPasskeys(r.Context(), session.UserID)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "security-load-failed", "Security details could not be loaded.", requestID(r))
		return
	}
	active := make([]identity.Passkey, 0, len(passkeys))
	for _, passkey := range passkeys {
		if passkey.RevokedAt == nil {
			active = append(active, passkey)
		}
	}
	writeJSON(w, http.StatusOK, securityContextJSON{Status: status, Passkeys: active})
}

func (h *Handler) securityAudit(r *http.Request) identity.AuditContext {
	return identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
}

type securityPasswordRequest struct {
	Password string `json:"password"`
}

func decodeSecurityBody(w http.ResponseWriter, r *http.Request, target any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(target); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return false
	}
	return true
}

// securityProblem maps identity MFA errors to stable problem codes. The
// status codes mirror the public MFA API; codes stay distinct so the BFF
// never treats a reauthentication failure as a lost session.
func securityProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrMFAUnavailable):
		writeProblem(w, http.StatusNotFound, "mfa-unavailable", "Multi-factor authentication is unavailable.", requestID(r))
	case errors.Is(err, identity.ErrInvalidMFACode):
		writeProblem(w, http.StatusUnauthorized, "mfa-code-invalid", "The authenticator code is invalid.", requestID(r))
	case errors.Is(err, identity.ErrInvalidMFAChallenge):
		writeProblem(w, http.StatusUnauthorized, "mfa-challenge-invalid", "The verification attempt ended. Start again.", requestID(r))
	case errors.Is(err, identity.ErrLastMFAFactor):
		writeProblem(w, http.StatusConflict, "mfa-last-factor", "Add another sign-in factor before removing this one.", requestID(r))
	case errors.Is(err, identity.ErrInvalidSession):
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
	case errors.Is(err, identity.ErrInvalidCredentials):
		writeProblem(w, http.StatusUnauthorized, "reauthentication-failed", "Reauthentication failed.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "security-failed", "The security request could not be completed.", requestID(r))
	}
}

func (h *Handler) securityMutationSession(w http.ResponseWriter, r *http.Request) (identity.Session, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Session{}, false
	}
	if !h.accountCSRF(w, r, session) {
		return identity.Session{}, false
	}
	return session, true
}

type totpCompleteRequest struct {
	Challenge string `json:"challenge"`
	Code      string `json:"code"`
}

type recoveryCodesResult struct {
	RecoveryCodes []string `json:"recoveryCodes"`
}

// securityTOTPStart begins enrollment. The secret and otpauth URL go only
// to the authenticated BFF response; the browser holds them transiently
// for this enrollment interaction and never persists them.
func (h *Handler) securityTOTPStart(w http.ResponseWriter, r *http.Request) {
	session, ok := h.securityMutationSession(w, r)
	if !ok {
		return
	}
	var input securityPasswordRequest
	if !decodeSecurityBody(w, r, &input) {
		return
	}
	enrollment, err := h.identity.BeginTOTPEnrollment(r.Context(), session.UserID, session.ID, input.Password, h.securityAudit(r))
	if err != nil {
		securityProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, enrollment)
}

func (h *Handler) securityTOTPComplete(w http.ResponseWriter, r *http.Request) {
	session, ok := h.securityMutationSession(w, r)
	if !ok {
		return
	}
	var input totpCompleteRequest
	if !decodeSecurityBody(w, r, &input) {
		return
	}
	codes, err := h.identity.CompleteTOTPEnrollment(r.Context(), session.ID, input.Challenge, input.Code, h.securityAudit(r))
	if err != nil {
		securityProblem(w, r, err)
		return
	}
	if codes == nil {
		codes = []string{}
	}
	writeJSON(w, http.StatusOK, recoveryCodesResult{RecoveryCodes: codes})
}

type securityRemoveRequest struct {
	Password string `json:"password"`
	Confirm  bool   `json:"confirm"`
}

// securityTOTPRemove removes the authenticator. Go revokes every session
// of the user on factor removal, so the BFF treats success as signed out.
func (h *Handler) securityTOTPRemove(w http.ResponseWriter, r *http.Request) {
	session, ok := h.securityMutationSession(w, r)
	if !ok {
		return
	}
	var input securityRemoveRequest
	if !decodeSecurityBody(w, r, &input) {
		return
	}
	if !input.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "confirmation-required", "Confirm the removal before continuing.", requestID(r))
		return
	}
	if err := h.identity.RemoveTOTP(r.Context(), session.UserID, session.ID, input.Password, h.securityAudit(r)); err != nil {
		securityProblem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) securityPasskeyStart(w http.ResponseWriter, r *http.Request) {
	session, ok := h.securityMutationSession(w, r)
	if !ok {
		return
	}
	var input securityPasswordRequest
	if !decodeSecurityBody(w, r, &input) {
		return
	}
	enrollment, err := h.identity.BeginPasskeyEnrollment(r.Context(), session.UserID, session.ID, input.Password, h.securityAudit(r))
	if err != nil {
		securityProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Challenge string          `json:"challenge"`
		Options   json.RawMessage `json:"options"`
		ExpiresAt any             `json:"expiresAt"`
	}{enrollment.Challenge, enrollment.Options, enrollment.ExpiresAt})
}

type passkeyCompleteRequest struct {
	Challenge   string          `json:"challenge"`
	Name        string          `json:"name"`
	Attestation json.RawMessage `json:"attestation"`
}

// securityPasskeyComplete unwraps the browser attestation and hands it to
// WebAuthn completion as the request body, exactly as the public passkey
// registration endpoint receives it.
func (h *Handler) securityPasskeyComplete(w http.ResponseWriter, r *http.Request) {
	session, ok := h.securityMutationSession(w, r)
	if !ok {
		return
	}
	var input passkeyCompleteRequest
	if !decodeSecurityBody(w, r, &input) {
		return
	}
	if input.Challenge == "" || len(input.Attestation) == 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	clone := r.Clone(r.Context())
	clone.Body = io.NopCloser(bytes.NewReader(input.Attestation))
	clone.ContentLength = int64(len(input.Attestation))
	clone.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(input.Attestation)), nil
	}
	codes, err := h.identity.CompletePasskeyEnrollment(r.Context(), session.UserID, session.ID, input.Challenge, input.Name, clone, h.securityAudit(r))
	if err != nil {
		securityProblem(w, r, err)
		return
	}
	if codes == nil {
		codes = []string{}
	}
	writeJSON(w, http.StatusOK, recoveryCodesResult{RecoveryCodes: codes})
}

type passkeyRemoveRequest struct {
	PasskeyID string `json:"passkeyId"`
	Password  string `json:"password"`
	Confirm   bool   `json:"confirm"`
}

func (h *Handler) securityPasskeyRemove(w http.ResponseWriter, r *http.Request) {
	session, ok := h.securityMutationSession(w, r)
	if !ok {
		return
	}
	var input passkeyRemoveRequest
	if !decodeSecurityBody(w, r, &input) {
		return
	}
	if !input.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "confirmation-required", "Confirm the removal before continuing.", requestID(r))
		return
	}
	if err := h.identity.RemovePasskey(r.Context(), session.UserID, session.ID, input.PasskeyID, input.Password, h.securityAudit(r)); err != nil {
		securityProblem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
