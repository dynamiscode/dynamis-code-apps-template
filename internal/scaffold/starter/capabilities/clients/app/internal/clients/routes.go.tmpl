package clients

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	clientsAPIPrefix       = "/api/v1/workspaces/{workspaceId}"
	clientsPrivateUIPrefix = "/_internal/ui/v1/workspaces/{workspaceId}"
)

func decodeRouteJSON(value any) (json.RawMessage, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func decodeRouteBody(r *http.Request, destination any) error {
	return decodeRouteBodyWithEmpty(r, destination, true)
}

func decodeRouteRequiredBody(r *http.Request, destination any) error {
	return decodeRouteBodyWithEmpty(r, destination, false)
}

func decodeRouteBodyWithEmpty(r *http.Request, destination any, allowEmpty bool) error {
	if r == nil || r.Body == nil {
		if allowEmpty {
			return nil
		}
		return errors.New("request body is required")
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		if allowEmpty && errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON value")
	}
	return nil
}

func rejectRouteQuery(r *http.Request) error {
	if len(r.URL.Query()) != 0 {
		return errors.New("query parameters are not allowed")
	}
	return nil
}

func routeClientID(r *http.Request, allowNumeric bool) (string, error) {
	raw := r.PathValue("clientId")
	if raw == "" {
		return "", errors.New("clientId is required")
	}
	if allowNumeric {
		if _, err := ParseClientID(raw); err != nil {
			if value, parseErr := strconv.ParseInt(raw, 10, 64); parseErr == nil && value > 0 {
				return ClientID(value).String(), nil
			}
		}
	}
	return raw, nil
}

func routeFieldID(r *http.Request) (string, error) {
	raw := r.PathValue("fieldId")
	if raw == "" {
		return "", errors.New("fieldId is required")
	}
	return raw, nil
}

func routeOptionID(r *http.Request) (string, error) {
	raw := r.PathValue("optionId")
	if raw == "" {
		return "", errors.New("optionId is required")
	}
	return raw, nil
}

func decodeClientListAPIRoute(r *http.Request) (json.RawMessage, error) {
	if _, err := parseAPIClientListQuery(r.URL.RawQuery); err != nil {
		return nil, err
	}
	return decodeRouteJSON(clientListUseCaseInput{Query: r.URL.RawQuery})
}

func decodeClientListPrivateUIRoute(r *http.Request) (json.RawMessage, error) {
	return decodeRouteJSON(clientListUseCaseInput{Query: r.URL.RawQuery})
}

func clientListQueryFromInput(input clientListUseCaseInput) string {
	if raw := strings.TrimSpace(input.Query); raw != "" {
		return raw
	}
	if input.Search == "" && input.Archived == "" && input.Limit == 0 && input.Page == 0 {
		return ""
	}
	values := url.Values{}
	if input.Search != "" {
		values.Set("q", input.Search)
	}
	if input.Archived != "" {
		values.Set("archived", input.Archived)
	}
	if input.Limit != 0 {
		values.Set("limit", strconv.Itoa(input.Limit))
	}
	if input.Page != 0 {
		values.Set("page", strconv.Itoa(input.Page))
	}
	return values.Encode()
}

func decodeClientGetAPIRoute(r *http.Request) (json.RawMessage, error) {
	if err := rejectRouteQuery(r); err != nil {
		return nil, err
	}
	clientID, err := routeClientID(r, false)
	if err != nil {
		return nil, err
	}
	return decodeRouteJSON(clientIDUseCaseInput{ClientID: clientID})
}

func decodeClientGetPrivateUIRoute(r *http.Request) (json.RawMessage, error) {
	clientID, err := routeClientID(r, true)
	if err != nil {
		return nil, err
	}
	page := 1
	if raw := r.URL.Query().Get("timeline_page"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 1000000 {
			return nil, errors.New("invalid timeline page")
		}
		page = parsed
	}
	return decodeRouteJSON(clientGetUseCaseInput{ClientID: clientID, TimelinePage: page})
}

func decodeClientCreateAPIRoute(r *http.Request) (json.RawMessage, error) {
	if err := rejectRouteQuery(r); err != nil {
		return nil, err
	}
	var body clientCreateUseCaseInput
	if err := decodeRouteBody(r, &body); err != nil {
		return nil, err
	}
	return decodeRouteJSON(body)
}

func decodeClientCreatePrivateUIRoute(r *http.Request) (json.RawMessage, error) {
	var body clientCreateUseCaseInput
	if err := decodeRouteBody(r, &body); err != nil {
		return nil, err
	}
	return decodeRouteJSON(body)
}

func decodeClientUpdateAPIRoute(r *http.Request) (json.RawMessage, error) {
	if err := rejectRouteQuery(r); err != nil {
		return nil, err
	}
	clientID, err := routeClientID(r, false)
	if err != nil {
		return nil, err
	}
	version := routeVersionValue(r.Header.Get("If-Match"))
	var body struct {
		DisplayName *string `json:"displayName"`
		Email       *string `json:"email"`
		Phone       *string `json:"phone"`
		Notes       *string `json:"notes"`
	}
	if err := decodeRouteBody(r, &body); err != nil {
		return nil, err
	}
	return decodeRouteJSON(clientUpdateUseCaseInput{
		ClientID: clientID, ExpectedVersion: version,
		DisplayName: body.DisplayName, Email: body.Email, Phone: body.Phone, Notes: body.Notes,
	})
}

func decodeClientDetailUpdatePrivateUIRoute(r *http.Request) (json.RawMessage, error) {
	clientID, err := routeClientID(r, true)
	if err != nil {
		return nil, err
	}
	var body struct {
		Version     int64  `json:"version"`
		DisplayName string `json:"displayName"`
		Email       string `json:"email"`
		Phone       string `json:"phone"`
		Notes       string `json:"notes"`
	}
	if err := decodeRouteRequiredBody(r, &body); err != nil {
		return nil, err
	}
	return decodeRouteJSON(clientUpdateUseCaseInput{
		ClientID: clientID, ExpectedVersion: body.Version,
		DisplayName: &body.DisplayName, Email: &body.Email, Phone: &body.Phone, Notes: &body.Notes,
	})
}

func decodeClientDetailFieldPrivateUIRoute(r *http.Request) (json.RawMessage, error) {
	clientID, err := routeClientID(r, true)
	if err != nil {
		return nil, err
	}
	var body struct {
		Field   string `json:"field"`
		Value   string `json:"value"`
		Version int64  `json:"version"`
	}
	if err := decodeRouteRequiredBody(r, &body); err != nil {
		return nil, err
	}
	input := clientUpdateUseCaseInput{ClientID: clientID, ExpectedVersion: body.Version, FieldRoute: true}
	switch body.Field {
	case "display_name":
		input.DisplayName = &body.Value
	case FieldEmail:
		input.Email = &body.Value
	case FieldPhone:
		input.Phone = &body.Value
	case FieldNotes:
		input.Notes = &body.Value
	default:
		input.InvalidField = body.Field
	}
	return decodeRouteJSON(input)
}

func decodeClientArchiveAPIRoute(r *http.Request) (json.RawMessage, error) {
	if err := rejectRouteQuery(r); err != nil {
		return nil, err
	}
	clientID, err := routeClientID(r, false)
	if err != nil {
		return nil, err
	}
	return decodeRouteJSON(ClientArchiveInput{ClientID: clientID})
}

func decodeClientArchivePrivateUIRoute(r *http.Request) (json.RawMessage, error) {
	clientID, err := routeClientID(r, true)
	if err != nil {
		return nil, err
	}
	return decodeRouteJSON(ClientArchiveInput{ClientID: clientID})
}

func decodeClientDeleteAPIRoute(r *http.Request) (json.RawMessage, error) {
	if err := rejectRouteQuery(r); err != nil {
		return nil, err
	}
	clientID, err := routeClientID(r, false)
	if err != nil {
		return nil, err
	}
	return decodeRouteJSON(assistantClientDeleteArgs{ClientID: clientID})
}

func decodeClientValuesListAPIRoute(r *http.Request) (json.RawMessage, error) {
	if err := rejectRouteQuery(r); err != nil {
		return nil, err
	}
	clientID, err := routeClientID(r, false)
	if err != nil {
		return nil, err
	}
	return decodeRouteJSON(clientIDUseCaseInput{ClientID: clientID})
}

func decodeClientValueSetAPIRoute(r *http.Request) (json.RawMessage, error) {
	if err := rejectRouteQuery(r); err != nil {
		return nil, err
	}
	clientID, err := routeClientID(r, false)
	if err != nil {
		return nil, err
	}
	fieldID, err := routeFieldID(r)
	if err != nil {
		return nil, err
	}
	version := routeVersionValue(r.Header.Get("If-Match"))
	var body struct {
		Value string `json:"value"`
	}
	if err := decodeRouteBody(r, &body); err != nil {
		return nil, err
	}
	return decodeRouteJSON(clientValueUseCaseInput{
		ClientID: clientID, ExpectedVersion: version, FieldID: fieldID, Value: body.Value,
	})
}

func decodeClientValueSetPrivateUIRoute(r *http.Request) (json.RawMessage, error) {
	clientID, err := routeClientID(r, true)
	if err != nil {
		return nil, err
	}
	fieldID, err := routeFieldID(r)
	if err != nil {
		return nil, err
	}
	var body struct {
		Value   string `json:"value"`
		Version int64  `json:"version"`
	}
	if err := decodeRouteRequiredBody(r, &body); err != nil {
		return nil, err
	}
	return decodeRouteJSON(clientValueUseCaseInput{
		ClientID: clientID, ExpectedVersion: body.Version, FieldID: fieldID, Value: body.Value,
	})
}

func decodeClientValueClearAPIRoute(r *http.Request) (json.RawMessage, error) {
	if err := rejectRouteQuery(r); err != nil {
		return nil, err
	}
	clientID, err := routeClientID(r, false)
	if err != nil {
		return nil, err
	}
	fieldID, err := routeFieldID(r)
	if err != nil {
		return nil, err
	}
	version := routeVersionValue(r.Header.Get("If-Match"))
	return decodeRouteJSON(clientValueUseCaseInput{ClientID: clientID, ExpectedVersion: version, FieldID: fieldID})
}

func decodeClientValueClearPrivateUIRoute(r *http.Request) (json.RawMessage, error) {
	clientID, err := routeClientID(r, true)
	if err != nil {
		return nil, err
	}
	fieldID, err := routeFieldID(r)
	if err != nil {
		return nil, err
	}
	var body struct {
		Version int64 `json:"version"`
	}
	if err := decodeRouteRequiredBody(r, &body); err != nil {
		return nil, err
	}
	return decodeRouteJSON(clientValueUseCaseInput{ClientID: clientID, ExpectedVersion: body.Version, FieldID: fieldID})
}

func decodeClientTimelineListAPIRoute(r *http.Request) (json.RawMessage, error) {
	query := r.URL.Query()
	for key, values := range query {
		if (key != "limit" && key != "page") || len(values) != 1 || values[0] == "" {
			return nil, errors.New("invalid timeline query")
		}
	}
	limit := 50
	if raw := query.Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			return nil, errors.New("invalid timeline limit")
		}
		limit = parsed
	}
	page := 1
	if raw := query.Get("page"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > MaxListPage {
			return nil, errors.New("invalid timeline page")
		}
		page = parsed
	}
	clientID, err := routeClientID(r, false)
	if err != nil {
		return nil, err
	}
	return decodeRouteJSON(clientTimelineListUseCaseInput{ClientID: clientID, Limit: limit, Page: page})
}

func decodeClientTimelineAddRoute(r *http.Request, allowNumeric, rejectQuery bool) (json.RawMessage, error) {
	if rejectQuery {
		if err := rejectRouteQuery(r); err != nil {
			return nil, err
		}
	}
	clientID, err := routeClientID(r, allowNumeric)
	if err != nil {
		return nil, err
	}
	var body struct {
		Type       string  `json:"type"`
		Channel    string  `json:"channel"`
		Direction  string  `json:"direction"`
		RequestKey string  `json:"requestKey"`
		Text       string  `json:"text"`
		CorrectsID *string `json:"correctsId"`
	}
	if err := decodeRouteBody(r, &body); err != nil {
		return nil, err
	}
	return decodeRouteJSON(clientTimelineUseCaseInput{
		ClientID: clientID, Type: body.Type, Channel: body.Channel, Direction: body.Direction, RequestKey: body.RequestKey, Text: body.Text, CorrectsID: body.CorrectsID,
	})
}

func decodeClientTimelineAddAPIRoute(r *http.Request) (json.RawMessage, error) {
	return decodeClientTimelineAddRoute(r, false, true)
}

func decodeClientTimelineAddPrivateUIRoute(r *http.Request) (json.RawMessage, error) {
	return decodeClientTimelineAddRoute(r, true, false)
}

func decodeClientFieldsListAPIRoute(r *http.Request) (json.RawMessage, error) {
	query := r.URL.Query()
	for key, values := range query {
		if key != "includeArchived" || len(values) != 1 || values[0] == "" {
			return nil, errors.New("invalid field list query")
		}
	}
	includeArchived := false
	switch query.Get("includeArchived") {
	case "", "false":
	case "true":
		includeArchived = true
	default:
		return nil, errors.New("invalid includeArchived")
	}
	return decodeRouteJSON(clientFieldsListUseCaseInput{IncludeArchived: includeArchived})
}

func decodeClientFieldsListPrivateUIRoute(*http.Request) (json.RawMessage, error) {
	return decodeRouteJSON(clientFieldsListUseCaseInput{})
}

func decodeClientFieldCreateRoute(r *http.Request, rejectQuery bool) (json.RawMessage, error) {
	if rejectQuery {
		if err := rejectRouteQuery(r); err != nil {
			return nil, err
		}
	}
	var body clientFieldDefineUseCaseInput
	if err := decodeRouteBody(r, &body); err != nil {
		return nil, err
	}
	return decodeRouteJSON(body)
}

func decodeClientFieldCreateAPIRoute(r *http.Request) (json.RawMessage, error) {
	return decodeClientFieldCreateRoute(r, true)
}

func decodeClientFieldCreatePrivateUIRoute(r *http.Request) (json.RawMessage, error) {
	return decodeClientFieldCreateRoute(r, false)
}

func decodeClientFieldBatchCreatePrivateUIRoute(r *http.Request) (json.RawMessage, error) {
	var body clientFieldBatchCreateUseCaseInput
	if err := decodeRouteBody(r, &body); err != nil {
		return nil, err
	}
	return decodeRouteJSON(body)
}

func decodeClientFieldIDRoute(r *http.Request, rejectQuery bool) (json.RawMessage, error) {
	if rejectQuery {
		if err := rejectRouteQuery(r); err != nil {
			return nil, err
		}
	}
	fieldID, err := routeFieldID(r)
	if err != nil {
		return nil, err
	}
	return decodeRouteJSON(clientFieldIDUseCaseInput{FieldID: fieldID})
}

func decodeClientFieldIDAPIRoute(r *http.Request) (json.RawMessage, error) {
	return decodeClientFieldIDRoute(r, true)
}

func decodeClientFieldIDPrivateUIRoute(r *http.Request) (json.RawMessage, error) {
	return decodeClientFieldIDRoute(r, false)
}

func decodeClientFieldOptionListAPIRoute(r *http.Request) (json.RawMessage, error) {
	return decodeClientFieldIDAPIRoute(r)
}

func decodeClientFieldOptionAddRoute(r *http.Request, rejectQuery bool) (json.RawMessage, error) {
	if rejectQuery {
		if err := rejectRouteQuery(r); err != nil {
			return nil, err
		}
	}
	fieldID, err := routeFieldID(r)
	if err != nil {
		return nil, err
	}
	var body struct {
		Label string `json:"label"`
	}
	if err := decodeRouteBody(r, &body); err != nil {
		return nil, err
	}
	return decodeRouteJSON(clientOptionAddUseCaseInput{FieldID: fieldID, Label: body.Label})
}

func decodeClientFieldOptionAddAPIRoute(r *http.Request) (json.RawMessage, error) {
	return decodeClientFieldOptionAddRoute(r, true)
}

func decodeClientFieldOptionAddPrivateUIRoute(r *http.Request) (json.RawMessage, error) {
	return decodeClientFieldOptionAddRoute(r, false)
}

func decodeClientFieldOptionDeleteRoute(r *http.Request, rejectQuery bool) (json.RawMessage, error) {
	if rejectQuery {
		if err := rejectRouteQuery(r); err != nil {
			return nil, err
		}
	}
	fieldID, err := routeFieldID(r)
	if err != nil {
		return nil, err
	}
	optionID, err := routeOptionID(r)
	if err != nil {
		return nil, err
	}
	return decodeRouteJSON(clientOptionDeleteUseCaseInput{FieldID: fieldID, OptionID: optionID})
}

func decodeClientFieldOptionDeleteAPIRoute(r *http.Request) (json.RawMessage, error) {
	return decodeClientFieldOptionDeleteRoute(r, true)
}

func decodeClientFieldOptionDeletePrivateUIRoute(r *http.Request) (json.RawMessage, error) {
	return decodeClientFieldOptionDeleteRoute(r, false)
}
