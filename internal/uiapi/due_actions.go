package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// Due-action queue contract (DCS-420): the browser returns only to
// /workspaces/$workspaceId/engagements/actions. Go owns the read via
// GET /_internal/ui/v1/workspaces/{workspaceId}/engagements/actions
// (filter overdue|today|upcoming|undated|completed, empty = urgent
// overdue+today; owner member id or unassigned; page, fixed limit 20
// as on the legacy page) and the session + CSRF mutations
// POST .../engagements/actions/{complete|reschedule|reopen} through the
// existing engagement service, which re-authorizes engagements:update
// and compares the expected action version in its own transaction. A
// stale version is a 409 and nothing persists; an invalid reschedule
// date is a 422. The engagements:read gate mirrors the legacy page:
// members without it get the due-actions-denied problem, non-members
// conceal as 404. Per-entry canUpdate mirrors the legacy
// AuthorizeClientEngagementUpdate fact.

type dueActionEntryJSON struct {
	ClientID       string `json:"clientId"`
	ClientName     string `json:"clientName"`
	EngagementID   string `json:"engagementId"`
	EngagementName string `json:"engagementName"`
	StageID        string `json:"stageId"`
	StageName      string `json:"stageName"`
	ActionText     string `json:"actionText"`
	DueDate        string `json:"dueDate"`
	OwnerID        string `json:"ownerId"`
	OwnerEmail     string `json:"ownerEmail"`
	Version        int64  `json:"version"`
	HistoryID      int64  `json:"historyId"`
	CompletedAt    string `json:"completedAt"`
	CanUpdate      bool   `json:"canUpdate"`
}

type dueActionMemberJSON struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type dueQueueItemJSON struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Href  string `json:"href"`
}

type dueQueueBookingsService interface {
	QueueBookings(context.Context, identity.Principal, identity.WorkspaceID, time.Time) ([]engagement.QueueItem, error)
}

type dueActionsContextJSON struct {
	WorkspaceID           int64                 `json:"workspaceId"`
	Filter                string                `json:"filter"`
	Owner                 string                `json:"owner"`
	Page                  int                   `json:"page"`
	HasMore               bool                  `json:"hasMore"`
	Entries               []dueActionEntryJSON  `json:"entries"`
	Members               []dueActionMemberJSON `json:"members"`
	ReviewCases           []dueQueueItemJSON    `json:"reviewCases"`
	Bookings              []dueQueueItemJSON    `json:"bookings"`
	WorkItemLabelSingular string                `json:"workItemLabelSingular,omitempty"`
	WorkItemLabelPlural   string                `json:"workItemLabelPlural,omitempty"`
}

type dueActionMutationRequest struct {
	EngagementID string  `json:"engagementId"`
	Version      int64   `json:"version"`
	DueDate      *string `json:"dueDate"`
	HistoryID    int64   `json:"historyId"`
}

type dueActionMutationResultJSON struct {
	EngagementID string `json:"engagementId"`
	Operation    string `json:"operation"`
	Saved        bool   `json:"saved"`
}

func (h *Handler) dueActionsActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, "engagements:read")
	if err != nil {
		status, code := http.StatusForbidden, "due-actions-denied"
		if !h.workspaceExportIsMember(r, session.UserID, workspaceID) {
			status, code = http.StatusNotFound, "due-actions-not-found"
		}
		writeProblem(w, status, code, "The requested due-action queue is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

func (h *Handler) dueActionsProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, engagement.ErrStaleNextAction):
		writeProblem(w, http.StatusConflict, "due-actions-stale", "This action has changed or is no longer available. Review the current queue and try again.", requestID(r))
	case errors.Is(err, engagement.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "due-actions-invalid-date", "Enter a valid due date.", requestID(r))
	case errors.Is(err, engagement.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "due-actions-not-found", "The requested action is not available.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "due-actions-denied", "The requested due-action queue action is not available.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "due-actions-failed", "Unable to complete the due-action request.", requestID(r))
	}
}

func (h *Handler) dueActionsContext(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.dueActionsActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	query := r.URL.Query()
	fail := func() {
		writeProblem(w, http.StatusBadRequest, "invalid-due-actions-query", "The due-action queue selection is invalid.", requestID(r))
	}
	filter := engagement.ActionQueueFilter(query.Get("filter"))
	switch filter {
	case engagement.ActionQueueUrgent, engagement.ActionQueueOverdue, engagement.ActionQueueToday,
		engagement.ActionQueueUpcoming, engagement.ActionQueueUndated, engagement.ActionQueueCompleted:
	default:
		fail()
		return
	}
	page := 1
	if query.Get("page") != "" {
		var err error
		if page, err = strconv.Atoi(query.Get("page")); err != nil || page < 1 || page > 1000000 {
			fail()
			return
		}
	}
	owner := query.Get("owner")
	options := engagement.ActionQueueOptions{Filter: filter, Page: page, Limit: 20}
	if owner != "" {
		var id identity.UserID
		if owner != "unassigned" {
			var err error
			if id, err = identity.ParseUserID(owner); err != nil || id == 0 {
				fail()
				return
			}
		}
		options.OwnerID = &id
	}
	ctx := r.Context()
	items, err := h.home.ListActionQueue(ctx, principal, workspaceID, options)
	if err != nil {
		if errors.Is(err, engagement.ErrInvalidInput) {
			fail()
			return
		}
		h.dueActionsProblem(w, r, err)
		return
	}
	stages, err := h.home.ListStages(ctx, principal, workspaceID)
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		h.dueActionsProblem(w, r, err)
		return
	}
	stageNames := map[engagement.StageID]string{}
	for _, stage := range stages {
		stageNames[stage.ID] = stage.Name
	}
	membersList, err := h.identity.ListMembers(ctx, principal)
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		h.dueActionsProblem(w, r, err)
		return
	}
	members := []dueActionMemberJSON{}
	for _, member := range membersList {
		members = append(members, dueActionMemberJSON{ID: member.UserID.String(), Email: member.Email})
	}
	entries := []dueActionEntryJSON{}
	for _, item := range items.Entries {
		ownerID := ""
		if item.Action.OwnerID != 0 {
			ownerID = item.Action.OwnerID.String()
		}
		clientID := ""
		if item.ClientID != 0 {
			clientID = item.ClientID.String()
		}
		entries = append(entries, dueActionEntryJSON{
			ClientID: clientID, ClientName: item.ClientName,
			EngagementID: item.EngagementID.String(), EngagementName: item.EngagementName,
			StageID: item.StageID.String(), StageName: stageNames[item.StageID],
			ActionText: item.Action.Text, DueDate: item.Action.DueDate,
			OwnerID: ownerID, OwnerEmail: item.OwnerEmail,
			Version: item.Action.Version, HistoryID: item.HistoryID, CompletedAt: item.CompletedAt,
			CanUpdate: h.home.AuthorizeClientEngagementUpdate(ctx, principal, workspaceID, item.ClientID, item.EngagementID) == nil,
		})
	}
	labels := engagement.Labels{}
	if loaded, labelErr := h.workItemLabels(ctx, principal, workspaceID); labelErr == nil {
		labels = loaded
	} else if !errors.Is(labelErr, identity.ErrForbidden) {
		h.dueActionsProblem(w, r, labelErr)
		return
	}
	var reviewCases, bookings []dueQueueItemJSON
	base := "/workspaces/" + strconv.FormatInt(int64(workspaceID), 10)
	if h.clientDetail != nil {
		for casePage := 1; ; casePage++ {
			cases, caseErr := h.clientDetail.ListReviewCases(ctx, principal, workspaceID, 0, 0, false, 100, casePage)
			if errors.Is(caseErr, identity.ErrForbidden) {
				reviewCases = nil
				break
			}
			if caseErr != nil {
				h.dueActionsProblem(w, r, caseErr)
				return
			}
			if reviewCases == nil {
				reviewCases = []dueQueueItemJSON{}
			}
			for _, item := range cases {
				reviewCases = append(reviewCases, dueQueueItemJSON{ID: item.ID.String(), Title: item.Reason + " · " + item.ClientName, Href: base + "/review-cases/" + item.ID.String() + "?clientId=" + item.ClientID.String()})
			}
			if len(cases) < 100 {
				break
			}
		}
	}
	if service, ok := h.schedulingClients.(dueQueueBookingsService); ok {
		result, bookingErr := service.QueueBookings(ctx, principal, workspaceID, time.Now())
		if bookingErr != nil && !errors.Is(bookingErr, identity.ErrForbidden) {
			h.dueActionsProblem(w, r, bookingErr)
			return
		}
		if bookingErr == nil {
			bookings = []dueQueueItemJSON{}
		}
		for _, item := range result {
			bookings = append(bookings, dueQueueItemJSON{ID: item.ID, Title: item.Title, Href: base + "/scheduling?booking=" + item.ID})
		}
	}
	writeJSON(w, http.StatusOK, dueActionsContextJSON{
		WorkspaceID: int64(workspaceID), Filter: string(filter), Owner: owner,
		Page: page, HasMore: items.HasMore, Entries: entries, Members: members,
		ReviewCases: reviewCases, Bookings: bookings,
		WorkItemLabelSingular: labels.Singular, WorkItemLabelPlural: labels.Plural,
	})
}

func (h *Handler) dueActionRecovery(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.dueActionsActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	item, err := h.home.Get(r.Context(), principal, workspaceID, engagement.ParseID(r.PathValue("engagementId")))
	if err != nil {
		h.dueActionsProblem(w, r, err)
		return
	}
	if err = h.home.AuthorizeClientEngagementUpdate(r.Context(), principal, workspaceID, item.ClientID, item.ID); err != nil {
		h.dueActionsProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		EngagementID string `json:"engagementId"`
		Name         string `json:"name"`
		ActionText   string `json:"actionText"`
		DueDate      string `json:"dueDate"`
		Version      int64  `json:"version"`
	}{
		EngagementID: item.ID.String(), Name: item.Name,
		ActionText: item.NextAction.Text, DueDate: item.NextAction.DueDate, Version: item.NextAction.Version,
	})
}

func (h *Handler) dueActionMutation(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, ok := h.dueActionsActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	operation := r.PathValue("operation")
	if operation != "complete" && operation != "reschedule" && operation != "reopen" {
		writeProblem(w, http.StatusNotFound, "due-actions-not-found", "The requested action is not available.", requestID(r))
		return
	}
	var input dueActionMutationRequest
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	engagementID := engagement.ParseID(input.EngagementID)
	if engagementID <= 0 || input.Version < 1 {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	if operation == "reschedule" && input.DueDate == nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	if operation == "reopen" && input.HistoryID < 1 {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	ctx := r.Context()
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	var err error
	switch operation {
	case "complete":
		err = h.home.CompleteNextAction(ctx, principal, workspaceID, engagementID, input.Version, audit)
	case "reschedule":
		err = h.home.RescheduleNextAction(ctx, principal, workspaceID, engagementID, input.Version, *input.DueDate, audit)
	case "reopen":
		err = h.home.ReopenNextAction(ctx, principal, workspaceID, engagementID, input.HistoryID, input.Version, audit)
	}
	if err != nil {
		h.dueActionsProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, dueActionMutationResultJSON{
		EngagementID: engagementID.String(), Operation: operation, Saved: true,
	})
}
