package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type homeExtrasMoneyMonthJSON struct {
	NetMinor int64  `json:"netMinor"`
	Currency string `json:"currency"`
	Decimals *int   `json:"decimals"`
}

type homeExtrasJSON struct {
	ClientCount     *int                      `json:"clientCount"`
	EngagementCount *int                      `json:"engagementCount"`
	FileCount       *int                      `json:"fileCount"`
	MoneyMonth      *homeExtrasMoneyMonthJSON `json:"moneyMonth"`
	NextBooking     *nextBookingJSON          `json:"nextBooking"`
}

// workspaceHomeExtras returns the deferred dashboard extras for one workspace.
// Each section degrades to null when its read is denied or unavailable; the
// session and workspace gate matches workspaceHome.
func (h *Handler) workspaceHomeExtras(w http.ResponseWriter, r *http.Request) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return
	}
	ctx := r.Context()
	started := time.Now()
	var sessionElapsed, authorizeElapsed, clientsElapsed, engagementsElapsed, filesElapsed, moneyElapsed, bookingElapsed time.Duration
	defer func() {
		h.logSlowRequestPhases(ctx, requestID(r), "home-extras", []requestPhase{
			{"session", sessionElapsed},
			{"authorize", authorizeElapsed},
			{"clients", clientsElapsed},
			{"engagements", engagementsElapsed},
			{"files", filesElapsed},
			{"money", moneyElapsed},
			{"booking", bookingElapsed},
			{"total", time.Since(started)},
		})
	}()
	sessionStarted := time.Now()
	session, err := h.identity.AuthenticateSession(ctx, secret)
	sessionElapsed = time.Since(sessionStarted)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return
	}
	parsed, parseErr := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if parseErr != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return
	}
	workspaceID := identity.WorkspaceID(parsed)
	authorizeStarted := time.Now()
	actor, err := h.identity.Authorize(ctx, session.UserID, workspaceID, identity.WorkspaceRead)
	authorizeElapsed = time.Since(authorizeStarted)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		} else {
			writeProblem(w, http.StatusInternalServerError, "home-extras-failed", "Unable to load workspace extras.", requestID(r))
		}
		return
	}

	var result homeExtrasJSON
	if h.clientsList != nil {
		sectionStarted := time.Now()
		if page, err := h.clientsList.List(ctx, actor, workspaceID, clients.ListInput{
			Page: 1, Limit: 1, Archived: clients.ArchivedAll,
		}); err == nil {
			result.ClientCount = new(page.Total)
		}
		clientsElapsed = time.Since(sectionStarted)
	}
	if h.home != nil {
		sectionStarted := time.Now()
		if page, err := h.home.List(ctx, actor, workspaceID, engagement.ListInput{Page: 1, Limit: 1}); err == nil {
			result.EngagementCount = new(page.Total)
		}
		engagementsElapsed = time.Since(sectionStarted)
	}
	if h.files != nil {
		sectionStarted := time.Now()
		if page, err := h.files.ListPage(ctx, actor, workspaceID, appfiles.ListInput{
			Page: 1, Limit: 1, Sort: "created_at", Match: "all", Descending: true,
		}); err == nil {
			result.FileCount = new(page.Total)
		}
		filesElapsed = time.Since(sectionStarted)
	}
	moneyStarted := time.Now()
	result.MoneyMonth = h.homeExtrasMoneyMonth(ctx, actor, workspaceID)
	moneyElapsed = time.Since(moneyStarted)
	bookingStarted := time.Now()
	result.NextBooking = h.homeExtrasNextBooking(ctx, actor, workspaceID)
	bookingElapsed = time.Since(bookingStarted)
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) homeExtrasMoneyMonth(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) *homeExtrasMoneyMonthJSON {
	if h.transactions == nil {
		return nil
	}
	now := time.Now().UTC()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	to := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	rows, err := h.transactions.Summary(ctx, actor, workspaceID, transactions.ListFilter{From: from, To: to})
	if err != nil || len(rows) == 0 {
		return nil
	}
	// Currency setup is optional: without currencies:read the summary still
	// yields money with unknown decimals and no known default currency.
	setup, err := h.transactions.ListSetup(ctx, actor, workspaceID, transactions.ListSetupRequest{Currencies: true})
	if err != nil {
		if !errors.Is(err, identity.ErrForbidden) {
			return nil
		}
		setup = transactions.ListSetup{}
	}
	decimalsByCode := make(map[string]int, len(setup.Currencies))
	defaultCurrency := ""
	for _, currency := range setup.Currencies {
		decimalsByCode[currency.Code] = currency.Decimals
		if currency.Default {
			defaultCurrency = currency.Code
		}
	}
	rowCurrencies := make([]string, 0, 2)
	seen := map[string]bool{}
	for _, row := range rows {
		if !seen[row.Currency] {
			seen[row.Currency] = true
			rowCurrencies = append(rowCurrencies, row.Currency)
		}
	}
	currency := ""
	if defaultCurrency != "" && seen[defaultCurrency] {
		currency = defaultCurrency
	} else if len(rowCurrencies) == 1 {
		currency = rowCurrencies[0]
	}
	if currency == "" {
		return nil
	}
	var netMinor int64
	for _, row := range rows {
		if row.Currency != currency {
			continue
		}
		switch row.Direction {
		case "in":
			netMinor += row.AmountMinor
		case "out":
			netMinor -= row.AmountMinor
		}
	}
	var decimals *int
	if value, ok := decimalsByCode[currency]; ok {
		decimals = new(value)
	}
	return &homeExtrasMoneyMonthJSON{NetMinor: netMinor, Currency: currency, Decimals: decimals}
}

func (h *Handler) homeExtrasNextBooking(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) *nextBookingJSON {
	service, ok := h.schedulingBookings.(nextBookingService)
	if h.schedulingClients != nil {
		service, ok = h.schedulingClients.(nextBookingService)
	}
	if !ok {
		return nil
	}
	booking, err := service.NextBooking(ctx, actor, workspaceID, time.Now())
	if err != nil || booking == nil {
		return nil
	}
	return &nextBookingJSON{
		ID:              booking.ID.String(),
		Title:           booking.EntryName,
		StartInput:      booking.Start.Format("2006-01-02T15:04"),
		EndLabel:        booking.End.Format("15:04"),
		ResourceName:    booking.ResourceName,
		EngagementLabel: booking.EngagementLabel,
	}
}
