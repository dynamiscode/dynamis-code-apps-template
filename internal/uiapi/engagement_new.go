package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// New engagement contract (DCS-418): the browser returns only to
// /workspaces/$workspaceId/engagements/new. Go owns the page facts via
// GET /_internal/ui/v1/workspaces/{workspaceId}/engagements/new
// (engagements:create gate; open stages from ListStages; the client picker
// page and an optional ?client preselection from the clients service,
// mirroring the legacy page) and the session + CSRF POST on the same path
// through the engagement service Create, which rechecks
// engagements:create and engagement_stages:read, validates name, client,
// stage, and notes, and requires an open stage. A create-only writer
// receives an empty engagement id, matching the legacy write-only result.

type newEngagementCreateService interface {
	Create(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input engagement.Input, audit identity.AuditContext) (engagement.Engagement, error)
	ListStages(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]engagement.Stage, error)
}

type newEngagementClientsService interface {
	List(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input appclients.ListInput) (appclients.Page, error)
	Get(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID) (appclients.Client, error)
}

// WithNewEngagement enables the new-engagement operations backed by the
// engagement and clients services. Without them the operations stay
// unavailable (404), matching the legacy page registration.
func WithNewEngagement(create newEngagementCreateService, clientsList newEngagementClientsService) Option {
	return func(h *Handler) {
		h.newEngagement = create
		h.newEngagementClients = clientsList
	}
}

type newEngagementStageJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type newEngagementClientJSON struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
}

type newEngagementContextJSON struct {
	WorkspaceID           int64                     `json:"workspaceId"`
	CanManageFields       bool                      `json:"canManageFields"`
	InvalidClient         bool                      `json:"invalidClient"`
	SelectedClient        *newEngagementClientJSON  `json:"selectedClient"`
	Stages                []newEngagementStageJSON  `json:"stages"`
	Clients               []newEngagementClientJSON `json:"clients"`
	Total                 int                       `json:"total"`
	Page                  int                       `json:"page"`
	Search                string                    `json:"search"`
	WorkItemLabelSingular string                    `json:"workItemLabelSingular,omitempty"`
	WorkItemLabelPlural   string                    `json:"workItemLabelPlural,omitempty"`
}

type createdEngagementJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ClientID string `json:"clientId"`
	StageID  string `json:"stageId"`
	Notes    string `json:"notes"`
}

type createEngagementResultJSON struct {
	Engagement createdEngagementJSON `json:"engagement"`
}

type createEngagementInput struct {
	Name     string `json:"name"`
	ClientID string `json:"clientId"`
	StageID  string `json:"stageId"`
	Notes    string `json:"notes"`
}

func (h *Handler) newEngagementActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, "engagements:create")
	if err != nil {
		writeProblem(w, http.StatusForbidden, "new-engagement-denied", "The requested engagement action is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

func (h *Handler) newEngagementContext(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.newEngagementActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	pageNumber := 1
	if value := r.URL.Query().Get("page"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > appclients.MaxListPage {
			writeProblem(w, http.StatusBadRequest, "invalid-engagement-query", "The client list selection is invalid.", requestID(r))
			return
		}
		pageNumber = parsed
	}
	search := r.URL.Query().Get("q")

	stages, err := h.newEngagement.ListStages(r.Context(), principal, workspaceID)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "new-engagement-failed", "Unable to load the new engagement form.", requestID(r))
		return
	}
	openStages := make([]newEngagementStageJSON, 0, len(stages))
	for _, stage := range stages {
		if stage.Kind == "open" && !stage.Archived {
			openStages = append(openStages, newEngagementStageJSON{ID: stage.ID.String(), Name: stage.Name})
		}
	}

	var selected *newEngagementClientJSON
	invalidClient := false
	if clientValue := r.URL.Query().Get("client"); clientValue != "" && clientValue != "0" {
		client, err := h.newEngagementClients.Get(r.Context(), principal, workspaceID, appclients.ParseClientIDOrZero(clientValue))
		if err != nil && !errors.Is(err, appclients.ErrNotFound) && !errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusInternalServerError, "new-engagement-failed", "Unable to load the new engagement form.", requestID(r))
			return
		}
		if err != nil || client.ArchivedAt != nil {
			invalidClient = true
		} else {
			selected = &newEngagementClientJSON{ID: client.ID.String(), DisplayName: client.DisplayName}
		}
	}

	page, err := h.newEngagementClients.List(r.Context(), principal, workspaceID, appclients.ListInput{Page: pageNumber, Limit: 25, Search: search})
	if errors.Is(err, appclients.ErrInvalidInput) {
		writeProblem(w, http.StatusBadRequest, "invalid-engagement-query", "The client list selection is invalid.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "new-engagement-failed", "Unable to load the new engagement form.", requestID(r))
		return
	}
	clients := make([]newEngagementClientJSON, 0, len(page.Clients))
	for _, client := range page.Clients {
		clients = append(clients, newEngagementClientJSON{ID: client.ID.String(), DisplayName: client.DisplayName})
	}
	labels := engagement.Labels{}
	if loaded, labelErr := h.workItemLabels(r.Context(), principal, workspaceID); labelErr == nil {
		labels = loaded
	} else if !errors.Is(labelErr, identity.ErrForbidden) {
		writeProblem(w, http.StatusInternalServerError, "new-engagement-failed", "Unable to load the new engagement form.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, newEngagementContextJSON{
		WorkItemLabelSingular: labels.Singular,
		WorkItemLabelPlural:   labels.Plural,
		WorkspaceID:           int64(workspaceID),
		CanManageFields:       principal.Permissions[identity.WorkspaceUpdate],
		InvalidClient:         invalidClient,
		SelectedClient:        selected,
		Stages:                openStages,
		Clients:               clients,
		Total:                 page.Total,
		Page:                  pageNumber,
		Search:                search,
	})
}

func writeNewEngagementFields(w http.ResponseWriter, r *http.Request, code, detail string, fields map[string]string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	body := map[string]any{
		"type": "urn:dynamis-code:problem:" + code, "title": http.StatusText(http.StatusUnprocessableEntity),
		"status": http.StatusUnprocessableEntity, "detail": detail,
		"instance": "urn:request:" + requestID(r), "code": code, "requestId": requestID(r),
	}
	if fields != nil {
		body["fields"] = fields
	}
	_ = json.NewEncoder(w).Encode(body)
}

func (h *Handler) createNewEngagement(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, ok := h.newEngagementActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input createEngagementInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	clientID := appclients.ParseClientIDOrZero(input.ClientID)
	created, err := h.newEngagement.Create(r.Context(), principal, workspaceID, engagement.Input{
		Name: input.Name, ClientID: clientID, StageID: engagement.ParseStageID(input.StageID), Notes: input.Notes,
	}, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		// Field precedence mirrors the legacy page: name first, then a
		// missing client, then stage and notes from the service.
		switch {
		case errors.Is(err, identity.ErrForbidden):
			writeProblem(w, http.StatusForbidden, "new-engagement-denied", "The requested engagement action is not available.", requestID(r))
		case errors.Is(err, engagement.ErrNoOpenStage):
			writeNewEngagementFields(w, r, "engagement-no-open-stage", "The workspace has no open stage.", map[string]string{"stage": "Select a valid open stage."})
		case errors.Is(err, engagement.ErrInvalidName):
			writeNewEngagementFields(w, r, "engagement-invalid", "Check the highlighted fields, then try again.", map[string]string{"name": "Enter a valid name of up to 200 characters."})
		case clientID == 0:
			writeNewEngagementFields(w, r, "engagement-invalid", "Check the highlighted fields, then try again.", map[string]string{"client": "Select an available client in this workspace."})
		case errors.Is(err, engagement.ErrInvalidStage):
			writeNewEngagementFields(w, r, "engagement-invalid", "Check the highlighted fields, then try again.", map[string]string{"stage": "Select a valid open stage."})
		case errors.Is(err, engagement.ErrInvalidNotes):
			writeNewEngagementFields(w, r, "engagement-invalid", "Check the highlighted fields, then try again.", map[string]string{"notes": "Notes must be valid text of at most 5,000 characters."})
		case errors.Is(err, engagement.ErrInvalidInput):
			writeNewEngagementFields(w, r, "engagement-invalid", "Check the highlighted fields, then try again.", map[string]string{"client": "Select an available client in this workspace."})
		default:
			writeProblem(w, http.StatusInternalServerError, "engagement-failed", "Unable to create the engagement.", requestID(r))
		}
		return
	}
	writeJSON(w, http.StatusCreated, createEngagementResultJSON{Engagement: createdEngagementJSON{
		ID: created.ID.String(), Name: created.Name, ClientID: created.ClientID.String(),
		StageID: created.StageID.String(), Notes: created.Notes,
	}})
}
