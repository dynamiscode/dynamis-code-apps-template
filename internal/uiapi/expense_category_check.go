package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

// categoryNamePeekService is asserted locally so the peek stays
// unavailable (404) when the composed service predates it, without
// widening the expenseCategoryService slice other operations use.
type categoryNamePeekService interface {
	CategoryNameAvailable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, name string, excludeID transactions.CategoryID) (bool, error)
}

// expenseCategoryCheckInput is the peek body for the category create
// form. categoryId optionally names the category being renamed; it does
// not count as a duplicate of itself, mirroring create.
type expenseCategoryCheckInput struct {
	Name       string `json:"name"`
	CategoryID string `json:"categoryId,omitempty"`
}

type expenseCategoryCheckJSON struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
}

func writeExpenseCategoryCheckFields(w http.ResponseWriter, r *http.Request, fields map[string]string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "urn:dynamis-code:problem:category-invalid", "title": http.StatusText(http.StatusUnprocessableEntity),
		"status": http.StatusUnprocessableEntity, "detail": "Check the highlighted fields, then try again.",
		"instance": "urn:request:" + requestID(r), "code": "category-invalid", "requestId": requestID(r),
		"fields": fields,
	})
}

// checkExpenseCategory is the advisory peek behind the category create
// form's async validation: session + CSRF + expense_categories:create
// (update when categoryId names a rename), exactly like the write it
// previews, but it creates and audits nothing and returns no category
// id. available=false means an active category already has the name;
// archived rows never collide. Create stays authoritative because the
// peek can race a concurrent create.
func (h *Handler) checkExpenseCategory(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	var input expenseCategoryCheckInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	fields := map[string]string{}
	name := strings.TrimSpace(input.Name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 64 {
		fields["name"] = "Enter a valid category name."
	}
	var excludeID transactions.CategoryID
	if input.CategoryID != "" {
		parsed, err := transactions.ParseCategoryID(input.CategoryID)
		if err != nil {
			fields["categoryId"] = "The category is invalid."
		} else {
			excludeID = parsed
		}
	}
	if len(fields) > 0 {
		writeExpenseCategoryCheckFields(w, r, fields)
		return
	}
	permission := permissionExpenseCategoriesCreate
	if excludeID != 0 {
		permission = permissionExpenseCategoriesUpdate
	}
	principal, ok := h.expenseCategoryActor(w, r, session, workspaceID, permission)
	if !ok {
		return
	}
	peek, ok := h.expenseCategories.(categoryNamePeekService)
	if !ok {
		h.expenseCategoryProblem(w, r, identity.ErrNotFound)
		return
	}
	available, err := peek.CategoryNameAvailable(r.Context(), principal, workspaceID, name, excludeID)
	if err != nil {
		h.expenseCategoryProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, expenseCategoryCheckJSON{Name: name, Available: available})
}
