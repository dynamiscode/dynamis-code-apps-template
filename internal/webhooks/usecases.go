package webhooks

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type webhookCreateUseCaseInput struct {
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Events  []string `json:"events"`
	TokenID string   `json:"tokenId"`
}

type webhookIDUseCaseInput struct {
	WebhookID string `json:"webhookId"`
}

type webhookDeleteUseCaseInput struct {
	WebhookID string `json:"webhookId"`
	Confirm   *bool  `json:"confirm,omitempty"`
}

type webhookView struct {
	ID              string   `json:"id"`
	WorkspaceID     int64    `json:"workspaceId"`
	Name            string   `json:"name"`
	URL             string   `json:"url"`
	Events          []string `json:"events"`
	CreatedAt       string   `json:"createdAt"`
	AuthorityStatus string   `json:"authorityStatus,omitempty"`
}

type webhookCreatedView struct {
	Webhook webhookView `json:"webhook"`
	Secret  string      `json:"secret"`
}

type webhookSecretView struct {
	Secret string `json:"secret"`
}

type webhookDeletedView struct {
	Deleted bool `json:"deleted"`
}

type webhookTokenView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type webhookContextItemView struct {
	ID              string   `json:"id"`
	WorkspaceID     int64    `json:"workspaceId"`
	Name            string   `json:"name"`
	URL             string   `json:"url"`
	Events          []string `json:"events"`
	CreatedAt       string   `json:"createdAt"`
	AuthorityStatus string   `json:"authorityStatus"`
}

type webhooksContextView struct {
	WorkspaceID         int64                    `json:"workspaceId"`
	CanCreate           bool                     `json:"canCreate"`
	CanRead             bool                     `json:"canRead"`
	CanDelete           bool                     `json:"canDelete"`
	CanRotate           bool                     `json:"canRotate"`
	SecretKeyConfigured bool                     `json:"secretKeyConfigured"`
	SupportedEvents     []string                 `json:"supportedEvents"`
	Webhooks            []webhookContextItemView `json:"webhooks"`
	Tokens              []webhookTokenView       `json:"tokens"`
}

type publicWebhookView struct {
	ID          string   `json:"id"`
	WorkspaceID string   `json:"workspaceId"`
	Name        string   `json:"name"`
	URL         string   `json:"url"`
	Events      []string `json:"events"`
	CreatedAt   string   `json:"createdAt"`
}

type publicWebhooksPage struct {
	Webhooks []publicWebhookView `json:"webhooks"`
}

type publicWebhookCreatedView struct {
	ID          string   `json:"id"`
	WorkspaceID string   `json:"workspaceId"`
	Name        string   `json:"name"`
	URL         string   `json:"url"`
	Events      []string `json:"events"`
	CreatedAt   string   `json:"createdAt"`
	Secret      string   `json:"secret"`
}

type publicWebhookDeliveryView struct {
	ID             string `json:"id"`
	WebhookID      string `json:"webhookId"`
	EventID        string `json:"eventId"`
	EventType      string `json:"eventType"`
	AttemptCount   int    `json:"attemptCount"`
	Status         string `json:"status"`
	NextAttemptAt  string `json:"nextAttemptAt,omitempty"`
	LastStatusCode int    `json:"lastStatusCode,omitempty"`
	LastError      string `json:"lastError,omitempty"`
	CreatedAt      string `json:"createdAt"`
	DeliveredAt    string `json:"deliveredAt,omitempty"`
}

type publicWebhookDeliveriesPage struct {
	Deliveries []publicWebhookDeliveryView `json:"deliveries"`
}

type webhookDeliveryItemView struct {
	ID             int64  `json:"id"`
	EventType      string `json:"eventType"`
	AttemptCount   int    `json:"attemptCount"`
	Status         string `json:"status"`
	LastStatusCode int    `json:"lastStatusCode,omitzero"`
	LastErrorKey   string `json:"lastErrorKey,omitempty"`
	CreatedAt      string `json:"createdAt"`
	DeliveredAt    string `json:"deliveredAt,omitempty"`
}

type webhookDeliveriesContextView struct {
	WorkspaceID int64                     `json:"workspaceId"`
	WebhookID   string                    `json:"webhookId"`
	WebhookName string                    `json:"webhookName"`
	Deliveries  []webhookDeliveryItemView `json:"deliveries"`
}

type webhookDeliveryView struct {
	ID             string `json:"id"`
	WebhookID      string `json:"webhookId"`
	EventID        string `json:"eventId"`
	EventType      string `json:"eventType"`
	AttemptCount   int    `json:"attemptCount"`
	Status         string `json:"status"`
	NextAttemptAt  string `json:"nextAttemptAt,omitempty"`
	LastStatusCode int    `json:"lastStatusCode,omitempty"`
	LastErrorKey   string `json:"lastErrorKey,omitempty"`
	CreatedAt      string `json:"createdAt"`
	DeliveredAt    string `json:"deliveredAt,omitempty"`
}

type webhookDeliveriesView struct {
	WebhookID  string                `json:"webhookId"`
	Deliveries []webhookDeliveryView `json:"deliveries"`
}

func webhookViewOf(webhook Webhook) webhookView {
	return webhookView{
		ID: webhook.ID.String(), WorkspaceID: int64(webhook.WorkspaceID),
		Name: webhook.Name, URL: webhook.URL, Events: webhook.Events,
		CreatedAt:       webhook.CreatedAt.UTC().Format(time.RFC3339Nano),
		AuthorityStatus: webhook.AuthorityStatus,
	}
}

func webhookContextItemOf(webhook Webhook) webhookContextItemView {
	return webhookContextItemView{
		ID: webhook.ID.String(), WorkspaceID: int64(webhook.WorkspaceID),
		Name: webhook.Name, URL: webhook.URL, Events: webhook.Events,
		CreatedAt:       webhook.CreatedAt.UTC().Format(time.RFC3339Nano),
		AuthorityStatus: webhook.AuthorityStatus,
	}
}

func publicWebhookViewOf(webhook Webhook) publicWebhookView {
	return publicWebhookView{
		ID: webhook.ID.String(), WorkspaceID: webhook.WorkspaceID.String(),
		Name: webhook.Name, URL: webhook.URL, Events: webhook.Events,
		CreatedAt: webhook.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func (s *Service) activeTokens(ctx context.Context, actor identity.Principal) ([]webhookTokenView, error) {
	all, err := s.auth.ListAPITokens(ctx, actor)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	tokens := make([]webhookTokenView, 0, len(all))
	for _, token := range all {
		if token.RevokedAt == nil && (token.ExpiresAt == nil || token.ExpiresAt.After(now)) {
			tokens = append(tokens, webhookTokenView{ID: token.ID.String(), Name: token.Name})
		}
	}
	return tokens, nil
}

// deliveryErrorKey conceals arbitrary provider details: only known failure
// keys leave the use case, matching the legacy delivery history projection.
func deliveryErrorKey(message string) string {
	switch message {
	case "", "authorization-unavailable", "secret-unavailable", "request-invalid", "network-error", "remote-status", "worker-exhausted":
		return message
	default:
		return "unknown"
	}
}

func webhookDeliveryViewOf(delivery Delivery) webhookDeliveryView {
	view := webhookDeliveryView{
		ID: delivery.ID.String(), WebhookID: delivery.WebhookID.String(), EventID: delivery.EventID.String(),
		EventType: delivery.EventType, AttemptCount: delivery.AttemptCount, Status: string(delivery.Status),
		LastStatusCode: delivery.LastStatusCode, LastErrorKey: deliveryErrorKey(delivery.LastError),
		CreatedAt: delivery.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	if delivery.NextAttemptAt != nil {
		view.NextAttemptAt = delivery.NextAttemptAt.UTC().Format(time.RFC3339Nano)
	}
	if delivery.DeliveredAt != nil {
		view.DeliveredAt = delivery.DeliveredAt.UTC().Format(time.RFC3339Nano)
	}
	return view
}

func webhookUseCaseError(err error) error {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		return fmt.Errorf("%w: webhook access denied", identity.ErrForbidden)
	case errors.Is(err, ErrInvalidInput):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	case errors.Is(err, ErrNotFound):
		return fmt.Errorf("%w: %w", usecases.ErrUnknownUseCase, err)
	default:
		return err
	}
}

func webhookMeta(id, title, description, auditAction, recovery string, risk usecases.Risk, classification usecases.ActionClassification, permission identity.Permission, extra ...usecases.Surface) usecases.Meta {
	surfaces := []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI}
	for _, surface := range extra {
		if !slices.Contains(surfaces, surface) {
			surfaces = append(surfaces, surface)
		}
	}
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: []identity.Permission{permission}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: risk, Classification: classification, AuditAction: auditAction, Recovery: recovery,
		SupportedSurfaces: surfaces,
		DefaultSurfaces:   append([]usecases.Surface(nil), surfaces...),
	}
}

func webhookArguments(value any) json.RawMessage {
	raw, err := json.Marshal(value)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return raw
}

// UseCases registers webhook administration and delivery history actions.
// Secrets are returned only by create and rotate; list and delivery projections
// never include secret material or delivery payloads.
func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("webhook use cases require the webhook service")
	}
	list, err := usecases.Define(
		webhookMeta(
			"webhooks_list_v1", "List workspace webhooks",
			"List workspace webhook registrations with their delivery-authority status. Secrets are never returned.",
			"", "", usecases.RiskRead, usecases.OrdinaryAction(), identity.WebhooksRead, usecases.SurfaceAssistant,
		),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[any], error) {
			items, err := s.List(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[any]{}, webhookUseCaseError(err)
			}
			summary := fmt.Sprintf("Listed %d webhook(s).", len(items))
			reference := &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)}
			switch ex.Surface {
			case usecases.SurfacePrivateUI:
				canRead := ex.Actor.Permissions[identity.WebhooksRead]
				canCreate := ex.Actor.Permissions[identity.Permission("webhooks:create")]
				canDelete := ex.Actor.Permissions[identity.Permission("webhooks:delete")]
				canRotate := ex.Actor.Permissions[identity.Permission("webhooks:rotate")]
				webhooks := make([]webhookContextItemView, 0, len(items))
				if canRead {
					for _, item := range items {
						webhooks = append(webhooks, webhookContextItemOf(item))
					}
				}
				tokens := []webhookTokenView{}
				if canCreate {
					active, err := s.activeTokens(ctx, ex.Actor)
					if err != nil {
						return usecases.Reply[any]{}, webhookUseCaseError(err)
					}
					tokens = active
				}
				events := append([]string(nil), SupportedEvents...)
				return usecases.Reply[any]{
					Data: webhooksContextView{
						WorkspaceID: int64(ex.WorkspaceID), CanCreate: canCreate, CanRead: canRead,
						CanDelete: canDelete, CanRotate: canRotate,
						SecretKeyConfigured: s.SecretKeyConfigured(), SupportedEvents: events,
						Webhooks: webhooks, Tokens: tokens,
					},
					Summary: summary, Reference: reference,
				}, nil
			case usecases.SurfaceAPI:
				page := publicWebhooksPage{Webhooks: make([]publicWebhookView, 0, len(items))}
				for _, item := range items {
					page.Webhooks = append(page.Webhooks, publicWebhookViewOf(item))
				}
				return usecases.Reply[any]{Data: page, Summary: summary, Reference: reference}, nil
			default:
				views := make([]webhookView, 0, len(items))
				for _, item := range items {
					views = append(views, webhookViewOf(item))
				}
				return usecases.Reply[any]{Data: views, Summary: summary, Reference: reference}, nil
			}
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path:          uiPrefix + "/workspaces/{workspaceId}/settings/webhooks",
			DecodeRequest: func(request *http.Request) (json.RawMessage, error) { return webhookRouteInput(request) },
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path:          apiPrefix + "/workspaces/{workspaceId}/webhooks",
			DecodeRequest: func(request *http.Request) (json.RawMessage, error) { return webhookRouteInput(request) },
		}),
	)
	if err != nil {
		return nil, err
	}
	create, err := usecases.Define(
		webhookMeta(
			"webhook_create_v1", "Create workspace webhook",
			"Register an event webhook for the workspace with a designated delivery token. The signing secret is returned once.",
			"webhook.create", "Delete the webhook or rotate its signing secret if the returned secret was exposed.",
			usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryCredentials), identity.Permission("webhooks:create"),
		),
		func(ctx context.Context, ex usecases.Execution, input webhookCreateUseCaseInput) (usecases.Reply[any], error) {
			tokenID, err := identity.ParseAPITokenID(strings.TrimSpace(input.TokenID))
			if err != nil || tokenID == 0 {
				return usecases.Reply[any]{}, fmt.Errorf("%w: tokenId is invalid", usecases.ErrInvalidInput)
			}
			created, err := s.Create(ctx, ex.Actor, ex.WorkspaceID, CreateInput{
				Name: input.Name, URL: input.URL, Events: input.Events, TokenID: tokenID,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[any]{}, webhookUseCaseError(err)
			}
			created.Webhook.AuthorityStatus, _ = s.authorityStatus(ctx, ex.WorkspaceID, created.ID)
			reference := &usecases.Reference{Type: "webhook", ID: created.ID.String(), Title: created.Name, WorkspaceID: int64(ex.WorkspaceID)}
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[any]{
					Data: publicWebhookCreatedView{
						ID: created.ID.String(), WorkspaceID: created.WorkspaceID.String(),
						Name: created.Name, URL: created.URL, Events: created.Events,
						CreatedAt: created.CreatedAt.UTC().Format(time.RFC3339Nano), Secret: created.Secret,
					},
					Summary: "Created webhook " + created.Name + ".", Reference: reference,
				}, nil
			}
			return usecases.Reply[any]{
				Data:      webhookCreatedView{Webhook: webhookViewOf(created.Webhook), Secret: created.Secret},
				Summary:   "Created webhook " + created.Name + ".",
				Reference: reference,
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/{workspaceId}/settings/webhooks/create",
			SuccessStatus: http.StatusCreated,
			DecodeRequest: func(request *http.Request) (json.RawMessage, error) { return webhookRouteInput(request) },
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path:            apiPrefix + "/workspaces/{workspaceId}/webhooks",
			SuccessStatus:   http.StatusCreated,
			ResponseHeaders: map[string]string{"Cache-Control": "no-store"},
			DecodeRequest:   func(request *http.Request) (json.RawMessage, error) { return webhookRouteInput(request) },
		}),
		usecases.WithPropose(func(_ context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(webhookCreateUseCaseInput)
			sum := sha256.Sum256([]byte("create-webhook-v1"))
			return workspacetools.Proposal{
				TargetType: "webhook", TargetKey: int64(ex.WorkspaceID),
				TargetSummary:       "Create webhook " + strings.TrimSpace(input.Name),
				Consequences:        "Registers one webhook endpoint and generates a signing secret returned once at creation.",
				PreconditionHash:    hex.EncodeToString(sum[:]),
				PreconditionSummary: "The workspace must have room below the webhook limit and a configured encryption key.",
				Arguments:           webhookArguments(map[string]any{"name": input.Name, "url": input.URL, "events": input.Events, "tokenId": input.TokenID}),
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	remove, err := usecases.Define(
		webhookMeta(
			"webhook_delete_v1", "Delete workspace webhook",
			"Delete one workspace webhook registration and its delivery history.",
			"webhook.delete", "Recreate the webhook with the same endpoint and events; the deleted secret cannot be recovered.",
			usecases.RiskWrite, usecases.OrdinaryAction(), identity.Permission("webhooks:delete"), usecases.SurfaceAssistant,
		),
		func(ctx context.Context, ex usecases.Execution, input webhookDeleteUseCaseInput) (usecases.Reply[any], error) {
			if ex.Surface == usecases.SurfacePrivateUI && (input.Confirm == nil || !*input.Confirm) {
				return usecases.Reply[any]{}, fmt.Errorf("%w: confirmation is required to delete the webhook", usecases.ErrInvalidInput)
			}
			webhookID, err := ParseWebhookID(input.WebhookID)
			if err != nil {
				return usecases.Reply[any]{}, webhookUseCaseError(ErrNotFound)
			}
			if err := s.Delete(ctx, ex.Actor, ex.WorkspaceID, webhookID, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				if errors.Is(err, ErrNotFound) && ex.Surface == usecases.SurfaceAPI {
					if _, readErr := s.auth.AuthorizePrincipal(ctx, ex.Actor, ex.WorkspaceID, identity.WebhooksRead); readErr != nil {
						return usecases.Reply[any]{
							Data:      webhookDeletedView{Deleted: true},
							Summary:   "Deleted webhook " + webhookID.String() + ".",
							Reference: &usecases.Reference{Type: "webhook", ID: webhookID.String(), WorkspaceID: int64(ex.WorkspaceID)},
						}, nil
					}
				}
				return usecases.Reply[any]{}, webhookUseCaseError(err)
			}
			return usecases.Reply[any]{
				Data:      webhookDeletedView{Deleted: true},
				Summary:   "Deleted webhook " + webhookID.String() + ".",
				Reference: &usecases.Reference{Type: "webhook", ID: webhookID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/webhooks/{webhookId}/delete",
			DecodeRequest: func(request *http.Request) (json.RawMessage, error) {
				return webhookRouteInput(request, "webhookId")
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodDelete,
			Path:          apiPrefix + "/workspaces/{workspaceId}/webhooks/{webhookId}",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(request *http.Request) (json.RawMessage, error) {
				return webhookRouteInput(request, "webhookId")
			},
		}),
		usecases.WithPropose(func(_ context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(webhookDeleteUseCaseInput)
			webhookID, err := ParseWebhookID(input.WebhookID)
			if err != nil {
				return nil, fmt.Errorf("%w: webhookId is invalid", usecases.ErrInvalidInput)
			}
			sum := sha256.Sum256([]byte("delete-webhook-v1:" + webhookID.String()))
			return workspacetools.Proposal{
				TargetType: "webhook", TargetKey: int64(webhookID),
				TargetSummary:       "Delete webhook " + webhookID.String(),
				Consequences:        "Removes the webhook registration and its delivery history; later events are no longer delivered to it.",
				PreconditionHash:    hex.EncodeToString(sum[:]),
				PreconditionSummary: "The webhook must still belong to the workspace when the deletion executes.",
				Arguments:           webhookArguments(map[string]any{"webhookId": webhookID.String()}),
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	rotate, err := usecases.Define(
		webhookMeta(
			"webhook_secret_rotate_v1", "Rotate webhook signing secret",
			"Replace one workspace webhook's signing secret and return the new secret once.",
			"webhook.secret.rotate", "Rotate the secret again and update the receiver if the returned secret was exposed.",
			usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryCredentials), identity.Permission("webhooks:rotate"),
		),
		func(ctx context.Context, ex usecases.Execution, input webhookIDUseCaseInput) (usecases.Reply[any], error) {
			webhookID, err := ParseWebhookID(input.WebhookID)
			if err != nil {
				return usecases.Reply[any]{}, webhookUseCaseError(ErrNotFound)
			}
			secret, err := s.RotateSecret(ctx, ex.Actor, ex.WorkspaceID, webhookID, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[any]{}, webhookUseCaseError(err)
			}
			return usecases.Reply[any]{
				Data:      webhookSecretView{Secret: secret},
				Summary:   "Rotated webhook signing secret for " + webhookID.String() + ".",
				Reference: &usecases.Reference{Type: "webhook", ID: webhookID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/webhooks/{webhookId}/rotate",
			DecodeRequest: func(request *http.Request) (json.RawMessage, error) {
				return webhookRouteInput(request, "webhookId")
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path:            apiPrefix + "/workspaces/{workspaceId}/webhooks/{webhookId}/secret",
			ResponseHeaders: map[string]string{"Cache-Control": "no-store"},
			DecodeRequest: func(request *http.Request) (json.RawMessage, error) {
				return webhookRouteInput(request, "webhookId")
			},
		}),
		usecases.WithPropose(func(_ context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(webhookIDUseCaseInput)
			webhookID, err := ParseWebhookID(input.WebhookID)
			if err != nil {
				return nil, fmt.Errorf("%w: webhookId is invalid", usecases.ErrInvalidInput)
			}
			sum := sha256.Sum256([]byte("rotate-webhook-secret-v1:" + webhookID.String()))
			return workspacetools.Proposal{
				TargetType: "webhook", TargetKey: int64(webhookID),
				TargetSummary:       "Rotate signing secret for webhook " + webhookID.String(),
				Consequences:        "Invalidates the previous signing secret immediately; the new secret is returned once for receiver configuration.",
				PreconditionHash:    hex.EncodeToString(sum[:]),
				PreconditionSummary: "The webhook must still belong to the workspace when rotation executes.",
				Arguments:           webhookArguments(map[string]any{"webhookId": webhookID.String()}),
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	deliveries, err := usecases.Define(
		webhookMeta(
			"webhook_deliveries_list_v1", "List webhook deliveries",
			"List bounded delivery attempts for one workspace webhook. Payloads and secrets are never returned; unknown failure details are concealed.",
			"", "", usecases.RiskRead, usecases.OrdinaryAction(), identity.WebhooksRead, usecases.SurfaceAssistant,
		),
		func(ctx context.Context, ex usecases.Execution, input webhookIDUseCaseInput) (usecases.Reply[any], error) {
			webhookID, err := ParseWebhookID(input.WebhookID)
			if err != nil {
				return usecases.Reply[any]{}, webhookUseCaseError(ErrNotFound)
			}
			items, err := s.ListDeliveries(ctx, ex.Actor, ex.WorkspaceID, webhookID)
			if err != nil {
				return usecases.Reply[any]{}, webhookUseCaseError(err)
			}
			summary := fmt.Sprintf("Listed %d webhook delivery attempt(s).", len(items))
			reference := &usecases.Reference{Type: "webhook", ID: webhookID.String(), WorkspaceID: int64(ex.WorkspaceID)}
			switch ex.Surface {
			case usecases.SurfaceAPI:
				page := publicWebhookDeliveriesPage{Deliveries: make([]publicWebhookDeliveryView, 0, len(items))}
				for _, item := range items {
					view := publicWebhookDeliveryView{
						ID: item.ID.String(), WebhookID: item.WebhookID.String(), EventID: item.EventID.String(),
						EventType: item.EventType, AttemptCount: item.AttemptCount, Status: string(item.Status),
						LastStatusCode: item.LastStatusCode, LastError: deliveryErrorKey(item.LastError),
						CreatedAt: item.CreatedAt.UTC().Format(time.RFC3339Nano),
					}
					if item.NextAttemptAt != nil {
						view.NextAttemptAt = item.NextAttemptAt.UTC().Format(time.RFC3339Nano)
					}
					if item.DeliveredAt != nil {
						view.DeliveredAt = item.DeliveredAt.UTC().Format(time.RFC3339Nano)
					}
					page.Deliveries = append(page.Deliveries, view)
				}
				return usecases.Reply[any]{Data: page, Summary: summary, Reference: reference}, nil
			case usecases.SurfacePrivateUI:
				registered, err := s.List(ctx, ex.Actor, ex.WorkspaceID)
				if err != nil {
					return usecases.Reply[any]{}, webhookUseCaseError(err)
				}
				var selected *Webhook
				for index := range registered {
					if registered[index].ID == webhookID {
						selected = &registered[index]
						break
					}
				}
				if selected == nil {
					return usecases.Reply[any]{}, webhookUseCaseError(ErrNotFound)
				}
				entries := make([]webhookDeliveryItemView, 0, len(items))
				for _, item := range items {
					entry := webhookDeliveryItemView{
						ID: int64(item.ID), EventType: item.EventType, AttemptCount: item.AttemptCount,
						Status: string(item.Status), LastStatusCode: item.LastStatusCode,
						LastErrorKey: deliveryErrorKey(item.LastError),
						CreatedAt:    item.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
					}
					if item.DeliveredAt != nil {
						entry.DeliveredAt = item.DeliveredAt.Format("2006-01-02T15:04:05Z07:00")
					}
					entries = append(entries, entry)
				}
				return usecases.Reply[any]{
					Data: webhookDeliveriesContextView{
						WorkspaceID: int64(ex.WorkspaceID), WebhookID: webhookID.String(),
						WebhookName: selected.Name, Deliveries: entries,
					},
					Summary: summary, Reference: reference,
				}, nil
			default:
				views := make([]webhookDeliveryView, 0, len(items))
				for _, item := range items {
					views = append(views, webhookDeliveryViewOf(item))
				}
				return usecases.Reply[any]{
					Data:    webhookDeliveriesView{WebhookID: webhookID.String(), Deliveries: views},
					Summary: summary, Reference: reference,
				}, nil
			}
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/webhooks/{webhookId}/deliveries",
			DecodeRequest: func(request *http.Request) (json.RawMessage, error) {
				return webhookRouteInput(request, "webhookId")
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path: apiPrefix + "/workspaces/{workspaceId}/webhooks/{webhookId}/deliveries",
			DecodeRequest: func(request *http.Request) (json.RawMessage, error) {
				return webhookRouteInput(request, "webhookId")
			},
		}),
	)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{list, create, remove, rotate, deliveries}, nil
}
