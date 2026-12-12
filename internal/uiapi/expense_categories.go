package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

// expenseCategoryService is the slice of the legacy transactions service the
// private UI adapter drives. ChangeCategory re-authorizes every operation
// and rechecks the transactions feature inside its transaction; a caller
// without expense_categories:read gets blind results (no category detail, no
// duplicate/missing disclosure), exactly as on the legacy page.
type expenseCategoryService interface {
	Categories(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]transactions.Category, error)
	ChangeCategory(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, categoryID transactions.CategoryID, name string, archive bool) (transactions.Category, error)
}

// WithExpenseCategories enables the expense-category operations backed by
// the transactions service. Without it the operations stay unavailable
// (404), matching the legacy page registration.
func WithExpenseCategories(service expenseCategoryService) Option {
	return func(h *Handler) { h.expenseCategories = service }
}

const (
	permissionExpenseCategoriesRead    identity.Permission = "expense_categories:read"
	permissionExpenseCategoriesCreate  identity.Permission = "expense_categories:create"
	permissionExpenseCategoriesUpdate  identity.Permission = "expense_categories:update"
	permissionExpenseCategoriesArchive identity.Permission = "expense_categories:archive"
)

type expenseCategoryJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

type expenseCategoriesContextJSON struct {
	WorkspaceID int64                 `json:"workspaceId"`
	CanRead     bool                  `json:"canRead"`
	CanCreate   bool                  `json:"canCreate"`
	CanUpdate   bool                  `json:"canUpdate"`
	CanArchive  bool                  `json:"canArchive"`
	Categories  []expenseCategoryJSON `json:"categories"`
}

// writeExpenseCategoryFields writes the 422 problem carrying the Go message
// for the name field, mirroring the legacy category-invalid /
// category-duplicate alerts.
func writeExpenseCategoryFields(w http.ResponseWriter, r *http.Request, code, message string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "urn:dynamis-code:problem:" + code, "title": http.StatusText(http.StatusUnprocessableEntity),
		"status": http.StatusUnprocessableEntity, "detail": "Check the highlighted fields, then try again.",
		"instance": "urn:request:" + requestID(r), "code": code, "requestId": requestID(r),
		"fields": map[string]string{"name": message},
	})
}

func (h *Handler) expenseCategoryProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, transactions.ErrDuplicateCategory):
		writeExpenseCategoryFields(w, r, "category-duplicate", "An active expense category with this name already exists.")
	case errors.Is(err, transactions.ErrInvalidInput):
		writeExpenseCategoryFields(w, r, "category-invalid", "Enter a valid category name or choose an active category.")
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "categories-denied", "The requested expense category action is not available.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "category-not-found", "The expense category was not found.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "category-failed", "Unable to complete the expense category request.", requestID(r))
	}
}

func (h *Handler) expenseCategoryActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permission)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "categories-denied", "The requested expense category action is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

// expenseCategoriesContext serves the legacy expense-categories read: the
// list loads only for readers, and a create-only editor sees the form with
// no list (the stored categories stay concealed), matching the legacy page.
func (h *Handler) expenseCategoriesContext(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var principal identity.Principal
	canRead, canCreate, canUpdate, canArchive := false, false, false, false
	for _, fact := range []struct {
		permission identity.Permission
		grant      *bool
	}{
		{permissionExpenseCategoriesRead, &canRead},
		{permissionExpenseCategoriesCreate, &canCreate},
		{permissionExpenseCategoriesUpdate, &canUpdate},
		{permissionExpenseCategoriesArchive, &canArchive},
	} {
		if authorized, err := h.identity.Authorize(ctx, session.UserID, workspaceID, fact.permission); err == nil {
			*fact.grant = true
			principal = authorized
		}
	}
	if !canRead && !canCreate {
		writeProblem(w, http.StatusForbidden, "categories-denied", "The requested expense category action is not available.", requestID(r))
		return
	}
	categories := []expenseCategoryJSON{}
	if canRead {
		listed, err := h.expenseCategories.Categories(ctx, principal, workspaceID)
		if err != nil {
			h.expenseCategoryProblem(w, r, err)
			return
		}
		for _, category := range listed {
			categories = append(categories, expenseCategoryJSON{ID: category.ID.String(), Name: category.Name, Archived: category.Archived})
		}
	}
	writeJSON(w, http.StatusOK, expenseCategoriesContextJSON{
		WorkspaceID: int64(workspaceID),
		CanRead:     canRead, CanCreate: canCreate, CanUpdate: canUpdate, CanArchive: canArchive,
		Categories: categories,
	})
}

type changeExpenseCategoryResultJSON struct {
	Category *expenseCategoryJSON `json:"category"`
	Saved    bool                 `json:"saved"`
}

// expenseCategoryMutation probes session + CSRF + the operation permission
// once, returning the authorized principal for the service call.
func (h *Handler) expenseCategoryMutation(w http.ResponseWriter, r *http.Request, permission identity.Permission) (identity.Principal, identity.WorkspaceID, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	if !h.accountCSRF(w, r, session) {
		return identity.Principal{}, 0, false
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	principal, ok := h.expenseCategoryActor(w, r, session, workspaceID, permission)
	if !ok {
		return identity.Principal{}, 0, false
	}
	return principal, workspaceID, true
}

// applyExpenseCategoryChange drives one legacy category change through the
// transactions service. The result carries the category only when the
// caller can read it; a writer without read gets the same blind success the
// legacy write-result page showed.
func (h *Handler) applyExpenseCategoryChange(w http.ResponseWriter, r *http.Request, actor identity.Principal, workspaceID identity.WorkspaceID, categoryID transactions.CategoryID, name string, archive bool) {
	category, err := h.expenseCategories.ChangeCategory(r.Context(), actor, workspaceID, categoryID, name, archive)
	if err != nil {
		h.expenseCategoryProblem(w, r, err)
		return
	}
	status := http.StatusOK
	if categoryID == 0 {
		status = http.StatusCreated
	}
	result := changeExpenseCategoryResultJSON{Saved: true}
	if _, err := h.identity.Authorize(r.Context(), actor.UserID, workspaceID, permissionExpenseCategoriesRead); err == nil && category.ID != 0 {
		result.Category = &expenseCategoryJSON{ID: category.ID.String(), Name: category.Name, Archived: category.Archived}
	}
	writeJSON(w, status, result)
}

func (h *Handler) createExpenseCategory(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.expenseCategoryMutation(w, r, permissionExpenseCategoriesCreate)
	if !ok {
		return
	}
	var input struct {
		Name string `json:"name"`
	}
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	h.applyExpenseCategoryChange(w, r, principal, workspaceID, 0, input.Name, false)
}

func (h *Handler) renameExpenseCategory(w http.ResponseWriter, r *http.Request) {
	categoryID, err := transactions.ParseCategoryID(r.PathValue("categoryId"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-category", "The expense category selection is invalid.", requestID(r))
		return
	}
	principal, workspaceID, ok := h.expenseCategoryMutation(w, r, permissionExpenseCategoriesUpdate)
	if !ok {
		return
	}
	var input struct {
		Name string `json:"name"`
	}
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	h.applyExpenseCategoryChange(w, r, principal, workspaceID, categoryID, input.Name, false)
}

func (h *Handler) archiveExpenseCategory(w http.ResponseWriter, r *http.Request) {
	categoryID, err := transactions.ParseCategoryID(r.PathValue("categoryId"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-category", "The expense category selection is invalid.", requestID(r))
		return
	}
	principal, workspaceID, ok := h.expenseCategoryMutation(w, r, permissionExpenseCategoriesArchive)
	if !ok {
		return
	}
	var body struct{}
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	h.applyExpenseCategoryChange(w, r, principal, workspaceID, categoryID, "", true)
}
