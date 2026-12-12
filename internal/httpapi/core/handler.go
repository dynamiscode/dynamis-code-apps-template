package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/platform/telemetry"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	"example.com/dynamis-code/apps-template/internal/webhooks"
)

type handler struct {
	db           *sql.DB
	identity     *identity.Service
	oidc         *identity.OIDCRegistry
	cfg          config.HTTP
	logger       *slog.Logger
	portability  *portability.Service
	publicURL    string
	mailer       appmail.Sender
	managedEmail ManagedEmailService
	webhooks     *webhooks.Service
	scheduling   *scheduling.Service
	router       *httpapi.Router
}

func (h *handler) exportWorkspace(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	if len(request.URL.Query()) != 0 {
		h.invalidRequest(writer, request, "The export parameters are invalid.")
		return
	}
	principal, ok := h.workspaceBearer(writer, request, workspaceID, identity.Permission("exports:create"))
	if !ok {
		return
	}
	encoded, err := h.portability.Export(
		request.Context(), principal, workspaceID, h.auditContext(request),
	)
	if errors.Is(err, identity.ErrForbidden) {
		writeProblem(writer, request, http.StatusForbidden, "forbidden", "Access is denied.")
		return
	}
	if errors.Is(err, portability.ErrLimit) {
		writeProblem(
			writer, request, http.StatusConflict, "export-limit",
			"The workspace export limit was reached. Reduce retained data or raise the configured limit.",
		)
		return
	}
	if err != nil {
		h.internal(writer, request)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("Content-Disposition", `attachment; filename="workspace-export.json"`)
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(encoded)
}

func (h *handler) liveness(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{"status": "alive"})
}

func (h *handler) readiness(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	ctx, cancel := context.WithTimeout(request.Context(), h.cfg.ReadinessTimeout)
	defer cancel()
	if err := h.db.PingContext(ctx); err != nil {
		telemetry.RecordDatabaseHealth(request.Context(), false, time.Since(started))
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{
			"status": "not_ready", "failedChecks": []string{"database"},
		})
		return
	}
	telemetry.RecordDatabaseHealth(request.Context(), true, time.Since(started))
	writeJSON(writer, http.StatusOK, map[string]string{"status": "ready"})
}

func (h *handler) openAPI(writer http.ResponseWriter, request *http.Request) {
	openapi, err := h.router.OpenAPI()
	if err != nil {
		h.internal(writer, request)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set("Cache-Control", "public, max-age=300")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(openapi)
}

func (h *handler) login(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(request, &input); err != nil {
		h.badJSON(writer, request, err)
		return
	}
	userID, err := h.identity.AuthenticateLocal(
		request.Context(), input.Email, input.Password,
	)
	if err != nil {
		writeProblem(
			writer, request, http.StatusUnauthorized, "invalid-credentials",
			"The email or password is invalid.",
		)
		return
	}
	mfaEnrolled, err := h.identity.MFAEnrolled(request.Context(), userID)
	if err != nil {
		h.internal(writer, request)
		return
	}
	if mfaEnrolled {
		challenge, err := h.identity.BeginMFALogin(request.Context(), userID, h.auditContext(request))
		if err != nil {
			h.internal(writer, request)
			return
		}
		writer.Header().Set("Cache-Control", "no-store")
		writeJSON(writer, http.StatusAccepted, map[string]any{
			"mfaRequired": true, "challenge": challenge.Token,
			"methods": challenge.Methods, "passkeyOptions": json.RawMessage(challenge.PasskeyJSON),
		})
		return
	}
	session, err := h.identity.CreateSession(
		request.Context(), userID, "local", "", 0, h.auditContext(request),
	)
	if err != nil {
		h.internal(writer, request)
		return
	}
	h.writeAuthenticatedSession(writer, request, session)
}

func (h *handler) logout(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	cookie, err := request.Cookie("session")
	if err != nil {
		h.unauthorized(writer, request)
		return
	}
	session, err := h.identity.AuthenticateSession(request.Context(), cookie.Value)
	if err != nil {
		h.unauthorized(writer, request)
		return
	}
	if !h.identity.VerifyCSRF(
		request.Context(), session.ID, request.Header.Get("X-CSRF-Token"),
	) {
		writeProblem(
			writer, request, http.StatusForbidden, "csrf-invalid",
			"The CSRF token is invalid.",
		)
		return
	}
	providerID, err := h.identity.RevokeSession(
		request.Context(), session.UserID, session.ID, h.auditContext(request),
	)
	if err != nil {
		h.unauthorized(writer, request)
		return
	}
	policy := identity.BrowserCookiePolicy(h.cfg.Secure)
	http.SetCookie(writer, &http.Cookie{
		Name: "session", Path: "/", MaxAge: -1, Expires: time.Unix(1, 0),
		HttpOnly: policy.HTTPOnly, Secure: policy.Secure, SameSite: policy.SameSite,
	})
	http.SetCookie(writer, &http.Cookie{
		Name: "csrf", Path: "/", MaxAge: -1, Expires: time.Unix(1, 0),
		HttpOnly: true, Secure: policy.Secure, SameSite: policy.SameSite,
	})
	if logoutURL, ok := h.oidc.LogoutURL(providerID); ok {
		writer.Header().Set("X-OIDC-Logout-URL", logoutURL)
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (h *handler) bearerPrincipal(
	writer http.ResponseWriter,
	request *http.Request,
	permission identity.Permission,
) (identity.Principal, bool) {
	parts := strings.Fields(request.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		h.unauthorized(writer, request)
		return identity.Principal{}, false
	}
	principal, err := h.identity.AuthenticateAPIToken(
		request.Context(), parts[1], permission, h.auditContext(request),
	)
	if errors.Is(err, identity.ErrForbidden) {
		writeProblem(
			writer, request, http.StatusForbidden, "insufficient-scope",
			"The credential lacks the required scope.",
		)
		return identity.Principal{}, false
	}
	if err != nil {
		h.unauthorized(writer, request)
		return identity.Principal{}, false
	}
	return principal, true
}

func (h *handler) badJSON(
	writer http.ResponseWriter,
	request *http.Request,
	err error,
) {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		writeProblem(
			writer, request, http.StatusRequestEntityTooLarge, "body-too-large",
			"The request body exceeds the configured limit.",
		)
		return
	}
	h.invalidRequest(writer, request, "The JSON request body is invalid.")
}

func (h *handler) invalidRequest(
	writer http.ResponseWriter,
	request *http.Request,
	detail string,
) {
	writeProblem(writer, request, http.StatusBadRequest, "invalid-request", detail)
}

func (h *handler) unauthorized(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("WWW-Authenticate", "Bearer")
	writeProblem(
		writer, request, http.StatusUnauthorized, "unauthorized",
		"Authentication is required or invalid.",
	)
}

func (h *handler) internal(writer http.ResponseWriter, request *http.Request) {
	h.logger.Error("request failed", "request_id", requestIDFrom(request.Context()))
	internalProblem(writer, request)
}

func (h *handler) auditContext(request *http.Request) identity.AuditContext {
	return identity.AuditContext{
		RequestID:     requestIDFrom(request.Context()),
		SourceAddress: sourceHost(request.RemoteAddr),
	}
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

func validID(value string) bool {
	return validRequestID(value)
}

func parseETag(value string) (int64, bool) {
	if len(value) < 4 || !strings.HasPrefix(value, `"v`) || !strings.HasSuffix(value, `"`) {
		return 0, false
	}
	version, err := strconv.ParseInt(value[2:len(value)-1], 10, 64)
	return version, err == nil && version > 0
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
