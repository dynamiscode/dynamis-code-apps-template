package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// Engagement list contract (DCS-417): the browser returns only to
// /workspaces/$workspaceId/engagements. Go owns the read via
// GET /_internal/ui/v1/workspaces/{workspaceId}/engagements (search,
// stage/assignee filters, sort, paging, stages, members, per-item update
// facts) and the bulk move via POST .../engagements/bulk-move. The gate
// mirrors the legacy page: engagements:read is required (403 for a member
// without it, 404 concealing the workspace from a non-member) and the
// engagement service rechecks read plans while listing. Bulk move requires
// session + CSRF and engagements:update; the service re-authorizes every
// engagement (unassigned-to-others is concealed as not found) and moves
// all-or-none. The BFF carries no permission rule.

type engagementsListService interface {
	List(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input engagement.ListInput) (engagement.Page, error)
	ListStages(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]engagement.Stage, error)
	AuthorizeClientEngagementUpdate(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID clients.ClientID, engagementID engagement.ID) error
	MoveMany(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, ids []engagement.ID, stageID engagement.StageID, audit identity.AuditContext) error
}

// WithEngagementsList enables the engagement list operations backed by the
// engagement service. Without it the operations stay unavailable (404),
// matching the legacy page registration.
func WithEngagementsList(service engagementsListService) Option {
	return func(h *Handler) { h.engagementsList = service }
}

type engagementItemJSON struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	ClientID   string          `json:"clientId"`
	ClientName string          `json:"clientName"`
	StageID    string          `json:"stageId"`
	AssigneeID identity.UserID `json:"assigneeId"`
	CanUpdate  bool            `json:"canUpdate"`
}

type engagementMemberJSON struct {
	ID    identity.UserID `json:"id"`
	Email string          `json:"email"`
}

// facetCountJSON is one list facet count (UNBLOCK-A8): dimensions map to
// {value,count} entries; counts use exclude-self-filter semantics over the
// full filtered set. Absence of a dimension means facet UI for it is not
// rendered (degraded), never an error.
type facetCountJSON struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

func facetsJSON[V any](facets map[string][]V, convert func(V) facetCountJSON) map[string][]facetCountJSON {
	out := map[string][]facetCountJSON{}
	for dimension, entries := range facets {
		out[dimension] = []facetCountJSON{}
		for _, entry := range entries {
			out[dimension] = append(out[dimension], convert(entry))
		}
	}
	return out
}

type engagementsContextJSON struct {
	WorkspaceID           int64                       `json:"workspaceId"`
	Locale                string                      `json:"locale"`
	Engagements           []engagementItemJSON        `json:"engagements"`
	Total                 int                         `json:"total"`
	TotalAll              int                         `json:"totalAll"`
	Page                  int                         `json:"page"`
	Limit                 int                         `json:"limit"`
	Stages                []engagementStageJSON       `json:"stages"`
	Members               []engagementMemberJSON      `json:"members"`
	Facets                map[string][]facetCountJSON `json:"facets"`
	CanCreate             bool                        `json:"canCreate"`
	CanReadStages         bool                        `json:"canReadStages"`
	Selectable            bool                        `json:"selectable"`
	CanManageLabel        bool                        `json:"canManageLabel,omitempty"`
	WorkItemLabelSingular string                      `json:"workItemLabelSingular,omitempty"`
	WorkItemLabelPlural   string                      `json:"workItemLabelPlural,omitempty"`
}

var engagementsQueryKeys = map[string]bool{
	"q": true, "stage": true, "assignee": true, "sort": true, "direction": true, "page": true,
}

const engagementsPageLimit = 25

func engagementsListFail(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, http.StatusBadRequest, "invalid-engagements-query", "The engagement list selection is invalid.", requestID(r))
}

// parseEngagementsListQuery mirrors the legacy listEngagements rules:
// unknown or repeated keys, an unparseable page/stage/assignee, a sort
// without a direction (and vice versa) are invalid. The engagement
// service revalidates while listing.
func parseEngagementsListQuery(w http.ResponseWriter, r *http.Request) (engagement.ListInput, bool) {
	fail := func() (engagement.ListInput, bool) { engagementsListFail(w, r); return engagement.ListInput{}, false }
	query := r.URL.Query()
	for key, entries := range query {
		if !engagementsQueryKeys[key] || len(entries) != 1 {
			return fail()
		}
	}
	input := engagement.ListInput{Page: 1, Limit: engagementsPageLimit, Search: query.Get("q"), Sort: query.Get("sort"), Direction: query.Get("direction")}
	if utf8.RuneCountInString(input.Search) > 200 {
		return fail()
	}
	if raw := query.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > clients.MaxListPage {
			return fail()
		}
		input.Page = n
	}
	if raw := query.Get("stage"); raw != "" {
		input.StageID = engagement.ParseStageID(raw)
		if input.StageID == 0 {
			return fail()
		}
	}
	if raw := query.Get("assignee"); raw != "" {
		var user identity.UserID
		if raw != "unassigned" {
			parsed, err := identity.ParseUserID(raw)
			if err != nil {
				return fail()
			}
			user = parsed
		}
		input.AssigneeID = &user
	}
	return input, true
}

func (h *Handler) engagementsListContext(w http.ResponseWriter, r *http.Request) {
	if h.engagementsList == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	secret, _ := sessionSecret(r)
	principal, err := h.identity.AuthenticateSessionForWorkspace(ctx, secret, workspaceID, identity.Permission("engagements:read"))
	if err != nil {
		status, code := http.StatusNotFound, "engagements-not-found"
		if h.workspaceExportIsMember(r, session.UserID, workspaceID) {
			status, code = http.StatusForbidden, "engagements-denied"
		}
		writeProblem(w, status, code, "The requested engagements are not available.", requestID(r))
		return
	}
	input, ok := parseEngagementsListQuery(w, r)
	if !ok {
		return
	}
	page, err := h.engagementsList.List(ctx, principal, workspaceID, input)
	if errors.Is(err, engagement.ErrInvalidInput) {
		engagementsListFail(w, r)
		return
	}
	if errors.Is(err, identity.ErrForbidden) {
		writeProblem(w, http.StatusForbidden, "engagements-denied", "The requested engagements are not available.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "engagements-failed", "Unable to load the engagements.", requestID(r))
		return
	}
	totalAll := page.Total
	filtered := strings.TrimSpace(input.Search) != "" || input.StageID != 0 || input.AssigneeID != nil
	if page.Total == 0 && filtered {
		all, err := h.engagementsList.List(ctx, principal, workspaceID, engagement.ListInput{Page: 1, Limit: 1})
		if err != nil {
			if errors.Is(err, identity.ErrForbidden) {
				writeProblem(w, http.StatusForbidden, "engagements-denied", "The requested engagements are not available.", requestID(r))
			} else {
				writeProblem(w, http.StatusInternalServerError, "engagements-failed", "Unable to load the engagements.", requestID(r))
			}
			return
		}
		totalAll = all.Total
	}
	// Stages and members degrade like the legacy page: a reader without
	// the matching read permission sees empty lists, never an error.
	stageList, err := h.engagementsList.ListStages(ctx, principal, workspaceID)
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		writeProblem(w, http.StatusInternalServerError, "engagements-failed", "Unable to load the engagements.", requestID(r))
		return
	}
	memberList, err := h.identity.ListMembers(ctx, principal)
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		writeProblem(w, http.StatusInternalServerError, "engagements-failed", "Unable to load the engagements.", requestID(r))
		return
	}
	result := engagementsContextJSON{
		WorkspaceID: int64(workspaceID), Locale: txnLocale(h, r, session, workspaceID),
		Engagements: []engagementItemJSON{}, Total: page.Total, TotalAll: totalAll,
		Page: input.Page, Limit: engagementsPageLimit,
		Stages: []engagementStageJSON{}, Members: []engagementMemberJSON{},
		Facets: facetsJSON(page.Facets, func(entry engagement.FacetCount) facetCountJSON {
			return facetCountJSON{Value: entry.Value, Count: entry.Count}
		}),
	}
	for _, stage := range stageList {
		result.Stages = append(result.Stages, engagementStageJSON{ID: stage.ID.String(), Name: stage.Name, Kind: stage.Kind, Archived: stage.Archived})
	}
	for _, member := range memberList {
		result.Members = append(result.Members, engagementMemberJSON{ID: member.UserID, Email: member.Email})
	}
	if plan, err := h.identity.PlanResourceAccess(ctx, principal, workspaceID, "engagements:create"); err == nil {
		result.CanCreate = plan.Allows(identity.ResourceAttributes{})
	}
	if _, err := h.identity.PlanResourceAccess(ctx, principal, workspaceID, identity.Permission("engagement_stages:read")); err == nil {
		result.CanReadStages = true
	}
	if _, err := h.identity.Authorize(ctx, session.UserID, workspaceID, identity.WorkspaceUpdate); err == nil {
		result.CanManageLabel = true
	}
	if h.home != nil {
		labels, err := h.home.Labels(ctx, principal, workspaceID)
		if err != nil && !errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusInternalServerError, "engagements-failed", "Unable to load the engagements.", requestID(r))
			return
		}
		if err == nil {
			result.WorkItemLabelSingular = labels.Singular
			result.WorkItemLabelPlural = labels.Plural
		}
	}
	_, updateErr := h.identity.PlanResourceAccess(ctx, principal, workspaceID, "engagements:update")
	if updateErr == nil {
		for _, stage := range stageList {
			if !stage.Archived {
				result.Selectable = true
				break
			}
		}
	}
	for _, item := range page.Engagements {
		entry := engagementItemJSON{
			ID: item.ID.String(), Name: item.Name, ClientID: item.ClientID.String(),
			ClientName: item.ClientName, StageID: item.StageID.String(), AssigneeID: item.AssigneeID,
			CanUpdate: h.engagementsList.AuthorizeClientEngagementUpdate(ctx, principal, workspaceID, item.ClientID, item.ID) == nil,
		}
		result.Engagements = append(result.Engagements, entry)
	}
	writeJSON(w, http.StatusOK, result)
}

type bulkMoveEngagementsRequest struct {
	EngagementIDs []string `json:"engagementIds"`
	StageID       string   `json:"stageId"`
	Confirm       bool     `json:"confirm"`
}

type bulkMoveEngagementsResult struct {
	Moved   int    `json:"moved"`
	StageID string `json:"stageId"`
}

func (h *Handler) bulkMoveEngagements(w http.ResponseWriter, r *http.Request) {
	if h.engagementsList == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	secret, _ := sessionSecret(r)
	principal, err := h.identity.AuthenticateSessionForWorkspace(r.Context(), secret, workspaceID, identity.Permission("engagements:update"))
	if err != nil {
		status, code := http.StatusNotFound, "engagements-not-found"
		if h.workspaceExportIsMember(r, session.UserID, workspaceID) {
			status, code = http.StatusForbidden, "engagements-denied"
		}
		writeProblem(w, status, code, "The requested engagements are not available.", requestID(r))
		return
	}
	var body bulkMoveEngagementsRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil || !body.Confirm {
		writeProblem(w, http.StatusBadRequest, "invalid-bulk-move", "The bulk move selection is invalid.", requestID(r))
		return
	}
	ids := make([]engagement.ID, 0, len(body.EngagementIDs))
	seen := map[engagement.ID]bool{}
	for _, raw := range body.EngagementIDs {
		id := engagement.ParseID(raw)
		if id == 0 {
			writeProblem(w, http.StatusBadRequest, "invalid-bulk-move", "The bulk move selection is invalid.", requestID(r))
			return
		}
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	stageID := engagement.ParseStageID(body.StageID)
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	err = h.engagementsList.MoveMany(r.Context(), principal, workspaceID, ids, stageID, audit)
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "engagements-denied", "The requested engagements are not available.", requestID(r))
	case errors.Is(err, engagement.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "engagements-not-found", "The requested engagements are not available.", requestID(r))
	case errors.Is(err, engagement.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid-bulk-move", "This stage move is not valid. Review the selection and try again.", requestID(r))
	case err != nil:
		writeProblem(w, http.StatusInternalServerError, "engagements-failed", "Unable to move the engagements.", requestID(r))
	default:
		writeJSON(w, http.StatusOK, bulkMoveEngagementsResult{Moved: len(ids), StageID: stageID.String()})
	}
}
