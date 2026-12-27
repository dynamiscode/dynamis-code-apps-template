package uiapi

import (
	"context"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	platformid "example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type financeCardService interface {
	ListCards(context.Context, identity.Principal, identity.WorkspaceID) ([]finance.Card, error)
	GetCard(context.Context, identity.Principal, identity.WorkspaceID, int64) (finance.Card, []finance.CardCorrection, error)
	CreateCard(context.Context, identity.Principal, identity.WorkspaceID, finance.CardCreateInput) (finance.Card, error)
	CorrectCard(context.Context, identity.Principal, identity.WorkspaceID, int64, finance.CardCorrectionInput) error
	PreviewCardCorrection(context.Context, identity.Principal, identity.WorkspaceID, int64, finance.CardCorrectionInput) (finance.CardCorrectionPreview, error)
	PreviewCardPayment(context.Context, identity.Principal, identity.WorkspaceID, int64, finance.CardPaymentInput) (finance.CardPaymentPreview, error)
	PayCard(context.Context, identity.Principal, identity.WorkspaceID, int64, finance.CardPaymentInput) (finance.CardPaymentPreview, error)
	PreviewCardStatement(context.Context, identity.Principal, identity.WorkspaceID, int64, finance.CardStatementInput) (finance.CardStatementPreview, error)
	ConfirmCardStatement(context.Context, identity.Principal, identity.WorkspaceID, int64, finance.CardStatementInput) (finance.CardStatementPreview, error)
	ListCardPayments(context.Context, identity.Principal, identity.WorkspaceID, int64) ([]finance.CardPayment, error)
	ListCardStatements(context.Context, identity.Principal, identity.WorkspaceID, int64) ([]finance.CardStatement, error)
}

type financeCardView struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Currency          string `json:"currency"`
	OpeningOn         string `json:"openingOn"`
	OpeningAmount     string `json:"openingAmount"`
	CurrentLiability  string `json:"currentLiability"`
	LiabilityAsOf     string `json:"liabilityAsOf"`
	OpeningReference  string `json:"openingReference"`
	OpeningReason     string `json:"openingReason"`
	EvidenceFileID    string `json:"evidenceFileId,omitempty"`
	EvidenceAvailable *bool  `json:"evidenceAvailable,omitempty"`
	CreatedAt         string `json:"createdAt"`
	Revision          int64  `json:"revision"`
}

func cardView(card finance.Card, locale string) financeCardView {
	evidenceFileID := ""
	if card.EvidenceFileID != 0 {
		evidenceFileID = platformid.EncodeKey(platformid.TypeFile, card.EvidenceFileID)
	}
	return financeCardView{ID: strconv.FormatInt(card.ID, 10), Name: card.Name, Currency: card.Currency, OpeningOn: card.OpeningOn, OpeningAmount: transactions.FormatAmount(card.OpeningAmountMinor, card.Currency, locale), CurrentLiability: transactions.FormatAmount(card.CurrentLiabilityMinor, card.Currency, locale), LiabilityAsOf: card.LiabilityAsOf, OpeningReference: card.OpeningReference, OpeningReason: card.OpeningReason, EvidenceFileID: evidenceFileID, EvidenceAvailable: card.EvidenceAvailable, CreatedAt: card.CreatedAt, Revision: card.Revision}
}

func (h *Handler) financeCardsContext(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	cards, err := h.financeCards.ListCards(r.Context(), actor, workspace)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	views := make([]financeCardView, 0, len(cards))
	for _, card := range cards {
		views = append(views, cardView(card, locale))
	}
	_, createErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:create")
	_, currencyErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "currencies:read")
	canCreate := createErr == nil && currencyErr == nil && (actor.Role == identity.Owner || actor.Role == identity.Admin)
	writeJSON(w, http.StatusOK, map[string]any{"cards": views, "canCreate": canCreate, "locale": locale})
}

func (h *Handler) financeCardDetail(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("cardId"), 10, 64)
	if err != nil || id <= 0 {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	card, corrections, err := h.financeCards.GetCard(r.Context(), actor, workspace, id)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	type correctionView struct {
		ID          string `json:"id"`
		Amount      string `json:"amount"`
		EffectiveOn string `json:"effectiveOn"`
		Reason      string `json:"reason"`
		CreatedAt   string `json:"createdAt"`
	}
	views := make([]correctionView, 0, len(corrections))
	for _, correction := range corrections {
		views = append(views, correctionView{ID: strconv.FormatInt(correction.ID, 10), Amount: transactions.FormatAmount(correction.AmountMinor, card.Currency, locale), EffectiveOn: correction.EffectiveOn, Reason: correction.Reason, CreatedAt: correction.CreatedAt})
	}
	_, updateErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:update")
	canCorrect := updateErr == nil && (actor.Role == identity.Owner || actor.Role == identity.Admin)
	payments, err := h.financeCards.ListCardPayments(r.Context(), actor, workspace, id)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	statements, err := h.financeCards.ListCardStatements(r.Context(), actor, workspace, id)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	paymentViews := make([]map[string]any, 0, len(payments))
	for _, item := range payments {
		view := map[string]any{"id": strconv.FormatInt(item.ID, 10), "accountId": finance.AccountID(item.AccountID).String(), "amount": transactions.FormatAmount(item.AmountMinor, item.Currency, locale), "currency": item.Currency, "effectiveOn": item.EffectiveOn, "reference": item.Reference, "reason": item.Reason, "createdAt": item.CreatedAt}
		if item.MovementID != 0 {
			view["movementId"] = finance.MovementID(item.MovementID).String()
		}
		paymentViews = append(paymentViews, view)
	}
	statementViews := make([]map[string]any, 0, len(statements))
	for _, item := range statements {
		format := func(amount int64) string { return transactions.FormatAmount(amount, item.Currency, locale) }
		var minimumPayment *string
		if item.MinimumPayment != nil {
			value := format(*item.MinimumPayment)
			minimumPayment = &value
		}
		category := ""
		if item.CategoryID != 0 {
			category = transactions.CategoryID(item.CategoryID).String()
		}
		statementViews = append(statementViews, map[string]any{"id": strconv.FormatInt(item.ID, 10), "statementOn": item.StatementOn, "calculatedBalance": format(item.CalculatedBalance), "issuerBalance": format(item.IssuerBalance), "difference": format(item.Difference), "availableCredit": format(item.AvailableCredit), "annualRate": item.AnnualRate, "minimumPayment": minimumPayment, "dueOn": item.DueOn, "reference": item.Reference, "adjustmentType": item.AdjustmentType, "categoryId": category, "classification": item.Classification, "reason": item.Reason, "createdAt": item.CreatedAt})
	}
	result := map[string]any{"card": cardView(card, locale), "corrections": views, "payments": paymentViews, "statements": statementViews, "canCorrect": canCorrect, "canPay": card.CanUpdate, "canConfirmStatement": card.CanUpdate, "locale": locale}
	_, payableReadErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "payables:read")
	if purchases, ok := h.payables.(interface {
		ListCardPayablePurchases(context.Context, identity.Principal, identity.WorkspaceID, int64) ([]finance.CardPayablePurchase, error)
	}); ok && payableReadErr == nil {
		items, listErr := purchases.ListCardPayablePurchases(r.Context(), actor, workspace, id)
		if listErr != nil {
			h.financeError(w, r, listErr)
			return
		}
		history := make([]cardPayablePurchaseView, 0, len(items))
		for _, item := range items {
			history = append(history, cardPayablePurchaseJSON(item, locale))
		}
		result["cardPurchases"] = history
	}
	if cards, ok := h.payables.(interface {
		ListCardPurchaseCredits(context.Context, identity.Principal, identity.WorkspaceID, int64) ([]finance.CardPurchaseCredit, error)
	}); ok && payableReadErr == nil {
		items, listErr := cards.ListCardPurchaseCredits(r.Context(), actor, workspace, id)
		if listErr != nil {
			h.financeError(w, r, listErr)
			return
		}
		history := make([]cardPurchaseCreditView, 0, len(items))
		for _, item := range items {
			history = append(history, cardPurchaseCreditJSON(item, locale))
		}
		result["cardCredits"] = history
	}
	writeJSON(w, http.StatusOK, result)
}

type financeCardCreateRequest struct {
	Name           string `json:"name"`
	Currency       string `json:"currency"`
	Amount         string `json:"amount"`
	Locale         string `json:"locale"`
	OpeningOn      string `json:"openingOn"`
	Reference      string `json:"reference"`
	Reason         string `json:"reason"`
	Attested       bool   `json:"attested"`
	EvidenceFileID string `json:"evidenceFileId"`
	OperationKey   string `json:"operationKey"`
}

func (h *Handler) createFinanceCard(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:create")
	if !ok {
		return
	}
	var body financeCardCreateRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	var evidenceID int64
	if body.EvidenceFileID != "" {
		var err error
		evidenceID, err = platformid.DecodeKey(platformid.TypeFile, body.EvidenceFileID)
		if err != nil || evidenceID <= 0 {
			h.financeError(w, r, finance.ErrInvalidInput)
			return
		}
	}
	card, err := h.financeCards.CreateCard(r.Context(), actor, workspace, finance.CardCreateInput{Name: body.Name, Currency: body.Currency, Amount: body.Amount, Locale: body.Locale, OpeningOn: body.OpeningOn, Reference: body.Reference, Reason: body.Reason, Attested: body.Attested, EvidenceFileID: evidenceID, OperationKey: body.OperationKey})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "id": strconv.FormatInt(card.ID, 10)})
}

type financeCardCorrectionRequest struct {
	Amount       string `json:"amount"`
	Locale       string `json:"locale"`
	EffectiveOn  string `json:"effectiveOn"`
	Reason       string `json:"reason"`
	OperationKey string `json:"operationKey"`
	Revision     int64  `json:"revision"`
}

func (h *Handler) previewFinanceCardCorrection(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("cardId"), 10, 64)
	if err != nil || id <= 0 {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	var body financeCardCorrectionRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	preview, err := h.financeCards.PreviewCardCorrection(r.Context(), actor, workspace, id, finance.CardCorrectionInput{Amount: body.Amount, Locale: body.Locale, EffectiveOn: body.EffectiveOn, Reason: body.Reason, OperationKey: body.OperationKey, Revision: body.Revision})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	format := func(amount int64) string { return transactions.FormatAmount(amount, preview.Currency, body.Locale) }
	writeJSON(w, http.StatusOK, map[string]any{
		"revision": preview.Revision, "original": format(preview.Original),
		"currentRecorded": format(preview.CurrentRecorded), "proposedRecorded": format(preview.ProposedRecorded),
		"delta": format(preview.Delta), "beforeEffective": format(preview.BeforeEffective),
		"afterEffective": format(preview.AfterEffective), "currency": preview.Currency, "effectiveOn": preview.EffectiveOn,
	})
}

func (h *Handler) correctFinanceCard(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("cardId"), 10, 64)
	if err != nil || id <= 0 {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	var body financeCardCorrectionRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	if err := h.financeCards.CorrectCard(r.Context(), actor, workspace, id, finance.CardCorrectionInput{Amount: body.Amount, Locale: body.Locale, EffectiveOn: body.EffectiveOn, Reason: body.Reason, OperationKey: body.OperationKey, Revision: body.Revision}); err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
