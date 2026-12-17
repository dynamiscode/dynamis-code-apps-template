package webhooks

import (
	"bytes"
	"encoding/json"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

const (
	uiPrefix  = "/_internal/ui/v1"
	apiPrefix = "/api/v1"
)

// webhookRouteInput merges path webhookId into the JSON body. The typed
// use-case input keeps webhookId in one place for direct callers and routes.
func webhookRouteInput(request *http.Request, pathParams ...string) (json.RawMessage, error) {
	raw, err := usecases.DefaultJSONRoute(request)
	if err != nil {
		return nil, err
	}
	body := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil {
			return nil, err
		}
	}
	if body == nil {
		body = map[string]json.RawMessage{}
	}
	for _, name := range pathParams {
		if value := request.PathValue(name); value != "" {
			body[name], _ = json.Marshal(value)
		}
	}
	return json.Marshal(body)
}
