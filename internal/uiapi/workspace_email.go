package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

const (
	permissionWorkspaceEmailRead   identity.Permission = "workspace_email:read"
	permissionWorkspaceEmailUpdate identity.Permission = "workspace_email:update"
)

// workspaceEmailService is the workspaceemail surface the legacy email
// settings page used: read the masked settings and save new ones after the
// provider check. Secrets are write-only here: Save takes them, Get never
// returns them. The service rechecks workspace_email:read/update on every
// call; this adapter only authenticates the session and workspace gate.
type workspaceEmailService interface {
	Get(context.Context, identity.Principal, identity.WorkspaceID) (workspaceemail.Settings, error)
	Save(context.Context, identity.Principal, identity.WorkspaceID, workspaceemail.SaveInput, identity.AuditContext) error
	SaveOperationalApproval(context.Context, identity.Principal, identity.WorkspaceID, workspaceemail.OperationalApprovalInput, identity.AuditContext) (workspaceemail.OperationalApproval, error)
}

type workspaceEmailSettingsJSON struct {
	WorkspaceID            int64                              `json:"workspaceId"`
	WorkspaceName          string                             `json:"workspaceName"`
	Role                   identity.Role                      `json:"role"`
	CanRead                bool                               `json:"canRead"`
	CanUpdate              bool                               `json:"canUpdate"`
	Configured             bool                               `json:"configured"`
	Provider               string                             `json:"provider"`
	SenderAddress          string                             `json:"senderAddress"`
	SenderName             string                             `json:"senderName"`
	Host                   string                             `json:"host"`
	Port                   int                                `json:"port"`
	Username               string                             `json:"username"`
	PasswordSet            bool                               `json:"passwordSet"`
	AccountTokenSet        bool                               `json:"accountTokenSet"`
	ResendWebhookURL       string                             `json:"resendWebhookURL"`
	ResendWebhookSecretSet bool                               `json:"resendWebhookSecretSet"`
	SenderDomainStatus     string                             `json:"senderDomainStatus"`
	Effective              managedConnectionSummaryJSON       `json:"effective"`
	OperationalApproval    workspaceemail.OperationalApproval `json:"operationalApproval"`
}

type updateWorkspaceEmailRequest struct {
	Provider            string `json:"provider"`
	SenderName          string `json:"senderName"`
	SenderAddress       string `json:"senderAddress"`
	Host                string `json:"host"`
	Port                int    `json:"port"`
	Username            string `json:"username"`
	Password            string `json:"password"`
	AccountToken        string `json:"accountToken"`
	ResendWebhookSecret string `json:"resendWebhookSecret"`
}

type updateWorkspaceEmailOperationalApprovalRequest struct {
	Action           string `json:"action"`
	LawfulBasis      string `json:"lawfulBasis"`
	ExpectedRevision int64  `json:"expectedRevision"`
}

// workspaceEmailContext builds the facts the email settings page renders.
// The legacy page opens for workspace_email:read or workspace_email:update;
// an update-only editor sees a blank form with the stored configuration
// concealed, exactly as the legacy page blanked the settings.
func (h *Handler) workspaceEmailContext(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (workspaceEmailSettingsJSON, bool) {
	ctx := r.Context()
	readPrincipal, readErr := h.identity.Authorize(ctx, session.UserID, workspaceID, permissionWorkspaceEmailRead)
	updatePrincipal, updateErr := h.identity.Authorize(ctx, session.UserID, workspaceID, permissionWorkspaceEmailUpdate)
	if readErr != nil && updateErr != nil {
		writeProblem(w, http.StatusForbidden, "email-settings-denied", "Only workspace administrators can view email settings.", requestID(r))
		return workspaceEmailSettingsJSON{}, false
	}
	principal := readPrincipal
	if readErr != nil {
		principal = updatePrincipal
	}
	name := ""
	if summaries, err := h.identity.ListWorkspaces(ctx, session.UserID); err == nil {
		for _, summary := range summaries {
			if summary.ID == workspaceID {
				name = summary.Name
			}
		}
	}
	result := workspaceEmailSettingsJSON{
		WorkspaceID: int64(workspaceID), WorkspaceName: name, Role: principal.Role,
		CanRead: readErr == nil, CanUpdate: principal.Permissions[permissionWorkspaceEmailUpdate],
		Effective:           summaryJSON(workspaceemail.ConnectionSummary{}),
		OperationalApproval: workspaceemail.DefaultOperationalApproval(),
	}
	if readErr == nil {
		settings, err := h.workspaceEmail.Get(ctx, principal, workspaceID)
		if err != nil {
			if errors.Is(err, identity.ErrForbidden) {
				writeProblem(w, http.StatusForbidden, "email-settings-denied", "Only workspace administrators can view email settings.", requestID(r))
			} else {
				writeProblem(w, http.StatusInternalServerError, "email-settings-failed", "Unable to load workspace email settings.", requestID(r))
			}
			return workspaceEmailSettingsJSON{}, false
		}
		result.Configured = settings.Configured
		result.Provider = settings.Provider
		result.SenderAddress = settings.SenderAddress
		result.SenderName = settings.SenderName
		result.Host = settings.Host
		result.Port = settings.Port
		result.Username = settings.Username
		result.PasswordSet = settings.PasswordSet
		result.AccountTokenSet = settings.AccountTokenSet
		result.ResendWebhookURL = settings.ResendWebhookURL
		result.ResendWebhookSecretSet = settings.ResendWebhookSecretSet
		result.SenderDomainStatus = settings.DomainStatus
		result.Effective = summaryJSON(settings.Effective)
		result.OperationalApproval = settings.OperationalApproval
		if result.OperationalApproval.Status == "" {
			result.OperationalApproval = workspaceemail.DefaultOperationalApproval()
		}
	}
	return result, true
}

func (h *Handler) workspaceEmailSettings(w http.ResponseWriter, r *http.Request) {
	if h.workspaceEmail == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	settings, ok := h.workspaceEmailContext(w, r, session, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

// updateWorkspaceEmailSettings saves through the existing workspaceemail
// service, which runs the provider check before storing anything. Session +
// CSRF required; the service rechecks workspace_email:update (and the
// write-only secret rules) in its transaction. Secrets arrive in the body
// only and are never returned.
func (h *Handler) updateWorkspaceEmailSettings(w http.ResponseWriter, r *http.Request) {
	if h.workspaceEmail == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permissionWorkspaceEmailUpdate)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "email-settings-denied", "Only workspace administrators can update email settings.", requestID(r))
		return
	}
	var input updateWorkspaceEmailRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	fields, provider := validateWorkspaceEmailInput(input)
	if len(fields) > 0 {
		writeWorkspaceEmailProblem(w, r, http.StatusUnprocessableEntity, "email-invalid", "Check the highlighted fields, then try again.", fields, "")
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	err = h.workspaceEmail.Save(r.Context(), principal, workspaceID, workspaceemail.SaveInput{
		Provider: provider, SenderAddress: input.SenderAddress, SenderName: input.SenderName,
		Host: input.Host, Port: input.Port, Username: input.Username,
		Password: input.Password, AccountToken: input.AccountToken,
		ResendWebhookSecret: input.ResendWebhookSecret,
	}, audit)
	if err == nil {
		settings, ok := h.workspaceEmailContext(w, r, session, workspaceID)
		if !ok {
			return
		}
		writeJSON(w, http.StatusOK, settings)
		return
	}
	var loginErr *workspaceemail.LoginError
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "email-settings-denied", "Only workspace administrators can update email settings.", requestID(r))
	case errors.As(err, &loginErr):
		detail := "SMTP login test failed. Check the host, port, username, and password. Nothing was saved."
		switch provider {
		case workspaceemail.ProviderResend:
			detail = "Resend check failed. Check the API key, then save again. Nothing was saved."
		case workspaceemail.ProviderPostmark:
			detail = "Postmark check failed. Check the server and account tokens, then save again. Nothing was saved."
		}
		writeWorkspaceEmailProblem(w, r, http.StatusUnprocessableEntity, "email-check-failed", detail, nil, loginErr.Reason)
	case errors.Is(err, workspaceemail.ErrAccountTokenRequired):
		writeWorkspaceEmailProblem(w, r, http.StatusUnprocessableEntity, "email-account-token-required", "Enter the Postmark account token on the first save. Nothing was saved.", map[string]string{
			"accountToken": "Enter the Postmark account token on the first save.",
		}, "")
	case errors.Is(err, workspaceemail.ErrPasswordRequired):
		writeWorkspaceEmailProblem(w, r, http.StatusUnprocessableEntity, "email-password-required", "Enter the password or API key again when the provider, server, port, or username changes.", map[string]string{
			"password": "Enter the password or API key again when the provider, server, port, or username changes.",
		}, "")
	case errors.Is(err, workspaceemail.ErrSettingsStale):
		writeProblem(w, http.StatusConflict, "email-settings-stale", "Email settings changed while you were saving. Review the current settings and try again.", requestID(r))
	case errors.Is(err, workspaceemail.ErrSecretKey):
		writeProblem(w, http.StatusUnprocessableEntity, "email-secret-key", "Secret encryption is not configured. Set ENCRYPTION_KEY and restart the server.", requestID(r))
	case errors.Is(err, workspaceemail.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "email-invalid", "The email settings are invalid.", requestID(r))
	case errors.Is(err, workspaceemail.ErrUnreadable):
		writeProblem(w, http.StatusUnprocessableEntity, "email-save-failed", "The email settings could not be saved.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "email-settings-failed", "Unable to save workspace email settings.", requestID(r))
	}
}

// updateWorkspaceEmailOperationalApproval records or withdraws the owner/admin
// operational email lawful-basis approval through the workspaceemail service,
// which rechecks the owner/admin role and expected revision in its transaction.
func (h *Handler) updateWorkspaceEmailOperationalApproval(w http.ResponseWriter, r *http.Request) {
	if h.workspaceEmail == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permissionWorkspaceEmailUpdate)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "email-settings-denied", "Only workspace owners and administrators can update operational email approval.", requestID(r))
		return
	}
	var input updateWorkspaceEmailOperationalApprovalRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	_, err = h.workspaceEmail.SaveOperationalApproval(r.Context(), principal, workspaceID, workspaceemail.OperationalApprovalInput{
		Action: input.Action, LawfulBasis: input.LawfulBasis, ExpectedRevision: input.ExpectedRevision,
	}, audit)
	if err == nil {
		settings, ok := h.workspaceEmailContext(w, r, session, workspaceID)
		if !ok {
			return
		}
		writeJSON(w, http.StatusOK, settings)
		return
	}
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "email-settings-denied", "Only workspace owners and administrators can update operational email approval.", requestID(r))
	case errors.Is(err, workspaceemail.ErrOperationalApprovalInvalid):
		detail := "Enter the approved operational email lawful basis."
		writeWorkspaceEmailProblem(w, r, http.StatusUnprocessableEntity, "email-operational-invalid", detail, map[string]string{"lawfulBasis": detail}, "")
	case errors.Is(err, workspaceemail.ErrOperationalApprovalConflict):
		writeProblem(w, http.StatusConflict, "email-operational-stale", "Operational email approval changed while you were saving. Review the current approval and try again.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "email-settings-failed", "Unable to save operational email approval.", requestID(r))
	}
}

// validateWorkspaceEmailInput mirrors the workspaceemail service's normalize
// rules so a rejection can name the responsible field; the service still
// validates again before anything is stored.
func validateWorkspaceEmailInput(input updateWorkspaceEmailRequest) (map[string]string, string) {
	fields := make(map[string]string)
	provider := strings.TrimSpace(input.Provider)
	if provider == "" {
		provider = workspaceemail.ProviderSMTP
	}
	if provider != workspaceemail.ProviderSMTP && provider != workspaceemail.ProviderResend && provider != workspaceemail.ProviderPostmark {
		fields["provider"] = "Choose SMTP, Resend, or Postmark."
	}
	senderAddress := strings.TrimSpace(input.SenderAddress)
	if address, err := mail.ParseAddress(senderAddress); err != nil || address.Address != senderAddress {
		fields["senderAddress"] = "Enter a valid sender email address."
	}
	if senderName := strings.TrimSpace(input.SenderName); len(senderName) > 100 || strings.ContainsAny(senderName, "\r\n") {
		fields["senderName"] = "Sender name must be 100 characters or fewer."
	}
	if provider == workspaceemail.ProviderSMTP {
		host := strings.TrimSpace(input.Host)
		if host == "" || len(host) > 253 || strings.ContainsAny(host, " \t\r\n/@:") {
			fields["host"] = "Enter the SMTP host."
		}
		if input.Port < 1 || input.Port > 65535 {
			fields["port"] = "Enter a port between 1 and 65535."
		}
		if username := strings.TrimSpace(input.Username); len(username) > 254 || strings.ContainsAny(username, "\r\n") {
			fields["username"] = "Username must be 254 characters or fewer."
		}
		if strings.TrimSpace(input.Username) == "" && input.Password != "" {
			fields["password"] = "Clear the password when the username is cleared."
		}
	}
	if len(input.Password) > 1024 || strings.ContainsAny(input.Password, "\r\n") {
		fields["password"] = "Password or API key must be 1024 characters or fewer."
	}
	if provider == workspaceemail.ProviderPostmark && (len(input.AccountToken) > 1024 || strings.ContainsAny(input.AccountToken, "\r\n")) {
		fields["accountToken"] = "Account API token must be 1024 characters or fewer."
	}
	if provider == workspaceemail.ProviderResend && input.ResendWebhookSecret != "" && !workspaceemail.ValidResendWebhookSecret(input.ResendWebhookSecret) {
		fields["resendWebhookSecret"] = "Enter the Resend webhook signing secret from Resend."
	}
	return fields, provider
}

func writeWorkspaceEmailProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string, fields map[string]string, reason string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	body := map[string]any{
		"type": "urn:dynamis-code:problem:" + code, "title": http.StatusText(status),
		"status": status, "detail": detail, "instance": "urn:request:" + requestID(r),
		"code": code, "requestId": requestID(r),
	}
	if len(fields) > 0 {
		body["fields"] = fields
	}
	if reason != "" {
		body["reason"] = reason
	}
	_ = json.NewEncoder(w).Encode(body)
}
