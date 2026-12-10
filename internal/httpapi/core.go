package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func (c Core) WorkspaceBearer(writer http.ResponseWriter, request *http.Request, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Principal, bool) {
	principal, ok := c.BearerPrincipal(writer, request, permission)
	if !ok {
		return identity.Principal{}, false
	}
	if workspaceID == 0 || principal.WorkspaceID != workspaceID {
		writeProblem(writer, request, http.StatusNotFound, "not-found", "The workspace was not found.")
		return identity.Principal{}, false
	}
	return principal, true
}

func (c Core) BearerPrincipal(writer http.ResponseWriter, request *http.Request, permission identity.Permission) (identity.Principal, bool) {
	parts := strings.Fields(request.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		c.unauthorized(writer, request)
		return identity.Principal{}, false
	}
	principal, err := c.Identity.AuthenticateAPIToken(request.Context(), parts[1], permission, c.AuditContext(request))
	if errors.Is(err, identity.ErrForbidden) {
		writeProblem(writer, request, http.StatusForbidden, "insufficient-scope", "The credential lacks the required scope.")
		return identity.Principal{}, false
	}
	if err != nil {
		c.unauthorized(writer, request)
		return identity.Principal{}, false
	}
	return principal, true
}

func (c Core) BadJSON(writer http.ResponseWriter, request *http.Request, err error) {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		writeProblem(writer, request, http.StatusRequestEntityTooLarge, "body-too-large", "The request body exceeds the configured limit.")
		return
	}
	c.InvalidRequest(writer, request, "The JSON request body is invalid.")
}

func (Core) InvalidRequest(writer http.ResponseWriter, request *http.Request, detail string) {
	writeProblem(writer, request, http.StatusBadRequest, "invalid-request", detail)
}

func (c Core) Unauthorized(writer http.ResponseWriter, request *http.Request) {
	c.unauthorized(writer, request)
}

func (c Core) Internal(writer http.ResponseWriter, request *http.Request) {
	logger := c.Logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.Error("request failed", "request_id", requestIDFrom(request.Context()))
	internalProblem(writer, request)
}

func (Core) AuditContext(request *http.Request) identity.AuditContext {
	return identity.AuditContext{RequestID: requestIDFrom(request.Context()), SourceAddress: sourceHost(request.RemoteAddr)}
}

func WithRequestID(request *http.Request, requestID string) *http.Request {
	return request.WithContext(withRequestID(request.Context(), requestID))
}

func (c Core) unauthorized(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("WWW-Authenticate", "Bearer")
	writeProblem(writer, request, http.StatusUnauthorized, "unauthorized", "Authentication is required or invalid.")
}

func DecodeJSON(request *http.Request, destination any) error {
	return decodeJSON(request, destination)
}
func WriteJSON(writer http.ResponseWriter, status int, value any) { writeJSON(writer, status, value) }
func ParsePage(query url.Values) (int, bool)                      { return parsePage(query) }
func OnlyQuery(request *http.Request, allowed ...string) bool     { return onlyQuery(request, allowed...) }
func ParseETag(value string) (int64, bool)                        { return parseETag(value) }
func ValidID(value string) bool                                   { return validID(value) }

func WriteProblem(writer http.ResponseWriter, request *http.Request, status int, code, detail string) {
	writeProblem(writer, request, status, code, detail)
}

func NotFoundProblem(writer http.ResponseWriter, request *http.Request) {
	notFoundProblem(writer, request)
}

func RequestID(request *http.Request) string {
	return requestIDFrom(request.Context())
}

func ValidRequestID(value string) bool       { return validRequestID(value) }
func SourceHost(remoteAddress string) string { return sourceHost(remoteAddress) }
func InternalProblem(writer http.ResponseWriter, request *http.Request) {
	internalProblem(writer, request)
}
func MethodProblem(writer http.ResponseWriter, request *http.Request) {
	methodProblem(writer, request)
}

func decodeJSON(request *http.Request, destination any) error {
	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return errors.New("Content-Type must be application/json")
	}
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON value")
	}
	return nil
}

func onlyQuery(request *http.Request, allowed ...string) bool {
	allow := make(map[string]bool, len(allowed))
	for _, key := range allowed {
		allow[key] = true
	}
	for key, values := range request.URL.Query() {
		if !allow[key] || len(values) != 1 || values[0] == "" {
			return false
		}
	}
	return true
}

func parseETag(value string) (int64, bool) {
	if len(value) < 4 || !strings.HasPrefix(value, `"v`) || !strings.HasSuffix(value, `"`) {
		return 0, false
	}
	version, err := strconv.ParseInt(value[2:len(value)-1], 10, 64)
	return version, err == nil && version > 0
}

func validID(value string) bool { return validRequestID(value) }

func RequestIDFrom(ctx context.Context) string { return requestIDFrom(ctx) }
func ETag(version int64) string                { return etag(version) }
