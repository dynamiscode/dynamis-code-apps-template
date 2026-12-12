package oidcflow

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type Handler struct {
	identity *identity.Service
	registry *identity.OIDCRegistry
}

func New(identityService *identity.Service, registry *identity.OIDCRegistry) *Handler {
	return &Handler{identity: identityService, registry: registry}
}

func (h *Handler) Begin(w http.ResponseWriter, r *http.Request) {
	if h.registry == nil {
		http.NotFound(w, r)
		return
	}
	browser := cookie(r, "oidc_browser")
	if browser == "" {
		var err error
		browser, err = id.New()
		if err != nil {
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		setCookie(w, "oidc_browser", browser, time.Now().Add(10*time.Minute))
	}
	transaction, target, err := h.registry.Begin(r.Context(), h.identity, r.PathValue("providerId"), browser)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	setCookie(w, "oidc_flow", "login", transaction.ExpiresAt)
	setCookie(w, "oidc_state", transaction.State, transaction.ExpiresAt)
	setCookie(w, "oidc_verifier", transaction.PKCEVerifier, transaction.ExpiresAt)
	setCookie(w, "oidc_nonce", transaction.Nonce, transaction.ExpiresAt)
	redirect(w, r, target, http.StatusFound)
}

func (h *Handler) Callback(w http.ResponseWriter, r *http.Request) {
	if h.registry == nil {
		http.NotFound(w, r)
		return
	}
	flow := cookie(r, "oidc_flow")
	browser := cookie(r, "oidc_browser")
	if flow == "link" || flow == "ownership" {
		session, err := h.identity.AuthenticateSession(r.Context(), cookie(r, "session"))
		if err != nil || (flow == "ownership" && session.OIDCProviderID != r.PathValue("providerId")) {
			unauthorized(w)
			return
		}
		browser = session.ID
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(query["state"]) > 1 || len(query["code"]) > 1 || len(query["error"]) > 1 || (len(query["code"]) > 0 && len(query["error"]) > 0) {
		unauthorized(w)
		return
	}
	state, stateCookie := query.Get("state"), cookie(r, "oidc_state")
	verifier, nonce, code := cookie(r, "oidc_verifier"), cookie(r, "oidc_nonce"), query.Get("code")
	valid := (flow == "login" || flow == "link" || flow == "ownership") && browser != "" && stateCookie != "" && state != "" && subtle.ConstantTimeCompare([]byte(stateCookie), []byte(state)) == 1 && verifier != "" && nonce != ""
	denied := valid && flow == "ownership" && code == "" && query.Get("error") == "access_denied"
	if !valid || (code == "" && !denied) {
		unauthorized(w)
		return
	}
	if flow == "ownership" {
		clearOIDC(w)
		clearCookie(w, "ownership_context")
		target, valid := ownershipReturnPath(cookie(r, "ownership_context"))
		if !valid {
			unauthorized(w)
			return
		}
		var proof string
		if denied {
			workspace, operation, member, cancelErr := h.registry.CancelOwnershipReauthentication(r.Context(), h.identity, cookie(r, "session"), state, verifier, nonce)
			context := workspace.String() + ":" + operation + ":"
			if operation == "propose" {
				context += member.String()
			}
			if cancelErr != nil || context != cookie(r, "ownership_context") {
				unauthorized(w)
				return
			}
			err = errors.New("authorization denied")
		} else {
			proof, err = h.registry.CompleteOwnershipReauthentication(r.Context(), h.identity, cookie(r, "session"), state, verifier, nonce, code)
		}
		if err != nil {
			separator := "?"
			if strings.Contains(target, "?") {
				separator = "&"
			}
			redirect(w, r, target+separator+"reauth=failed", http.StatusSeeOther)
			return
		}
		setCookie(w, "ownership_reauth", proof, time.Now().Add(2*time.Minute))
		redirect(w, r, target, http.StatusSeeOther)
		return
	}
	redirectURI, ok := h.registry.RedirectURL(r.PathValue("providerId"))
	if !ok {
		unauthorized(w)
		return
	}
	completion, err := h.registry.CompleteFlow(r.Context(), h.identity, r.PathValue("providerId"), browser, state, verifier, nonce, redirectURI, code)
	if err != nil {
		clearOIDC(w)
		unauthorized(w)
		return
	}
	clearOIDC(w)
	if completion.Purpose == identity.OIDCPurposeLink {
		session, err := h.identity.AuthenticateSession(r.Context(), cookie(r, "session"))
		if err != nil || session.UserID != completion.UserID {
			unauthorized(w)
			return
		}
		if err := h.identity.LinkOIDCIdentity(r.Context(), identity.Principal{UserID: session.UserID, AuthMethod: session.AuthMethod}, completion.Claims, true, audit(r)); err != nil {
			unauthorized(w)
			return
		}
		redirect(w, r, "/security", http.StatusSeeOther)
		return
	}
	userID, err := h.identity.AuthenticateOIDC(r.Context(), completion.Claims, audit(r))
	if err != nil {
		unauthorized(w)
		return
	}
	mfa, err := h.identity.MFAEnrolled(r.Context(), userID)
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	target := h.returnTo(r)
	if mfa {
		challenge, err := h.identity.BeginMFALoginWithMethod(r.Context(), userID, "oidc", completion.Claims.ProviderID, audit(r))
		if err != nil {
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		setCookie(w, "mfa_challenge", challenge.Token, challenge.ExpiresAt)
		setCookie(w, "mfa_return_to", target, challenge.ExpiresAt)
		clearCookie(w, "oidc_browser")
		redirect(w, r, "/mfa", http.StatusSeeOther)
		return
	}
	session, err := h.identity.CreateSession(r.Context(), userID, "oidc", completion.Claims.ProviderID, 0, audit(r))
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	setCookie(w, "session", session.Secret, session.ExpiresAt)
	setCookie(w, "csrf", session.CSRFSecret, session.ExpiresAt)
	clearCookie(w, "oidc_browser")
	redirect(w, r, target, http.StatusSeeOther)
}

func (h *Handler) returnTo(r *http.Request) string {
	invitation, err := h.identity.InvitationForReturn(r.Context(), cookie(r, "invitation_handoff"), cookie(r, "invitation_handoff_binding"))
	if err == nil && invitation.Status(time.Now()) == identity.InvitationPending {
		return "/invitations/continue"
	}
	if h.identity.ManagedWorkspaceInvitationReturnActive(r.Context(), cookie(r, "managed_invitation_handoff"), cookie(r, "managed_invitation_binding")) {
		return "/managed-invitations/continue"
	}
	return "/"
}

func ownershipReturnPath(value string) (string, bool) {
	parts := strings.Split(value, ":")
	if len(parts) != 3 {
		return "", false
	}
	workspace := identity.ParseWorkspaceIDOrZero(parts[0])
	if workspace == 0 {
		return "", false
	}
	path := "/workspaces/" + workspace.String() + "/ownership"
	switch parts[1] {
	case "accept":
		return path, parts[2] == ""
	case "propose":
		member, err := identity.ParseMemberID(parts[2])
		if err != nil || member == 0 {
			return "", false
		}
		return path + "?member_id=" + member.String(), true
	default:
		return "", false
	}
}

func cookie(r *http.Request, name string) string {
	value, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return value.Value
}
func setCookie(w http.ResponseWriter, name, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", Expires: expires, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
}
func clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: name, Path: "/", MaxAge: -1, Expires: time.Unix(1, 0), HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
}
func clearOIDC(w http.ResponseWriter) {
	for _, name := range []string{"oidc_flow", "oidc_browser", "oidc_state", "oidc_verifier", "oidc_nonce"} {
		clearCookie(w, name)
	}
}
func redirect(w http.ResponseWriter, r *http.Request, target string, status int) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	http.Redirect(w, r, target, status)
}
func unauthorized(w http.ResponseWriter) {
	http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
}
func audit(r *http.Request) identity.AuditContext {
	return identity.AuditContext{RequestID: r.Header.Get("X-Request-ID"), SourceAddress: r.RemoteAddr}
}
