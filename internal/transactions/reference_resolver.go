package transactions

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"example.com/dynamis-code/apps-template/internal/assistantrefs"
	"example.com/dynamis-code/apps-template/internal/identity"
)

const referenceSampleLimit = 5

// RegisterAssistantReferences registers the transaction list reference handler
// with the assistant reference resolver.
func (s *Service) RegisterAssistantReferences(resolver *assistantrefs.Resolver) {
	resolver.RegisterList(assistantrefs.TypeTransactions, s.resolveAssistantTransactionsListReference)
}

func (s *Service) resolveAssistantTransactionsListReference(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, values url.Values) (string, string, string, json.RawMessage, bool) {
	parsed, err := ParseListQuery(values)
	if err != nil {
		return "", "", "", nil, false
	}
	parsed.Filter.Page = 1
	parsed.Filter.Limit = referenceSampleLimit
	entries, total, err := s.ListPage(ctx, actor, workspaceID, parsed.Filter)
	if err != nil {
		return "", "", "", nil, false
	}
	methodNames := map[string]string{}
	if methods, listErr := s.ListFilterMethods(ctx, actor, workspaceID); listErr == nil {
		for _, method := range methods {
			methodNames[method.ID] = method.Name
		}
	}
	categoryNames := map[string]string{}
	if categories, listErr := s.Categories(ctx, actor, workspaceID); listErr == nil {
		for _, category := range categories {
			categoryNames[category.ID.String()] = category.Name
		}
	}
	parts := []string{}
	if search := strings.TrimSpace(parsed.Filter.Search); search != "" {
		parts = append(parts, fmt.Sprintf("search “%s”", assistantrefs.Truncate(search, 40)))
	}
	switch parsed.Filter.Direction {
	case "in":
		parts = append(parts, "money in")
	case "out":
		parts = append(parts, "money out")
	}
	if parsed.Filter.PaymentMethod != "" {
		name := methodNames[parsed.Filter.PaymentMethod]
		if name == "" {
			name = "selected method"
		}
		parts = append(parts, "method "+assistantrefs.Truncate(name, 40))
	}
	if parsed.Filter.CategoryID != 0 {
		name := categoryNames[parsed.Filter.CategoryID.String()]
		if name == "" {
			name = "selected category"
		}
		parts = append(parts, "category "+assistantrefs.Truncate(name, 40))
	}
	if parsed.Filter.ClientID != 0 {
		parts = append(parts, "client selected")
	}
	if parsed.Filter.EntryID != 0 {
		parts = append(parts, "specific entry")
	}
	if parsed.Filter.RefundOfEntryID != 0 {
		parts = append(parts, "refunds of an entry")
	}
	if parsed.Filter.From != "" || parsed.Filter.To != "" {
		switch {
		case parsed.Filter.From != "" && parsed.Filter.To != "":
			parts = append(parts, parsed.Filter.From+" to "+parsed.Filter.To)
		case parsed.Filter.From != "":
			parts = append(parts, "from "+parsed.Filter.From)
		default:
			parts = append(parts, "to "+parsed.Filter.To)
		}
	}
	if parsed.Filter.Sort != "" {
		order := parsed.Filter.Order
		if order == "" {
			order = "desc"
		}
		parts = append(parts, fmt.Sprintf("sort %s %s", parsed.Filter.Sort, order))
	}
	label := "Transactions · all"
	if len(parts) > 0 {
		label = assistantrefs.Truncate("Transactions · "+strings.Join(parts, " · "), 200)
	}
	sample := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		sample = append(sample, map[string]any{
			"id": entry.ID.String(), "description": assistantrefs.Truncate(entry.Description, 200),
			"direction": entry.Direction, "amountMinor": entry.AmountMinor, "currency": entry.Currency,
			"occurredOn": entry.OccurredOn, "paymentMethod": entry.PaymentMethodName,
			"category": entry.CategoryName, "voided": entry.VoidedAt != "",
		})
	}
	query := EncodeListQuery(parsed.Filter)
	contextJSON, _ := json.Marshal(map[string]any{"query": query, "total": total, "sample": sample})
	return label, assistantrefs.MatchSummary(total, "transaction entry", "transaction entries"), query, contextJSON, true
}
