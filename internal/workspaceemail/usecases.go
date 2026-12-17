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
	Provider      string `json:"provider"`
	SenderAddress string `json:"senderAddress"`
	SenderName    string `json:"senderName"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	Username      string `json:"username"`
	Password      string `json:"password,omitempty"`
	AccountToken  string `json:"accountToken,omitempty"`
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
	WorkspaceID        int64                        `json:"workspaceId"`
	WorkspaceName      string                       `json:"workspaceName"`
	Role               identity.Role                `json:"role"`
	CanRead            bool                         `json:"canRead"`
	CanUpdate          bool                         `json:"canUpdate"`
	Configured         bool                         `json:"configured"`
	Provider           string                       `json:"provider"`
	SenderAddress      string                       `json:"senderAddress"`
	SenderName         string                       `json:"senderName"`
	Host               string                       `json:"host"`
	Port               int                          `json:"port"`
	Username           string                       `json:"username"`
	PasswordSet        bool                         `json:"passwordSet"`
	AccountTokenSet    bool                         `json:"accountTokenSet"`
	SenderDomainStatus string                       `json:"senderDomainStatus"`
	Effective          workspaceEmailConnectionView `json:"effective"`
}

func (s *Service) workspaceEmailView(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, settings Settings, canRead bool) workspaceEmailSettingsView {
	view := workspaceEmailSettingsView{
		WorkspaceID: int64(workspaceID), Role: actor.Role, CanRead: canRead,
		CanUpdate: actor.Permissions["workspace_email:update"],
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
	view.SenderDomainStatus = settings.DomainStatus
	view.Effective = workspaceEmailConnectionView{
		Configured: settings.Effective.Configured, Provider: settings.Effective.Provider,
		SenderAddress: settings.Effective.SenderAddress, SenderName: settings.Effective.SenderName,
		ManagerID: int64(settings.Effective.ManagerID), ManagerName: settings.Effective.ManagerName,
		Locked: settings.Effective.Locked, InstanceDefault: settings.Effective.InstanceDefault,
	}
	return view
}

func workspaceEmailUseCaseError(err error) error {
	var loginErr *LoginError
	switch {
	case errors.Is(err, identity.ErrForbidden):
		return fmt.Errorf("%w: workspace email settings access denied", identity.ErrForbidden)
	case errors.As(err, &loginErr), errors.Is(err, ErrInvalidInput),
		errors.Is(err, ErrPasswordRequired), errors.Is(err, ErrAccountTokenRequired):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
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
				return usecases.Reply[workspaceEmailSettingsView]{}, workspaceEmailUseCaseError(err)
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
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[workspaceEmailSettingsView]{}, workspaceEmailUseCaseError(err)
			}
			canRead := ex.Actor.Permissions["workspace_email:read"]
			settings := Settings{}
			if canRead {
				loaded, getErr := s.Get(ctx, ex.Actor, ex.WorkspaceID)
				if getErr == nil {
					settings = loaded
				} else if !errors.Is(getErr, identity.ErrForbidden) {
					return usecases.Reply[workspaceEmailSettingsView]{}, workspaceEmailUseCaseError(getErr)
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
				return nil, workspaceEmailUseCaseError(err)
			}
			arguments := map[string]any{
				"provider": input.Provider, "senderAddress": input.SenderAddress, "senderName": input.SenderName,
				"host": input.Host, "port": input.Port, "username": input.Username,
				"passwordProvided": input.Password != "", "accountTokenProvided": input.AccountToken != "",
			}
			raw, err := json.Marshal(arguments)
			if err != nil {
				return nil, err
			}
			// The fingerprint covers masked settings only: provider, sender,
			// host, port, username, and whether each secret is configured.
			// No secret value is ever hashed.
			flag1, flag2 := "false", "false"
			if current.PasswordSet {
				flag1 = "true"
			}
			if current.AccountTokenSet {
				flag2 = "true"
			}
			precondition := strings.Join([]string{
				current.Provider, current.SenderAddress, current.SenderName, current.Host,
				fmt.Sprint(current.Port), current.Username, flag1, flag2,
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
	return []*usecases.Descriptor{get, update}, nil
}
