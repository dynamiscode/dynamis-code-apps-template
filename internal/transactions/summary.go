package transactions

import (
	"context"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// SummaryRow is one (currency, direction) bucket over the filtered set.
// There is deliberately no cross-currency total field: amounts in different
// currencies are never summed together.
type SummaryRow struct {
	Currency    string `json:"currency"`
	Direction   string `json:"direction"`
	Count       int64  `json:"count"`
	AmountMinor int64  `json:"amountMinor"`
}

// Summary aggregates the full filtered set (same filters, conditions, search,
// and transactions:read creator predicate as ListPage; Page/Limit/Sort/Order
// are ignored) into per-(currency, direction) count and amount sums.
//
// Semantics preserved from the domain: voided entries are excluded (as in
// Totals and refund-remaining accounting), while active refunds count in
// their own direction. ListPage itself still returns voided rows in entries
// and total; only this aggregation drops them.
//
// Concealment parity with ListPage/Totals: the transactions:read plan gates
// row visibility, and without currencies:read the summary is empty (currency
// is masked on entries, and a per-currency breakdown would leak it), matching
// Totals returning no currencies in that case.
func (s *Service) Summary(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, filter ListFilter) ([]SummaryRow, error) {
	plan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, "transactions:read")
	if err != nil {
		return nil, err
	}
	access := s.outputAccess(ctx, actor, workspace, plan)
	query, args, _, err := listFilteredQuery(workspace, 0, filter, plan, access)
	if err != nil {
		return nil, err
	}
	if !access.currency {
		return []SummaryRow{}, nil
	}
	from := query[strings.Index(query, " FROM "):]
	correction := strings.Replace(from, " FROM transactions_entries e ", " FROM transactions_entries e JOIN transactions_entry_corrections x ON x.workspace_id = e.workspace_id AND x.entry_id = e.id ", 1)
	correction = strings.ReplaceAll(correction, "e.occurred_on", "x.effective_on")
	query = "SELECT currency, direction, SUM(entry_count), CAST(COALESCE(SUM(amount), 0) AS TEXT) FROM (" +
		"SELECT e.currency, e.direction, 1 AS entry_count, e.amount_minor AS amount" + from + " AND CAST($2 AS BIGINT) >= 0 AND e.voided_at IS NULL" +
		" UNION ALL SELECT e.currency, e.direction, 0 AS entry_count, -e.amount_minor AS amount" + correction + " AND CAST($2 AS BIGINT) >= 0 AND e.voided_at IS NULL" +
		") amounts GROUP BY currency, direction ORDER BY currency, direction"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SummaryRow{}
	for rows.Next() {
		var row SummaryRow
		var amount string
		if err := rows.Scan(&row.Currency, &row.Direction, &row.Count, &amount); err != nil {
			return nil, err
		}
		row.AmountMinor, err = strconv.ParseInt(amount, 10, 64)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
