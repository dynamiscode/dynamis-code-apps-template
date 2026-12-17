package listviews

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

const uiPrefix = "/_internal/ui/v1"

// listViewPathRoute merges the path's list key and optional view ID into the
// JSON request body so the same typed use-case input serves direct callers and
// the legacy private UI routes.
func listViewPathRoute(includeList, includeView, clearView bool) func(*http.Request) (json.RawMessage, error) {
	return func(request *http.Request) (json.RawMessage, error) {
		body, err := routeBody(request)
		if err != nil {
			return nil, err
		}
		if includeList {
			body["listKey"], _ = json.Marshal(request.PathValue("list"))
		}
		if clearView {
			body["viewId"] = json.RawMessage("0")
		} else if includeView {
			parsed, err := strconv.ParseInt(request.PathValue("viewId"), 10, 64)
			if err != nil || parsed <= 0 {
				return nil, fmt.Errorf("viewId is invalid")
			}
			body["viewId"] = json.RawMessage(strconv.FormatInt(parsed, 10))
		}
		return json.Marshal(body)
	}
}

// listViewApplyRoute accepts the legacy optional {q} body field but passes only
// the path list and view ID to the use case.
func listViewApplyRoute(request *http.Request) (json.RawMessage, error) {
	raw, err := usecases.DefaultJSONRoute(request)
	if err != nil {
		return nil, err
	}
	var body struct {
		Q string `json:"q"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		return nil, err
	}
	parsed, err := strconv.ParseInt(request.PathValue("viewId"), 10, 64)
	if err != nil || parsed <= 0 {
		return nil, fmt.Errorf("viewId is invalid")
	}
	return json.Marshal(map[string]any{
		"listKey": request.PathValue("list"),
		"viewId":  parsed,
	})
}

func routeBody(request *http.Request) (map[string]json.RawMessage, error) {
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
	return body, nil
}
