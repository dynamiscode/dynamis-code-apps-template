package web

import (
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

func (h *Handler) workspaceCreatorAdministration(w http.ResponseWriter, r *http.Request) {
	session, csrf, ok := h.session(w, r)
	if !ok {
		return
	}
	if !h.identity.IsInstanceAdmin(r.Context(), session.UserID) {
		h.renderError(w, http.StatusForbidden)
		return
	}
	if err := h.identity.RequireInstanceAdminMFA(r.Context(), session.UserID, session.AuthLevel); err != nil {
		if err == identity.ErrMFARequired {
			h.beginMFALogin(w, r, session, "/instance/workspace-allowances")
		} else {
			h.renderError(w, http.StatusInternalServerError)
		}
		return
	}
	message := ""
	var evidenceWorkspace, evidenceUser, evidenceReference string
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			h.renderError(w, http.StatusBadRequest)
			return
		}
		if !h.identity.VerifyCSRF(r.Context(), session.ID, r.FormValue("csrf")) {
			h.renderError(w, http.StatusForbidden)
			return
		}
		userID, err := identity.ParseUserID(r.FormValue("user_id"))
		actor := identity.Principal{UserID: session.UserID, AuthMethod: session.AuthMethod, AuthLevel: session.AuthLevel}
		if r.FormValue("action") == "attest" {
			evidenceWorkspace, evidenceUser, evidenceReference = r.FormValue("workspace_id"), r.FormValue("user_id"), r.FormValue("reference")
			workspaceID, workspaceErr := identity.ParseWorkspaceID(evidenceWorkspace)
			if err == nil && workspaceErr == nil {
				err = h.identity.AttestWorkspaceCreator(r.Context(), actor, workspaceID, userID, evidenceReference, r.FormValue("attest") == "yes", auditContext(r))
			} else {
				err = identity.ErrInvalidCreatorEvidence
			}
			if err != nil {
				message = "creator_admin.evidence_invalid"
			} else {
				message = "creator_admin.evidence_saved"
				evidenceWorkspace, evidenceUser, evidenceReference = "", "", ""
			}
		} else {
			var limit *int64
			raw := strings.TrimSpace(r.FormValue("limit"))
			if raw != "" {
				value, parseErr := strconv.ParseInt(raw, 10, 64)
				if parseErr != nil || value < 0 {
					err = identity.ErrInvalidProfile
				} else {
					limit = &value
				}
			}
			if err == nil {
				err = h.identity.SetWorkspaceCreatorAllowance(r.Context(), actor, userID, limit, auditContext(r))
			}
			if err != nil {
				message = "creator_admin.invalid"
			} else {
				message = "creator_admin.saved"
			}
		}
	}
	accounts, err := h.identity.ListWorkspaceCreatorAccounts(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	page := viewmodel.PageData{Title: h.catalog.Translate(h.pageLocale(w, viewmodel.PageData{}), "creator_admin.title", nil), CSRF: csrf}
	h.renderInvitationComponent(w, r, http.StatusOK, page, func(page viewmodel.PageData) templ.Component {
		return workspaceCreatorAdministrationView(page, accounts, message, evidenceWorkspace, evidenceUser, evidenceReference)
	})
}

func creatorAllowanceValue(limit *int64) string {
	if limit == nil {
		return ""
	}
	return strconv.FormatInt(*limit, 10)
}
