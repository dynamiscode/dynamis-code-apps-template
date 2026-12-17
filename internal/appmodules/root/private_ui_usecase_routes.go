package root

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

type privateUIAuthKey struct{}

type privateUIAuthentication struct {
	Actor          identity.Principal
	WorkspaceID    identity.WorkspaceID
	RequestID      string
	IdempotencyKey string
}

// mountUseCasePrivateUIRoutes exposes registry use cases on the private UI
// surface using the same service credential, exact-origin, session cookie, and
// CSRF controls as the legacy private UI handler. Exact method+path patterns sit
// alongside the legacy prefix route, so Go's ServeMux prefers them and falls
// back to the legacy handler for everything else.
func mountUseCasePrivateUIRoutes(shared *base.Services, cfg config.RootConfig, registry *usecases.Registry, kernel *usecases.Kernel, exposure usecases.Exposure, mux *http.ServeMux) error {
	if shared == nil || shared.Identity == nil || mux == nil {
		return fmt.Errorf("mount use-case private UI routes: identity and mux are required")
	}
	authenticate := func(request *http.Request) (httpadapter.Authentication, error) {
		auth, ok := request.Context().Value(privateUIAuthKey{}).(privateUIAuthentication)
		if !ok {
			return httpadapter.Authentication{}, fmt.Errorf("%w: private UI authentication is missing", identity.ErrForbidden)
		}
		return httpadapter.Authentication{
			Actor: auth.Actor, WorkspaceID: auth.WorkspaceID,
			PrincipalKind: usecases.PrincipalUser, RequestID: auth.RequestID,
			IdempotencyKey: auth.IdempotencyKey,
		}, nil
	}
	adapter, err := httpadapter.New(registry, kernel, usecases.SurfacePrivateUI, exposure, authenticate, httpadapter.WithErrorWriter(func(writer http.ResponseWriter, request *http.Request, err error) {
		status, code, message := httpadapter.ClassifyError(err)
		writePrivateUIProblem(writer, privateUIRequestIDFromContext(request), status, code, message)
	}))
	if err != nil {
		return fmt.Errorf("compose private UI use-case adapter: %w", err)
	}
	privateMux := http.NewServeMux()
	if err := adapter.Register(privateMux); err != nil {
		return fmt.Errorf("register private UI use-case routes: %w", err)
	}
	for _, descriptor := range registry.ForSurface(usecases.SurfacePrivateUI) {
		if !exposure.Allows(registry, descriptor, usecases.SurfacePrivateUI) {
			continue
		}
		for _, binding := range descriptor.Routes() {
			if binding.Surface != usecases.SurfacePrivateUI {
				continue
			}
			pattern := binding.Method + " " + binding.Path
			handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				requestID := privateUIRequestID(request)
				writer.Header().Set("X-Request-ID", requestID)
				writer.Header().Set("Cache-Control", "private, no-store")
				auth, ok := authorizePrivateUIUseCase(shared, cfg, writer, request, requestID, descriptor.Permissions[0])
				if !ok {
					return
				}
				privateMux.ServeHTTP(writer, request.WithContext(context.WithValue(request.Context(), privateUIAuthKey{}, auth)))
			})
			mux.Handle(pattern, handler)
		}
	}
	return nil
}

func authorizePrivateUIUseCase(shared *base.Services, cfg config.RootConfig, writer http.ResponseWriter, request *http.Request, requestID string, permission identity.Permission) (privateUIAuthentication, bool) {
	if cfg.PrivateUIServiceCredential == "" || !privateUIBearerMatches(request.Header.Get("Authorization"), cfg.PrivateUIServiceCredential) {
		writePrivateUIProblem(writer, requestID, http.StatusUnauthorized, "service-authentication-required", "The service credential is invalid.")
		return privateUIAuthentication{}, false
	}
	if request.Method != http.MethodGet && request.Method != http.MethodHead && request.Method != http.MethodOptions {
		origin := strings.TrimRight(cfg.PublicURL, "/")
		if origin == "" || request.Header.Get("Origin") != origin {
			writePrivateUIProblem(writer, requestID, http.StatusForbidden, "origin-forbidden", "The request origin is not allowed.")
			return privateUIAuthentication{}, false
		}
	}
	secret, ok := privateUISessionSecret(request)
	if !ok {
		writePrivateUIProblem(writer, requestID, http.StatusUnauthorized, "session-required", "A valid session is required.")
		return privateUIAuthentication{}, false
	}
	session, err := shared.Identity.AuthenticateSession(request.Context(), secret)
	if err != nil {
		writePrivateUIProblem(writer, requestID, http.StatusUnauthorized, "session-invalid", "A valid session is required.")
		return privateUIAuthentication{}, false
	}
	if request.Method != http.MethodGet && request.Method != http.MethodHead && request.Method != http.MethodOptions {
		token := request.Header.Get("X-CSRF-Token")
		if token == "" || !shared.Identity.VerifyCSRF(request.Context(), session.ID, token) {
			writePrivateUIProblem(writer, requestID, http.StatusForbidden, "csrf-invalid", "A valid CSRF token is required.")
			return privateUIAuthentication{}, false
		}
	}
	workspaceID, ok := privateUIWorkspaceID(request)
	if !ok {
		writePrivateUIProblem(writer, requestID, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.")
		return privateUIAuthentication{}, false
	}
	principal, err := shared.Identity.Authorize(request.Context(), session.UserID, workspaceID, permission)
	if err != nil {
		writePrivateUIProblem(writer, requestID, http.StatusForbidden, "forbidden", "You are not allowed to perform this operation.")
		return privateUIAuthentication{}, false
	}
	return privateUIAuthentication{
		Actor: principal, WorkspaceID: workspaceID, RequestID: requestID,
		IdempotencyKey: request.Header.Get("Idempotency-Key"),
	}, true
}

func privateUIBearerMatches(header, credential string) bool {
	prefix := "Bearer "
	if credential == "" || len(header) != len(prefix)+len(credential) || !strings.HasPrefix(header, prefix) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(header[len(prefix):]), []byte(credential)) == 1
}

func privateUISessionSecret(request *http.Request) (string, bool) {
	cookies := request.Cookies()
	if len(cookies) != 1 || cookies[0].Name != "session" || cookies[0].Value == "" {
		return "", false
	}
	return cookies[0].Value, true
}

func privateUIWorkspaceID(request *http.Request) (identity.WorkspaceID, bool) {
	parsed, err := strconv.ParseInt(request.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		return 0, false
	}
	return identity.WorkspaceID(parsed), true
}

func privateUIRequestID(request *http.Request) string {
	value := request.Header.Get("X-Request-ID")
	if len(value) >= 1 && len(value) <= 128 {
		valid := true
		for _, character := range value {
			if character < 0x21 || character > 0x7e {
				valid = false
				break
			}
		}
		if valid {
			return value
		}
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "unavailable"
	}
	return base64.RawURLEncoding.EncodeToString(random[:])
}

func privateUIRequestIDFromContext(request *http.Request) string {
	if auth, ok := request.Context().Value(privateUIAuthKey{}).(privateUIAuthentication); ok && auth.RequestID != "" {
		return auth.RequestID
	}
	return privateUIRequestID(request)
}

func writePrivateUIProblem(writer http.ResponseWriter, requestID string, status int, code, detail string) {
	writer.Header().Set("Content-Type", "application/problem+json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(map[string]any{
		"type": "urn:dynamis-code:problem:" + code, "title": http.StatusText(status),
		"status": status, "detail": detail, "instance": "urn:request:" + requestID,
		"code": code, "requestId": requestID,
	})
}
