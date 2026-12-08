package web

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

const managedInvitationContinuePath = "/managed-invitations/continue"

func (h *Handler) managedWorkspacePage(w http.ResponseWriter, r *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, session, csrf, ok := h.workspaceSession(w, r, workspaceID, "invitations:read")
	if !ok {
		return
	}
	if principal.Role != identity.Owner && principal.Role != identity.Admin {
		h.renderError(w, http.StatusForbidden)
		return
	}
	data := managedWorkspaceViewData{ModeEnabled: h.workspaceCreationEnabled()}
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil || !h.identity.VerifyCSRF(r.Context(), session.ID, r.FormValue("csrf")) {
			h.renderError(w, http.StatusForbidden)
			return
		}
		data.Email = r.FormValue("email")
		data.Grants = managedGrantsFromForm(r)
		switch r.FormValue("action") {
		case "review":
			data.Step = "review"
		case "edit":
			data.Step = ""
		case "send":
			inv, err := h.identity.CreateManagedWorkspaceInvitation(r.Context(), principal, data.Email, data.Grants, auditContext(r))
			if err != nil {
				data.Warning = h.catalog.Translate(h.pageLocale(w, viewmodel.PageData{}), "managed.send_failed", nil)
				data.Step = "review"
			} else {
				data.Link = accountURL(h.publicURL, "/managed-invitations/", inv.Secret)
				data.Warning = h.deliverManagedWorkspaceInvitation(r, workspaceID, inv.Email, data.Link, inv.Secret)
				if err := h.identity.RecordManagedWorkspaceInvitationDelivery(r.Context(), principal, inv.ID, inv.Secret, data.Warning != "", auditContext(r)); err != nil {
					h.logger.ErrorContext(r.Context(), "record managed invitation delivery", "error", err)
				}
				data.Email = ""
				data.Grants = identity.ManagementGrants{}
			}
		case "resend", "revoke", "check_delivery":
			invitationID, err := id.DecodeKey(id.TypeManagedWorkspaceInvitation, r.FormValue("invitation_id"))
			if err != nil {
				h.renderError(w, http.StatusBadRequest)
				return
			}
			if r.FormValue("action") == "check_delivery" {
				reference, email, err := h.identity.ManagedInvitationDeliveryLookup(r.Context(), principal, invitationID)
				if err != nil {
					data.Warning = h.catalog.Translate(h.pageLocale(w, viewmodel.PageData{}), "managed.action_failed", nil)
					break
				}
				tracker, supported, err := appmail.ResolveSubmissionTracker(r.Context(), h.mailer, workspaceID.String())
				if err != nil || !supported {
					data.Warning = h.catalog.Translate(h.pageLocale(w, viewmodel.PageData{}), "managed.delivery_unconfirmed", nil)
					break
				}
				accepted, err := tracker.SubmissionAccepted(r.Context(), email, reference)
				if err != nil || !accepted {
					data.Warning = h.catalog.Translate(h.pageLocale(w, viewmodel.PageData{}), "managed.delivery_unconfirmed", nil)
					break
				}
				if err := h.identity.ConfirmManagedInvitationSubmitted(r.Context(), principal, invitationID, reference, auditContext(r)); err != nil {
					data.Warning = h.catalog.Translate(h.pageLocale(w, viewmodel.PageData{}), "managed.action_failed", nil)
				} else {
					data.Notice = h.catalog.Translate(h.pageLocale(w, viewmodel.PageData{}), "managed.delivery_confirmed", nil)
				}
				break
			}
			if r.FormValue("action") == "revoke" {
				if r.FormValue("confirm_revoke") != "yes" {
					data.Warning = h.catalog.Translate(h.pageLocale(w, viewmodel.PageData{}), "managed.revoke_confirm", nil)
				} else if err := h.identity.RevokeManagedWorkspaceInvitation(r.Context(), principal, invitationID, auditContext(r)); err != nil {
					data.Warning = h.catalog.Translate(h.pageLocale(w, viewmodel.PageData{}), "managed.action_failed", nil)
				}
			} else {
				invitations, listErr := h.identity.ListManagedWorkspaceInvitations(r.Context(), principal)
				var email string
				for _, invitation := range invitations {
					if invitation.ID == invitationID {
						email = invitation.Email
						break
					}
				}
				if listErr != nil || email == "" {
					data.Warning = h.catalog.Translate(h.pageLocale(w, viewmodel.PageData{}), "managed.action_failed", nil)
				} else {
					secret, err := h.identity.ResendManagedWorkspaceInvitation(r.Context(), principal, invitationID, auditContext(r))
					if err != nil {
						data.Warning = h.catalog.Translate(h.pageLocale(w, viewmodel.PageData{}), "managed.action_failed", nil)
					} else {
						data.Link = accountURL(h.publicURL, "/managed-invitations/", secret)
						data.Warning = h.deliverManagedWorkspaceInvitation(r, workspaceID, email, data.Link, secret)
						if err := h.identity.RecordManagedWorkspaceInvitationDelivery(r.Context(), principal, invitationID, secret, data.Warning != "", auditContext(r)); err != nil {
							h.logger.ErrorContext(r.Context(), "record managed invitation delivery", "error", err)
						}
					}
				}
			}
		default:
			h.renderError(w, http.StatusBadRequest)
			return
		}
	}
	var err error
	data.Workspaces, err = h.identity.ListManagedWorkspaces(r.Context(), principal)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	data.Invitations, err = h.identity.ListManagedWorkspaceInvitations(r.Context(), principal)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	data.Descendants, err = h.identity.ListManagedWorkspaceDescendants(r.Context(), principal)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	page := viewmodel.PageData{Title: "Managed workspaces", NavPage: "managed-workspaces", NavSection: "settings", CSRF: csrf, Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces}
	h.renderInvitationComponent(w, r, http.StatusOK, page, func(page viewmodel.PageData) templ.Component {
		data.Page = page
		return managedWorkspaceManagement(data)
	})
}

func managedGrantsFromForm(r *http.Request) identity.ManagementGrants {
	return identity.ManagementGrants{
		Limits:      identity.ManagementRight{Exercise: r.FormValue("limits_exercise") == "yes", Delegate: r.FormValue("limits_delegate") == "yes"},
		Features:    identity.ManagementRight{Exercise: r.FormValue("features_exercise") == "yes", Delegate: r.FormValue("features_delegate") == "yes"},
		Connections: identity.ManagementRight{Exercise: r.FormValue("connections_exercise") == "yes", Delegate: r.FormValue("connections_delegate") == "yes"},
	}
}

func (h *Handler) deliverManagedWorkspaceInvitation(r *http.Request, workspaceID identity.WorkspaceID, recipient, link, secret string) string {
	workspaceLocale, _ := h.identity.GetWorkspaceLocale(r.Context(), workspaceID)
	locale, ok := i18n.ParseLocale(workspaceLocale)
	if !ok {
		locale = i18n.English
	}
	if strings.TrimSpace(h.publicURL) == "" {
		return h.catalog.Translate(locale, "managed.public_url_required", nil)
	}
	subject := h.catalog.Translate(locale, "managed.email_subject", nil)
	body := h.catalog.Translate(locale, "managed.email_body", map[string]any{"link": link})
	tracker, supported, err := appmail.ResolveSubmissionTracker(r.Context(), h.mailer, workspaceID.String())
	if err == nil && supported {
		err = tracker.SendTracked(r.Context(), recipient, subject, body, identity.ManagedInvitationDeliveryReference(secret))
	} else if err == nil {
		err = appmail.SendFor(r.Context(), h.mailer, workspaceID.String(), recipient, subject, body)
	}
	if err != nil {
		return h.catalog.Translate(locale, "managed.delivery_failed", nil)
	}
	return ""
}

func (h *Handler) managedInvitationStart(w http.ResponseWriter, r *http.Request) {
	setInvitationSecurityHeaders(w)
	handoff, err := h.identity.BeginManagedWorkspaceInvitationReturn(r.Context(), r.PathValue("secret"))
	if err != nil {
		h.managedInvitationUnavailable(w, r)
		return
	}
	h.setCookie(w, "managed_invitation_handoff", handoff.Token, handoff.ExpiresAt, true)
	h.setCookie(w, "managed_invitation_binding", handoff.Binding, handoff.ExpiresAt, true)
	h.redirect(w, r, managedInvitationContinuePath)
}

func (h *Handler) managedInvitationActive(r *http.Request) bool {
	return h.identity.ManagedWorkspaceInvitationReturnActive(r.Context(), cookieValue(r, "managed_invitation_handoff"), cookieValue(r, "managed_invitation_binding"))
}

func (h *Handler) managedInvitationUnavailable(w http.ResponseWriter, r *http.Request) {
	page := viewmodel.PageData{Title: "Workspace invitation", Error: h.catalog.Translate(h.pageLocale(w, viewmodel.PageData{}), "managed.unavailable", nil)}
	h.renderInvitationComponent(w, r, http.StatusNotFound, page, func(page viewmodel.PageData) templ.Component { return managedWorkspaceUnavailable(page) })
}

func (h *Handler) managedInvitationContinue(w http.ResponseWriter, r *http.Request) {
	setInvitationSecurityHeaders(w)
	if !h.managedInvitationActive(r) {
		h.managedInvitationUnavailable(w, r)
		return
	}
	token, binding := cookieValue(r, "managed_invitation_handoff"), cookieValue(r, "managed_invitation_binding")
	session, sessionErr := h.identity.AuthenticateSession(r.Context(), cookieValue(r, "session"))
	csrf := cookieValue(r, "csrf")
	if sessionErr != nil {
		csrf = cookieValue(r, "managed_invitation_csrf")
		if csrf == "" {
			var err error
			csrf, err = id.New()
			if err != nil {
				h.renderError(w, http.StatusInternalServerError)
				return
			}
			h.setCookie(w, "managed_invitation_csrf", csrf, time.Now().Add(time.Hour), true)
		}
	}
	offer, offerErr := h.identity.ManagedWorkspaceInvitationOffer(r.Context(), cookieValue(r, "session"), token, binding)
	page := viewmodel.PageData{Title: "Workspace invitation", CSRF: csrf, InvitationAuthenticated: sessionErr == nil}
	name, selectedLocale := "", ""
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			h.renderError(w, http.StatusBadRequest)
			return
		}
		validCSRF := sessionErr == nil && h.identity.VerifyCSRF(r.Context(), session.ID, r.FormValue("csrf"))
		if sessionErr != nil {
			validCSRF = sameValue(csrf, r.FormValue("csrf"))
		}
		if !validCSRF {
			h.renderError(w, http.StatusForbidden)
			return
		}
		name = r.FormValue("name")
		selectedLocale = r.FormValue("locale")
		switch r.FormValue("action") {
		case "register":
			var verification identity.NewEmailVerification
			var err error
			if strings.TrimSpace(h.publicURL) == "" || !appmail.Enabled(h.mailer) {
				err = appmail.ErrNotConfigured
			} else {
				verification, err = h.identity.BeginManagedWorkspaceEmailVerification(r.Context(), token, binding)
			}
			if err == nil {
				link := accountURL(h.publicURL, "/managed-invitations/verify/", verification.Secret)
				locale := h.pageLocale(w, page)
				err = h.mailer.Send(r.Context(), verification.Email, h.catalog.Translate(locale, "email.verification_subject", nil), h.catalog.Translate(locale, "email.verification_body", map[string]any{"link": link}))
			}
			if err != nil {
				page.Error = h.catalog.Translate(h.pageLocale(w, page), "managed.verification_delivery_failed", nil)
			} else {
				page.Saved = true
			}
		case "accept", "decline":
			if offerErr != nil {
				h.managedInvitationUnavailable(w, r)
				return
			}
			var actionErr error
			if r.FormValue("action") == "decline" {
				actionErr = h.identity.DeclineManagedWorkspaceInvitation(r.Context(), cookieValue(r, "session"), token, binding, auditContext(r))
				if actionErr == nil {
					h.redirect(w, r, "/")
					return
				}
			} else {
				var workspaceID identity.WorkspaceID
				workspaceID, actionErr = h.identity.AcceptManagedWorkspaceInvitation(r.Context(), cookieValue(r, "session"), token, binding, identity.WorkspaceCreateInput{Name: name, Locale: selectedLocale}, auditContext(r))
				if actionErr == nil {
					h.redirect(w, r, h.invitationDestination(r.Context(), cookieValue(r, "session"), workspaceID))
					return
				}
				if errors.Is(actionErr, identity.ErrMFARequired) {
					h.beginMFALogin(w, r, session, managedInvitationContinuePath)
					return
				}
			}
			errorKey := "managed.accept_failed"
			var allowance *identity.WorkspaceCreatorAllowanceError
			var values map[string]any
			switch {
			case errors.As(actionErr, &allowance):
				errorKey = "managed.allowance_reached"
				values = map[string]any{"count": allowance.Count, "limit": allowance.Limit}
			case errors.Is(actionErr, identity.ErrWorkspaceCreatorUnknown):
				errorKey = "managed.attribution_unknown"
			case errors.Is(actionErr, identity.ErrManagedWorkspaceCountCapacity):
				errorKey = "managed.workspace_capacity_reached"
			case errors.Is(actionErr, identity.ErrManagedMembershipCapacity):
				errorKey = "managed.membership_capacity_reached"
			case errors.Is(actionErr, identity.ErrManagedWorkspaceCapacityUncertain):
				errorKey = "managed.capacity_unknown"
			case errors.Is(actionErr, identity.ErrForbidden):
				errorKey = "managed.authority_changed"
			case errors.Is(actionErr, identity.ErrWorkspaceCreationDisabled):
				errorKey = "managed.single_mode"
			}
			page.Error = h.catalog.Translate(h.pageLocale(w, page), errorKey, values)
		default:
			h.renderError(w, http.StatusBadRequest)
			return
		}
	}
	h.renderInvitationComponent(w, r, http.StatusOK, page, func(page viewmodel.PageData) templ.Component {
		return managedWorkspaceRecipient(page, offer, offerErr == nil, h.workspaceCreationEnabled(), name, selectedLocale)
	})
}

func (h *Handler) managedInvitationVerification(w http.ResponseWriter, r *http.Request) {
	setInvitationSecurityHeaders(w)
	csrf := cookieValue(r, "managed_registration_csrf")
	if csrf == "" {
		var err error
		csrf, err = id.New()
		if err != nil {
			h.renderError(w, http.StatusInternalServerError)
			return
		}
		h.setCookie(w, "managed_registration_csrf", csrf, time.Now().Add(time.Hour), true)
	}
	page := viewmodel.PageData{Title: "Create account", CSRF: csrf}
	proof := r.PathValue("secret")
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil || !sameValue(csrf, r.FormValue("csrf")) {
			h.renderError(w, http.StatusForbidden)
			return
		}
		userID, handoff, err := h.identity.RegisterManagedWorkspaceInvitee(r.Context(), proof, r.FormValue("password"))
		if err == nil {
			h.setCookie(w, "managed_invitation_handoff", handoff.Token, handoff.ExpiresAt, true)
			h.setCookie(w, "managed_invitation_binding", handoff.Binding, handoff.ExpiresAt, true)
			h.clearCookie(w, "managed_registration_csrf")
			session, sessionErr := h.identity.CreateSession(r.Context(), userID, "local", "", 0, auditContext(r))
			if sessionErr == nil {
				h.setCookie(w, "session", session.Secret, session.ExpiresAt, true)
				h.setCookie(w, "csrf", session.CSRFSecret, session.ExpiresAt, true)
				h.redirect(w, r, managedInvitationContinuePath)
				return
			}
			h.redirect(w, r, "/login?return_to=%2Fmanaged-invitations%2Fcontinue")
			return
		}
		page.Error = h.catalog.Translate(h.pageLocale(w, page), "managed.registration_failed", nil)
	}
	h.renderInvitationComponent(w, r, http.StatusOK, page, func(page viewmodel.PageData) templ.Component {
		return managedWorkspaceRegister(page, url.PathEscape(strings.TrimSpace(proof)))
	})
}
