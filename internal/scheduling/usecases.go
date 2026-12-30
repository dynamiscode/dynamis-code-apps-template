package scheduling

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type schedulingResourcesView struct {
	Resources []schedulingResourceView `json:"resources"`
	TimeZone  string                   `json:"timeZone"`
}

type schedulingResourceView struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	UserID       *string        `json:"userId"`
	WorkingHours []WorkingHours `json:"workingHours"`
	noContent    bool
}

func (v schedulingResourceView) HTTPStatusCode() int {
	if v.noContent {
		return http.StatusNoContent
	}
	return 0
}

type schedulingResourceCreateInput struct {
	Name   string  `json:"name"`
	UserID *string `json:"userId,omitempty"`
}

type schedulingResourceUpdateInput struct {
	ResourceID string  `json:"resourceId"`
	Name       string  `json:"name"`
	UserID     *string `json:"userId,omitempty"`
}

type schedulingResourceInput struct {
	ResourceID string `json:"resourceId"`
}

type schedulingResourceResult struct {
	ResourceID string `json:"resourceId"`
}

type schedulingHoursInput struct {
	ResourceID string         `json:"resourceId"`
	Hours      []WorkingHours `json:"hours"`
	Expected   *HoursSnapshot `json:"expected,omitempty"`
}

type schedulingTimeZoneInput struct {
	TimeZone string `json:"timeZone"`
}

type schedulingTimeZoneResult struct {
	TimeZone string `json:"timeZone"`
}

func schedulingResourceViewOf(resource Resource) schedulingResourceView {
	view := schedulingResourceView{
		ID: resource.ID.String(), Name: resource.Name,
		WorkingHours: make([]WorkingHours, 0, len(resource.WorkingHours)),
	}
	view.WorkingHours = append(view.WorkingHours, resource.WorkingHours...)
	if resource.UserID != nil {
		value := resource.UserID.String()
		view.UserID = &value
	}
	return view
}

const (
	schedulingUIPrefix  = "/_internal/ui/v1"
	schedulingAPIPrefix = "/api/v1"
)

func schedulingEmptyRoute(*http.Request) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func schedulingRouteObject(r *http.Request, pathParams ...string) (map[string]json.RawMessage, error) {
	raw, err := usecases.DefaultJSONRoute(r)
	if err != nil {
		return nil, err
	}
	body := map[string]json.RawMessage{}
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil {
			return nil, err
		}
		if body == nil {
			body = map[string]json.RawMessage{}
		}
	}
	for _, name := range pathParams {
		if value := r.PathValue(name); value != "" {
			encoded, err := json.Marshal(value)
			if err != nil {
				return nil, err
			}
			body[name] = encoded
		}
	}
	return body, nil
}

func schedulingHoursUIRoute(r *http.Request) (json.RawMessage, error) {
	body, err := schedulingRouteObject(r, "resourceId")
	if err != nil {
		return nil, err
	}
	rows := []WorkingHours{}
	if raw, ok := body["hours"]; ok && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &rows); err != nil {
			return nil, err
		}
	}
	filtered := make([]WorkingHours, 0, len(rows))
	for _, row := range rows {
		if strings.TrimSpace(row.Start) == "" && strings.TrimSpace(row.End) == "" {
			continue
		}
		filtered = append(filtered, row)
	}
	encoded, err := json.Marshal(filtered)
	if err != nil {
		return nil, err
	}
	body["hours"] = encoded
	return json.Marshal(body)
}

func schedulingUseCaseMeta(id, title, description, auditAction, recovery string, risk usecases.Risk, permissions ...identity.Permission) usecases.Meta {
	surfaces := []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceAssistant}
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: permissions, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: risk, Classification: usecases.OrdinaryAction(),
		AuditAction: auditAction, Recovery: recovery,
		SupportedSurfaces: surfaces, DefaultSurfaces: surfaces,
	}
}

type schedulingHTTPProblem struct {
	status int
	code   string
	detail string
	cause  error
}

func (e schedulingHTTPProblem) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return e.detail
}

func (e schedulingHTTPProblem) Unwrap() error { return e.cause }

func (e schedulingHTTPProblem) HTTPProblem() (int, string, string) { return e.status, e.code, e.detail }

func schedulingUseCaseError(surface usecases.Surface, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, identity.ErrForbidden):
		return err
	case errors.Is(err, ErrHoursChanged):
		return schedulingHTTPProblem{status: http.StatusConflict, code: "scheduling-hours-changed", detail: "Review the current schedule before replacing working hours.", cause: err}
	case errors.Is(err, ErrNotFound):
		if surface == usecases.SurfaceAPI {
			return fmt.Errorf("%w: %w", identity.ErrNotFound, err)
		}
		if surface == usecases.SurfacePrivateUI {
			return schedulingHTTPProblem{status: http.StatusNotFound, code: "scheduling-not-found", detail: "The requested resource or booking was not found.", cause: err}
		}
		return fmt.Errorf("%w: %w", identity.ErrForbidden, err)
	case errors.Is(err, ErrInvalidInput):
		cause := fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)
		if surface == usecases.SurfaceAPI {
			return schedulingHTTPProblem{status: http.StatusUnprocessableEntity, code: "invalid-input", detail: "Scheduling input is invalid.", cause: cause}
		}
		if surface == usecases.SurfacePrivateUI {
			return schedulingHTTPProblem{status: http.StatusUnprocessableEntity, code: "scheduling-invalid", detail: "Check the entered values, then try again.", cause: cause}
		}
		return cause
	default:
		return err
	}
}

func parseOptionalUserID(raw *string) (*identity.UserID, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	parsed, err := identity.ParseUserID(*raw)
	if err != nil {
		return nil, fmt.Errorf("%w: userId is invalid", usecases.ErrInvalidInput)
	}
	return &parsed, nil
}

func schedulingProposal(targetType string, targetKey int64, summary, consequences, precondition string, arguments any) (workspacetools.Proposal, error) {
	raw, err := json.Marshal(arguments)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	sum := sha256.Sum256([]byte(precondition))
	return workspacetools.Proposal{
		TargetType: targetType, TargetKey: targetKey, TargetSummary: summary,
		Consequences: consequences, PreconditionHash: hex.EncodeToString(sum[:]),
		PreconditionSummary: summary, Arguments: raw,
	}, nil
}

// UseCases registers scheduling resource, working-hours, and time-zone use
// cases on the shared registry. The service retains permission checks,
// feature gates, and input validation inside each transaction.
func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("scheduling use cases require the scheduling service")
	}
	list, err := usecases.Define(schedulingUseCaseMeta(
		"scheduling_resources_list", "List scheduling resources",
		"List workspace scheduling resources, their visible working hours, and the workspace time zone.",
		"", "", usecases.RiskRead,
		"scheduling_resources:read",
	), func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[schedulingResourcesView], error) {
		resources, zone, err := s.List(ctx, ex.Actor, ex.WorkspaceID)
		if err != nil {
			return usecases.Reply[schedulingResourcesView]{}, schedulingUseCaseError(ex.Surface, err)
		}
		views := make([]schedulingResourceView, 0, len(resources))
		for _, resource := range resources {
			views = append(views, schedulingResourceViewOf(resource))
		}
		return usecases.Reply[schedulingResourcesView]{
			Data:    schedulingResourcesView{Resources: views, TimeZone: zone},
			Summary: fmt.Sprintf("Listed %d scheduling resource(s).", len(views)),
		}, nil
	},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path:          schedulingAPIPrefix + "/workspaces/{workspaceId}/scheduling/resources",
			DecodeRequest: schedulingEmptyRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path:          schedulingUIPrefix + "/workspaces/{workspaceId}/scheduling",
			DecodeRequest: schedulingEmptyRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	create, err := usecases.Define(schedulingUseCaseMeta(
		"scheduling_resource_create", "Create scheduling resource",
		"Create one workspace scheduling resource, optionally assigned to a workspace member.",
		"scheduling_resource.create", "Update or stop using the created resource; resources have no delete action.",
		usecases.RiskWrite,
		"scheduling_resources:create",
	), func(ctx context.Context, ex usecases.Execution, input schedulingResourceCreateInput) (usecases.Reply[schedulingResourceView], error) {
		user, err := parseOptionalUserID(input.UserID)
		if err != nil {
			return usecases.Reply[schedulingResourceView]{}, err
		}
		resource, err := s.Create(ctx, ex.Actor, ex.WorkspaceID, input.Name, user)
		if err != nil {
			return usecases.Reply[schedulingResourceView]{}, schedulingUseCaseError(ex.Surface, err)
		}
		view := schedulingResourceViewOf(resource)
		if ex.Surface == usecases.SurfaceAPI && !ex.Actor.Permissions["scheduling_resources:read"] {
			view.noContent = true
		}
		return usecases.Reply[schedulingResourceView]{
			Data:      view,
			Summary:   "Created scheduling resource " + resource.Name + ".",
			Reference: &usecases.Reference{Type: "scheduling_resource", ID: resource.ID.String(), Title: resource.Name},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(schedulingResourceCreateInput)
		return schedulingProposal("scheduling_resource", 0, "Create scheduling resource "+input.Name,
			"Adds one resource to the workspace scheduling board.", "scheduling-resource-create-v1:"+input.Name, input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path:          schedulingAPIPrefix + "/workspaces/{workspaceId}/scheduling/resources",
			SuccessStatus: http.StatusCreated,
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          schedulingUIPrefix + "/workspaces/{workspaceId}/scheduling",
			SuccessStatus: http.StatusCreated,
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	update, err := usecases.Define(schedulingUseCaseMeta(
		"scheduling_resource_update", "Update scheduling resource",
		"Update one workspace scheduling resource name or member assignment.",
		"scheduling_resource.update", "Update the resource again with its previous name and assignment.",
		usecases.RiskWrite,
		"scheduling_resources:update", "members:read",
	), func(ctx context.Context, ex usecases.Execution, input schedulingResourceUpdateInput) (usecases.Reply[schedulingResourceResult], error) {
		resourceID := ParseResourceID(input.ResourceID)
		if resourceID <= 0 {
			if !ex.Actor.Permissions["scheduling_resources:read"] {
				return usecases.Reply[schedulingResourceResult]{
					Summary: "Updated scheduling resource " + input.ResourceID + ".",
				}, nil
			}
			return usecases.Reply[schedulingResourceResult]{}, schedulingUseCaseError(ex.Surface, ErrNotFound)
		}
		user, err := parseOptionalUserID(input.UserID)
		if err != nil {
			return usecases.Reply[schedulingResourceResult]{}, err
		}
		if err := s.Update(ctx, ex.Actor, ex.WorkspaceID, resourceID, input.Name, user); err != nil {
			if errors.Is(err, ErrNotFound) && !ex.Actor.Permissions["scheduling_resources:read"] {
				return usecases.Reply[schedulingResourceResult]{
					Summary: "Updated scheduling resource " + resourceID.String() + ".",
				}, nil
			}
			return usecases.Reply[schedulingResourceResult]{}, schedulingUseCaseError(ex.Surface, err)
		}
		return usecases.Reply[schedulingResourceResult]{
			Data:      schedulingResourceResult{ResourceID: resourceID.String()},
			Summary:   "Updated scheduling resource " + resourceID.String() + ".",
			Reference: &usecases.Reference{Type: "scheduling_resource", ID: resourceID.String()},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(schedulingResourceUpdateInput)
		resourceID := ParseResourceID(input.ResourceID)
		if resourceID <= 0 {
			return nil, fmt.Errorf("%w: resourceId is invalid", usecases.ErrInvalidInput)
		}
		return schedulingProposal("scheduling_resource", int64(resourceID), "Update scheduling resource "+input.ResourceID,
			"Changes the name or member assignment of one scheduling resource.",
			"scheduling-resource-update-v1:"+resourceID.String(), input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPut,
			Path:          schedulingAPIPrefix + "/workspaces/{workspaceId}/scheduling/resources/{resourceId}",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				body, err := schedulingRouteObject(r, "resourceId")
				if err != nil {
					return nil, err
				}
				return json.Marshal(body)
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: schedulingUIPrefix + "/workspaces/{workspaceId}/scheduling/{resourceId}/edit",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				body, err := schedulingRouteObject(r, "resourceId")
				if err != nil {
					return nil, err
				}
				return json.Marshal(body)
			},
		}),
	)
	if err != nil {
		return nil, err
	}
	hours, err := usecases.Define(schedulingUseCaseMeta(
		"scheduling_hours_set", "Set scheduling working hours",
		"Replace one scheduling resource's weekly working hours with non-overlapping weekday ranges.",
		"scheduling_hours.update", "Set the resource's previous working hours again.",
		usecases.RiskWrite,
		"working_hours:update", "scheduling_resources:read",
	), func(ctx context.Context, ex usecases.Execution, input schedulingHoursInput) (usecases.Reply[schedulingResourceResult], error) {
		resourceID := ParseResourceID(input.ResourceID)
		if resourceID <= 0 {
			return usecases.Reply[schedulingResourceResult]{}, fmt.Errorf("%w: resourceId is invalid", usecases.ErrInvalidInput)
		}
		if input.Hours == nil {
			return usecases.Reply[schedulingResourceResult]{}, fmt.Errorf("%w: hours are required", usecases.ErrInvalidInput)
		}
		if err := s.ReplaceWorkingHours(ctx, ex.Actor, ex.WorkspaceID, resourceID, input.Hours, input.Expected); err != nil {
			return usecases.Reply[schedulingResourceResult]{}, schedulingUseCaseError(ex.Surface, err)
		}
		return usecases.Reply[schedulingResourceResult]{
			Data:      schedulingResourceResult{ResourceID: resourceID.String()},
			Summary:   "Replaced working hours for scheduling resource " + resourceID.String() + ".",
			Reference: &usecases.Reference{Type: "scheduling_resource", ID: resourceID.String()},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(schedulingHoursInput)
		resourceID := ParseResourceID(input.ResourceID)
		if resourceID <= 0 {
			return nil, fmt.Errorf("%w: resourceId is invalid", usecases.ErrInvalidInput)
		}
		return schedulingProposal("scheduling_resource", int64(resourceID), "Set working hours for "+input.ResourceID,
			"Replaces the resource's weekly working hours, affecting which bookings are allowed.",
			"scheduling-hours-set-v1:"+resourceID.String(), input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPut,
			Path:          schedulingAPIPrefix + "/workspaces/{workspaceId}/scheduling/resources/{resourceId}/working-hours",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				body, err := schedulingRouteObject(r, "resourceId")
				if err != nil {
					return nil, err
				}
				return json.Marshal(body)
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          schedulingUIPrefix + "/workspaces/{workspaceId}/scheduling/{resourceId}/working-hours",
			DecodeRequest: schedulingHoursUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	timeZone, err := usecases.Define(schedulingUseCaseMeta(
		"scheduling_timezone_set", "Set scheduling time zone",
		"Set the workspace IANA time zone used to interpret working hours and booking times.",
		"scheduling_timezone.update", "Set the previous workspace time zone again.",
		usecases.RiskWrite,
		"working_hours:update",
	), func(ctx context.Context, ex usecases.Execution, input schedulingTimeZoneInput) (usecases.Reply[schedulingTimeZoneResult], error) {
		if err := s.SetTimeZone(ctx, ex.Actor, ex.WorkspaceID, input.TimeZone); err != nil {
			if ex.Surface == usecases.SurfacePrivateUI && errors.Is(err, ErrInvalidInput) {
				return usecases.Reply[schedulingTimeZoneResult]{}, schedulingHTTPProblem{status: http.StatusUnprocessableEntity, code: "scheduling-invalid-zone", detail: "Enter a valid IANA time zone, such as America/Bogota.", cause: err}
			}
			return usecases.Reply[schedulingTimeZoneResult]{}, schedulingUseCaseError(ex.Surface, err)
		}
		return usecases.Reply[schedulingTimeZoneResult]{
			Data:      schedulingTimeZoneResult{TimeZone: input.TimeZone},
			Summary:   "Set workspace time zone to " + input.TimeZone + ".",
			Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String()},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(schedulingTimeZoneInput)
		return schedulingProposal("workspace", 0, "Set workspace time zone to "+input.TimeZone,
			"Changes the workspace time zone used to interpret working hours and booking times.",
			"scheduling-timezone-set-v1:"+input.TimeZone, input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPut,
			Path:          schedulingAPIPrefix + "/workspaces/{workspaceId}/scheduling/time-zone",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          schedulingUIPrefix + "/workspaces/{workspaceId}/scheduling/time-zone",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{list, create, update, hours, timeZone}, nil
}
