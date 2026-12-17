package uiapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type auditHistoryEventJSON struct {
	CreatedAt            string `json:"createdAt"`
	EventType            string `json:"eventType"`
	ActorUserID          int64  `json:"actorUserId"`
	ActorEmail           string `json:"actorEmail"`
	AuthMethod           string `json:"authMethod"`
	Action               string `json:"action"`
	Outcome              string `json:"outcome"`
	TargetType           string `json:"targetType"`
	TargetLabel          string `json:"targetLabel"`
	CategoryName         string `json:"categoryName"`
	CategoryPreviousName string `json:"categoryPreviousName"`
	CategoryNewName      string `json:"categoryNewName"`
	AIAction             bool   `json:"aiAction"`
	Operation            string `json:"operation"`
	ApprovalDecision     string `json:"approvalDecision"`
	ActionMode           string `json:"actionMode"`
	ExceptionUsed        bool   `json:"exceptionUsed"`
}

type auditHistoryContextJSON struct {
	WorkspaceID int64                   `json:"workspaceId"`
	Events      []auditHistoryEventJSON `json:"events"`
}

func parseAuditWorkspaceID(w http.ResponseWriter, r *http.Request) (identity.WorkspaceID, bool) {
	parsed, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return 0, false
	}
	return identity.WorkspaceID(parsed), true
}

// workspaceAuditHistory serves the read-only audit history. The gate mirrors
// the legacy page exactly: audit:read is required (403 for a member without
// it, 404 concealing the workspace otherwise), and the identity service
// rechecks it while projecting the bounded, redacted history. Actor emails
// name actors only when the caller can also read members; a caller without
// member access gets no actor identity, as on the legacy page.
func (h *Handler) workspaceAuditHistory(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseAuditWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.AuditRead)
	if err != nil {
		status, code := http.StatusNotFound, "audit-history-not-found"
		if h.workspaceExportIsMember(r, session.UserID, workspaceID) {
			status, code = http.StatusForbidden, "audit-history-denied"
		}
		writeProblem(w, status, code, "The requested audit history is not available.", requestID(r))
		return
	}
	history, err := h.identity.ListAuditHistory(r.Context(), principal, workspaceID)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusForbidden, "audit-history-denied", "The requested audit history is not available.", requestID(r))
			return
		}
		writeProblem(w, http.StatusInternalServerError, "audit-history-failed", "Unable to load the audit history.", requestID(r))
		return
	}
	// Emails name actors in history rows only, so the member lookup is
	// skipped for an empty history, exactly as the legacy page does.
	emails := map[identity.UserID]string{}
	if len(history) > 0 {
		if members, err := h.identity.ListMembers(r.Context(), principal); err == nil {
			for _, member := range members {
				emails[member.UserID] = member.Email
			}
		}
	}
	events := make([]auditHistoryEventJSON, 0, len(history))
	for _, entry := range history {
		events = append(events, auditHistoryEventJSON{
			CreatedAt:            entry.CreatedAt.Format(time.RFC3339Nano),
			EventType:            entry.EventType,
			ActorUserID:          int64(entry.ActorUserID),
			ActorEmail:           emails[entry.ActorUserID],
			AuthMethod:           entry.AuthMethod,
			Action:               entry.Action,
			Outcome:              entry.Outcome,
			TargetType:           entry.TargetType,
			TargetLabel:          entry.TargetLabel,
			CategoryName:         entry.CategoryName,
			CategoryPreviousName: entry.CategoryPreviousName,
			CategoryNewName:      entry.CategoryNewName,
			AIAction:             entry.AIAction,
			Operation:            entry.Operation,
			ApprovalDecision:     entry.ApprovalDecision,
			ActionMode:           entry.ActionMode,
			ExceptionUsed:        entry.ExceptionUsed,
		})
	}
	writeJSON(w, http.StatusOK, auditHistoryContextJSON{WorkspaceID: int64(workspaceID), Events: events})
}
