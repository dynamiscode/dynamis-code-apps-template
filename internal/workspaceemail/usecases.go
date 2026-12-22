package workspaceemail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type workspaceEmailUseCaseInput struct {
	Provider            string `json:"provider"`
	SenderAddress       string `json:"senderAddress"`
	SenderName          string `json:"senderName"`
	Host                string `json:"host"`
	Port                int    `json:"port"`
	Username            string `json:"username"`
	Password            string `json:"password,omitempty"`
	AccountToken        string `json:"accountToken,omitempty"`
	ResendWebhookSecret string `json:"resendWebhookSecret,omitempty"`
}

type workspaceEmailConnectionView struct {
	Configured      bool   `json:"configured"`
	Provider        string `json:"provider"`
	SenderAddress   string `json:"senderAddress"`
	SenderName      string `json:"senderName"`
	ManagerID       int64  `json:"managerId"`
	ManagerName     string `json:"managerName"`
	Locked          bool   `json:"locked"`
	InstanceDefault bool   `json:"instanceDefault"`
}

type workspaceEmailSettingsView struct {
	WorkspaceID            int64                        `json:"workspaceId"`
	WorkspaceName          string                       `json:"workspaceName"`
	Role                   identity.Role                `json:"role"`
	CanRead                bool                         `json:"canRead"`
	CanUpdate              bool                         `json:"canUpdate"`
	Configured             bool                         `json:"configured"`
	Provider               string                       `json:"provider"`
	SenderAddress          string                       `json:"senderAddress"`
	SenderName             string                       `json:"senderName"`
	Host                   string                       `json:"host"`
	Port                   int                          `json:"port"`
	Username               string                       `json:"username"`
	PasswordSet            bool                         `json:"passwordSet"`
	AccountTokenSet        bool                         `json:"accountTokenSet"`
	ResendWebhookURL       string                       `json:"resendWebhookURL"`
	ResendWebhookSecretSet bool                         `json:"resendWebhookSecretSet"`
	SenderDomainStatus     string                       `json:"senderDomainStatus"`
	Effective              workspaceEmailConnectionView `json:"effective"`
	OperationalApproval    OperationalApproval          `json:"operationalApproval"`
}

type workspaceEmailOperationalApprovalUseCaseInput struct {
	Action           string `json:"action"`
	LawfulBasis      string `json:"lawfulBasis,omitempty"`
	ExpectedRevision int64  `json:"expectedRevision"`
}

func (s *Service) workspaceEmailView(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, settings Settings, canRead bool) workspaceEmailSettingsView {
	view := workspaceEmailSettingsView{
		WorkspaceID: int64(workspaceID), Role: actor.Role, CanRead: canRead,
		CanUpdate:           actor.Permissions["workspace_email:update"],
		OperationalApproval: initialOperationalApproval(),
	}
	if settings.OperationalApproval.Status != "" {
		view.OperationalApproval = settings.OperationalApproval
	}
	if summaries, err := s.auth.ListWorkspaces(ctx, actor.UserID); err == nil {
		for _, summary := range summaries {
			if summary.ID == workspaceID {
				view.WorkspaceName = summary.Name
				break
			}
		}
	}
	if !canRead {
		return view
	}
	view.Configured = settings.Configured
	view.Provider = settings.Provider
	view.SenderAddress = settings.SenderAddress
	view.SenderName = settings.SenderName
	view.Host = settings.Host
	view.Port = settings.Port
	view.Username = settings.Username
	view.PasswordSet = settings.PasswordSet
	view.AccountTokenSet = settings.AccountTokenSet
	view.ResendWebhookURL = settings.ResendWebhookURL
	view.ResendWebhookSecretSet = settings.ResendWebhookSecretSet
	view.SenderDomainStatus = settings.DomainStatus
	view.Effective = workspaceEmailConnectionView{
		Configured: settings.Effective.Configured, Provider: settings.Effective.Provider,
		SenderAddress: settings.Effective.SenderAddress, SenderName: settings.Effective.SenderName,
		ManagerID: int64(settings.Effective.ManagerID), ManagerName: settings.Effective.ManagerName,
		Locked: settings.Effective.Locked, InstanceDefault: settings.Effective.InstanceDefault,
	}
	return view
}

type workspaceEmailHTTPProblem struct {
	status int
	code   string
	detail string
	fields map[string]string
	cause  error
}

func (e workspaceEmailHTTPProblem) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return e.detail
}

func (e workspaceEmailHTTPProblem) Unwrap() error { return e.cause }

func (e workspaceEmailHTTPProblem) HTTPProblem() (int, string, string) {
	return e.status, e.code, e.detail
}

func (e workspaceEmailHTTPProblem) HTTPProblemFields() map[string]string { return e.fields }

// workspaceEmailUseCaseError maps domain errors to the legacy UI problem
// codes (see uiapi workspace email) so the SSR form surfaces the same
// error codes and status/messages as before the migration.
func workspaceEmailUseCaseError(provider string, err error) error {
	var loginErr *LoginError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, identity.ErrForbidden):
		return fmt.Errorf("%w: workspace email settings access denied", identity.ErrForbidden)
	case errors.As(err, &loginErr):
		detail := "SMTP login test failed. Check the host, port, username, and password. Nothing was saved."
		switch provider {
		case ProviderResend:
			detail = "Resend check failed. Check the API key, then save again. Nothing was saved."
		case ProviderPostmark:
			detail = "Postmark check failed. Check the server and account tokens, then save again. Nothing was saved."
		}
		return workspaceEmailHTTPProblem{status: http.StatusUnprocessableEntity, code: "email-check-failed", detail: detail, cause: fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)}
	case errors.Is(err, ErrPasswordRequired):
		detail := "Enter the password or API key again when the provider, server, port, or username changes."
		return workspaceEmailHTTPProblem{status: http.StatusUnprocessableEntity, code: "email-password-required", detail: detail, fields: map[string]string{"password": detail}, cause: fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)}
	case errors.Is(err, ErrAccountTokenRequired):
		detail := "Enter the Postmark account token on the first save. Nothing was saved."
		return workspaceEmailHTTPProblem{status: http.StatusUnprocessableEntity, code: "email-account-token-required", detail: detail, fields: map[string]string{"accountToken": "Enter the Postmark account token on the first save."}, cause: fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)}
	case errors.Is(err, ErrSettingsStale):
		return workspaceEmailHTTPProblem{status: http.StatusConflict, code: "email-settings-stale", detail: "Email settings changed while you were saving. Review the current settings and try again.", cause: err}
	case errors.Is(err, ErrSecretKey):
		return workspaceEmailHTTPProblem{status: http.StatusUnprocessableEntity, code: "email-secret-key", detail: "Secret encryption is not configured. Set ENCRYPTION_KEY and restart the server.", cause: err}
	case errors.Is(err, ErrUnreadable):
		return workspaceEmailHTTPProblem{status: http.StatusUnprocessableEntity, code: "email-save-failed", detail: "The email settings could not be saved.", cause: err}
	case errors.Is(err, ErrOperationalApprovalInvalid):
		detail := "Enter the approved operational email lawful basis."
		return workspaceEmailHTTPProblem{status: http.StatusUnprocessableEntity, code: "email-operational-invalid", detail: detail, fields: map[string]string{"lawfulBasis": detail}, cause: fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)}
	case errors.Is(err, ErrOperationalApprovalConflict):
		return workspaceEmailHTTPProblem{status: http.StatusConflict, code: "email-operational-stale", detail: "Operational email approval changed while you were saving. Review the current approval and try again.", cause: err}
	case errors.Is(err, ErrInvalidInput):
		return workspaceEmailHTTPProblem{status: http.StatusUnprocessableEntity, code: "email-invalid", detail: "The email settings are invalid.", cause: fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)}
	default:
		return err
	}
}

func workspaceEmailMeta(id, title, description, auditAction, recovery string, risk usecases.Risk, classification usecases.ActionClassification, permission identity.Permission) usecases.Meta {
	meta := usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: []identity.Permission{permission}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: risk, Classification: classification, AuditAction: auditAction, Recovery: recovery,
		SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAssistant},
	}
	return meta
}

// UseCases registers the workspace email settings read and update actions.
// The read never returns stored secrets; the update accepts write-only secrets
// and returns the masked settings after the provider check succeeds.
func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("workspace email use cases require the workspace email service")
	}
	get, err := usecases.Define(
		workspaceEmailMeta(
			"workspace_email_get_v1", "Read workspace email settings",
			"Read the workspace invitation sender configuration with secrets masked as configured flags.",
			"", "", usecases.RiskRead, usecases.OrdinaryAction(), "workspace_email:read",
		),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[workspaceEmailSettingsView], error) {
			settings, err := s.Get(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[workspaceEmailSettingsView]{}, workspaceEmailUseCaseError("", err)
			}
			canRead := ex.Actor.Permissions["workspace_email:read"]
			return usecases.Reply[workspaceEmailSettingsView]{
				Data:      s.workspaceEmailView(ctx, ex.Actor, ex.WorkspaceID, settings, canRead),
				Summary:   "Read workspace email settings.",
				Reference: &usecases.Reference{Type: "workspace_email", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path:          "/_internal/ui/v1/workspaces/{workspaceId}/settings/email",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	update, err := usecases.Define(
		workspaceEmailMeta(
			"workspace_email_update_v1", "Update workspace email settings",
			"Validate provider credentials, then save the workspace invitation sender settings. Passwords and API tokens are write-only and never returned.",
			"workspace_email.update",
			"Save the previous provider settings again, re-entering the stored password or API token if required.",
			usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryExternalDelivery), "workspace_email:update",
		),
		func(ctx context.Context, ex usecases.Execution, input workspaceEmailUseCaseInput) (usecases.Reply[workspaceEmailSettingsView], error) {
			err := s.Save(ctx, ex.Actor, ex.WorkspaceID, SaveInput{
				Provider: input.Provider, SenderAddress: input.SenderAddress, SenderName: input.SenderName,
				Host: input.Host, Port: input.Port, Username: input.Username,
				Password: input.Password, AccountToken: input.AccountToken,
				ResendWebhookSecret: input.ResendWebhookSecret,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[workspaceEmailSettingsView]{}, workspaceEmailUseCaseError(input.Provider, err)
			}
			canRead := ex.Actor.Permissions["workspace_email:read"]
			settings := Settings{}
			if canRead {
				loaded, getErr := s.Get(ctx, ex.Actor, ex.WorkspaceID)
				if getErr == nil {
					settings = loaded
				} else if !errors.Is(getErr, identity.ErrForbidden) {
					return usecases.Reply[workspaceEmailSettingsView]{}, workspaceEmailUseCaseError(input.Provider, getErr)
				}
			}
			return usecases.Reply[workspaceEmailSettingsView]{
				Data:      s.workspaceEmailView(ctx, ex.Actor, ex.WorkspaceID, settings, canRead),
				Summary:   "Updated workspace email settings.",
				Reference: &usecases.Reference{Type: "workspace_email", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPatch,
			Path:          "/_internal/ui/v1/workspaces/{workspaceId}/settings/email",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(workspaceEmailUseCaseInput)
			current, err := s.Get(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return nil, workspaceEmailUseCaseError(input.Provider, err)
			}
			arguments := map[string]any{
				"provider": input.Provider, "senderAddress": input.SenderAddress, "senderName": input.SenderName,
				"host": input.Host, "port": input.Port, "username": input.Username,
				"passwordProvided": input.Password != "", "accountTokenProvided": input.AccountToken != "",
				"resendWebhookSecretProvided": input.ResendWebhookSecret != "",
			}
			raw, err := json.Marshal(arguments)
			if err != nil {
				return nil, err
			}
			// The fingerprint covers masked settings only: provider, sender,
			// host, port, username, and whether each secret is configured.
			// No secret value is ever hashed.
			flag1, flag2, flag3 := "false", "false", "false"
			if current.PasswordSet {
				flag1 = "true"
			}
			if current.AccountTokenSet {
				flag2 = "true"
			}
			if current.ResendWebhookSecretSet {
				flag3 = "true"
			}
			precondition := strings.Join([]string{
				current.Provider, current.SenderAddress, current.SenderName, current.Host,
				fmt.Sprint(current.Port), current.Username, flag1, flag2, flag3,
			}, "|")
			sum := sha256.Sum256([]byte(precondition))
			return workspacetools.Proposal{
				TargetType: "workspace_email", TargetKey: int64(ex.WorkspaceID),
				TargetSummary:       "Update workspace email settings",
				Consequences:        "Validates the provider credentials and replaces the workspace invitation sender settings. Stored secrets remain write-only.",
				PreconditionHash:    hex.EncodeToString(sum[:]),
				PreconditionSummary: "Workspace email settings are read before saving; a provider check still runs before the save commits.",
				Arguments:           raw,
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	operationalApproval, err := usecases.Define(
		workspaceEmailMeta(
			"workspace_email_operational_approval_update_v1", "Update operational email lawful-basis approval",
			"Record or withdraw the owner/admin-approved lawful basis and policy version covering booking reminders, group reservation reminders and staff-reviewed operational client messages.",
			"workspace_email.operational_approval.update",
			"Approve the operational lawful basis again to resume operational email; withdrawal suppresses new and pending operational dispatch.",
			usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryExternalDelivery), "workspace_email:update",
		),
		func(ctx context.Context, ex usecases.Execution, input workspaceEmailOperationalApprovalUseCaseInput) (usecases.Reply[workspaceEmailSettingsView], error) {
			approval, err := s.SaveOperationalApproval(ctx, ex.Actor, ex.WorkspaceID, OperationalApprovalInput{
				Action: input.Action, LawfulBasis: input.LawfulBasis, ExpectedRevision: input.ExpectedRevision,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[workspaceEmailSettingsView]{}, workspaceEmailUseCaseError("", err)
			}
			canRead := ex.Actor.Permissions["workspace_email:read"]
			settings := Settings{OperationalApproval: approval}
			if canRead {
				loaded, getErr := s.Get(ctx, ex.Actor, ex.WorkspaceID)
				if getErr == nil {
					settings = loaded
				} else if !errors.Is(getErr, identity.ErrForbidden) {
					return usecases.Reply[workspaceEmailSettingsView]{}, workspaceEmailUseCaseError("", getErr)
				}
			}
			return usecases.Reply[workspaceEmailSettingsView]{
				Data:      s.workspaceEmailView(ctx, ex.Actor, ex.WorkspaceID, settings, canRead),
				Summary:   "Updated operational email lawful-basis approval.",
				Reference: &usecases.Reference{Type: "workspace_email", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPatch,
			Path:          "/_internal/ui/v1/workspaces/{workspaceId}/settings/email/operational-approval",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(workspaceEmailOperationalApprovalUseCaseInput)
			current, err := s.Get(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return nil, workspaceEmailUseCaseError("", err)
			}
			arguments, err := json.Marshal(map[string]any{
				"action": input.Action, "lawfulBasis": input.LawfulBasis, "expectedRevision": input.ExpectedRevision,
			})
			if err != nil {
				return nil, err
			}
			precondition := strings.Join([]string{
				current.OperationalApproval.Status, fmt.Sprint(current.OperationalApproval.Revision),
				current.OperationalApproval.PolicyVersion, current.OperationalApproval.LawfulBasis,
				fmt.Sprint(current.OperationalApproval.Effective),
			}, "|")
			sum := sha256.Sum256([]byte(precondition))
			return workspacetools.Proposal{
				TargetType: "workspace_email_operational_approval", TargetKey: int64(ex.WorkspaceID),
				TargetSummary:       "Update operational email lawful-basis approval",
				Consequences:        "Approving enables operational booking, group reservation and staff-reviewed operational client email under the recorded lawful basis; withdrawing suppresses new and pending operational dispatch until approved again.",
				PreconditionHash:    hex.EncodeToString(sum[:]),
				PreconditionSummary: "Current operational approval status, revision, policy version and lawful basis are read before approval; dispatch rechecks the recorded approval before provider initiation.",
				Arguments:           arguments,
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{get, update, operationalApproval}, nil
}
