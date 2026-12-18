package uiapi

import (
	"context"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type supplierService interface {
	ListSuppliers(context.Context, identity.Principal, identity.WorkspaceID, bool) ([]finance.Supplier, error)
	GetSupplier(context.Context, identity.Principal, identity.WorkspaceID, finance.SupplierID) (finance.Supplier, []finance.SupplierClientLink, error)
	CreateSupplier(context.Context, identity.Principal, identity.WorkspaceID, finance.SupplierInput) (finance.Supplier, error)
	UpdateSupplier(context.Context, identity.Principal, identity.WorkspaceID, finance.SupplierID, int64, finance.SupplierInput, bool) error
	LinkSupplierClient(context.Context, identity.Principal, identity.WorkspaceID, finance.SupplierID, int64, clients.ClientID) error
}

func WithSuppliers(service supplierService) Option { return func(h *Handler) { h.suppliers = service } }

func (h *Handler) supplierError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "supplier-denied", "The requested supplier information is not available.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "supplier-not-found", "The supplier was not found.", requestID(r))
	case errors.Is(err, finance.ErrConflict):
		writeProblem(w, http.StatusConflict, "supplier-conflict", "The supplier changed. Review it and try again.", requestID(r))
	case errors.Is(err, finance.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "supplier-invalid", "Check the supplier details and try again.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "supplier-unavailable", "Suppliers are unavailable. Try again.", requestID(r))
	}
}

func (h *Handler) suppliersContext(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	reader, readErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "suppliers:read")
	_, createErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "suppliers:create")
	if readErr != nil && createErr != nil {
		h.supplierError(w, r, identity.ErrForbidden)
		return
	}
	suppliers := []finance.Supplier{}
	if readErr == nil {
		var err error
		suppliers, err = h.suppliers.ListSuppliers(r.Context(), reader, workspace, r.URL.Query().Get("archived") == "1")
		if err != nil {
			h.supplierError(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"suppliers": suppliers, "canRead": readErr == nil, "canCreate": createErr == nil, "locale": txnLocale(h, r, session, workspace)})
}

func (h *Handler) supplierDetail(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "suppliers:read")
	if !ok {
		return
	}
	id, err := finance.ParseSupplierID(r.PathValue("supplierId"))
	if err != nil {
		h.supplierError(w, r, identity.ErrNotFound)
		return
	}
	supplier, links, err := h.suppliers.GetSupplier(r.Context(), actor, workspace, id)
	if err != nil {
		h.supplierError(w, r, err)
		return
	}
	_, updateErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "suppliers:update")
	_, clientErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "clients:read")
	writeJSON(w, http.StatusOK, map[string]any{"supplier": supplier, "links": links, "canUpdate": updateErr == nil, "canLink": updateErr == nil && clientErr == nil, "locale": txnLocale(h, r, session, workspace)})
}

type supplierRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Notes    string `json:"notes"`
	Archived bool   `json:"archived"`
	Revision int64  `json:"revision"`
	ClientID string `json:"clientId"`
}

func (b supplierRequest) input() finance.SupplierInput {
	return finance.SupplierInput{Name: b.Name, Email: b.Email, Phone: b.Phone, Notes: b.Notes}
}

func (h *Handler) createSupplier(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "suppliers:create")
	if !ok {
		return
	}
	var body supplierRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	supplier, err := h.suppliers.CreateSupplier(r.Context(), actor, workspace, body.input())
	if err != nil {
		h.supplierError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": supplier.ID.String()})
}
func (h *Handler) updateSupplier(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "suppliers:update")
	if !ok {
		return
	}
	id, err := finance.ParseSupplierID(r.PathValue("supplierId"))
	if err != nil {
		h.supplierError(w, r, identity.ErrNotFound)
		return
	}
	var body supplierRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	if err := h.suppliers.UpdateSupplier(r.Context(), actor, workspace, id, body.Revision, body.input(), body.Archived); err != nil {
		h.supplierError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
func (h *Handler) linkSupplierClient(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "suppliers:update")
	if !ok {
		return
	}
	id, err := finance.ParseSupplierID(r.PathValue("supplierId"))
	if err != nil {
		h.supplierError(w, r, identity.ErrNotFound)
		return
	}
	var body supplierRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	clientID, err := clients.ParseClientID(body.ClientID)
	if err != nil {
		h.supplierError(w, r, finance.ErrInvalidInput)
		return
	}
	if err := h.suppliers.LinkSupplierClient(r.Context(), actor, workspace, id, body.Revision, clientID); err != nil {
		h.supplierError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
