package clients

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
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
	ClientID        string `json:"clientId"`
	ExpectedVersion int64  `json:"expectedVersion,omitempty"`
}

type clientBulkAction struct {
	actionID   string
	id         string
	title      string
	audit      string
	permission identity.Permission
	archive    bool
	routePath  string
	singlePath string
}

var clientBulkActions = []clientBulkAction{
	{actionID: "clients_archive_v1", id: "clients_bulk_archive_v1", title: "Archive clients in bulk", audit: "client.bulk_archive", permission: clientArchive, archive: true, routePath: "bulk-archive", singlePath: "archive"},
	{actionID: "clients_unarchive_v1", id: "clients_bulk_unarchive_v1", title: "Restore clients in bulk", audit: "client.bulk_unarchive", permission: clientRestore, archive: false, routePath: "bulk-unarchive", singlePath: "unarchive"},
}

func bulkActionMeta(action clientBulkAction) usecases.Meta {
	return usecases.Meta{
		ID: action.actionID, Version: "v1", Title: action.title[:len(action.title)-len(" in bulk")],
		Description:    "Archive or restore one authorized workspace client.",
		Permissions:    []identity.Permission{action.permission},
		PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk:           usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
		AuditAction: action.audit, Idempotent: true,
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAssistant, usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP},
	}
}

func bulkBatchMeta(action clientBulkAction) usecases.Meta {
	meta := bulkActionMeta(action)
	meta.ID = action.id
	meta.Title = action.title
	meta.Description = "Archive or restore up to 100 authorized workspace clients in one bounded batch. Each item reports archived, restored, skipped, or failed."
	meta.SupportedSurfaces = []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP}
	meta.DefaultSurfaces = []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceMCP}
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
		single, err := usecases.Define(bulkActionMeta(action), func(ctx context.Context, ex usecases.Execution, input ClientArchiveInput) (usecases.Reply[any], error) {
			if ex.Surface == usecases.SurfaceAPI || ex.Surface == usecases.SurfacePrivateUI || ex.Surface == usecases.SurfaceMCP {
				client, err := s.archiveClient(ctx, ex, action, input)
				if err != nil {
					if ex.Surface == usecases.SurfaceAPI {
						if errors.Is(err, usecases.ErrInvalidInput) {
							err = identity.ErrNotFound
						}
						clientID, _ := parseClientIDForSurface(ex.Surface, input.ClientID)
						return s.apiClientWriteFailure(ctx, ex, clientID, err)
					}
					if ex.Surface == usecases.SurfacePrivateUI {
						return usecases.Reply[any]{}, clientPrivateUIDetailError(err)
					}
					return usecases.Reply[any]{}, clientUseCaseError(err)
				}
				return clientMutationReply(ex, client, action.title[:len(action.title)-len(" in bulk")]+" completed."), nil
			}
			reply, err := s.runClientArchive(ctx, ex, action, input)
			if err != nil {
				return usecases.Reply[any]{}, err
			}
			return usecases.Reply[any]{Data: reply.Data, Summary: reply.Summary, Reference: reply.Reference}, nil
		}, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			return s.archiveProposal(ctx, ex, action, value.(ClientArchiveInput))
		}),
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodPost,
				Path: clientsAPIPrefix + "/clients/{clientId}/" + action.singlePath, SuccessStatus: http.StatusOK,
				DecodeRequest: decodeClientArchiveAPIRoute,
			}),
			usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
				Path: clientsPrivateUIPrefix + "/clients/{clientId}/detail/" + action.singlePath, SuccessStatus: http.StatusOK,
				DecodeRequest: decodeClientArchivePrivateUIRoute,
			}),
		)
		if err != nil {
			return nil, err
		}
		descriptors = append(descriptors, single)
		batch, err := usecases.DefineBatch(bulkBatchMeta(action), func(ctx context.Context, ex usecases.Execution, input usecases.BatchInput[BulkClientItem]) (usecases.BatchReply[BulkClientResult], error) {
			reply := usecases.BatchReply[BulkClientResult]{Mode: usecases.BatchModePartial, Items: make([]usecases.BatchItem[BulkClientResult], 0, len(input.Items))}
			for index, item := range input.Items {
				result, itemErr := s.runClientArchive(ctx, ex, action, ClientArchiveInput{ClientID: item.ClientID})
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

func (s *Service) archiveProposal(ctx context.Context, ex usecases.Execution, action clientBulkAction, input ClientArchiveInput) (workspacetools.Proposal, error) {
	clientID, err := ParseClientID(input.ClientID)
	if err != nil {
		return workspacetools.Proposal{}, fmt.Errorf("%w: clientId is invalid", usecases.ErrInvalidInput)
	}
	client, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, clientID)
	if err != nil {
		return workspacetools.Proposal{}, clientUseCaseError(err)
	}
	hash, summary := clientPrecondition(client)
	name := strings.TrimSpace(client.DisplayName)
	if runes := []rune(name); len(runes) > 80 {
		name = string(runes[:80])
	}
	if name == "" {
		name = client.ID.String()
	}
	canonical, err := json.Marshal(map[string]any{"clientId": client.ID.String(), "expectedVersion": client.Version})
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	verb := "Archive"
	consequences := "Archives one client so it is hidden from active lists; the record and history are preserved."
	if !action.archive {
		verb = "Restore"
		consequences = "Restores one archived client to active lists."
	}
	return workspacetools.Proposal{
		TargetType: "client", TargetKey: int64(client.ID),
		TargetSummary:       verb + " client " + name + " (" + client.ID.String() + ")",
		Consequences:        consequences + fmt.Sprintf(" The client must still be at version %d.", client.Version),
		PreconditionHash:    hash,
		PreconditionSummary: summary,
		Arguments:           canonical,
	}, nil
}

func (s *Service) archiveClient(ctx context.Context, ex usecases.Execution, action clientBulkAction, input ClientArchiveInput) (Client, error) {
	rawID := input.ClientID
	clientID, err := ParseClientID(rawID)
	if err != nil {
		if ex.Surface == usecases.SurfacePrivateUI {
			return Client{}, ErrNotFound
		}
		return Client{}, errors.Join(usecases.ErrInvalidInput, errors.New("clientId is invalid"))
	}
	audit := identity.AuditContext{RequestID: ex.RequestID}
	if input.ExpectedVersion > 0 {
		client, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, clientID)
		if err != nil {
			return Client{}, err
		}
		if client.Version != input.ExpectedVersion {
			return Client{}, fmt.Errorf("%w: client version does not match", workspacetools.ErrPreconditionFailed)
		}
	}
	if action.archive {
		client, err := s.Archive(ctx, ex.Actor, ex.WorkspaceID, clientID, audit)
		if err != nil {
			return Client{}, err
		}
		return client, nil
	}
	client, err := s.Unarchive(ctx, ex.Actor, ex.WorkspaceID, clientID, audit)
	if err != nil {
		return Client{}, err
	}
	return client, nil
}

func (s *Service) runClientArchive(ctx context.Context, ex usecases.Execution, action clientBulkAction, input ClientArchiveInput) (usecases.Reply[BulkClientResult], error) {
	rawID := input.ClientID
	if _, err := s.archiveClient(ctx, ex, action, input); err != nil {
		return usecases.Reply[BulkClientResult]{}, err
	}
	status := "restored"
	if action.archive {
		status = "archived"
	}
	return usecases.Reply[BulkClientResult]{
		Data:      BulkClientResult{ClientID: rawID, Status: status},
		Summary:   action.title[:len(action.title)-len(" in bulk")] + " completed",
		Reference: &usecases.Reference{Type: "client", ID: rawID},
	}, nil
}
