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

type inventorySaleService interface {
	RecordSale(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID, inventory.SaleInput) (inventory.Sale, error)
	CorrectSale(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID, int64, inventory.SaleCorrectionInput) (inventory.Sale, error)
	SaleHistory(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID) ([]inventory.Sale, error)
	CanSell(context.Context, identity.Principal, identity.WorkspaceID) (bool, error)
}

type inventorySalePreviewService interface {
	PreviewSale(context.Context, identity.Principal, identity.WorkspaceID, catalog.EntryID, inventory.SaleInput) (inventory.Sale, error)
}

type inventorySaleReceiptService interface {
	CanReceipt(context.Context, identity.Principal, identity.WorkspaceID) (bool, error)
}

func (h *Handler) saleProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, inventory.ErrBackdatedCostConflict):
		writeProblem(w, http.StatusConflict, "stock-backdated-conflict", "This date conflicts with later stock costs. Choose a later date or reconcile inventory history.", requestID(r))
	case errors.Is(err, inventory.ErrUncostedStock):
		writeProblem(w, http.StatusConflict, "stock-uncosted", "Record supported acquisition costs for existing stock before selling it.", requestID(r))
	case errors.Is(err, finance.ErrInsufficientFunds):
		writeProblem(w, http.StatusUnprocessableEntity, "sale-insufficient-account-funds", "The selected account cannot cover this reversal on the selected date without a negative balance.", requestID(r))
	case errors.Is(err, finance.ErrInvalidInput), errors.Is(err, transactions.ErrInvalidInput):
		h.inventoryProblem(w, r, inventory.ErrInvalidInput)
	case errors.Is(err, finance.ErrConflict):
		h.inventoryProblem(w, r, inventory.ErrConflict)
	default:
		h.inventoryProblem(w, r, err)
	}
}

func saleIDString(value int64) string {
	if value <= 0 {
		return ""
	}
	return strconv.FormatInt(value, 10)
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
	costs := make([]map[string]any, 0, len(v.CostAmounts))
	for _, cost := range v.CostAmounts {
		scale, _ := transactions.CurrencyScale(cost.Currency)
		costs = append(costs, map[string]any{"currency": cost.Currency, "currencyDecimals": scale, "amountMinor": strconv.FormatInt(cost.AmountMinor, 10)})
	}
	var margin any
	if v.MarginMinor != nil {
		margin = strconv.FormatInt(*v.MarginMinor, 10)
	}
	var receipt any
	if v.Receipt != nil {
		receiptDecimals, ok := transactions.CurrencyScale(v.Receipt.Currency)
		if !ok {
			receiptDecimals = decimals
		}
		accountID := ""
		if v.Receipt.AccountID > 0 {
			accountID = v.Receipt.AccountID.String()
		}
		movementID := ""
		if v.Receipt.MovementID > 0 {
			movementID = v.Receipt.MovementID.String()
		}
		transactionID := ""
		if v.Receipt.TransactionID > 0 {
			transactionID = v.Receipt.TransactionID.String()
		}
		correctionOf := ""
		if v.Receipt.CorrectionOf > 0 {
			correctionOf = strconv.FormatInt(v.Receipt.CorrectionOf, 10)
		}
		receipt = map[string]any{
			"id": strconv.FormatInt(v.Receipt.ID, 10), "accountId": accountID, "accountName": v.Receipt.AccountName,
			"directId": saleIDString(v.Receipt.DirectID), "movementId": movementID, "transactionId": transactionID,
			"amountMinor": strconv.FormatInt(v.Receipt.AmountMinor, 10), "currency": v.Receipt.Currency, "currencyDecimals": receiptDecimals,
			"effectiveOn": v.Receipt.EffectiveOn, "paymentMethod": v.Receipt.PaymentMethod, "supportReference": v.Receipt.SupportReference,
			"correctionOf": correctionOf,
		}
	}
	return map[string]any{
		"id": strconv.FormatInt(v.ID, 10), "movementId": strconv.FormatInt(v.MovementID, 10), "correctionOf": correction,
		"priceId": catalog.PriceID(v.PriceID).String(), "quantity": v.Quantity, "listedPriceMinor": listed,
		"agreedPriceMinor": strconv.FormatInt(v.AgreedPriceMinor, 10), "saleValueMinor": strconv.FormatInt(v.TotalMinor, 10), "totalMinor": strconv.FormatInt(v.TotalMinor, 10),
		"marginMinor": margin, "currency": v.Currency, "currencyDecimals": decimals, "effectiveOn": v.EffectiveOn, "reason": v.Reason,
		"supportReference": v.SupportReference, "costAmounts": costs, "hasReceipt": v.HasReceipt, "receipt": receipt,
	}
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
	canReceipt := false
	if service, ok := h.inventory.(inventorySaleReceiptService); ok {
		canReceipt, err = service.CanReceipt(r.Context(), actor, workspace)
		if err != nil {
			h.saleProblem(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sales": result, "canCorrect": canCorrect, "canSell": canSell, "canReceipt": canReceipt})
}

type inventorySaleRequest struct {
	PriceID               string `json:"priceId"`
	Quantity              int64  `json:"quantity"`
	AgreedPrice           string `json:"agreedPrice"`
	Currency              string `json:"currency"`
	EffectiveOn           string `json:"effectiveOn"`
	Reason                string `json:"reason"`
	OperationKey          string `json:"operationKey"`
	ExpectedRevision      int64  `json:"expectedRevision"`
	ExpectedPriceRevision int64  `json:"expectedPriceRevision"`
	RecordReceipt         bool   `json:"recordReceipt"`
	AccountID             string `json:"accountId"`
	PaymentMethod         string `json:"paymentMethod"`
	SupportReference      string `json:"supportReference"`
}

func (b inventorySaleRequest) input() (inventory.SaleInput, error) {
	var account finance.AccountID
	if b.AccountID != "" {
		parsed, err := finance.ParseAccountID(b.AccountID)
		if err != nil {
			return inventory.SaleInput{}, inventory.ErrInvalidInput
		}
		account = parsed
	}
	return inventory.SaleInput{PriceID: int64(catalog.ParsePriceID(b.PriceID)), Quantity: b.Quantity, AgreedPrice: b.AgreedPrice, Currency: b.Currency, Locale: "en", EffectiveOn: b.EffectiveOn, Reason: b.Reason, OperationKey: b.OperationKey, ExpectedRevision: b.ExpectedRevision, ExpectedPriceRevision: b.ExpectedPriceRevision, RecordReceipt: b.RecordReceipt, AccountID: account, PaymentMethod: b.PaymentMethod, SupportReference: b.SupportReference}, nil
}

func (h *Handler) createInventorySale(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.inventoryActor(w, r, "inventory:update", true)
	if !ok {
		return
	}
	var body inventorySaleRequest
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	input, err := body.input()
	if err != nil {
		h.saleProblem(w, r, err)
		return
	}
	v, err := h.inventory.(inventorySaleService).RecordSale(r.Context(), actor, workspace, catalog.ParseEntryID(r.PathValue("entryId")), input)
	if err != nil {
		h.saleProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sale": saleJSON(v), "stock": stockJSON(v.Stock)})
}

func (h *Handler) previewInventorySale(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.inventoryActor(w, r, "inventory:update", true)
	if !ok {
		return
	}
	var body inventorySaleRequest
	if !h.decodeInvitationBody(w, r, &body) {
		return
	}
	input, err := body.input()
	if err != nil {
		h.saleProblem(w, r, err)
		return
	}
	v, err := h.inventory.(inventorySalePreviewService).PreviewSale(r.Context(), actor, workspace, catalog.ParseEntryID(r.PathValue("entryId")), input)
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
