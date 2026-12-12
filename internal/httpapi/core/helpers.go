package core

import (
	"context"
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

func internalProblem(writer http.ResponseWriter, request *http.Request) {
	httpapi.InternalProblem(writer, request)
}

func methodProblem(writer http.ResponseWriter, request *http.Request) {
	httpapi.MethodProblem(writer, request)
}

func requestIDFrom(ctx context.Context) string {
	return httpapi.RequestIDFrom(ctx)
}

func parsePage(query url.Values) (int, bool) {
	return httpapi.ParsePage(query)
}

func etag(version int64) string {
	return httpapi.ETag(version)
}

func sourceHost(remoteAddress string) string {
	return httpapi.SourceHost(remoteAddress)
}

func validRequestID(value string) bool {
	return httpapi.ValidRequestID(value)
}
