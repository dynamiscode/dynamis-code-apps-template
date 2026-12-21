package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
)

// WithIntake enables the public intake check and submit operations backed by
// the existing intake service. Without it both operations report the form as
// unavailable, matching the legacy page when no intake service is composed.
func WithIntake(service *intake.Service) Option {
	return func(h *Handler) { h.intake = service }
}

type publicIntakeStatus struct {
	Available      bool              `json:"available"`
	ConsentText    string            `json:"consentText,omitempty"`
	ConsentVersion string            `json:"consentVersion,omitempty"`
	Offerings      []intake.Offering `json:"offerings,omitempty"`
}

func (h *Handler) engagementIntakeOffering(w http.ResponseWriter, r *http.Request) {
	if h.intake == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource is not available.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.engagementDetailActor(w, r, session, workspaceID, "engagements:read")
	if !ok {
		return
	}
	value, err := h.intake.GetOfferingRequest(r.Context(), principal, workspaceID, engagementDetailID(r))
	if errors.Is(err, intake.ErrNotFound) || errors.Is(err, identity.ErrForbidden) {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource is not available.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "intake-offering-failed", "Unable to load the offering.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, value)
}

// publicIntakeCheck reports whether a public intake token currently opens a
// form, and returns the workspace consent text when it does. PublicForm is a
// peek: it never consumes or rotates the link, and unknown, disabled,
// restricted, and no-open-stage tokens are the one unavailable state. The
// token travels in the JSON body only — never a URL, log line, or page data —
// and the exact-origin middleware plus the service credential guard this
// unauthenticated read.
func (h *Handler) publicIntakeCheck(w http.ResponseWriter, r *http.Request) {
	if h.intake == nil {
		writeJSON(w, http.StatusOK, publicIntakeStatus{})
		return
	}
	var input struct {
		Token string `json:"token"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	consent, err := h.intake.PublicForm(r.Context(), input.Token)
	switch {
	case errors.Is(err, intake.ErrNotFound):
		writeJSON(w, http.StatusOK, publicIntakeStatus{})
	case err != nil:
		writeProblem(w, http.StatusInternalServerError, "intake-check-failed", "Unable to load the form. Please try again.", requestID(r))
	default:
		offerings, err := h.intake.PublicOfferings(r.Context(), input.Token)
		if errors.Is(err, intake.ErrNotFound) {
			writeJSON(w, http.StatusOK, publicIntakeStatus{})
		} else if err != nil {
			writeProblem(w, http.StatusInternalServerError, "intake-check-failed", "Unable to load the form. Please try again.", requestID(r))
		} else {
			writeJSON(w, http.StatusOK, publicIntakeStatus{Available: true, ConsentText: consent, ConsentVersion: intake.ConsentVersion(consent), Offerings: offerings})
		}
	}
}

type publicIntakeSubmission struct {
	Token          string `json:"token"`
	DisplayName    string `json:"name"`
	Phone          string `json:"phone"`
	Email          string `json:"email"`
	Notes          string `json:"notes"`
	Consent        bool   `json:"consent"`
	ConsentVersion string `json:"consentVersion"`
	Website        string `json:"website"`
	EntryID        int64  `json:"entryId"`
	PriceID        int64  `json:"priceId"`
	EntryRevision  int64  `json:"entryRevision"`
	PriceRevision  int64  `json:"priceRevision"`
	RequestKey     string `json:"requestKey"`
}

// publicIntakeSubmit creates a lead through the existing intake service.
// Unauthenticated like sign-in: exact origin (middleware) only, no session or
// CSRF. Validation failures are a 422 whose problem body carries per-field
// messages under `fields`; a dead token is the one unavailable 404, and a
// filled honeypot `website` field is accepted without creating anything,
// exactly as the legacy form behaved.
func (h *Handler) publicIntakeSubmit(w http.ResponseWriter, r *http.Request) {
	if h.intake == nil {
		writeProblem(w, http.StatusNotFound, "intake-unavailable", "This form is unavailable.", requestID(r))
		return
	}
	var input publicIntakeSubmission
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	if input.Website != "" {
		writeJSON(w, http.StatusOK, struct {
			Submitted bool `json:"submitted"`
		}{Submitted: true})
		return
	}
	submission := intake.Submission{
		DisplayName: input.DisplayName, Phone: input.Phone, Email: input.Email,
		Notes: input.Notes, Consent: input.Consent, ConsentVersion: input.ConsentVersion, EntryID: input.EntryID, PriceID: input.PriceID, EntryRevision: input.EntryRevision, PriceRevision: input.PriceRevision, RequestKey: input.RequestKey,
	}
	if fields := intakeFieldErrors(submission); len(fields) > 0 {
		writeIntakeInvalid(w, r, fields)
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	err := h.intake.Submit(r.Context(), input.Token, submission, audit)
	switch {
	case errors.Is(err, intake.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "intake-unavailable", "This form is unavailable.", requestID(r))
	case errors.Is(err, intake.ErrConsentChanged):
		writeProblem(w, http.StatusConflict, "intake-consent-changed", "The consent statement changed. Review it and agree again.", requestID(r))
	case errors.Is(err, intake.ErrInvalidInput):
		writeIntakeInvalid(w, r, intakeFieldErrors(submission))
	case errors.Is(err, identity.ErrManagedClientCapacity), errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		writeProblem(w, http.StatusServiceUnavailable, "intake-capacity", "This form cannot accept submissions right now. Try again or contact the organization.", requestID(r))
	case err != nil:
		writeProblem(w, http.StatusInternalServerError, "intake-submit-failed", "Unable to send your message. Please try again.", requestID(r))
	default:
		writeJSON(w, http.StatusOK, struct {
			Submitted bool `json:"submitted"`
		}{Submitted: true})
	}
}

// intakeFieldErrors mirrors the legacy public form's per-field rules exactly,
// so the 422 here and the service's own validation never disagree.
func intakeFieldErrors(submission intake.Submission) map[string]string {
	fields := make(map[string]string)
	name := strings.TrimSpace(submission.DisplayName)
	phone := strings.TrimSpace(submission.Phone)
	email := strings.TrimSpace(submission.Email)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 200 {
		fields["name"] = "Enter a name of 200 characters or fewer."
	}
	if !utf8.ValidString(phone) || utf8.RuneCountInString(phone) > 50 {
		fields["phone"] = "Enter a phone number of 50 characters or fewer."
	}
	if email != "" {
		address, err := mail.ParseAddress(email)
		if len(email) > 254 || !utf8.ValidString(email) || err != nil || address.Address != email {
			fields["email"] = "Enter a valid email address of 254 bytes or fewer."
		}
	}
	if email == "" && phone == "" {
		fields["phone"] = "Enter a phone number or email address to continue."
		fields["email"] = "Enter a phone number or email address to continue."
	}
	if !utf8.ValidString(submission.Notes) || utf8.RuneCountInString(submission.Notes) > 2000 {
		fields["notes"] = "Enter notes of 2000 characters or fewer."
	}
	if !submission.Consent {
		fields["consent"] = "You must agree before submitting."
	}
	return fields
}

func writeIntakeInvalid(w http.ResponseWriter, r *http.Request, fields map[string]string) {
	detail := "Check your name, contact details, notes and consent, then try again."
	if fields["email"] != "" && fields["phone"] != "" && strings.Contains(fields["email"], "to continue") {
		detail = "Enter a phone number or email address to continue."
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "urn:dynamis-code:problem:intake-invalid", "title": http.StatusText(http.StatusUnprocessableEntity),
		"status": http.StatusUnprocessableEntity, "detail": detail, "instance": "urn:request:" + requestID(r),
		"code": "intake-invalid", "requestId": requestID(r), "fields": fields,
	})
}
