package workspaceai

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

const privateUIWorkspaceAIPrefix = "/_internal/ui/v1/workspaces/{workspaceId}/settings/ai"

func privateUIRoute(method, path string, decode func(*http.Request) (json.RawMessage, error)) usecases.Option {
	return usecases.WithRoute(usecases.RouteBinding{
		Surface: usecases.SurfacePrivateUI, Method: method, Path: path,
		DecodeRequest: decode,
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

func providerDeleteRouteInput(r *http.Request) (json.RawMessage, error) {
	connectionID, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("connectionId")), 10, 64)
	if err != nil || connectionID <= 0 {
		return nil, fmt.Errorf("connectionId is invalid")
	}
	raw, err := routeInputWithPath(r)
	if err != nil {
		return nil, err
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	body["connectionId"] = json.RawMessage(strconv.FormatInt(connectionID, 10))
	return json.Marshal(body)
}

func queryBool(r *http.Request, name string) bool {
	value := strings.ToLower(strings.TrimSpace(r.URL.Query().Get(name)))
	return value == "1" || value == "true" || value == "yes"
}

func catalogQueryRouteInput(r *http.Request) (json.RawMessage, error) {
	query := r.URL.Query()
	limit, _ := strconv.Atoi(query.Get("limit"))
	offset, _ := strconv.Atoi(query.Get("offset"))
	minContext, _ := strconv.ParseInt(query.Get("minContext"), 10, 64)
	input := catalogQueryUseCaseInput{
		Provider: strings.TrimSpace(query.Get("provider")), Q: strings.TrimSpace(query.Get("q")),
		Lifecycle: strings.TrimSpace(query.Get("lifecycle")),
		Tools:     queryBool(r, "tools"), Vision: queryBool(r, "vision"), Reasoning: queryBool(r, "reasoning"),
		Streaming: queryBool(r, "streaming"), StructuredOutput: queryBool(r, "structuredOutput"),
		MinContext: minContext, Sort: strings.TrimSpace(query.Get("sort")), Offset: offset, Limit: limit,
	}
	return json.Marshal(input)
}

func operatorCatalogRouteInput(r *http.Request) (json.RawMessage, error) {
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
	action, err := json.Marshal(r.PathValue("action"))
	if err != nil {
		return nil, err
	}
	body["action"] = action
	return json.Marshal(body)
}
