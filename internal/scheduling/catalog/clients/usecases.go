package catalogclients

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	catalogmodel "example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	schedulingmodel "example.com/dynamis-code/apps-template/internal/scheduling/model"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type bookingListView struct {
	Bookings []bookingView `json:"bookings"`
	TimeZone string        `json:"timeZone"`
}

type bookingView struct {
	ID           string    `json:"id"`
	ResourceID   string    `json:"resourceId"`
	EntryID      string    `json:"entryId,omitempty"`
	EntryName    string    `json:"entryName,omitempty"`
	Start        time.Time `json:"start"`
	End          time.Time `json:"end"`
	Status       string    `json:"status"`
	EngagementID *string   `json:"engagementId"`
}

type nextBookingView struct {
	bookingView
	ResourceName    string `json:"resourceName"`
	EngagementLabel string `json:"engagementLabel,omitempty"`
}

type bookingMoveView struct {
	OldStart time.Time `json:"oldStart"`
	OldEnd   time.Time `json:"oldEnd"`
	NewStart time.Time `json:"newStart"`
	NewEnd   time.Time `json:"newEnd"`
	ActorID  string    `json:"actorId,omitempty"`
	MovedAt  time.Time `json:"movedAt"`
}

type bookingListInput struct {
	ResourceID string `json:"resourceId"`
}

type bookingCreateInput struct {
	ResourceID   string    `json:"resourceId"`
	EntryID      string    `json:"entryId"`
	Start        time.Time `json:"start"`
	EngagementID *string   `json:"engagementId,omitempty"`
}

type bookingHistoryInput struct {
	ResourceID string `json:"resourceId"`
	BookingID  string `json:"bookingId"`
}

type bookingMoveInput struct {
	ResourceID string    `json:"resourceId"`
	BookingID  string    `json:"bookingId"`
	Start      time.Time `json:"start"`
}

type bookingStatusInput struct {
	ResourceID string `json:"resourceId"`
	BookingID  string `json:"bookingId"`
	Status     string `json:"status"`
}

type bookingEngagementInput struct {
	BookingID    string  `json:"bookingId"`
	EngagementID *string `json:"engagementId"`
}

type bookingResult struct {
	BookingID string `json:"bookingId"`
}

func bookingViewOf(booking Booking) bookingView {
	view := bookingView{
		ID: booking.ID.String(), ResourceID: booking.ResourceID.String(),
		EntryName: booking.EntryName, Start: booking.Start, End: booking.End,
		Status: string(booking.Status),
	}
	if booking.EntryID != 0 {
		view.EntryID = booking.EntryID.String()
	}
	if booking.EngagementID != nil {
		value := booking.EngagementID.String()
		view.EngagementID = &value
	}
	return view
}

func plainBookingViewOf(booking bookingcatalog.Booking) bookingView {
	view := bookingView{
		ID: booking.ID.String(), ResourceID: booking.ResourceID.String(),
		EntryName: booking.EntryName, Start: booking.Start, End: booking.End,
		Status: string(booking.Status),
	}
	if booking.EntryID != 0 {
		view.EntryID = booking.EntryID.String()
	}
	return view
}

func bookingUseCaseMeta(id, title, description, auditAction, recovery string, risk usecases.Risk, surfaces []usecases.Surface, permissions ...identity.Permission) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: permissions, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: risk, Classification: usecases.OrdinaryAction(),
		AuditAction: auditAction, Recovery: recovery,
		SupportedSurfaces: surfaces, DefaultSurfaces: surfaces,
	}
}

type bookingHTTPProblem struct {
	status int
	code   string
	detail string
	cause  error
}

func (e bookingHTTPProblem) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return e.detail
}

func (e bookingHTTPProblem) Unwrap() error { return e.cause }

func (e bookingHTTPProblem) HTTPProblem() (int, string, string) { return e.status, e.code, e.detail }

func bookingUseCaseError(surface usecases.Surface, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, identity.ErrForbidden):
		return err
	case errors.Is(err, bookingcatalog.ErrNotFound):
		if surface == usecases.SurfaceAPI {
			return fmt.Errorf("%w: %w", identity.ErrNotFound, err)
		}
		return fmt.Errorf("%w: %w", identity.ErrForbidden, err)
	case errors.Is(err, bookingcatalog.ErrOverlap):
		cause := fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)
		if surface == usecases.SurfaceAPI {
			return bookingHTTPProblem{status: http.StatusConflict, code: "overlap", detail: "Booking overlaps another booking.", cause: cause}
		}
		if surface == usecases.SurfacePrivateUI {
			return bookingHTTPProblem{status: http.StatusUnprocessableEntity, code: "booking-overlap", detail: "The booking overlaps another booking.", cause: cause}
		}
		return cause
	case errors.Is(err, bookingcatalog.ErrInvalidTransition):
		cause := fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)
		if surface == usecases.SurfaceAPI {
			return bookingHTTPProblem{status: http.StatusConflict, code: "invalid-transition", detail: "Booking outcome cannot be changed.", cause: cause}
		}
		if surface == usecases.SurfacePrivateUI {
			return bookingHTTPProblem{status: http.StatusConflict, code: "booking-invalid-transition", detail: "This booking can no longer be changed that way.", cause: cause}
		}
		return cause
	case errors.Is(err, bookingcatalog.ErrNoDuration):
		cause := fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)
		if surface == usecases.SurfaceAPI {
			return bookingHTTPProblem{status: http.StatusUnprocessableEntity, code: "no-duration", detail: "Catalog entry has no duration.", cause: cause}
		}
		if surface == usecases.SurfacePrivateUI {
			return bookingHTTPProblem{status: http.StatusUnprocessableEntity, code: "booking-no-duration", detail: "This catalog entry has no duration.", cause: cause}
		}
		return cause
	case errors.Is(err, bookingcatalog.ErrOutsideHours):
		cause := fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)
		if surface == usecases.SurfaceAPI {
			return bookingHTTPProblem{status: http.StatusUnprocessableEntity, code: "outside-hours", detail: "Booking is outside working hours.", cause: cause}
		}
		if surface == usecases.SurfacePrivateUI {
			return bookingHTTPProblem{status: http.StatusUnprocessableEntity, code: "booking-outside-hours", detail: "The booking is outside working hours.", cause: cause}
		}
		return cause
	case errors.Is(err, bookingcatalog.ErrInvalidInput):
		cause := fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)
		if surface == usecases.SurfaceAPI {
			return bookingHTTPProblem{status: http.StatusUnprocessableEntity, code: "invalid-input", detail: "Scheduling input is invalid.", cause: cause}
		}
		if surface == usecases.SurfacePrivateUI {
			return bookingHTTPProblem{status: http.StatusUnprocessableEntity, code: "scheduling-invalid", detail: "Check the entered values, then try again.", cause: cause}
		}
		return cause
	default:
		return err
	}
}

const (
	bookingUIPrefix  = "/_internal/ui/v1"
	bookingAPIPrefix = "/api/v1"
)

func bookingEmptyRoute(*http.Request) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func bookingRouteObject(r *http.Request, pathParams ...string) (map[string]json.RawMessage, error) {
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

func bookingPathRoute(r *http.Request, pathParams ...string) (json.RawMessage, error) {
	body := make(map[string]string, len(pathParams))
	for _, name := range pathParams {
		if value := r.PathValue(name); value != "" {
			body[name] = value
		}
	}
	return json.Marshal(body)
}

func (s *Service) localBookingStart(r *http.Request, raw string) (time.Time, error) {
	workspaceID, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || workspaceID <= 0 {
		return time.Time{}, fmt.Errorf("%w: workspace is invalid", usecases.ErrInvalidInput)
	}
	var zone string
	if err := s.db.QueryRowContext(r.Context(), `SELECT time_zone FROM workspaces WHERE id = $1`, workspaceID).Scan(&zone); err != nil {
		return time.Time{}, bookingHTTPProblem{status: http.StatusInternalServerError, code: "scheduling-failed", detail: "Unable to complete the scheduling request.", cause: err}
	}
	if zone == "" {
		return time.Time{}, bookingHTTPProblem{status: http.StatusInternalServerError, code: "scheduling-failed", detail: "Unable to complete the scheduling request."}
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, bookingHTTPProblem{status: http.StatusInternalServerError, code: "scheduling-failed", detail: "Unable to complete the scheduling request.", cause: err}
	}
	start, err := time.ParseInLocation("2006-01-02T15:04", raw, location)
	if err != nil || start.Format("2006-01-02T15:04") != raw {
		return time.Time{}, fmt.Errorf("%w: start is invalid", usecases.ErrInvalidInput)
	}
	return start, nil
}

func (s *Service) bookingStartUIRoute(r *http.Request, pathParams ...string) (json.RawMessage, error) {
	body, err := bookingRouteObject(r, pathParams...)
	if err != nil {
		return nil, err
	}
	if raw, ok := body["start"]; ok && len(raw) > 0 && string(raw) != "null" {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, err
		}
		start, err := s.localBookingStart(r, value)
		if err != nil {
			return nil, err
		}
		encoded, err := json.Marshal(start)
		if err != nil {
			return nil, err
		}
		body["start"] = encoded
	}
	return json.Marshal(body)
}

func bookingEngagementUIRoute(r *http.Request) (json.RawMessage, error) {
	body, err := bookingRouteObject(r, "bookingId")
	if err != nil {
		return nil, err
	}
	if _, ok := body["engagementId"]; !ok {
		body["engagementId"] = json.RawMessage("null")
	}
	return json.Marshal(body)
}

func bookingProposal(targetKey int64, summary, consequences, precondition string, arguments any) (workspacetools.Proposal, error) {
	raw, err := json.Marshal(arguments)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	sum := sha256.Sum256([]byte(precondition))
	return workspacetools.Proposal{
		TargetType: "scheduling_booking", TargetKey: targetKey, TargetSummary: summary,
		Consequences: consequences, PreconditionHash: hex.EncodeToString(sum[:]),
		PreconditionSummary: summary, Arguments: raw,
	}, nil
}

func parseOptionalEngagementID(raw *string) (*engagement.ID, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	parsed := engagement.ParseID(*raw)
	if parsed <= 0 {
		return nil, fmt.Errorf("%w: engagementId is invalid", usecases.ErrInvalidInput)
	}
	return &parsed, nil
}

// UseCases registers scheduling booking use cases on the shared registry. The
// clients-aware booking service supplies engagement links, labels, and resource
// access masking on top of the base booking service.
func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	if s == nil || s.Service == nil {
		return nil, errors.New("scheduling booking use cases require the booking service")
	}
	both := []usecases.Surface{usecases.SurfaceAPI, usecases.SurfacePrivateUI, usecases.SurfaceAssistant}
	next, err := usecases.Define(bookingUseCaseMeta(
		"scheduling_next_booking_get_v1", "Read next booking",
		"Read the earliest upcoming booked scheduling appointment with visible resource and engagement labels.",
		"", "", usecases.RiskRead, []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAssistant},
		"bookings:read", "scheduling_resources:read",
	), func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[*nextBookingView], error) {
		booking, err := s.NextBooking(ctx, ex.Actor, ex.WorkspaceID, time.Now())
		if err != nil {
			return usecases.Reply[*nextBookingView]{}, bookingUseCaseError(ex.Surface, err)
		}
		if booking == nil {
			return usecases.Reply[*nextBookingView]{Summary: "No upcoming booking."}, nil
		}
		view := &nextBookingView{
			bookingView:  plainBookingViewOf(booking.Booking),
			ResourceName: booking.ResourceName, EngagementLabel: booking.EngagementLabel,
		}
		return usecases.Reply[*nextBookingView]{
			Data:      view,
			Summary:   "Read the next booking for " + booking.EntryName + ".",
			Reference: &usecases.Reference{Type: "scheduling_booking", ID: booking.ID.String(), Title: booking.EntryName},
		}, nil
	},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path:          bookingUIPrefix + "/workspaces/{workspaceId}/scheduling/next-booking",
			DecodeRequest: bookingEmptyRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	list, err := usecases.Define(bookingUseCaseMeta(
		"scheduling_bookings_list_v1", "List scheduling bookings",
		"List one resource's schedule in the workspace time zone, including visible engagement links.",
		"", "", usecases.RiskRead, both,
		"bookings:read", "scheduling_resources:read",
	), func(ctx context.Context, ex usecases.Execution, input bookingListInput) (usecases.Reply[bookingListView], error) {
		resourceID := schedulingmodel.ParseResourceID(input.ResourceID)
		if resourceID <= 0 {
			return usecases.Reply[bookingListView]{}, fmt.Errorf("%w: resourceId is invalid", usecases.ErrInvalidInput)
		}
		bookings, zone, err := s.Schedule(ctx, ex.Actor, ex.WorkspaceID, resourceID)
		if err != nil {
			return usecases.Reply[bookingListView]{}, bookingUseCaseError(ex.Surface, err)
		}
		views := make([]bookingView, 0, len(bookings))
		for _, booking := range bookings {
			views = append(views, bookingViewOf(booking))
		}
		return usecases.Reply[bookingListView]{
			Data:    bookingListView{Bookings: views, TimeZone: zone},
			Summary: fmt.Sprintf("Listed %d booking(s) in %s.", len(views), zone),
		}, nil
	},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path:          bookingAPIPrefix + "/workspaces/{workspaceId}/scheduling/resources/{resourceId}/bookings",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) { return bookingPathRoute(r, "resourceId") },
		}),
	)
	if err != nil {
		return nil, err
	}
	create, err := usecases.Define(bookingUseCaseMeta(
		"scheduling_booking_create_v1", "Create scheduling booking",
		"Book one catalog entry on a scheduling resource within working hours, optionally linked to an engagement.",
		"scheduling_booking.create", "Change the booking status to cancelled or move it to another available time.",
		usecases.RiskWrite, both,
		"bookings:create", "bookings:read", "working_hours:read", "scheduling_resources:read", "catalog_entries:read",
	), func(ctx context.Context, ex usecases.Execution, input bookingCreateInput) (usecases.Reply[bookingView], error) {
		resourceID := schedulingmodel.ParseResourceID(input.ResourceID)
		entryID := catalogmodel.ParseEntryID(input.EntryID)
		if resourceID <= 0 || entryID <= 0 {
			return usecases.Reply[bookingView]{}, fmt.Errorf("%w: resourceId and entryId are required", usecases.ErrInvalidInput)
		}
		if input.Start.IsZero() {
			return usecases.Reply[bookingView]{}, fmt.Errorf("%w: start is required", usecases.ErrInvalidInput)
		}
		link, err := parseOptionalEngagementID(input.EngagementID)
		if err != nil {
			return usecases.Reply[bookingView]{}, err
		}
		booking, err := s.BookWithEngagement(ctx, ex.Actor, ex.WorkspaceID, resourceID, entryID, input.Start, link)
		if err != nil {
			return usecases.Reply[bookingView]{}, bookingUseCaseError(ex.Surface, err)
		}
		view := bookingViewOf(booking)
		return usecases.Reply[bookingView]{
			Data:      view,
			Summary:   "Booked " + booking.EntryName + " on " + booking.Start.Format(time.RFC3339) + ".",
			Reference: &usecases.Reference{Type: "scheduling_booking", ID: booking.ID.String(), Title: booking.EntryName},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(bookingCreateInput)
		resourceID := schedulingmodel.ParseResourceID(input.ResourceID)
		entryID := catalogmodel.ParseEntryID(input.EntryID)
		if resourceID <= 0 || entryID <= 0 || input.Start.IsZero() {
			return nil, fmt.Errorf("%w: resourceId, entryId, and start are required", usecases.ErrInvalidInput)
		}
		if _, err := parseOptionalEngagementID(input.EngagementID); err != nil {
			return nil, err
		}
		return bookingProposal(0, "Book "+input.EntryID+" on "+input.ResourceID,
			"Creates one booking when the resource is free and the time is within working hours.",
			fmt.Sprintf("scheduling-booking-create-v1:%s:%s:%s", resourceID, entryID, input.Start.UTC().Format(time.RFC3339Nano)), input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path:          bookingAPIPrefix + "/workspaces/{workspaceId}/scheduling/resources/{resourceId}/bookings",
			SuccessStatus: http.StatusCreated,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				body, err := bookingRouteObject(r, "resourceId")
				if err != nil {
					return nil, err
				}
				return json.Marshal(body)
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          bookingUIPrefix + "/workspaces/{workspaceId}/scheduling/{resourceId}/bookings",
			SuccessStatus: http.StatusCreated,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return s.bookingStartUIRoute(r, "resourceId")
			},
		}),
	)
	if err != nil {
		return nil, err
	}
	history, err := usecases.Define(bookingUseCaseMeta(
		"scheduling_booking_history_get_v1", "Read booking move history",
		"Read the move history for one scheduling booking, newest moves in recorded order.",
		"", "", usecases.RiskRead, both,
		"bookings:read", "scheduling_resources:read",
	), func(ctx context.Context, ex usecases.Execution, input bookingHistoryInput) (usecases.Reply[[]bookingMoveView], error) {
		resourceID := schedulingmodel.ParseResourceID(input.ResourceID)
		bookingID := bookingcatalog.ParseBookingID(input.BookingID)
		if resourceID <= 0 || bookingID <= 0 {
			return usecases.Reply[[]bookingMoveView]{}, fmt.Errorf("%w: resourceId and bookingId are required", usecases.ErrInvalidInput)
		}
		moves, err := s.BookingHistory(ctx, ex.Actor, ex.WorkspaceID, resourceID, bookingID)
		if err != nil {
			return usecases.Reply[[]bookingMoveView]{}, bookingUseCaseError(ex.Surface, err)
		}
		views := make([]bookingMoveView, 0, len(moves))
		for _, move := range moves {
			view := bookingMoveView{
				OldStart: move.OldStart, OldEnd: move.OldEnd,
				NewStart: move.NewStart, NewEnd: move.NewEnd, MovedAt: move.MovedAt,
			}
			if move.ActorID != 0 {
				view.ActorID = move.ActorID.String()
			}
			views = append(views, view)
		}
		return usecases.Reply[[]bookingMoveView]{
			Data:      views,
			Summary:   fmt.Sprintf("Listed %d booking move(s).", len(views)),
			Reference: &usecases.Reference{Type: "scheduling_booking", ID: bookingID.String()},
		}, nil
	},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet,
			Path: bookingAPIPrefix + "/workspaces/{workspaceId}/scheduling/resources/{resourceId}/bookings/{bookingId}/history",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return bookingPathRoute(r, "resourceId", "bookingId")
			},
		}),
	)
	if err != nil {
		return nil, err
	}
	move, err := usecases.Define(bookingUseCaseMeta(
		"scheduling_booking_move_v1", "Move scheduling booking",
		"Move one active booking to a new start time within working hours and free of overlaps.",
		"scheduling_booking.move", "Move the booking back to its previous start time.",
		usecases.RiskWrite, both,
		"bookings:update", "bookings:read", "working_hours:read", "scheduling_resources:read",
	), func(ctx context.Context, ex usecases.Execution, input bookingMoveInput) (usecases.Reply[bookingResult], error) {
		resourceID := schedulingmodel.ParseResourceID(input.ResourceID)
		bookingID := bookingcatalog.ParseBookingID(input.BookingID)
		if resourceID <= 0 || bookingID <= 0 || input.Start.IsZero() {
			return usecases.Reply[bookingResult]{}, fmt.Errorf("%w: resourceId, bookingId, and start are required", usecases.ErrInvalidInput)
		}
		if err := s.MoveBooking(ctx, ex.Actor, ex.WorkspaceID, resourceID, bookingID, input.Start); err != nil {
			return usecases.Reply[bookingResult]{}, bookingUseCaseError(ex.Surface, err)
		}
		return usecases.Reply[bookingResult]{
			Data:      bookingResult{BookingID: bookingID.String()},
			Summary:   "Moved scheduling booking " + bookingID.String() + ".",
			Reference: &usecases.Reference{Type: "scheduling_booking", ID: bookingID.String()},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(bookingMoveInput)
		resourceID := schedulingmodel.ParseResourceID(input.ResourceID)
		bookingID := bookingcatalog.ParseBookingID(input.BookingID)
		if resourceID <= 0 || bookingID <= 0 || input.Start.IsZero() {
			return nil, fmt.Errorf("%w: resourceId, bookingId, and start are required", usecases.ErrInvalidInput)
		}
		return bookingProposal(int64(bookingID), "Move scheduling booking "+input.BookingID,
			"Moves one booking to a new start time, recording move history.",
			fmt.Sprintf("scheduling-booking-move-v1:%s:%s:%s", resourceID, bookingID, input.Start.UTC().Format(time.RFC3339Nano)), input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPut,
			Path:          bookingAPIPrefix + "/workspaces/{workspaceId}/scheduling/resources/{resourceId}/bookings/{bookingId}/move",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				body, err := bookingRouteObject(r, "resourceId", "bookingId")
				if err != nil {
					return nil, err
				}
				return json.Marshal(body)
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: bookingUIPrefix + "/workspaces/{workspaceId}/scheduling/{resourceId}/bookings/{bookingId}/move",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return s.bookingStartUIRoute(r, "resourceId", "bookingId")
			},
		}),
	)
	if err != nil {
		return nil, err
	}
	status, err := usecases.Define(bookingUseCaseMeta(
		"scheduling_booking_status_set_v1", "Set scheduling booking status",
		"Change a booked appointment to done, cancelled, or no-show. Terminal outcomes cannot change again.",
		"scheduling_booking.status", "A terminal booking outcome cannot be reversed in-app.",
		usecases.RiskWrite, both,
		"bookings:update", "scheduling_resources:read",
	), func(ctx context.Context, ex usecases.Execution, input bookingStatusInput) (usecases.Reply[bookingResult], error) {
		resourceID := schedulingmodel.ParseResourceID(input.ResourceID)
		bookingID := bookingcatalog.ParseBookingID(input.BookingID)
		if resourceID <= 0 || bookingID <= 0 {
			return usecases.Reply[bookingResult]{}, fmt.Errorf("%w: resourceId and bookingId are required", usecases.ErrInvalidInput)
		}
		if err := s.SetBookingStatus(ctx, ex.Actor, ex.WorkspaceID, resourceID, bookingID, bookingcatalog.BookingStatus(input.Status)); err != nil {
			if (errors.Is(err, bookingcatalog.ErrNotFound) || errors.Is(err, bookingcatalog.ErrInvalidTransition)) && !ex.Actor.Permissions["bookings:read"] {
				return usecases.Reply[bookingResult]{
					Summary: "Set scheduling booking " + bookingID.String() + " to " + input.Status + ".",
				}, nil
			}
			return usecases.Reply[bookingResult]{}, bookingUseCaseError(ex.Surface, err)
		}
		return usecases.Reply[bookingResult]{
			Data:      bookingResult{BookingID: bookingID.String()},
			Summary:   "Set scheduling booking " + bookingID.String() + " to " + input.Status + ".",
			Reference: &usecases.Reference{Type: "scheduling_booking", ID: bookingID.String()},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(bookingStatusInput)
		resourceID := schedulingmodel.ParseResourceID(input.ResourceID)
		bookingID := bookingcatalog.ParseBookingID(input.BookingID)
		if resourceID <= 0 || bookingID <= 0 || input.Status == "" {
			return nil, fmt.Errorf("%w: resourceId, bookingId, and status are required", usecases.ErrInvalidInput)
		}
		return bookingProposal(int64(bookingID), "Set scheduling booking "+input.BookingID+" to "+input.Status,
			"Marks one booking with a terminal outcome; the change cannot be reversed in-app.",
			fmt.Sprintf("scheduling-booking-status-v1:%s:%s:%s", resourceID, bookingID, input.Status), input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPut,
			Path:          bookingAPIPrefix + "/workspaces/{workspaceId}/scheduling/resources/{resourceId}/bookings/{bookingId}/status",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				body, err := bookingRouteObject(r, "resourceId", "bookingId")
				if err != nil {
					return nil, err
				}
				return json.Marshal(body)
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: bookingUIPrefix + "/workspaces/{workspaceId}/scheduling/{resourceId}/bookings/{bookingId}/status",
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				body, err := bookingRouteObject(r, "resourceId", "bookingId")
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
	engagementSet, err := usecases.Define(bookingUseCaseMeta(
		"scheduling_booking_engagement_set_v1", "Link booking engagement",
		"Link one scheduling booking to an authorized engagement, or clear the link with a null or empty engagementId.",
		"scheduling_booking.engagement", "Set a different engagement or clear the link with a null engagementId.",
		usecases.RiskWrite, both,
		"bookings:update", "engagements:read",
	), func(ctx context.Context, ex usecases.Execution, input bookingEngagementInput) (usecases.Reply[bookingResult], error) {
		bookingID := bookingcatalog.ParseBookingID(input.BookingID)
		if bookingID <= 0 {
			return usecases.Reply[bookingResult]{}, fmt.Errorf("%w: bookingId is invalid", usecases.ErrInvalidInput)
		}
		link, err := parseOptionalEngagementID(input.EngagementID)
		if err != nil {
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[bookingResult]{}, bookingUseCaseError(ex.Surface, bookingcatalog.ErrInvalidInput)
			}
			return usecases.Reply[bookingResult]{}, err
		}
		if err := s.SetEngagement(ctx, ex.Actor, ex.WorkspaceID, bookingID, link); err != nil {
			if ex.Surface == usecases.SurfacePrivateUI && errors.Is(err, bookingcatalog.ErrNotFound) && !ex.Actor.Permissions["bookings:read"] {
				return usecases.Reply[bookingResult]{
					Summary: "Updated engagement link for scheduling booking " + bookingID.String() + ".",
				}, nil
			}
			return usecases.Reply[bookingResult]{}, bookingUseCaseError(ex.Surface, err)
		}
		return usecases.Reply[bookingResult]{
			Data:      bookingResult{BookingID: bookingID.String()},
			Summary:   "Updated engagement link for scheduling booking " + bookingID.String() + ".",
			Reference: &usecases.Reference{Type: "scheduling_booking", ID: bookingID.String()},
		}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(bookingEngagementInput)
		bookingID := bookingcatalog.ParseBookingID(input.BookingID)
		if bookingID <= 0 {
			return nil, fmt.Errorf("%w: bookingId is invalid", usecases.ErrInvalidInput)
		}
		if _, err := parseOptionalEngagementID(input.EngagementID); err != nil {
			return nil, err
		}
		label := "none"
		if input.EngagementID != nil && strings.TrimSpace(*input.EngagementID) != "" {
			label = strings.TrimSpace(*input.EngagementID)
		}
		return bookingProposal(int64(bookingID), "Link scheduling booking "+input.BookingID+" to engagement "+label,
			"Changes the engagement linked to one booking, affecting reminders and engagement labels.",
			fmt.Sprintf("scheduling-booking-engagement-v1:%s:%s", bookingID, label), input)
	}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPut,
			Path:          bookingAPIPrefix + "/workspaces/{workspaceId}/scheduling/bookings/{bookingId}/engagement",
			SuccessStatus: http.StatusNoContent,
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				body, err := bookingRouteObject(r, "bookingId")
				if err != nil {
					return nil, err
				}
				if _, ok := body["engagementId"]; !ok {
					body["engagementId"] = json.RawMessage(`"missing"`)
				}
				return json.Marshal(body)
			},
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          bookingUIPrefix + "/workspaces/{workspaceId}/scheduling/bookings/{bookingId}/engagement",
			DecodeRequest: bookingEngagementUIRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{next, list, create, history, move, status, engagementSet}, nil
}
