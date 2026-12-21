package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/inventory"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type inventoryPurchaseService interface {
	Purchase(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID, inventory.PurchaseInput) (inventory.Purchase, error)
}

type inventoryPurchaseHistoryService interface {
	PurchaseHistory(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID) ([]inventory.Purchase, error)
}

type inventoryPurchaseJSON struct {
	ID                string `json:"id"`
	Quantity          int64  `json:"quantity"`
	UnitCostMinor     string `json:"unitCostMinor"`
	Currency          string `json:"currency"`
	CurrencyDecimals  int    `json:"currencyDecimals"`
	EffectiveOn       string `json:"effectiveOn"`
	SupplierID        string `json:"supplierId"`
	SupplierName      string `json:"supplierName"`
	Reference         string `json:"reference"`
	PayableID         string `json:"payableId"`
	AccountID         string `json:"accountId"`
	AccountMovementID string `json:"accountMovementId"`
}

func (h *Handler) purchaseHistory(r *http.Request, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID) ([]inventoryPurchaseJSON, bool, error) {
	result := []inventoryPurchaseJSON{}
	service, ok := h.purchases.(inventoryPurchaseHistoryService)
	if !ok {
		return result, false, nil
	}
	purchases, err := service.PurchaseHistory(r.Context(), actor, workspace, entry)
	if errors.Is(err, identity.ErrForbidden) {
		return result, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	for _, purchase := range purchases {
		scale, ok := transactions.CurrencyScale(purchase.Currency)
		if !ok {
			return nil, false, errors.New("unknown purchase currency precision")
		}
		view := inventoryPurchaseJSON{
			ID: strconv.FormatInt(purchase.ID, 10), Quantity: purchase.Quantity,
			UnitCostMinor: strconv.FormatInt(purchase.UnitCostMinor, 10),
			Currency:      purchase.Currency, CurrencyDecimals: scale, EffectiveOn: purchase.EffectiveOn,
			SupplierID: purchase.SupplierID.String(), SupplierName: purchase.SupplierName, Reference: purchase.Reference,
			PayableID: strconv.FormatInt(purchase.PayableID, 10),
		}
		if purchase.AccountID != 0 {
			view.AccountID = purchase.AccountID.String()
		}
		if purchase.AccountMovementID != 0 {
			view.AccountMovementID = finance.MovementID(purchase.AccountMovementID).String()
		}
		result = append(result, view)
	}
	return result, true, nil
}

func (h *Handler) createInventoryPurchase(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "inventory:update")
	if !ok {
		return
	}
	var body struct {
		SupplierID       string `json:"supplierId"`
		Quantity         int64  `json:"quantity"`
		UnitCost         string `json:"unitCost"`
		Currency         string `json:"currency"`
		EffectiveOn      string `json:"effectiveOn"`
		DueOn            string `json:"dueOn"`
		Reason           string `json:"reason"`
		Reference        string `json:"reference"`
		AccountID        string `json:"accountId"`
		CategoryID       string `json:"categoryId"`
		PaymentMethod    string `json:"paymentMethod"`
		ExpectedRevision int64  `json:"expectedRevision"`
		OperationKey     string `json:"operationKey"`
	}
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	supplier, err := finance.ParseSupplierID(body.SupplierID)
	if err != nil {
		h.inventoryProblem(w, r, inventory.ErrInvalidInput)
		return
	}
	var account finance.AccountID
	if body.AccountID != "" {
		account, err = finance.ParseAccountID(body.AccountID)
		if err != nil {
			h.inventoryProblem(w, r, inventory.ErrInvalidInput)
			return
		}
	}
	purchase, err := h.purchases.Purchase(r.Context(), actor, workspace, catalog.ParseEntryID(r.PathValue("entryId")), inventory.PurchaseInput{
		SupplierID: supplier, Quantity: body.Quantity, UnitCost: body.UnitCost, Currency: body.Currency,
		Locale: "en", EffectiveOn: body.EffectiveOn, DueOn: body.DueOn,
		Reason: body.Reason, Reference: body.Reference, AccountID: account, CategoryID: body.CategoryID,
		PaymentMethod: body.PaymentMethod, ExpectedRevision: body.ExpectedRevision, OperationKey: body.OperationKey,
	})
	if err != nil {
		switch {
		case errors.Is(err, finance.ErrInsufficientFunds):
			writeProblem(w, http.StatusUnprocessableEntity, "purchase-insufficient-funds", "The account cannot cover this purchase on the selected date without a negative balance.", requestID(r))
		case errors.Is(err, finance.ErrInvalidInput), errors.Is(err, transactions.ErrInvalidInput):
			h.inventoryProblem(w, r, inventory.ErrInvalidInput)
		case errors.Is(err, finance.ErrConflict):
			h.inventoryProblem(w, r, inventory.ErrConflict)
		default:
			h.inventoryProblem(w, r, err)
		}
		return
	}
	payableID := ""
	if purchase.PayableID != 0 {
		payableID = strconv.FormatInt(purchase.PayableID, 10)
	}
	movementID := ""
	if purchase.AccountMovementID != 0 {
		movementID = finance.MovementID(purchase.AccountMovementID).String()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"purchaseId": strconv.FormatInt(purchase.ID, 10), "payableId": payableID,
		"accountMovementId": movementID, "stock": stockJSON(purchase.Stock),
	})
}
