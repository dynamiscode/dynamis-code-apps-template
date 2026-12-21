package workspaceai

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const (
	BudgetStatusHeld     = "held"
	BudgetStatusUnknown  = "unknown"
	BudgetStatusSettled  = "settled"
	BudgetStatusReleased = "released"

	BudgetOutcomeSuccess        = "success"
	BudgetOutcomeFailedNoCharge = "failed_no_charge"
	BudgetOutcomeUnknown        = "unknown"
	BudgetOutcomeCorrection     = "correction"

	BudgetScopeUser      = "user"
	BudgetScopeWorkspace = "workspace"
	BudgetScopeModel     = "model"

	budgetLedgerReserved         = "reserved"
	budgetLedgerSettledEstimated = "settled_estimated"
	budgetLedgerSettledActual    = "settled_actual"
	budgetLedgerReleased         = "released"
	budgetLedgerOverage          = "overage"
	budgetLedgerUnknown          = "unknown_held"
	budgetLedgerCorrection       = "correction"
)

// BudgetError is a safe, browser-visible budget denial code. It never carries
// provider credentials, prompt text, or SQL details.
type BudgetError struct {
	Code        string    `json:"code"`
	Scope       string    `json:"scope"`
	ResetAt     time.Time `json:"-"`
	UnknownHeld bool      `json:"unknownHeld,omitempty"`
}

func (e *BudgetError) Error() string { return e.Code }

var (
	ErrBudgetConflict = errors.New("budget request identity was reused with different arguments")
	ErrBudgetClosed   = errors.New("budget reservation is no longer open")
	ErrBudgetNotFound = errors.New("budget reservation not found")
)

// BudgetUsage is the server-calculated consumption for one scope in a UTC
// calendar month. ActualCents is authoritative billed usage when available;
// EstimatedCents is token-usage cost before a bill is known; ReservedCents and
// UnknownCents are held worst-case charges that have not been released.
type BudgetUsage struct {
	Currency          string `json:"currency"`
	PeriodStart       string `json:"periodStart"`
	ResetsAt          string `json:"resetsAt"`
	CapCents          int64  `json:"capCents"`
	ActualCents       int64  `json:"actualCents"`
	EstimatedCents    int64  `json:"estimatedCents"`
	ReservedCents     int64  `json:"reservedCents"`
	UnknownCents      int64  `json:"unknownCents"`
	OverageCents      int64  `json:"overageCents"`
	CommittedCents    int64  `json:"committedCents"`
	RemainingCents    int64  `json:"remainingCents"`
	Blocked           bool   `json:"blocked"`
	BlockReason       string `json:"blockReason,omitempty"`
	UnresolvedOverage bool   `json:"unresolvedOverage,omitempty"`
}

type MemberBudgetUsage struct {
	UserID      int64       `json:"userId"`
	Email       string      `json:"email"`
	DisplayName string      `json:"displayName"`
	Role        string      `json:"role"`
	Usage       BudgetUsage `json:"usage"`
}

// PendingCharge is an owner-visible, metadata-only view of a held or unknown
// reservation. It intentionally contains no prompt, completion, or secret.
type PendingCharge struct {
	ID            int64  `json:"id"`
	UserID        int64  `json:"userId"`
	RunID         int64  `json:"runId"`
	RequestKey    string `json:"requestKey"`
	Model         string `json:"model"`
	ReservedCents int64  `json:"reservedCents"`
	HeldCents     int64  `json:"heldCents"`
	Status        string `json:"status"`
	Reason        string `json:"reason,omitempty"`
	PeriodStart   string `json:"periodStart"`
	CreatedAt     string `json:"createdAt"`
}

type BudgetReservation struct {
	ID                          int64
	WorkspaceID                 identity.WorkspaceID
	UserID                      identity.UserID
	RunID                       int64
	RequestKey                  string
	Fingerprint                 string
	PeriodStart                 string
	Model                       string
	MaxInputTokens              int64
	MaxOutputTokens             int64
	InputPriceMicrosPerMillion  int64
	OutputPriceMicrosPerMillion int64
	ReservedCents               int64
	HeldCents                   int64
	EstimatedCents              int64
	ActualCents                 int64
	BilledKnown                 bool
	ReleasedCents               int64
	OverageCents                int64
	Status                      string
	Outcome                     string
	Reason                      string
	CreatedAt                   string
	UpdatedAt                   string
	SettledAt                   *string
	Replayed                    bool
}

type BudgetSettlement struct {
	Outcome         string
	InputTokens     int64
	OutputTokens    int64
	ReasoningTokens int64
	ActualCents     int64
	ActualKnown     bool
	Reason          string
}

type BudgetReconciliationInput struct {
	ReservationID   int64  `json:"reservationId"`
	Outcome         string `json:"outcome"`
	InputTokens     int64  `json:"inputTokens"`
	OutputTokens    int64  `json:"outputTokens"`
	ReasoningTokens int64  `json:"reasoningTokens"`
	ActualCents     int64  `json:"actualCents"`
	ActualKnown     bool   `json:"actualKnown"`
	Reason          string `json:"reason"`
}

func budgetPeriods(now time.Time) (start, reset time.Time) {
	utc := now.UTC()
	start = time.Date(utc.Year(), utc.Month(), 1, 0, 0, 0, 0, time.UTC)
	reset = start.AddDate(0, 1, 0)
	return start, reset
}

func budgetFingerprint(runID int64, userID identity.UserID, requestKey, model string, promptBytes int64) string {
	raw := fmt.Sprintf("%d|%d|%s|%s|%d", runID, userID, requestKey, model, promptBytes)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// tokenCostCents converts tokens at a micro-USD-per-million-token price into
// whole cents, rounding up so a fractional cent is never under-reserved.
func tokenCostCents(tokens, priceMicrosPerMillion int64) int64 {
	if tokens <= 0 || priceMicrosPerMillion <= 0 {
		return 0
	}
	numerator := new(big.Int).Mul(big.NewInt(tokens), big.NewInt(priceMicrosPerMillion))
	denominator := big.NewInt(10_000_000_000)
	quotient, remainder := new(big.Int).QuoRem(numerator, denominator, new(big.Int))
	if remainder.Sign() > 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	if !quotient.IsInt64() {
		return maxBudgetCents
	}
	if quotient.Int64() > maxBudgetCents {
		return maxBudgetCents
	}
	return quotient.Int64()
}

func modelCostCents(inputTokens, outputTokens, inputPrice, outputPrice int64) int64 {
	return tokenCostCents(inputTokens, inputPrice) + tokenCostCents(outputTokens, outputPrice)
}

func usageBlockReason(usage BudgetUsage) string {
	switch {
	case usage.UnresolvedOverage:
		return "overage_unresolved"
	case usage.CapCents <= 0:
		return "cap_exceeded"
	case usage.CommittedCents >= usage.CapCents:
		if usage.UnknownCents > 0 && usage.UnknownCents >= usage.CapCents {
			return "unknown_charges_held"
		}
		return "cap_exceeded"
	default:
		return ""
	}
}

func (s *Service) usageForScopeTx(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID, userID identity.UserID, capCents int64, now time.Time) (BudgetUsage, error) {
	start, reset := budgetPeriods(now)
	query := `
		SELECT
			COALESCE(SUM(CASE WHEN status = ? AND period_start = ? AND billed_known = 1 THEN actual_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = ? AND period_start = ? AND billed_known = 0 THEN estimated_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = ? THEN held_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = ? THEN held_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN period_start = ? THEN overage_cents ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN overage_cents > 0 AND overage_resolved_at IS NULL THEN overage_cents ELSE 0 END), 0)
		FROM ai_budget_reservations
		WHERE workspace_id = ?`
	args := []any{BudgetStatusSettled, stamp(start), BudgetStatusSettled, stamp(start), BudgetStatusHeld, BudgetStatusUnknown, stamp(start), workspaceID}
	if userID > 0 {
		query += ` AND user_id = ?`
		args = append(args, userID)
	}
	var actual, estimated, reserved, unknown, overage, unresolved int64
	if err := s.queryRow(ctx, queryer, query, args...).Scan(&actual, &estimated, &reserved, &unknown, &overage, &unresolved); err != nil {
		return BudgetUsage{}, err
	}
	usage := BudgetUsage{
		Currency: "USD", PeriodStart: stamp(start), ResetsAt: stamp(reset),
		CapCents: capCents, ActualCents: actual, EstimatedCents: estimated,
		ReservedCents: reserved, UnknownCents: unknown, UnresolvedOverage: unresolved > 0,
	}
	usage.CommittedCents = actual + estimated + reserved + unknown
	if usage.CommittedCents > usage.CapCents {
		usage.RemainingCents = 0
	} else if usage.CapCents > 0 {
		usage.RemainingCents = usage.CapCents - usage.CommittedCents
	}
	capOverage := int64(0)
	if usage.CommittedCents > usage.CapCents {
		capOverage = usage.CommittedCents - usage.CapCents
	}
	usage.OverageCents = overage
	if capOverage > usage.OverageCents {
		usage.OverageCents = capOverage
	}
	usage.BlockReason = usageBlockReason(usage)
	usage.Blocked = usage.BlockReason != ""
	return usage, nil
}

func (s *Service) decorateUsageTx(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID, settings *Settings, now time.Time, state policyState) error {
	wsCap := state.row.workspaceMonthlyBudgetCents
	userCap := state.row.userMonthlyBudgetCents
	if !state.found {
		wsCap = DefaultWorkspaceMonthlyBudgetCents
		userCap = DefaultUserMonthlyBudgetCents
	}
	wsUsage, err := s.usageForScopeTx(ctx, queryer, workspaceID, 0, wsCap, now)
	if err != nil {
		return err
	}
	settings.Usage = wsUsage
	members, err := s.listMembers(ctx, queryer, workspaceID)
	if err != nil {
		return err
	}
	settings.MemberUsage = make([]MemberBudgetUsage, 0, len(members))
	for _, member := range members {
		usage, err := s.usageForScopeTx(ctx, queryer, workspaceID, member.userID, userCap, now)
		if err != nil {
			return err
		}
		settings.MemberUsage = append(settings.MemberUsage, MemberBudgetUsage{
			UserID: int64(member.userID), Email: member.email, DisplayName: member.displayName,
			Role: string(member.role), Usage: usage,
		})
	}
	rows, err := queryer.QueryContext(ctx, s.bind(`
		SELECT id, user_id, run_id, request_key, model, reserved_cents, held_cents, status, reason, period_start, created_at
		FROM ai_budget_reservations
		WHERE workspace_id = ? AND status IN (?, ?)
		ORDER BY created_at, id LIMIT 100
	`), workspaceID, BudgetStatusHeld, BudgetStatusUnknown)
	if err != nil {
		return err
	}
	defer rows.Close()
	settings.PendingCharges = make([]PendingCharge, 0)
	for rows.Next() {
		var charge PendingCharge
		if err := rows.Scan(&charge.ID, &charge.UserID, &charge.RunID, &charge.RequestKey, &charge.Model,
			&charge.ReservedCents, &charge.HeldCents, &charge.Status, &charge.Reason, &charge.PeriodStart, &charge.CreatedAt); err != nil {
			return err
		}
		settings.PendingCharges = append(settings.PendingCharges, charge)
	}
	return rows.Err()
}

// BudgetUsageFor returns one member's own current-period allowance and usage.
// It is called only after the caller's membership and access checks.
func (s *Service) BudgetUsageFor(ctx context.Context, workspaceID identity.WorkspaceID, userID identity.UserID, now time.Time) (BudgetUsage, error) {
	state, err := s.loadState(ctx, s.db, workspaceID)
	if err != nil {
		return BudgetUsage{}, err
	}
	capCents := int64(0)
	if state.found {
		capCents = state.row.userMonthlyBudgetCents
	}
	return s.usageForScopeTx(ctx, s.db, workspaceID, userID, capCents, now)
}

func (s *Service) loadBudgetReservation(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID, requestKey string) (BudgetReservation, bool, error) {
	var row BudgetReservation
	var billedKnown int
	var settledAt sql.NullString
	err := s.queryRow(ctx, queryer, `
		SELECT id, workspace_id, user_id, run_id, request_key, fingerprint, period_start, model,
			max_input_tokens, max_output_tokens, input_price_micros_per_million, output_price_micros_per_million,
			reserved_cents, held_cents, estimated_cents, actual_cents, billed_known, released_cents,
			overage_cents, status, outcome, reason, created_at, updated_at, settled_at
		FROM ai_budget_reservations WHERE workspace_id = ? AND request_key = ?
	`, workspaceID, requestKey).Scan(
		&row.ID, &row.WorkspaceID, &row.UserID, &row.RunID, &row.RequestKey, &row.Fingerprint, &row.PeriodStart, &row.Model,
		&row.MaxInputTokens, &row.MaxOutputTokens, &row.InputPriceMicrosPerMillion, &row.OutputPriceMicrosPerMillion,
		&row.ReservedCents, &row.HeldCents, &row.EstimatedCents, &row.ActualCents, &billedKnown, &row.ReleasedCents,
		&row.OverageCents, &row.Status, &row.Outcome, &row.Reason, &row.CreatedAt, &row.UpdatedAt, &settledAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return BudgetReservation{}, false, nil
	}
	if err != nil {
		return BudgetReservation{}, false, err
	}
	row.BilledKnown = billedKnown != 0
	if settledAt.Valid {
		value := settledAt.String
		row.SettledAt = &value
	}
	return row, true, nil
}

// ReserveBudgetTx validates rate, model pricing/bounds and both hard caps in
// the caller's serializable transaction, then records a uniquely identified
// worst-case reservation. Identical retries return the existing reservation;
// a changed request with the same identity is rejected.
func (s *Service) ReserveBudgetTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userID identity.UserID, runID int64, requestKey, model string, promptBytes int64, actor identity.Principal, audit identity.AuditContext, now time.Time) (BudgetReservation, error) {
	requestKey = strings.TrimSpace(requestKey)
	model = strings.TrimSpace(model)
	if requestKey == "" || len(requestKey) > 160 || runID <= 0 || userID <= 0 || workspaceID <= 0 || promptBytes < 0 {
		return BudgetReservation{}, &BudgetError{Code: "budget_invalid", Scope: BudgetScopeModel}
	}
	state, err := s.loadState(ctx, tx, workspaceID)
	if err != nil {
		return BudgetReservation{}, err
	}
	if !state.found || !state.row.enabled || !s.activationVerified {
		return BudgetReservation{}, &BudgetError{Code: "budget_unavailable", Scope: BudgetScopeWorkspace}
	}
	var option ModelOption
	foundModel := false
	for _, candidate := range state.models {
		if candidate.Model == model {
			option = candidate
			foundModel = true
			break
		}
	}
	if !foundModel {
		return BudgetReservation{}, ErrModelUnavailable
	}
	if option.MaxInputTokens <= 0 {
		return BudgetReservation{}, &BudgetError{Code: "budget_input_limit_unknown", Scope: BudgetScopeModel}
	}
	if option.InputPriceMicrosPerMillion <= 0 || option.OutputPriceMicrosPerMillion <= 0 {
		return BudgetReservation{}, &BudgetError{Code: "budget_price_unknown", Scope: BudgetScopeModel}
	}
	if state.row.maxOutputTokens <= 0 || state.row.maxOutputTokens > DefaultMaxOutputTokens {
		return BudgetReservation{}, &BudgetError{Code: "budget_output_bound_unknown", Scope: BudgetScopeWorkspace}
	}
	if state.row.workspaceMonthlyBudgetCents <= 0 || state.row.userMonthlyBudgetCents <= 0 {
		return BudgetReservation{}, &BudgetError{Code: "budget_cap_unknown", Scope: BudgetScopeWorkspace}
	}
	if state.row.userRequestsPerMinute <= 0 || state.row.workspaceRequestsPerMinute <= 0 {
		return BudgetReservation{}, &BudgetError{Code: "budget_rate_bound_unknown", Scope: BudgetScopeWorkspace}
	}
	if promptBytes > option.MaxInputTokens {
		return BudgetReservation{}, &BudgetError{Code: "budget_context_exceeded", Scope: BudgetScopeModel}
	}
	fingerprint := budgetFingerprint(runID, userID, requestKey, model, promptBytes)
	if existing, found, err := s.loadBudgetReservation(ctx, tx, workspaceID, requestKey); err != nil {
		return BudgetReservation{}, err
	} else if found {
		if existing.Fingerprint != fingerprint || existing.RunID != runID || existing.UserID != userID || existing.Model != model {
			return BudgetReservation{}, ErrBudgetConflict
		}
		existing.Replayed = true
		return existing, nil
	}
	start, reset := budgetPeriods(now)
	windowStart := now.UTC().Add(-time.Minute)
	var workspaceRecent, userRecent int64
	if err := s.queryRow(ctx, tx, `SELECT COUNT(*) FROM ai_budget_reservations WHERE workspace_id = ? AND created_at > ?`, workspaceID, stamp(windowStart)).Scan(&workspaceRecent); err != nil {
		return BudgetReservation{}, err
	}
	if err := s.queryRow(ctx, tx, `SELECT COUNT(*) FROM ai_budget_reservations WHERE workspace_id = ? AND user_id = ? AND created_at > ?`, workspaceID, userID, stamp(windowStart)).Scan(&userRecent); err != nil {
		return BudgetReservation{}, err
	}
	if workspaceRecent >= state.row.workspaceRequestsPerMinute {
		return BudgetReservation{}, &BudgetError{Code: "budget_workspace_rate_limited", Scope: BudgetScopeWorkspace, ResetAt: now.UTC().Add(time.Minute)}
	}
	if userRecent >= state.row.userRequestsPerMinute {
		return BudgetReservation{}, &BudgetError{Code: "budget_user_rate_limited", Scope: BudgetScopeUser, ResetAt: now.UTC().Add(time.Minute)}
	}
	reservedCents := modelCostCents(option.MaxInputTokens, state.row.maxOutputTokens, option.InputPriceMicrosPerMillion, option.OutputPriceMicrosPerMillion)
	if reservedCents <= 0 {
		return BudgetReservation{}, &BudgetError{Code: "budget_price_unknown", Scope: BudgetScopeModel}
	}
	workspaceUsage, err := s.usageForScopeTx(ctx, tx, workspaceID, 0, state.row.workspaceMonthlyBudgetCents, now)
	if err != nil {
		return BudgetReservation{}, err
	}
	if workspaceUsage.Blocked || workspaceUsage.CommittedCents+reservedCents > workspaceUsage.CapCents {
		code := "budget_workspace_exceeded"
		if workspaceUsage.UnresolvedOverage {
			code = "budget_overage_unresolved"
		}
		return BudgetReservation{}, &BudgetError{Code: code, Scope: BudgetScopeWorkspace, ResetAt: reset, UnknownHeld: workspaceUsage.UnknownCents > 0}
	}
	userUsage, err := s.usageForScopeTx(ctx, tx, workspaceID, userID, state.row.userMonthlyBudgetCents, now)
	if err != nil {
		return BudgetReservation{}, err
	}
	if userUsage.Blocked || userUsage.CommittedCents+reservedCents > userUsage.CapCents {
		code := "budget_user_exceeded"
		if userUsage.UnresolvedOverage {
			code = "budget_overage_unresolved"
		}
		return BudgetReservation{}, &BudgetError{Code: code, Scope: BudgetScopeUser, ResetAt: reset, UnknownHeld: userUsage.UnknownCents > 0}
	}
	nowStamp := stamp(now)
	var reservationID int64
	if err := s.queryRow(ctx, tx, `
		INSERT INTO ai_budget_reservations (
			workspace_id, user_id, run_id, request_key, fingerprint, period_start, model,
			max_input_tokens, max_output_tokens, input_price_micros_per_million, output_price_micros_per_million,
			reserved_cents, held_cents, status, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id
	`, workspaceID, userID, runID, requestKey, fingerprint, stamp(start), model,
		option.MaxInputTokens, state.row.maxOutputTokens, option.InputPriceMicrosPerMillion, option.OutputPriceMicrosPerMillion,
		reservedCents, reservedCents, BudgetStatusHeld, nowStamp, nowStamp).Scan(&reservationID); err != nil {
		return BudgetReservation{}, err
	}
	if err := s.insertBudgetLedgerTx(ctx, tx, workspaceID, userID, runID, reservationID, stamp(start), budgetLedgerReserved, reservedCents, 0, 0, 0, 0, 0, 0, 0, "reserve", now); err != nil {
		return BudgetReservation{}, err
	}
	if err := s.refreshRunBudgetTx(ctx, tx, workspaceID, runID, now); err != nil {
		return BudgetReservation{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.budget.reserved", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "ai_run", TargetKey: runID,
		Action: "assistant.budget.reserve", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata: metadata(map[string]any{
			"reservationId": reservationID, "runId": runID, "requestKey": requestKey, "model": model,
			"reservedCents": reservedCents, "periodStart": stamp(start), "scope": "user_and_workspace",
		}),
		CreatedAt: now,
	}); err != nil {
		return BudgetReservation{}, err
	}
	row, found, err := s.loadBudgetReservation(ctx, tx, workspaceID, requestKey)
	if err != nil {
		return BudgetReservation{}, err
	}
	if !found {
		return BudgetReservation{}, ErrBudgetNotFound
	}
	return row, nil
}

func (s *Service) insertBudgetLedgerTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userID identity.UserID, runID, reservationID int64, periodStart, entryType string, amount, actual, estimated, released, overage, inputTokens, outputTokens, reasoningTokens int64, reason string, now time.Time) error {
	_, err := s.exec(ctx, tx, `
		INSERT INTO ai_usage_ledger (
			workspace_id, user_id, run_id, reservation_id, period_start, entry_type,
			amount_cents, actual_cents, estimated_cents, released_cents, overage_cents,
			input_tokens, output_tokens, reasoning_tokens, reason, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, workspaceID, userID, runID, reservationID, periodStart, entryType,
		amount, actual, estimated, released, overage, inputTokens, outputTokens, reasoningTokens, reason, stamp(now))
	return err
}

func (s *Service) refreshRunBudgetTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, runID int64, now time.Time) error {
	var held int64
	if err := s.queryRow(ctx, tx, `
		SELECT COALESCE(SUM(held_cents), 0) FROM ai_budget_reservations
		WHERE workspace_id = ? AND run_id = ? AND status IN (?, ?)
	`, workspaceID, runID, BudgetStatusHeld, BudgetStatusUnknown).Scan(&held); err != nil {
		return err
	}
	budgetState := "reconciled"
	if held > 0 {
		budgetState = "held"
	}
	_, err := s.exec(ctx, tx, `UPDATE ai_runs SET budget_state = ?, reserved_budget_cents = ?, updated_at = ? WHERE id = ? AND workspace_id = ?`,
		budgetState, held, stamp(now), runID, workspaceID)
	return err
}

// MarkRunBudgetUnknownTx holds every still-open reservation for a stopped,
// canceled, or authority-paused run as unknown until an authorized
// reconciliation establishes the billed outcome. It never releases quota.
func (s *Service) MarkRunBudgetUnknownTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, runID int64, reason string, actor identity.Principal, audit identity.AuditContext, now time.Time) error {
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT id, user_id, period_start, held_cents FROM ai_budget_reservations r
		WHERE workspace_id = ? AND run_id = ? AND status = ?
	`), workspaceID, runID, BudgetStatusHeld)
	if err != nil {
		return err
	}
	type heldRow struct {
		id, userID, reservationID int64
		periodStart               string
		held                      int64
	}
	held := make([]heldRow, 0)
	for rows.Next() {
		var row heldRow
		if err := rows.Scan(&row.id, &row.userID, &row.periodStart, &row.held); err != nil {
			rows.Close()
			return err
		}
		row.reservationID = row.id
		held = append(held, row)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, row := range held {
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_budget_reservations SET status = ?, reason = ?, updated_at = ?
			WHERE id = ? AND workspace_id = ? AND status = ?
		`, BudgetStatusUnknown, reason, stamp(now), row.id, workspaceID, BudgetStatusHeld); err != nil {
			return err
		}
		if err := s.insertBudgetLedgerTx(ctx, tx, workspaceID, identity.UserID(row.userID), runID, row.reservationID, row.periodStart, budgetLedgerUnknown, 0, 0, 0, 0, 0, 0, 0, 0, reason, now); err != nil {
			return err
		}
		if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
			EventType: "assistant.budget.held_unknown", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
			WorkspaceID: workspaceID, TargetType: "ai_run", TargetKey: runID,
			Action: "assistant.budget.hold", Outcome: "unknown", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
			Metadata:  metadata(map[string]any{"reservationId": row.reservationID, "runId": runID, "heldCents": row.held, "reason": reason}),
			CreatedAt: now,
		}); err != nil {
			return err
		}
	}
	return s.refreshRunBudgetTx(ctx, tx, workspaceID, runID, now)
}

// SettleBudgetTx applies an authoritative model-call outcome. Held quota is
// released only for a known billed/estimated outcome or a known no-charge
// failure. Unknown outcomes keep the entire reservation held.
func (s *Service) SettleBudgetTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, requestKey string, runID int64, settlement BudgetSettlement, actor identity.Principal, audit identity.AuditContext, now time.Time) (BudgetReservation, error) {
	row, found, err := s.loadBudgetReservation(ctx, tx, workspaceID, strings.TrimSpace(requestKey))
	if err != nil {
		return BudgetReservation{}, err
	}
	if !found {
		return BudgetReservation{}, ErrBudgetNotFound
	}
	if runID > 0 && row.RunID != runID {
		return BudgetReservation{}, ErrBudgetConflict
	}
	result, err := s.applySettlementTx(ctx, tx, row, settlement, actor, audit, now)
	if err != nil {
		return BudgetReservation{}, err
	}
	if err := s.refreshRunBudgetTx(ctx, tx, workspaceID, row.RunID, now); err != nil {
		return BudgetReservation{}, err
	}
	return result, nil
}

func (s *Service) applySettlementTx(ctx context.Context, tx *sql.Tx, row BudgetReservation, settlement BudgetSettlement, actor identity.Principal, audit identity.AuditContext, now time.Time) (BudgetReservation, error) {
	if settlement.InputTokens < 0 || settlement.OutputTokens < 0 || settlement.ReasoningTokens < 0 || settlement.ActualCents < 0 {
		return BudgetReservation{}, &InvalidError{Fields: map[string]string{"usage": "Usage values must not be negative."}}
	}
	if len(settlement.Reason) > 240 || containsControl(settlement.Reason) {
		return BudgetReservation{}, &InvalidError{Fields: map[string]string{"reason": "The reason is invalid."}}
	}
	outcome := strings.TrimSpace(settlement.Outcome)
	estimated := modelCostCents(settlement.InputTokens, settlement.OutputTokens, row.InputPriceMicrosPerMillion, row.OutputPriceMicrosPerMillion)
	switch outcome {
	case BudgetOutcomeUnknown:
		if row.Status == BudgetStatusUnknown && row.Reason == settlement.Reason {
			row.Replayed = true
			return row, nil
		}
		if row.Status != BudgetStatusHeld && row.Status != BudgetStatusUnknown {
			return BudgetReservation{}, ErrBudgetClosed
		}
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_budget_reservations SET status = ?, outcome = ?, reason = ?, updated_at = ?
			WHERE id = ? AND workspace_id = ? AND status IN (?, ?)
		`, BudgetStatusUnknown, BudgetOutcomeUnknown, settlement.Reason, stamp(now), row.ID, row.WorkspaceID, BudgetStatusHeld, BudgetStatusUnknown); err != nil {
			return BudgetReservation{}, err
		}
		if err := s.insertBudgetLedgerTx(ctx, tx, row.WorkspaceID, row.UserID, row.RunID, row.ID, row.PeriodStart, budgetLedgerUnknown, 0, 0, 0, 0, 0, 0, 0, 0, settlement.Reason, now); err != nil {
			return BudgetReservation{}, err
		}
		if err := s.recordBudgetAuditTx(ctx, tx, row, "assistant.budget.unknown", outcome, actor, audit, now, map[string]any{
			"heldCents": row.HeldCents, "reason": settlement.Reason,
		}); err != nil {
			return BudgetReservation{}, err
		}
		row.Status, row.Outcome, row.Reason, row.UpdatedAt = BudgetStatusUnknown, BudgetOutcomeUnknown, settlement.Reason, stamp(now)
		return row, nil
	case BudgetOutcomeFailedNoCharge, BudgetOutcomeSuccess:
	default:
		return BudgetReservation{}, &InvalidError{Fields: map[string]string{"outcome": "Choose a supported budget outcome."}}
	}
	if row.Status != BudgetStatusHeld && row.Status != BudgetStatusUnknown {
		if (row.Status == BudgetStatusSettled || row.Status == BudgetStatusReleased) && row.Outcome == outcome &&
			row.EstimatedCents == estimated && row.ActualCents == settlement.ActualCents && row.BilledKnown == settlement.ActualKnown {
			row.Replayed = true
			return row, nil
		}
		return BudgetReservation{}, ErrBudgetClosed
	}
	status := BudgetStatusSettled
	held := int64(0)
	released := int64(0)
	overage := int64(0)
	actual := int64(0)
	billedKnown := 0
	charge := int64(0)
	if outcome == BudgetOutcomeFailedNoCharge {
		status = BudgetStatusReleased
		released = row.ReservedCents
		estimated = 0
	} else {
		charge = estimated
		actual = settlement.ActualCents
		if settlement.ActualKnown {
			billedKnown = 1
			charge = actual
		}
		if charge >= row.ReservedCents {
			overage = charge - row.ReservedCents
			released = 0
		} else {
			released = row.ReservedCents - charge
		}
	}
	settled := stamp(now)
	result, err := s.exec(ctx, tx, `
		UPDATE ai_budget_reservations SET
			status = ?, outcome = ?, reason = ?, held_cents = ?, estimated_cents = ?, actual_cents = ?,
			billed_known = ?, released_cents = ?, overage_cents = ?, reasoning_tokens = ?, settled_at = ?, updated_at = ?
		WHERE id = ? AND workspace_id = ? AND status IN (?, ?)
	`, status, outcome, settlement.Reason, held, estimated, actual, billedKnown, released, overage, settlement.ReasoningTokens, settled, settled,
		row.ID, row.WorkspaceID, BudgetStatusHeld, BudgetStatusUnknown)
	if err != nil {
		return BudgetReservation{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return BudgetReservation{}, ErrBudgetConflict
	}
	entries := []struct {
		entryType string
		amount    int64
	}{
		{budgetLedgerSettledEstimated, estimated},
	}
	if billedKnown == 1 {
		entries = append(entries, struct {
			entryType string
			amount    int64
		}{budgetLedgerSettledActual, actual})
	}
	if released > 0 {
		entries = append(entries, struct {
			entryType string
			amount    int64
		}{budgetLedgerReleased, released})
	}
	if overage > 0 {
		entries = append(entries, struct {
			entryType string
			amount    int64
		}{budgetLedgerOverage, overage})
	}
	for _, entry := range entries {
		if entry.amount == 0 && entry.entryType != budgetLedgerSettledEstimated {
			continue
		}
		if err := s.insertBudgetLedgerTx(ctx, tx, row.WorkspaceID, row.UserID, row.RunID, row.ID, row.PeriodStart, entry.entryType,
			entry.amount, actual, estimated, released, overage, settlement.InputTokens, settlement.OutputTokens, settlement.ReasoningTokens, settlement.Reason, now); err != nil {
			return BudgetReservation{}, err
		}
	}
	if err := s.recordBudgetAuditTx(ctx, tx, row, "assistant.budget.settled", outcome, actor, audit, now, map[string]any{
		"status": status, "estimatedCents": estimated, "actualCents": actual, "billedKnown": billedKnown != 0,
		"reservedCents": row.ReservedCents, "releasedCents": released, "overageCents": overage,
		"inputTokens": settlement.InputTokens, "outputTokens": settlement.OutputTokens, "reasoningTokens": settlement.ReasoningTokens, "reason": settlement.Reason,
	}); err != nil {
		return BudgetReservation{}, err
	}
	row.Status, row.Outcome, row.Reason = status, outcome, settlement.Reason
	row.HeldCents, row.EstimatedCents, row.ActualCents, row.BilledKnown = held, estimated, actual, billedKnown != 0
	row.ReleasedCents, row.OverageCents, row.SettledAt, row.UpdatedAt = released, overage, &settled, settled
	return row, nil
}

func (s *Service) recordBudgetAuditTx(ctx context.Context, tx *sql.Tx, row BudgetReservation, eventType, outcome string, actor identity.Principal, audit identity.AuditContext, now time.Time, extra map[string]any) error {
	payload := map[string]any{
		"reservationId": row.ID, "runId": row.RunID, "requestKey": row.RequestKey,
		"userId": int64(row.UserID), "model": row.Model, "periodStart": row.PeriodStart,
	}
	for key, value := range extra {
		payload[key] = value
	}
	return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: eventType, ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: row.WorkspaceID, TargetType: "ai_run", TargetKey: row.RunID,
		Action: eventType, Outcome: outcome, RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata: metadata(payload), CreatedAt: now,
	})
}

// ReconcileBudget lets an authorized workspace owner settle an unknown/held
// reservation or apply a documented provider billing correction. Every change
// is in one serializable transaction with a redacted audit event.
func (s *Service) ReconcileBudget(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input BudgetReconciliationInput, audit identity.AuditContext) (BudgetReservation, error) {
	reason := strings.TrimSpace(input.Reason)
	if input.ReservationID <= 0 || reason == "" || len(reason) > 240 || containsControl(reason) {
		return BudgetReservation{}, &InvalidError{Fields: map[string]string{"reason": "Enter a documented reconciliation reason."}}
	}
	outcome := strings.TrimSpace(input.Outcome)
	switch outcome {
	case BudgetOutcomeSuccess, BudgetOutcomeFailedNoCharge, BudgetOutcomeCorrection:
	default:
		return BudgetReservation{}, &InvalidError{Fields: map[string]string{"outcome": "Choose success, failed_no_charge, or correction."}}
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return BudgetReservation{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeOwnerTx(ctx, tx, actor, workspaceID); err != nil {
		return BudgetReservation{}, err
	}
	var requestKey string
	err = s.queryRow(ctx, tx, `SELECT request_key FROM ai_budget_reservations WHERE id = ? AND workspace_id = ?`, input.ReservationID, workspaceID).Scan(&requestKey)
	if errors.Is(err, sql.ErrNoRows) {
		return BudgetReservation{}, ErrBudgetNotFound
	}
	if err != nil {
		return BudgetReservation{}, err
	}
	row, found, err := s.loadBudgetReservation(ctx, tx, workspaceID, requestKey)
	if err != nil {
		return BudgetReservation{}, err
	}
	if !found {
		return BudgetReservation{}, ErrBudgetNotFound
	}
	if outcome == BudgetOutcomeCorrection {
		if row.Status != BudgetStatusSettled {
			return BudgetReservation{}, ErrBudgetClosed
		}
		if !input.ActualKnown || input.ActualCents < 0 {
			return BudgetReservation{}, &InvalidError{Fields: map[string]string{"actualCents": "Enter the documented actual billed amount."}}
		}
		oldCharge := row.EstimatedCents
		if row.BilledKnown {
			oldCharge = row.ActualCents
		}
		newCharge := input.ActualCents
		newReleased := int64(0)
		if newCharge < row.ReservedCents {
			newReleased = row.ReservedCents - newCharge
		}
		newOverage := int64(0)
		if newCharge > row.ReservedCents {
			newOverage = newCharge - row.ReservedCents
		}
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_budget_reservations SET actual_cents = ?, billed_known = 1, released_cents = ?, overage_cents = ?, reasoning_tokens = ?, updated_at = ?
			WHERE id = ? AND workspace_id = ? AND status = ?
		`, input.ActualCents, newReleased, newOverage, input.ReasoningTokens, stamp(now), row.ID, workspaceID, BudgetStatusSettled); err != nil {
			return BudgetReservation{}, err
		}
		if err := s.insertBudgetLedgerTx(ctx, tx, row.WorkspaceID, row.UserID, row.RunID, row.ID, row.PeriodStart, budgetLedgerCorrection,
			newCharge-oldCharge, input.ActualCents, row.EstimatedCents, newReleased, newOverage, input.InputTokens, input.OutputTokens, input.ReasoningTokens, reason, now); err != nil {
			return BudgetReservation{}, err
		}
		if err := s.recordBudgetAuditTx(ctx, tx, row, "assistant.budget.corrected", BudgetOutcomeCorrection, actor, audit, now, map[string]any{
			"previousActualCents": oldCharge, "actualCents": input.ActualCents, "overageCents": newOverage, "reason": reason,
		}); err != nil {
			return BudgetReservation{}, err
		}
		row.ActualCents, row.BilledKnown, row.ReleasedCents, row.OverageCents, row.UpdatedAt = input.ActualCents, true, newReleased, newOverage, stamp(now)
		if err := s.refreshRunBudgetTx(ctx, tx, workspaceID, row.RunID, now); err != nil {
			return BudgetReservation{}, err
		}
		if err := tx.Commit(); err != nil {
			return BudgetReservation{}, err
		}
		return row, nil
	}
	if row.Status != BudgetStatusHeld && row.Status != BudgetStatusUnknown {
		return BudgetReservation{}, ErrBudgetClosed
	}
	result, err := s.applySettlementTx(ctx, tx, row, BudgetSettlement{
		Outcome: outcome, InputTokens: input.InputTokens, OutputTokens: input.OutputTokens, ReasoningTokens: input.ReasoningTokens,
		ActualCents: input.ActualCents, ActualKnown: input.ActualKnown, Reason: reason,
	}, actor, audit, now)
	if err != nil {
		return BudgetReservation{}, err
	}
	if err := s.refreshRunBudgetTx(ctx, tx, workspaceID, row.RunID, now); err != nil {
		return BudgetReservation{}, err
	}
	if err := tx.Commit(); err != nil {
		return BudgetReservation{}, err
	}
	return result, nil
}

func containsControl(value string) bool {
	if !utf8.ValidString(value) {
		return true
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// RefreshRunBudgetTx recomputes the run's open held reservation total.
func (s *Service) RefreshRunBudgetTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, runID int64, now time.Time) error {
	return s.refreshRunBudgetTx(ctx, tx, workspaceID, runID, now)
}

// ReleaseRunBudgetNoChargeTx releases only reservations that are still held
// before any provider dispatch could have occurred. Unknown reservations are
// never released here; they require authoritative reconciliation.
func (s *Service) ReleaseRunBudgetNoChargeTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, runID int64, reason string, actor identity.Principal, audit identity.AuditContext, now time.Time) error {
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT id, user_id, period_start, held_cents FROM ai_budget_reservations
		WHERE workspace_id = ? AND run_id = ? AND status = ?
	`), workspaceID, runID, BudgetStatusHeld)
	if err != nil {
		return err
	}
	type heldRow struct {
		id, userID int64
		period     string
		held       int64
	}
	held := make([]heldRow, 0)
	for rows.Next() {
		var row heldRow
		if err := rows.Scan(&row.id, &row.userID, &row.period, &row.held); err != nil {
			rows.Close()
			return err
		}
		held = append(held, row)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, row := range held {
		result, err := s.exec(ctx, tx, `
			UPDATE ai_budget_reservations SET status = ?, outcome = ?, reason = ?, held_cents = 0,
				released_cents = reserved_cents, settled_at = ?, updated_at = ?
			WHERE id = ? AND workspace_id = ? AND status = ?
		`, BudgetStatusReleased, BudgetOutcomeFailedNoCharge, reason, stamp(now), stamp(now), row.id, workspaceID, BudgetStatusHeld)
		if err != nil {
			return err
		}
		if changed, _ := result.RowsAffected(); changed != 1 {
			continue
		}
		if err := s.insertBudgetLedgerTx(ctx, tx, workspaceID, identity.UserID(row.userID), runID, row.id, row.period,
			budgetLedgerReleased, row.held, 0, 0, row.held, 0, 0, 0, 0, reason, now); err != nil {
			return err
		}
		if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
			EventType: "assistant.budget.released", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
			WorkspaceID: workspaceID, TargetType: "ai_run", TargetKey: runID,
			Action: "assistant.budget.release", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
			Metadata:  metadata(map[string]any{"reservationId": row.id, "runId": runID, "releasedCents": row.held, "reason": reason}),
			CreatedAt: now,
		}); err != nil {
			return err
		}
	}
	return s.refreshRunBudgetTx(ctx, tx, workspaceID, runID, now)
}

// ReservationByRequest reads one reservation by its unique request key.
func (s *Service) ReservationByRequest(ctx context.Context, workspaceID identity.WorkspaceID, requestKey string) (BudgetReservation, bool, error) {
	return s.loadBudgetReservation(ctx, s.db, workspaceID, strings.TrimSpace(requestKey))
}

// NextRunRequestKey returns the next deterministic model-request reservation
// key for a run after checking existing reservations. A resumed run therefore
// keeps any unknown prior reservation held while reserving its new request.
func (s *Service) NextRunRequestKey(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, runID int64) (string, error) {
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT request_key FROM ai_budget_reservations WHERE workspace_id = ? AND run_id = ?
	`), workspaceID, runID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	prefix := fmt.Sprintf("run:%d:request:", runID)
	maxSequence := 0
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return "", err
		}
		if strings.HasPrefix(key, prefix) {
			if parsed, parseErr := strconv.Atoi(strings.TrimPrefix(key, prefix)); parseErr == nil && parsed > maxSequence {
				maxSequence = parsed
			}
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%d", prefix, maxSequence+1), nil
}

// LatestHeldReservationForRun returns the newest held reservation for a run.
func (s *Service) LatestHeldReservationForRun(ctx context.Context, workspaceID identity.WorkspaceID, runID int64) (BudgetReservation, bool, error) {
	return s.LatestHeldReservationForRunTx(ctx, s.db, workspaceID, runID)
}

// LatestHeldReservationForRunTx returns the newest held reservation inside the
// caller's transaction so dispatch gating and budget reservation serialize.
func (s *Service) LatestHeldReservationForRunTx(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID, runID int64) (BudgetReservation, bool, error) {
	var requestKey string
	err := s.queryRow(ctx, queryer, `
		SELECT request_key FROM ai_budget_reservations
		WHERE workspace_id = ? AND run_id = ? AND status = ?
		ORDER BY id DESC LIMIT 1
	`, workspaceID, runID, BudgetStatusHeld).Scan(&requestKey)
	if errors.Is(err, sql.ErrNoRows) {
		return BudgetReservation{}, false, nil
	}
	if err != nil {
		return BudgetReservation{}, false, err
	}
	return s.loadBudgetReservation(ctx, queryer, workspaceID, requestKey)
}
