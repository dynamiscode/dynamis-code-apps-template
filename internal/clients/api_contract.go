package clients

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type apiHTTPProblem struct {
	status int
	code   string
	detail string
	cause  error
}

func (e apiHTTPProblem) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return e.code + ": " + e.detail
}

func (e apiHTTPProblem) Unwrap() error { return e.cause }

func (e apiHTTPProblem) HTTPProblem() (int, string, string) {
	return e.status, e.code, e.detail
}

type apiNoContent struct{}

func (apiNoContent) HTTPStatusCode() int { return http.StatusNoContent }

func (apiNoContent) HTTPHeaders() map[string]string { return nil }

type apiClientResult struct {
	Client
	includeLocation bool
}

func (r apiClientResult) HTTPStatusCode() int {
	if r.ID == 0 {
		return http.StatusNoContent
	}
	return 0
}

func (r apiClientResult) HTTPHeaders() map[string]string {
	if r.ID == 0 {
		return nil
	}
	headers := map[string]string{"ETag": fmt.Sprintf(`"v%d"`, r.Version)}
	if r.includeLocation {
		headers["Location"] = "/api/v1/workspaces/" + r.WorkspaceID.String() + "/clients/" + r.ID.String()
	}
	return headers
}

type apiClientFieldResult struct {
	Field
	includeLocation bool
}

func (r apiClientFieldResult) HTTPStatusCode() int {
	if r.ID == 0 {
		return http.StatusNoContent
	}
	return 0
}

func (r apiClientFieldResult) HTTPHeaders() map[string]string {
	if r.ID == 0 {
		return nil
	}
	if r.includeLocation {
		return map[string]string{
			"Location": "/api/v1/workspaces/" + r.WorkspaceID.String() + "/client-fields/" + r.ID.String(),
		}
	}
	return nil
}

type apiClientTimelineResult struct {
	TimelineEntry
}

func (r apiClientTimelineResult) HTTPStatusCode() int {
	if r.ID == 0 {
		return http.StatusNoContent
	}
	return 0
}

type apiClientOptionResult struct {
	Option
	workspaceID     identity.WorkspaceID
	includeLocation bool
}

func (r apiClientOptionResult) HTTPStatusCode() int {
	if r.ID == 0 {
		return http.StatusNoContent
	}
	return 0
}

func (r apiClientOptionResult) HTTPHeaders() map[string]string {
	if r.ID == 0 || !r.includeLocation {
		return nil
	}
	return map[string]string{
		"Location": "/api/v1/workspaces/" + r.workspaceID.String() + "/client-fields/" + r.FieldID.String() + "/options/" + r.ID.String(),
	}
}

// clientAPIError maps domain failures to the legacy public API problem status,
// code, and detail. Other surfaces keep the existing concealment behavior in
// clientUseCaseError.
func clientAPIError(err error) error {
	if err == nil {
		return nil
	}
	var problem apiHTTPProblem
	if errors.As(err, &problem) {
		return err
	}
	invalid := func(detail string) error {
		return apiHTTPProblem{status: http.StatusBadRequest, code: "invalid-request", detail: detail, cause: fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)}
	}
	switch {
	case errors.Is(err, identity.ErrManagedClientCapacity):
		return apiHTTPProblem{status: http.StatusConflict, code: "client-limit", detail: "The shared client limit was reached. Permanently delete an unneeded client or contact your workspace manager.", cause: err}
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		return apiHTTPProblem{status: http.StatusServiceUnavailable, code: "capacity-uncertain", detail: "Client capacity could not be checked. Try again or contact your workspace manager.", cause: err}
	case errors.Is(err, identity.ErrForbidden):
		return identity.ErrForbidden
	case errors.Is(err, identity.ErrNotFound), errors.Is(err, ErrNotFound), errors.Is(err, ErrFieldNotFound),
		errors.Is(err, ErrOptionNotFound), errors.Is(err, ErrInvalidClientID), errors.Is(err, ErrInvalidFieldID), errors.Is(err, ErrInvalidOptionID):
		return identity.ErrNotFound
	case errors.Is(err, ErrPreconditionFailed), errors.Is(err, workspacetools.ErrPreconditionFailed):
		return apiHTTPProblem{status: http.StatusPreconditionFailed, code: "precondition-failed", detail: "The entity tag is invalid or stale.", cause: err}
	case errors.Is(err, ErrHasFinancialRecords):
		return apiHTTPProblem{status: http.StatusConflict, code: "client-has-financial-records", detail: "The client has linked financial records and cannot be permanently deleted. Archive the client instead; financial records are retained.", cause: err}
	case errors.Is(err, ErrLimit):
		return apiHTTPProblem{status: http.StatusConflict, code: "resource-limit", detail: "The workspace custom field limit was reached. Archived fields count toward it.", cause: err}
	case errors.Is(err, ErrOptionLimit):
		return apiHTTPProblem{status: http.StatusConflict, code: "resource-limit", detail: "A choice field can have at most 100 options.", cause: err}
	case errors.Is(err, ErrFieldNotArchived):
		return apiHTTPProblem{status: http.StatusConflict, code: "field-not-archived", detail: "Archive the custom field before deleting it.", cause: err}
	case errors.Is(err, ErrDisplayNameRequired):
		return invalid("The display name is required.")
	case errors.Is(err, ErrInvalidEmail):
		return invalid("The email address is invalid.")
	case errors.Is(err, ErrValueRequired):
		return invalid("The value is required. Use DELETE to clear a value.")
	case errors.Is(err, ErrFieldArchived):
		return invalid("The custom field is archived.")
	case errors.Is(err, ErrOptionLabelRequired):
		return invalid("The option label is required.")
	case errors.Is(err, ErrNotChoiceField):
		return invalid("The custom field is not a single-choice field.")
	case errors.Is(err, ErrInvalidOption):
		return invalid("The value must be an option of this field.")
	case errors.Is(err, ErrTimelineTextTooLong):
		return invalid("Timeline text must not exceed 2000 characters.")
	case errors.Is(err, ErrTimelineTextRequired):
		return invalid("Timeline text is required.")
	case errors.Is(err, ErrTimelineType):
		return invalid("The timeline type is invalid.")
	case errors.Is(err, ErrTimelineChannel):
		return invalid("The timeline channel is invalid.")
	case errors.Is(err, ErrTimelineCorrection):
		return invalid("The correction must reference an entry of this client.")
	case errors.Is(err, ErrInvalidQuery):
		return invalid("The sort or filter is invalid.")
	case errors.Is(err, ErrInvalidInput), errors.Is(err, usecases.ErrInvalidInput):
		return invalid("The client input is invalid.")
	default:
		return err
	}
}

func clientSurfaceError(surface usecases.Surface, err error) error {
	if surface == usecases.SurfaceAPI {
		return clientAPIError(err)
	}
	return clientUseCaseError(err)
}

func isClientWriteTargetError(err error) bool {
	return errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrNotFound) ||
		errors.Is(err, ErrNotFound) || errors.Is(err, ErrFieldNotFound) || errors.Is(err, ErrOptionNotFound) ||
		errors.Is(err, ErrPreconditionFailed) || errors.Is(err, workspacetools.ErrPreconditionFailed) ||
		errors.Is(err, ErrHasFinancialRecords) ||
		errors.Is(err, ErrFieldArchived) || errors.Is(err, ErrFieldNotArchived) ||
		errors.Is(err, ErrNotChoiceField) || errors.Is(err, ErrOptionLimit) ||
		errors.Is(err, ErrInvalidOption) || errors.Is(err, ErrTimelineCorrection)
}

func (s *Service) concealClientWrite(ctx context.Context, ex usecases.Execution, clientID ClientID, err error) (bool, error) {
	if !isClientWriteTargetError(err) {
		return false, err
	}
	plan, readErr := s.auth.PlanResourceAccess(ctx, ex.Actor, ex.WorkspaceID, clientRead)
	if errors.Is(readErr, identity.ErrForbidden) {
		return true, nil
	}
	if readErr != nil {
		return false, readErr
	}
	if !plan.Allows(identity.ResourceAttributes{}) {
		_, getErr := s.Get(ctx, ex.Actor, ex.WorkspaceID, clientID)
		if errors.Is(getErr, ErrNotFound) || errors.Is(getErr, identity.ErrForbidden) {
			return true, nil
		}
		if getErr != nil {
			return false, getErr
		}
	}
	return false, err
}

func (s *Service) concealFieldWrite(ctx context.Context, ex usecases.Execution, err error) (bool, error) {
	if !isClientWriteTargetError(err) {
		return false, err
	}
	plan, readErr := s.auth.PlanResourceAccess(ctx, ex.Actor, ex.WorkspaceID, clientFieldsRead)
	if errors.Is(readErr, identity.ErrForbidden) || (readErr == nil && !plan.Allows(identity.ResourceAttributes{})) {
		return true, nil
	}
	if readErr != nil {
		return false, readErr
	}
	return false, err
}

func (s *Service) apiClientWriteFailure(ctx context.Context, ex usecases.Execution, clientID ClientID, err error) (usecases.Reply[any], error) {
	concealed, mapped := s.concealClientWrite(ctx, ex, clientID, err)
	if concealed {
		return usecases.Reply[any]{Data: apiNoContent{}}, nil
	}
	return usecases.Reply[any]{}, clientAPIError(mapped)
}

func (s *Service) apiFieldWriteFailure(ctx context.Context, ex usecases.Execution, err error) (usecases.Reply[any], error) {
	concealed, mapped := s.concealFieldWrite(ctx, ex, err)
	if concealed {
		return usecases.Reply[any]{Data: apiNoContent{}}, nil
	}
	return usecases.Reply[any]{}, clientAPIError(mapped)
}

func apiPreconditionError(surface usecases.Surface, version int64) error {
	if surface != usecases.SurfaceAPI {
		return nil
	}
	switch version {
	case 0:
		return apiHTTPProblem{
			status: http.StatusPreconditionRequired, code: "precondition-required",
			detail: "If-Match is required.",
			cause:  fmt.Errorf("%w: If-Match is required", usecases.ErrInvalidInput),
		}
	case -1:
		return apiHTTPProblem{
			status: http.StatusPreconditionFailed, code: "precondition-failed",
			detail: "The entity tag is invalid or stale.",
			cause:  fmt.Errorf("%w: If-Match is invalid", usecases.ErrInvalidInput),
		}
	}
	return nil
}

func parseClientValueInputForSurface(surface usecases.Surface, input clientValueUseCaseInput) (ClientID, FieldID, error) {
	clientID, err := parseClientIDForSurface(surface, input.ClientID)
	if err != nil {
		return 0, 0, err
	}
	fieldID, err := parseFieldIDForSurface(surface, input.FieldID)
	if err != nil {
		return 0, 0, err
	}
	if input.ExpectedVersion < 1 && surface != usecases.SurfaceAPI && surface != usecases.SurfacePrivateUI {
		return 0, 0, fmt.Errorf("%w: expectedVersion is required", usecases.ErrInvalidInput)
	}
	return clientID, fieldID, nil
}

func parseClientIDForSurface(surface usecases.Surface, raw string) (ClientID, error) {
	clientID, err := ParseClientID(raw)
	if err == nil {
		return clientID, nil
	}
	if surface == usecases.SurfaceAPI || surface == usecases.SurfaceMCP {
		// ZeroID lets the service answer not-found, matching the legacy
		// MCP Parse-or-Zero behavior for malformed or foreign IDs.
		return 0, nil
	}
	return 0, fmt.Errorf("%w: clientId is invalid", usecases.ErrInvalidInput)
}

func parseFieldIDForSurface(surface usecases.Surface, raw string) (FieldID, error) {
	fieldID, err := ParseFieldID(raw)
	if err == nil {
		return fieldID, nil
	}
	if surface == usecases.SurfaceAPI || surface == usecases.SurfaceMCP {
		return 0, nil
	}
	return 0, fmt.Errorf("%w: fieldId is invalid", usecases.ErrInvalidInput)
}

func parseOptionIDForSurface(surface usecases.Surface, raw string) (OptionID, error) {
	optionID, err := ParseOptionID(raw)
	if err == nil {
		return optionID, nil
	}
	if surface == usecases.SurfaceAPI || surface == usecases.SurfaceMCP {
		return 0, nil
	}
	return 0, fmt.Errorf("%w: optionId is invalid", usecases.ErrInvalidInput)
}

func routeVersionValue(header string) int64 {
	if header == "" {
		return 0
	}
	if len(header) < 4 || !strings.HasPrefix(header, `"v`) || !strings.HasSuffix(header, `"`) {
		return -1
	}
	version, err := strconv.ParseInt(header[2:len(header)-1], 10, 64)
	if err != nil || version < 1 {
		return -1
	}
	return version
}

// parseAPIClientListQuery keeps the legacy REST list contract: repeated
// filters are allowed without the browser limits, and sort uses a leading
// minus for descending order.
func parseAPIClientListQuery(rawQuery string) (ListInput, error) {
	values, err := url.ParseQuery(strings.TrimSpace(rawQuery))
	if err != nil {
		return ListInput{}, errors.New("invalid list query")
	}
	for key, entries := range values {
		switch key {
		case "limit", "page", "sort", "archived":
			if len(entries) != 1 || entries[0] == "" {
				return ListInput{}, errors.New("invalid list query")
			}
		case "filter":
			for _, entry := range entries {
				if entry == "" {
					return ListInput{}, errors.New("invalid filter")
				}
			}
		default:
			return ListInput{}, errors.New("unknown query parameter")
		}
	}
	page := 1
	if raw := values.Get("page"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > MaxListPage {
			return ListInput{}, errors.New("invalid page")
		}
		page = parsed
	}
	limit := 50
	if raw := values.Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			return ListInput{}, errors.New("invalid limit")
		}
		limit = parsed
	}
	input := ListInput{Page: page, Limit: limit, Archived: values.Get("archived")}
	if raw := values.Get("sort"); raw != "" {
		field := strings.TrimPrefix(raw, "-")
		if field == "" {
			return ListInput{}, errors.New("invalid sort")
		}
		input.Sort = SortInput{Field: field, Descending: strings.HasPrefix(raw, "-")}
	}
	for _, raw := range values["filter"] {
		parts := strings.SplitN(raw, ":", 3)
		if len(parts) != 3 || parts[0] == "" {
			return ListInput{}, errors.New("invalid filter")
		}
		input.Filters = append(input.Filters, FilterInput{Field: parts[0], Op: parts[1], Value: parts[2]})
	}
	return input, nil
}

// privateUIProblem carries the additive private UI problem contract. The root
// private UI adapter reads these methods structurally and keeps the public API
// error mapping unchanged.
type privateUIProblem struct {
	status int
	code   string
	detail string
	fields map[string]string
	cause  error
}

func (e privateUIProblem) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return e.code + ": " + e.detail
}

func (e privateUIProblem) Unwrap() error { return e.cause }

func (e privateUIProblem) HTTPProblem() (int, string, string) {
	return e.status, e.code, e.detail
}

func (e privateUIProblem) HTTPProblemFields() map[string]string { return e.fields }

func clientPrivateUIReadError(err error) error {
	if err == nil {
		return nil
	}
	var problem privateUIProblem
	if errors.As(err, &problem) {
		return err
	}
	switch {
	case errors.Is(err, identity.ErrForbidden):
		return privateUIProblem{status: http.StatusForbidden, code: "client-detail-denied", detail: "The requested client is not available.", cause: err}
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrFieldNotFound), errors.Is(err, ErrOptionNotFound):
		return privateUIProblem{status: http.StatusNotFound, code: "client-not-found", detail: "The requested client is not available.", cause: err}
	default:
		return privateUIProblem{status: http.StatusInternalServerError, code: "client-detail-failed", detail: "Unable to load the client.", cause: err}
	}
}

func clientPrivateUIDetailError(err error) error {
	if err == nil {
		return nil
	}
	var problem privateUIProblem
	if errors.As(err, &problem) {
		return err
	}
	invalid := func(code, detail string, fields map[string]string) error {
		return privateUIProblem{
			status: http.StatusUnprocessableEntity, code: code, detail: detail, fields: fields,
			cause: fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err),
		}
	}
	switch {
	case errors.Is(err, ErrPreconditionFailed), errors.Is(err, workspacetools.ErrPreconditionFailed):
		return privateUIProblem{status: http.StatusPreconditionFailed, code: "client-changed", detail: "This client changed.", cause: err}
	case errors.Is(err, ErrFieldArchived):
		return privateUIProblem{status: http.StatusConflict, code: "client-field-archived", detail: "That custom field is archived.", cause: err}
	case errors.Is(err, ErrDisplayNameRequired):
		return invalid("client-invalid", "Check the highlighted fields, then try again.", map[string]string{"displayName": "The display name is required."})
	case errors.Is(err, ErrInvalidEmail):
		return invalid("client-invalid", "Check the highlighted fields, then try again.", map[string]string{"email": "The email address is invalid."})
	case errors.Is(err, ErrInvalidOption):
		return invalid("client-invalid", "Check the highlighted fields, then try again.", map[string]string{"value": "Choose one of the listed options."})
	case errors.Is(err, ErrValueRequired):
		return invalid("client-invalid", "Check the highlighted fields, then try again.", map[string]string{"value": "A value is required; clear the field to remove it."})
	case errors.Is(err, ErrTimelineTextRequired):
		return invalid("client-timeline-invalid", "Check the highlighted fields, then try again.", map[string]string{"text": "The timeline text is required."})
	case errors.Is(err, ErrTimelineTextTooLong):
		return invalid("client-timeline-invalid", "Check the highlighted fields, then try again.", map[string]string{"text": "The timeline text exceeds 2000 characters."})
	case errors.Is(err, ErrTimelineType):
		return invalid("client-timeline-invalid", "Check the highlighted fields, then try again.", map[string]string{"type": "Choose a timeline type."})
	case errors.Is(err, ErrTimelineChannel):
		return invalid("client-timeline-invalid", "Check the highlighted fields, then try again.", map[string]string{"channel": "Choose a timeline channel."})
	case errors.Is(err, ErrTimelineCorrection):
		return invalid("client-timeline-invalid", "Check the highlighted fields, then try again.", map[string]string{"correctsId": "Choose a timeline entry of this client."})
	case errors.Is(err, ErrInvalidInput):
		return invalid("client-invalid", "The client values are invalid.", nil)
	case errors.Is(err, identity.ErrManagedClientCapacity):
		return privateUIProblem{status: http.StatusUnprocessableEntity, code: "client-capacity", detail: "The managed workspace client limit is reached.", cause: err}
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		return privateUIProblem{status: http.StatusUnprocessableEntity, code: "client-capacity-uncertain", detail: "The managed workspace client limit cannot be checked right now.", cause: err}
	case errors.Is(err, identity.ErrForbidden):
		return privateUIProblem{status: http.StatusForbidden, code: "client-detail-denied", detail: "The requested client action is not available.", cause: err}
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrFieldNotFound), errors.Is(err, ErrOptionNotFound):
		return privateUIProblem{status: http.StatusNotFound, code: "client-not-found", detail: "The requested client is not available.", cause: err}
	default:
		return privateUIProblem{status: http.StatusInternalServerError, code: "client-detail-failed", detail: "Unable to save the client.", cause: err}
	}
}
