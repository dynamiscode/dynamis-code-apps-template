package uiapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type notificationJSON struct {
	ID               string     `json:"id"`
	WorkspaceID      int64      `json:"workspaceId"`
	NotificationType string     `json:"notificationType"`
	Title            string     `json:"title"`
	Body             string     `json:"body"`
	CreatedAt        time.Time  `json:"createdAt"`
	ReadAt           *time.Time `json:"readAt"`
	Read             bool       `json:"read"`
}

// listNotifications serves the caller's own inbox, newest first. The read
// state filter (all|unread|read) and 1-based pagination run over the visible
// set the identity service returns (public-intake rows the caller can no
// longer read never appear), matching the legacy page's 100-row window.
func (h *Handler) listNotifications(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	filter := r.URL.Query().Get("filter")
	if filter == "" {
		filter = "all"
	}
	switch filter {
	case "all", "unread", "read":
	default:
		writeProblem(w, http.StatusUnprocessableEntity, "notification-filter-invalid", "The notification filter is invalid.", requestID(r))
		return
	}
	page := queryInt(r.URL.Query().Get("page"), 1)
	pageSize := queryInt(r.URL.Query().Get("pageSize"), 20)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	items, err := h.identity.ListNotifications(r.Context(), session.UserID, 0, true, 100)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "notifications-failed", "Unable to load notifications.", requestID(r))
		return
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
	listed := make([]notificationJSON, 0, end-start)
	for _, item := range filtered[start:end] {
		listed = append(listed, notificationJSON{
			ID: item.ID.String(), WorkspaceID: int64(item.WorkspaceID),
			NotificationType: item.NotificationType, Title: item.Title, Body: item.Body,
			CreatedAt: item.CreatedAt, ReadAt: item.ReadAt, Read: item.ReadAt != nil,
		})
	}
	writeJSON(w, http.StatusOK, struct {
		Notifications []notificationJSON `json:"notifications"`
		Total         int                `json:"total"`
		UnreadCount   int                `json:"unreadCount"`
		Page          int                `json:"page"`
		PageSize      int                `json:"pageSize"`
		TotalPages    int                `json:"totalPages"`
		Filter        string             `json:"filter"`
	}{listed, total, unreadCount, page, pageSize, totalPages, filter})
}

func queryInt(raw string, fallback int) int {
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}

// markNotificationRead marks one of the caller's notifications read through
// the existing identity service. Session + CSRF required; the service makes
// repeats idempotent and conceals unknown or foreign ids as ErrForbidden,
// surfaced here as one 403.
func (h *Handler) markNotificationRead(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if err := h.identity.MarkNotificationRead(r.Context(), session.UserID, r.PathValue("notificationId"), audit); err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusForbidden, "notification-forbidden", "This notification is not available.", requestID(r))
			return
		}
		writeProblem(w, http.StatusInternalServerError, "notifications-failed", "Unable to mark notification as read.", requestID(r))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
