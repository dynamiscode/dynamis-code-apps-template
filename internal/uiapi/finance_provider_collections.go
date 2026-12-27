package uiapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	platformid "example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type providerCollectionService interface {
	IdentifyProviderCollection(context.Context, identity.Principal, identity.WorkspaceID, finance.ProviderCollectionInput) (finance.ProviderCollection, error)
	ListProviderCollectionsPage(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableID, int64) ([]finance.ProviderCollection, error)
	SettleProviderCollections(context.Context, identity.Principal, identity.WorkspaceID, finance.ProviderSettlementInput) (finance.ProviderSettlement, error)
	GetProviderSettlement(context.Context, identity.Principal, identity.WorkspaceID, int64) (finance.ProviderSettlement, []finance.ProviderCollection, error)
	GetProviderCollectionsByIDs(context.Context, identity.Principal, identity.WorkspaceID, []int64) ([]finance.ProviderCollection, error)
	GetProviderCollection(context.Context, identity.Principal, identity.WorkspaceID, int64) (finance.ProviderCollection, error)
}

type providerCollectionEvidenceService interface {
	ListCollectionAttestations(context.Context, identity.Principal, identity.WorkspaceID, int64) ([]finance.CollectionAttestation, error)
}

type providerCollectionRequest struct {
	Amount              string `json:"amount"`
	Currency            string `json:"currency"`
	CollectedOn         string `json:"collectedOn"`
	Provider            string `json:"provider"`
	ProviderReference   string `json:"providerReference"`
	ProviderAccount     string `json:"providerAccount"`
	ProviderEnvironment string `json:"providerEnvironment"`
	ProviderObjectType  string `json:"providerObjectType"`
	Reason              string `json:"reason"`
	OperationKey        string `json:"operationKey"`
}
type providerSettlementLineRequest struct {
	Kind           string `json:"kind"`
	Amount         string `json:"amount"`
	Category       string `json:"category"`
	CategoryID     string `json:"categoryId"`
	Classification string `json:"classification"`
	Reference      string `json:"reference"`
}
type providerSettlementRequest struct {
	AccountID        string                          `json:"accountId"`
	CollectionIDs    []string                        `json:"collectionIds"`
	SettledOn        string                          `json:"settledOn"`
	Fee              string                          `json:"fee"`
	Adjustment       string                          `json:"adjustment"`
	AdjustmentReason string                          `json:"adjustmentReason"`
	Lines            []providerSettlementLineRequest `json:"lines"`
	Amount           string                          `json:"amount"`
	Currency         string                          `json:"currency"`
	Reference        string                          `json:"reference"`
	Reason           string                          `json:"reason"`
	ExpectedRevision string                          `json:"expectedRevision"`
	OperationKey     string                          `json:"operationKey"`
}

func (h *Handler) providerCollections(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	service, ok := h.receivables.(providerCollectionService)
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	var id finance.ReceivableID
	if raw := r.PathValue("receivableId"); raw != "" {
		var err error
		id, err = finance.ParseReceivableID(raw)
		if err != nil {
			h.receivableError(w, r, identity.ErrNotFound)
			return
		}
	}
	locale := txnLocale(h, r, session, workspace)
	views := make([]map[string]any, 0)
	var after int64
	if raw := r.URL.Query().Get("after"); raw != "" {
		var err error
		after, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || after < 0 {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
	}
	var items []finance.ProviderCollection
	var err error
	if raw := r.URL.Query()["id"]; len(raw) > 0 {
		ids := make([]int64, 0, len(raw))
		for _, s := range raw {
			n, e := strconv.ParseInt(s, 10, 64)
			if e != nil || n <= 0 {
				h.receivableError(w, r, finance.ErrInvalidInput)
				return
			}
			ids = append(ids, n)
		}
		items, err = service.GetProviderCollectionsByIDs(r.Context(), actor, workspace, ids)
	} else {
		items, err = service.ListProviderCollectionsPage(r.Context(), actor, workspace, id, after)
	}
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	evidenceService, hasEvidence := h.receivables.(providerCollectionEvidenceService)
	refundService, hasRefunds := h.receivables.(providerRefundService)
	for _, item := range items {
		var settlement any
		if item.SettlementID != nil {
			settlement = strconv.FormatInt(*item.SettlementID, 10)
		}
		reconciliationRequired := item.ReconciliationRequired
		view := map[string]any{"clientName": item.ClientName, "id": strconv.FormatInt(item.ID, 10), "receivableId": item.ReceivableID.String(), "amount": transactions.FormatAmount(item.AmountMinor, item.Currency, locale), "amountMinor": strconv.FormatInt(item.AmountMinor, 10), "currency": item.Currency, "collectedOn": item.CollectedOn, "provider": item.Provider, "providerReference": item.ProviderReference, "providerAccount": item.ProviderAccount, "providerEnvironment": item.ProviderEnvironment, "providerObjectType": item.ProviderObjectType, "reason": item.Reason, "settlementId": settlement, "reconciliationRequired": reconciliationRequired, "createdAt": item.CreatedAt}
		attestations := []map[string]any{}
		if hasEvidence {
			records, err := evidenceService.ListCollectionAttestations(r.Context(), actor, workspace, item.ID)
			if err != nil {
				h.receivableError(w, r, err)
				return
			}
			for _, record := range records {
				row := map[string]any{"id": strconv.FormatInt(record.ID, 10), "amount": transactions.FormatAmount(record.AmountMinor, record.Currency, locale), "currency": record.Currency, "evidenceReference": record.EvidenceReference, "reason": record.Reason, "createdBy": record.CreatedBy, "createdAt": record.CreatedAt}
				if record.EvidenceAvailable != nil {
					row["evidenceAvailable"] = *record.EvidenceAvailable
				}
				if record.FileID != "" {
					row["fileId"] = record.FileID
				}
				if record.File != nil {
					row["file"] = map[string]any{"id": record.File.ID, "originalName": record.File.OriginalName, "detectedMime": record.File.DetectedMIME, "size": record.File.Size}
				}
				attestations = append(attestations, row)
			}
		}
		view["attestations"] = attestations
		refundViews := []map[string]any{}
		if hasRefunds {
			refunds, err := refundService.ListProviderRefunds(r.Context(), actor, workspace, item.ID)
			if errors.Is(err, finance.ErrConflict) {
				reconciliationRequired = true
			} else if err != nil {
				h.receivableError(w, r, err)
				return
			} else {
				remaining := item.AmountMinor
				for _, refund := range refunds {
					if refund.Currency != item.Currency || refund.AmountMinor < 0 || refund.AmountMinor > remaining {
						h.receivableError(w, r, finance.ErrConflict)
						return
					}
					remaining -= refund.AmountMinor
					accountID, movementID := "", ""
					if refund.AccountID != nil {
						accountID = refund.AccountID.String()
					}
					if refund.MovementID != nil {
						movementID = refund.MovementID.String()
					}
					refundViews = append(refundViews, map[string]any{"id": strconv.FormatInt(refund.ID, 10), "amount": transactions.FormatAmount(refund.AmountMinor, refund.Currency, locale), "currency": refund.Currency, "effectiveOn": refund.EffectiveOn, "reference": refund.Reference, "reason": refund.Reason, "accountId": accountID, "movementId": movementID, "createdAt": refund.CreatedAt})
				}
				if item.SettlementID == nil && !reconciliationRequired {
					view["inTransit"] = transactions.FormatAmount(remaining, item.Currency, locale)
					view["inTransitMinor"] = strconv.FormatInt(remaining, 10)
				}
			}
		}
		view["refunds"] = refundViews
		view["reconciliationRequired"] = reconciliationRequired
		views = append(views, view)
	}
	nextCursor := ""
	if len(items) == 100 && len(r.URL.Query()["id"]) == 0 {
		nextCursor = strconv.FormatInt(items[len(items)-1].ID, 10)
	}
	_, updateErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:update")
	_, createErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "transactions:create")
	writeJSON(w, http.StatusOK, map[string]any{"collections": views, "canIdentify": updateErr == nil, "canSettle": updateErr == nil && createErr == nil, "canRefund": updateErr == nil && createErr == nil && (actor.Role == identity.Owner || actor.Role == identity.Admin), "canAttest": updateErr == nil && (actor.Role == identity.Owner || actor.Role == identity.Admin), "nextCursor": nextCursor})
}

func (h *Handler) identifyProviderCollection(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := finance.ParseReceivableID(r.PathValue("receivableId"))
	if err != nil {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	var b providerCollectionRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	service, ok := h.receivables.(providerCollectionService)
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	result, err := service.IdentifyProviderCollection(r.Context(), actor, workspace, finance.ProviderCollectionInput{ReceivableID: id, Amount: b.Amount, Currency: b.Currency, Locale: txnLocale(h, r, session, workspace), CollectedOn: b.CollectedOn, Provider: b.Provider, ProviderReference: b.ProviderReference, ProviderAccount: b.ProviderAccount, ProviderEnvironment: b.ProviderEnvironment, ProviderObjectType: b.ProviderObjectType, Reason: b.Reason, OperationKey: b.OperationKey})
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": strconv.FormatInt(result.ID, 10)})
}

func (h *Handler) providerCollectionReview(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	_, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("collectionId"), 10, 64)
	if err != nil || id <= 0 {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	service, ok := h.receivables.(providerCollectionService)
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	collection, err := service.GetProviderCollection(r.Context(), actor, workspace, id)
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	if collection.Provider != "stripe" {
		writeJSON(w, http.StatusOK, map[string]any{"status": "not-applicable"})
		return
	}
	lookup, ok := h.financeStripe.(interface {
		LookupStripeReview(context.Context, identity.Principal, identity.WorkspaceID, string, string, string, string) (finance.StripeReview, error)
	})
	if !ok {
		writeProblem(w, http.StatusServiceUnavailable, "review-unavailable", "Provider review is unavailable.", requestID(r))
		return
	}
	review, err := lookup.LookupStripeReview(r.Context(), actor, workspace, collection.ProviderAccount, collection.ProviderEnvironment, collection.ProviderObjectType, collection.ProviderReference)
	if errors.Is(err, identity.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "unmatched"})
		return
	}
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "matched", "providerStatus": review.ProviderStatus, "reconciliationStatus": review.ReconciliationStatus})
}

func (h *Handler) attestStripeCollection(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("collectionId"), 10, 64)
	if err != nil || id <= 0 {
		h.receivableError(w, r, finance.ErrInvalidInput)
		return
	}
	var b struct {
		Amount            string `json:"amount"`
		Currency          string `json:"currency"`
		EvidenceReference string `json:"evidenceReference"`
		Reason            string `json:"reason"`
		OperationKey      string `json:"operationKey"`
		FileID            string `json:"fileId"`
		Attested          bool   `json:"attested"`
	}
	if !decodeTxnBody(w, r, &b) {
		return
	}
	var fileID int64
	if b.FileID != "" {
		fileID, err = platformid.DecodeKey(platformid.TypeFile, b.FileID)
		if err != nil {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
	}
	service, ok := h.receivables.(interface {
		AttestStripeCollection(context.Context, identity.Principal, identity.WorkspaceID, int64, finance.StripeCollectionAttestation) error
	})
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	err = service.AttestStripeCollection(r.Context(), actor, workspace, id, finance.StripeCollectionAttestation{Amount: b.Amount, Currency: b.Currency, Locale: txnLocale(h, r, session, workspace), EvidenceReference: b.EvidenceReference, Reason: b.Reason, OperationKey: b.OperationKey, FileID: fileID, Attested: b.Attested})
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "attested"})
}

func (h *Handler) providerSettlement(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("settlementId"), 10, 64)
	if err != nil || id <= 0 {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	service, ok := h.receivables.(providerCollectionService)
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	settlement, collections, err := service.GetProviderSettlement(r.Context(), actor, workspace, id)
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	lines := make([]map[string]any, 0, len(settlement.Lines))
	for _, line := range settlement.Lines {
		categoryID := ""
		if line.CategoryID != 0 {
			categoryID = line.CategoryID.String()
		}
		lines = append(lines, map[string]any{"kind": line.Kind, "amount": transactions.FormatAmount(line.AmountMinor, settlement.Currency, locale), "category": line.Category, "categoryId": categoryID, "classification": line.Classification, "reference": line.Reference})
	}
	items := make([]map[string]any, 0, len(collections))
	for _, item := range collections {
		items = append(items, map[string]any{"id": strconv.FormatInt(item.ID, 10), "receivableId": item.ReceivableID.String(), "amount": transactions.FormatAmount(item.AmountMinor, item.Currency, locale), "currency": item.Currency, "collectedOn": item.CollectedOn, "provider": item.Provider, "providerReference": item.ProviderReference, "providerAccount": item.ProviderAccount, "providerEnvironment": item.ProviderEnvironment, "providerObjectType": item.ProviderObjectType, "reconciliationRequired": item.ReconciliationRequired})
	}
	result := map[string]any{"id": strconv.FormatInt(settlement.ID, 10), "accountId": settlement.AccountID.String(), "movementId": settlement.MovementID.String(), "gross": transactions.FormatAmount(settlement.GrossMinor, settlement.Currency, locale), "fee": transactions.FormatAmount(settlement.FeeMinor, settlement.Currency, locale), "adjustment": transactions.FormatAmount(settlement.AdjustmentMinor, settlement.Currency, locale), "net": transactions.FormatAmount(settlement.NetMinor, settlement.Currency, locale), "currency": settlement.Currency, "settledOn": settlement.SettledOn, "reference": settlement.Reference, "reason": settlement.Reason, "createdAt": settlement.CreatedAt, "reconciliationRequired": settlement.ReconciliationRequired, "lines": lines, "collections": items}
	if settlement.ReconciliationRequired {
		result["gross"], result["fee"], result["adjustment"], result["net"] = nil, nil, nil, nil
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) previewProviderSettlement(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	var b providerSettlementRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	if len(b.CollectionIDs) == 0 || len(b.CollectionIDs) > 500 || len(b.Lines) > 500 {
		h.receivableError(w, r, finance.ErrInvalidInput)
		return
	}
	ids := make([]int64, 0, len(b.CollectionIDs))
	for _, raw := range b.CollectionIDs {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
		ids = append(ids, id)
	}
	service, ok := h.receivables.(providerCollectionService)
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	collections, err := service.GetProviderCollectionsByIDs(r.Context(), actor, workspace, ids)
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	add := func(a, b int64) (int64, bool) {
		if b > 0 && a > math.MaxInt64-b || b < 0 && a < math.MinInt64-b {
			return 0, false
		}
		return a + b, true
	}
	var gross, fee, adjustment int64
	refundService, ok := h.receivables.(providerRefundService)
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	for _, c := range collections {
		if c.ReconciliationRequired {
			h.receivableError(w, r, finance.ErrConflict)
			return
		}
		if c.Currency != b.Currency {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
		refunds, err := refundService.ListProviderRefunds(r.Context(), actor, workspace, c.ID)
		if err != nil {
			h.receivableError(w, r, err)
			return
		}
		remaining := c.AmountMinor
		for _, refund := range refunds {
			if refund.Currency != c.Currency || refund.AmountMinor < 0 || refund.AmountMinor > remaining {
				h.receivableError(w, r, finance.ErrConflict)
				return
			}
			remaining -= refund.AmountMinor
		}
		var valid bool
		gross, valid = add(gross, remaining)
		if !valid {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
	}
	locale := txnLocale(h, r, session, workspace)
	for _, line := range b.Lines {
		raw := strings.TrimSpace(line.Amount)
		negative := strings.HasPrefix(raw, "-")
		raw = strings.TrimPrefix(raw, "-")
		amount, e := transactions.ParseAmount(raw, b.Currency, locale)
		if e != nil || amount <= 0 || line.Kind != "fee" && line.Kind != "adjustment" || negative && line.Kind == "fee" {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
		if negative {
			amount = -amount
		}
		var valid bool
		if line.Kind == "fee" {
			fee, valid = add(fee, amount)
		} else {
			adjustment, valid = add(adjustment, amount)
		}
		if !valid {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
	}
	net, valid := add(gross, -fee)
	if valid {
		net, valid = add(net, adjustment)
	}
	amount, e := transactions.ParseAmount(b.Amount, b.Currency, locale)
	if !valid || e != nil || amount <= 0 || net != amount {
		h.receivableError(w, r, finance.ErrInvalidInput)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"gross": transactions.FormatAmount(gross, b.Currency, locale), "fee": transactions.FormatAmount(fee, b.Currency, locale), "adjustment": transactions.FormatAmount(adjustment, b.Currency, locale), "net": transactions.FormatAmount(net, b.Currency, locale), "currency": b.Currency})
}

func (h *Handler) settleProviderCollections(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	var b providerSettlementRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	account, err := finance.ParseAccountID(b.AccountID)
	if err != nil {
		h.receivableError(w, r, finance.ErrInvalidInput)
		return
	}
	ids := make([]int64, 0, len(b.CollectionIDs))
	for _, raw := range b.CollectionIDs {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
		ids = append(ids, id)
	}
	service, ok := h.receivables.(providerCollectionService)
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	lines := make([]finance.ProviderSettlementLineInput, 0, len(b.Lines))
	for _, line := range b.Lines {
		var categoryID transactions.CategoryID
		if line.CategoryID != "" {
			categoryID, err = transactions.ParseCategoryID(line.CategoryID)
			if err != nil {
				h.receivableError(w, r, finance.ErrInvalidInput)
				return
			}
		}
		lines = append(lines, finance.ProviderSettlementLineInput{Kind: line.Kind, Amount: line.Amount, Category: line.Category, CategoryID: categoryID, Classification: line.Classification, Reference: line.Reference})
	}
	revision, err := strconv.ParseInt(b.ExpectedRevision, 10, 64)
	if err != nil || revision < 0 {
		h.receivableError(w, r, finance.ErrInvalidInput)
		return
	}
	result, err := service.SettleProviderCollections(r.Context(), actor, workspace, finance.ProviderSettlementInput{AccountID: account, CollectionIDs: ids, SettledOn: b.SettledOn, Fee: b.Fee, Adjustment: b.Adjustment, AdjustmentReason: b.AdjustmentReason, Lines: lines, Amount: b.Amount, Currency: b.Currency, Locale: txnLocale(h, r, session, workspace), Reference: b.Reference, Reason: b.Reason, ExpectedRevision: revision, OperationKey: b.OperationKey})
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": strconv.FormatInt(result.ID, 10), "movementId": result.MovementID.String()})
}
