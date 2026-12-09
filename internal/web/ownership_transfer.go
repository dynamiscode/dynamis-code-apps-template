package web

import (
	"errors"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
)

type ownershipPageData struct {
	Page        viewmodel.PageData
	Workspace   identity.WorkspaceSummary
	Pending     *identity.OwnershipTransferRequest
	Target      identity.MemberID
	TargetEmail string
	Mode        string
	AuthMethod  string
	ProofReady  bool
	Message     string
	Notice      bool
}

func ownershipPath(workspaceID identity.WorkspaceID) string {
	return "/workspaces/" + workspaceID.String() + "/ownership"
}

func (h *Handler) ownershipPage(writer http.ResponseWriter, request *http.Request) {
	session, csrf, ok := h.session(writer, request)
	if !ok {
		return
	}
	message := ""
	if request.URL.Query().Get("reauth") == "failed" {
		message = "ownership.reauth_failed"
	}
	h.renderOwnership(writer, request, session, csrf, http.StatusOK, message)
}

func (h *Handler) renderOwnership(writer http.ResponseWriter, request *http.Request, session identity.Session, csrf string, status int, message string) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	workspace := workspaceByID(workspaces, workspaceID)
	if workspace.ID == 0 {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	data := ownershipPageData{
		Page:      viewmodel.PageData{Title: "Ownership transfer", NavPage: "ownership", CSRF: csrf, Workspaces: workspaces},
		Workspace: workspace, AuthMethod: session.AuthMethod, ProofReady: (message == "" || message == "ownership.confirm_required") && cookieValue(request, "ownership_reauth") != "",
		Message: message, Notice: request.URL.Query().Get("notification") == "failed",
	}
	if request.FormValue("leave") == "1" && workspace.Role != identity.Owner {
		data.Mode = "leave"
	} else {
		pending, pendingErr := h.identity.PendingOwnershipTransfer(request.Context(), session.UserID, workspaceID)
		if pendingErr != nil && !errors.Is(pendingErr, identity.ErrNotFound) {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
		if pendingErr == nil {
			data.Pending = &pending
			data.Target = pending.TargetMemberID
			if pending.TargetUserID == session.UserID {
				data.Mode = "accept"
			} else if pending.OwnerUserID == session.UserID {
				data.Mode = "pending"
			}
		} else if workspace.Role == identity.Owner && request.URL.Query().Get("cancelled") == "1" {
			data.Mode = "cancelled"
		} else if workspace.Role == identity.Owner {
			data.Target, _ = identity.ParseMemberID(request.FormValue("member_id"))
			if data.Target != 0 {
				data.Mode = "propose"
			}
		}
		if data.Mode == "propose" || data.Mode == "pending" {
			principal, authErr := h.identity.AuthenticateSessionForWorkspace(request.Context(), cookieValue(request, "session"), workspaceID, identity.OwnershipTransfer)
			if authErr != nil {
				h.renderError(writer, http.StatusForbidden)
				return
			}
			members, listErr := h.identity.ListMembers(request.Context(), principal)
			if listErr != nil {
				h.renderError(writer, http.StatusInternalServerError)
				return
			}
			for _, member := range members {
				if member.ID == data.Target && member.UserID != session.UserID {
					data.TargetEmail = member.Email
					break
				}
			}
			if data.Mode == "propose" && data.TargetEmail == "" {
				data.Mode = ""
			}
		}
	}
	h.localizePage(writer, &data.Page)
	data.Page.Title = data.Page.T("ownership.title")
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(status)
	_ = ownershipPage(data).Render(request.Context(), writer)
}

func (h *Handler) ownershipMutation(writer http.ResponseWriter, request *http.Request) {
	if err := request.ParseForm(); err != nil {
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	session, csrf, ok := h.session(writer, request)
	if !ok {
		return
	}
	if !h.identity.VerifyCSRF(request.Context(), session.ID, request.FormValue("csrf")) {
		h.renderError(writer, http.StatusForbidden)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	secret := cookieValue(request, "session")
	action := request.FormValue("action")
	target, _ := identity.ParseMemberID(request.FormValue("member_id"))
	if action == "reauth" {
		operation := request.FormValue("operation")
		if h.oidc == nil || (operation != "propose" && operation != "accept") {
			h.renderOwnership(writer, request, session, csrf, http.StatusForbidden, "ownership.reauth_failed")
			return
		}
		transaction, loginURL, err := h.oidc.BeginOwnershipReauthentication(request.Context(), h.identity, secret, workspaceID, operation, target)
		if err != nil {
			h.renderOwnership(writer, request, session, csrf, http.StatusForbidden, "ownership.reauth_failed")
			return
		}
		h.clearCookie(writer, "ownership_reauth")
		h.setOIDCCookies(writer, "ownership", transaction)
		context := workspaceID.String() + ":" + operation + ":"
		if operation == "propose" {
			context += target.String()
		}
		h.setCookie(writer, "ownership_context", context, transaction.ExpiresAt, true)
		h.redirectURL(writer, request, loginURL)
		return
	}
	if request.FormValue("confirm") != "yes" {
		h.renderOwnership(writer, request, session, csrf, http.StatusUnprocessableEntity, "ownership.confirm_required")
		return
	}
	var credential identity.OwnershipReauthentication
	if session.AuthMethod == "oidc" {
		credential.OIDCProof = cookieValue(request, "ownership_reauth")
	} else {
		credential.Password = request.FormValue("password")
	}
	var err error
	switch action {
	case "propose":
		err = h.identity.ProposeOwnershipTransfer(request.Context(), secret, workspaceID, target, credential, auditContext(request))
	case "accept":
		err = h.identity.AcceptOwnershipTransfer(request.Context(), secret, workspaceID, credential, auditContext(request))
	case "cancel":
		err = h.identity.CancelOwnershipTransfer(request.Context(), secret, workspaceID, auditContext(request))
	case "leave":
		err = h.identity.LeaveWorkspace(request.Context(), secret, workspaceID, auditContext(request))
	default:
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	h.clearCookie(writer, "ownership_reauth")
	notificationFailed := errors.Is(err, identity.ErrOwnershipNotification) || errors.Is(err, identity.ErrMembershipNotification)
	if err != nil && !notificationFailed {
		if errors.Is(err, identity.ErrMFARequired) {
			returnTo := ownershipPath(workspaceID)
			if action == "propose" && target != 0 {
				returnTo += "?member_id=" + target.String()
			}
			h.beginMFALogin(writer, request, session, returnTo)
			return
		}
		message := "ownership.failed"
		if action == "leave" {
			message = "ownership.leave_failed"
		}
		if errors.Is(err, identity.ErrInvalidCredentials) {
			message = "ownership.reauth_failed"
		}
		h.renderOwnership(writer, request, session, csrf, http.StatusConflict, message)
		return
	}
	if action == "leave" || action == "accept" {
		path := "/?membership=left"
		if action == "accept" {
			path = "/?ownership=accepted"
		}
		if notificationFailed {
			path += "&notification=failed"
		}
		h.redirect(writer, request, path)
		return
	}
	path := ownershipPath(workspaceID)
	if action == "cancel" {
		path += "?cancelled=1"
	}
	if notificationFailed {
		if strings.Contains(path, "?") {
			path += "&notification=failed"
		} else {
			path += "?notification=failed"
		}
	}
	h.redirect(writer, request, path)
}

func ownershipReturnPath(value string) (string, bool) {
	parts := strings.Split(value, ":")
	if len(parts) != 3 {
		return "", false
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(parts[0])
	if workspaceID == 0 {
		return "", false
	}
	path := ownershipPath(workspaceID)
	switch parts[1] {
	case "accept":
		return path, parts[2] == ""
	case "propose":
		target, err := identity.ParseMemberID(parts[2])
		if err != nil || target == 0 {
			return "", false
		}
		return path + "?member_id=" + target.String(), true
	default:
		return "", false
	}
}
