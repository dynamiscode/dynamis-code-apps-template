package clients

import (
	"context"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

// BulkClientItem identifies one client in a bounded bulk action.
type BulkClientItem struct {
	ClientID string `json:"clientId"`
}

// BulkClientResult reports the outcome for one client.
type BulkClientResult struct {
	ClientID string `json:"clientId"`
	Status   string `json:"status"`
}

type ClientArchiveInput struct {
	ClientID string `json:"clientId"`
}

type clientBulkAction struct {
	actionID   string
	id         string
	title      string
	audit      string
	permission identity.Permission
	archive    bool
	routePath  string
}

var clientBulkActions = []clientBulkAction{
	{actionID: "clients_archive_v1", id: "clients_bulk_archive_v1", title: "Archive clients in bulk", audit: "client.bulk_archive", permission: clientArchive, archive: true, routePath: "bulk-archive"},
	{actionID: "clients_unarchive_v1", id: "clients_bulk_unarchive_v1", title: "Restore clients in bulk", audit: "client.bulk_unarchive", permission: clientRestore, archive: false, routePath: "bulk-unarchive"},
}

func bulkActionMeta(action clientBulkAction) usecases.Meta {
	return usecases.Meta{
		ID: action.actionID, Version: "v1", Title: action.title[:len(action.title)-len(" in bulk")],
		Description:    "Archive or restore one authorized workspace client.",
		Permissions:    []identity.Permission{action.permission},
		PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk:           usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
		AuditAction: action.audit, Idempotent: true,
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAssistant},
	}
}

func bulkBatchMeta(action clientBulkAction) usecases.Meta {
	meta := bulkActionMeta(action)
	meta.ID = action.id
	meta.Title = action.title
	meta.Description = "Archive or restore up to 100 authorized workspace clients in one bounded batch. Each item reports archived, restored, skipped, or failed."
	meta.SupportedSurfaces = []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP, usecases.SurfaceAssistant}
	meta.DefaultSurfaces = []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP, usecases.SurfaceAssistant}
	meta.Batch = &usecases.BatchSpec{Action: action.actionID, MaxItems: 100, Mode: usecases.BatchModePartial, Deduplicate: true}
	return meta
}

// BulkUseCases registers bounded client archive/restore actions and their
// batch wrappers on the shared registry. Each batch item is authorized and
// reported independently so a missing or unauthorized client never hides the
// outcome of the rest.
func (s *Service) BulkUseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("clients bulk use cases require the clients service")
	}
	descriptors := make([]*usecases.Descriptor, 0, len(clientBulkActions)*2)
	for _, action := range clientBulkActions {
		action := action
		single, err := usecases.Define(bulkActionMeta(action), func(ctx context.Context, ex usecases.Execution, input ClientArchiveInput) (usecases.Reply[BulkClientResult], error) {
			return s.runClientArchive(ctx, ex, action, input.ClientID)
		})
		if err != nil {
			return nil, err
		}
		descriptors = append(descriptors, single)
		batch, err := usecases.DefineBatch(bulkBatchMeta(action), func(ctx context.Context, ex usecases.Execution, input usecases.BatchInput[BulkClientItem]) (usecases.BatchReply[BulkClientResult], error) {
			reply := usecases.BatchReply[BulkClientResult]{Mode: usecases.BatchModePartial, Items: make([]usecases.BatchItem[BulkClientResult], 0, len(input.Items))}
			for index, item := range input.Items {
				result, itemErr := s.runClientArchive(ctx, ex, action, item.ClientID)
				if itemErr != nil {
					code := "failed"
					status := "failed"
					if errors.Is(itemErr, identity.ErrForbidden) {
						code, status = "forbidden", "skipped"
					} else if errors.Is(itemErr, ErrNotFound) {
						code, status = "not_found", "skipped"
					}
					reply.Items = append(reply.Items, usecases.BatchItem[BulkClientResult]{Index: index, Status: status, Code: code, Error: itemErr.Error()})
					continue
				}
				reply.Items = append(reply.Items, usecases.BatchItem[BulkClientResult]{Index: index, Status: result.Data.Status, Result: &result})
			}
			return reply, nil
		},
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: "POST",
				Path:          "/api/v1/workspaces/{workspaceId}/clients/" + action.routePath,
				SuccessStatus: 200,
				DecodeRequest: usecases.DefaultJSONRoute,
			}),
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfacePrivateUI, Method: "POST",
				Path:          "/_internal/ui/v1/workspaces/{workspaceId}/clients/" + action.routePath,
				SuccessStatus: 200,
				DecodeRequest: usecases.DefaultJSONRoute,
			}),
		)
		if err != nil {
			return nil, err
		}
		descriptors = append(descriptors, batch)
	}
	return descriptors, nil
}

func (s *Service) runClientArchive(ctx context.Context, ex usecases.Execution, action clientBulkAction, rawID string) (usecases.Reply[BulkClientResult], error) {
	clientID, err := ParseClientID(rawID)
	if err != nil {
		return usecases.Reply[BulkClientResult]{}, errors.Join(usecases.ErrInvalidInput, errors.New("clientId is invalid"))
	}
	audit := identity.AuditContext{RequestID: ex.RequestID}
	if action.archive {
		_, err = s.Archive(ctx, ex.Actor, ex.WorkspaceID, clientID, audit)
	} else {
		_, err = s.Unarchive(ctx, ex.Actor, ex.WorkspaceID, clientID, audit)
	}
	if err != nil {
		return usecases.Reply[BulkClientResult]{}, err
	}
	status := "restored"
	if action.archive {
		status = "archived"
	}
	return usecases.Reply[BulkClientResult]{
		Data:    BulkClientResult{ClientID: rawID, Status: status},
		Summary: action.title[:len(action.title)-len(" in bulk")] + " completed",
	}, nil
}
