package httpapi

import (
	"context"
	"crypto/aes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

var (
	errPublicAPIUnauthorized      = errors.New("public API bearer token is missing or invalid")
	errPublicAPIWorkspaceNotFound = errors.New("public API workspace was not found")
	errPublicAPITokenNotFound     = errors.New("public API capability token is not valid")
	errPublicAPITokenUnavailable  = errors.New("public API capability token service is unavailable")
)

type workspaceCheckMode int

const (
	workspaceCheckNone workspaceCheckMode = iota
	workspaceCheckMatch
	workspaceCheckPresent
)

type workspaceCheckKey struct{}

type publicAPITokenAuth struct {
	kind    string
	subject string
}

type publicAPITokenAuthKey struct{}

// MountUseCaseAPIRoutes exposes registry use cases on the public API surface.
// Every exposed SurfaceAPI binding is mounted with bearer-token authentication,
// workspace path validation, request IDs, idempotency headers, problem-details
// errors, and raw response payloads matching the existing public API contract.
func MountUseCaseAPIRoutes(router *Router, registry *usecases.Registry, kernel *usecases.Kernel, exposure usecases.Exposure) error {
	if router == nil || registry == nil || kernel == nil {
		return fmt.Errorf("mount use-case API routes: router, registry, and kernel are required")
	}
	identityService := router.Core().Identity
	if identityService == nil {
		return fmt.Errorf("mount use-case API routes: identity service is required")
	}
	logger := router.Core().Logger
	if logger == nil {
		logger = slog.Default()
	}
	adapter, err := httpadapter.New(registry, kernel, usecases.SurfaceAPI, exposure,
		func(request *http.Request) (httpadapter.Authentication, error) {
			mode, _ := request.Context().Value(workspaceCheckKey{}).(workspaceCheckMode)
			return authenticatePublicAPIRequest(request, identityService, mode)
		},
		httpadapter.WithResponseTransform(func(response usecases.Response) any {
			return response.Data
		}),
		httpadapter.WithErrorWriter(func(writer http.ResponseWriter, request *http.Request, err error) {
			writePublicAPIProblem(logger, writer, request, err)
		}),
	)
	if err != nil {
		return fmt.Errorf("compose API use-case adapter: %w", err)
	}
	apiMux := http.NewServeMux()
	if err := adapter.Register(apiMux); err != nil {
		return fmt.Errorf("register API use-case routes: %w", err)
	}
	pathPolicies, err := publicAPIPathPolicies(registry, exposure)
	if err != nil {
		return err
	}
	for _, descriptor := range registry.ForSurface(usecases.SurfaceAPI) {
		if !exposure.Allows(registry, descriptor, usecases.SurfaceAPI) {
			continue
		}
		for _, binding := range descriptor.Routes() {
			if binding.Surface == usecases.SurfaceAPI && router.legacyRouteExists(binding.Path, binding.Method) {
				return fmt.Errorf("mount use-case API route %s %s: duplicate legacy HTTP operation", strings.ToUpper(binding.Method), binding.Path)
			}
		}
	}
	for path, policy := range pathPolicies {
		policy := policy
		handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			method := strings.ToUpper(request.Method)
			if !policy.methods[method] && !(method == http.MethodHead && policy.methods[http.MethodGet]) {
				notFoundProblem(writer, request)
				return
			}
			if policy.workspaceMode != workspaceCheckNone {
				request = request.WithContext(context.WithValue(request.Context(), workspaceCheckKey{}, policy.workspaceMode))
			}
			if tokenKind := policy.tokenKinds[strings.ToUpper(request.Method)]; tokenKind != "" {
				writer.Header().Set("Cache-Control", "no-store")
				writer.Header().Set("Referrer-Policy", "no-referrer")
				subject, err := verifyPublicAPICapabilityToken(request, tokenKind, router.Core(), identityService)
				if err != nil {
					writePublicAPIProblem(logger, writer, request, err)
					return
				}
				ctx := context.WithValue(request.Context(), publicAPITokenAuthKey{}, publicAPITokenAuth{kind: tokenKind, subject: subject})
				ctx = usecases.WithVerifiedToken(ctx, usecases.VerifiedToken{Kind: tokenKind, Subject: subject})
				request = request.WithContext(ctx)
			}
			apiMux.ServeHTTP(writer, request)
		})
		if err := router.HandleSharedPath(path, handler); err != nil {
			return fmt.Errorf("mount use-case API route %s: %w", path, err)
		}
	}
	return nil
}

type publicAPIPathPolicy struct {
	workspaceMode workspaceCheckMode
	tokenKinds    map[string]string
	methods       map[string]bool
}

func publicAPIPathPolicies(registry *usecases.Registry, exposure usecases.Exposure) (map[string]publicAPIPathPolicy, error) {
	policies := make(map[string]publicAPIPathPolicy)
	for _, descriptor := range registry.ForSurface(usecases.SurfaceAPI) {
		if !exposure.Allows(registry, descriptor, usecases.SurfaceAPI) {
			continue
		}
		tokenKind := ""
		if descriptor.Scope == usecases.ScopeToken {
			tokenKind = descriptor.TokenKind
			if tokenKind != intake.PublicIntakeTokenKind {
				return nil, fmt.Errorf("mount use-case API route %s: unsupported token kind %q", descriptor.ID, tokenKind)
			}
		}
		for _, binding := range descriptor.Routes() {
			if binding.Surface != usecases.SurfaceAPI {
				continue
			}
			policy := policies[binding.Path]
			mode := workspaceCheckNone
			if descriptor.Scope != usecases.ScopeToken && strings.Contains(binding.Path, "{workspaceId}") {
				if descriptor.Scope == usecases.ScopeWorkspace {
					mode = workspaceCheckMatch
				} else {
					mode = workspaceCheckPresent
				}
			}
			if policy.workspaceMode != workspaceCheckNone && policy.workspaceMode != mode {
				return nil, fmt.Errorf("mount use-case API route %s: conflicting workspace checks", binding.Path)
			}
			policy.workspaceMode = mode
			if policy.methods == nil {
				policy.methods = make(map[string]bool)
			}
			policy.methods[strings.ToUpper(binding.Method)] = true
			if tokenKind != "" {
				if !strings.Contains(binding.Path, "{token}") {
					return nil, fmt.Errorf("mount use-case API route %s: token-scoped route requires a {token} path value", descriptor.ID)
				}
				if policy.tokenKinds == nil {
					policy.tokenKinds = make(map[string]string)
				}
				method := strings.ToUpper(binding.Method)
				if existing, ok := policy.tokenKinds[method]; ok && existing != tokenKind {
					return nil, fmt.Errorf("mount use-case API route %s: conflicting token kinds", binding.Path)
				}
				policy.tokenKinds[method] = tokenKind
			}
			policies[binding.Path] = policy
		}
	}
	return policies, nil
}

func verifyPublicAPICapabilityToken(request *http.Request, tokenKind string, core Core, identityService *identity.Service) (string, error) {
	if tokenKind != intake.PublicIntakeTokenKind {
		return "", errPublicAPITokenNotFound
	}
	token := request.PathValue("token")
	if token == "" {
		return "", errPublicAPITokenNotFound
	}
	if core.DB == nil || identityService == nil {
		return "", errPublicAPITokenUnavailable
	}
	subject, err := intake.VerifyPublicIntakeToken(request.Context(), core.DB, identityService, token)
	switch {
	case err == nil:
		if subject == "" {
			return "", errPublicAPITokenNotFound
		}
		return subject, nil
	case errors.Is(err, intake.ErrNotFound):
		return "", errPublicAPITokenNotFound
	case publicAPIUnavailableError(err):
		return "", errPublicAPITokenUnavailable
	default:
		return "", err
	}
}

func publicAPIUnavailableError(err error) bool {
	var keySizeError aes.KeySizeError
	return errors.Is(err, identity.ErrManagedClientCapacity) ||
		errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) ||
		errors.Is(err, secretbox.ErrNoPrimaryKey) ||
		errors.Is(err, secretbox.ErrUnknownKey) ||
		errors.Is(err, secretbox.ErrInvalidValue) ||
		errors.As(err, &keySizeError)
}

func authenticatePublicAPIRequest(request *http.Request, identityService *identity.Service, mode workspaceCheckMode) (httpadapter.Authentication, error) {
	requestID := publicAPIRequestID(request)
	if tokenAuth, ok := request.Context().Value(publicAPITokenAuthKey{}).(publicAPITokenAuth); ok {
		verified, hasToken := usecases.VerifiedTokenFromContext(request.Context())
		if !hasToken || verified.Kind != tokenAuth.kind || verified.Subject != tokenAuth.subject ||
			strings.TrimSpace(verified.Subject) == "" || tokenAuth.subject == "" {
			return httpadapter.Authentication{}, errPublicAPIUnauthorized
		}
		return httpadapter.Authentication{
			PrincipalKind: usecases.PrincipalCapabilityToken, RequestID: requestID,
			IdempotencyKey: request.Header.Get("Idempotency-Key"),
		}, nil
	}
	parts := strings.Fields(request.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return httpadapter.Authentication{}, errPublicAPIUnauthorized
	}
	principal, err := identityService.AuthenticateAPIToken(
		request.Context(), parts[1], "",
		identity.AuditContext{RequestID: requestID, SourceAddress: sourceHost(request.RemoteAddr)},
	)
	if err != nil {
		return httpadapter.Authentication{}, errPublicAPIUnauthorized
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	switch mode {
	case workspaceCheckMatch:
		if workspaceID == 0 || principal.WorkspaceID != workspaceID {
			return httpadapter.Authentication{}, errPublicAPIWorkspaceNotFound
		}
	case workspaceCheckPresent:
		if workspaceID == 0 {
			return httpadapter.Authentication{}, errPublicAPIWorkspaceNotFound
		}
	}
	return httpadapter.Authentication{
		Actor: principal, WorkspaceID: workspaceID, PrincipalKind: usecases.PrincipalAPIToken,
		RequestID: requestID, IdempotencyKey: request.Header.Get("Idempotency-Key"),
	}, nil
}

func publicAPIRequestID(request *http.Request) string {
	requestID := requestIDFrom(request.Context())
	if requestID == "" {
		requestID = request.Header.Get("X-Request-ID")
	}
	return requestID
}

func writePublicAPIProblem(logger *slog.Logger, writer http.ResponseWriter, request *http.Request, err error) {
	status, code, detail := classifyPublicAPIError(err)
	if status == http.StatusUnauthorized {
		writer.Header().Set("WWW-Authenticate", "Bearer")
	}
	if status == http.StatusInternalServerError && logger != nil {
		logger.Error("request failed", "request_id", requestIDFrom(request.Context()))
	}
	writeProblem(writer, request, status, code, detail)
}

func classifyPublicAPIError(err error) (status int, code, detail string) {
	var problem interface {
		HTTPProblem() (int, string, string)
	}
	if errors.As(err, &problem) {
		return problem.HTTPProblem()
	}
	var login *workspaceemail.LoginError
	switch {
	case errors.Is(err, errPublicAPIUnauthorized):
		return http.StatusUnauthorized, "unauthorized", "Authentication is required or invalid."
	case errors.Is(err, errPublicAPIWorkspaceNotFound):
		return http.StatusNotFound, "not-found", "The workspace was not found."
	case errors.Is(err, errPublicAPITokenNotFound):
		return http.StatusNotFound, "not-found", "The requested resource was not found."
	case errors.Is(err, errPublicAPITokenUnavailable):
		return http.StatusServiceUnavailable, "intake-unavailable", "The form cannot accept submissions right now. Try again or contact the organization."
	case publicAPIUnavailableError(err):
		return http.StatusServiceUnavailable, "intake-unavailable", "The form cannot accept submissions right now. Try again or contact the organization."
	case errors.As(err, new(*http.MaxBytesError)):
		return http.StatusRequestEntityTooLarge, "body-too-large", "The request body exceeds the configured limit."
	case errors.Is(err, usecases.ErrInvalidInput):
		return http.StatusBadRequest, "invalid-request", "The request is invalid."
	case errors.Is(err, usecases.ErrIdempotencyKeyRequired):
		return http.StatusBadRequest, "idempotency-key-required", "An Idempotency-Key header is required."
	case errors.Is(err, usecases.ErrIdempotencyConflict):
		return http.StatusConflict, "idempotency-conflict", "The Idempotency-Key was already used with different input."
	case errors.Is(err, usecases.ErrUnknownUseCase), errors.Is(err, usecases.ErrNotExposed):
		return http.StatusNotFound, "not-found", "The requested operation is not available."
	case errors.Is(err, usecases.ErrForbidden):
		return http.StatusForbidden, "insufficient-scope", "The credential lacks the required scope."
	case errors.Is(err, usecases.ErrPrincipalNotAllowed):
		return http.StatusForbidden, "forbidden", "Access is denied."
	case errors.Is(err, identity.ErrWorkspaceDeletionRoot):
		return http.StatusConflict, "workspace-deletion-root", "An unmanaged root workspace cannot be deleted. Contact an instance administrator for assistance."
	case errors.Is(err, identity.ErrWorkspaceDeletionChanged):
		return http.StatusConflict, "workspace-deletion-changed", "Deletion consequences changed. Review them again."
	case errors.Is(err, identity.ErrWorkspaceRecoveryUnavailable):
		return http.StatusConflict, "workspace-recovery-unavailable", "The workspace cannot currently be restored."
	case errors.Is(err, identity.ErrManagedGrantExpired):
		return http.StatusConflict, "management-grant-expired", "The management request expired. The manager must submit a new request."
	case errors.Is(err, identity.ErrManagedGrantStale):
		return http.StatusConflict, "management-grant-stale", "The management request or authority changed. Review the current state."
	case errors.Is(err, identity.ErrManagementPresetUnavailable):
		control := strings.TrimPrefix(err.Error(), identity.ErrManagementPresetUnavailable.Error()+": ")
		return http.StatusUnprocessableEntity, "management-preset-unavailable", "The " + control + " control is unavailable. Remove it or install the required feature."
	case errors.Is(err, identity.ErrManagedLimitsStale):
		return http.StatusConflict, "managed-limits-stale", "The managed workspace limits changed. Review the current state."
	case errors.Is(err, engagement.ErrConfirmationRequired):
		return http.StatusConflict, "confirmation-required", "Changing a stage kind requires confirmation."
	case errors.Is(err, engagement.ErrStaleStages):
		return http.StatusConflict, "stale-stages", "The stages or engagement count changed; reload and confirm again."
	case errors.Is(err, workspaceemail.ErrManagedReviewStale):
		return http.StatusConflict, "connection-review-stale", "The connection or authority changed. Review the current state."
	case errors.Is(err, workspaceemail.ErrInvalidInput), errors.Is(err, appmail.ErrNotConfigured), errors.As(err, &login):
		return http.StatusUnprocessableEntity, "connection-invalid", "The connection could not be validated or is not configured."
	case errors.Is(err, portability.ErrLimit):
		return http.StatusConflict, "export-limit", "The workspace export limit was reached. Reduce retained data or raise the configured limit."
	case errors.Is(err, identity.ErrRoleConflict):
		return http.StatusConflict, "role-conflict", "The role change is stale. Refresh and preview again."
	case errors.Is(err, identity.ErrLastOwner):
		return http.StatusConflict, "last-owner", "The final owner cannot be changed."
	case errors.Is(err, identity.ErrActiveInvitation):
		return http.StatusConflict, "active-invitation", "An active invitation already exists."
	case errors.Is(err, identity.ErrInvalidInvitation):
		return http.StatusConflict, "invalid-invitation", "The invitation is invalid or expired."
	case errors.Is(err, identity.ErrInvalidSession):
		return http.StatusUnauthorized, "unauthorized", "Authentication is required or invalid."
	case errors.Is(err, identity.ErrInvalidRole):
		return http.StatusBadRequest, "invalid-request", "The role request is invalid."
	case errors.Is(err, identity.ErrNotFound):
		return http.StatusNotFound, "not-found", "The requested resource was not found."
	case errors.Is(err, identity.ErrForbidden):
		return http.StatusForbidden, "forbidden", "Access is denied."
	case errors.Is(err, identity.ErrInvalidProfile), errors.Is(err, identity.ErrInvalidWorkspaceID),
		errors.Is(err, identity.ErrInvalidWorkspaceName), errors.Is(err, identity.ErrInvalidShortID):
		return http.StatusBadRequest, "invalid-request", "The request is invalid."
	case errors.Is(err, io.ErrUnexpectedEOF):
		return http.StatusBadRequest, "invalid-request", "The request body is invalid."
	default:
		return http.StatusInternalServerError, "internal-error", "The request could not be completed."
	}
}
