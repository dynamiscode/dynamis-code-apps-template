package web

import (
	"context"
	"errors"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
	"net/http"
	"strings"
	"time"
)

const (
	invitationContinuePath  = "/invitations/continue"
	invitationLoginLocation = "/login?return_to=%2Finvitations%2Fcontinue"
)

func invitationAdmissionErrorKey(err error, fallback string) string {
	switch {
	case errors.Is(err, identity.ErrManagedMembershipCapacity):
		return "managed.membership_capacity_reached"
	case errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain):
		return "managed.capacity_unknown"
	case errors.Is(err, identity.ErrManagedWorkspaceAdmissionRetry):
		return "managed.admission_retry"
	default:
		return fallback
	}
}

func (h *Handler) registerInvitationProofRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /invitations/{secret}/verify", h.serveInvitation(h.invitationProofPage))
	mux.HandleFunc("POST /invitations/{secret}/verify", h.serveInvitation(h.invitationProofPost))
}

func (h *Handler) invitationReturnActive(request *http.Request) bool {
	_, err := h.invitationForContinue(request)
	return err == nil
}

func (h *Handler) invitationLoginReturnTo(request *http.Request, candidate string) string {
	if candidate == invitationContinuePath && h.invitationReturnActive(request) {
		return invitationContinuePath
	}
	if candidate == managedInvitationContinuePath && h.managedInvitationActive(request) {
		return managedInvitationContinuePath
	}
	if strings.HasPrefix(candidate, "/invitations/") || strings.HasPrefix(candidate, "/managed-invitations/") {
		return "/"
	}
	return safeReturnTo(candidate)
}

func (h *Handler) renderInvitationComponent(
	writer http.ResponseWriter,
	request *http.Request,
	status int,
	data viewmodel.PageData,
	component func(viewmodel.PageData) templ.Component,
) {
	data.FilesEnabled = h.filesEnabled
	data.ClientsEnabled = h.clientsEnabled
	data.SingleWorkspace = h.workspaceMode == config.WorkspaceModeSingle
	h.localizePage(writer, &data)
	setInvitationSecurityHeaders(writer)
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.WriteHeader(status)
	_ = component(data).Render(request.Context(), writer)
}

func setInvitationSecurityHeaders(writer http.ResponseWriter) {
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.Header().Set("Referrer-Policy", "no-referrer")
	writer.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
}

func (h *Handler) invitationSignIn(request *http.Request) invitationOutput {
	if err := request.ParseForm(); err != nil {
		return invitationOutput{status: http.StatusBadRequest}
	}
	csrf := request.FormValue("csrf")
	session, sessionErr := h.identity.AuthenticateSession(request.Context(), cookieValue(request, "session"))
	if sessionErr == nil {
		if !h.identity.VerifyCSRF(request.Context(), session.ID, csrf) {
			return invitationOutput{status: http.StatusForbidden}
		}
	} else if !sameValue(cookieValue(request, "invitation_csrf"), csrf) {
		return invitationOutput{status: http.StatusForbidden}
	}
	handoff, err := h.identity.BeginInvitationReturn(request.Context(), request.PathValue("secret"))
	if err != nil {
		return h.invitationPageResult(request, http.StatusNotFound, "invitations.unavailable")
	}
	return invitationOutput{kind: invitationHandoff, handoff: handoff, clearCSRF: sessionErr != nil}
}

func (h *Handler) invitationForContinue(request *http.Request) (identity.Invitation, error) {
	invitation, err := h.identity.InvitationForReturn(
		request.Context(), cookieValue(request, "invitation_handoff"),
		cookieValue(request, "invitation_handoff_binding"),
	)
	if err != nil || invitation.Status(time.Now()) != identity.InvitationPending {
		return identity.Invitation{}, identity.ErrInvalidInvitation
	}
	return invitation, nil
}

func (h *Handler) invitationContinuePage(request *http.Request) invitationOutput {
	invitation, err := h.invitationForContinue(request)
	if err != nil {
		return invitationOutput{kind: invitationContinueMarkup, status: http.StatusNotFound, data: viewmodel.PageData{Title: "Workspace invitation", ErrorKey: "invitations.unavailable"}}
	}
	session, err := h.identity.AuthenticateSession(request.Context(), cookieValue(request, "session"))
	csrf := cookieValue(request, "csrf")
	if err != nil || csrf == "" || !h.identity.VerifyCSRF(request.Context(), session.ID, csrf) {
		return invitationOutput{kind: invitationLogin}
	}
	return invitationOutput{kind: invitationContinueMarkup, status: http.StatusOK, data: viewmodel.PageData{
		Title: "Workspace invitation", CSRF: csrf, Invitation: invitation,
		InvitationAuthenticated: true,
	}}
}

func (h *Handler) invitationContinuePost(request *http.Request) invitationOutput {
	if err := request.ParseForm(); err != nil {
		return invitationOutput{status: http.StatusBadRequest}
	}
	token := cookieValue(request, "invitation_handoff")
	binding := cookieValue(request, "invitation_handoff_binding")
	invitation, err := h.invitationForContinue(request)
	if err != nil {
		return invitationOutput{kind: invitationContinueMarkup, status: http.StatusNotFound, data: viewmodel.PageData{Title: "Workspace invitation", ErrorKey: "invitations.unavailable"}}
	}
	session, err := h.identity.AuthenticateSession(request.Context(), cookieValue(request, "session"))
	if err != nil {
		return invitationOutput{kind: invitationLogin}
	}
	if !h.identity.VerifyCSRF(request.Context(), session.ID, request.FormValue("csrf")) {
		return invitationOutput{status: http.StatusForbidden}
	}
	workspaceID, err := h.identity.AcceptInvitationReturn(
		request.Context(), token, binding, session.UserID, auditContext(request),
	)
	if errors.Is(err, identity.ErrMembershipNotification) {
		return invitationOutput{kind: invitationNotice, target: h.invitationDestination(request.Context(), cookieValue(request, "session"), workspaceID)}
	}
	if err != nil {
		if _, lookupErr := h.invitationForContinue(request); lookupErr != nil {
			return invitationOutput{kind: invitationContinueMarkup, status: http.StatusNotFound, data: viewmodel.PageData{Title: "Workspace invitation", ErrorKey: "invitations.unavailable"}}
		}
		return invitationOutput{kind: invitationContinueMarkup, status: http.StatusUnprocessableEntity, data: viewmodel.PageData{
			Title: "Workspace invitation", CSRF: cookieValue(request, "csrf"),
			Invitation: invitation, InvitationAuthenticated: true,
			ErrorKey: invitationAdmissionErrorKey(err, "invitations.accept_failed"),
		}}
	}
	return invitationOutput{kind: invitationAccepted, target: h.invitationDestination(request.Context(), cookieValue(request, "session"), workspaceID)}
}

func (h *Handler) invitationProofPage(request *http.Request) invitationOutput {
	return h.invitationProofResult(request, http.StatusOK, "")
}

func (h *Handler) invitationProofResult(request *http.Request, status int, errorKey string) invitationOutput {
	proof := request.PathValue("secret")
	invitation, err := h.identity.InvitationForEmailVerification(request.Context(), proof)
	if err != nil {
		return invitationOutput{kind: invitationProofMarkup, status: http.StatusNotFound, data: viewmodel.PageData{Title: "Workspace invitation", ErrorKey: "invitations.unavailable"}}
	}
	csrf := cookieValue(request, "invitation_csrf")
	newCSRF := ""
	if csrf == "" {
		csrf, err = id.New()
		if err != nil {
			return invitationOutput{status: http.StatusInternalServerError}
		}
		newCSRF = csrf
	}
	return invitationOutput{kind: invitationProofMarkup, status: status, newCSRF: newCSRF, data: viewmodel.PageData{
		Title: "Workspace invitation", Invitation: invitation, InvitationSecret: proof, CSRF: csrf, ErrorKey: errorKey,
	}}
}

func (h *Handler) invitationProofPost(request *http.Request) invitationOutput {
	if err := request.ParseForm(); err != nil {
		return invitationOutput{status: http.StatusBadRequest}
	}
	if !sameValue(cookieValue(request, "invitation_csrf"), request.FormValue("csrf")) {
		return invitationOutput{status: http.StatusForbidden}
	}
	userID, workspaceID, err := h.identity.CreateInvitedLocalUser(request.Context(), request.PathValue("secret"), request.FormValue("password"), auditContext(request))
	notificationFailed := errors.Is(err, identity.ErrMembershipNotification)
	if err != nil && !notificationFailed {
		return h.invitationProofResult(request, http.StatusUnprocessableEntity, invitationAdmissionErrorKey(err, "invitations.registration_failed"))
	}
	session, err := h.identity.CreateSession(request.Context(), userID, "local", "", 0, auditContext(request))
	if err != nil {
		return invitationOutput{status: http.StatusInternalServerError}
	}
	if notificationFailed {
		return invitationOutput{kind: invitationNotice, session: session, target: h.invitationDestination(request.Context(), session.Secret, workspaceID)}
	}
	return invitationOutput{kind: invitationRegistered, session: session, target: h.invitationDestination(request.Context(), session.Secret, workspaceID)}
}

func (h *Handler) invitationDestination(ctx context.Context, sessionSecret string, workspaceID identity.WorkspaceID) string {
	principal, err := h.identity.AuthenticateSessionForWorkspace(ctx, sessionSecret, workspaceID, "")
	if err != nil {
		return "/"
	}
	paths := h.workspaceNavigationPaths(ctx, principal, workspaceID)
	for _, key := range []string{"home", "clients", "engagements", "stages", "catalog", "scheduling", "transactions", "files", "settings"} {
		if paths[key] != "" {
			return paths[key]
		}
	}
	return "/"
}
