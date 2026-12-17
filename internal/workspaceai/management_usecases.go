package workspaceai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"example.com/dynamis-code/apps-template/internal/aicatalog"
	"example.com/dynamis-code/apps-template/internal/aiproviders"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

// ProviderConnectionService is the workspace AI provider connection surface.
type ProviderConnectionService interface {
	List(context.Context, int64) ([]aiproviders.Connection, error)
	Save(context.Context, int64, aiproviders.SaveInput) (aiproviders.Connection, error)
	Delete(context.Context, int64, int64, aiproviders.DeleteInput) (aiproviders.DeleteResult, error)
}

// CatalogService is the shared model catalog surface.
type CatalogService interface {
	Status(context.Context) (aicatalog.State, error)
	List(context.Context, aicatalog.Query) (aicatalog.Result, error)
	Snapshots(context.Context) ([]aicatalog.Snapshot, error)
	Sync(context.Context, string) (aicatalog.SyncResult, error)
	Pin(context.Context, int64) error
}

type providerListUseCaseResult struct {
	Definitions []aiproviders.Definition `json:"definitions"`
	Connections []aiproviders.Connection `json:"connections"`
}

type providerSaveUseCaseResult struct {
	Saved       aiproviders.Connection   `json:"saved"`
	Definitions []aiproviders.Definition `json:"definitions"`
	Connections []aiproviders.Connection `json:"connections"`
}

type deleteProviderUseCaseInput struct {
	ConnectionID int64 `json:"connectionId"`
	Confirmed    bool  `json:"confirmed,omitempty"`
}

type saveProviderUseCaseInput struct {
	ID              int64  `json:"id,omitempty"`
	Provider        string `json:"provider"`
	Name            string `json:"name,omitempty"`
	APIKey          string `json:"apiKey,omitempty"`
	BaseURL         string `json:"baseUrl,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
	Region          string `json:"region,omitempty"`
	Deployment      string `json:"deployment,omitempty"`
	AccessKeyID     string `json:"accessKeyId,omitempty"`
	SecretAccessKey string `json:"secretAccessKey,omitempty"`
}

type catalogQueryUseCaseInput struct {
	Provider         string `json:"provider,omitempty"`
	Q                string `json:"q,omitempty"`
	Lifecycle        string `json:"lifecycle,omitempty"`
	Tools            bool   `json:"tools,omitempty"`
	Vision           bool   `json:"vision,omitempty"`
	Reasoning        bool   `json:"reasoning,omitempty"`
	Streaming        bool   `json:"streaming,omitempty"`
	StructuredOutput bool   `json:"structuredOutput,omitempty"`
	MinContext       int64  `json:"minContext,omitempty"`
	Sort             string `json:"sort,omitempty"`
	Offset           int    `json:"offset,omitempty"`
	Limit            int    `json:"limit,omitempty"`
}

type catalogGetUseCaseResult struct {
	aicatalog.Result
	Status    aicatalog.State      `json:"status"`
	Snapshots []aicatalog.Snapshot `json:"snapshots,omitempty"`
}

const operatorCatalogActionInputSchema = `{
  "type": "object",
  "properties": {
    "action": {"type": "string", "enum": ["sync", "rollback"]},
    "snapshotId": {"type": "integer"}
  },
  "required": ["action"],
  "additionalProperties": false
}`

func aiConfigureManagementMeta(id, title, description string, risk usecases.Risk, classification usecases.ActionClassification, scope usecases.ScopeKind, extra ...usecases.Surface) usecases.Meta {
	kinds := usecases.UserPrincipalKinds()
	if scope == usecases.ScopePlatform {
		kinds = []usecases.PrincipalKind{usecases.PrincipalPrivateUIService, usecases.PrincipalManagedService}
	}
	surfaces := []usecases.Surface{usecases.SurfacePrivateUI}
	for _, surface := range extra {
		if !slices.Contains(surfaces, surface) {
			surfaces = append(surfaces, surface)
		}
	}
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: []identity.Permission{identity.AIConfigure}, PrincipalKinds: kinds,
		Risk: risk, Classification: classification, Scope: scope,
		SupportedSurfaces: surfaces, DefaultSurfaces: append([]usecases.Surface(nil), surfaces...),
	}
}

func providerUseCaseError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, aiproviders.ErrInvalidInput):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	case errors.Is(err, aiproviders.ErrNotFound):
		return fmt.Errorf("%w: %v", identity.ErrForbidden, err)
	case errors.Is(err, aiproviders.ErrConfirmationRequired):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	default:
		return err
	}
}

// ManagementUseCases registers provider connection, catalog browsing, and
// operator catalog controls. Provider credentials are write-only; list and
// save responses carry masked connection metadata and provider definitions.
func (s *Service) ManagementUseCases(providers ProviderConnectionService, catalog CatalogService) ([]*usecases.Descriptor, error) {
	if providers == nil && catalog == nil {
		return nil, errors.New("workspace AI management use cases require a provider or catalog service")
	}
	descriptors := make([]*usecases.Descriptor, 0, 6)
	add := func(descriptor *usecases.Descriptor, err error) error {
		if err != nil {
			return err
		}
		descriptors = append(descriptors, descriptor)
		return nil
	}
	if providers != nil {
		list, err := usecases.Define(
			aiConfigureManagementMeta("workspace_ai_providers_list_v1", "List workspace AI providers",
				"List available provider definitions and this workspace's masked provider connections.",
				usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopeWorkspace, usecases.SurfaceAssistant),
			func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[providerListUseCaseResult], error) {
				connections, err := providers.List(ctx, int64(ex.WorkspaceID))
				if err != nil {
					return usecases.Reply[providerListUseCaseResult]{}, providerUseCaseError(err)
				}
				return usecases.Reply[providerListUseCaseResult]{
					Data:    providerListUseCaseResult{Definitions: aiproviders.Definitions(), Connections: connections},
					Summary: "Read workspace AI provider connections.",
				}, nil
			},
			privateUIRoute("GET", privateUIWorkspaceAIPrefix+"/providers", usecases.DefaultJSONRoute),
		)
		if err := add(list, err); err != nil {
			return nil, err
		}
		save, err := usecases.Define(
			aiConfigureManagementMeta("workspace_ai_provider_save_v1", "Save workspace AI provider",
				"Create or update a provider connection with write-only credentials after validating connectivity.",
				usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryCredentials), usecases.ScopeWorkspace),
			func(ctx context.Context, ex usecases.Execution, input saveProviderUseCaseInput) (usecases.Reply[providerSaveUseCaseResult], error) {
				connection, err := providers.Save(ctx, int64(ex.WorkspaceID), aiproviders.SaveInput{
					ID: input.ID, Provider: input.Provider, Name: input.Name, APIKey: input.APIKey,
					BaseURL: input.BaseURL, Endpoint: input.Endpoint, Region: input.Region,
					Deployment: input.Deployment, AccessKeyID: input.AccessKeyID, SecretAccessKey: input.SecretAccessKey,
				})
				if err != nil {
					return usecases.Reply[providerSaveUseCaseResult]{}, providerUseCaseError(err)
				}
				connections, err := providers.List(ctx, int64(ex.WorkspaceID))
				if err != nil {
					return usecases.Reply[providerSaveUseCaseResult]{}, providerUseCaseError(err)
				}
				return usecases.Reply[providerSaveUseCaseResult]{
					Data: providerSaveUseCaseResult{
						Saved: connection, Definitions: aiproviders.Definitions(), Connections: connections,
					},
					Summary: "Saved workspace AI provider connection.",
				}, nil
			},
			privateUIRoute("POST", privateUIWorkspaceAIPrefix+"/providers", usecases.DefaultJSONRoute),
		)
		if err := add(save, err); err != nil {
			return nil, err
		}
		del, err := usecases.Define(
			aiConfigureManagementMeta("workspace_ai_provider_delete_v1", "Delete workspace AI provider",
				"Delete a workspace provider connection; removing it disables its models and requires explicit confirmation.",
				usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryCredentials), usecases.ScopeWorkspace),
			func(ctx context.Context, ex usecases.Execution, input deleteProviderUseCaseInput) (usecases.Reply[aiproviders.DeleteResult], error) {
				if input.ConnectionID <= 0 {
					return usecases.Reply[aiproviders.DeleteResult]{}, fmt.Errorf("%w: connectionId is invalid", usecases.ErrInvalidInput)
				}
				result, err := providers.Delete(ctx, int64(ex.WorkspaceID), input.ConnectionID, aiproviders.DeleteInput{Confirmed: input.Confirmed})
				if err != nil {
					return usecases.Reply[aiproviders.DeleteResult]{}, providerUseCaseError(err)
				}
				return usecases.Reply[aiproviders.DeleteResult]{Data: result, Summary: "Deleted workspace AI provider connection."}, nil
			},
			privateUIRoute("POST", privateUIWorkspaceAIPrefix+"/providers/{connectionId}/delete", providerDeleteRouteInput),
		)
		if err := add(del, err); err != nil {
			return nil, err
		}
	}
	if catalog != nil {
		get, err := usecases.Define(
			aiConfigureManagementMeta("workspace_ai_catalog_get_v1", "Read workspace AI model catalog",
				"Query the shared model catalog filtered to the workspace's connected providers, with catalog status and snapshots.",
				usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopeWorkspace, usecases.SurfaceAssistant),
			func(ctx context.Context, ex usecases.Execution, input catalogQueryUseCaseInput) (usecases.Reply[catalogGetUseCaseResult], error) {
				allowed := map[string][]string{}
				if providers != nil {
					connections, listErr := providers.List(ctx, int64(ex.WorkspaceID))
					if listErr == nil {
						for _, connection := range connections {
							if connection.Status != aiproviders.StatusValidated && connection.Status != aiproviders.StatusLimited && connection.Status != aiproviders.StatusConfigured {
								continue
							}
							if !connection.ModelsEnumerated {
								allowed[connection.Provider] = nil
								continue
							}
							if existing, ok := allowed[connection.Provider]; ok && existing == nil {
								continue
							}
							allowed[connection.Provider] = append(allowed[connection.Provider], connection.AvailableModels...)
						}
					}
				}
				result, err := catalog.List(ctx, aicatalog.Query{
					AllowedModels: allowed, Provider: strings.TrimSpace(input.Provider), Q: strings.TrimSpace(input.Q),
					Lifecycle: strings.TrimSpace(input.Lifecycle), Tools: input.Tools, Vision: input.Vision,
					Reasoning: input.Reasoning, Streaming: input.Streaming, StructuredOutput: input.StructuredOutput,
					MinContext: input.MinContext, Sort: strings.TrimSpace(input.Sort), Offset: input.Offset, Limit: input.Limit,
				})
				if err != nil {
					return usecases.Reply[catalogGetUseCaseResult]{}, err
				}
				status, _ := catalog.Status(ctx)
				snapshots, _ := catalog.Snapshots(ctx)
				return usecases.Reply[catalogGetUseCaseResult]{
					Data:    catalogGetUseCaseResult{Result: result, Status: status, Snapshots: snapshots},
					Summary: "Read the workspace AI model catalog.",
				}, nil
			},
			privateUIRoute("GET", privateUIWorkspaceAIPrefix+"/catalog", catalogQueryRouteInput),
		)
		if err := add(get, err); err != nil {
			return nil, err
		}
		operator, err := usecases.DefineRaw(
			aiConfigureManagementMeta("operator_ai_catalog_action_v1", "Operate shared AI model catalog",
				"Operator-only catalog sync and snapshot rollback controls for the shared model catalog.",
				usecases.RiskWrite, usecases.OrdinaryAction(), usecases.ScopePlatform),
			json.RawMessage(operatorCatalogActionInputSchema), json.RawMessage(`{"type":"object"}`),
			func(ctx context.Context, _ usecases.Execution, raw json.RawMessage) (usecases.Response, error) {
				var input struct {
					Action     string `json:"action"`
					SnapshotID int64  `json:"snapshotId"`
				}
				if err := json.Unmarshal(raw, &input); err != nil {
					return usecases.Response{}, fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
				}
				switch input.Action {
				case "sync":
					result, err := catalog.Sync(ctx, "operator")
					if err != nil {
						return usecases.Response{}, err
					}
					return usecases.Response{Data: result, Summary: "Synchronized the shared AI model catalog."}, nil
				case "rollback":
					if input.SnapshotID < 0 {
						return usecases.Response{}, fmt.Errorf("%w: snapshotId is invalid", usecases.ErrInvalidInput)
					}
					if err := catalog.Pin(ctx, input.SnapshotID); err != nil {
						return usecases.Response{}, fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
					}
					status, _ := catalog.Status(ctx)
					return usecases.Response{Data: status, Summary: "Selected the shared AI model catalog snapshot."}, nil
				default:
					return usecases.Response{}, fmt.Errorf("%w: action must be sync or rollback", usecases.ErrInvalidInput)
				}
			},
			privateUIRoute("POST", "/_internal/ui/v1/internal/ai/catalog/{action}", operatorCatalogRouteInput),
		)
		if err := add(operator, err); err != nil {
			return nil, err
		}
	}
	return descriptors, nil
}
