package root

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/assistant"
	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/managementinput"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

type privateUIAuthKey struct{}

type privateUIDescriptorKey struct{}

type privateUIAuthentication struct {
	Actor          identity.Principal
	WorkspaceID    identity.WorkspaceID
	PrincipalKind  usecases.PrincipalKind
	RequestID      string
	IdempotencyKey string
	VerifiedToken  *usecases.VerifiedToken
	Session        identity.Session
}

// legacyPrivateUIRoutes are still served by the legacy private UI handlers.
// Registry routes with the same paths would shadow their additive response
// shapes. Keep the legacy handler authoritative for the transaction list
// until the registry response shape matches the private UI contract.
var legacyPrivateUIRoutes = map[string]bool{
	"/_internal/ui/v1/workspaces/{workspaceId}/transactions": true,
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
	catalog, err := i18n.New()
	if err != nil {
		return fmt.Errorf("compose private UI preset catalog: %w", err)
	}
	authenticate := func(request *http.Request) (httpadapter.Authentication, error) {
		auth, ok := request.Context().Value(privateUIAuthKey{}).(privateUIAuthentication)
		if !ok {
			return httpadapter.Authentication{}, fmt.Errorf("%w: private UI authentication is missing", identity.ErrForbidden)
		}
		kind := auth.PrincipalKind
		if kind == "" {
			kind = usecases.PrincipalUser
		}
		return httpadapter.Authentication{
			Actor: auth.Actor, WorkspaceID: auth.WorkspaceID,
			PrincipalKind: kind, RequestID: auth.RequestID,
			IdempotencyKey: auth.IdempotencyKey,
		}, nil
	}
	adapter, err := httpadapter.New(registry, kernel, usecases.SurfacePrivateUI, exposure, authenticate,
		httpadapter.WithResponseTransform(func(response usecases.Response) any {
			return response.Data
		}),
		httpadapter.WithErrorWriter(func(writer http.ResponseWriter, request *http.Request, err error) {
			writePrivateUIError(shared, writer, request, err)
		}),
	)
	if err != nil {
		return fmt.Errorf("compose private UI use-case adapter: %w", err)
	}
	privateMux := http.NewServeMux()
	if err := adapter.Register(privateMux); err != nil {
		return fmt.Errorf("register private UI use-case routes: %w", err)
	}
	for _, descriptor := range registry.ForSurface(usecases.SurfacePrivateUI) {
		for _, binding := range descriptor.Routes() {
			if binding.Surface != usecases.SurfacePrivateUI {
				continue
			}
			descriptor := descriptor
			binding := binding
			pattern := binding.Method + " " + binding.Path
			if !exposure.Allows(registry, descriptor, usecases.SurfacePrivateUI) {
				mux.Handle(pattern, http.NotFoundHandler())
				continue
			}
			if legacyPrivateUIRoutes[binding.Path] {
				continue
			}
			handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				requestID := privateUIRequestID(request)
				writer.Header().Set("X-Request-ID", requestID)
				writer.Header().Set("Cache-Control", "private, no-store")
				auth, ok := authorizePrivateUIUseCase(shared, cfg, writer, request, requestID, descriptor)
				if !ok {
					return
				}
				requestContext := context.WithValue(request.Context(), privateUIAuthKey{}, auth)
				requestContext = context.WithValue(requestContext, privateUIDescriptorKey{}, descriptor)
				requestContext = managementinput.WithPresetInvitationDelivery(requestContext, cfg.PublicURL, catalog, shared.Mailer)
				if auth.VerifiedToken != nil {
					requestContext = usecases.WithVerifiedToken(requestContext, *auth.VerifiedToken)
				}
				if auth.Session.ID != "" {
					requestContext = assistant.WithSession(requestContext, auth.Session)
				}
				privateMux.ServeHTTP(writer, request.WithContext(requestContext))
			})
			mux.Handle(pattern, handler)
		}
	}
	return nil
}

func authorizePrivateUIUseCase(shared *base.Services, cfg config.RootConfig, writer http.ResponseWriter, request *http.Request, requestID string, descriptor *usecases.Descriptor) (privateUIAuthentication, bool) {
	if descriptor == nil {
		writePrivateUIProblem(writer, requestID, http.StatusNotFound, "not_found", "The requested operation is not available.")
		return privateUIAuthentication{}, false
	}
	if cfg.PrivateUIServiceCredential == "" || !privateUIBearerMatches(request.Header.Get("Authorization"), cfg.PrivateUIServiceCredential) {
		writePrivateUIProblem(writer, requestID, http.StatusUnauthorized, "service-authentication-required", "The service credential is invalid.")
		return privateUIAuthentication{}, false
	}
	if privateUIMutatingRequest(request) {
		origin := strings.TrimRight(cfg.PublicURL, "/")
		if origin == "" || request.Header.Get("Origin") != origin {
			writePrivateUIProblem(writer, requestID, http.StatusForbidden, "origin-forbidden", "The request origin is not allowed.")
			return privateUIAuthentication{}, false
		}
	}
	switch descriptor.Scope {
	case usecases.ScopeToken:
		return authorizePrivateUIToken(shared, writer, request, requestID, descriptor)
	case usecases.ScopeSelf:
		return authorizePrivateUISelf(shared, writer, request, requestID, descriptor)
	case usecases.ScopePlatform:
		return authorizePrivateUIPlatform(writer, request, requestID)
	default:
		return authorizePrivateUIWorkspace(shared, writer, request, requestID, descriptor)
	}
}

func authorizePrivateUIWorkspace(shared *base.Services, writer http.ResponseWriter, request *http.Request, requestID string, descriptor *usecases.Descriptor) (privateUIAuthentication, bool) {
	session, ok := authorizePrivateUISession(shared, writer, request, requestID)
	if !ok {
		return privateUIAuthentication{}, false
	}
	workspaceID, valid := privateUIWorkspaceID(request)
	if !valid {
		writePrivateUIProblem(writer, requestID, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.")
		return privateUIAuthentication{}, false
	}
	principal, ok := authorizePrivateUIPermissions(shared, writer, request, session, workspaceID, requestID, descriptor)
	if !ok {
		return privateUIAuthentication{}, false
	}
	return privateUIAuthentication{
		Actor: principal, WorkspaceID: workspaceID, PrincipalKind: usecases.PrincipalUser,
		RequestID: requestID, IdempotencyKey: request.Header.Get("Idempotency-Key"),
		Session: session,
	}, true
}

func authorizePrivateUISelf(shared *base.Services, writer http.ResponseWriter, request *http.Request, requestID string, descriptor *usecases.Descriptor) (privateUIAuthentication, bool) {
	session, ok := authorizePrivateUISession(shared, writer, request, requestID)
	if !ok {
		return privateUIAuthentication{}, false
	}
	workspaceID, workspacePresent, valid := privateUIOptionalWorkspaceID(request)
	if !valid {
		writePrivateUIProblem(writer, requestID, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.")
		return privateUIAuthentication{}, false
	}
	if len(descriptor.Permissions) == 0 {
		return privateUIAuthentication{
			Actor:       identity.Principal{UserID: session.UserID, AuthMethod: session.AuthMethod, AuthLevel: session.AuthLevel},
			WorkspaceID: workspaceID, PrincipalKind: usecases.PrincipalUser,
			RequestID: requestID, IdempotencyKey: request.Header.Get("Idempotency-Key"),
			Session: session,
		}, true
	}
	if workspacePresent {
		principal, ok := authorizePrivateUIPermissions(shared, writer, request, session, workspaceID, requestID, descriptor)
		if !ok {
			return privateUIAuthentication{}, false
		}
		return privateUIAuthentication{
			Actor: principal, WorkspaceID: workspaceID, PrincipalKind: usecases.PrincipalUser,
			RequestID: requestID, IdempotencyKey: request.Header.Get("Idempotency-Key"),
			Session: session,
		}, true
	}
	workspaces, err := shared.Identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		writePrivateUIProblem(writer, requestID, http.StatusForbidden, "forbidden", "You are not allowed to perform this operation.")
		return privateUIAuthentication{}, false
	}
	for _, summary := range workspaces {
		principal, err := shared.Identity.Authorize(request.Context(), session.UserID, summary.ID, descriptor.Permissions[0])
		if err != nil {
			continue
		}
		allowed := true
		for _, permission := range descriptor.Permissions[1:] {
			current, err := shared.Identity.Authorize(request.Context(), session.UserID, summary.ID, permission)
			if err != nil {
				allowed = false
				break
			}
			principal = current
		}
		if !allowed {
			continue
		}
		return privateUIAuthentication{
			Actor: principal, PrincipalKind: usecases.PrincipalUser,
			RequestID: requestID, IdempotencyKey: request.Header.Get("Idempotency-Key"),
			Session: session,
		}, true
	}
	writePrivateUIProblem(writer, requestID, http.StatusForbidden, "forbidden", "You are not allowed to perform this operation.")
	return privateUIAuthentication{}, false
}

func authorizePrivateUIPlatform(writer http.ResponseWriter, request *http.Request, requestID string) (privateUIAuthentication, bool) {
	workspaceID, _, valid := privateUIOptionalWorkspaceID(request)
	if !valid {
		writePrivateUIProblem(writer, requestID, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.")
		return privateUIAuthentication{}, false
	}
	return privateUIAuthentication{
		WorkspaceID: workspaceID, PrincipalKind: usecases.PrincipalPrivateUIService,
		RequestID: requestID, IdempotencyKey: request.Header.Get("Idempotency-Key"),
	}, true
}

func authorizePrivateUIToken(shared *base.Services, writer http.ResponseWriter, request *http.Request, requestID string, descriptor *usecases.Descriptor) (privateUIAuthentication, bool) {
	const maxTokenBodyBytes = 1 << 20
	body, err := io.ReadAll(io.LimitReader(request.Body, maxTokenBodyBytes+1))
	if err != nil || len(body) > maxTokenBodyBytes {
		writePrivateUIProblem(writer, requestID, http.StatusBadRequest, "invalid-request", "The request body is invalid.")
		return privateUIAuthentication{}, false
	}
	request.Body = io.NopCloser(bytes.NewReader(body))
	var fields struct {
		Token          string `json:"token"`
		HandoffToken   string `json:"handoffToken"`
		HandoffBinding string `json:"handoffBinding"`
	}
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &fields); err != nil {
			writePrivateUIProblem(writer, requestID, http.StatusBadRequest, "invalid-request", "The request body is invalid.")
			return privateUIAuthentication{}, false
		}
	}
	var subject string
	switch descriptor.TokenKind {
	case "invitation_proof":
		invitation, err := shared.Identity.InvitationForEmailVerification(request.Context(), fields.Token)
		if err != nil {
			if errors.Is(err, identity.ErrInvalidInvitation) && descriptor.ID == "invitation_proof_check_v1" {
				// Peek: the handler re-checks the token and reports valid:false,
				// so an unavailable proof is a 200 result, not a 422.
				subject = "unverified"
				break
			}
			if errors.Is(err, identity.ErrInvalidInvitation) {
				writePrivateUIProblem(writer, requestID, http.StatusUnprocessableEntity, "invitation-token-invalid", "This invitation link is unavailable.")
				return privateUIAuthentication{}, false
			}
			writePrivateUIProblem(writer, requestID, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
			return privateUIAuthentication{}, false
		}
		subject = invitation.ID.String()
	case "invitation_link":
		invitation, err := shared.Identity.InvitationForSecret(request.Context(), fields.Token)
		if err != nil {
			if errors.Is(err, identity.ErrInvalidInvitation) && descriptor.ID == "invitation_landing_check_v1" {
				// Peek: the handler re-checks the token and reports valid:false,
				// so an unavailable invitation is a 200 result, not a 422. The
				// verify child route also passes its proof token through here.
				subject = "unverified"
				break
			}
			if errors.Is(err, identity.ErrInvalidInvitation) {
				writePrivateUIProblem(writer, requestID, http.StatusUnprocessableEntity, "invitation-token-invalid", "This invitation link is unavailable.")
				return privateUIAuthentication{}, false
			}
			writePrivateUIProblem(writer, requestID, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
			return privateUIAuthentication{}, false
		}
		subject = invitation.ID.String()
	case "invitation_handoff":
		invitation, err := shared.Identity.InvitationForReturn(request.Context(), fields.HandoffToken, fields.HandoffBinding)
		if err != nil {
			if errors.Is(err, identity.ErrInvalidInvitation) {
				writePrivateUIProblem(writer, requestID, http.StatusNotFound, "invitation-unavailable", "This invitation link is unavailable.")
				return privateUIAuthentication{}, false
			}
			writePrivateUIProblem(writer, requestID, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
			return privateUIAuthentication{}, false
		}
		subject = invitation.ID.String()
	default:
		writePrivateUIProblem(writer, requestID, http.StatusForbidden, "forbidden", "You are not allowed to perform this operation.")
		return privateUIAuthentication{}, false
	}
	token := usecases.VerifiedToken{Kind: descriptor.TokenKind, Subject: subject}
	return privateUIAuthentication{
		PrincipalKind: usecases.PrincipalCapabilityToken,
		RequestID:     requestID, IdempotencyKey: request.Header.Get("Idempotency-Key"),
		VerifiedToken: &token,
	}, true
}

func authorizePrivateUISession(shared *base.Services, writer http.ResponseWriter, request *http.Request, requestID string) (identity.Session, bool) {
	secret, ok := privateUISessionSecret(request)
	if !ok {
		writePrivateUIProblem(writer, requestID, http.StatusUnauthorized, "session-required", "A valid session is required.")
		return identity.Session{}, false
	}
	session, err := shared.Identity.AuthenticateSession(request.Context(), secret)
	if err != nil {
		writePrivateUIProblem(writer, requestID, http.StatusUnauthorized, "session-invalid", "A valid session is required.")
		return identity.Session{}, false
	}
	if privateUIMutatingRequest(request) {
		token := request.Header.Get("X-CSRF-Token")
		if token == "" || !shared.Identity.VerifyCSRF(request.Context(), session.ID, token) {
			writePrivateUIProblem(writer, requestID, http.StatusForbidden, "csrf-invalid", "A valid CSRF token is required.")
			return identity.Session{}, false
		}
	}
	return session, true
}

func authorizePrivateUIPermissions(shared *base.Services, writer http.ResponseWriter, request *http.Request, session identity.Session, workspaceID identity.WorkspaceID, requestID string, descriptor *usecases.Descriptor) (identity.Principal, bool) {
	permissions := descriptor.Permissions
	if len(permissions) == 0 {
		writePrivateUIPermissionProblem(shared, writer, request, requestID, descriptor, session, workspaceID)
		return identity.Principal{}, false
	}
	secret, _ := privateUISessionSecret(request)
	principal, err := shared.Identity.AuthenticateSessionForWorkspace(request.Context(), secret, workspaceID, "")
	if err != nil {
		if errors.Is(err, identity.ErrMFARequired) {
			writePrivateUIProblem(writer, requestID, http.StatusForbidden, "mfa-required", "Multi-factor authentication is required.")
			return identity.Principal{}, false
		}
		writePrivateUIPermissionProblem(shared, writer, request, requestID, descriptor, session, workspaceID)
		return identity.Principal{}, false
	}
	for _, permission := range permissions {
		if descriptor.Scope == usecases.ScopeWorkspace && descriptor.RecordScopedPermissions() {
			_, err = shared.Identity.PlanResourceAccess(request.Context(), principal, workspaceID, permission)
		} else {
			_, err = shared.Identity.Authorize(request.Context(), session.UserID, workspaceID, permission)
		}
		if err != nil && descriptor.Scope == usecases.ScopeWorkspace && descriptor.AllowsOwnerRecovery(permission) {
			plan, recoveryErr := shared.Identity.PlanOwnerRecoveryAccess(request.Context(), principal, workspaceID, permission)
			if recoveryErr == nil && plan.Allows(identity.ResourceAttributes{}) {
				err = nil
			}
		}
		if err != nil {
			writePrivateUIPermissionProblem(shared, writer, request, requestID, descriptor, session, workspaceID)
			return identity.Principal{}, false
		}
	}
	return principal, true
}

func privateUIMutatingRequest(request *http.Request) bool {
	return request.Method != http.MethodGet && request.Method != http.MethodHead && request.Method != http.MethodOptions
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

func privateUIOptionalWorkspaceID(request *http.Request) (identity.WorkspaceID, bool, bool) {
	raw := request.PathValue("workspaceId")
	if raw == "" {
		return 0, false, true
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || parsed <= 0 {
		return 0, true, false
	}
	return identity.WorkspaceID(parsed), true, true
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
	writePrivateUIProblemFields(writer, requestID, status, code, detail, nil)
}

func writePrivateUIProblemFields(writer http.ResponseWriter, requestID string, status int, code, detail string, fields map[string]string) {
	writer.Header().Set("Content-Type", "application/problem+json")
	writer.WriteHeader(status)
	body := map[string]any{
		"type": "urn:dynamis-code:problem:" + code, "title": http.StatusText(status),
		"status": status, "detail": detail, "instance": "urn:request:" + requestID,
		"code": code, "requestId": requestID,
	}
	if len(fields) > 0 {
		body["fields"] = fields
	}
	_ = json.NewEncoder(writer).Encode(body)
}

type privateUIHTTPProblem interface {
	HTTPProblem() (int, string, string)
}

type privateUIHTTPProblemFields interface {
	HTTPProblemFields() map[string]string
}

func writePrivateUIError(shared *base.Services, writer http.ResponseWriter, request *http.Request, err error) {
	requestID := privateUIRequestIDFromContext(request)
	var httpProblem privateUIHTTPProblem
	if errors.As(err, &httpProblem) {
		status, code, detail := httpProblem.HTTPProblem()
		var fields map[string]string
		var fieldsProblem privateUIHTTPProblemFields
		if errors.As(err, &fieldsProblem) {
			fields = fieldsProblem.HTTPProblemFields()
		}
		writePrivateUIProblemFields(writer, requestID, status, code, detail, fields)
		return
	}
	descriptor, _ := request.Context().Value(privateUIDescriptorKey{}).(*usecases.Descriptor)
	if descriptor != nil {
		if status, code, detail, fields, ok := privateUIProblemForError(shared, request, descriptor, err); ok {
			writePrivateUIProblemFields(writer, requestID, status, code, detail, fields)
			return
		}
	}
	status, code, detail := httpadapter.ClassifyError(err)
	writePrivateUIProblem(writer, requestID, status, code, detail)
}

func privateUIRequestAuth(request *http.Request) (privateUIAuthentication, bool) {
	auth, ok := request.Context().Value(privateUIAuthKey{}).(privateUIAuthentication)
	return auth, ok
}

func privateUIHasWorkspace(shared *base.Services, ctx context.Context, userID identity.UserID, workspaceID identity.WorkspaceID) bool {
	if shared == nil || shared.Identity == nil || userID == 0 || workspaceID == 0 {
		return false
	}
	workspaces, err := shared.Identity.ListWorkspaces(ctx, userID)
	if err != nil {
		return false
	}
	for _, workspace := range workspaces {
		if workspace.ID == workspaceID {
			return true
		}
	}
	return false
}

func writePrivateUIPermissionProblem(shared *base.Services, writer http.ResponseWriter, request *http.Request, requestID string, descriptor *usecases.Descriptor, session identity.Session, workspaceID identity.WorkspaceID) {
	member := privateUIHasWorkspace(shared, request.Context(), session.UserID, workspaceID)
	status, code, detail := http.StatusForbidden, "forbidden", "You are not allowed to perform this operation."
	switch descriptor.ID {
	case "clients_list_v1":
		detail = "The requested clients are not available."
		if member {
			code = "clients-denied"
		} else {
			status, code = http.StatusNotFound, "clients-not-found"
		}
	case "clients_get_v1", "clients_update_v1", "clients_value_set_v1", "clients_value_clear_v1", "clients_archive_v1", "clients_unarchive_v1":
		detail = "The requested client is not available."
		if member {
			code = "client-detail-denied"
		} else {
			status, code = http.StatusNotFound, "client-not-found"
		}
	case "managed_workspaces_overview_get_v1", "management_presets_list_v1":
		code, detail = "workspace-forbidden", "The requested workspace is not available."
	case "preset_invitation_context_get_v1", "preset_invitation_review_v1":
		code, detail = "workspace-forbidden", "The requested workspace is not available."
	case "preset_invitation_send_v1":
		if member {
			code, detail = "forbidden", "Managing owner or administrator access is required."
		} else {
			code, detail = "workspace-forbidden", "The requested workspace is not available."
		}
	case "managed_features_get_v1", "managed_feature_set_v1":
		code, detail = "managed-features-denied", "The feature restrictions are not available with your current permissions."
	case "managed_grants_get_v1", "managed_grants_preview_v1", "managed_grants_apply_v1", "managed_grants_update_v1":
		code, detail = "grants-denied", "The requested grants are not available with your current permissions."
	case "managed_limits_get_v1", "managed_limits_update_v1", "managed_limits_preview_v1", "managed_limits_apply_v1":
		code, detail = "limits-denied", "The requested workspace is not available."
	case "managed_connections_get_v1", "managed_connection_apply_v1", "managed_connection_remove_v1":
		code, detail = "managed-connections-denied", "Only managers of this workspace can view managed connections."
	case "management_preset_preview_v1", "management_preset_apply_v1":
		code, detail = "preset-apply-denied", "This workspace is not available with your current permissions."
	case "workspace_deletion_preview_v1", "workspace_deletion_schedule_v1", "workspace_deletion_cancel_v1", "workspace_delete_v1":
		code, detail = "workspace-forbidden", "The requested workspace is not available."
	case "workspace_export_get_v1", "workspace_export_download_v1":
		detail = "The requested workspace export is not available."
		if member {
			code = "workspace-export-denied"
		} else {
			status, code = http.StatusNotFound, "export-not-found"
		}
	}
	writePrivateUIProblem(writer, requestID, status, code, detail)
}

func privateUIManagedTargetKnown(shared *base.Services, ctx context.Context, actor identity.Principal, targetID identity.WorkspaceID) (bool, bool) {
	if shared == nil || shared.Identity == nil || actor.UserID == 0 || targetID == 0 {
		return false, false
	}
	checked := false
	for _, list := range []func(context.Context, identity.Principal) ([]identity.WorkspaceSummary, error){
		shared.Identity.ListManagedWorkspaces,
		shared.Identity.ListManagedWorkspaceDescendants,
	} {
		items, err := list(ctx, actor)
		if err != nil {
			continue
		}
		checked = true
		for _, item := range items {
			if item.ID == targetID {
				return true, true
			}
		}
	}
	return false, checked
}

func privateUIPathTargetID(request *http.Request) identity.WorkspaceID {
	parsed, err := strconv.ParseInt(request.PathValue("targetId"), 10, 64)
	if err != nil || parsed <= 0 {
		return 0
	}
	return identity.WorkspaceID(parsed)
}

func privateUIInputMentionsTarget(err error) bool {
	return strings.Contains(err.Error(), "targetId is invalid")
}

func privateUIManagedFeatureStale(err error) bool {
	if errors.Is(err, identity.ErrManagedFeatureStale) {
		return true
	}
	var state interface{ SQLState() string }
	if errors.As(err, &state) && (state.SQLState() == "40001" || state.SQLState() == "40P01") {
		return true
	}
	var sqliteError interface{ Code() int }
	if errors.As(err, &sqliteError) && (sqliteError.Code()&255 == 5 || sqliteError.Code()&255 == 6) {
		return true
	}
	return false
}

func privateUIPresetUnavailableDetail(err error) string {
	detail := strings.TrimSpace(strings.TrimPrefix(err.Error(), identity.ErrManagementPresetUnavailable.Error()))
	detail = strings.TrimPrefix(detail, ":")
	detail = strings.TrimSpace(detail)
	if detail == "" {
		return "A control in this request is unavailable. Remove it from this snapshot or install the required feature, then review again."
	}
	return "The " + detail + " control is unavailable. Remove it from this snapshot or install the required feature, then review again."
}

func privateUIProblemForError(shared *base.Services, request *http.Request, descriptor *usecases.Descriptor, err error) (int, string, string, map[string]string, bool) {
	auth, _ := privateUIRequestAuth(request)
	userID := auth.Session.UserID
	if userID == 0 {
		userID = auth.Actor.UserID
	}
	member := privateUIHasWorkspace(shared, request.Context(), userID, auth.WorkspaceID)
	switch descriptor.ID {
	case "clients_list_v1":
		if errors.Is(err, usecases.ErrInvalidInput) {
			return http.StatusBadRequest, "invalid-clients-query", "The client list selection is invalid.", nil, true
		}
		if errors.Is(err, identity.ErrForbidden) {
			if member {
				return http.StatusForbidden, "clients-denied", "The requested clients are not available.", nil, true
			}
			return http.StatusNotFound, "clients-not-found", "The requested clients are not available.", nil, true
		}
		return http.StatusInternalServerError, "clients-failed", "Unable to load the clients.", nil, true
	case "clients_get_v1":
		if errors.Is(err, usecases.ErrInvalidInput) {
			return http.StatusBadRequest, "invalid-client-detail-query", "The client detail selection is invalid.", nil, true
		}
		if errors.Is(err, identity.ErrForbidden) {
			if member {
				return http.StatusForbidden, "client-detail-denied", "The requested client is not available.", nil, true
			}
			return http.StatusNotFound, "client-not-found", "The requested client is not available.", nil, true
		}
		return http.StatusInternalServerError, "client-detail-failed", "Unable to load the client.", nil, true
	case "clients_update_v1", "clients_value_set_v1", "clients_value_clear_v1", "clients_archive_v1", "clients_unarchive_v1":
		if errors.Is(err, usecases.ErrInvalidInput) {
			if descriptor.ID == "clients_update_v1" && strings.HasSuffix(request.URL.Path, "/detail/field") {
				return http.StatusBadRequest, "invalid-client-detail-query", "The client field is invalid.", nil, true
			}
			return http.StatusBadRequest, "invalid-request", "The request body is invalid.", nil, true
		}
		if errors.Is(err, identity.ErrForbidden) {
			if member {
				return http.StatusForbidden, "client-detail-denied", "The requested client is not available.", nil, true
			}
			return http.StatusNotFound, "client-not-found", "The requested client is not available.", nil, true
		}
		if errors.Is(err, identity.ErrNotFound) {
			return http.StatusNotFound, "client-not-found", "The requested client is not available.", nil, true
		}
		if errors.Is(err, identity.ErrManagedClientCapacity) {
			return http.StatusUnprocessableEntity, "client-capacity", "The managed workspace client limit is reached.", nil, true
		}
		if errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
			return http.StatusUnprocessableEntity, "client-capacity-uncertain", "The managed workspace client limit cannot be checked right now.", nil, true
		}
		return http.StatusInternalServerError, "client-detail-failed", "Unable to save the client.", nil, true
	case "managed_workspaces_overview_get_v1":
		if errors.Is(err, identity.ErrInvalidProfile) || errors.Is(err, usecases.ErrInvalidInput) {
			return http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", nil, true
		}
		if errors.Is(err, identity.ErrForbidden) {
			return http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", nil, true
		}
		return http.StatusInternalServerError, "managed-workspaces-failed", "Unable to load managed workspaces.", nil, true
	case "management_presets_list_v1":
		return http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", nil, true
	case "preset_invitation_context_get_v1":
		if errors.Is(err, identity.ErrForbidden) {
			if strings.Contains(err.Error(), "managing owner") {
				return http.StatusForbidden, "forbidden", "Managing owner or administrator access is required.", nil, true
			}
			return http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", nil, true
		}
		return http.StatusInternalServerError, "preset-invitation-failed", "Unable to prepare the preset invitation.", nil, true
	case "preset_invitation_review_v1", "preset_invitation_send_v1":
		if errors.Is(err, usecases.ErrInvalidInput) {
			return http.StatusUnprocessableEntity, "preset-invitation-invalid", "Check the highlighted fields, then try again.", map[string]string{"controls": "Check the preset controls, then try again."}, true
		}
		if errors.Is(err, identity.ErrForbidden) {
			return http.StatusForbidden, "forbidden", "Managing owner or administrator access is required.", nil, true
		}
		if errors.Is(err, identity.ErrManagedGrantStale) {
			return http.StatusConflict, "review-stale", "This review is no longer valid. Review the invitation again.", nil, true
		}
		if errors.Is(err, identity.ErrManagementPresetUnavailable) {
			return http.StatusConflict, "preset-unavailable", "A preset control is unavailable: " + strings.TrimPrefix(err.Error(), identity.ErrManagementPresetUnavailable.Error()+": "), nil, true
		}
		if errors.Is(err, identity.ErrWorkspaceCreationDisabled) {
			return http.StatusConflict, "workspace-creation-disabled", "Workspace creation is disabled in single-workspace mode.", nil, true
		}
		return http.StatusInternalServerError, "preset-invitation-failed", "Unable to prepare the preset invitation.", nil, true
	case "managed_features_get_v1":
		if errors.Is(err, usecases.ErrInvalidInput) {
			if privateUIInputMentionsTarget(err) {
				return http.StatusBadRequest, "invalid-target", "The target workspace is invalid.", nil, true
			}
			return http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", nil, true
		}
		if errors.Is(err, identity.ErrForbidden) {
			return http.StatusForbidden, "managed-features-denied", "The feature restrictions are not available with your current permissions.", nil, true
		}
		return http.StatusInternalServerError, "managed-features-failed", "Unable to load feature restrictions.", nil, true
	case "managed_feature_set_v1":
		if errors.Is(err, usecases.ErrInvalidInput) {
			if privateUIInputMentionsTarget(err) {
				return http.StatusBadRequest, "invalid-target", "The target workspace is invalid.", nil, true
			}
			return http.StatusBadRequest, "invalid-request", "The restriction change is invalid.", nil, true
		}
		if privateUIManagedFeatureStale(err) {
			return http.StatusConflict, "managed-feature-stale", "The reviewed settings or your authority changed. Review this update again before submitting.", nil, true
		}
		if errors.Is(err, identity.ErrForbidden) {
			return http.StatusConflict, "managed-feature-unavailable", "The restriction could not be changed. Check your current management rights and try again.", nil, true
		}
		return http.StatusInternalServerError, "managed-features-failed", "The restriction could not be changed. Check your current management rights and try again.", nil, true
	case "managed_grants_get_v1", "managed_grants_preview_v1", "managed_grants_apply_v1":
		if errors.Is(err, usecases.ErrInvalidInput) {
			if privateUIInputMentionsTarget(err) {
				return http.StatusBadRequest, "invalid-target", "The target workspace is invalid.", nil, true
			}
			if descriptor.ID == "managed_grants_apply_v1" && strings.Contains(err.Error(), "reviewToken") {
				return http.StatusBadRequest, "invalid-grants", "Review the grants before applying them.", nil, true
			}
			return http.StatusBadRequest, "invalid-grants", "The grants are invalid.", nil, true
		}
		if errors.Is(err, identity.ErrManagedGrantStale) {
			return http.StatusConflict, "grants-stale", "This request or your authority changed. Review the current grants and submit a new request.", nil, true
		}
		if errors.Is(err, identity.ErrForbidden) {
			return http.StatusForbidden, "grants-denied", "The change could not be made. Check your authority and try again.", nil, true
		}
		return http.StatusInternalServerError, "grants-failed", "The change could not be made. Check your authority and try again.", nil, true
	case "managed_limits_get_v1":
		if errors.Is(err, usecases.ErrInvalidInput) {
			if privateUIInputMentionsTarget(err) {
				return http.StatusBadRequest, "invalid-target", "The target workspace is invalid.", nil, true
			}
			return http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", nil, true
		}
		if errors.Is(err, identity.ErrForbidden) {
			return http.StatusForbidden, "limits-denied", "This workspace's limits are not available with your current permissions.", nil, true
		}
		return http.StatusInternalServerError, "limits-failed", "Workspace settings could not be loaded.", nil, true
	case "managed_limits_update_v1", "managed_limits_preview_v1", "managed_limits_apply_v1":
		var fieldProblem privateUIHTTPProblemFields
		if errors.As(err, &fieldProblem) && len(fieldProblem.HTTPProblemFields()) > 0 {
			return http.StatusUnprocessableEntity, "limits-invalid", "Check the highlighted fields, then try again.", fieldProblem.HTTPProblemFields(), true
		}
		if errors.Is(err, usecases.ErrInvalidInput) {
			if privateUIInputMentionsTarget(err) {
				return http.StatusBadRequest, "invalid-target", "The target workspace is invalid.", nil, true
			}
			return http.StatusUnprocessableEntity, "limits-invalid", "Check the highlighted fields, then try again.", map[string]string{"limits": "Check the limit values, then try again."}, true
		}
		if errors.Is(err, identity.ErrManagedLimitsStale) {
			return http.StatusConflict, "limits-stale", "The reviewed settings or your authority changed. Review this update again before submitting.", nil, true
		}
		if errors.Is(err, identity.ErrForbidden) {
			return http.StatusForbidden, "limits-denied", "Limits could not be saved. Your management authority may have changed; contact the manager and try again.", nil, true
		}
		return http.StatusInternalServerError, "limits-failed", "Limits could not be saved. Try again.", nil, true
	case "managed_connections_get_v1", "managed_connection_apply_v1", "managed_connection_remove_v1":
		if errors.Is(err, usecases.ErrInvalidInput) {
			if privateUIInputMentionsTarget(err) {
				return http.StatusBadRequest, "invalid-target", "The target workspace is invalid.", nil, true
			}
			return http.StatusBadRequest, "invalid-review", "Review the connection snapshot before confirming.", nil, true
		}
		if errors.Is(err, workspaceemail.ErrManagedReviewStale) {
			return http.StatusConflict, "connection-stale", "The connection or authority changed. Review the current configuration again before confirming.", nil, true
		}
		if errors.Is(err, identity.ErrForbidden) {
			known, checked := privateUIManagedTargetKnown(shared, request.Context(), auth.Actor, privateUIPathTargetID(request))
			if checked && !known {
				return http.StatusForbidden, "target-invalid", "The target workspace is not managed here. It may have been removed or transferred.", nil, true
			}
			return http.StatusForbidden, "managed-connections-denied", "You need the connections management grant for this target. Ask an owner to review your management grants.", nil, true
		}
		if errors.Is(err, appmail.ErrNotConfigured) {
			return http.StatusConflict, "connection-unavailable", "No valid source or fallback connection is available. Configure one and try again.", nil, true
		}
		var loginErr *workspaceemail.LoginError
		if errors.Is(err, workspaceemail.ErrUnreadable) || errors.As(err, &loginErr) {
			return http.StatusConflict, "connection-failed", "The connection could not be updated. Check the source configuration and try again. Nothing was changed.", nil, true
		}
		return http.StatusInternalServerError, "managed-connections-failed", "The connection could not be loaded or updated. Try again.", nil, true
	case "management_preset_preview_v1", "management_preset_apply_v1":
		if errors.Is(err, usecases.ErrInvalidInput) {
			if privateUIInputMentionsTarget(err) {
				return http.StatusBadRequest, "invalid-target", "The target workspace is invalid.", nil, true
			}
			if descriptor.ID == "management_preset_apply_v1" && strings.Contains(err.Error(), "reviewToken") {
				return http.StatusBadRequest, "invalid-controls", "Review the preset snapshot before applying it.", nil, true
			}
			return http.StatusBadRequest, "invalid-controls", "The preset controls are invalid.", nil, true
		}
		if errors.Is(err, identity.ErrManagedGrantStale) {
			return http.StatusConflict, "preset-stale", "The reviewed settings or your authority changed. Review this update again before submitting.", nil, true
		}
		if errors.Is(err, identity.ErrManagementPresetUnavailable) {
			return http.StatusConflict, "preset-unavailable", privateUIPresetUnavailableDetail(err), nil, true
		}
		if errors.Is(err, identity.ErrInvalidProfile) {
			return http.StatusBadRequest, "invalid-controls", "The preset controls are invalid. Check the control values and review again.", nil, true
		}
		if errors.Is(err, identity.ErrForbidden) {
			actor := auth.Actor
			if actor.UserID != 0 && !actor.Permissions["invitations:create"] || actor.Role != identity.Owner && actor.Role != identity.Admin {
				return http.StatusForbidden, "preset-apply-denied", "This workspace is not available with your current permissions.", nil, true
			}
			targetID := privateUIPathTargetID(request)
			targets, listErr := shared.Identity.ListManagedWorkspaces(request.Context(), actor)
			if listErr != nil {
				return http.StatusForbidden, "preset-apply-denied", "Managed workspaces are not available with your current permissions.", nil, true
			}
			for _, target := range targets {
				if target.ID == targetID {
					return http.StatusForbidden, "preset-apply-denied", "The update could not be reviewed or applied. Check your authority, then review again.", nil, true
				}
			}
			return http.StatusForbidden, "target-invalid", "The target workspace is not managed here. It may have been removed or transferred.", nil, true
		}
		return http.StatusInternalServerError, "preset-apply-failed", "The update could not be reviewed or applied. Try again.", nil, true
	case "workspace_deletion_preview_v1", "workspace_deletion_schedule_v1", "workspace_deletion_cancel_v1", "workspace_delete_v1":
		if errors.Is(err, identity.ErrWorkspaceDeletionRoot) {
			return http.StatusConflict, "workspace-deletion-root", "An unmanaged root workspace cannot be deleted. Contact an instance administrator for assistance.", nil, true
		}
		if errors.Is(err, identity.ErrWorkspaceDeletionChanged) {
			return http.StatusConflict, "workspace-deletion-changed", "Deletion consequences changed. Review them again.", nil, true
		}
		if errors.Is(err, identity.ErrForbidden) {
			return http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", nil, true
		}
		if errors.Is(err, identity.ErrInvalidProfile) {
			return http.StatusUnprocessableEntity, "invalid-deletion", "Check the confirmation and future deletion date, then try again.", nil, true
		}
		if errors.Is(err, usecases.ErrInvalidInput) {
			if descriptor.ID == "workspace_deletion_schedule_v1" && (strings.Contains(err.Error(), "parsing time") || strings.Contains(err.Error(), "cannot parse")) {
				return http.StatusUnprocessableEntity, "invalid-deletion", "Check the confirmation and future deletion date, then try again.", nil, true
			}
			return http.StatusBadRequest, "invalid-request", "The request body is invalid.", nil, true
		}
		return http.StatusInternalServerError, "workspace-deletion-failed", "Unable to complete the deletion request.", nil, true
	case "workspace_export_get_v1", "workspace_export_download_v1":
		if errors.Is(err, usecases.ErrInvalidInput) {
			return http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", nil, true
		}
		if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrInvalidToken) {
			detail := "The workspace export could not be completed."
			if descriptor.ID == "workspace_export_get_v1" {
				detail = "Unable to load workspace export settings."
			}
			if shared != nil && shared.Identity != nil {
				if plan, planErr := shared.Identity.PlanResourceAccess(request.Context(), auth.Actor, auth.WorkspaceID, identity.WorkspaceRead); planErr == nil && plan.Allows(identity.ResourceAttributes{}) {
					return http.StatusForbidden, "workspace-export-denied", detail, nil, true
				}
			}
			return http.StatusNotFound, "export-not-found", detail, nil, true
		}
		return http.StatusInternalServerError, "workspace-export-failed", "Unable to load workspace export settings.", nil, true
	}
	return 0, "", "", nil, false
}
