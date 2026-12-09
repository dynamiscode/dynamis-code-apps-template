package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

type creatorAllowanceReview struct {
	Account identity.WorkspaceCreatorAccount
	Limit   int64
}

type creatorAllowanceDraft struct {
	UserID identity.UserID
	Limit  string
}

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
	accounts, err := h.identity.ListWorkspaceCreatorAccounts(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	incomplete, err := h.identity.WorkspaceCreatorAttributionIncomplete(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	var review *creatorAllowanceReview
	var draft *creatorAllowanceDraft
	message := ""
	var evidenceWorkspace, evidenceUser, evidenceReference string
	refresh := false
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
		if err != nil {
			err = identity.ErrNotFound
		}
		actor := identity.Principal{UserID: session.UserID, AuthMethod: session.AuthMethod, AuthLevel: session.AuthLevel}
		if r.FormValue("action") == "attest" {
			evidenceWorkspace, evidenceUser, evidenceReference = r.FormValue("workspace_id"), r.FormValue("user_id"), r.FormValue("reference")
			workspaceID, workspaceErr := identity.ParseWorkspaceID(evidenceWorkspace)
			if err == nil && workspaceErr == nil {
				err = h.identity.AttestWorkspaceCreator(r.Context(), actor, workspaceID, userID, evidenceReference, r.FormValue("attest") == "yes", auditContext(r))
			} else {
				err = identity.ErrInvalidCreatorEvidence
			}
			switch {
			case errors.Is(err, identity.ErrForbidden):
				h.renderError(w, http.StatusForbidden)
				return
			case errors.Is(err, identity.ErrInvalidCreatorEvidence), errors.Is(err, identity.ErrNotFound):
				message = "creator_admin.evidence_invalid"
			case err != nil:
				message = "ui.request_failed"
			default:
				message = "creator_admin.evidence_saved"
				evidenceWorkspace, evidenceUser, evidenceReference = "", "", ""
				refresh = true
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
			var account *identity.WorkspaceCreatorAccount
			for i := range accounts {
				if accounts[i].UserID == userID {
					account = &accounts[i]
					break
				}
			}
			if account == nil {
				err = identity.ErrNotFound
			}
			if err == nil && limit != nil {
				expected := identity.WorkspaceCreatorReview{Count: account.Count, Incomplete: incomplete}
				confirmed := r.FormValue("action") == "confirm_allowance"
				if confirmed {
					count, countErr := strconv.ParseInt(r.FormValue("review_count"), 10, 64)
					unknown, unknownErr := strconv.ParseBool(r.FormValue("review_incomplete"))
					if countErr != nil || unknownErr != nil {
						review = &creatorAllowanceReview{Account: *account, Limit: *limit}
					} else {
						expected = identity.WorkspaceCreatorReview{Count: count, Incomplete: unknown}
					}
				} else if *limit < account.Count || incomplete {
					review = &creatorAllowanceReview{Account: *account, Limit: *limit}
				}
				if review == nil {
					err = h.identity.SetWorkspaceCreatorAllowance(r.Context(), actor, userID, limit, auditContext(r), expected)
					var stale *identity.StaleWorkspaceCreatorReviewError
					if errors.As(err, &stale) {
						account.Count = stale.Current.Count
						incomplete = stale.Current.Incomplete
						review = &creatorAllowanceReview{Account: *account, Limit: *limit}
						err = nil
					}
				}
			} else if err == nil {
				err = h.identity.SetWorkspaceCreatorAllowance(r.Context(), actor, userID, limit, auditContext(r))
			}
			if err != nil && account != nil {
				draft = &creatorAllowanceDraft{UserID: userID, Limit: raw}
			}
			switch {
			case errors.Is(err, identity.ErrForbidden):
				h.renderError(w, http.StatusForbidden)
				return
			case errors.Is(err, identity.ErrInvalidProfile), errors.Is(err, identity.ErrNotFound):
				message = "creator_admin.invalid"
			case err != nil:
				message = "ui.request_failed"
			case review == nil:
				message = "creator_admin.saved"
				refresh = true
			}
		}
	}
	if refresh {
		accounts, err = h.identity.ListWorkspaceCreatorAccounts(r.Context(), session.UserID)
		if err != nil {
			h.renderError(w, http.StatusInternalServerError)
			return
		}
		incomplete, err = h.identity.WorkspaceCreatorAttributionIncomplete(r.Context(), session.UserID)
		if err != nil {
			h.renderError(w, http.StatusInternalServerError)
			return
		}
	}
	page := viewmodel.PageData{Title: h.catalog.Translate(h.pageLocale(w, viewmodel.PageData{}), "creator_admin.title", nil), CSRF: csrf}
	h.renderInvitationComponent(w, r, http.StatusOK, page, func(page viewmodel.PageData) templ.Component {
		return workspaceCreatorAdministrationView(page, accounts, message, evidenceWorkspace, evidenceUser, evidenceReference, incomplete, review, draft)
	})
}

func creatorAllowanceValue(limit *int64) string {
	if limit == nil {
		return ""
	}
	return strconv.FormatInt(*limit, 10)
}
