package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/listcolumns"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/listviews"
)

// Saved list views are embedded in owning list screens. The services
// re-authorize each operation, and mutations require session and CSRF.

type listViewService interface {
	List(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, listKey string) ([]listviews.View, int64, error)
	Create(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, listKey, name string, shared bool, state listviews.State) (listviews.View, error)
	Update(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, id int64, name string, state listviews.State) error
	Delete(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, id int64) error
	SetDefault(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, listKey string, id int64) error
	Get(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, id int64) (listviews.View, error)
	ColumnDefaults(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, listKey string, fields listviews.ClientFieldLister) (map[string]bool, error)
}

// WithListViews enables the saved list-view operations backed by the
// listviews service. Without it the operations stay unavailable (404),
// matching the legacy page registration.
func WithListViews(service listViewService, preferences *listprefs.Service) Option {
	return func(h *Handler) { h.listViews, h.listViewPrefs = service, preferences }
}

type savedViewJSON struct {
	ID        int64           `json:"id"`
	Name      string          `json:"name"`
	Shared    bool            `json:"shared"`
	Default   bool            `json:"default"`
	Editable  bool            `json:"editable"`
	Deletable bool            `json:"deletable"`
	Query     string          `json:"query"`
	Visible   map[string]bool `json:"visible"`
	Order     []string        `json:"order"`
}

type listViewColumnsJSON struct {
	WorkspaceID int64           `json:"workspaceId"`
	ListKey     string          `json:"listKey"`
	Visible     map[string]bool `json:"visible"`
	Order       []string        `json:"order"`
	Fixed       []string        `json:"fixed"`
}

type listViewsContextJSON struct {
	WorkspaceID   int64           `json:"workspaceId"`
	ListKey       string          `json:"listKey"`
	Views         []savedViewJSON `json:"views"`
	DefaultViewID int64           `json:"defaultViewId"`
	CanShare      bool            `json:"canShare"`
	Visible       map[string]bool `json:"visible"`
	Order         []string        `json:"order"`
	Fixed         []string        `json:"fixed"`
}

type savedViewStateJSON struct {
	ID      int64           `json:"id"`
	Name    string          `json:"name"`
	Query   string          `json:"query"`
	Visible map[string]bool `json:"visible"`
	Order   []string        `json:"order"`
}

type createListViewRequest struct {
	Name   string `json:"name"`
	Shared bool   `json:"shared"`
	Query  string `json:"query"`
}

type updateListViewRequest struct {
	Name  *string `json:"name"`
	Query string  `json:"query"`
}

type renameListViewRequest struct {
	Name string `json:"name"`
}

type applyListViewRequest struct {
	Q string `json:"q"`
}

func (h *Handler) listViewProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, listviews.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "list-view-invalid", "That saved view is not valid. Check the name and filters, then try again.", requestID(r))
	case errors.Is(err, listviews.ErrLimit):
		writeProblem(w, http.StatusConflict, "list-view-limit", "The saved view limit for this list was reached.", requestID(r))
	case errors.Is(err, listviews.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "list-view-not-found", "That saved view was not found.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "list-views-denied", "Saved views are not available for this list.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "list-views-failed", "Unable to complete the saved view request.", requestID(r))
	}
}

// listViewActor resolves session (+CSRF for mutations) and membership once;
// the listviews service re-authorizes per list and per shared-view action.
func (h *Handler) listViewActor(w http.ResponseWriter, r *http.Request, mutation bool) (identity.Principal, identity.WorkspaceID, string, bool) {
	if h.listViews == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return identity.Principal{}, 0, "", false
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, 0, "", false
	}
	if mutation && !h.accountCSRF(w, r, session) {
		return identity.Principal{}, 0, "", false
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return identity.Principal{}, 0, "", false
	}
	listKey := r.PathValue("list")
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, listViewProbePermission(listKey))
	if err != nil {
		writeProblem(w, http.StatusForbidden, "list-views-denied", "Saved views are not available for this list.", requestID(r))
		return identity.Principal{}, 0, "", false
	}
	return principal, workspaceID, listKey, true
}

// listViewProbePermission is the read permission that builds the principal
// for a list; the listviews and listprefs services re-authorize every
// operation against the central list registry.
func listViewProbePermission(listKey string) identity.Permission {
	return listcolumns.ProbePermission(listKey)
}

func decodeListViewBody(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return false
	}
	return true
}

func listViewFilterQuery(query string) (string, error) {
	values, err := url.ParseQuery(query)
	if err != nil || len(query) > 2000 {
		return "", listviews.ErrInvalidInput
	}
	for _, key := range []string{"q", "search", "page", "limit", "sort", "order", "details", "client_q", "client_page"} {
		values.Del(key)
	}
	return values.Encode(), nil
}

func (h *Handler) listViewForList(w http.ResponseWriter, r *http.Request, principal identity.Principal, workspaceID identity.WorkspaceID, listKey string) (listviews.View, bool) {
	id, err := strconv.ParseInt(r.PathValue("viewId"), 10, 64)
	if err != nil || id <= 0 {
		writeProblem(w, http.StatusNotFound, "list-view-not-found", "That saved view was not found.", requestID(r))
		return listviews.View{}, false
	}
	view, err := h.listViews.Get(r.Context(), principal, workspaceID, id)
	if err != nil {
		h.listViewProblem(w, r, err)
		return listviews.View{}, false
	}
	if view.ListKey != listKey {
		writeProblem(w, http.StatusNotFound, "list-view-not-found", "That saved view was not found.", requestID(r))
		return listviews.View{}, false
	}
	return view, true
}

func (h *Handler) listViewsContext(w http.ResponseWriter, r *http.Request, principal identity.Principal, workspaceID identity.WorkspaceID, listKey string, status int) {
	views, defaultID, err := h.listViews.List(r.Context(), principal, workspaceID, listKey)
	if err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	defaults, err := h.listViewColumnDefaults(r.Context(), principal, workspaceID, listKey)
	if err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	visible, err := h.listViewPrefs.Get(r.Context(), principal, workspaceID, listKey, defaults)
	if err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	order, err := h.listViewPrefs.GetOrder(r.Context(), principal, workspaceID, listKey, defaults)
	if err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	_, createErr := h.identity.AuthorizePrincipal(r.Context(), principal, workspaceID, identity.Permission("shared_views:create"))
	_, updateErr := h.identity.AuthorizePrincipal(r.Context(), principal, workspaceID, identity.Permission("shared_views:update"))
	_, deleteErr := h.identity.AuthorizePrincipal(r.Context(), principal, workspaceID, identity.Permission("shared_views:delete"))
	items := make([]savedViewJSON, 0, len(views))
	for _, view := range views {
		query, err := listViewFilterQuery(view.State.Query)
		if err != nil {
			h.listViewProblem(w, r, err)
			return
		}
		items = append(items, savedViewJSON{
			ID: view.ID, Name: view.Name, Shared: view.Shared, Default: view.ID == defaultID,
			Editable:  (!view.Shared && view.CreatedBy == principal.UserID) || (view.Shared && updateErr == nil),
			Deletable: (!view.Shared && view.CreatedBy == principal.UserID) || (view.Shared && deleteErr == nil),
			Query:     query,
		})
	}
	fixed := listcolumns.FixedKeys(listKey)
	if fixed == nil {
		fixed = []string{}
	}
	writeJSON(w, status, listViewsContextJSON{
		WorkspaceID: int64(workspaceID), ListKey: listKey, Views: items,
		DefaultViewID: defaultID, CanShare: createErr == nil, Visible: visible, Order: order, Fixed: fixed,
	})
}

func (h *Handler) listViewsList(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, listKey, ok := h.listViewActor(w, r, false)
	if !ok {
		return
	}
	h.listViewsContext(w, r, principal, workspaceID, listKey, http.StatusOK)
}

func (h *Handler) listViewColumnsGet(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, listKey, ok := h.listViewActor(w, r, false)
	if !ok {
		return
	}
	defaults, err := h.listViewColumnDefaults(r.Context(), principal, workspaceID, listKey)
	if err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	visible, err := h.listViewPrefs.Get(r.Context(), principal, workspaceID, listKey, defaults)
	if err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	order, err := h.listViewPrefs.GetOrder(r.Context(), principal, workspaceID, listKey, defaults)
	if err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	fixed := listcolumns.FixedKeys(listKey)
	if fixed == nil {
		fixed = []string{}
	}
	writeJSON(w, http.StatusOK, listViewColumnsJSON{
		WorkspaceID: int64(workspaceID), ListKey: listKey, Visible: visible, Order: order, Fixed: fixed,
	})
}

func (h *Handler) createListViewUI(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, listKey, ok := h.listViewActor(w, r, true)
	if !ok {
		return
	}
	var req createListViewRequest
	if !decodeListViewBody(w, r, &req) {
		return
	}
	query, err := listViewFilterQuery(req.Query)
	if err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	if !h.validListViewQuery(w, r, principal, workspaceID, listKey, query) {
		return
	}
	if _, err := h.listViews.Create(r.Context(), principal, workspaceID, listKey, req.Name, req.Shared, listviews.State{Query: query}); err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	h.listViewsContext(w, r, principal, workspaceID, listKey, http.StatusCreated)
}

func (h *Handler) updateListViewUI(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, listKey, ok := h.listViewActor(w, r, true)
	if !ok {
		return
	}
	current, ok := h.listViewForList(w, r, principal, workspaceID, listKey)
	if !ok {
		return
	}
	var req updateListViewRequest
	if !decodeListViewBody(w, r, &req) {
		return
	}
	name := current.Name
	if req.Name != nil {
		name = *req.Name
	}
	query, err := listViewFilterQuery(req.Query)
	if err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	if !h.validListViewQuery(w, r, principal, workspaceID, listKey, query) {
		return
	}
	if err := h.listViews.Update(r.Context(), principal, workspaceID, current.ID, name, listviews.State{Query: query}); err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	h.listViewsContext(w, r, principal, workspaceID, listKey, http.StatusOK)
}

func (h *Handler) applyListViewUI(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, listKey, ok := h.listViewActor(w, r, true)
	if !ok {
		return
	}
	view, ok := h.listViewForList(w, r, principal, workspaceID, listKey)
	if !ok {
		return
	}
	var req applyListViewRequest
	if r.ContentLength > 0 {
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
			return
		}
	}
	query, err := listViewFilterQuery(view.State.Query)
	if err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, savedViewStateJSON{
		ID: view.ID, Name: view.Name, Query: query,
	})
}

func (h *Handler) renameListViewUI(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, listKey, ok := h.listViewActor(w, r, true)
	if !ok {
		return
	}
	current, ok := h.listViewForList(w, r, principal, workspaceID, listKey)
	if !ok {
		return
	}
	var req renameListViewRequest
	if !decodeListViewBody(w, r, &req) {
		return
	}
	if err := h.listViews.Update(r.Context(), principal, workspaceID, current.ID, req.Name, current.State); err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	h.listViewsContext(w, r, principal, workspaceID, listKey, http.StatusOK)
}

func (h *Handler) deleteListViewUI(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, listKey, ok := h.listViewActor(w, r, true)
	if !ok {
		return
	}
	current, ok := h.listViewForList(w, r, principal, workspaceID, listKey)
	if !ok {
		return
	}
	if err := h.listViews.Delete(r.Context(), principal, workspaceID, current.ID); err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	h.listViewsContext(w, r, principal, workspaceID, listKey, http.StatusOK)
}

func (h *Handler) setListViewDefaultUI(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, listKey, ok := h.listViewActor(w, r, true)
	if !ok {
		return
	}
	var id int64
	if raw := r.PathValue("viewId"); raw != "" && raw != "clear" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			writeProblem(w, http.StatusNotFound, "list-view-not-found", "That saved view was not found.", requestID(r))
			return
		}
		id = parsed
		if _, ok := h.listViewForList(w, r, principal, workspaceID, listKey); !ok {
			return
		}
	}
	if err := h.listViews.SetDefault(r.Context(), principal, workspaceID, listKey, id); err != nil {
		h.listViewProblem(w, r, err)
		return
	}
	h.listViewsContext(w, r, principal, workspaceID, listKey, http.StatusOK)
}
