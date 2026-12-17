package transactions

import (
	"errors"
	"fmt"
	"net/http"

	"example.com/dynamis-code/apps-template/api"
	"example.com/dynamis-code/apps-template/internal/clients"
	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	apptransactions "example.com/dynamis-code/apps-template/internal/transactions"
)

type handler struct {
	httpapi.Core
	service *apptransactions.Service
}

func Register(router *httpapi.Router, service *apptransactions.Service) error {
	if service == nil {
		return fmt.Errorf("register Transactions HTTP: nil service")
	}
	spec, err := api.Compose("transactions")
	if err != nil {
		return err
	}
	h := &handler{Core: router.Core(), service: service}
	return router.RegisterExcept(spec, map[string]http.HandlerFunc{
		"listTransactionsEntries":     h.listTransactionsEntries,
		"createTransactionsEntry":     h.createTransactionsEntry,
		"voidTransactionsEntry":       h.voidTransactionsEntry,
		"listTransactionsMethods":     h.listTransactionsMethods,
		"transactionsTotals":          h.transactionsTotals,
		"listTransactionsCategories":  h.listTransactionsCategories,
		"createTransactionsCategory":  h.changeTransactionsCategory,
		"renameTransactionsCategory":  h.changeTransactionsCategory,
		"archiveTransactionsCategory": h.changeTransactionsCategory,
		"createTransactionsMethod":    h.saveTransactionsMethod,
		"updateTransactionsMethod":    h.saveTransactionsMethod,
	}, map[string]bool{
		"listTransactionsEntries": true, "createTransactionsEntry": true, "voidTransactionsEntry": true,
		"listTransactionsMethods": true, "transactionsTotals": true, "listTransactionsCategories": true,
		"createTransactionsCategory": true, "renameTransactionsCategory": true, "archiveTransactionsCategory": true,
		"createTransactionsMethod": true, "updateTransactionsMethod": true,
	})
}

func (h *handler) transactionsTotals(writer http.ResponseWriter, request *http.Request) {
	if h.service == nil {
		httpapi.NotFoundProblem(writer, request)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "transaction_totals:read")
	if !ok {
		return
	}
	query := request.URL.Query()
	totals, err := h.service.Totals(request.Context(), principal, workspaceID, query.Get("period"), query.Get("start"), query.Get("end"))
	if err != nil {
		h.transactionsError(writer, request, err)
		return
	}
	httpapi.WriteJSON(writer, http.StatusOK, totals)
}

func (h *handler) listTransactionsEntries(writer http.ResponseWriter, request *http.Request) {
	if h.service == nil {
		httpapi.NotFoundProblem(writer, request)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "transactions:read")
	if !ok {
		return
	}
	page, ok := httpapi.ParsePage(request.URL.Query())
	if !ok {
		h.InvalidRequest(writer, request, "The page is invalid.")
		return
	}
	query := request.URL.Query()
	filter := apptransactions.ListFilter{Page: page, PaymentMethod: query.Get("paymentMethod"), Direction: query.Get("direction"), From: query.Get("from"), To: query.Get("to")}
	var err error
	if value := query.Get("clientId"); value != "" {
		filter.ClientID, err = clients.ParseClientID(value)
		if err != nil {
			h.InvalidRequest(writer, request, "The client ID is invalid.")
			return
		}
	}
	if value := query.Get("categoryId"); value != "" {
		filter.CategoryID, err = apptransactions.ParseCategoryID(value)
		if err != nil {
			h.InvalidRequest(writer, request, "The category ID is invalid.")
			return
		}
	}
	entries, err := h.service.List(request.Context(), principal, workspaceID, filter)
	if err != nil {
		h.transactionsError(writer, request, err)
		return
	}
	if entries == nil {
		entries = []apptransactions.Entry{}
	}
	httpapi.WriteJSON(writer, http.StatusOK, entries)
}

func (h *handler) listTransactionsMethods(writer http.ResponseWriter, request *http.Request) {
	if h.service == nil {
		httpapi.NotFoundProblem(writer, request)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "payment_methods:read")
	if !ok {
		return
	}
	methods, err := h.service.ListMethods(request.Context(), principal, workspaceID)
	if err != nil {
		h.transactionsError(writer, request, err)
		return
	}
	if methods == nil {
		methods = []apptransactions.Method{}
	}
	httpapi.WriteJSON(writer, http.StatusOK, methods)
}

func (h *handler) saveTransactionsMethod(writer http.ResponseWriter, request *http.Request) {
	if h.service == nil {
		httpapi.NotFoundProblem(writer, request)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	permission := identity.Permission("payment_methods:create")
	if request.Method == http.MethodPut {
		permission = "payment_methods:update"
	}
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, permission)
	if !ok {
		return
	}
	var body struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Enabled *bool  `json:"enabled"`
	}
	if err := httpapi.DecodeJSON(request, &body); err != nil {
		h.BadJSON(writer, request, err)
		return
	}
	if (request.Method == http.MethodPost && body.ID != "") || (request.Method == http.MethodPut && (body.ID == "" || body.Enabled == nil)) {
		h.InvalidRequest(writer, request, "The payment method is invalid.")
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	method, err := h.service.SaveMethod(request.Context(), principal, workspaceID, body.ID, body.Name, enabled)
	if err != nil {
		h.transactionsError(writer, request, err)
		return
	}
	if method.ID == "" {
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	status := http.StatusOK
	if request.Method == http.MethodPost {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(writer, status, method)
}

func (h *handler) createTransactionsEntry(writer http.ResponseWriter, request *http.Request) {
	if h.service == nil {
		httpapi.NotFoundProblem(writer, request)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "transactions:create")
	if !ok {
		return
	}
	var body struct {
		Description     string                      `json:"description"`
		Direction       string                      `json:"direction"`
		AmountMinor     int64                       `json:"amountMinor"`
		Currency        string                      `json:"currency"`
		PaymentMethod   string                      `json:"paymentMethod"`
		OccurredOn      string                      `json:"occurredOn"`
		ClientID        *clients.ClientID           `json:"clientId"`
		CategoryID      *apptransactions.CategoryID `json:"categoryId"`
		Note            string                      `json:"note"`
		ReplacesEntryID string                      `json:"replacesEntryId"`
		RefundOfEntryID string                      `json:"refundOfEntryId"`
	}
	if err := httpapi.DecodeJSON(request, &body); err != nil {
		h.BadJSON(writer, request, err)
		return
	}
	var replaces, refund int64
	var err error
	if body.ReplacesEntryID != "" {
		replaces, err = id.DecodeKey(id.TypeTransactionsEntry, body.ReplacesEntryID)
		if err != nil {
			h.InvalidRequest(writer, request, "The transactions entry is invalid.")
			return
		}
	}
	if body.RefundOfEntryID != "" {
		refund, err = id.DecodeKey(id.TypeTransactionsEntry, body.RefundOfEntryID)
		if err != nil {
			h.InvalidRequest(writer, request, "The transactions entry is invalid.")
			return
		}
	}
	entry, err := h.service.Create(request.Context(), principal, workspaceID, apptransactions.Input{
		Description: body.Description, Direction: body.Direction, AmountMinor: body.AmountMinor, Currency: body.Currency,
		PaymentMethod: body.PaymentMethod, OccurredOn: body.OccurredOn, ClientID: body.ClientID, CategoryID: body.CategoryID, Note: body.Note,
		ReplacesEntryID: apptransactions.EntryID(replaces), RefundOfEntryID: apptransactions.EntryID(refund),
	})
	if err != nil {
		h.transactionsError(writer, request, err)
		return
	}
	if entry.ID == 0 {
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	httpapi.WriteJSON(writer, http.StatusCreated, entry)
}

func (h *handler) voidTransactionsEntry(writer http.ResponseWriter, request *http.Request) {
	if h.service == nil {
		httpapi.NotFoundProblem(writer, request)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, ok := h.WorkspaceBearer(writer, request, workspaceID, "transactions:void")
	if !ok {
		return
	}
	entryID, err := id.DecodeKey(id.TypeTransactionsEntry, request.PathValue("entryId"))
	if err != nil {
		httpapi.NotFoundProblem(writer, request)
		return
	}
	var body struct {
		Reason string `json:"reason"`
		Kind   string `json:"kind"`
	}
	if err := httpapi.DecodeJSON(request, &body); err != nil {
		h.BadJSON(writer, request, err)
		return
	}
	entry, err := h.service.Void(request.Context(), principal, workspaceID, apptransactions.EntryID(entryID), body.Reason, body.Kind)
	if err != nil {
		h.transactionsError(writer, request, err)
		return
	}
	if entry.ID == 0 {
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	httpapi.WriteJSON(writer, http.StatusOK, entry)
}

func (h *handler) transactionsError(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrNotFound):
		httpapi.NotFoundProblem(writer, request)
	case errors.Is(err, identity.ErrForbidden):
		httpapi.WriteProblem(writer, request, http.StatusForbidden, "forbidden", "Access is denied.")
	case errors.Is(err, apptransactions.ErrDuplicateCategory):
		h.InvalidRequest(writer, request, "An active expense category with this name already exists.")
	case errors.Is(err, apptransactions.ErrInvalidInput):
		h.InvalidRequest(writer, request, "The transactions input is invalid.")
	case errors.Is(err, apptransactions.ErrLastMethod):
		httpapi.WriteProblem(writer, request, http.StatusConflict, "last-payment-method", "At least one payment method must remain enabled.")
	case errors.Is(err, clients.ErrNotFound):
		httpapi.NotFoundProblem(writer, request)
	default:
		h.Internal(writer, request)
	}
}

func (h *handler) listTransactionsCategories(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		httpapi.NotFoundProblem(w, r)
		return
	}
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, ok := h.WorkspaceBearer(w, r, workspace, "expense_categories:read")
	if !ok {
		return
	}
	categories, err := h.service.Categories(r.Context(), principal, workspace)
	if err != nil {
		h.transactionsError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, categories)
}

func (h *handler) changeTransactionsCategory(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		httpapi.NotFoundProblem(w, r)
		return
	}
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	permission := identity.Permission("expense_categories:create")
	if r.Method == http.MethodPut || r.Method == http.MethodPatch {
		permission = "expense_categories:update"
	} else if r.Method == http.MethodDelete {
		permission = "expense_categories:archive"
	}
	principal, ok := h.WorkspaceBearer(w, r, workspace, permission)
	if !ok {
		return
	}
	var categoryID apptransactions.CategoryID
	if raw := r.PathValue("categoryId"); raw != "" {
		var err error
		categoryID, err = apptransactions.ParseCategoryID(raw)
		if err != nil {
			h.InvalidRequest(w, r, "Invalid category.")
			return
		}
	}
	var body struct {
		Name string `json:"name"`
	}
	if r.Method != http.MethodDelete {
		if err := httpapi.DecodeJSON(r, &body); err != nil {
			h.BadJSON(w, r, err)
			return
		}
	}
	category, err := h.service.ChangeCategory(r.Context(), principal, workspace, categoryID, body.Name, r.Method == http.MethodDelete)
	if err != nil {
		h.transactionsError(w, r, err)
		return
	}
	if category.ID == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	status := http.StatusOK
	if categoryID == 0 {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, status, category)
}
