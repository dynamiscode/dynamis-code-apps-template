package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type notificationView struct {
	ID               string     `json:"id"`
	WorkspaceID      int64      `json:"workspaceId"`
	NotificationType string     `json:"notificationType"`
	Title            string     `json:"title"`
	Body             string     `json:"body"`
	CreatedAt        time.Time  `json:"createdAt"`
	ReadAt           *time.Time `json:"readAt"`
	Read             bool       `json:"read"`
}

type notificationsListInput struct {
	Filter   string `json:"filter,omitempty"`
	Page     int    `json:"page,omitempty"`
	PageSize int    `json:"pageSize,omitempty"`
}

type notificationsListView struct {
	Notifications []notificationView `json:"notifications"`
	Total         int                `json:"total"`
	UnreadCount   int                `json:"unreadCount"`
	Page          int                `json:"page"`
	PageSize      int                `json:"pageSize"`
	TotalPages    int                `json:"totalPages"`
	Filter        string             `json:"filter"`
}

type notificationMarkReadInput struct {
	NotificationID string `json:"notificationId"`
}

type notificationMarkReadView struct {
	NotificationID string `json:"notificationId"`
	Read           bool   `json:"read"`
}

func queryInt(raw string, fallback int) int {
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}

func notificationsListRoute(request *http.Request) (json.RawMessage, error) {
	query := request.URL.Query()
	return json.Marshal(map[string]any{
		"filter":   query.Get("filter"),
		"page":     queryInt(query.Get("page"), 1),
		"pageSize": queryInt(query.Get("pageSize"), 20),
	})
}

func notificationMarkReadRoute(request *http.Request) (json.RawMessage, error) {
	return json.Marshal(map[string]string{"notificationId": request.PathValue("notificationId")})
}

// UseCases registers the caller's notification inbox and read-state actions.
// The SSE stream transport is intentionally left to its transport handler.
func UseCases(identityService *identity.Service) ([]*usecases.Descriptor, error) {
	if identityService == nil {
		return nil, errors.New("notification use cases require the identity service")
	}
	listMeta := usecases.Meta{
		ID: "notifications_list_v1", Version: "v1", Title: "List notifications",
		Description: "List the caller's own notifications, newest first, with unread/read filtering and pagination.",
		Permissions: []identity.Permission{identity.WorkspaceRead}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(), Scope: usecases.ScopeSelf,
		SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfacePrivateUI},
	}
	list, err := usecases.Define(listMeta, func(ctx context.Context, ex usecases.Execution, input notificationsListInput) (usecases.Reply[notificationsListView], error) {
		filter := input.Filter
		if filter == "" {
			filter = "all"
		}
		switch filter {
		case "all", "unread", "read":
		default:
			return usecases.Reply[notificationsListView]{}, fmt.Errorf("%w: filter must be all, unread, or read", usecases.ErrInvalidInput)
		}
		page, pageSize := input.Page, input.PageSize
		if page < 1 {
			page = 1
		}
		if pageSize < 1 {
			pageSize = 20
		}
		if pageSize > 100 {
			pageSize = 100
		}
		items, err := identityService.ListNotifications(ctx, ex.Actor.UserID, 0, true, 100)
		if err != nil {
			return usecases.Reply[notificationsListView]{}, err
		}
		unreadCount := 0
		filtered := make([]identity.Notification, 0, len(items))
		for _, item := range items {
			if item.ReadAt == nil {
				unreadCount++
			}
			switch filter {
			case "all":
				filtered = append(filtered, item)
			case "unread":
				if item.ReadAt == nil {
					filtered = append(filtered, item)
				}
			case "read":
				if item.ReadAt != nil {
					filtered = append(filtered, item)
				}
			}
		}
		total := len(filtered)
		totalPages := 0
		if total > 0 {
			totalPages = (total + pageSize - 1) / pageSize
			if page > totalPages {
				page = totalPages
			}
		}
		start := (page - 1) * pageSize
		end := start + pageSize
		if start > total {
			start = total
		}
		if end > total {
			end = total
		}
		listed := make([]notificationView, 0, end-start)
		for _, item := range filtered[start:end] {
			listed = append(listed, notificationView{
				ID: item.ID.String(), WorkspaceID: int64(item.WorkspaceID),
				NotificationType: item.NotificationType, Title: item.Title, Body: item.Body,
				CreatedAt: item.CreatedAt, ReadAt: item.ReadAt, Read: item.ReadAt != nil,
			})
		}
		return usecases.Reply[notificationsListView]{
			Data: notificationsListView{
				Notifications: listed, Total: total, UnreadCount: unreadCount,
				Page: page, PageSize: pageSize, TotalPages: totalPages, Filter: filter,
			},
			Summary: fmt.Sprintf("Listed %d notification(s) with %d unread.", len(listed), unreadCount),
		}, nil
	},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path:          "/_internal/ui/v1/notifications",
			DecodeRequest: notificationsListRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	markReadMeta := usecases.Meta{
		ID: "notification_mark_read_v1", Version: "v1", Title: "Mark notification read",
		Description: "Mark one of the caller's notifications as read. Repeating the action is idempotent.",
		Permissions: []identity.Permission{identity.WorkspaceRead}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskWrite, Classification: usecases.OrdinaryAction(), Scope: usecases.ScopeSelf,
		AuditAction: "notification.read", Recovery: "Marking a notification read cannot be undone; the notification remains in the inbox.",
		Idempotent:        true,
		SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfacePrivateUI},
	}
	markRead, err := usecases.Define(markReadMeta, func(ctx context.Context, ex usecases.Execution, input notificationMarkReadInput) (usecases.Reply[notificationMarkReadView], error) {
		if input.NotificationID == "" {
			return usecases.Reply[notificationMarkReadView]{}, fmt.Errorf("%w: notificationId is required", usecases.ErrInvalidInput)
		}
		err := identityService.MarkNotificationRead(ctx, ex.Actor.UserID, input.NotificationID, identity.AuditContext{RequestID: ex.RequestID})
		if err != nil {
			if errors.Is(err, identity.ErrForbidden) {
				return usecases.Reply[notificationMarkReadView]{}, fmt.Errorf("%w: notification is not available", identity.ErrForbidden)
			}
			return usecases.Reply[notificationMarkReadView]{}, err
		}
		return usecases.Reply[notificationMarkReadView]{
			Data:      notificationMarkReadView{NotificationID: input.NotificationID, Read: true},
			Summary:   "Marked the notification as read.",
			Reference: &usecases.Reference{Type: "notification", ID: input.NotificationID},
		}, nil
	},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          "/_internal/ui/v1/notifications/{notificationId}/read",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: notificationMarkReadRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{list, markRead}, nil
}
