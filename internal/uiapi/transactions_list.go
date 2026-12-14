package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

// Transactions list contract (DCS-406): the browser returns only to
// /workspaces/$workspaceId/transactions. Go owns the list via
// GET /_internal/ui/v1/workspaces/{workspaceId}/transactions (search,
// filters, sort, paging, detail entry, and create-form facts; amounts arrive
// already formatted by Go) and the session+CSRF mutations POST on the same
// path (create, including refund/replace corrections), POST .../{entryId}/void,
// and POST .../{entryId}/update-field. The BFF carries no permission rule:
// Go rechecks transactions:read (full list) or transactions:create
// (create-only form) on the read and the domain service rechecks every
// mutation, exactly as the legacy page.

type transactionService interface {
	ListPage(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, filter transactions.ListFilter) ([]transactions.Entry, int, error)
	Summary(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, filter transactions.ListFilter) ([]transactions.SummaryRow, error)
	Facets(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, filter transactions.ListFilter) (map[string][]transactions.FacetCount, error)
	EntriesByID(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, ids []transactions.EntryID) (map[transactions.EntryID]transactions.Entry, error)
	RefundCounts(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, receipts []transactions.EntryID) (map[transactions.EntryID]int, error)
	Currencies(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]currency.Currency, error)
	ListMethods(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]transactions.Method, error)
	ListFilterMethods(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]transactions.Method, error)
	Categories(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]transactions.Category, error)
	Today(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (string, error)
	Create(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input transactions.Input) (transactions.Entry, error)
	Void(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entryID transactions.EntryID, reason, kind string) (transactions.Entry, error)
	Update(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entryID transactions.EntryID, input transactions.UpdateInput) (transactions.Entry, error)
}

type transactionClients interface {
	List(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input clients.ListInput) (clients.Page, error)
	DisplayNamesByID(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, ids []clients.ClientID) (map[clients.ClientID]string, error)
}

// WithTransactions enables the transactions list operations backed by the
// transactions service (and optionally the clients picker service). Without
// it the operations stay unavailable (404), matching the legacy page
// registration.
func WithTransactions(service transactionService, clientService transactionClients) Option {
	return func(h *Handler) {
		h.transactions = service
		h.txnClients = clientService
	}
}

type transactionEntryJSON struct {
	ID                string `json:"id"`
	Revision          int64  `json:"revision"`
	Description       string `json:"description"`
	Direction         string `json:"direction"`
	AmountMinor       int64  `json:"amountMinor"`
	AmountFormatted   string `json:"amountFormatted"`
	Currency          string `json:"currency"`
	PaymentMethod     string `json:"paymentMethod"`
	PaymentMethodName string `json:"paymentMethodName"`
	OccurredOn        string `json:"occurredOn"`
	ClientID          string `json:"clientId"`
	ClientName        string `json:"clientName"`
	CategoryID        string `json:"categoryId"`
	CategoryName      string `json:"categoryName"`
	Note              string `json:"note"`
	CreatedBy         int64  `json:"createdBy"`
	AuthorName        string `json:"authorName"`
	CreatedAt         string `json:"createdAt"`
	VoidedBy          int64  `json:"voidedBy"`
	VoiderName        string `json:"voiderName"`
	VoidedAt          string `json:"voidedAt"`
	VoidReason        string `json:"voidReason"`
	ReplacesEntryID   string `json:"replacesEntryId"`
	RefundOfEntryID   string `json:"refundOfEntryId"`
	RefundCount       int    `json:"refundCount"`
	CanUpdate         bool   `json:"canUpdate"`
	CanVoid           bool   `json:"canVoid"`
	DetailOnly        bool   `json:"detailOnly"`
}

type transactionCurrencyJSON struct {
	Code     string `json:"code"`
	Decimals int    `json:"decimals"`
	Default  bool   `json:"default"`
	Usable   bool   `json:"usable"`
}

type transactionMethodJSON struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

type transactionCategoryJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

type transactionClientOptionJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type transactionSummaryJSON struct {
	Currency    string `json:"currency"`
	Direction   string `json:"direction"`
	Count       int64  `json:"count"`
	AmountMinor int64  `json:"amountMinor"`
}

type transactionsContextJSON struct {
	WorkspaceID     int64                         `json:"workspaceId"`
	Mode            string                        `json:"mode"`
	Locale          string                        `json:"locale"`
	Entries         []transactionEntryJSON        `json:"entries"`
	Summary         []transactionSummaryJSON      `json:"summary"`
	Facets          map[string][]facetCountJSON   `json:"facets"`
	Total           int                           `json:"total"`
	Page            int                           `json:"page"`
	Limit           int                           `json:"limit"`
	CanRead         bool                          `json:"canRead"`
	CanCreate       bool                          `json:"canCreate"`
	Detail          *transactionEntryJSON         `json:"detail"`
	DetailSource    *transactionEntryJSON         `json:"detailSource"`
	DetailAvailable bool                          `json:"detailAvailable"`
	Today           string                        `json:"today"`
	DefaultCurrency string                        `json:"defaultCurrency"`
	Currencies      []transactionCurrencyJSON     `json:"currencies"`
	Methods         []transactionMethodJSON       `json:"methods"`
	FilterMethods   []transactionMethodJSON       `json:"filterMethods"`
	Categories      []transactionCategoryJSON     `json:"categories"`
	ClientOptions   []transactionClientOptionJSON `json:"clientOptions"`
	ClientPage      int                           `json:"clientPage"`
	ClientTotal     int                           `json:"clientTotal"`
}

func txnWorkspaceID(w http.ResponseWriter, r *http.Request) (identity.WorkspaceID, bool) {
	parsed, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return 0, false
	}
	return identity.WorkspaceID(parsed), true
}

var txnQueryKeys = map[string]bool{
	"q": true, "direction": true, "payment_method": true, "category_id": true,
	"client_id": true, "entry_id": true, "refund_of_entry_id": true,
	"from": true, "to": true, "sort": true, "order": true, "page": true, "limit": true,
	"details": true, "client_q": true, "client_page": true,
}

type txnListQuery struct {
	filter     transactions.ListFilter
	search     string
	detailID   string
	clientQ    string
	clientPage int
}

func parseTxnListQuery(w http.ResponseWriter, r *http.Request) (txnListQuery, bool) {
	fail := func() (txnListQuery, bool) {
		writeProblem(w, http.StatusBadRequest, "invalid-transactions-query", "The transaction list selection is invalid.", requestID(r))
		return txnListQuery{}, false
	}
	query := r.URL.Query()
	for key, entries := range query {
		if !txnQueryKeys[key] || len(entries) != 1 {
			return fail()
		}
	}
	out := txnListQuery{clientPage: 1}
	out.filter = transactions.ListFilter{Page: 1, Limit: 100}
	out.search = strings.TrimSpace(query.Get("q"))
	if utf8.RuneCountInString(out.search) > 200 {
		return fail()
	}
	out.filter.Search = out.search
	out.filter.Direction = query.Get("direction")
	if out.filter.Direction != "" && out.filter.Direction != "in" && out.filter.Direction != "out" {
		return fail()
	}
	out.filter.PaymentMethod = query.Get("payment_method")
	if len(out.filter.PaymentMethod) > 128 {
		return fail()
	}
	out.filter.From = query.Get("from")
	out.filter.To = query.Get("to")
	for _, d := range []string{out.filter.From, out.filter.To} {
		if d != "" {
			parsed, err := time.Parse("2006-01-02", d)
			if err != nil || parsed.Format("2006-01-02") != d {
				return fail()
			}
		}
	}
	if out.filter.From != "" && out.filter.To != "" && out.filter.From > out.filter.To {
		return fail()
	}
	out.filter.Sort = query.Get("sort")
	switch out.filter.Sort {
	case "", "date", "direction", "amount", "method", "category", "client", "note", "status":
	default:
		return fail()
	}
	out.filter.Order = query.Get("order")
	if out.filter.Order != "" && out.filter.Order != "asc" && out.filter.Order != "desc" {
		return fail()
	}
	if raw := query.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 1000000 {
			return fail()
		}
		out.filter.Page = n
	}
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			return fail()
		}
		out.filter.Limit = n
	}
	if v := query.Get("category_id"); v != "" {
		id, err := transactions.ParseCategoryID(v)
		if err != nil {
			return fail()
		}
		out.filter.CategoryID = id
	}
	if v := query.Get("client_id"); v != "" {
		id, err := clients.ParseClientID(v)
		if err != nil {
			return fail()
		}
		out.filter.ClientID = id
	}
	if v := query.Get("entry_id"); v != "" {
		id, err := transactions.ParseEntryID(v)
		if err != nil {
			return fail()
		}
		out.filter.EntryID = id
	}
	if v := query.Get("refund_of_entry_id"); v != "" {
		id, err := transactions.ParseEntryID(v)
		if err != nil {
			return fail()
		}
		out.filter.RefundOfEntryID = id
	}
	out.detailID = query.Get("details")
	out.clientQ = strings.TrimSpace(query.Get("client_q"))
	if utf8.RuneCountInString(out.clientQ) > 200 {
		return fail()
	}
	if raw := query.Get("client_page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > clients.MaxListPage {
			return fail()
		}
		out.clientPage = n
	}
	return out, true
}

func (h *Handler) txnActor(w http.ResponseWriter, r *http.Request, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Session, identity.Principal, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Session{}, identity.Principal{}, false
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permission)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "transactions-denied", "The requested workspace is not available.", requestID(r))
		return identity.Session{}, identity.Principal{}, false
	}
	return session, principal, true
}

func txnLocale(h *Handler, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) string {
	if summaries, err := h.identity.ListWorkspaces(r.Context(), session.UserID); err == nil {
		for _, s := range summaries {
			if s.ID == workspaceID && s.Locale != "" {
				return s.Locale
			}
		}
	}
	if profile, err := h.identity.GetUserProfile(r.Context(), session.UserID); err == nil && profile.Locale != "" {
		return profile.Locale
	}
	return "en"
}

func (h *Handler) txnEntryJSON(r *http.Request, principal identity.Principal, workspaceID identity.WorkspaceID, entry transactions.Entry, locale string, clientNames map[clients.ClientID]string, memberNames map[identity.UserID]string, refundCounts map[transactions.EntryID]int, updatePlan, voidPlan identity.ResourceAccessPlan, hasUpdate, hasVoid bool, detailOnly bool) transactionEntryJSON {
	out := transactionEntryJSON{
		ID: entry.ID.String(), Revision: entry.Revision, Description: entry.Description,
		Direction: entry.Direction, AmountMinor: entry.AmountMinor,
		AmountFormatted: transactions.FormatAmount(entry.AmountMinor, entry.Currency, locale),
		Currency:        entry.Currency, PaymentMethod: entry.PaymentMethod, PaymentMethodName: entry.PaymentMethodName,
		OccurredOn: entry.OccurredOn, CategoryName: entry.CategoryName, Note: entry.Note,
		CreatedBy: int64(entry.CreatedBy), AuthorName: memberNames[entry.CreatedBy],
		CreatedAt: entry.CreatedAt.Format(time.RFC3339),
		VoidedBy:  int64(entry.VoidedBy), VoiderName: memberNames[entry.VoidedBy],
		VoidedAt: entry.VoidedAt, VoidReason: entry.VoidReason,
		RefundCount: refundCounts[entry.ID], DetailOnly: detailOnly,
	}
	if entry.ClientID != nil {
		out.ClientID = entry.ClientID.String()
		out.ClientName = clientNames[*entry.ClientID]
	}
	if entry.CategoryID != nil {
		out.CategoryID = entry.CategoryID.String()
	}
	if entry.ReplacesEntryID != 0 {
		out.ReplacesEntryID = entry.ReplacesEntryID.String()
	}
	if entry.RefundOfEntryID != 0 {
		out.RefundOfEntryID = entry.RefundOfEntryID.String()
	}
	attrs := identity.ResourceAttributes{CreatedBy: entry.CreatedBy}
	if entry.OwnEntry {
		attrs.CreatedBy = principal.UserID
	}
	if hasUpdate {
		out.CanUpdate = updatePlan.Allows(attrs)
	}
	if hasVoid {
		out.CanVoid = voidPlan.Allows(attrs)
	}
	return out
}

func (h *Handler) txnError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, transactions.ErrRefundReadRequired):
		writeProblem(w, http.StatusForbidden, "refund-access-required", "You need unrestricted transaction read access to create or correct a refund.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "transaction-not-found", "The requested transaction was not found.", requestID(r))
	case errors.Is(err, transactions.ErrActiveRefunds):
		writeProblem(w, http.StatusConflict, "active-refunds", "Void this receipt's active refunds first, then try again.", requestID(r))
	case errors.Is(err, transactions.ErrConflict):
		writeProblem(w, http.StatusConflict, "edit-conflict", "This entry changed. Review the current value and retry your change.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "transactions-denied", "The requested workspace is not available.", requestID(r))
	case errors.Is(err, transactions.ErrInvalidInput):
		var limit *transactions.RefundLimitError
		if errors.As(err, &limit) {
			writeProblem(w, http.StatusUnprocessableEntity, "refund-limit", "Refund exceeds the remaining amount.", requestID(r))
			return
		}
		writeProblem(w, http.StatusUnprocessableEntity, "transaction-invalid", "Check the entry details and try again.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "transactions-failed", "Transactions could not be loaded.", requestID(r))
	}
}

// transactionsListContext mirrors the legacy renderTransactions gates:
// transactions:read sees the full list; transactions:create without read
// sees only the record form; neither is denied.
func (h *Handler) transactionsListContext(w http.ResponseWriter, r *http.Request) {
	if h.transactions == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	prm := identity.Permission("transactions:read")
	secret, _ := sessionSecret(r)
	principal, readErr := h.identity.AuthenticateSessionForWorkspace(r.Context(), secret, workspaceID, prm)
	createOnly := false
	if errors.Is(readErr, identity.ErrForbidden) {
		principal, readErr = h.identity.AuthenticateSessionForWorkspace(r.Context(), secret, workspaceID, identity.Permission("transactions:create"))
		createOnly = readErr == nil
	}
	if readErr != nil {
		if errors.Is(readErr, identity.ErrMFARequired) {
			writeProblem(w, http.StatusForbidden, "mfa-required", "Multi-factor authentication is required.", requestID(r))
		} else {
			writeProblem(w, http.StatusForbidden, "transactions-denied", "The requested workspace is not available.", requestID(r))
		}
		return
	}
	locale := txnLocale(h, r, session, workspaceID)
	ctx := r.Context()
	result := transactionsContextJSON{
		WorkspaceID: int64(workspaceID), Locale: locale,
		Entries: []transactionEntryJSON{}, Summary: []transactionSummaryJSON{}, Facets: map[string][]facetCountJSON{}, Currencies: []transactionCurrencyJSON{},
		Methods: []transactionMethodJSON{}, FilterMethods: []transactionMethodJSON{},
		Categories: []transactionCategoryJSON{}, ClientOptions: []transactionClientOptionJSON{},
		CanCreate: principal.Permissions["transactions:create"],
	}
	if createOnly {
		result.Mode = "create-only"
	} else {
		result.Mode = "full"
		result.CanRead = true
	}
	// Support facts, each gated on its own read permission like the legacy page.
	if principal.Permissions["currencies:read"] {
		items, err := h.transactions.Currencies(ctx, principal, workspaceID)
		if err != nil {
			h.txnError(w, r, err)
			return
		}
		for _, item := range items {
			result.Currencies = append(result.Currencies, transactionCurrencyJSON{item.Code, item.Decimals, item.Default, transactions.CurrencyAvailable(item)})
			if item.Default {
				result.DefaultCurrency = item.Code
			}
		}
	}
	if principal.Permissions["payment_methods:read"] {
		methods, err := h.transactions.ListMethods(ctx, principal, workspaceID)
		if err != nil {
			h.txnError(w, r, err)
			return
		}
		for _, m := range methods {
			result.Methods = append(result.Methods, transactionMethodJSON{m.ID, m.Name, m.Enabled})
		}
		if !createOnly {
			filterMethods, err := h.transactions.ListFilterMethods(ctx, principal, workspaceID)
			if err != nil {
				h.txnError(w, r, err)
				return
			}
			for _, m := range filterMethods {
				result.FilterMethods = append(result.FilterMethods, transactionMethodJSON{m.ID, m.Name, m.Enabled})
			}
		}
	}
	if principal.Permissions["expense_categories:read"] {
		cats, err := h.transactions.Categories(ctx, principal, workspaceID)
		if err != nil {
			h.txnError(w, r, err)
			return
		}
		for _, c := range cats {
			result.Categories = append(result.Categories, transactionCategoryJSON{c.ID.String(), c.Name, c.Archived})
		}
	}
	if today, err := h.transactions.Today(ctx, principal, workspaceID); err == nil {
		result.Today = today
	} else {
		h.txnError(w, r, err)
		return
	}
	q, ok := parseTxnListQuery(w, r)
	if !ok {
		return
	}
	result.Page, result.Limit = q.filter.Page, q.filter.Limit
	result.ClientPage = q.clientPage
	// Client picker options (also used as the client filter picker).
	if h.txnClients != nil && principal.Permissions["clients:read"] {
		page, err := h.txnClients.List(ctx, principal, workspaceID, clients.ListInput{Page: q.clientPage, Limit: 25, Search: q.clientQ})
		if err != nil {
			h.txnError(w, r, err)
			return
		}
		result.ClientTotal = page.Total
		for _, c := range page.Clients {
			result.ClientOptions = append(result.ClientOptions, transactionClientOptionJSON{c.ID.String(), c.DisplayName})
		}
	}
	if createOnly {
		writeJSON(w, http.StatusOK, result)
		return
	}
	entries, total, err := h.transactions.ListPage(ctx, principal, workspaceID, q.filter)
	if err != nil {
		h.txnError(w, r, err)
		return
	}
	result.Total = total
	summary, err := h.transactions.Summary(ctx, principal, workspaceID, q.filter)
	if err != nil {
		h.txnError(w, r, err)
		return
	}
	for _, row := range summary {
		result.Summary = append(result.Summary, transactionSummaryJSON{row.Currency, row.Direction, row.Count, row.AmountMinor})
	}
	facets, err := h.transactions.Facets(ctx, principal, workspaceID, q.filter)
	if err != nil {
		h.txnError(w, r, err)
		return
	}
	result.Facets = facetsJSON(facets, func(entry transactions.FacetCount) facetCountJSON {
		return facetCountJSON{Value: entry.Value, Count: entry.Count}
	})
	listCount := len(entries)
	// Detail entry within list context: fetch outside the page when needed.
	var detailEntry *transactions.Entry
	if q.detailID != "" {
		if id, parseErr := transactions.ParseEntryID(q.detailID); parseErr == nil {
			for i := range entries {
				if entries[i].ID == id {
					e := entries[i]
					detailEntry = &e
					break
				}
			}
			if detailEntry == nil {
				extra, lookupErr := h.transactions.EntriesByID(ctx, principal, workspaceID, []transactions.EntryID{id})
				if lookupErr != nil {
					h.txnError(w, r, lookupErr)
					return
				}
				if e, found := extra[id]; found {
					entries = append(entries, e)
					detailEntry = &e
				}
			}
		}
	}
	// Sources for linked entries (replaces / refund-of) of every shown entry.
	sources := map[transactions.EntryID]transactions.Entry{}
	{
		want := map[transactions.EntryID]bool{}
		have := map[transactions.EntryID]bool{}
		for _, e := range entries {
			have[e.ID] = true
			if e.ReplacesEntryID != 0 {
				want[e.ReplacesEntryID] = true
			}
			if e.RefundOfEntryID != 0 {
				want[e.RefundOfEntryID] = true
			}
		}
		missing := []transactions.EntryID{}
		for id := range want {
			if !have[id] {
				missing = append(missing, id)
			}
		}
		for start := 0; start < len(missing); start += 100 {
			end := min(start+100, len(missing))
			found, lookupErr := h.transactions.EntriesByID(ctx, principal, workspaceID, missing[start:end])
			if lookupErr != nil {
				h.txnError(w, r, lookupErr)
				return
			}
			for id, e := range found {
				sources[id] = e
			}
		}
		for _, e := range entries {
			sources[e.ID] = e
		}
	}
	// Client display names.
	clientNames := map[clients.ClientID]string{}
	if h.txnClients != nil && principal.Permissions["clients:read"] {
		idsMap := map[clients.ClientID]bool{}
		for _, e := range sources {
			if e.ClientID != nil {
				idsMap[*e.ClientID] = true
			}
		}
		ids := make([]clients.ClientID, 0, len(idsMap))
		for id := range idsMap {
			ids = append(ids, id)
		}
		for start := 0; start < len(ids); start += 100 {
			end := min(start+100, len(ids))
			found, lookupErr := h.txnClients.DisplayNamesByID(ctx, principal, workspaceID, ids[start:end])
			if lookupErr != nil {
				h.txnError(w, r, lookupErr)
				return
			}
			for id, name := range found {
				clientNames[id] = name
			}
		}
	}
	// Member display names (best effort, like the legacy email fallback).
	memberNames := map[identity.UserID]string{}
	if principal.Permissions[identity.MembersRead] {
		if members, err := h.identity.ListMembers(ctx, principal); err == nil {
			for _, m := range members {
				memberNames[m.UserID] = m.Email
			}
		}
	}
	resolved := map[identity.UserID]bool{}
	nameOf := func(entry transactions.Entry) {
		for _, uid := range []identity.UserID{entry.CreatedBy, entry.VoidedBy} {
			if uid == 0 || resolved[uid] || memberNames[uid] == "" {
				continue
			}
			if profile, err := h.identity.GetUserProfile(ctx, uid); err == nil && profile.DisplayName != "" {
				memberNames[uid] = profile.DisplayName
			}
			resolved[uid] = true
		}
	}
	for _, e := range entries {
		nameOf(e)
	}
	for _, e := range sources {
		nameOf(e)
	}
	// Refund counts for receipts.
	refundCounts := map[transactions.EntryID]int{}
	{
		receiptIDs := []transactions.EntryID{}
		for _, e := range entries {
			if e.Direction == "in" {
				receiptIDs = append(receiptIDs, e.ID)
			}
		}
		for start := 0; start < len(receiptIDs); start += 100 {
			end := min(start+100, len(receiptIDs))
			counts, err := h.transactions.RefundCounts(ctx, principal, workspaceID, receiptIDs[start:end])
			if err != nil {
				h.txnError(w, r, err)
				return
			}
			for id, n := range counts {
				refundCounts[id] = n
			}
		}
	}
	updatePlan, updateErr := h.identity.PlanResourceAccess(ctx, principal, workspaceID, "transactions:update")
	if updateErr != nil && !errors.Is(updateErr, identity.ErrForbidden) {
		h.txnError(w, r, updateErr)
		return
	}
	voidPlan, voidErr := h.identity.PlanResourceAccess(ctx, principal, workspaceID, "transactions:void")
	if voidErr != nil && !errors.Is(voidErr, identity.ErrForbidden) {
		h.txnError(w, r, voidErr)
		return
	}
	hasUpdate, hasVoid := updateErr == nil, voidErr == nil
	for i, e := range entries {
		result.Entries = append(result.Entries, h.txnEntryJSON(r, principal, workspaceID, e, locale, clientNames, memberNames, refundCounts, updatePlan, voidPlan, hasUpdate, hasVoid, i >= listCount))
	}
	if detailEntry != nil {
		dj := h.txnEntryJSON(r, principal, workspaceID, *detailEntry, locale, clientNames, memberNames, refundCounts, updatePlan, voidPlan, hasUpdate, hasVoid, false)
		result.Detail = &dj
		result.DetailAvailable = true
		var sourceID transactions.EntryID
		if detailEntry.ReplacesEntryID != 0 {
			sourceID = detailEntry.ReplacesEntryID
		} else if detailEntry.RefundOfEntryID != 0 {
			sourceID = detailEntry.RefundOfEntryID
		}
		if sourceID != 0 {
			if src, found := sources[sourceID]; found {
				sj := h.txnEntryJSON(r, principal, workspaceID, src, locale, clientNames, memberNames, refundCounts, updatePlan, voidPlan, hasUpdate, hasVoid, false)
				result.DetailSource = &sj
			}
		}
	}
	writeJSON(w, http.StatusOK, result)
}

type createTransactionRequestJSON struct {
	Description     string `json:"description"`
	Direction       string `json:"direction"`
	Amount          string `json:"amount"`
	AmountMode      string `json:"amountMode"`
	AmountLocale    string `json:"amountLocale"`
	Currency        string `json:"currency"`
	PaymentMethod   string `json:"paymentMethod"`
	OccurredOn      string `json:"occurredOn"`
	ClientID        string `json:"clientId"`
	CategoryID      string `json:"categoryId"`
	Note            string `json:"note"`
	ReplacesEntryID string `json:"replacesEntryId"`
	RefundOfEntryID string `json:"refundOfEntryId"`
}

type transactionActionResultJSON struct {
	OK    bool                  `json:"ok"`
	Entry *transactionEntryJSON `json:"entry"`
}

func decodeTxnBody(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	if err := decoder.Decode(target); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "transaction-invalid", "Check the entry details and try again.", requestID(r))
		return false
	}
	return true
}

func (h *Handler) txnMutationActor(w http.ResponseWriter, r *http.Request, permission identity.Permission) (identity.Session, identity.Principal, identity.WorkspaceID, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Session{}, identity.Principal{}, 0, false
	}
	workspaceID, ok := txnWorkspaceID(w, r)
	if !ok {
		return identity.Session{}, identity.Principal{}, 0, false
	}
	if !h.accountCSRF(w, r, session) {
		return identity.Session{}, identity.Principal{}, 0, false
	}
	secret, _ := sessionSecret(r)
	principal, err := h.identity.AuthenticateSessionForWorkspace(r.Context(), secret, workspaceID, permission)
	if err != nil {
		if errors.Is(err, identity.ErrMFARequired) {
			writeProblem(w, http.StatusForbidden, "mfa-required", "Multi-factor authentication is required.", requestID(r))
		} else {
			writeProblem(w, http.StatusForbidden, "transactions-denied", "The requested workspace is not available.", requestID(r))
		}
		return identity.Session{}, identity.Principal{}, 0, false
	}
	return session, principal, workspaceID, true
}

func (h *Handler) createTransaction(w http.ResponseWriter, r *http.Request) {
	if h.transactions == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, principal, workspaceID, ok := h.txnMutationActor(w, r, identity.Permission("transactions:create"))
	if !ok {
		return
	}
	var body createTransactionRequestJSON
	if !decodeTxnBody(w, r, &body) {
		return
	}
	currencyCode := strings.ToUpper(strings.TrimSpace(body.Currency))
	var amount int64
	var err error
	switch body.AmountMode {
	case "", "decimal":
		locale := body.AmountLocale
		if locale == "" {
			locale = txnLocale(h, r, session, workspaceID)
		}
		amount, err = transactions.ParseAmount(body.Amount, currencyCode, locale)
	case "minor":
		amount, err = strconv.ParseInt(strings.TrimSpace(body.Amount), 10, 64)
	default:
		err = transactions.ErrInvalidInput
	}
	if err != nil || amount <= 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "transaction-invalid", "Check the entry details and try again.", requestID(r))
		return
	}
	input := transactions.Input{
		Description: body.Description, Direction: body.Direction, AmountMinor: amount,
		Currency: currencyCode, PaymentMethod: body.PaymentMethod, OccurredOn: body.OccurredOn, Note: body.Note,
	}
	if v := strings.TrimSpace(body.ClientID); v != "" {
		id, parseErr := clients.ParseClientID(v)
		if parseErr != nil {
			writeProblem(w, http.StatusUnprocessableEntity, "transaction-invalid", "Check the entry details and try again.", requestID(r))
			return
		}
		input.ClientID = &id
	}
	if v := strings.TrimSpace(body.CategoryID); v != "" {
		id, parseErr := transactions.ParseCategoryID(v)
		if parseErr != nil {
			writeProblem(w, http.StatusUnprocessableEntity, "transaction-invalid", "Check the entry details and try again.", requestID(r))
			return
		}
		input.CategoryID = &id
	}
	for _, link := range []struct {
		value  string
		target *transactions.EntryID
	}{{body.ReplacesEntryID, &input.ReplacesEntryID}, {body.RefundOfEntryID, &input.RefundOfEntryID}} {
		if strings.TrimSpace(link.value) != "" {
			parsed, parseErr := transactions.ParseEntryID(strings.TrimSpace(link.value))
			if parseErr != nil {
				writeProblem(w, http.StatusUnprocessableEntity, "transaction-invalid", "Check the entry details and try again.", requestID(r))
				return
			}
			*link.target = parsed
		}
	}
	created, err := h.transactions.Create(r.Context(), principal, workspaceID, input)
	if err != nil {
		// Refund-limit detail carries the Go-formatted remaining amount.
		var limit *transactions.RefundLimitError
		if errors.As(err, &limit) {
			remaining := transactions.FormatAmount(limit.Remaining, limit.Currency, txnLocale(h, r, session, workspaceID))
			writeProblem(w, http.StatusUnprocessableEntity, "refund-limit", "Refund exceeds the remaining amount. At most "+remaining+" can be refunded.", requestID(r))
			return
		}
		h.txnError(w, r, err)
		return
	}
	result := transactionActionResultJSON{OK: true}
	if created.ID != 0 {
		locale := txnLocale(h, r, session, workspaceID)
		entry := h.txnEntryJSON(r, principal, workspaceID, created, locale, map[clients.ClientID]string{}, map[identity.UserID]string{}, map[transactions.EntryID]int{}, identity.ResourceAccessPlan{}, identity.ResourceAccessPlan{}, false, false, false)
		result.Entry = &entry
	}
	writeJSON(w, http.StatusCreated, result)
}

type voidTransactionRequestJSON struct {
	Reason  string `json:"reason"`
	Kind    string `json:"kind"`
	Confirm bool   `json:"confirm"`
}

func (h *Handler) voidTransaction(w http.ResponseWriter, r *http.Request) {
	if h.transactions == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	_, principal, workspaceID, ok := h.txnMutationActor(w, r, identity.Permission("transactions:void"))
	if !ok {
		return
	}
	var body voidTransactionRequestJSON
	if !decodeTxnBody(w, r, &body) {
		return
	}
	if !body.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "void-confirm-required", "Confirm that you want to void this entry.", requestID(r))
		return
	}
	entryID, err := transactions.ParseEntryID(r.PathValue("entryId"))
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "transaction-invalid", "Check the entry details and try again.", requestID(r))
		return
	}
	voided, err := h.transactions.Void(r.Context(), principal, workspaceID, entryID, body.Reason, body.Kind)
	if err != nil {
		h.txnError(w, r, err)
		return
	}
	result := transactionActionResultJSON{OK: true}
	if voided.ID != 0 {
		// Locale is only for formatting; reuse a neutral read of the session user.
		entry := h.txnEntryJSON(r, principal, workspaceID, voided, "en", map[clients.ClientID]string{}, map[identity.UserID]string{}, map[transactions.EntryID]int{}, identity.ResourceAccessPlan{}, identity.ResourceAccessPlan{}, false, false, false)
		result.Entry = &entry
	}
	writeJSON(w, http.StatusOK, result)
}

type updateTransactionFieldRequestJSON struct {
	Version int64  `json:"version"`
	Field   string `json:"field"`
	Value   string `json:"value"`
	Locale  string `json:"locale"`
	Kind    string `json:"kind"`
}

func (h *Handler) updateTransactionField(w http.ResponseWriter, r *http.Request) {
	if h.transactions == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	_, principal, workspaceID, ok := h.txnMutationActor(w, r, identity.Permission("transactions:update"))
	if !ok {
		return
	}
	var body updateTransactionFieldRequestJSON
	if !decodeTxnBody(w, r, &body) {
		return
	}
	entryID, err := transactions.ParseEntryID(r.PathValue("entryId"))
	if err != nil || body.Version <= 0 {
		writeProblem(w, http.StatusBadRequest, "transaction-invalid", "Check the entry details and try again.", requestID(r))
		return
	}
	field := body.Field
	if field == "amount_minor" {
		field = "amount"
	}
	updated, err := h.transactions.Update(r.Context(), principal, workspaceID, entryID, transactions.UpdateInput{
		ExpectedRevision: body.Version, Field: field, Value: body.Value, Locale: body.Locale, Kind: body.Kind,
	})
	if err != nil {
		h.txnError(w, r, err)
		return
	}
	result := transactionActionResultJSON{OK: true}
	if updated.ID != 0 {
		entry := h.txnEntryJSON(r, principal, workspaceID, updated, "en", map[clients.ClientID]string{}, map[identity.UserID]string{}, map[transactions.EntryID]int{}, identity.ResourceAccessPlan{}, identity.ResourceAccessPlan{}, false, false, false)
		result.Entry = &entry
	}
	writeJSON(w, http.StatusOK, result)
}
