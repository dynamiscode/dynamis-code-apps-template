package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/api"
	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/platform/telemetry"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	"example.com/dynamis-code/apps-template/internal/transactions"
	"example.com/dynamis-code/apps-template/internal/webhooks"
)

type handler struct {
	db             *sql.DB
	identity       *identity.Service
	oidc           *identity.OIDCRegistry
	cfg            config.HTTP
	logger         *slog.Logger
	portability    *portability.Service
	publicURL      string
	mailer         appmail.Sender
	webhooks       *webhooks.Service
	files          *appfiles.Service
	clients        *clients.Service
	catalogService *catalog.Service
	engagement     *engagement.Service
	scheduling     *scheduling.Service
	intake         *intake.Service
	transactions   *transactions.Service
}

func NewHandler(
	db *sql.DB,
	identityService *identity.Service,
	portabilityService *portability.Service,
	oidcRegistry *identity.OIDCRegistry,
	cfg config.HTTP,
	logger *slog.Logger,
) (http.Handler, error) {
	return NewHandlerWithWebhooks(
		db, identityService, portabilityService, oidcRegistry,
		cfg, logger, nil, "", nil,
	)
}

func NewHandlerWithWebhooksAndFiles(
	db *sql.DB,
	identityService *identity.Service,
	portabilityService *portability.Service,
	oidcRegistry *identity.OIDCRegistry,
	cfg config.HTTP,
	logger *slog.Logger,
	webhookService *webhooks.Service,
	fileService *appfiles.Service,
	publicURL string,
	mailer appmail.Sender,
	clientServices ...*clients.Service,
) (http.Handler, error) {
	return newHandler(db, identityService, portabilityService, oidcRegistry, cfg, logger, webhookService, fileService, publicURL, mailer, catalog.NewService(db, identityService, scheduling.CatalogEntryInUse), nil, clientServices...)
}

func NewHandlerWithMail(
	db *sql.DB,
	identityService *identity.Service,
	portabilityService *portability.Service,
	oidcRegistry *identity.OIDCRegistry,
	cfg config.HTTP,
	logger *slog.Logger,
	publicURL string,
	mailer appmail.Sender,
) (http.Handler, error) {
	return NewHandlerWithWebhooks(
		db, identityService, portabilityService, oidcRegistry,
		cfg, logger, nil, publicURL, mailer,
	)
}

func NewHandlerWithEngagement(
	db *sql.DB,
	identityService *identity.Service,
	portabilityService *portability.Service,
	oidcRegistry *identity.OIDCRegistry,
	cfg config.HTTP,
	logger *slog.Logger,
	webhookService *webhooks.Service,
	fileService *appfiles.Service,
	publicURL string,
	mailer appmail.Sender,
	engagementService *engagement.Service,
	clientServices ...*clients.Service,
) (http.Handler, error) {
	return newHandler(db, identityService, portabilityService, oidcRegistry, cfg, logger, webhookService, fileService, publicURL, mailer, catalog.NewService(db, identityService, scheduling.CatalogEntryInUse), engagementService, clientServices...)
}

func NewHandlerWithWebhooks(
	db *sql.DB,
	identityService *identity.Service,
	portabilityService *portability.Service,
	oidcRegistry *identity.OIDCRegistry,
	cfg config.HTTP,
	logger *slog.Logger,
	webhookService *webhooks.Service,
	publicURL string,
	mailer appmail.Sender,
	clientServices ...*clients.Service,
) (http.Handler, error) {
	return newHandler(db, identityService, portabilityService, oidcRegistry, cfg, logger, webhookService, nil, publicURL, mailer, catalog.NewService(db, identityService, scheduling.CatalogEntryInUse), nil, clientServices...)
}

func NewHandlerWithCatalog(
	db *sql.DB,
	identityService *identity.Service,
	portabilityService *portability.Service,
	oidcRegistry *identity.OIDCRegistry,
	cfg config.HTTP,
	logger *slog.Logger,
	webhookService *webhooks.Service,
	fileService *appfiles.Service,
	publicURL string,
	mailer appmail.Sender,
	catalogService *catalog.Service,
	clientServices ...*clients.Service,
) (http.Handler, error) {
	return newHandler(db, identityService, portabilityService, oidcRegistry, cfg, logger, webhookService, fileService, publicURL, mailer, catalogService, nil, clientServices...)
}

func NewHandlerWithCatalogAndEngagement(
	db *sql.DB,
	identityService *identity.Service,
	portabilityService *portability.Service,
	oidcRegistry *identity.OIDCRegistry,
	cfg config.HTTP,
	logger *slog.Logger,
	webhookService *webhooks.Service,
	fileService *appfiles.Service,
	publicURL string,
	mailer appmail.Sender,
	catalogService *catalog.Service,
	engagementService *engagement.Service,
	intakeService *intake.Service,
	clientServices ...*clients.Service,
) (http.Handler, error) {
	return newHandlerWithIntake(db, identityService, portabilityService, oidcRegistry, cfg, logger, webhookService, fileService, publicURL, mailer, catalogService, engagementService, intakeService, clientServices...)
}

func newHandler(
	db *sql.DB,
	identityService *identity.Service,
	portabilityService *portability.Service,
	oidcRegistry *identity.OIDCRegistry,
	cfg config.HTTP,
	logger *slog.Logger,
	webhookService *webhooks.Service,
	fileService *appfiles.Service,
	publicURL string,
	mailer appmail.Sender,
	catalogService *catalog.Service,
	engagementService *engagement.Service,
	clientServices ...*clients.Service,
) (http.Handler, error) {
	return newHandlerWithIntake(db, identityService, portabilityService, oidcRegistry, cfg, logger, webhookService, fileService, publicURL, mailer, catalogService, engagementService, nil, clientServices...)
}

func newHandlerWithIntake(
	db *sql.DB, identityService *identity.Service, portabilityService *portability.Service,
	oidcRegistry *identity.OIDCRegistry, cfg config.HTTP, logger *slog.Logger,
	webhookService *webhooks.Service, fileService *appfiles.Service, publicURL string,
	mailer appmail.Sender, catalogService *catalog.Service, engagementService *engagement.Service,
	intakeService *intake.Service, clientServices ...*clients.Service,
) (http.Handler, error) {
	if logger == nil {
		logger = slog.Default()
	}
	h := &handler{
		db: db, identity: identityService,
		oidc: oidcRegistry, cfg: cfg, logger: logger, portability: portabilityService,
		publicURL: publicURL, mailer: mailer, webhooks: webhookService, files: fileService,
		clients:        firstClient(clientServices),
		catalogService: catalogService,
		engagement:     engagementService,
		scheduling:     scheduling.NewService(db, identityService),
		intake:         intakeService,
		transactions:   transactions.NewService(db, identityService),
	}
	handlers := map[string]http.HandlerFunc{
		"getLiveness": h.liveness, "getReadiness": h.readiness,
		"getOpenAPI": h.openAPI, "loginLocal": h.login,
		"submitPublicIntake": h.submitPublicIntake,
		"logoutLocal":        h.logout,
		"mfaLoginTOTP":       h.mfaLoginTOTP, "mfaLoginRecovery": h.mfaLoginRecovery,
		"mfaLoginPasskey": h.mfaLoginPasskey, "mfaStatus": h.mfaStatus,
		"mfaTotpEnroll": h.mfaTotpEnroll, "mfaTotpComplete": h.mfaTotpComplete,
		"mfaPasskeyOptions": h.mfaPasskeyOptions, "mfaPasskeyComplete": h.mfaPasskeyComplete,
		"mfaPasskeyRemove": h.mfaPasskeyRemove, "mfaTotpRemove": h.mfaTotpRemove,
		"exportWorkspace":          h.exportWorkspace,
		"previewWorkspaceDeletion": h.workspaceDeletion, "scheduleWorkspaceDeletion": h.workspaceDeletion,
		"cancelWorkspaceDeletion": h.workspaceDeletion, "deleteWorkspace": h.workspaceDeletion,
		"listRecoverableWorkspaces": h.workspaceRecovery, "restoreWorkspace": h.workspaceRecovery,
		"listMembers": h.listMembers, "changeMemberRole": h.changeMemberRole,
		"getManagedGrants": h.getManagedGrants, "updateManagedGrants": h.updateManagedGrants,
		"listManagementPresets": h.listManagementPresets, "createManagementPreset": h.saveManagementPreset, "updateManagementPreset": h.saveManagementPreset, "deleteManagementPreset": h.deleteManagementPreset,
		"previewManagementPreset": h.previewManagementPreset, "applyManagementPreset": h.applyManagementPreset,
		"reviewManagedConnection": h.managedConnection, "applyManagedConnection": h.managedConnection, "removeManagedConnection": h.managedConnection,
		"getOwnManagementGrants": h.getOwnManagementGrants, "resolveManagedGrants": h.resolveManagedGrants,
		"getManagedLimits": h.getManagedLimits, "getOwnManagedLimits": h.getManagedLimits, "updateManagedLimits": h.updateManagedLimits,
		"getManagedLimitsRevision": h.getManagedLimitsRevision,
		"listWorkspaceRoles":       h.listWorkspaceRoles, "listWorkspaceRoleCatalog": h.listWorkspaceRoleCatalog,
		"getWorkspaceRole": h.getWorkspaceRole, "previewWorkspaceRoleChange": h.previewWorkspaceRoleChange,
		"applyWorkspaceRoleChange": h.applyWorkspaceRoleChange, "listMemberWorkspaceRoles": h.listMemberWorkspaceRoles,
		"setMemberWorkspaceRoles": h.setMemberWorkspaceRoles,
		"removeMember":            h.removeMember, "transferOwnership": h.transferOwnership,
		"listInvitations": h.listInvitations, "createInvitation": h.createInvitation,
		"resendInvitation": h.resendInvitation, "revokeInvitation": h.revokeInvitation,
		"listTokens": h.listTokens, "createToken": h.createToken,
		"updateToken": h.updateToken, "revokeToken": h.revokeToken,
		"listMemberTokens": h.listMemberTokens, "createMemberToken": h.createMemberToken,
		"updateMemberToken": h.updateMemberToken, "revokeMemberToken": h.revokeMemberToken,
		"listSessions": h.listSessions, "revokeSession": h.revokeSession,
		"listWebhooks": h.listWebhooks, "createWebhook": h.createWebhook,
		"deleteWebhook": h.deleteWebhook, "rotateWebhookSecret": h.rotateWebhookSecret,
		"listWebhookDeliveries": h.listWebhookDeliveries,
		"listFiles":             h.listFiles, "createFile": h.createFile,
		"getFile": h.getFile, "getFileContent": h.getFileContent,
		"initiateFileUpload": h.initiateFileUpload,
		"completeFileUpload": h.completeFileUpload, "uploadFileContent": h.uploadFileContent,
		"getFileUploadStatus": h.getFileUploadStatus, "cancelFileUpload": h.cancelFileUpload,
		"copyFile":         h.copyFile,
		"listFileVersions": h.listFileVersions, "initiateFileVersion": h.initiateFileVersion,
		"listCatalog": h.listCatalog, "createCatalog": h.createCatalog, "createCatalogPrice": h.createCatalogPrice,
		"listTransactionsEntries": h.listTransactionsEntries, "createTransactionsEntry": h.createTransactionsEntry, "voidTransactionsEntry": h.voidTransactionsEntry, "listTransactionsMethods": h.listTransactionsMethods,
		"transactionsTotals":         h.transactionsTotals,
		"listTransactionsCategories": h.listTransactionsCategories, "createTransactionsCategory": h.changeTransactionsCategory, "renameTransactionsCategory": h.changeTransactionsCategory, "archiveTransactionsCategory": h.changeTransactionsCategory,
		"createTransactionsMethod": h.saveTransactionsMethod, "updateTransactionsMethod": h.saveTransactionsMethod,
		"listSchedulingResources": h.listSchedulingResources, "createSchedulingResource": h.createSchedulingResource,
		"updateSchedulingResource": h.updateSchedulingResource, "setSchedulingTimeZone": h.setSchedulingTimeZone, "setSchedulingWorkingHours": h.setSchedulingWorkingHours,
		"listSchedulingBookings": h.schedulingBookings, "createSchedulingBooking": h.schedulingBookings,
		"setSchedulingEngagement":    h.setSchedulingEngagement,
		"setSchedulingBookingStatus": h.setSchedulingBookingStatus,
		"moveSchedulingBooking":      h.moveSchedulingBooking, "schedulingBookingHistory": h.schedulingBookingHistory,
		"updateCatalog": h.updateCatalog, "updateCatalogPrice": h.editCatalogPrice, "deleteCatalogPrice": h.editCatalogPrice,
		"archiveCatalog": h.archiveCatalog, "unarchiveCatalog": h.unarchiveCatalog, "deleteCatalog": h.deleteCatalog,
		"listClients": h.listClients, "createClient": h.createClient,
		"listEngagementStages": h.listEngagementStages, "createEngagementStage": h.createEngagementStage,
		"createEngagement": h.createEngagement, "getEngagement": h.getEngagement, "moveEngagement": h.moveEngagement, "setEngagementName": h.setEngagementName,
		"getEngagementLabel": h.getEngagementLabel, "setEngagementLabel": h.setEngagementLabel,
		"setEngagementNextAction": h.setEngagementNextAction, "listDueEngagements": h.listDueEngagements,
		"setEngagementQuote":      h.setEngagementQuote,
		"setEngagementAgreement":  h.setEngagementAgreement,
		"setEngagementAssignee":   h.setEngagementAssignee,
		"reorderEngagementStages": h.reorderEngagementStages, "archiveEngagementStage": h.archiveEngagementStage,
		"stageEngagementCount": h.stageEngagementCount,
		"getClient":            h.getClient, "updateClient": h.updateClient,
		"listClientTimeline": h.listClientTimeline, "addClientTimelineEntry": h.addClientTimelineEntry,
		"archiveClient": h.archiveClient, "unarchiveClient": h.unarchiveClient,
		"deleteClient":     h.deleteClient,
		"listClientValues": h.listClientValues, "setClientValue": h.setClientValue,
		"clearClientValue": h.clearClientValue,
		"listClientFields": h.listClientFields, "createClientField": h.createClientField,
		"archiveClientField": h.archiveClientField, "restoreClientField": h.restoreClientField,
		"listClientFieldOptions": h.listClientFieldOptions, "createClientFieldOption": h.createClientFieldOption,
		"deleteClientFieldOption": h.deleteClientFieldOption,
		"deleteClientField":       h.deleteClientField,
		"createSCIMToken":         h.createSCIMToken, "revokeSCIMToken": h.revokeSCIMToken,
		"listSCIMUsers": h.listSCIMUsers, "createSCIMUser": h.createSCIMUser,
		"getSCIMUser": h.getSCIMUser, "patchSCIMUser": h.patchSCIMUser,
		"deleteSCIMUser": h.deleteSCIMUser, "listSCIMGroups": h.listSCIMGroups,
		"getSCIMGroup": h.getSCIMGroup, "patchSCIMGroup": h.patchSCIMGroup,
	}
	mux := http.NewServeMux()
	paths := make(map[string]map[string]http.HandlerFunc)
	for _, operation := range api.Operations {
		handle, ok := handlers[operation.ID]
		if !ok {
			return nil, fmt.Errorf("OpenAPI operation %q has no handler", operation.ID)
		}
		if paths[operation.Path] == nil {
			paths[operation.Path] = make(map[string]http.HandlerFunc)
		}
		paths[operation.Path][operation.Method] = handle
	}
	for path, methods := range paths {
		methods := methods
		mux.HandleFunc(path, func(writer http.ResponseWriter, request *http.Request) {
			handle, ok := methods[request.Method]
			if !ok {
				writer.Header().Set("Allow", allowedMethods(methods))
				methodProblem(writer, request)
				return
			}
			handle(writer, request)
		})
	}
	mux.HandleFunc("/", notFoundProblem)
	return Wrap(mux, cfg, logger), nil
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

func Wrap(next http.Handler, cfg config.HTTP, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return middleware(
		next, cfg, newRateLimiter(cfg.RequestsPerMinute, cfg.AuthRequestsPerMin), logger,
	)
}

func NewServer(cfg config.HTTP, handler http.Handler) *http.Server {
	return &http.Server{
		Addr: cfg.Address, Handler: handler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    cfg.MaxHeaderBytes,
	}
}

func allowedMethods(methods map[string]http.HandlerFunc) string {
	order := []string{"GET", "POST", "PUT", "PATCH", "DELETE"}
	var allowed []string
	for _, method := range order {
		if methods[method] != nil {
			allowed = append(allowed, method)
		}
	}
	return strings.Join(allowed, ", ")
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

func (h *handler) openAPI(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set("Cache-Control", "public, max-age=300")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(api.OpenAPI)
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
