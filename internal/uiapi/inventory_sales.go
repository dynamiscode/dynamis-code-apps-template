package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/inventory"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type inventorySaleService interface {
	RecordSale(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID, inventory.SaleInput) (inventory.Sale, error)
	CorrectSale(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID, int64, inventory.SaleCorrectionInput) (inventory.Sale, error)
	SaleHistory(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID) ([]inventory.Sale, error)
	CanSell(context.Context, identity.Principal, identity.WorkspaceID) (bool, error)
}

func (h *Handler) saleProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, inventory.ErrBackdatedCostConflict):
		writeProblem(w, http.StatusConflict, "stock-backdated-conflict", "This date conflicts with later stock costs. Choose a later date or reconcile inventory history.", requestID(r))
	case errors.Is(err, inventory.ErrUncostedStock):
		writeProblem(w, http.StatusConflict, "stock-uncosted", "Record supported acquisition costs for existing stock before selling it.", requestID(r))
	default:
		h.inventoryProblem(w, r, err)
	}
}

func saleJSON(v inventory.Sale) map[string]any {
	var listed any
	if v.ListedPriceMinor != nil {
		listed = strconv.FormatInt(*v.ListedPriceMinor, 10)
	}
	correction := ""
	if v.CorrectionOf != 0 {
		correction = strconv.FormatInt(v.CorrectionOf, 10)
	}
	decimals, _ := transactions.CurrencyScale(v.Currency)
	return map[string]any{"id": strconv.FormatInt(v.ID, 10), "movementId": strconv.FormatInt(v.MovementID, 10), "correctionOf": correction, "priceId": catalog.PriceID(v.PriceID).String(), "quantity": v.Quantity, "listedPriceMinor": listed, "agreedPriceMinor": strconv.FormatInt(v.AgreedPriceMinor, 10), "currency": v.Currency, "currencyDecimals": decimals, "effectiveOn": v.EffectiveOn, "reason": v.Reason}
}

func (h *Handler) inventorySaleHistory(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.inventoryActor(w, r, "inventory:read", false)
	if !ok {
		return
	}
	sales, err := h.inventory.(inventorySaleService).SaleHistory(r.Context(), actor, workspace, catalog.ParseEntryID(r.PathValue("entryId")))
	if err != nil {
		h.saleProblem(w, r, err)
		return
	}
	canCorrect, err := h.inventory.CanAdjust(r.Context(), actor, workspace)
	if err != nil {
		h.saleProblem(w, r, err)
		return
	}
	result := make([]map[string]any, 0, len(sales))
	for _, sale := range sales {
		result = append(result, saleJSON(sale))
	}
	canSell, err := h.inventory.(inventorySaleService).CanSell(r.Context(), actor, workspace)
	if err != nil {
		h.saleProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sales": result, "canCorrect": canCorrect, "canSell": canSell})
}

func (h *Handler) createInventorySale(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.inventoryActor(w, r, "inventory:update", true)
	if !ok {
		return
	}
	var body struct {
		PriceID               string `json:"priceId"`
		Quantity              int64  `json:"quantity"`
		AgreedPrice           string `json:"agreedPrice"`
		Currency              string `json:"currency"`
		EffectiveOn           string `json:"effectiveOn"`
		Reason                string `json:"reason"`
		OperationKey          string `json:"operationKey"`
		ExpectedRevision      int64  `json:"expectedRevision"`
		ExpectedPriceRevision int64  `json:"expectedPriceRevision"`
	}
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	v, err := h.inventory.(inventorySaleService).RecordSale(r.Context(), actor, workspace, catalog.ParseEntryID(r.PathValue("entryId")), inventory.SaleInput{PriceID: int64(catalog.ParsePriceID(body.PriceID)), Quantity: body.Quantity, AgreedPrice: body.AgreedPrice, Currency: body.Currency, Locale: "en", EffectiveOn: body.EffectiveOn, Reason: body.Reason, OperationKey: body.OperationKey, ExpectedRevision: body.ExpectedRevision, ExpectedPriceRevision: body.ExpectedPriceRevision})
	if err != nil {
		h.saleProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sale": saleJSON(v), "stock": stockJSON(v.Stock)})
}

func (h *Handler) correctInventorySale(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.inventoryActor(w, r, "inventory:update", true)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("saleId"), 10, 64)
	if err != nil || id <= 0 {
		h.saleProblem(w, r, inventory.ErrInvalidInput)
		return
	}
	var body struct {
		EffectiveOn      string `json:"effectiveOn"`
		Reason           string `json:"reason"`
		OperationKey     string `json:"operationKey"`
		ExpectedRevision int64  `json:"expectedRevision"`
	}
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	v, err := h.inventory.(inventorySaleService).CorrectSale(r.Context(), actor, workspace, catalog.ParseEntryID(r.PathValue("entryId")), id, inventory.SaleCorrectionInput{EffectiveOn: body.EffectiveOn, Reason: body.Reason, OperationKey: body.OperationKey, ExpectedRevision: body.ExpectedRevision})
	if err != nil {
		h.saleProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sale": saleJSON(v), "stock": stockJSON(v.Stock)})
}
