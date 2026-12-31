package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	catalogscheduling "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
)

// Resource schedule contract (DCS-409): the browser returns only to
// /workspaces/$workspaceId/scheduling. Go owns the page via
// GET /_internal/ui/v1/workspaces/{workspaceId}/scheduling (workspace time
// zone, resources with working hours and bookings, catalog-entry and
// engagement pickers, member list, and Go-computed permission facts) and
// the session+CSRF mutations POST on the same path (resource create),
// .../time-zone, .../{resourceId}/edit, .../{resourceId}/working-hours,
// .../{resourceId}/bookings (book), .../{resourceId}/bookings/{bookingId}/move,
// .../{resourceId}/bookings/{bookingId}/status, and
// .../bookings/{bookingId}/engagement. Booking start times travel as naive
// local strings ("2006-01-02T15:04") and are parsed in the workspace zone
// Go-side; overlap and outside-hours are rejected by the booking services
// and surfaced as honest 422 problems. The BFF carries no permission rule:
// every operation rechecks current permissions, and the domain services
// recheck them again in their transactions, exactly as the legacy page.

type schedulingResourcesService interface {
	List(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]scheduling.Resource, string, error)
	Create(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, name string, user *identity.UserID) (scheduling.Resource, error)
	Update(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, resource scheduling.ResourceID, name string, user *identity.UserID) error
	SetTimeZone(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, zone string) error
	ReplaceWorkingHours(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, resource scheduling.ResourceID, hours []scheduling.WorkingHours, expected *scheduling.HoursSnapshot) error
}

type schedulingBookingsService interface {
	Schedule(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, resource scheduling.ResourceID) ([]catalogscheduling.Booking, string, error)
	BookingHistory(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, resource scheduling.ResourceID, booking catalogscheduling.BookingID) ([]catalogscheduling.BookingMove, error)
	SetBookingStatus(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, resource scheduling.ResourceID, booking catalogscheduling.BookingID, status catalogscheduling.BookingStatus) error
	MoveBooking(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, resource scheduling.ResourceID, booking catalogscheduling.BookingID, start time.Time) error
	Book(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, resource scheduling.ResourceID, entry catalog.EntryID, start time.Time) (catalogscheduling.Booking, error)
}

type schedulingClientsService interface {
	Schedule(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, resource scheduling.ResourceID) ([]catalogclients.Booking, string, error)
	BookWithEngagement(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, resource scheduling.ResourceID, entry catalog.EntryID, start time.Time, link *engagement.ID) (catalogclients.Booking, error)
	EngagementOptions(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]catalogclients.EngagementOption, error)
	SetEngagement(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, booking catalogscheduling.BookingID, link *engagement.ID) error
}

type nextBookingService interface {
	NextBooking(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, now time.Time) (*catalogscheduling.NextBooking, error)
}

type nextBookingJSON struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	StartInput      string `json:"startInput"`
	EndLabel        string `json:"endLabel"`
	ResourceName    string `json:"resourceName"`
	EngagementLabel string `json:"engagementLabel,omitempty"`
}

func (h *Handler) schedulingNextBooking(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.schedulingActor(w, r, session, workspaceID, permissionBookingsRead)
	if !ok {
		return
	}
	service, ok := h.schedulingBookings.(nextBookingService)
	if h.schedulingClients != nil {
		service, ok = h.schedulingClients.(nextBookingService)
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	booking, err := service.NextBooking(r.Context(), principal, workspaceID, time.Now())
	if err != nil {
		h.schedulingProblem(w, r, err)
		return
	}
	var result *nextBookingJSON
	if booking != nil {
		result = &nextBookingJSON{
			ID:    booking.ID.String(),
			Title: booking.EntryName, StartInput: booking.Start.Format("2006-01-02T15:04"),
			EndLabel: booking.End.Format("15:04"), ResourceName: booking.ResourceName,
			EngagementLabel: booking.EngagementLabel,
		}
	}
	writeJSON(w, http.StatusOK, struct {
		Booking *nextBookingJSON `json:"booking"`
	}{Booking: result})
}

type schedulingCatalogService interface {
	List(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, includeArchived bool) ([]catalog.Entry, error)
}

func isNilService(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}

// WithScheduling enables the resource-schedule operations backed by the
// scheduling, catalog-booking, optional clients-booking, and catalog
// services. Without it the operations stay unavailable (404), matching the
// legacy page registration.
func WithScheduling(resources schedulingResourcesService, bookings schedulingBookingsService, clients schedulingClientsService, catalogEntries schedulingCatalogService) Option {
	return func(h *Handler) {
		if !isNilService(resources) {
			h.schedulingResources = resources
		}
		if !isNilService(bookings) {
			h.schedulingBookings = bookings
		}
		if !isNilService(clients) {
			h.schedulingClients = clients
		}
		if !isNilService(catalogEntries) {
			h.schedulingCatalog = catalogEntries
		}
	}
}

const (
	permissionSchedulingRead     identity.Permission = "scheduling_resources:read"
	permissionSchedulingCreate   identity.Permission = "scheduling_resources:create"
	permissionSchedulingUpdate   identity.Permission = "scheduling_resources:update"
	permissionWorkingHoursRead   identity.Permission = "working_hours:read"
	permissionWorkingHoursUpdate identity.Permission = "working_hours:update"
	permissionBookingsRead       identity.Permission = "bookings:read"
	permissionBookingsCreate     identity.Permission = "bookings:create"
	permissionBookingsUpdate     identity.Permission = "bookings:update"
	permissionCatalogEntriesRead identity.Permission = "catalog_entries:read"
)

type schedulingHoursJSON struct {
	Weekday int    `json:"weekday"`
	Start   string `json:"start"`
	End     string `json:"end"`
}

type schedulingMoveJSON struct {
	OldLabel        string `json:"oldLabel"`
	NewLabel        string `json:"newLabel"`
	OldResourceName string `json:"oldResourceName,omitempty"`
	NewResourceName string `json:"newResourceName,omitempty"`
	ActorID         string `json:"actorId,omitempty"`
	ActorEmail      string `json:"actorEmail,omitempty"`
	MovedLabel      string `json:"movedLabel"`
}

type schedulingBookingJSON struct {
	ID              string               `json:"id"`
	StartLabel      string               `json:"startLabel"`
	StartInput      string               `json:"startInput"`
	EndLabel        string               `json:"endLabel"`
	EntryName       string               `json:"entryName"`
	Status          string               `json:"status"`
	EngagementID    string               `json:"engagementId,omitempty"`
	EngagementLabel string               `json:"engagementLabel,omitempty"`
	History         []schedulingMoveJSON `json:"history"`
	CanMove         bool                 `json:"canMove"`
	CanStatus       bool                 `json:"canStatus"`
	Capacity        *int                 `json:"capacity,omitempty"`
	Confirmed       *int                 `json:"confirmed,omitempty"`
	Version         int64                `json:"version,omitempty"`
}

type schedulingResourceJSON struct {
	ID           string                  `json:"id"`
	Name         string                  `json:"name"`
	UserID       string                  `json:"userId,omitempty"`
	WorkingHours []schedulingHoursJSON   `json:"workingHours"`
	Bookings     []schedulingBookingJSON `json:"bookings"`
}

type schedulingMemberJSON struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type schedulingEntryOptionJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type schedulingEngagementOptionJSON struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	ClientID  string `json:"clientId"`
	ClientURL string `json:"clientUrl"`
}

type schedulingContextJSON struct {
	WorkspaceID         int64                            `json:"workspaceId"`
	SchedulingEnabled   bool                             `json:"schedulingEnabled"`
	TimeZone            string                           `json:"timeZone"`
	CanReadResources    bool                             `json:"canReadResources"`
	CanCreateResource   bool                             `json:"canCreateResource"`
	CanUpdateResource   bool                             `json:"canUpdateResource"`
	CanUpdateHours      bool                             `json:"canUpdateHours"`
	CanUpdateTimeZone   bool                             `json:"canUpdateTimeZone"`
	CanReadHours        bool                             `json:"canReadHours"`
	CanReadBookings     bool                             `json:"canReadBookings"`
	CanCreateBooking    bool                             `json:"canCreateBooking"`
	CanCreateGroup      bool                             `json:"canCreateGroup"`
	CanReserveGroup     bool                             `json:"canReserveGroup"`
	CanMoveSession      bool                             `json:"canMoveSession"`
	CanUpdateBooking    bool                             `json:"canUpdateBooking"`
	CanMoveBooking      bool                             `json:"canMoveBooking"`
	CanSetBookingStatus bool                             `json:"canSetBookingStatus"`
	CanChangeEngagement bool                             `json:"canChangeEngagement"`
	CanReadMembers      bool                             `json:"canReadMembers"`
	ReadOnly            bool                             `json:"readOnly"`
	Resources           []schedulingResourceJSON         `json:"resources"`
	Members             []schedulingMemberJSON           `json:"members"`
	Entries             []schedulingEntryOptionJSON      `json:"entries"`
	Engagements         []schedulingEngagementOptionJSON `json:"engagements"`
}

func (h *Handler) schedulingProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, catalogscheduling.ErrOverlap):
		writeProblem(w, http.StatusUnprocessableEntity, "booking-overlap", "The booking overlaps another booking.", requestID(r))
	case errors.Is(err, catalogscheduling.ErrOutsideHours):
		writeProblem(w, http.StatusUnprocessableEntity, "booking-outside-hours", "The booking is outside working hours.", requestID(r))
	case errors.Is(err, catalogscheduling.ErrNoDuration):
		writeProblem(w, http.StatusUnprocessableEntity, "booking-no-duration", "This catalog entry has no duration.", requestID(r))
	case errors.Is(err, catalogscheduling.ErrInvalidTransition):
		writeProblem(w, http.StatusConflict, "booking-invalid-transition", "This booking can no longer be changed that way.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "forbidden", "The requested scheduling action is not available.", requestID(r))
	case errors.Is(err, scheduling.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "scheduling-not-found", "The requested resource or booking was not found.", requestID(r))
	case errors.Is(err, scheduling.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "scheduling-invalid", "Check the entered values, then try again.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "scheduling-failed", "Unable to complete the scheduling request.", requestID(r))
	}
}

func decodeSchedulingBody(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return false
	}
	return true
}

func (h *Handler) schedulingActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permission)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

func (h *Handler) schedulingMutationActor(w http.ResponseWriter, r *http.Request, permission identity.Permission) (identity.Principal, identity.WorkspaceID, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	if !h.accountCSRF(w, r, session) {
		return identity.Principal{}, 0, false
	}
	principal, ok := h.schedulingActor(w, r, session, workspaceID, permission)
	if !ok {
		return identity.Principal{}, 0, false
	}
	return principal, workspaceID, true
}

func parseSchedulingUserID(w http.ResponseWriter, r *http.Request, raw *string) (*identity.UserID, bool) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, true
	}
	parsed, err := identity.ParseUserID(*raw)
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "scheduling-invalid", "Check the entered values, then try again.", requestID(r))
		return nil, false
	}
	return &parsed, true
}

func parseSchedulingEngagement(raw *string) *engagement.ID {
	if raw == nil || *raw == "" {
		return nil
	}
	value := engagement.ParseID(*raw)
	return &value
}

func formatMoveLabel(start, end time.Time) string {
	return start.Format("2006-01-02 15:04 UTC") + "–" + end.Format("15:04 UTC")
}

// schedulingContext mirrors the legacy renderScheduling gates: any of
// scheduling_resources:read, scheduling_resources:create,
// working_hours:update, or (scheduling_resources:update +
// members:read) opens the page; without one of those it is a 403. The
// catalog feature is scheduling's feature gate (booking services require
// it and the legacy navigation hides the page without it), reported as
// schedulingEnabled so the BFF can show the honest disabled state.
func (h *Handler) schedulingContext(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	facts := map[identity.Permission]bool{}
	var principal identity.Principal
	havePrincipal := false
	for _, permission := range []identity.Permission{
		permissionSchedulingRead, permissionSchedulingCreate, permissionSchedulingUpdate,
		permissionWorkingHoursRead, permissionWorkingHoursUpdate,
		permissionBookingsRead, permissionBookingsCreate, permissionBookingsUpdate,
		identity.MembersRead, permissionCatalogEntriesRead, "clients:read",
	} {
		if authorized, err := h.identity.Authorize(ctx, session.UserID, workspaceID, permission); err == nil {
			facts[permission] = true
			principal = authorized
			havePrincipal = true
		}
	}
	canUpdateOnly := facts[permissionSchedulingUpdate] && facts[identity.MembersRead]
	if !facts[permissionSchedulingRead] && !facts[permissionSchedulingCreate] && !facts[permissionWorkingHoursUpdate] && !canUpdateOnly {
		if fallback, err := h.identity.Authorize(ctx, session.UserID, workspaceID, identity.WorkspaceRead); err == nil {
			principal = fallback
			havePrincipal = true
			for permission := range fallback.Permissions {
				facts[permission] = true
			}
			canUpdateOnly = facts[permissionSchedulingUpdate] && facts[identity.MembersRead]
		}
	}
	canMoveBooking := facts[permissionBookingsUpdate] && facts[permissionBookingsRead] && facts[permissionWorkingHoursRead] && facts[permissionSchedulingRead] && h.useCaseExposed("scheduling_booking_move")
	canSetBookingStatus := facts[permissionBookingsUpdate] && facts[permissionSchedulingRead] && h.useCaseExposed("scheduling_booking_status_set")
	facts[permissionSchedulingRead] = facts[permissionSchedulingRead] && h.useCaseExposed("scheduling_resources_list")
	facts[permissionSchedulingCreate] = facts[permissionSchedulingCreate] && h.useCaseExposed("scheduling_resource_create")
	facts[permissionSchedulingUpdate] = facts[permissionSchedulingUpdate] && h.useCaseExposed("scheduling_resource_update")
	canUpdateTimeZone := facts[permissionWorkingHoursUpdate] && h.useCaseExposed("scheduling_timezone_set")
	facts[permissionWorkingHoursUpdate] = facts[permissionWorkingHoursUpdate] && facts[permissionSchedulingRead] && h.useCaseExposed("scheduling_hours_set")
	facts[permissionBookingsRead] = facts[permissionBookingsRead] && h.useCaseExposed("scheduling_bookings_list")
	facts[permissionBookingsCreate] = facts[permissionBookingsCreate] && h.useCaseExposed("scheduling_booking_create")
	facts[permissionBookingsUpdate] = canMoveBooking || canSetBookingStatus || (facts[permissionBookingsUpdate] && h.useCaseExposed("scheduling_booking_engagement_set"))
	facts[permissionCatalogEntriesRead] = facts[permissionCatalogEntriesRead] && h.useCaseExposed("catalog_list")
	facts[identity.MembersRead] = facts[identity.MembersRead] && h.useCaseExposed("workspace_members_list")
	canUpdateOnly = facts[permissionSchedulingUpdate] && facts[identity.MembersRead]
	if !facts[permissionSchedulingRead] && !facts[permissionSchedulingCreate] && !facts[permissionWorkingHoursUpdate] && !canUpdateTimeZone && !canUpdateOnly {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	if !havePrincipal {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	schedulingEnabled, featureErr := h.identity.FeatureAvailable(ctx, workspaceID, "catalog")
	if featureErr != nil {
		h.schedulingProblem(w, r, featureErr)
		return
	}

	var members []identity.MemberSummary
	memberEmails := map[identity.UserID]string{}
	if facts[identity.MembersRead] {
		listed, err := h.identity.ListMembers(ctx, principal)
		if err != nil {
			h.schedulingProblem(w, r, err)
			return
		}
		members = listed
		for _, member := range members {
			memberEmails[member.UserID] = member.Email
		}
	}

	var engagements []catalogclients.EngagementOption
	engagementLabels := map[engagement.ID]string{}
	canViewEngagementOptions := h.useCaseExposed("engagements_list") && h.useCaseExposed("clients_list") && h.useCaseExposed("engagements_stages_list")
	if h.schedulingClients != nil && canViewEngagementOptions {
		options, err := h.schedulingClients.EngagementOptions(ctx, principal, workspaceID)
		if err != nil && !errors.Is(err, identity.ErrForbidden) {
			h.schedulingProblem(w, r, err)
			return
		}
		engagements = options
		for _, option := range engagements {
			engagementLabels[option.ID] = option.Label
		}
	}
	canChangeEngagement := false
	if plan, err := h.identity.PlanResourceAccess(ctx, principal, workspaceID, "engagements:read"); err == nil {
		canChangeEngagement = plan.Allows(identity.ResourceAttributes{}) && canViewEngagementOptions && h.useCaseExposed("scheduling_booking_engagement_set")
	}

	entries := []schedulingEntryOptionJSON{}
	if facts[permissionBookingsCreate] && facts[permissionCatalogEntriesRead] && h.schedulingCatalog != nil {
		listed, err := h.schedulingCatalog.List(ctx, principal, workspaceID, false)
		if err != nil {
			h.schedulingProblem(w, r, err)
			return
		}
		for _, entry := range listed {
			entries = append(entries, schedulingEntryOptionJSON{ID: entry.ID.String(), Name: entry.Name})
		}
	}

	resourcesJSON := []schedulingResourceJSON{}
	zone := ""
	if facts[permissionSchedulingRead] {
		resources, listedZone, err := h.schedulingResources.List(ctx, principal, workspaceID)
		if err != nil {
			h.schedulingProblem(w, r, err)
			return
		}
		zone = listedZone
		resourceNames := map[scheduling.ResourceID]string{}
		for _, resource := range resources {
			resourceNames[resource.ID] = resource.Name
		}
		for _, resource := range resources {
			row := schedulingResourceJSON{
				ID:           resource.ID.String(),
				Name:         resource.Name,
				WorkingHours: []schedulingHoursJSON{},
				Bookings:     []schedulingBookingJSON{},
			}
			if resource.UserID != nil {
				row.UserID = resource.UserID.String()
			}
			for _, hours := range resource.WorkingHours {
				row.WorkingHours = append(row.WorkingHours, schedulingHoursJSON{Weekday: hours.Weekday, Start: hours.Start, End: hours.End})
			}
			if !facts[permissionBookingsRead] {
				resourcesJSON = append(resourcesJSON, row)
				continue
			}
			bookings, forbidden, bookingsErr := h.schedulingBookingsFor(ctx, principal, workspaceID, resource.ID)
			if bookingsErr != nil {
				h.schedulingProblem(w, r, bookingsErr)
				return
			}
			if forbidden {
				resourcesJSON = append(resourcesJSON, row)
				break
			}
			groupSessions := map[catalogscheduling.BookingID]catalogscheduling.GroupSession{}
			if h.groupScheduling != nil {
				sessions, _, err := h.groupScheduling.GroupSchedule(ctx, principal, workspaceID, resource.ID)
				if err != nil && !errors.Is(err, identity.ErrForbidden) {
					h.schedulingProblem(w, r, err)
					return
				}
				for _, session := range sessions {
					groupSessions[session.ID] = session
				}
			}
			for _, booking := range bookings {
				if booking.Status == "group" {
					if _, ok := groupSessions[booking.ID]; !ok {
						continue
					}
				}
				item := schedulingBookingJSON{
					ID:         booking.ID.String(),
					StartLabel: booking.Start.Format("2006-01-02 15:04"),
					StartInput: booking.Start.Format("2006-01-02T15:04"),
					EndLabel:   booking.End.Format("15:04"),
					EntryName:  booking.EntryName,
					Status:     string(booking.Status),
					History:    []schedulingMoveJSON{},
					CanMove:    canMoveBooking && booking.Status != catalogscheduling.BookingCancelled && booking.Status != catalogscheduling.BookingNoShow && booking.Status != "group",
					CanStatus:  canSetBookingStatus && booking.Status == catalogscheduling.BookingBooked,
				}
				if group, ok := groupSessions[booking.ID]; ok {
					item.Capacity, item.Confirmed = &group.Capacity, &group.Confirmed
					item.Version = group.Version
				}
				if booking.EngagementID != nil && canViewEngagementOptions {
					item.EngagementID = booking.EngagementID.String()
					item.EngagementLabel = engagementLabels[*booking.EngagementID]
				}
				if h.schedulingBookings != nil && h.useCaseExposed("scheduling_booking_history_get") {
					moves, err := h.schedulingBookings.BookingHistory(ctx, principal, workspaceID, resource.ID, booking.ID)
					if err != nil {
						h.schedulingProblem(w, r, err)
						return
					}
					for _, move := range moves {
						entry := schedulingMoveJSON{
							OldLabel:        formatMoveLabel(move.OldStart, move.OldEnd),
							NewLabel:        formatMoveLabel(move.NewStart, move.NewEnd),
							OldResourceName: resourceNames[move.OldResourceID],
							NewResourceName: resourceNames[move.NewResourceID],
							MovedLabel:      move.MovedAt.Format("2006-01-02 15:04 UTC"),
							ActorEmail:      memberEmails[move.ActorID],
						}
						if move.ActorID != 0 {
							entry.ActorID = move.ActorID.String()
						}
						item.History = append(item.History, entry)
					}
				}
				row.Bookings = append(row.Bookings, item)
			}
			resourcesJSON = append(resourcesJSON, row)
		}
	}

	membersJSON := []schedulingMemberJSON{}
	for _, member := range members {
		membersJSON = append(membersJSON, schedulingMemberJSON{ID: member.UserID.String(), Email: member.Email})
	}
	engagementsJSON := []schedulingEngagementOptionJSON{}
	wsString := r.PathValue("workspaceId")
	for _, option := range engagements {
		engagementsJSON = append(engagementsJSON, schedulingEngagementOptionJSON{
			ID: option.ID.String(), Label: option.Label, ClientID: option.ClientID.String(),
			ClientURL: "/workspaces/" + wsString + "/clients/" + option.ClientID.String(),
		})
	}
	canCreateBooking := facts[permissionBookingsCreate] && facts[permissionBookingsRead] && facts[permissionWorkingHoursRead] && len(entries) > 0
	clientsEnabled, clientsErr := h.identity.FeatureAvailable(ctx, workspaceID, "clients")
	canCreateGroup := h.groupScheduling != nil && clientsErr == nil && clientsEnabled && canCreateBooking && facts[permissionSchedulingRead]
	canReserveGroup := h.groupScheduling != nil && clientsErr == nil && clientsEnabled && facts[permissionBookingsCreate] && facts[permissionBookingsRead] && facts[permissionSchedulingRead] && facts["clients:read"]
	canMoveSession := h.groupScheduling != nil && clientsErr == nil && clientsEnabled && facts[permissionBookingsUpdate] && facts[permissionBookingsRead] && facts[permissionWorkingHoursRead] && facts[permissionSchedulingRead] && facts[permissionCatalogEntriesRead]
	canUpdateResource := facts[permissionSchedulingUpdate] && facts[identity.MembersRead]
	readOnly := !facts[permissionSchedulingCreate] && !canUpdateResource && !facts[permissionWorkingHoursUpdate] && !canUpdateTimeZone && !canCreateBooking && !canReserveGroup && !facts[permissionBookingsUpdate]
	writeJSON(w, http.StatusOK, schedulingContextJSON{
		WorkspaceID: int64(workspaceID), SchedulingEnabled: schedulingEnabled, TimeZone: zone,
		CanReadResources: facts[permissionSchedulingRead], CanCreateResource: facts[permissionSchedulingCreate],
		CanUpdateResource: canUpdateResource, CanUpdateHours: facts[permissionWorkingHoursUpdate], CanUpdateTimeZone: canUpdateTimeZone,
		CanReadHours: facts[permissionWorkingHoursRead], CanReadBookings: facts[permissionBookingsRead],
		CanCreateBooking: canCreateBooking, CanCreateGroup: canCreateGroup, CanReserveGroup: canReserveGroup, CanMoveSession: canMoveSession, CanUpdateBooking: facts[permissionBookingsUpdate],
		CanMoveBooking: canMoveBooking, CanSetBookingStatus: canSetBookingStatus,
		CanChangeEngagement: canChangeEngagement, CanReadMembers: facts[identity.MembersRead],
		ReadOnly: readOnly, Resources: resourcesJSON, Members: membersJSON,
		Entries: entries, Engagements: engagementsJSON,
	})
}

// schedulingBookingsFor loads one resource's bookings through the clients
// service when composed (engagement links included), else the plain
// catalog booking service. A forbidden answer stops further loading,
// matching the legacy page.
func (h *Handler) schedulingBookingsFor(ctx context.Context, principal identity.Principal, workspaceID identity.WorkspaceID, resource scheduling.ResourceID) ([]catalogclients.Booking, bool, error) {
	if h.schedulingClients != nil {
		bookings, _, err := h.schedulingClients.Schedule(ctx, principal, workspaceID, resource)
		if errors.Is(err, identity.ErrForbidden) {
			return nil, true, nil
		}
		if err != nil {
			return nil, false, err
		}
		return bookings, false, nil
	}
	if h.schedulingBookings == nil {
		return nil, false, nil
	}
	plain, _, err := h.schedulingBookings.Schedule(ctx, principal, workspaceID, resource)
	if errors.Is(err, identity.ErrForbidden) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	bookings := make([]catalogclients.Booking, 0, len(plain))
	for _, booking := range plain {
		bookings = append(bookings, catalogclients.Booking{Booking: booking})
	}
	return bookings, false, nil
}

type createSchedulingResourceRequest struct {
	Name   string  `json:"name"`
	UserID *string `json:"userId"`
}

func (h *Handler) createSchedulingResource(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.schedulingMutationActor(w, r, permissionSchedulingCreate)
	if !ok {
		return
	}
	var input createSchedulingResourceRequest
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	userID, ok := parseSchedulingUserID(w, r, input.UserID)
	if !ok {
		return
	}
	resource, err := h.schedulingResources.Create(r.Context(), principal, workspaceID, input.Name, userID)
	if err != nil {
		h.schedulingProblem(w, r, err)
		return
	}
	row := schedulingResourceJSON{ID: resource.ID.String(), Name: resource.Name, WorkingHours: []schedulingHoursJSON{}, Bookings: []schedulingBookingJSON{}}
	if resource.UserID != nil {
		row.UserID = resource.UserID.String()
	}
	writeJSON(w, http.StatusCreated, struct {
		Resource schedulingResourceJSON `json:"resource"`
	}{Resource: row})
}

func (h *Handler) updateSchedulingTimeZone(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.schedulingMutationActor(w, r, permissionWorkingHoursUpdate)
	if !ok {
		return
	}
	var input struct {
		TimeZone string `json:"timeZone"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	if err := h.schedulingResources.SetTimeZone(r.Context(), principal, workspaceID, input.TimeZone); err != nil {
		if errors.Is(err, scheduling.ErrInvalidInput) {
			writeProblem(w, http.StatusUnprocessableEntity, "scheduling-invalid-zone", "Enter a valid IANA time zone, such as America/Bogota.", requestID(r))
			return
		}
		h.schedulingProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		OK bool `json:"ok"`
	}{OK: true})
}

// schedulingWriteResult mirrors the legacy blind not-found: an edit or
// hours save against a missing resource redirects (succeeds silently)
// for callers without scheduling_resources:read, and is a 404 otherwise.
func (h *Handler) schedulingWriteResult(w http.ResponseWriter, r *http.Request, principal identity.Principal, err error) bool {
	if err == nil {
		writeJSON(w, http.StatusOK, struct {
			OK bool `json:"ok"`
		}{OK: true})
		return true
	}
	if errors.Is(err, scheduling.ErrNotFound) && !principal.Permissions[permissionSchedulingRead] {
		writeJSON(w, http.StatusOK, struct {
			OK bool `json:"ok"`
		}{OK: true})
		return true
	}
	h.schedulingProblem(w, r, err)
	return false
}

type updateSchedulingResourceRequest struct {
	Name   string  `json:"name"`
	UserID *string `json:"userId"`
}

func (h *Handler) updateSchedulingResource(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.schedulingMutationActor(w, r, permissionSchedulingUpdate)
	if !ok {
		return
	}
	var input updateSchedulingResourceRequest
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	userID, ok := parseSchedulingUserID(w, r, input.UserID)
	if !ok {
		return
	}
	err := h.schedulingResources.Update(r.Context(), principal, workspaceID, scheduling.ParseResourceID(r.PathValue("resourceId")), input.Name, userID)
	h.schedulingWriteResult(w, r, principal, err)
}

func (h *Handler) updateSchedulingHours(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.schedulingMutationActor(w, r, permissionWorkingHoursUpdate)
	if !ok {
		return
	}
	var input struct {
		Hours    []schedulingHoursJSON     `json:"hours"`
		Expected *scheduling.HoursSnapshot `json:"expected,omitempty"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	hours := make([]scheduling.WorkingHours, 0, len(input.Hours))
	for _, row := range input.Hours {
		if strings.TrimSpace(row.Start) == "" && strings.TrimSpace(row.End) == "" {
			continue
		}
		hours = append(hours, scheduling.WorkingHours{Weekday: row.Weekday, Start: row.Start, End: row.End})
	}
	err := h.schedulingResources.ReplaceWorkingHours(r.Context(), principal, workspaceID, scheduling.ParseResourceID(r.PathValue("resourceId")), hours, input.Expected)
	if errors.Is(err, scheduling.ErrHoursChanged) {
		writeProblem(w, http.StatusConflict, "scheduling-hours-changed", "Review the current schedule before replacing working hours.", requestID(r))
		return
	}
	if errors.Is(err, scheduling.ErrInvalidInput) {
		writeProblem(w, http.StatusUnprocessableEntity, "scheduling-invalid-hours", "Enter valid, non-overlapping ranges with the end after the start.", requestID(r))
		return
	}
	h.schedulingWriteResult(w, r, principal, err)
}

// schedulingBookingStart parses the naive local start in the workspace
// zone, exactly like the legacy booking handlers.
func (h *Handler) schedulingBookingStart(w http.ResponseWriter, r *http.Request, principal identity.Principal, workspaceID identity.WorkspaceID, raw string) (time.Time, bool) {
	_, zone, err := h.schedulingResources.List(r.Context(), principal, workspaceID)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusForbidden, "forbidden", "The requested scheduling action is not available.", requestID(r))
		} else {
			h.schedulingProblem(w, r, err)
		}
		return time.Time{}, false
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		h.schedulingProblem(w, r, err)
		return time.Time{}, false
	}
	start, err := time.ParseInLocation("2006-01-02T15:04", raw, location)
	if err != nil || start.Format("2006-01-02T15:04") != raw {
		writeProblem(w, http.StatusUnprocessableEntity, "booking-invalid", "Enter a valid start time.", requestID(r))
		return time.Time{}, false
	}
	return start, true
}

type bookSchedulingRequest struct {
	EntryID      string  `json:"entryId"`
	Start        string  `json:"start"`
	EngagementID *string `json:"engagementId"`
}

func (h *Handler) bookScheduling(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.schedulingMutationActor(w, r, permissionSchedulingRead)
	if !ok {
		return
	}
	var input bookSchedulingRequest
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	start, ok := h.schedulingBookingStart(w, r, principal, workspaceID, input.Start)
	if !ok {
		return
	}
	resourceID := scheduling.ParseResourceID(r.PathValue("resourceId"))
	entryID := catalog.ParseEntryID(input.EntryID)
	link := parseSchedulingEngagement(input.EngagementID)
	var booking catalogscheduling.Booking
	var err error
	if h.schedulingClients != nil {
		var created catalogclients.Booking
		created, err = h.schedulingClients.BookWithEngagement(r.Context(), principal, workspaceID, resourceID, entryID, start, link)
		booking = created.Booking
	} else if link != nil {
		err = catalogscheduling.ErrInvalidInput
	} else if h.schedulingBookings == nil {
		err = scheduling.ErrNotFound
	} else {
		booking, err = h.schedulingBookings.Book(r.Context(), principal, workspaceID, resourceID, entryID, start)
	}
	if err != nil {
		if errors.Is(err, catalogscheduling.ErrInvalidInput) {
			writeProblem(w, http.StatusUnprocessableEntity, "booking-invalid", "Enter a valid start time.", requestID(r))
			return
		}
		h.schedulingProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		Booking schedulingBookingJSON `json:"booking"`
	}{Booking: schedulingBookingJSON{
		ID: booking.ID.String(), StartLabel: booking.Start.Format("2006-01-02 15:04"),
		StartInput: booking.Start.Format("2006-01-02T15:04"), EndLabel: booking.End.Format("15:04"),
		EntryName: booking.EntryName, Status: string(booking.Status), History: []schedulingMoveJSON{},
	}})
}

func (h *Handler) moveSchedulingBooking(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.schedulingMutationActor(w, r, permissionSchedulingRead)
	if !ok {
		return
	}
	var input struct {
		Start string `json:"start"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	start, ok := h.schedulingBookingStart(w, r, principal, workspaceID, input.Start)
	if !ok {
		return
	}
	if h.schedulingBookings == nil {
		writeProblem(w, http.StatusNotFound, "scheduling-not-found", "The requested resource or booking was not found.", requestID(r))
		return
	}
	err := h.schedulingBookings.MoveBooking(r.Context(), principal, workspaceID,
		scheduling.ParseResourceID(r.PathValue("resourceId")),
		catalogscheduling.ParseBookingID(r.PathValue("bookingId")), start)
	if err != nil {
		if errors.Is(err, catalogscheduling.ErrInvalidInput) {
			writeProblem(w, http.StatusUnprocessableEntity, "booking-invalid", "Enter a valid start time.", requestID(r))
			return
		}
		h.schedulingProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		OK bool `json:"ok"`
	}{OK: true})
}

func (h *Handler) setSchedulingBookingStatus(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.schedulingMutationActor(w, r, permissionBookingsUpdate)
	if !ok {
		return
	}
	var input struct {
		Status string `json:"status"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	if h.schedulingBookings == nil {
		writeProblem(w, http.StatusNotFound, "scheduling-not-found", "The requested resource or booking was not found.", requestID(r))
		return
	}
	err := h.schedulingBookings.SetBookingStatus(r.Context(), principal, workspaceID,
		scheduling.ParseResourceID(r.PathValue("resourceId")),
		catalogscheduling.ParseBookingID(r.PathValue("bookingId")),
		catalogscheduling.BookingStatus(input.Status))
	// Legacy blind concealment: without bookings:read, a missing or
	// unchangeable booking reports success.
	if (errors.Is(err, catalogscheduling.ErrNotFound) || errors.Is(err, catalogscheduling.ErrInvalidTransition)) && !principal.Permissions[permissionBookingsRead] {
		err = nil
	}
	if err != nil {
		h.schedulingProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		OK bool `json:"ok"`
	}{OK: true})
}

func (h *Handler) setSchedulingBookingEngagement(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.schedulingMutationActor(w, r, permissionBookingsUpdate)
	if !ok {
		return
	}
	var input struct {
		EngagementID *string `json:"engagementId"`
	}
	if !decodeSchedulingBody(w, r, &input) {
		return
	}
	if h.schedulingClients == nil {
		writeProblem(w, http.StatusNotFound, "scheduling-not-found", "The requested resource or booking was not found.", requestID(r))
		return
	}
	err := h.schedulingClients.SetEngagement(r.Context(), principal, workspaceID,
		catalogscheduling.ParseBookingID(r.PathValue("bookingId")), parseSchedulingEngagement(input.EngagementID))
	if errors.Is(err, catalogscheduling.ErrNotFound) && !principal.Permissions[permissionBookingsRead] {
		err = nil
	}
	if err != nil {
		if errors.Is(err, catalogscheduling.ErrInvalidInput) {
			writeProblem(w, http.StatusUnprocessableEntity, "scheduling-invalid", "Check the entered values, then try again.", requestID(r))
			return
		}
		h.schedulingProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		OK bool `json:"ok"`
	}{OK: true})
}
