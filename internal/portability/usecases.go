package portability

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

const workspaceExportPermission identity.Permission = "exports:create"

type workspaceExportSettingsInput struct{}

type workspaceExportSettingsView struct {
	WorkspaceID   int64  `json:"workspaceId"`
	WorkspaceName string `json:"workspaceName"`
	CanExport     bool   `json:"canExport"`
}

type workspaceExportDownloadInput struct{}

// workspaceExportDocument preserves the stable schema while emitting additive sections.
type workspaceExportDocument struct {
	Export
	raw json.RawMessage
}

func (document workspaceExportDocument) MarshalJSON() ([]byte, error) {
	return document.raw, nil
}

func (workspaceExportDocument) OutputJSONSchema() (json.RawMessage, error) {
	options := &jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{
		reflect.TypeFor[identity.UserID]():      {Type: "string"},
		reflect.TypeFor[identity.WorkspaceID](): {Type: "string"},
		reflect.TypeFor[json.RawMessage]():      {},
	}}
	schema, err := jsonschema.For[Export](options)
	if err != nil {
		return nil, err
	}
	clients, err := jsonschema.For[ClientExport](options)
	if err != nil {
		return nil, err
	}
	required := schema.Required[:0]
	for _, name := range schema.Required {
		if _, optional := clients.Properties[name]; !optional {
			required = append(required, name)
		}
	}
	schema.Required = required
	schema.AdditionalProperties = nil
	return json.Marshal(schema)
}

type exportLimitProblem struct{}

func (exportLimitProblem) Error() string { return ErrLimit.Error() }
func (exportLimitProblem) Unwrap() error { return ErrLimit }
func (exportLimitProblem) HTTPProblem() (int, string, string) {
	return http.StatusConflict, "export-limit", "The workspace export limit was reached."
}

func exportMeta(id, title, description string, surfaces ...usecases.Surface) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions:    []identity.Permission{workspaceExportPermission},
		PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk:           usecases.RiskRead, Classification: usecases.OrdinaryAction(),
		SupportedSurfaces: surfaces, DefaultSurfaces: append([]usecases.Surface(nil), surfaces...),
	}
}

// UseCases registers workspace export status and download actions. The
// exporter still rechecks exports:create transactionally and applies the
// configured record and byte limits.
func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	if s == nil || s.identity == nil {
		return nil, errors.New("portability use cases require the identity service")
	}
	get, err := usecases.Define(
		exportMeta("workspace_export_get_v1", "Read workspace export status",
			"Read the workspace export availability and workspace name for an authorized exporter.",
			usecases.SurfacePrivateUI),
		func(ctx context.Context, ex usecases.Execution, _ workspaceExportSettingsInput) (usecases.Reply[workspaceExportSettingsView], error) {
			name := ""
			workspaces, err := s.identity.ListWorkspaces(ctx, ex.Actor.UserID)
			if err != nil {
				return usecases.Reply[workspaceExportSettingsView]{}, err
			}
			for _, workspace := range workspaces {
				if workspace.ID == ex.WorkspaceID {
					name = workspace.Name
					break
				}
			}
			return usecases.Reply[workspaceExportSettingsView]{
				Data: workspaceExportSettingsView{
					WorkspaceID: int64(ex.WorkspaceID), WorkspaceName: name, CanExport: true,
				},
				Summary:   "Workspace export is available.",
				Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), Title: name, WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path:          "/_internal/ui/v1/workspaces/{workspaceId}/settings/export",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	download, err := usecases.Define(
		exportMeta("workspace_export_download_v1", "Download workspace export",
			"Build and return the workspace export document for an authorized exporter. Excluded credential and session data stays out of the document.",
			usecases.SurfacePrivateUI, usecases.SurfaceAPI),
		func(ctx context.Context, ex usecases.Execution, _ workspaceExportDownloadInput) (usecases.Reply[workspaceExportDocument], error) {
			encoded, err := s.Export(ctx, ex.Actor, ex.WorkspaceID, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrInvalidToken) {
					return usecases.Reply[workspaceExportDocument]{}, identity.ErrForbidden
				}
				if errors.Is(err, ErrLimit) {
					return usecases.Reply[workspaceExportDocument]{}, exportLimitProblem{}
				}
				return usecases.Reply[workspaceExportDocument]{}, err
			}
			var document Export
			if err := json.Unmarshal(encoded, &document); err != nil {
				return usecases.Reply[workspaceExportDocument]{}, err
			}
			return usecases.Reply[workspaceExportDocument]{
				Data: workspaceExportDocument{Export: document, raw: encoded}, Summary: "Built the " + document.FormatVersion + " workspace export.",
				Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), Title: document.Workspace.Name, WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: "/_internal/ui/v1/workspaces/{workspaceId}/settings/export/download",
			ResponseHeaders: map[string]string{
				"Cache-Control":       "no-store",
				"Content-Disposition": `attachment; filename="workspace-export.json"`,
			},
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path: "/api/v1/workspaces/{workspaceId}/export",
			ResponseHeaders: map[string]string{
				"Cache-Control":       "no-store",
				"Content-Disposition": `attachment; filename="workspace-export.json"`,
			},
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{get, download}, nil
}
