package currency

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

const privateUIWorkspacePrefix = "/_internal/ui/v1/workspaces/{workspaceId}"

// decodeCurrencySaveRoute mirrors the legacy private UI body decoder: strict
// JSON, one value, no unknown fields.
func decodeCurrencySaveRoute(request *http.Request) (json.RawMessage, error) {
	var input currencySaveInput
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return nil, err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("request body must contain one JSON value")
	}
	return json.Marshal(input)
}

func privateUICurrencyRoutes() []usecases.Option {
	return []usecases.Option{
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path:          privateUIWorkspacePrefix + "/settings/currencies",
			SuccessStatus: http.StatusOK,
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          privateUIWorkspacePrefix + "/settings/currencies",
			SuccessStatus: http.StatusOK,
			DecodeRequest: decodeCurrencySaveRoute,
		}),
	}
}
