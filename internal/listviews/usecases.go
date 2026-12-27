package listviews

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/listcolumns"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

// ClientFieldLister supplies the custom client-field columns known to the
// clients list. It is optional; without it only built-in columns are known.
type ClientFieldLister interface {
	ListFields(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input clients.ListFieldsInput) ([]clients.Field, error)
}

type listViewListInput struct {
	ListKey string `json:"listKey"`
}

type listViewCreateInput struct {
	ListKey string `json:"listKey"`
	Name    string `json:"name"`
	Shared  bool   `json:"shared,omitempty"`
	Query   string `json:"query,omitempty"`
}

type listViewUpdateInput struct {
	ListKey string  `json:"listKey"`
	ViewID  int64   `json:"viewId"`
	Name    *string `json:"name,omitempty"`
	Query   *string `json:"query,omitempty"`
}

type listViewApplyInput struct {
	ListKey string `json:"listKey"`
	ViewID  int64  `json:"viewId"`
}

type listViewColumnsInput struct {
	ListKey string          `json:"listKey"`
	Visible map[string]bool `json:"visible"`
	Order   []string        `json:"order,omitempty"`
	Reset   bool            `json:"reset,omitempty"`
}

type listViewDeleteInput struct {
	ListKey string `json:"listKey"`
	ViewID  int64  `json:"viewId"`
}

type listViewDefaultInput struct {
	ListKey string `json:"listKey"`
	ViewID  int64  `json:"viewId,omitempty"`
}

type savedViewView struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Shared    bool   `json:"shared"`
	Default   bool   `json:"default"`
	Editable  bool   `json:"editable"`
	Deletable bool   `json:"deletable"`
	Query     string `json:"query"`
}

type listViewsView struct {
	WorkspaceID   int64           `json:"workspaceId"`
	ListKey       string          `json:"listKey"`
	Views         []savedViewView `json:"views"`
	DefaultViewID int64           `json:"defaultViewId"`
	CanShare      bool            `json:"canShare"`
	Visible       map[string]bool `json:"visible"`
	Order         []string        `json:"order"`
	Fixed         []string        `json:"fixed"`
}

type savedViewStateView struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Query string `json:"query"`
}

type listViewDeletedView struct {
	ViewID  int64  `json:"viewId"`
	ListKey string `json:"listKey"`
	Deleted bool   `json:"deleted"`
}

type listViewColumnsView struct {
	WorkspaceID int64           `json:"workspaceId"`
	ListKey     string          `json:"listKey"`
	Visible     map[string]bool `json:"visible"`
	Order       []string        `json:"order"`
}

func listViewUseCaseError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidInput), errors.Is(err, listprefs.ErrInvalidInput):
		return fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)
	case errors.Is(err, ErrNotFound):
		return fmt.Errorf("%w: %w", usecases.ErrUnknownUseCase, err)
	case errors.Is(err, identity.ErrForbidden):
		return fmt.Errorf("%w: %w", identity.ErrForbidden, err)
	default:
		return err
	}
}

func listViewMeta(id, title, description, auditAction, recovery string, risk usecases.Risk, permission identity.Permission) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: []identity.Permission{permission}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: risk, Classification: usecases.OrdinaryAction(), AuditAction: auditAction, Recovery: recovery,
		SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAssistant},
	}
}

// filterListViewQuery removes presentation-only parameters from a saved view
// filter so applying a view never carries another page's search/paging state.
func filterListViewQuery(query string) (string, error) {
	values, err := url.ParseQuery(query)
	if err != nil || len(query) > 2000 {
		return "", ErrInvalidInput
	}
	for _, key := range []string{"q", "search", "page", "limit", "sort", "order", "details", "client_q", "client_page"} {
		values.Del(key)
	}
	return values.Encode(), nil
}

// ColumnDefaults resolves the central registry defaults for one list, adding
// dynamic client custom-field columns when the caller can list them.
func (s *Service) ColumnDefaults(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, listKey string, fields ClientFieldLister) (map[string]bool, error) {
	spec, ok := listcolumns.Resolve(listKey)
	if !ok {
		return nil, ErrInvalidInput
	}
	var dynamic []string
	if spec.Dynamic == listcolumns.DynamicClientFields && fields != nil {
		items, err := fields.ListFields(ctx, actor, workspaceID, clients.ListFieldsInput{})
		if err != nil && !errors.Is(err, identity.ErrForbidden) {
			return nil, err
		}
		for _, field := range items {
			dynamic = append(dynamic, field.ID.String())
		}
	}
	return spec.Defaults(dynamic...), nil
}

func (s *Service) listViewContext(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, listKey string, preferences *listprefs.Service, fields ClientFieldLister) (listViewsView, error) {
	views, defaultID, err := s.List(ctx, actor, workspaceID, listKey)
	if err != nil {
		return listViewsView{}, listViewUseCaseError(err)
	}
	defaults, err := s.ColumnDefaults(ctx, actor, workspaceID, listKey, fields)
	if err != nil {
		return listViewsView{}, listViewUseCaseError(err)
	}
	visible, err := preferences.Get(ctx, actor, workspaceID, listKey, defaults)
	if err != nil {
		return listViewsView{}, listViewUseCaseError(err)
	}
	order, err := preferences.GetOrder(ctx, actor, workspaceID, listKey, defaults)
	if err != nil {
		return listViewsView{}, listViewUseCaseError(err)
	}
	_, createErr := s.auth.AuthorizePrincipal(ctx, actor, workspaceID, identity.Permission("shared_views:create"))
	_, updateErr := s.auth.AuthorizePrincipal(ctx, actor, workspaceID, identity.Permission("shared_views:update"))
	_, deleteErr := s.auth.AuthorizePrincipal(ctx, actor, workspaceID, identity.Permission("shared_views:delete"))
	items := make([]savedViewView, 0, len(views))
	for _, view := range views {
		query, err := filterListViewQuery(view.State.Query)
		if err != nil {
			return listViewsView{}, listViewUseCaseError(err)
		}
		items = append(items, savedViewView{
			ID: view.ID, Name: view.Name, Shared: view.Shared, Default: view.ID == defaultID,
			Editable:  (!view.Shared && view.CreatedBy == actor.UserID) || (view.Shared && updateErr == nil),
			Deletable: (!view.Shared && view.CreatedBy == actor.UserID) || (view.Shared && deleteErr == nil),
			Query:     query,
		})
	}
	fixed := listcolumns.FixedKeys(listKey)
	if fixed == nil {
		fixed = []string{}
	}
	return listViewsView{
		WorkspaceID: int64(workspaceID), ListKey: listKey, Views: items,
		DefaultViewID: defaultID, CanShare: createErr == nil, Visible: visible, Order: order,
		Fixed: fixed,
	}, nil
}

func listViewArguments(value any) json.RawMessage {
	raw, err := json.Marshal(value)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return raw
}

func (s *Service) viewPreconditionHash(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, viewID int64, listKey string) (string, error) {
	view, err := s.Get(ctx, actor, workspaceID, viewID)
	if err != nil {
		return "", listViewUseCaseError(err)
	}
	if view.ListKey != listKey {
		return "", ErrNotFound
	}
	encoded, err := json.Marshal(view)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

func (s *Service) viewForList(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, viewID int64, listKey string) (View, error) {
	if viewID <= 0 {
		return View{}, ErrNotFound
	}
	view, err := s.Get(ctx, actor, workspaceID, viewID)
	if err != nil {
		return View{}, listViewUseCaseError(err)
	}
	if view.ListKey != listKey {
		return View{}, ErrNotFound
	}
	return view, nil
}

// UseCases registers saved list view CRUD, apply, default, and column
// preference actions. List access and shared-view permissions are rechecked by
// the listviews and listprefs services for each operation.
func (s *Service) UseCases(preferences *listprefs.Service, fields ClientFieldLister) ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("list view use cases require the listviews service")
	}
	if preferences == nil {
		return nil, errors.New("list view use cases require the list preferences service")
	}
	list, err := usecases.Define(
		listViewMeta(
			"list_views_list", "List saved views",
			"List the personal and shared saved views visible to the caller for one list, with column preferences and the default view.",
			"", "", usecases.RiskRead, identity.WorkspaceRead,
		),
		func(ctx context.Context, ex usecases.Execution, input listViewListInput) (usecases.Reply[listViewsView], error) {
			view, err := s.listViewContext(ctx, ex.Actor, ex.WorkspaceID, input.ListKey, preferences, fields)
			if err != nil {
				return usecases.Reply[listViewsView]{}, err
			}
			return usecases.Reply[listViewsView]{
				Data:      view,
				Summary:   fmt.Sprintf("Listed %d saved view(s) for %s.", len(view.Views), input.ListKey),
				Reference: &usecases.Reference{Type: "list", ID: input.ListKey, WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path:          uiPrefix + "/workspaces/{workspaceId}/lists/{list}/views",
			DecodeRequest: listViewPathRoute(true, false, false),
		}),
	)
	if err != nil {
		return nil, err
	}
	create, err := usecases.Define(
		listViewMeta(
			"list_view_create", "Create saved view",
			"Create one personal or shared saved view for a list with a name and stored filter query.",
			"list_view.create", "Delete the created saved view.",
			usecases.RiskWrite, identity.WorkspaceUpdate,
		),
		func(ctx context.Context, ex usecases.Execution, input listViewCreateInput) (usecases.Reply[listViewsView], error) {
			query, err := filterListViewQuery(input.Query)
			if err != nil {
				return usecases.Reply[listViewsView]{}, listViewUseCaseError(err)
			}
			created, err := s.Create(ctx, ex.Actor, ex.WorkspaceID, input.ListKey, input.Name, input.Shared, State{Query: query})
			if err != nil {
				return usecases.Reply[listViewsView]{}, listViewUseCaseError(err)
			}
			view, err := s.listViewContext(ctx, ex.Actor, ex.WorkspaceID, input.ListKey, preferences, fields)
			if err != nil {
				return usecases.Reply[listViewsView]{}, err
			}
			return usecases.Reply[listViewsView]{
				Data:      view,
				Summary:   "Created saved view " + input.Name + ".",
				Reference: &usecases.Reference{Type: "list_view", ID: fmt.Sprint(created.ID), Title: input.Name, WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/{workspaceId}/lists/{list}/views",
			SuccessStatus: http.StatusCreated,
			DecodeRequest: listViewPathRoute(true, false, false),
		}),
		usecases.WithPropose(func(_ context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(listViewCreateInput)
			sum := sha256.Sum256([]byte("create-list-view-v1:" + input.ListKey + ":" + input.Name))
			return workspacetools.Proposal{
				TargetType: "list_view", TargetKey: int64(ex.WorkspaceID),
				TargetSummary:       "Create saved view " + input.Name,
				Consequences:        "Adds one saved view for the selected list; other saved views are unchanged.",
				PreconditionHash:    hex.EncodeToString(sum[:]),
				PreconditionSummary: "The list key, name, query, and per-list view limit are validated when the action executes.",
				Arguments:           listViewArguments(input),
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	update, err := usecases.Define(
		listViewMeta(
			"list_view_update", "Update saved view",
			"Rename a saved view or replace its stored filter query for one list.",
			"list_view.update", "Update the saved view with the previous name and query.",
			usecases.RiskWrite, identity.WorkspaceUpdate,
		),
		func(ctx context.Context, ex usecases.Execution, input listViewUpdateInput) (usecases.Reply[listViewsView], error) {
			current, err := s.viewForList(ctx, ex.Actor, ex.WorkspaceID, input.ViewID, input.ListKey)
			if err != nil {
				return usecases.Reply[listViewsView]{}, err
			}
			name := current.Name
			if input.Name != nil {
				name = *input.Name
			}
			query := current.State.Query
			if input.Query != nil {
				filtered, err := filterListViewQuery(*input.Query)
				if err != nil {
					return usecases.Reply[listViewsView]{}, listViewUseCaseError(err)
				}
				query = filtered
			}
			if err := s.Update(ctx, ex.Actor, ex.WorkspaceID, current.ID, name, State{Query: query}); err != nil {
				return usecases.Reply[listViewsView]{}, listViewUseCaseError(err)
			}
			view, err := s.listViewContext(ctx, ex.Actor, ex.WorkspaceID, input.ListKey, preferences, fields)
			if err != nil {
				return usecases.Reply[listViewsView]{}, err
			}
			return usecases.Reply[listViewsView]{
				Data:      view,
				Summary:   "Updated saved view " + name + ".",
				Reference: &usecases.Reference{Type: "list_view", ID: fmt.Sprint(current.ID), Title: name, WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/{workspaceId}/lists/{list}/views/{viewId}/update",
			DecodeRequest: listViewPathRoute(true, true, false),
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/{workspaceId}/lists/{list}/views/{viewId}/rename",
			DecodeRequest: listViewPathRoute(true, true, false),
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(listViewUpdateInput)
			hash, err := s.viewPreconditionHash(ctx, ex.Actor, ex.WorkspaceID, input.ViewID, input.ListKey)
			if err != nil {
				return nil, err
			}
			return workspacetools.Proposal{
				TargetType: "list_view", TargetKey: input.ViewID,
				TargetSummary:       fmt.Sprintf("Update saved view %d", input.ViewID),
				Consequences:        "Replaces the saved view name and query; existing defaults keep pointing at the same view.",
				PreconditionHash:    hash,
				PreconditionSummary: "The saved view's current name, query, and ownership were read before the update.",
				Arguments:           listViewArguments(input),
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	apply, err := usecases.Define(
		listViewMeta(
			"list_view_apply", "Apply saved view",
			"Return the stored filter query of one saved view the caller can see so the list can apply it.",
			"", "", usecases.RiskRead, identity.WorkspaceRead,
		),
		func(ctx context.Context, ex usecases.Execution, input listViewApplyInput) (usecases.Reply[savedViewStateView], error) {
			view, err := s.viewForList(ctx, ex.Actor, ex.WorkspaceID, input.ViewID, input.ListKey)
			if err != nil {
				return usecases.Reply[savedViewStateView]{}, err
			}
			query, err := filterListViewQuery(view.State.Query)
			if err != nil {
				return usecases.Reply[savedViewStateView]{}, listViewUseCaseError(err)
			}
			return usecases.Reply[savedViewStateView]{
				Data:      savedViewStateView{ID: view.ID, Name: view.Name, Query: query},
				Summary:   "Applied saved view " + view.Name + ".",
				Reference: &usecases.Reference{Type: "list_view", ID: fmt.Sprint(view.ID), Title: view.Name, WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/{workspaceId}/lists/{list}/views/{viewId}/apply",
			DecodeRequest: listViewApplyRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	columns, err := usecases.Define(
		listViewMeta(
			"list_view_columns_set", "Set list columns",
			"Save one list's column visibility overrides and optional column order for the caller.",
			"list_view.columns.set", "Apply the previous column visibility and order for the list.",
			usecases.RiskWrite, identity.WorkspaceUpdate,
		),
		func(ctx context.Context, ex usecases.Execution, input listViewColumnsInput) (usecases.Reply[listViewsView], error) {
			if input.Reset {
				if err := preferences.Reset(ctx, ex.Actor, ex.WorkspaceID, input.ListKey); err != nil {
					return usecases.Reply[listViewsView]{}, listViewUseCaseError(err)
				}
			} else {
				defaults, err := s.ColumnDefaults(ctx, ex.Actor, ex.WorkspaceID, input.ListKey, fields)
				if err != nil {
					return usecases.Reply[listViewsView]{}, listViewUseCaseError(err)
				}
				for key := range input.Visible {
					if _, ok := defaults[key]; !ok {
						return usecases.Reply[listViewsView]{}, fmt.Errorf("%w: column %q is not part of list %s", usecases.ErrInvalidInput, key, input.ListKey)
					}
				}
				if err := preferences.ApplyView(ctx, ex.Actor, ex.WorkspaceID, input.ListKey, input.Visible, input.Order, defaults); err != nil {
					return usecases.Reply[listViewsView]{}, listViewUseCaseError(err)
				}
			}
			view, err := s.listViewContext(ctx, ex.Actor, ex.WorkspaceID, input.ListKey, preferences, fields)
			if err != nil {
				return usecases.Reply[listViewsView]{}, err
			}
			summary := "Saved column preferences for " + input.ListKey + "."
			if input.Reset {
				summary = "Reset column preferences for " + input.ListKey + "."
			}
			return usecases.Reply[listViewsView]{
				Data:      view,
				Summary:   summary,
				Reference: &usecases.Reference{Type: "list_preferences", ID: input.ListKey, WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/{workspaceId}/lists/{list}/views/columns",
			DecodeRequest: listViewPathRoute(true, false, false),
		}),
		usecases.WithPropose(func(_ context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(listViewColumnsInput)
			action := "set"
			summary := "Set column preferences for " + input.ListKey
			consequences := "Replaces the caller's column visibility overrides and column order for the selected list only."
			precondition := "Column keys and order are validated against the list's known columns when the action executes."
			if input.Reset {
				action = "reset"
				summary = "Reset column preferences for " + input.ListKey
				consequences = "Restores the default column visibility and clears the column order for the selected list only."
				precondition = "The list key is validated when the action executes and its default columns are restored."
			}
			sum := sha256.Sum256([]byte("set-list-columns-v1:" + input.ListKey + ":" + action))
			return workspacetools.Proposal{
				TargetType: "list_preferences", TargetKey: int64(ex.WorkspaceID),
				TargetSummary:       summary,
				Consequences:        consequences,
				PreconditionHash:    hex.EncodeToString(sum[:]),
				PreconditionSummary: precondition,
				Arguments:           listViewArguments(map[string]any{"listKey": input.ListKey, "visible": input.Visible, "order": input.Order, "reset": input.Reset}),
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	remove, err := usecases.Define(
		listViewMeta(
			"list_view_delete", "Delete saved view",
			"Delete one saved view the caller may change and clear any member default that pointed at it.",
			"list_view.delete", "Recreate the saved view with its previous name and query.",
			usecases.RiskWrite, identity.WorkspaceUpdate,
		),
		func(ctx context.Context, ex usecases.Execution, input listViewDeleteInput) (usecases.Reply[listViewsView], error) {
			if _, err := s.viewForList(ctx, ex.Actor, ex.WorkspaceID, input.ViewID, input.ListKey); err != nil {
				return usecases.Reply[listViewsView]{}, err
			}
			if err := s.Delete(ctx, ex.Actor, ex.WorkspaceID, input.ViewID); err != nil {
				return usecases.Reply[listViewsView]{}, listViewUseCaseError(err)
			}
			view, err := s.listViewContext(ctx, ex.Actor, ex.WorkspaceID, input.ListKey, preferences, fields)
			if err != nil {
				return usecases.Reply[listViewsView]{}, err
			}
			return usecases.Reply[listViewsView]{
				Data:      view,
				Summary:   fmt.Sprintf("Deleted saved view %d.", input.ViewID),
				Reference: &usecases.Reference{Type: "list_view", ID: fmt.Sprint(input.ViewID), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/{workspaceId}/lists/{list}/views/{viewId}/delete",
			DecodeRequest: listViewPathRoute(true, true, false),
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(listViewDeleteInput)
			hash, err := s.viewPreconditionHash(ctx, ex.Actor, ex.WorkspaceID, input.ViewID, input.ListKey)
			if err != nil {
				return nil, err
			}
			return workspacetools.Proposal{
				TargetType: "list_view", TargetKey: input.ViewID,
				TargetSummary:       fmt.Sprintf("Delete saved view %d", input.ViewID),
				Consequences:        "Removes the saved view and clears any member default pointing at it; the query cannot be recovered.",
				PreconditionHash:    hash,
				PreconditionSummary: "The saved view's current definition and ownership were read before deletion.",
				Arguments:           listViewArguments(input),
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	setDefault, err := usecases.Define(
		listViewMeta(
			"list_view_default_set", "Set default saved view",
			"Set or clear the caller's default saved view for one list; zero clears the default so the list opens in Active.",
			"list_view.default.set", "Set the previous default view again or clear it with zero.",
			usecases.RiskWrite, identity.WorkspaceUpdate,
		),
		func(ctx context.Context, ex usecases.Execution, input listViewDefaultInput) (usecases.Reply[listViewsView], error) {
			if input.ViewID < 0 {
				return usecases.Reply[listViewsView]{}, fmt.Errorf("%w: viewId is invalid", usecases.ErrInvalidInput)
			}
			if err := s.SetDefault(ctx, ex.Actor, ex.WorkspaceID, input.ListKey, input.ViewID); err != nil {
				return usecases.Reply[listViewsView]{}, listViewUseCaseError(err)
			}
			view, err := s.listViewContext(ctx, ex.Actor, ex.WorkspaceID, input.ListKey, preferences, fields)
			if err != nil {
				return usecases.Reply[listViewsView]{}, err
			}
			return usecases.Reply[listViewsView]{
				Data:      view,
				Summary:   "Updated the default saved view.",
				Reference: &usecases.Reference{Type: "list_view", ID: fmt.Sprint(input.ViewID), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/{workspaceId}/lists/{list}/views/{viewId}/default",
			DecodeRequest: listViewPathRoute(true, true, false),
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/workspaces/{workspaceId}/lists/{list}/views/clear/default",
			DecodeRequest: listViewPathRoute(true, false, true),
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(listViewDefaultInput)
			hash := sha256.Sum256([]byte(fmt.Sprintf("set-list-default-v1:%s:%d", input.ListKey, input.ViewID)))
			precondition := hex.EncodeToString(hash[:])
			summary := "Clear the default saved view for " + input.ListKey
			if input.ViewID != 0 {
				if _, err := s.viewForList(ctx, ex.Actor, ex.WorkspaceID, input.ViewID, input.ListKey); err != nil {
					return nil, err
				}
				summary = fmt.Sprintf("Set saved view %d as the default for %s", input.ViewID, input.ListKey)
			}
			return workspacetools.Proposal{
				TargetType: "list_view_default", TargetKey: int64(ex.WorkspaceID),
				TargetSummary:       summary,
				Consequences:        "Changes only the caller's default saved view for the selected list; other members' defaults are untouched.",
				PreconditionHash:    precondition,
				PreconditionSummary: "The selected view must be visible to the caller and belong to the selected list.",
				Arguments:           listViewArguments(input),
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{list, create, update, apply, columns, remove, setDefault}, nil
}
