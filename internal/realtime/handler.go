package realtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/telemetry"
)

type Handler struct {
	identity *identity.Service
	cfg      config.HTTP
	mu       sync.Mutex
	total    int
	users    map[identity.UserID]int
}

func New(identityService *identity.Service, cfg config.HTTP) *Handler {
	return &Handler{identity: identityService, cfg: cfg, users: make(map[identity.UserID]int)}
}

func (h *Handler) session(r *http.Request) (identity.Session, bool) {
	cookies := r.Cookies()
	if strings.HasPrefix(r.URL.Path, "/_internal/ui/v1/") && (len(cookies) != 1 || cookies[0].Name != "session") {
		return identity.Session{}, false
	}
	if !strings.HasPrefix(r.URL.Path, "/_internal/ui/v1/") {
		csrf, err := r.Cookie("csrf")
		if err != nil || csrf.Value == "" {
			return identity.Session{}, false
		}
	}
	cookie, err := r.Cookie("session")
	if err != nil || cookie.Value == "" {
		return identity.Session{}, false
	}
	session, err := h.identity.AuthenticateSession(r.Context(), cookie.Value)
	return session, err == nil
}

func streamError(w http.ResponseWriter, r *http.Request, status int, code string) {
	if !strings.HasPrefix(r.URL.Path, "/_internal/ui/v1/") {
		http.Error(w, http.StatusText(status), status)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	httpapi.WriteProblem(w, httpapi.WithRequestID(r, w.Header().Get("X-Request-ID")), status, code, http.StatusText(status))
}

func (h *Handler) sessionFailure(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/_internal/ui/v1/") {
		streamError(w, r, http.StatusUnauthorized, "session-invalid")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *Handler) Notifications(w http.ResponseWriter, r *http.Request) {
	session, ok := h.session(r)
	if !ok {
		h.sessionFailure(w, r)
		return
	}
	cursor := r.Header.Get("Last-Event-ID")
	if cursor == "" {
		if values, present := r.URL.Query()["after"]; present {
			if len(values) == 1 {
				cursor = values[0]
			} else {
				cursor = "invalid"
			}
		} else {
			existing, err := h.identity.ListNotifications(r.Context(), session.UserID, 0, true, 1)
			if err != nil {
				streamError(w, r, http.StatusInternalServerError, "internal-error")
				return
			}
			if len(existing) == 1 {
				cursor = existing[0].ID.String()
			}
		}
	}
	h.stream(w, r, session.UserID, cursor, func(cursor string) (string, bool) {
		current, ok := h.session(r)
		if !ok || current.UserID != session.UserID {
			return cursor, false
		}
		items, err := h.identity.NotificationsAfter(r.Context(), session.UserID, cursor, 100)
		if errors.Is(err, identity.ErrInvalidNotification) {
			latest, err := h.identity.ListNotifications(r.Context(), session.UserID, 0, true, 1)
			if err != nil {
				return cursor, false
			}
			cursor = ""
			if len(latest) == 1 {
				cursor = latest[0].ID.String()
				_, _ = fmt.Fprintf(w, "id: %s\n", cursor)
			}
			_, _ = fmt.Fprint(w, "event: resync\ndata: {\"reason\":\"cursor\"}\n\n")
			return cursor, true
		}
		if err != nil {
			return cursor, false
		}
		for _, item := range items {
			data, err := json.Marshal(struct {
				ID        string    `json:"id"`
				Type      string    `json:"type"`
				Title     string    `json:"title"`
				Body      string    `json:"body"`
				CreatedAt time.Time `json:"createdAt"`
			}{item.ID.String(), item.NotificationType, item.Title, item.Body, item.CreatedAt.UTC()})
			if err != nil {
				return cursor, false
			}
			_, _ = fmt.Fprintf(w, "id: %s\nevent: notification.created\ndata: %s\n\n", item.ID.String(), data)
			cursor = item.ID.String()
		}
		return cursor, true
	})
}

func (h *Handler) stream(w http.ResponseWriter, r *http.Request, user identity.UserID, cursor string, send func(string) (string, bool)) {
	h.mu.Lock()
	if h.total >= h.cfg.SSEMaxConnections || h.users[user] >= h.cfg.SSEMaxPerUser {
		h.mu.Unlock()
		telemetry.RecordStream(r.Context(), 0, true)
		w.Header().Set("Retry-After", "30")
		if strings.HasPrefix(r.URL.Path, "/_internal/ui/v1/") {
			streamError(w, r, http.StatusTooManyRequests, "stream-limit")
		} else {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = fmt.Fprint(w, `{"type":"urn:dynamis-code:problem:stream-limit","title":"Too Many Requests","status":429,"code":"stream-limit"}`)
		}
		return
	}
	h.total++
	h.users[user]++
	h.mu.Unlock()
	telemetry.RecordStream(r.Context(), 1, false)
	defer func() {
		h.mu.Lock()
		h.total--
		h.users[user]--
		if h.users[user] == 0 {
			delete(h.users, user)
		}
		h.mu.Unlock()
		telemetry.RecordStream(r.Context(), -1, false)
	}()
	flusher, ok := w.(http.Flusher)
	if !ok {
		streamError(w, r, http.StatusInternalServerError, "internal-error")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	if strings.HasPrefix(r.URL.Path, "/_internal/ui/v1/") {
		w.Header().Set("Cache-Control", "private, no-store")
	} else {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	cursor, ok = send(cursor)
	if !ok {
		return
	}
	flusher.Flush()
	poll, heartbeat, lifetime := time.NewTicker(h.cfg.SSEPollInterval), time.NewTicker(h.cfg.SSEHeartbeat), time.NewTimer(h.cfg.SSEMaxLifetime)
	defer poll.Stop()
	defer heartbeat.Stop()
	defer lifetime.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-lifetime.C:
			_, _ = fmt.Fprint(w, "event: close\ndata: {\"reason\":\"lifetime\"}\n\n")
			flusher.Flush()
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
		case <-poll.C:
			cursor, ok = send(cursor)
			if !ok {
				return
			}
			flusher.Flush()
		}
	}
}
