package clients

import (
	"net/http"
	"net/url"

	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
)

func writeProblem(writer http.ResponseWriter, request *http.Request, status int, code, detail string) {
	httpapi.WriteProblem(writer, request, status, code, detail)
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	httpapi.WriteJSON(writer, status, value)
}

func notFoundProblem(writer http.ResponseWriter, request *http.Request) {
	httpapi.NotFoundProblem(writer, request)
}

func decodeJSON(request *http.Request, destination any) error {
	return httpapi.DecodeJSON(request, destination)
}

func parsePage(query url.Values) (int, bool) {
	return httpapi.ParsePage(query)
}

func onlyQuery(request *http.Request, allowed ...string) bool {
	return httpapi.OnlyQuery(request, allowed...)
}

func parseETag(value string) (int64, bool) {
	return httpapi.ParseETag(value)
}

func validID(value string) bool {
	return httpapi.ValidID(value)
}

func etag(version int64) string {
	return httpapi.ETag(version)
}
