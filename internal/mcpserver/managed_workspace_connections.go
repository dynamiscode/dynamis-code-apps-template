package mcpserver

import (
	"errors"

	"example.com/dynamis-code/apps-template/internal/managementinput"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type managedConnectionInput struct {
	WorkspaceID workspaceShortID `json:"workspaceId"`
	TargetID    workspaceShortID `json:"targetId"`
}
type connectionOutput struct {
	Configured      bool   `json:"configured"`
	Provider        string `json:"provider"`
	SenderAddress   string `json:"senderAddress"`
	SenderName      string `json:"senderName"`
	ManagerID       string `json:"managerId"`
	ManagerName     string `json:"managerName"`
	Locked          bool   `json:"locked"`
	InstanceDefault bool   `json:"instanceDefault"`
}
type managedConnectionOutput struct {
	TargetID        string            `json:"targetId"`
	TargetName      string            `json:"targetName"`
	ReviewToken     string            `json:"reviewToken"`
	Source          connectionOutput  `json:"source"`
	Effective       connectionOutput  `json:"effective"`
	Local           connectionOutput  `json:"local"`
	Applied         *connectionOutput `json:"applied"`
	AfterApply      connectionOutput  `json:"afterApply"`
	AfterRemoval    connectionOutput  `json:"afterRemoval"`
	AppliedOutdated bool              `json:"appliedOutdated"`
	DeliveryFailed  bool              `json:"deliveryFailed"`
}

func connectionOutputFor(s workspaceemail.ConnectionSummary) connectionOutput {
	manager := ""
	if s.ManagerID != 0 {
		manager = s.ManagerID.String()
	}
	return connectionOutput{s.Configured, s.Provider, s.SenderAddress, s.SenderName, manager, s.ManagerName, s.Locked, s.InstanceDefault}
}
func managedConnectionOutputFor(v workspaceemail.ManagedView) managedConnectionOutput {
	var applied *connectionOutput
	if v.Applied != nil {
		value := connectionOutputFor(*v.Applied)
		applied = &value
	}
	return managedConnectionOutput{v.Target.String(), v.TargetName, v.ReviewToken, connectionOutputFor(v.Source), connectionOutputFor(v.Effective), connectionOutputFor(v.Local), applied, connectionOutputFor(v.AfterApply), connectionOutputFor(v.AfterRemoval), v.AppliedOutdated, v.DeliveryFailed}
}
func managedConnectionError(err error) error {
	var login *workspaceemail.LoginError
	switch {
	case errors.Is(err, workspaceemail.ErrManagedReviewStale):
		return &toolError{category: "conflict", message: "the connection or authority changed; review again"}
	case errors.Is(err, workspaceemail.ErrInvalidInput), errors.Is(err, appmail.ErrNotConfigured), errors.As(err, &login):
		return &toolError{category: "invalid_parameters", message: "the connection could not be validated or is not configured"}
	default:
		return publicError(err)
	}
}

// WithManagedConnections exposes reviewed connection management from the
// registry descriptors in managementinput.ManagedConnectionUseCases.
// Registration deduplicates against the composed full-registry adapter.
func WithManagedConnections(service *workspaceemail.Service) Option {
	return func(h *handler, server *mcp.Server) {
		if service == nil {
			return
		}
		registerServiceUseCases(h, server, func() ([]*usecases.Descriptor, error) {
			return managementinput.ManagedConnectionUseCases(service)
		})
	}
}
