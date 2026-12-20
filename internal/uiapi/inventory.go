package uiapi

import (
	"context"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/inventory"
)

type inventoryService interface {
	Get(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID) (inventory.Stock, []inventory.Movement, error)
	Enable(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID, inventory.EnableInput) (inventory.Stock, error)
	Adjust(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID, inventory.AdjustInput) (inventory.Stock, error)
	CanEnable(context.Context, identity.Principal, identity.WorkspaceID) (bool, error)
	CanAdjust(context.Context, identity.Principal, identity.WorkspaceID) (bool, error)
}

// WithInventory enables stock reads and adjustments for catalog entries.
func WithInventory(service inventoryService) Option {
	return func(h *Handler) {
		h.inventory = service
		h.purchases, _ = service.(inventoryPurchaseService)
		if reports, ok := service.(inventoryReportService); ok {
			h.inventoryReports = reports
		}
	}
}

type inventoryStockJSON struct {
	Unit      string `json:"unit"`
	Quantity  int64  `json:"quantity"`
	Threshold *int64 `json:"threshold"`
	Revision  int64  `json:"revision"`
}

type inventoryMovementJSON struct {
	ID          int64  `json:"id"`
	Quantity    int64  `json:"quantity"`
	EffectiveOn string `json:"effectiveOn"`
	Reason      string `json:"reason"`
	CreatedAt   string `json:"createdAt"`
}

func stockJSON(stock inventory.Stock) inventoryStockJSON {
	return inventoryStockJSON{Unit: stock.Unit, Quantity: stock.Quantity, Threshold: stock.Threshold, Revision: stock.Revision}
}

func (h *Handler) inventoryProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "forbidden", "The requested stock action is not available.", requestID(r))
	case errors.Is(err, identity.ErrNotFound), errors.Is(err, catalog.ErrNotFound), errors.Is(err, inventory.ErrNotTracked):
		writeProblem(w, http.StatusNotFound, "stock-not-found", "The requested stock was not found.", requestID(r))
	case errors.Is(err, inventory.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "stock-invalid", "Check the stock values and try again.", requestID(r))
	case errors.Is(err, inventory.ErrConflict):
		writeProblem(w, http.StatusConflict, "stock-conflict", "Stock changed. Review the current quantity and try again.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "stock-failed", "Unable to complete the stock request.", requestID(r))
	}
}

func (h *Handler) inventoryActor(w http.ResponseWriter, r *http.Request, permission identity.Permission, mutation bool) (identity.Principal, identity.WorkspaceID, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	if mutation && !h.accountCSRF(w, r, session) {
		return identity.Principal{}, 0, false
	}
	workspace, ok := parseCatalogWorkspaceID(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	actor, ok := h.catalogActor(w, r, session, workspace, permission)
	return actor, workspace, ok
}

func (h *Handler) inventoryStock(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.inventoryActor(w, r, "inventory:read", false)
	if !ok {
		return
	}
	entry := catalog.ParseEntryID(r.PathValue("entryId"))
	stock, movements, err := h.inventory.Get(r.Context(), actor, workspace, entry)
	if err != nil && !errors.Is(err, inventory.ErrNotTracked) {
		h.inventoryProblem(w, r, err)
		return
	}
	enabled := err == nil
	canEnable, err := h.inventory.CanEnable(r.Context(), actor, workspace)
	if err != nil {
		h.inventoryProblem(w, r, err)
		return
	}
	canAdjust, err := h.inventory.CanAdjust(r.Context(), actor, workspace)
	if err != nil {
		h.inventoryProblem(w, r, err)
		return
	}
	canConsume := false
	if service, ok := h.inventory.(inventoryConsumptionService); ok && enabled {
		canConsume, err = service.CanConsume(r.Context(), actor, workspace)
		if err != nil {
			h.inventoryProblem(w, r, err)
			return
		}
	}
	canPurchase := enabled && h.purchases != nil
	if canPurchase {
		for _, permission := range []identity.Permission{"inventory:update", "catalog_entries:read", "payables:create", "payables:read", "finance_accounts:read", "suppliers:read", "currencies:read", "expense_categories:read"} {
			if _, err := h.identity.Authorize(r.Context(), actor.UserID, workspace, permission); err != nil {
				if !errors.Is(err, identity.ErrForbidden) {
					h.inventoryProblem(w, r, err)
					return
				}
				canPurchase = false
				break
			}
		}
	}
	purchases := []inventoryPurchaseJSON{}
	canReadPurchases := false
	if enabled {
		purchases, canReadPurchases, err = h.purchaseHistory(r, actor, workspace, entry)
		if err != nil {
			h.inventoryProblem(w, r, err)
			return
		}
	}
	response := struct {
		Enabled          bool                    `json:"enabled"`
		CanRead          bool                    `json:"canRead"`
		CanEnable        bool                    `json:"canEnable"`
		CanAdjust        bool                    `json:"canAdjust"`
		CanConsume       bool                    `json:"canConsume"`
		CanPurchase      bool                    `json:"canPurchase"`
		CanReadPurchases bool                    `json:"canReadPurchases"`
		Stock            *inventoryStockJSON     `json:"stock"`
		Movements        []inventoryMovementJSON `json:"movements"`
		Purchases        []inventoryPurchaseJSON `json:"purchases"`
	}{Enabled: enabled, CanRead: true, CanEnable: canEnable, CanAdjust: canAdjust, CanConsume: canConsume, CanPurchase: canPurchase, CanReadPurchases: canReadPurchases, Purchases: purchases, Movements: make([]inventoryMovementJSON, 0, len(movements))}
	if enabled {
		value := stockJSON(stock)
		response.Stock = &value
		for _, movement := range movements {
			response.Movements = append(response.Movements, inventoryMovementJSON{ID: movement.ID, Quantity: movement.Quantity, EffectiveOn: movement.EffectiveOn, Reason: movement.Reason, CreatedAt: movement.CreatedAt})
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) inventoryEnable(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.inventoryActor(w, r, "inventory:create", true)
	if !ok {
		return
	}
	var body struct {
		Unit         string `json:"unit"`
		Quantity     int64  `json:"quantity"`
		Threshold    *int64 `json:"threshold"`
		EffectiveOn  string `json:"effectiveOn"`
		OperationKey string `json:"operationKey"`
	}
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	stock, err := h.inventory.Enable(r.Context(), actor, workspace, catalog.ParseEntryID(r.PathValue("entryId")), inventory.EnableInput{Unit: body.Unit, Quantity: body.Quantity, Threshold: body.Threshold, EffectiveOn: body.EffectiveOn, OperationKey: body.OperationKey})
	if err != nil {
		h.inventoryProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, stockJSON(stock))
}

func (h *Handler) inventoryAdjust(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.inventoryActor(w, r, "inventory:update", true)
	if !ok {
		return
	}
	var body struct {
		Quantity         int64  `json:"quantity"`
		EffectiveOn      string `json:"effectiveOn"`
		Reason           string `json:"reason"`
		OperationKey     string `json:"operationKey"`
		ExpectedRevision int64  `json:"expectedRevision"`
	}
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	stock, err := h.inventory.Adjust(r.Context(), actor, workspace, catalog.ParseEntryID(r.PathValue("entryId")), inventory.AdjustInput{Quantity: body.Quantity, EffectiveOn: body.EffectiveOn, Reason: body.Reason, OperationKey: body.OperationKey, ExpectedRevision: body.ExpectedRevision})
	if err != nil {
		h.inventoryProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, stockJSON(stock))
}
