package assistant

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

const privateUIAssistantPrefix = "/_internal/ui/v1/workspaces/{workspaceId}/assistant"

func privateUIRoute(method, path string, successStatus int, decode func(*http.Request) (json.RawMessage, error)) usecases.Option {
	return usecases.WithRoute(usecases.RouteBinding{
		Surface: usecases.SurfacePrivateUI, Method: method, Path: path,
		SuccessStatus: successStatus, DecodeRequest: decode,
	})
}

func routeInputWithPath(r *http.Request, pathParams ...string) (json.RawMessage, error) {
	raw, err := usecases.DefaultJSONRoute(r)
	if err != nil {
		return nil, err
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	if body == nil {
		body = map[string]json.RawMessage{}
	}
	for _, name := range pathParams {
		encoded, err := json.Marshal(r.PathValue(name))
		if err != nil {
			return nil, err
		}
		body[name] = encoded
	}
	return json.Marshal(body)
}

func conversationsListRouteInput(r *http.Request) (json.RawMessage, error) {
	query := r.URL.Query()
	for key, entries := range query {
		if key != "q" && key != "page" && key != "limit" {
			return nil, errors.New("conversation list query is invalid")
		}
		if len(entries) > 1 {
			return nil, errors.New("conversation list query is invalid")
		}
	}
	input := assistantConversationsListInput{}
	search := strings.TrimSpace(query.Get("q"))
	if utf8.RuneCountInString(search) > 200 {
		return nil, errors.New("conversation search is too long")
	}
	input.Search = search
	if raw := query.Get("page"); raw != "" {
		page, err := strconv.Atoi(raw)
		if err != nil || page < 1 || page > 10000 {
			return nil, errors.New("conversation page is invalid")
		}
		input.Page = page
	}
	if raw := query.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 100 {
			return nil, errors.New("conversation limit is invalid")
		}
		input.Limit = limit
	}
	return json.Marshal(input)
}

func sendMessageRouteInput(r *http.Request) (json.RawMessage, error) {
	raw, err := usecases.DefaultJSONRoute(r)
	if err != nil {
		return nil, err
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	if body == nil {
		body = map[string]json.RawMessage{}
	}
	for _, field := range []string{"userId", "actorUserId", "actorId"} {
		if value, ok := body[field]; ok && string(bytes.TrimSpace(value)) != "null" {
			return nil, errors.New("actor identity is not allowed")
		}
	}
	if value := r.PathValue("conversationId"); value != "" {
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		body["conversationId"] = encoded
	}
	return json.Marshal(body)
}
