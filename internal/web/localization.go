package web

import (
	"context"
	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"net/http"
	"strings"
	"time"
)

type localeContextKey struct{}

type localeState struct {
	userLocale     string
	cookieLocale   string
	acceptLanguage string
	userTheme      string
	cookieTheme    string
	userName       string
	userEmail      string
	returnPath     string
}

type localeWriter struct {
	http.ResponseWriter
	context             context.Context
	engagementWorkspace identity.WorkspaceID
	engagementLabel     string
	engagementLoaded    bool
	suppressThemeCookie bool
	principal           identity.Principal
}

func (w *localeWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (h *Handler) localeMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		userLocale, userTheme, userName, userEmail := "", "", "", ""
		if session, err := h.identity.AuthenticateSession(request.Context(), cookieValue(request, "session")); err == nil {
			if profile, err := h.identity.GetUserProfile(request.Context(), session.UserID); err == nil {
				userLocale, userTheme = profile.Locale, profile.Theme
				userName, userEmail = profile.DisplayName, profile.Email
			}
		}
		request = request.WithContext(context.WithValue(request.Context(), localeContextKey{}, localeState{
			userLocale: userLocale, cookieLocale: cookieValue(request, "locale"),
			acceptLanguage: request.Header.Get("Accept-Language"),
			userTheme:      userTheme, cookieTheme: cookieValue(request, themeCookie),
			userName: userName, userEmail: userEmail, returnPath: request.URL.Path,
		}))
		next.ServeHTTP(&localeWriter{ResponseWriter: writer, context: request.Context()}, request)
	})
}

func (h *Handler) pageLocale(writer http.ResponseWriter, data viewmodel.PageData) i18n.Locale {
	state, _ := writer.(*localeWriter)
	ctx := context.Background()
	if state != nil {
		ctx = state.context
	}
	locale := h.resolvePageLocale(ctx, data)
	writer.Header().Set("Content-Language", string(locale))
	return locale
}

func (h *Handler) resolvePageLocale(ctx context.Context, data viewmodel.PageData) i18n.Locale {
	userLocale, cookieLocale, acceptLanguage := "", "", ""
	if values, ok := ctx.Value(localeContextKey{}).(localeState); ok {
		userLocale, cookieLocale, acceptLanguage = values.userLocale, values.cookieLocale, values.acceptLanguage
	}
	workspaceLocale := data.Workspace.Locale
	if workspaceLocale == "" {
		workspaceLocale = data.Invitation.WorkspaceLocale
	}
	if data.Invitation.ID != 0 {
		userLocale = ""
	}
	return h.catalog.Resolve(userLocale, cookieLocale, workspaceLocale, acceptLanguage)
}

func (h *Handler) localizePage(writer http.ResponseWriter, data *viewmodel.PageData) {
	locale := h.pageLocale(writer, *data)
	data.Locale = string(locale)
	data.Theme = h.pageTheme(writer)
	data.Catalog = h.catalog
	data.CatalogEnabled = h.catalogService != nil
	data.TransactionsEnabled = h.transactions != nil
	data.EngagementEnabled = h.engagement != nil
	if state, ok := writer.(*localeWriter); ok {
		if state.principal.WorkspaceID == data.Workspace.ID {
			data.NavPaths = h.workspaceNavigationPaths(state.context, state.principal, data.Workspace.ID)
			data.CanViewWorkspaceRoles = data.NavPaths["roles"] != ""
			data.ClientsNavPath = data.NavPaths["clients"]
		}
		if state.engagementLoaded && state.engagementWorkspace == data.Workspace.ID {
			data.EngagementLabel = state.engagementLabel
		}
		if values, ok := state.context.Value(localeContextKey{}).(localeState); ok {
			data.ReturnPath = values.returnPath
			if data.Profile.Email == "" && values.userEmail != "" {
				data.Profile = identity.UserProfile{DisplayName: values.userName, Email: values.userEmail}
			}
		}
	}
	data.Title = localizedLegacy(h.catalog, locale, data.Title)
	data.Error = localizedLegacy(h.catalog, locale, data.Error)
	data.MFAError = localizedLegacy(h.catalog, locale, data.MFAError)
	data.DeliveryWarning = localizedLegacy(h.catalog, locale, data.DeliveryWarning)
}

func (h *Handler) clientNavigationPath(ctx context.Context, principal identity.Principal, workspaceID identity.WorkspaceID) string {
	if !h.clientsEnabled || workspaceID == 0 {
		return ""
	}
	for _, destination := range []struct {
		permission identity.Permission
		path       string
	}{
		{"clients:read", "/clients"},
		{"clients:create", "/clients/new"},
		{"client_fields:read", "/client-fields"},
		{"client_fields:create", "/client-fields"},
	} {
		if principal.Permissions[destination.permission] {
			return "/workspaces/" + workspaceID.String() + destination.path
		}
		if destination.permission == "clients:read" || destination.permission == "clients:create" {
			if _, err := h.identity.PlanResourceAccess(ctx, principal, workspaceID, destination.permission); err == nil {
				return "/workspaces/" + workspaceID.String() + destination.path
			}
		}
	}
	return ""
}

func (h *Handler) workspaceNavigationPaths(ctx context.Context, principal identity.Principal, workspaceID identity.WorkspaceID) map[string]string {
	paths := make(map[string]string)
	if workspaceID == 0 {
		return paths
	}
	base := "/workspaces/" + workspaceID.String()
	clientsAvailable, _ := h.identity.FeatureAvailable(ctx, workspaceID, "clients")
	catalogAvailable := false
	if h.catalogService != nil || h.scheduling != nil {
		catalogAvailable, _ = h.identity.FeatureAvailable(ctx, workspaceID, "catalog")
	}
	transactionsAvailable := false
	if h.transactions != nil {
		transactionsAvailable, _ = h.identity.FeatureAvailable(ctx, workspaceID, "transactions")
	}
	filesAvailable := false
	if h.filesEnabled {
		filesAvailable, _ = h.identity.FeatureAvailable(ctx, workspaceID, "files")
	}
	has := func(permission identity.Permission) bool {
		switch permission {
		case "clients:read", "clients:create", "engagements:read", "engagements:create", "engagement_stages:read", "public_intake:manage":
			if !clientsAvailable {
				return false
			}
		}
		if principal.Permissions[permission] {
			return true
		}
		switch permission {
		case "clients:read", "clients:create", "engagements:read", "engagements:create":
			_, err := h.identity.PlanResourceAccess(ctx, principal, workspaceID, permission)
			return err == nil
		default:
			return false
		}
	}
	add := func(key, suffix string, allowed bool) {
		if allowed {
			paths[key] = base + suffix
		}
	}
	add("home", "", has(identity.WorkspaceRead))
	if clientsAvailable {
		if path := h.clientNavigationPath(ctx, principal, workspaceID); path != "" {
			paths["clients"] = path
		}
	}
	if h.engagement != nil {
		add("engagements", "/engagements", has("engagements:read"))
		if paths["engagements"] == "" {
			add("engagements", "/engagements/new", has("engagements:create") && has("clients:read") && has("engagement_stages:read"))
		}
		add("engagement_create", "/engagements/new", has("engagements:create") && has("clients:read") && has("engagement_stages:read"))
		add("stages", "/engagement-stages", has("engagement_stages:read"))
	}
	add("catalog", "/catalog", h.catalogService != nil && catalogAvailable && (has("catalog_entries:read") || (has("catalog_entries:create") && has("prices:create") && has("currencies:read"))))
	add("scheduling", "/scheduling", h.scheduling != nil && catalogAvailable && (has("scheduling_resources:read") || has("scheduling_resources:create") || has("working_hours:update") || (has("scheduling_resources:update") && has(identity.MembersRead))))
	add("transactions", "/transactions", transactionsAvailable && (has("transactions:read") || has("transactions:create")))
	add("files", "/files", filesAvailable && (has("files:read") || has("files:create")))
	add("general", "/settings/general", has(identity.WorkspaceRead) || has(identity.WorkspaceUpdate))
	add("currencies", "/settings/currencies", has("currencies:read") || has("currencies:update"))
	add("email", "/settings/email", has("workspace_email:read") || has("workspace_email:update"))
	add("methods", "/settings/transactions/methods", transactionsAvailable && (has("payment_methods:read") || has("payment_methods:create")))
	add("categories", "/settings/transactions/categories", transactionsAvailable && (has("expense_categories:read") || has("expense_categories:create")))
	add("intake", "/intake", h.clientsEnabled && has("public_intake:manage"))
	add("members", "/settings/members", has(identity.MembersRead) || has(identity.MembersDelete))
	add("invitations", "/settings/invitations", has("invitations:read") || has("invitations:create") || has("invitations:resend") || has("invitations:delete"))
	add("managed_workspaces", "/settings/managed-workspaces", (principal.Role == identity.Owner || principal.Role == identity.Admin) && has("invitations:read"))
	if has(identity.WorkspaceRead) {
		if _, err := h.identity.ManagedWorkspaceGrants(ctx, principal, workspaceID); err == nil {
			add("management", "/settings/management", true)
		}
	}
	paths["people"] = paths["members"]
	if paths["people"] == "" {
		paths["people"] = paths["invitations"]
	}
	add("roles", "/settings/roles", has(identity.RolesRead) || has(identity.RolesCreate) || has(identity.RolesUpdate) || has(identity.RolesDelete) || has(identity.RolesAssign))
	add("tokens", "/settings/tokens", true)
	add("member_tokens", "/settings/member-tokens", has("member_tokens:manage_others"))
	add("webhooks", "/settings/webhooks", has("webhooks:read") || has("webhooks:create") || has("webhooks:delete") || has("webhooks:rotate"))
	add("provisioning", "/settings/provisioning", has("provisioning:manage"))
	add("export", "/settings/export", has("exports:create"))
	add("audit", "/settings/audit", has("audit:read"))
	for _, key := range []string{"people", "roles", "general", "currencies", "email", "methods", "categories", "intake", "tokens", "member_tokens", "webhooks", "provisioning", "export", "audit"} {
		if paths[key] != "" {
			paths["settings"] = paths[key]
			break
		}
	}
	return paths
}

func localizedLegacy(catalog *i18n.Catalog, locale i18n.Locale, value string) string {
	keys := map[string]string{
		"Sign in": "account.sign_in", "Set up Dynamis Code": "setup.title",
		"Workspaces":     "workspace.workspaces",
		"Workspace home": "workspace.home", "Members": "members.members",
		"Invitations": "invitations.invitations", "API tokens": "tokens.tokens",
		"Sessions": "sessions.sessions", "Security": "security.security", "Multi-factor authentication": "security.mfa_title", "Export": "navigation.export", "Audit history": "audit.history",
		"Account": "account.account", "Notifications": "notifications.notifications",
		"Reset password": "account.reset_password", "Choose a new password": "account.new_password",
		"Password reset": "account.reset_password", "Email verification": "account.email_verification",
		"Language settings": "account.language_settings_title", "General workspace settings": "workspace.general_settings", "SCIM provisioning": "scim.title",
		"Workspace invitation": "invitations.workspace_invitation",
		"The identity provider sign-in could not be completed.": "errors.oidc_signin",
		"Invitation unavailable":                                "errors.invalid_invitation", "Request failed": "errors.request_failed",
		"The request could not be completed.":             "errors.generic",
		"The sign-in form expired. Reload and try again.": "errors.signin_expired",
		"The setup form expired. Reload and try again.":   "errors.setup_expired",
		"The setup token is invalid.":                     "errors.setup_token", "The passwords do not match.": "errors.password_mismatch",
		"Enter a valid email, workspace name, and password.": "errors.invalid_bootstrap",
		"The email or password is invalid.":                  "errors.invalid_credentials",
		"The member role is invalid.":                        "errors.invalid_role", "The member action could not be completed.": "errors.member_action",
		"The final owner cannot be changed.": "errors.final_owner", "The invitation lifetime is invalid.": "errors.invalid_lifetime",
		"The invitation could not be created.": "errors.invitation_create", "The invitation could not be resent.": "errors.invitation_resend",
		"The invitation could not be revoked.": "errors.invitation_revoke", "The invitation could not be found.": "errors.invitation_not_found",
		"The requested invitation action is invalid.":                                  "errors.invalid_invitation_action",
		"Invitation email could not be delivered. Share the invitation link manually.": "errors.delivery",
		"The token expiration is invalid.":                                             "errors.invalid_token_expiration", "The token could not be created.": "errors.token_create",
		"The token could not be revoked.": "errors.token_revoke", "The requested token action is invalid.": "errors.invalid_token_action",
		"The webhook input is invalid.": "errors.webhook_invalid", "The webhook could not be created.": "errors.webhook_create",
		"The workspace webhook limit was reached. Delete one before retrying.":                     "errors.webhook_limit",
		"Webhook secret encryption is not configured. Set ENCRYPTION_KEY and restart the server.":  "errors.webhook_secret_key",
		"SMTP login test failed. Check the host, port, username, and password. Nothing was saved.": "errors.email_login",
		"Secret encryption is not configured. Set ENCRYPTION_KEY and restart the server.":          "errors.email_secret_key",
		"The email settings are invalid.": "errors.email_invalid", "Enter the password or API key again when the provider, server, port, or username changes.": "errors.email_password_required", "The email settings could not be saved.": "errors.email_save", "Postmark check failed. Check the server and account tokens, then save again. Nothing was saved.": "errors.email_postmark_check", "Enter the Postmark account token on the first save. Nothing was saved.": "errors.email_account_token_required",
		"Resend check failed. Check the API key, then save again. Nothing was saved.": "errors.email_resend_check",
		"The webhook could not be rotated.":                                           "errors.webhook_rotate", "The webhook could not be deleted.": "errors.webhook_delete",
		"The webhook could not be found.": "errors.webhook_not_found", "The requested webhook action is invalid.": "errors.invalid_webhook_action",
		"The SCIM credential could not be created.": "errors.scim_create", "The SCIM credential could not be revoked.": "errors.scim_revoke", "The requested SCIM action is invalid.": "errors.invalid_scim_action",
		"No OIDC provider is configured.": "errors.no_oidc", "Reauthentication failed.": "errors.reauthentication",
		"The OIDC link could not be started.":                         "errors.oidc_link",
		"Enter a workspace name between 1 and 120 characters.":        "errors.workspace_name",
		"The selected language is invalid.":                           "errors.invalid_locale",
		"The account settings are invalid.":                           "errors.account_settings",
		"Confirm permanent account deletion to continue.":             "account.delete_confirmation_required",
		"Transfer workspace ownership before deleting this account.":  "account.transfer_ownership_required",
		"Account deletion requires the current password.":             "account.delete_password_required",
		"The email verification link is invalid or expired.":          "errors.email_verification",
		"The password reset link is invalid or expired.":              "errors.password_reset",
		"The current password or new password is invalid.":            "errors.password_change",
		"Email delivery is not configured.":                           "errors.email_delivery",
		"Verification email could not be delivered. Try again later.": "errors.verification_delivery",
		"The notification preference is invalid.":                     "errors.notification_preference",
		"The password reset form expired. Reload and try again.":      "errors.password_reset_expired",
		"Not Found": "errors.not_found", "Unauthorized": "errors.unauthorized",
		"Forbidden": "errors.forbidden", "Too Many Requests": "errors.too_many_requests",
		"Bad Request": "errors.bad_request", "Conflict": "errors.conflict",
		"Unprocessable Entity":  "errors.unprocessable_entity",
		"Internal Server Error": "errors.internal_server_error", "Service Unavailable": "errors.service_unavailable",
		"The invitation is invalid or the password could not be accepted.":                         "errors.invitation_password",
		"This invitation is invalid, expired, revoked, already used, or belongs to another email.": "errors.invalid_invitation_email",
		"The verification code is invalid.":                                                        "errors.mfa_verification",
		"The recovery code is invalid.":                                                            "errors.mfa_recovery",
		"The passkey verification failed.":                                                         "errors.mfa_passkey",
		"Fresh authentication failed.":                                                             "errors.mfa_fresh",
		"The authenticator could not be removed.":                                                  "errors.mfa_remove_authenticator",
		"The passkey could not be removed.":                                                        "errors.mfa_remove_passkey",
	}
	key := keys[value]
	if key == "" {
		return value
	}
	return catalog.Translate(locale, key, nil)
}

func (h *Handler) language(writer http.ResponseWriter, request *http.Request) {
	locale, ok := i18n.ParseLocale(request.URL.Query().Get("locale"))
	if ok {
		h.setCookie(writer, "locale", string(locale), time.Now().Add(365*24*time.Hour), true)
	}
	h.redirect(writer, request, safeReturnTo(request.URL.Query().Get("return_to")))
}

func (h *Handler) languageSettingsPage(request *http.Request) authPageOutput {
	session, csrf, ok := h.checkSession(request)
	if !ok {
		return authSessionFailure(http.StatusSeeOther)
	}
	locale, err := h.identity.GetUserLocale(request.Context(), session.UserID)
	if err != nil {
		return authPageOutput{status: http.StatusInternalServerError}
	}
	data := h.languageSettingsData(request, session.UserID, csrf, locale)
	data.Saved = request.URL.Query().Get("saved") == "1"
	return authPageOutput{kind: authPageLanguage, status: http.StatusOK, data: data}
}

func (h *Handler) languageSettingsData(request *http.Request, userID identity.UserID, csrf, locale string) viewmodel.PageData {
	return viewmodel.PageData{
		Title: "Language settings", NavPage: "language", CSRF: csrf, UserLocale: locale,
		DefaultWorkspaceHref: h.defaultHomeHref(request.Context(), userID),
	}
}

func (h *Handler) languageSettings(request *http.Request) authPageOutput {
	if err := request.ParseForm(); err != nil {
		return authPageOutput{status: http.StatusBadRequest}
	}
	session, csrf, ok := h.checkSession(request)
	if !ok {
		return authSessionFailure(http.StatusSeeOther)
	}
	if !h.identity.VerifyCSRF(request.Context(), session.ID, request.FormValue("csrf")) {
		return authPageOutput{status: http.StatusForbidden}
	}
	locale := strings.TrimSpace(request.FormValue("locale"))
	if locale != "" {
		if _, ok := i18n.ParseLocale(locale); !ok {
			profile, err := h.identity.GetUserProfile(request.Context(), session.UserID)
			if err != nil {
				return authPageOutput{status: http.StatusInternalServerError}
			}
			data := h.languageSettingsData(request, session.UserID, csrf, profile.Locale)
			data.Theme = profile.Theme
			data.Error = "The selected language is invalid."
			return authPageOutput{kind: authPageLanguage, status: http.StatusUnprocessableEntity, data: data}
		}
	}
	if err := h.identity.SetUserLocale(request.Context(), session.UserID, locale, auditContext(request)); err != nil {
		return authPageOutput{status: http.StatusInternalServerError}
	}
	target := "/settings/language?saved=1"
	if returnTo := request.FormValue("return_to"); returnTo != "" {
		target = safeReturnTo(returnTo)
	}
	if locale == "" {
		return authPageOutput{kind: authPageLocaleCleared, target: target}
	}
	return authPageOutput{kind: authPageRedirect, target: target}
}

func (h *Handler) generalSettingsPage(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, session, csrf, ok := h.workspaceSession(writer, request, workspaceID, "")
	if !ok {
		return
	}
	_, readErr := h.identity.AuthorizePrincipal(request.Context(), principal, workspaceID, identity.WorkspaceRead)
	_, updateErr := h.identity.AuthorizePrincipal(request.Context(), principal, workspaceID, identity.WorkspaceUpdate)
	if readErr != nil && updateErr != nil {
		h.renderError(writer, http.StatusForbidden)
		return
	}
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	var preferences []identity.NotificationPreference
	if readErr == nil {
		preferences, err = h.identity.GetNotificationPreferences(request.Context(), session.UserID, workspaceID)
		if err != nil {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
	}
	workspace := workspaceByID(workspaces, workspaceID)
	if readErr != nil {
		workspace.Locale = ""
	}
	h.renderSettingsPage(writer, request, http.StatusOK, viewmodel.PageData{
		Title: "General workspace settings", NavPage: "general", NavSection: "settings", CSRF: csrf,
		Workspace: workspace, Workspaces: workspaces,
		WorkspaceNotificationPreferences: preferences,
		CanManage:                        updateErr == nil, CanReadWorkspaceSettings: readErr == nil,
		Saved: request.URL.Query().Get("saved") == "1", CatalogEnabled: h.catalogService != nil && readErr == nil,
	}, generalSettingsView)
}

func (h *Handler) generalSettings(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, _, _, ok := h.managementPrincipal(writer, request, workspaceID, identity.WorkspaceUpdate)
	if !ok {
		return
	}
	if err := h.identity.UpdateWorkspaceLocale(request.Context(), principal, request.FormValue("locale"), auditContext(request)); err != nil {
		h.managementError(writer, request, workspaceID, "The selected language is invalid.")
		return
	}
	if _, err := h.identity.AuthorizePrincipal(request.Context(), principal, workspaceID, identity.WorkspaceRead); err != nil {
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	h.redirect(writer, request, "/workspaces/"+workspaceID.String()+"/settings/general?saved=1")
}

func (h *Handler) workspaceNotificationSettings(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, _, _, ok := h.managementPrincipal(writer, request, workspaceID, identity.WorkspaceRead)
	if !ok {
		return
	}
	if err := h.identity.SetWorkspaceNotificationPreference(request.Context(), principal,
		request.FormValue("notification_type"), request.FormValue("enabled") == "true", auditContext(request)); err != nil {
		h.managementError(writer, request, workspaceID, "The notification preference is invalid.")
		return
	}
	h.redirect(writer, request, "/workspaces/"+workspaceID.String()+"/settings/general?saved=1")
}
