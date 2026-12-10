package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/webhooks"
)

type webhookDeliveryService interface {
	List(context.Context, identity.Principal, identity.WorkspaceID) ([]webhooks.Webhook, error)
	ListDeliveries(context.Context, identity.Principal, identity.WorkspaceID, webhooks.WebhookID) ([]webhooks.Delivery, error)
}

// WithWebhooks enables the webhook delivery history read backed by the
// webhooks service. Without it the operation stays unavailable (404),
// matching the legacy page when no webhook service is composed.
func WithWebhooks(service webhookDeliveryService) Option {
	return func(h *Handler) { h.webhooks = service }
}

type webhookDeliveryJSON struct {
	ID             int64  `json:"id"`
	EventType      string `json:"eventType"`
	AttemptCount   int    `json:"attemptCount"`
	Status         string `json:"status"`
	LastStatusCode int    `json:"lastStatusCode,omitzero"`
	LastErrorKey   string `json:"lastErrorKey,omitempty"`
	CreatedAt      string `json:"createdAt"`
	DeliveredAt    string `json:"deliveredAt,omitempty"`
}

type webhookDeliveriesContextJSON struct {
	WorkspaceID int64                 `json:"workspaceId"`
	WebhookID   string                `json:"webhookId"`
	WebhookName string                `json:"webhookName"`
	Deliveries  []webhookDeliveryJSON `json:"deliveries"`
}

// deliveryErrorKey mirrors the legacy concealment: only known failure codes
// leave Go; anything else collapses to "unknown". Payloads never leave the
// webhooks service.
func deliveryErrorKey(message string) string {
	switch message {
	case "":
		return ""
	case "authorization-unavailable", "secret-unavailable", "request-invalid", "network-error", "remote-status", "worker-exhausted":
		return message
	default:
		return "unknown"
	}
}

// webhookDeliveries serves one webhook's delivery history, mirroring the
// legacy page: webhooks:read required, missing or malformed webhook is 404.
func (h *Handler) webhookDeliveries(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	parsedWorkspace, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsedWorkspace <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return
	}
	workspaceID := identity.WorkspaceID(parsedWorkspace)
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.WebhooksRead)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "webhook-deliveries-denied", "The requested workspace is not available.", requestID(r))
		return
	}
	webhookID := webhooks.ParseWebhookIDOrZero(r.PathValue("webhookId"))
	registered, err := h.webhooks.List(r.Context(), principal, workspaceID)
	if err != nil {
		writeWebhookDeliveriesProblem(w, r, err)
		return
	}
	var selected *webhooks.Webhook
	for i := range registered {
		if registered[i].ID == webhookID {
			selected = &registered[i]
			break
		}
	}
	if selected == nil {
		writeProblem(w, http.StatusNotFound, "webhook-not-found", "The requested webhook was not found.", requestID(r))
		return
	}
	deliveries, err := h.webhooks.ListDeliveries(r.Context(), principal, workspaceID, selected.ID)
	if err != nil {
		writeWebhookDeliveriesProblem(w, r, err)
		return
	}
	result := webhookDeliveriesContextJSON{
		WorkspaceID: parsedWorkspace, WebhookID: webhookID.String(), WebhookName: selected.Name,
		Deliveries: make([]webhookDeliveryJSON, 0, len(deliveries)),
	}
	for _, delivery := range deliveries {
		entry := webhookDeliveryJSON{
			ID: int64(delivery.ID), EventType: delivery.EventType, AttemptCount: delivery.AttemptCount,
			Status: string(delivery.Status), LastStatusCode: delivery.LastStatusCode,
			LastErrorKey: deliveryErrorKey(delivery.LastError),
			CreatedAt:    delivery.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		}
		if delivery.DeliveredAt != nil {
			entry.DeliveredAt = delivery.DeliveredAt.Format("2006-01-02T15:04:05Z07:00")
		}
		result.Deliveries = append(result.Deliveries, entry)
	}
	writeJSON(w, http.StatusOK, result)
}

func writeWebhookDeliveriesProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, webhooks.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "webhook-not-found", "The requested webhook was not found.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "webhook-deliveries-denied", "The requested workspace is not available.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "webhook-deliveries-failed", "Webhook delivery history could not be loaded.", requestID(r))
	}
}
