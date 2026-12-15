package uiapi

import (
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// Engagement board contract (DCS-419): the browser returns only to
// /workspaces/$workspaceId/engagements/board. Go owns the read via
// GET /_internal/ui/v1/workspaces/{workspaceId}/engagements/board?kind=
// (open|won|lost, default open; stage groups with totals, move targets =
// all non-archived stages, per-item canUpdate from
// AuthorizeClientEngagementUpdate) and the session + CSRF move via
// POST .../engagements/board/move {engagementId, stageId, expectedStageId}
// through the existing engagement service Move, which re-authorizes
// engagements:update Go-side in its own transaction. A stale
// expectedStageId (the engagement was already moved) is a 409 and nothing
// persists. The engagements:read gate mirrors the legacy board: members
// without it get the board-denied problem, non-members conceal as 404.

type engagementBoardStageJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Archived bool   `json:"archived"`
}

type engagementBoardItemJSON struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ClientID   string `json:"clientId"`
	ClientName string `json:"clientName"`
	StageID    string `json:"stageId"`
	CanUpdate  bool   `json:"canUpdate"`
}

type engagementBoardColumnJSON struct {
	Stage       engagementBoardStageJSON  `json:"stage"`
	Engagements []engagementBoardItemJSON `json:"engagements"`
	Total       int                       `json:"total"`
}

type engagementBoardContextJSON struct {
	WorkspaceID           int64                       `json:"workspaceId"`
	Kind                  string                      `json:"kind"`
	Columns               []engagementBoardColumnJSON `json:"columns"`
	MoveTargets           []engagementBoardStageJSON  `json:"moveTargets"`
	WorkItemLabelSingular string                      `json:"workItemLabelSingular,omitempty"`
	WorkItemLabelPlural   string                      `json:"workItemLabelPlural,omitempty"`
}

type engagementBoardMoveRequest struct {
	EngagementID    string `json:"engagementId"`
	StageID         string `json:"stageId"`
	ExpectedStageID string `json:"expectedStageId"`
}

type engagementBoardMoveResultJSON struct {
	EngagementID string `json:"engagementId"`
	StageID      string `json:"stageId"`
	Saved        bool   `json:"saved"`
}

func (h *Handler) engagementBoardActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, "engagements:read")
	if err != nil {
		status, code := http.StatusForbidden, "engagement-board-denied"
		if !h.workspaceExportIsMember(r, session.UserID, workspaceID) {
			status, code = http.StatusNotFound, "engagement-board-not-found"
		}
		writeProblem(w, status, code, "The requested engagement board is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

func (h *Handler) engagementBoardProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, engagement.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "engagement-board-not-found", "The requested engagement is not available.", requestID(r))
	case errors.Is(err, engagement.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "engagement-board-invalid", "This stage move is not valid. Review the stages and try again.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "engagement-board-denied", "The requested engagement board action is not available.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "engagement-board-failed", "Unable to complete the engagement board request.", requestID(r))
	}
}

func (h *Handler) engagementBoardContext(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.engagementBoardActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	kind := r.URL.Query().Get("kind")
	if kind == "" {
		kind = "open"
	}
	if kind != "open" && kind != "won" && kind != "lost" {
		writeProblem(w, http.StatusBadRequest, "invalid-engagement-board-query", "The engagement board selection is invalid.", requestID(r))
		return
	}
	ctx := r.Context()
	stages, err := h.home.ListStages(ctx, principal, workspaceID)
	if err != nil {
		h.engagementBoardProblem(w, r, err)
		return
	}
	moveTargets := []engagementBoardStageJSON{}
	for _, stage := range stages {
		if !stage.Archived {
			moveTargets = append(moveTargets, engagementBoardStageJSON{ID: stage.ID.String(), Name: stage.Name, Kind: stage.Kind, Archived: stage.Archived})
		}
	}
	columns := []engagementBoardColumnJSON{}
	for _, stage := range stages {
		if stage.Kind != kind {
			continue
		}
		page, err := h.home.List(ctx, principal, workspaceID, engagement.ListInput{StageID: stage.ID, Page: 1, Limit: 25})
		if err != nil {
			h.engagementBoardProblem(w, r, err)
			return
		}
		items := []engagementBoardItemJSON{}
		for _, item := range page.Engagements {
			canUpdate := h.home.AuthorizeClientEngagementUpdate(ctx, principal, workspaceID, item.ClientID, item.ID) == nil
			items = append(items, engagementBoardItemJSON{
				ID: item.ID.String(), Name: item.Name, ClientID: item.ClientID.String(),
				ClientName: item.ClientName, StageID: item.StageID.String(), CanUpdate: canUpdate,
			})
		}
		columns = append(columns, engagementBoardColumnJSON{
			Stage:       engagementBoardStageJSON{ID: stage.ID.String(), Name: stage.Name, Kind: stage.Kind, Archived: stage.Archived},
			Engagements: items,
			Total:       page.Total,
		})
	}
	labels := engagement.Labels{}
	if loaded, labelErr := h.workItemLabels(ctx, principal, workspaceID); labelErr == nil {
		labels = loaded
	} else if !errors.Is(labelErr, identity.ErrForbidden) {
		h.engagementBoardProblem(w, r, labelErr)
		return
	}
	writeJSON(w, http.StatusOK, engagementBoardContextJSON{
		WorkspaceID: int64(workspaceID), Kind: kind, Columns: columns, MoveTargets: moveTargets,
		WorkItemLabelSingular: labels.Singular, WorkItemLabelPlural: labels.Plural,
	})
}

func (h *Handler) moveEngagementBoardItem(w http.ResponseWriter, r *http.Request) {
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
	principal, ok := h.engagementBoardActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input engagementBoardMoveRequest
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	engagementID := engagement.ParseID(input.EngagementID)
	targetID := engagement.ParseStageID(input.StageID)
	ctx := r.Context()
	if engagementID <= 0 || targetID <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	current, err := h.home.Get(ctx, principal, workspaceID, engagementID)
	if err != nil {
		h.engagementBoardProblem(w, r, err)
		return
	}
	if input.ExpectedStageID != "" && engagement.ParseStageID(input.ExpectedStageID) != current.StageID {
		writeProblem(w, http.StatusConflict, "engagement-board-stale", "This engagement has already moved. Review the current board and try again.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if err := h.home.Move(ctx, principal, workspaceID, engagementID, targetID, audit); err != nil {
		h.engagementBoardProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, engagementBoardMoveResultJSON{
		EngagementID: engagementID.String(), StageID: targetID.String(), Saved: true,
	})
}
