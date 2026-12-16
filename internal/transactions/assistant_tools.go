package transactions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

// AssistantTools returns the read-only transactions use cases available to the
// optional AI capability. Each tool calls this package's workspace-scoped
// service, which owns authorization, masking, and feature checks; it never
// reads the database directly. The catalog is independent of MCP.
func (s *Service) AssistantTools() []workspacetools.Tool {
	return []workspacetools.Tool{
		{
			Name: "transactions_list_v1", Title: "List transactions",
			Description: "List one bounded page of authorized workspace transaction entries, optionally filtered by client, direction, dates, or payment method.",
			Permission:  identity.Permission("transactions:read"), Risk: workspacetools.RiskRead,
			Schema: workspacetools.ObjectSchema(map[string]any{
				"query":         map[string]any{"type": "string", "maxLength": 2048},
				"page":          map[string]any{"type": "integer", "minimum": 1, "maximum": 1000000},
				"limit":         map[string]any{"type": "integer", "minimum": 1, "maximum": 20},
				"clientId":      map[string]any{"type": "string", "minLength": 1, "maxLength": 32},
				"categoryId":    map[string]any{"type": "string", "minLength": 1, "maxLength": 32},
				"direction":     map[string]any{"type": "string", "enum": []any{"in", "out"}},
				"from":          map[string]any{"type": "string", "pattern": "^[0-9]{4}-[0-9]{2}-[0-9]{2}$"},
				"to":            map[string]any{"type": "string", "pattern": "^[0-9]{4}-[0-9]{2}-[0-9]{2}$"},
				"paymentMethod": map[string]any{"type": "string", "maxLength": 64},
				"search":        map[string]any{"type": "string", "maxLength": 200},
			}),
			Execute: s.assistantListTransactions,
		},
		{
			Name: "transactions_totals_v1", Title: "Transaction totals",
			Description: "Calculate authorized workspace transaction totals for this month, last month, or a custom date range.",
			Permission:  identity.Permission("transaction_totals:read"), Risk: workspacetools.RiskRead,
			Schema: workspacetools.ObjectSchema(map[string]any{
				"period": map[string]any{"type": "string", "enum": []any{"this_month", "last_month", "custom"}},
				"start":  map[string]any{"type": "string", "pattern": "^[0-9]{4}-[0-9]{2}-[0-9]{2}$"},
				"end":    map[string]any{"type": "string", "pattern": "^[0-9]{4}-[0-9]{2}-[0-9]{2}$"},
			}),
			Execute: s.assistantTotals,
		},
		{
			Name: "transactions_methods_v1", Title: "List payment methods",
			Description: "List the workspace's authorized payment methods and their enabled state.",
			Permission:  identity.Permission("payment_methods:read"), Risk: workspacetools.RiskRead,
			Schema:  workspacetools.ObjectSchema(nil),
			Execute: s.assistantMethods,
		},
		{
			Name: "transactions_categories_v1", Title: "List expense categories",
			Description: "List the workspace's authorized expense categories and their archived state.",
			Permission:  identity.Permission("expense_categories:read"), Risk: workspacetools.RiskRead,
			Schema:  workspacetools.ObjectSchema(nil),
			Execute: s.assistantCategories,
		},
		{
			Name: "transactions_update_v1", Title: "Update transaction",
			Description:    "Propose a change to one field of an authorized transaction entry. The change does not run until a member approves this exact proposal.",
			Permission:     identity.Permission("transactions:update"),
			Risk:           workspacetools.RiskWrite,
			Classification: workspacetools.HighRiskAction(workspacetools.ActionCategoryFinancial),
			AuditAction:    "transactions.entry.updated",
			Recovery:       "Point-in-time restore from an operator-encrypted backup; no in-app undo.",
			Schema: workspacetools.ObjectSchema(map[string]any{
				"entryId":          map[string]any{"type": "string", "minLength": 1, "maxLength": 32},
				"expectedRevision": map[string]any{"type": "integer", "minimum": 1},
				"field": map[string]any{"type": "string", "enum": []any{
					"description", "direction", "amount", "currency", "payment_method", "occurred_on", "client_id", "category_id", "note",
				}},
				"value": map[string]any{"type": "string", "maxLength": 1000},
				"kind":  map[string]any{"type": "string", "enum": []any{"refund", "non_refund"}},
			}, "entryId", "expectedRevision", "field", "value"),
			Propose: s.assistantProposeUpdateTransaction,
			Execute: s.assistantUpdateTransaction,
		},
		{
			Name: "transactions_void_v1", Title: "Void a transaction",
			Description:        "Propose voiding one authorized transaction entry with a reason. Voiding preserves the original entry and records the correction. The change does not run until a member approves this exact proposal unless a security-approved Unrestricted exception applies.",
			Permission:         identity.Permission("transactions:void"),
			Risk:               workspacetools.RiskWrite,
			Classification:     workspacetools.HighRiskAction(workspacetools.ActionCategoryFinancial),
			AuditAction:        "transactions.entry.voided",
			Recovery:           "Voids the entry while preserving the original row. Restoration requires point-in-time restore from an operator-encrypted backup; no in-app unvoid.",
			ExceptionCandidate: true,
			Schema: workspacetools.ObjectSchema(map[string]any{
				"entryId": map[string]any{"type": "string", "minLength": 1, "maxLength": 32},
				"reason":  map[string]any{"type": "string", "minLength": 1, "maxLength": 1000},
				"kind":    map[string]any{"type": "string", "enum": []any{"refund", "non_refund"}},
			}, "entryId", "reason"),
			Propose: s.assistantProposeVoidTransaction,
			Execute: s.assistantVoidTransaction,
		},
	}
}

type assistantTransactionUpdateArgs struct {
	EntryID          string `json:"entryId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	Field            string `json:"field"`
	Value            string `json:"value"`
	Kind             string `json:"kind"`
}

func decodeTransactionUpdateArgs(raw json.RawMessage) (assistantTransactionUpdateArgs, error) {
	var args assistantTransactionUpdateArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return assistantTransactionUpdateArgs{}, workspacetools.ErrInvalidArguments
	}
	if args.ExpectedRevision < 1 || strings.TrimSpace(args.Field) == "" || args.Value == "" && args.Field != "note" {
		return assistantTransactionUpdateArgs{}, workspacetools.ErrInvalidArguments
	}
	return args, nil
}

func (s *Service) assistantEntry(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, entryID EntryID) (Entry, error) {
	if entryID <= 0 {
		return Entry{}, workspacetools.ErrInvalidArguments
	}
	entries, total, err := s.ListPage(ctx, actor, workspaceID, ListFilter{Page: 1, Limit: 1, EntryID: entryID})
	if err != nil {
		return Entry{}, assistantToolError(err)
	}
	if total == 0 || len(entries) == 0 {
		return Entry{}, workspacetools.ErrNotFound
	}
	return entries[0], nil
}

func transactionPrecondition(entry Entry) (string, string) {
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d|%d", entry.ID, entry.Revision)))
	return hex.EncodeToString(hash[:]), fmt.Sprintf("Transaction revision %d.", entry.Revision)
}

func (s *Service) assistantProposeUpdateTransaction(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Proposal, error) {
	args, err := decodeTransactionUpdateArgs(raw)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	entryID, err := ParseEntryID(args.EntryID)
	if err != nil {
		return workspacetools.Proposal{}, workspacetools.ErrInvalidArguments
	}
	entry, err := s.assistantEntry(ctx, actor, workspaceID, entryID)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	kind := "non_refund"
	if entry.RefundOfEntryID != 0 {
		kind = "refund"
	}
	if args.Kind != "" && args.Kind != kind {
		return workspacetools.Proposal{}, workspacetools.ErrInvalidArguments
	}
	hash, summary := transactionPrecondition(entry)
	description := strings.TrimSpace(entry.Description)
	if runes := []rune(description); len(runes) > 80 {
		description = string(runes[:80])
	}
	canonical := map[string]any{
		"entryId": entry.ID.String(), "expectedRevision": entry.Revision,
		"field": args.Field, "value": args.Value, "kind": kind,
	}
	encoded, err := json.Marshal(canonical)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	return workspacetools.Proposal{
		TargetType: "transactions_entry", TargetKey: int64(entry.ID),
		TargetSummary:       fmt.Sprintf("Transaction %s (%s %d %s on %s)", description, entry.Direction, entry.AmountMinor, entry.Currency, entry.OccurredOn),
		Consequences:        fmt.Sprintf("Changes %s on transaction %s. No other fields change. The entry must still be at revision %d.", args.Field, description, entry.Revision),
		PreconditionHash:    hash,
		PreconditionSummary: summary,
		Arguments:           encoded,
	}, nil
}

func (s *Service) assistantUpdateTransaction(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Result, error) {
	args, err := decodeTransactionUpdateArgs(raw)
	if err != nil {
		return workspacetools.Result{}, err
	}
	entryID, err := ParseEntryID(args.EntryID)
	if err != nil {
		return workspacetools.Result{}, workspacetools.ErrInvalidArguments
	}
	entry, err := s.assistantEntry(ctx, actor, workspaceID, entryID)
	if err != nil {
		return workspacetools.Result{}, err
	}
	kind := "non_refund"
	if entry.RefundOfEntryID != 0 {
		kind = "refund"
	}
	if args.Kind != "" && args.Kind != kind {
		return workspacetools.Result{}, workspacetools.ErrInvalidArguments
	}
	updated, err := s.Update(ctx, actor, workspaceID, entryID, UpdateInput{
		ExpectedRevision: args.ExpectedRevision, Field: args.Field, Value: args.Value, Kind: kind,
	})
	if err != nil {
		return workspacetools.Result{}, assistantToolError(err)
	}
	description := strings.TrimSpace(updated.Description)
	if runes := []rune(description); len(runes) > 80 {
		description = string(runes[:80])
	}
	return workspacetools.Result{
		Output:     updated,
		Summary:    "Updated transaction " + description + ".",
		TargetType: "transactions_entry", TargetKey: int64(updated.ID),
	}, nil
}

func (s *Service) assistantListTransactions(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Result, error) {
	var args struct {
		Query         string `json:"query"`
		Page          int    `json:"page"`
		Limit         int    `json:"limit"`
		ClientID      string `json:"clientId"`
		CategoryID    string `json:"categoryId"`
		Direction     string `json:"direction"`
		From          string `json:"from"`
		To            string `json:"to"`
		PaymentMethod string `json:"paymentMethod"`
		Search        string `json:"search"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return workspacetools.Result{}, workspacetools.ErrInvalidArguments
	}
	var filter ListFilter
	if strings.TrimSpace(args.Query) != "" {
		values, parseErr := url.ParseQuery(strings.TrimSpace(args.Query))
		if parseErr != nil {
			return workspacetools.Result{}, workspacetools.ErrInvalidArguments
		}
		parsed, parseErr := ParseListQuery(values)
		if parseErr != nil {
			return workspacetools.Result{}, workspacetools.ErrInvalidArguments
		}
		filter = parsed.Filter
		if filter.Limit > 20 {
			filter.Limit = 20
		}
	} else {
		page, limit := args.Page, args.Limit
		if page == 0 {
			page = 1
		}
		if limit == 0 {
			limit = 20
		}
		var categoryID CategoryID
		if strings.TrimSpace(args.CategoryID) != "" {
			parsed, err := ParseCategoryID(args.CategoryID)
			if err != nil {
				return workspacetools.Result{}, workspacetools.ErrInvalidArguments
			}
			categoryID = parsed
		}
		filter = ListFilter{
			Page: page, Limit: limit,
			ClientID:      clients.ParseClientIDOrZero(args.ClientID),
			CategoryID:    categoryID,
			Direction:     args.Direction,
			From:          args.From,
			To:            args.To,
			PaymentMethod: args.PaymentMethod,
			Search:        strings.TrimSpace(args.Search),
		}
	}
	entries, total, err := s.ListPage(ctx, actor, workspaceID, filter)
	if err != nil {
		return workspacetools.Result{}, assistantToolError(err)
	}
	return workspacetools.Result{
		Output:  map[string]any{"entries": entries, "total": total, "page": filter.Page},
		Summary: fmt.Sprintf("Listed %d of %d transaction entr(y/ies).", len(entries), total),
	}, nil
}

func (s *Service) assistantTotals(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Result, error) {
	var args struct {
		Period string `json:"period"`
		Start  string `json:"start"`
		End    string `json:"end"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return workspacetools.Result{}, workspacetools.ErrInvalidArguments
	}
	totals, err := s.Totals(ctx, actor, workspaceID, args.Period, args.Start, args.End)
	if err != nil {
		return workspacetools.Result{}, assistantToolError(err)
	}
	return workspacetools.Result{
		Output:  totals,
		Summary: fmt.Sprintf("Calculated totals for %d curr(ency/ies).", len(totals.Currencies)),
	}, nil
}

func (s *Service) assistantMethods(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, _ json.RawMessage) (workspacetools.Result, error) {
	methods, err := s.ListMethods(ctx, actor, workspaceID)
	if err != nil {
		return workspacetools.Result{}, assistantToolError(err)
	}
	return workspacetools.Result{
		Output:  map[string]any{"methods": methods},
		Summary: fmt.Sprintf("Listed %d payment method(s).", len(methods)),
	}, nil
}

func (s *Service) assistantCategories(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, _ json.RawMessage) (workspacetools.Result, error) {
	categories, err := s.Categories(ctx, actor, workspaceID)
	if err != nil {
		return workspacetools.Result{}, assistantToolError(err)
	}
	return workspacetools.Result{
		Output:  map[string]any{"categories": categories},
		Summary: fmt.Sprintf("Listed %d expense categor(y/ies).", len(categories)),
	}, nil
}

type assistantTransactionVoidArgs struct {
	EntryID string `json:"entryId"`
	Reason  string `json:"reason"`
	Kind    string `json:"kind"`
}

func decodeTransactionVoidArgs(raw json.RawMessage) (assistantTransactionVoidArgs, error) {
	var args assistantTransactionVoidArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return assistantTransactionVoidArgs{}, workspacetools.ErrInvalidArguments
	}
	args.Reason = strings.TrimSpace(args.Reason)
	if strings.TrimSpace(args.EntryID) == "" || args.Reason == "" {
		return assistantTransactionVoidArgs{}, workspacetools.ErrInvalidArguments
	}
	if args.Kind != "" && args.Kind != "refund" && args.Kind != "non_refund" {
		return assistantTransactionVoidArgs{}, workspacetools.ErrInvalidArguments
	}
	return args, nil
}

func transactionVoidKind(entry Entry) string {
	if entry.RefundOfEntryID != 0 {
		return "refund"
	}
	return "non_refund"
}

func transactionVoidPrecondition(entry Entry) (string, string) {
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d|%d|%s", entry.ID, entry.Revision, entry.VoidedAt)))
	return hex.EncodeToString(hash[:]), fmt.Sprintf("Transaction revision %d, voided state %q.", entry.Revision, entry.VoidedAt)
}

func (s *Service) assistantProposeVoidTransaction(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Proposal, error) {
	args, err := decodeTransactionVoidArgs(raw)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	entryID, err := ParseEntryID(args.EntryID)
	if err != nil {
		return workspacetools.Proposal{}, workspacetools.ErrInvalidArguments
	}
	entry, err := s.assistantEntry(ctx, actor, workspaceID, entryID)
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	if entry.VoidedAt != "" {
		return workspacetools.Proposal{}, workspacetools.ErrPreconditionFailed
	}
	kind := transactionVoidKind(entry)
	if args.Kind != "" && args.Kind != kind {
		return workspacetools.Proposal{}, workspacetools.ErrInvalidArguments
	}
	hash, summary := transactionVoidPrecondition(entry)
	description := strings.TrimSpace(entry.Description)
	if runes := []rune(description); len(runes) > 80 {
		description = string(runes[:80])
	}
	encoded, err := json.Marshal(map[string]any{
		"entryId": entry.ID.String(), "reason": args.Reason, "kind": kind,
	})
	if err != nil {
		return workspacetools.Proposal{}, err
	}
	return workspacetools.Proposal{
		TargetType: "transactions_entry", TargetKey: int64(entry.ID),
		TargetSummary:       fmt.Sprintf("Transaction %s (%s %d %s on %s)", description, entry.Direction, entry.AmountMinor, entry.Currency, entry.OccurredOn),
		Consequences:        fmt.Sprintf("Voids transaction %s with reason %q. The original entry is preserved and excluded from active totals; no in-app unvoid exists. The entry must still be at revision %d and not voided.", description, args.Reason, entry.Revision),
		PreconditionHash:    hash,
		PreconditionSummary: summary,
		Arguments:           encoded,
	}, nil
}

func (s *Service) assistantVoidTransaction(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Result, error) {
	args, err := decodeTransactionVoidArgs(raw)
	if err != nil {
		return workspacetools.Result{}, err
	}
	entryID, err := ParseEntryID(args.EntryID)
	if err != nil {
		return workspacetools.Result{}, workspacetools.ErrInvalidArguments
	}
	entry, err := s.assistantEntry(ctx, actor, workspaceID, entryID)
	if err != nil {
		return workspacetools.Result{}, err
	}
	if entry.VoidedAt != "" {
		return workspacetools.Result{}, workspacetools.ErrPreconditionFailed
	}
	kind := transactionVoidKind(entry)
	if args.Kind != "" && args.Kind != kind {
		return workspacetools.Result{}, workspacetools.ErrInvalidArguments
	}
	updated, err := s.Void(ctx, actor, workspaceID, entryID, args.Reason, kind)
	if err != nil {
		switch {
		case errors.Is(err, ErrActiveRefunds):
			return workspacetools.Result{}, workspacetools.ErrPreconditionFailed
		case errors.Is(err, ErrInvalidInput):
			return workspacetools.Result{}, workspacetools.ErrPreconditionFailed
		case errors.Is(err, identity.ErrNotFound):
			return workspacetools.Result{}, workspacetools.ErrNotFound
		default:
			return workspacetools.Result{}, assistantToolError(err)
		}
	}
	description := strings.TrimSpace(updated.Description)
	if runes := []rune(description); len(runes) > 80 {
		description = string(runes[:80])
	}
	return workspacetools.Result{
		Output:     updated,
		Summary:    "Voided transaction " + description + ".",
		TargetType: "transactions_entry", TargetKey: int64(updated.ID),
	}, nil
}

func assistantToolError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, identity.ErrForbidden):
		return identity.ErrForbidden
	case errors.Is(err, ErrConflict):
		return fmt.Errorf("%w: %v", workspacetools.ErrPreconditionFailed, err)
	case errors.Is(err, ErrInvalidInput):
		return fmt.Errorf("%w: %v", workspacetools.ErrInvalidArguments, err)
	default:
		return err
	}
}
