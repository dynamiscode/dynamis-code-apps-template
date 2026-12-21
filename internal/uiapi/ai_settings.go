package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

// aiSettingsService is the workspaceai surface for the owner-only AI settings
// page. The service rechecks owner authority and workspace scope on every call;
// secrets are write-only and masked reads never return them.
type aiSettingsService interface {
	Get(context.Context, identity.Principal, identity.WorkspaceID) (workspaceai.Settings, error)
	Save(context.Context, identity.Principal, identity.WorkspaceID, workspaceai.SaveInput, identity.AuditContext) (workspaceai.Settings, error)
	Enable(context.Context, identity.Principal, identity.WorkspaceID, int64, identity.AuditContext) (workspaceai.Settings, error)
	Disable(context.Context, identity.Principal, identity.WorkspaceID, int64, bool, identity.AuditContext) (workspaceai.Settings, error)
	Skills(context.Context, identity.Principal, identity.WorkspaceID) (workspaceai.SkillsView, error)
	UpdateSkills(context.Context, identity.Principal, identity.WorkspaceID, int64, []workspaceai.SkillSelection, identity.AuditContext) (workspaceai.SkillsView, error)
	Exceptions(context.Context, identity.Principal, identity.WorkspaceID) (workspaceai.ExceptionsView, error)
	SaveExceptions(context.Context, identity.Principal, identity.WorkspaceID, workspaceai.SaveExceptionsInput, identity.AuditContext) (workspaceai.ExceptionsView, error)
	ListWorkspaceModels(context.Context, identity.Principal, identity.WorkspaceID) ([]workspaceai.ModelOption, error)
	SetWorkspaceModelDefault(context.Context, identity.Principal, identity.WorkspaceID, string, string) error
	SetWorkspaceModelEnabled(context.Context, identity.Principal, identity.WorkspaceID, string, string, bool) error
	DeleteWorkspaceModel(context.Context, identity.Principal, identity.WorkspaceID, string, string) error
	WorkspaceModelDefaults(context.Context, identity.WorkspaceID) (workspaceai.WorkspaceModelDefaults, error)
}

// WithAI enables the owner-only workspace AI settings operations backed by the
// workspaceai service. Without it the operations stay unavailable (404).
func WithAI(service aiSettingsService) Option {
	return func(h *Handler) { h.ai = service }
}

type workspaceAISettingsJSON struct {
	WorkspaceID                 int64                           `json:"workspaceId"`
	WorkspaceName               string                          `json:"workspaceName"`
	Role                        identity.Role                   `json:"role"`
	CanManage                   bool                            `json:"canManage"`
	Configured                  bool                            `json:"configured"`
	Provider                    string                          `json:"provider"`
	Model                       string                          `json:"model"`
	Models                      []workspaceai.ModelOption       `json:"models"`
	APIKeySet                   bool                            `json:"apiKeySet"`
	WorkspaceMonthlyBudgetCents int64                           `json:"workspaceMonthlyBudgetCents"`
	UserMonthlyBudgetCents      int64                           `json:"userMonthlyBudgetCents"`
	UserRequestsPerMinute       int64                           `json:"userRequestsPerMinute"`
	WorkspaceRequestsPerMinute  int64                           `json:"workspaceRequestsPerMinute"`
	MaxOutputTokens             int64                           `json:"maxOutputTokens"`
	SavedEnabled                bool                            `json:"savedEnabled"`
	Revision                    int64                           `json:"revision"`
	Status                      workspaceai.Status              `json:"status"`
	ActivationGateOpen          bool                            `json:"activationGateOpen"`
	RoleGrants                  []workspaceai.RoleGrant         `json:"roleGrants"`
	AutoRoleGrants              []workspaceai.RoleGrant         `json:"autoRoleGrants"`
	UnrestrictedRoleGrants      []workspaceai.RoleGrant         `json:"unrestrictedRoleGrants"`
	Members                     []workspaceai.MemberAccess      `json:"members"`
	Usage                       workspaceai.BudgetUsage         `json:"usage"`
	MemberUsage                 []workspaceai.MemberBudgetUsage `json:"memberUsage"`
	PendingCharges              []workspaceai.PendingCharge     `json:"pendingCharges"`
}

type updateWorkspaceAISettingsRequest struct {
	Revision                    int64                        `json:"revision"`
	Provider                    string                       `json:"provider"`
	Model                       string                       `json:"model"`
	ReasoningLevels             []string                     `json:"reasoningLevels"`
	Models                      []workspaceai.ModelInput     `json:"models"`
	WorkspaceMonthlyBudgetCents int64                        `json:"workspaceMonthlyBudgetCents"`
	UserMonthlyBudgetCents      int64                        `json:"userMonthlyBudgetCents"`
	UserRequestsPerMinute       int64                        `json:"userRequestsPerMinute"`
	WorkspaceRequestsPerMinute  int64                        `json:"workspaceRequestsPerMinute"`
	MaxOutputTokens             int64                        `json:"maxOutputTokens"`
	APIKey                      string                       `json:"apiKey"`
	RoleGrants                  []workspaceai.RoleGrantInput `json:"roleGrants"`
	MemberGrants                []int64                      `json:"memberGrants"`
	ConfirmRevocation           bool                         `json:"confirmRevocation"`
	AutoRoleGrants              []workspaceai.RoleGrantInput `json:"autoRoleGrants"`
	AutoMemberGrants            []int64                      `json:"autoMemberGrants"`
	ConfirmAutoChange           bool                         `json:"confirmAutoChange"`
	UnrestrictedRoleGrants      []workspaceai.RoleGrantInput `json:"unrestrictedRoleGrants"`
	UnrestrictedMemberGrants    []int64                      `json:"unrestrictedMemberGrants"`
	ConfirmUnrestrictedChange   bool                         `json:"confirmUnrestrictedChange"`
}

type workspaceAIPreferenceRequest struct {
	Revision  int64 `json:"revision"`
	Confirmed bool  `json:"confirmed"`
}

func (h *Handler) authorizeAIOwner(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.WorkspaceRead)
	if err != nil || principal.Role != identity.Owner {
		writeProblem(w, http.StatusForbidden, "ai-settings-denied", "Only the workspace owner can manage AI settings.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

func (h *Handler) aiSettingsJSON(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (workspaceAISettingsJSON, bool) {
	principal, ok := h.authorizeAIOwner(w, r, session, workspaceID)
	if !ok {
		return workspaceAISettingsJSON{}, false
	}
	settings, err := h.ai.Get(r.Context(), principal, workspaceID)
	if err != nil {
		writeAIError(w, r, err)
		return workspaceAISettingsJSON{}, false
	}
	name := ""
	if summaries, err := h.identity.ListWorkspaces(r.Context(), session.UserID); err == nil {
		for _, summary := range summaries {
			if summary.ID == workspaceID {
				name = summary.Name
				break
			}
		}
	}
	models := settings.Models
	if models == nil {
		models = []workspaceai.ModelOption{}
	}
	roleGrants := settings.RoleGrants
	if roleGrants == nil {
		roleGrants = []workspaceai.RoleGrant{}
	}
	autoRoleGrants := settings.AutoRoleGrants
	if autoRoleGrants == nil {
		autoRoleGrants = []workspaceai.RoleGrant{}
	}
	unrestrictedRoleGrants := settings.UnrestrictedRoleGrants
	if unrestrictedRoleGrants == nil {
		unrestrictedRoleGrants = []workspaceai.RoleGrant{}
	}
	members := settings.Members
	if members == nil {
		members = []workspaceai.MemberAccess{}
	}
	memberUsage := settings.MemberUsage
	if memberUsage == nil {
		memberUsage = []workspaceai.MemberBudgetUsage{}
	}
	pendingCharges := settings.PendingCharges
	if pendingCharges == nil {
		pendingCharges = []workspaceai.PendingCharge{}
	}
	return workspaceAISettingsJSON{
		WorkspaceID: int64(workspaceID), WorkspaceName: name, Role: principal.Role, CanManage: true,
		Configured: settings.Configured, Provider: settings.Provider, Model: settings.Model,
		Models: models, APIKeySet: settings.APIKeySet,
		WorkspaceMonthlyBudgetCents: settings.WorkspaceMonthlyBudgetCents,
		UserMonthlyBudgetCents:      settings.UserMonthlyBudgetCents,
		UserRequestsPerMinute:       settings.UserRequestsPerMinute,
		WorkspaceRequestsPerMinute:  settings.WorkspaceRequestsPerMinute,
		MaxOutputTokens:             settings.MaxOutputTokens,
		SavedEnabled:                settings.SavedEnabled, Revision: settings.Revision,
		Status: settings.Status, ActivationGateOpen: settings.ActivationGateOpen,
		RoleGrants: roleGrants, AutoRoleGrants: autoRoleGrants, UnrestrictedRoleGrants: unrestrictedRoleGrants, Members: members,
		Usage: settings.Usage, MemberUsage: memberUsage, PendingCharges: pendingCharges,
	}, true
}

func (h *Handler) workspaceAISettings(w http.ResponseWriter, r *http.Request) {
	if h.ai == nil {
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
	settings, ok := h.aiSettingsJSON(w, r, session, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (h *Handler) updateWorkspaceAISettings(w http.ResponseWriter, r *http.Request) {
	if h.ai == nil {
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
	principal, ok := h.authorizeAIOwner(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input updateWorkspaceAISettingsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if _, err := h.ai.Save(r.Context(), principal, workspaceID, workspaceai.SaveInput{
		Revision: input.Revision, Provider: input.Provider, Model: input.Model,
		ReasoningLevels: input.ReasoningLevels, Models: input.Models,
		WorkspaceMonthlyBudgetCents: input.WorkspaceMonthlyBudgetCents,
		UserMonthlyBudgetCents:      input.UserMonthlyBudgetCents,
		UserRequestsPerMinute:       input.UserRequestsPerMinute,
		WorkspaceRequestsPerMinute:  input.WorkspaceRequestsPerMinute,
		MaxOutputTokens:             input.MaxOutputTokens,
		APIKey:                      input.APIKey,
		RoleGrants:                  input.RoleGrants,
		MemberGrants:                input.MemberGrants,
		ConfirmRevocation:           input.ConfirmRevocation,
		AutoRoleGrants:              input.AutoRoleGrants,
		AutoMemberGrants:            input.AutoMemberGrants,
		ConfirmAutoChange:           input.ConfirmAutoChange,
		UnrestrictedRoleGrants:      input.UnrestrictedRoleGrants,
		UnrestrictedMemberGrants:    input.UnrestrictedMemberGrants,
		ConfirmUnrestrictedChange:   input.ConfirmUnrestrictedChange,
	}, audit); err != nil {
		writeAIError(w, r, err)
		return
	}
	settings, ok := h.aiSettingsJSON(w, r, session, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (h *Handler) enableWorkspaceAISettings(w http.ResponseWriter, r *http.Request) {
	h.workspaceAIPreference(w, r, true)
}

func (h *Handler) disableWorkspaceAISettings(w http.ResponseWriter, r *http.Request) {
	h.workspaceAIPreference(w, r, false)
}

func (h *Handler) workspaceAIPreference(w http.ResponseWriter, r *http.Request, enable bool) {
	if h.ai == nil {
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
	principal, ok := h.authorizeAIOwner(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input workspaceAIPreferenceRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	var err error
	if enable {
		_, err = h.ai.Enable(r.Context(), principal, workspaceID, input.Revision, audit)
	} else {
		_, err = h.ai.Disable(r.Context(), principal, workspaceID, input.Revision, input.Confirmed, audit)
	}
	if err != nil {
		writeAIError(w, r, err)
		return
	}
	settings, ok := h.aiSettingsJSON(w, r, session, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

type workspaceAISkillJSON struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Purpose string `json:"purpose"`
	Enabled bool   `json:"enabled"`
}

type workspaceAISkillsJSON struct {
	WorkspaceID   int64                  `json:"workspaceId"`
	WorkspaceName string                 `json:"workspaceName"`
	Role          identity.Role          `json:"role"`
	CanManage     bool                   `json:"canManage"`
	Revision      int64                  `json:"revision"`
	Skills        []workspaceAISkillJSON `json:"skills"`
}

type updateWorkspaceAISkillsRequest struct {
	Revision int64 `json:"revision"`
	Skills   []struct {
		ID      string `json:"id"`
		Enabled bool   `json:"enabled"`
	} `json:"skills"`
}

func (h *Handler) aiSkillsJSON(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (workspaceAISkillsJSON, bool) {
	principal, ok := h.authorizeAIOwner(w, r, session, workspaceID)
	if !ok {
		return workspaceAISkillsJSON{}, false
	}
	view, err := h.ai.Skills(r.Context(), principal, workspaceID)
	if err != nil {
		writeAIError(w, r, err)
		return workspaceAISkillsJSON{}, false
	}
	name := ""
	if summaries, err := h.identity.ListWorkspaces(r.Context(), session.UserID); err == nil {
		for _, summary := range summaries {
			if summary.ID == workspaceID {
				name = summary.Name
				break
			}
		}
	}
	skills := make([]workspaceAISkillJSON, 0, len(view.Skills))
	for _, skill := range view.Skills {
		skills = append(skills, workspaceAISkillJSON{ID: skill.ID, Name: skill.Name, Purpose: skill.Purpose, Enabled: skill.Enabled})
	}
	return workspaceAISkillsJSON{
		WorkspaceID: int64(workspaceID), WorkspaceName: name, Role: principal.Role, CanManage: true,
		Revision: view.Revision, Skills: skills,
	}, true
}

func (h *Handler) workspaceAISkills(w http.ResponseWriter, r *http.Request) {
	if h.ai == nil {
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
	view, ok := h.aiSkillsJSON(w, r, session, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) updateWorkspaceAISkills(w http.ResponseWriter, r *http.Request) {
	if h.ai == nil {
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
	principal, ok := h.authorizeAIOwner(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input updateWorkspaceAISkillsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	selections := make([]workspaceai.SkillSelection, 0, len(input.Skills))
	for _, skill := range input.Skills {
		selections = append(selections, workspaceai.SkillSelection{ID: skill.ID, Enabled: skill.Enabled})
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if _, err := h.ai.UpdateSkills(r.Context(), principal, workspaceID, input.Revision, selections, audit); err != nil {
		writeAIError(w, r, err)
		return
	}
	view, ok := h.aiSkillsJSON(w, r, session, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type workspaceAIExceptionsJSON struct {
	WorkspaceID    int64                             `json:"workspaceId"`
	WorkspaceName  string                            `json:"workspaceName"`
	Role           identity.Role                     `json:"role"`
	CanManage      bool                              `json:"canManage"`
	CatalogVersion string                            `json:"catalogVersion"`
	Revision       int64                             `json:"revision"`
	Actions        []workspaceai.ExceptionActionView `json:"actions"`
	Grants         []workspaceai.ExceptionGrantView  `json:"grants"`
	Members        []workspaceai.MemberAccess        `json:"members"`
}

type updateWorkspaceAIExceptionsRequest struct {
	Revision       int64    `json:"revision"`
	CatalogVersion string   `json:"catalogVersion"`
	EnabledActions []string `json:"enabledActions"`
	Grants         []struct {
		UserID int64  `json:"userId"`
		Action string `json:"action"`
	} `json:"grants"`
	Confirmed bool `json:"confirmed"`
}

func (h *Handler) aiExceptionsJSON(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (workspaceAIExceptionsJSON, bool) {
	principal, ok := h.authorizeAIOwner(w, r, session, workspaceID)
	if !ok {
		return workspaceAIExceptionsJSON{}, false
	}
	view, err := h.ai.Exceptions(r.Context(), principal, workspaceID)
	if err != nil {
		writeAIError(w, r, err)
		return workspaceAIExceptionsJSON{}, false
	}
	name := ""
	if summaries, err := h.identity.ListWorkspaces(r.Context(), session.UserID); err == nil {
		for _, summary := range summaries {
			if summary.ID == workspaceID {
				name = summary.Name
				break
			}
		}
	}
	actions := view.Actions
	if actions == nil {
		actions = []workspaceai.ExceptionActionView{}
	}
	grants := view.Grants
	if grants == nil {
		grants = []workspaceai.ExceptionGrantView{}
	}
	members := view.Members
	if members == nil {
		members = []workspaceai.MemberAccess{}
	}
	return workspaceAIExceptionsJSON{
		WorkspaceID: int64(workspaceID), WorkspaceName: name, Role: principal.Role, CanManage: true,
		CatalogVersion: view.CatalogVersion, Revision: view.Revision,
		Actions: actions, Grants: grants, Members: members,
	}, true
}

func (h *Handler) workspaceAIExceptions(w http.ResponseWriter, r *http.Request) {
	if h.ai == nil {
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
	view, ok := h.aiExceptionsJSON(w, r, session, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) updateWorkspaceAIExceptions(w http.ResponseWriter, r *http.Request) {
	if h.ai == nil {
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
	principal, ok := h.authorizeAIOwner(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input updateWorkspaceAIExceptionsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	grants := make([]workspaceai.ExceptionGrantInput, 0, len(input.Grants))
	for _, grant := range input.Grants {
		grants = append(grants, workspaceai.ExceptionGrantInput{UserID: grant.UserID, Action: grant.Action})
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if _, err := h.ai.SaveExceptions(r.Context(), principal, workspaceID, workspaceai.SaveExceptionsInput{
		Revision: input.Revision, CatalogVersion: input.CatalogVersion,
		EnabledActions: input.EnabledActions, Grants: grants, Confirmed: input.Confirmed,
	}, audit); err != nil {
		writeAIError(w, r, err)
		return
	}
	view, ok := h.aiExceptionsJSON(w, r, session, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func writeAIError(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *workspaceai.InvalidError
	switch {
	case errors.Is(err, workspaceai.ErrProviderPrivacyReview):
		writeProblem(w, http.StatusConflict, "ai-provider-privacy-review", "The selected model needs a current provider privacy review. Ask a workspace owner or select another eligible model.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "ai-settings-denied", "Only the workspace owner can manage AI settings.", requestID(r))
	case errors.As(err, &invalid):
		writeAIProblem(w, r, http.StatusUnprocessableEntity, "ai-settings-invalid", "Check the highlighted fields, then try again.", invalid.Fields)
	case errors.Is(err, workspaceai.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "ai-settings-invalid", "The workspace AI settings are invalid.", requestID(r))
	case errors.Is(err, workspaceai.ErrSettingsStale):
		writeProblem(w, http.StatusConflict, "ai-settings-stale", "AI settings changed while you were saving. Review the current settings and try again.", requestID(r))
	case errors.Is(err, workspaceai.ErrSkillsStale):
		writeProblem(w, http.StatusConflict, "ai-skills-stale", "AI skills changed while you were saving. Review the current skills and try again.", requestID(r))
	case errors.Is(err, workspaceai.ErrSecretKey):
		writeProblem(w, http.StatusUnprocessableEntity, "ai-settings-secret-key", "Secret encryption is not configured. Set ENCRYPTION_KEY and restart the server.", requestID(r))
	case errors.Is(err, workspaceai.ErrIncomplete):
		writeProblem(w, http.StatusUnprocessableEntity, "ai-settings-incomplete", "Configure the provider key, model, and spending limits before enabling AI.", requestID(r))
	case errors.Is(err, workspaceai.ErrUnavailable):
		writeProblem(w, http.StatusUnprocessableEntity, "ai-settings-unavailable", "The saved provider credential cannot be read with the configured encryption keys.", requestID(r))
	case errors.Is(err, workspaceai.ErrConfirmationRequired):
		writeProblem(w, http.StatusUnprocessableEntity, "ai-settings-confirmation-required", "Confirm that you want to disable AI.", requestID(r))
	case errors.Is(err, workspaceai.ErrRevocationConfirmation):
		writeProblem(w, http.StatusUnprocessableEntity, "ai-settings-revocation-confirmation", "Confirm the access revocation before saving.", requestID(r))
	case errors.Is(err, workspaceai.ErrAutoConfirmation):
		writeProblem(w, http.StatusUnprocessableEntity, "ai-settings-auto-confirmation", "Review the affected users and confirm the Auto mode change before saving.", requestID(r))
	case errors.Is(err, workspaceai.ErrUnrestrictedConfirmation):
		writeProblem(w, http.StatusUnprocessableEntity, "ai-settings-unrestricted-confirmation", "Review the affected users and confirm the Unrestricted mode change before saving.", requestID(r))
	case errors.Is(err, workspaceai.ErrExceptionConfirmation):
		writeProblem(w, http.StatusUnprocessableEntity, "ai-exceptions-confirmation-required", "Review the affected grants and confirm the approval exception change before saving.", requestID(r))
	case errors.Is(err, workspaceai.ErrExceptionStale):
		writeProblem(w, http.StatusConflict, "ai-exceptions-stale", "Approval exception settings changed while you were saving. Review them and try again.", requestID(r))
	case errors.Is(err, workspaceai.ErrExceptionCatalogStale):
		writeProblem(w, http.StatusConflict, "ai-exceptions-catalog-stale", "The approval exception catalog changed. Reload and review the actions again.", requestID(r))
	case errors.Is(err, workspaceai.ErrExceptionNotApproved):
		writeProblem(w, http.StatusUnprocessableEntity, "ai-exceptions-not-approved", "The selected action is not approved for activation.", requestID(r))
	case errors.Is(err, workspaceai.ErrExceptionNotEnabled):
		writeProblem(w, http.StatusUnprocessableEntity, "ai-exceptions-not-enabled", "Enable the selected action for this workspace before granting it to a member.", requestID(r))
	case errors.Is(err, workspaceai.ErrAccessNotGranted):
		writeProblem(w, http.StatusForbidden, "ai-access-denied", "AI access is not granted for this workspace.", requestID(r))
	case errors.Is(err, workspaceai.ErrModelUnavailable):
		writeProblem(w, http.StatusConflict, "ai-model-unavailable", "The selected model is not approved or is unavailable.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "ai-settings-failed", "Unable to save workspace AI settings.", requestID(r))
	}
}

func writeAIProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string, fields map[string]string) {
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
	_ = json.NewEncoder(w).Encode(body)
}
