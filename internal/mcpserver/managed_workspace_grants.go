package mcpserver

import (
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type managedGrantProposalOutput struct {
	ID         string                             `json:"id"`
	Grants     identity.ManagementGrants          `json:"grants"`
	Controls   *identity.ManagementPresetControls `json:"controls,omitempty"`
	Connection *identity.PresetConnectionSummary  `json:"connection,omitempty"`
	CreatedAt  time.Time                          `json:"createdAt"`
	ExpiresAt  *time.Time                         `json:"expiresAt,omitempty"`
	Expired    bool                               `json:"expired,omitempty"`
	Stale      bool                               `json:"stale"`
}
type managedGrantSourceOutput struct {
	WorkspaceID   string                    `json:"workspaceId"`
	WorkspaceName string                    `json:"workspaceName"`
	Grants        identity.ManagementGrants `json:"grants"`
}
type managedGrantChangeOutput struct {
	Action            string    `json:"action"`
	ActorID           string    `json:"actorId"`
	ManagingWorkspace string    `json:"managingWorkspace"`
	CreatedAt         time.Time `json:"createdAt"`
}
type managedGrantOutput struct {
	WorkspaceID           string                      `json:"workspaceId"`
	ManagingWorkspaceID   string                      `json:"managingWorkspaceId"`
	ManagingWorkspaceName string                      `json:"managingWorkspaceName"`
	Revision              int64                       `json:"revision"`
	Direct                identity.ManagementGrants   `json:"direct"`
	Effective             identity.ManagementGrants   `json:"effective"`
	Pending               *managedGrantProposalOutput `json:"pending,omitempty"`
	Sources               []managedGrantSourceOutput  `json:"sources"`
	Changes               []managedGrantChangeOutput  `json:"changes"`
}
type managedGrantMutationOutput struct {
	Status string `json:"status"`
}

func managementToolError(err error) error {
	if errors.Is(err, identity.ErrManagedGrantExpired) {
		return &toolError{category: "conflict", message: "the request expired; the manager must submit a new request"}
	}
	if errors.Is(err, identity.ErrManagedGrantStale) {
		return &toolError{category: "conflict", message: "the request or authority changed; review current grants"}
	}
	if errors.Is(err, identity.ErrManagementPresetUnavailable) {
		control := strings.TrimPrefix(err.Error(), identity.ErrManagementPresetUnavailable.Error()+": ")
		return &toolError{category: "invalid_parameters", message: "the " + control + " control is unavailable; remove it or install the required feature"}
	}
	if errors.Is(err, identity.ErrInvalidProfile) {
		return &toolError{category: "invalid_parameters", message: "the preset name or controls are invalid"}
	}
	return publicError(err)
}

// WithManagement exposes grant management without granting workspace membership.
func WithManagement() Option {
	return registerManagementTools
}

func registerManagementTools(h *handler, server *mcp.Server) {
	registerManagedLimitTools(h, server)
	registerManagementPresetTools(h, server)
}
