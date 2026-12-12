package transactions

import (
	"context"
	"database/sql"
	"strings"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// FacetCount is one value's count within a facet dimension. Direction values
// are "in"/"out"; payment_method values are payment-method names;
// category_id and client_id values are short IDs, with "" for entries with
// no (visible) category/client. There is deliberately no currency dimension:
// no currency filter exists on the list, so nothing to exclude-self.
type FacetCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// Facets counts dimension values over the caller's full filtered set under
// the same transactions:read plan and output masking as ListPage (UNBLOCK-A8).
// Each dimension clears only its own explicit filter — the top-level filter
// field and any conditions on that same field — so its counts sum to the
// total with that dimension removed; search, date range, entry/refund
// filters, and conditions on other fields apply unchanged. Zero counts
// never appear (GROUP BY). A dimension whose related read is not held
// unconditionally is omitted entirely (degraded-empty, never guessed
// counts), matching entry masking: payment_method without
// payment_methods:read, category_id without expense_categories:read,
// client_id without clients:read.
//
// Voided semantics are intentional: facets follow the list total and
// include voided rows, while Summary excludes voided rows (Totals
// parity). Facet counts therefore will not reconcile with summary
// counts on voided rows.
func (s *Service) Facets(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, filter ListFilter) (map[string][]FacetCount, error) {
	plan, err := s.auth.PlanResourceAccess(ctx, actor, workspace, "transactions:read")
	if err != nil {
		return nil, err
	}
	access := s.outputAccess(ctx, actor, workspace, plan)
	// Validate the untrimmed filter first: clearing a dimension must not
	// resurrect an invalid value for that dimension.
	if _, _, _, err := listFilteredQuery(workspace, 0, filter, plan, access); err != nil {
		return nil, err
	}
	type dimension struct {
		name   string
		field  string
		clear  func(*ListFilter)
		expr   string
		isID   func(sql.NullInt64) string
		client bool
	}
	dims := []dimension{{
		name:  "direction",
		field: "direction",
		clear: func(f *ListFilter) { f.Direction = "" },
		expr:  "e.direction",
	}}
	if access.methods {
		dims = append(dims, dimension{
			name:  "payment_method",
			field: "payment_method",
			clear: func(f *ListFilter) { f.PaymentMethod = "" },
			expr:  "e.payment_method",
		})
	}
	if access.categories {
		dims = append(dims, dimension{
			name:  "category_id",
			field: "category_id",
			clear: func(f *ListFilter) { f.CategoryID = 0 },
			expr:  "e.category_id",
			isID: func(v sql.NullInt64) string {
				if !v.Valid {
					return ""
				}
				return CategoryID(v.Int64).String()
			},
		})
	}
	if access.clients.Allows(identity.ResourceAttributes{}) {
		dims = append(dims, dimension{
			name:   "client_id",
			field:  "client_id",
			clear:  func(f *ListFilter) { f.ClientID = 0 },
			client: true,
			isID: func(v sql.NullInt64) string {
				if !v.Valid {
					return ""
				}
				return clients.ClientID(v.Int64).String()
			},
		})
	}
	facets := make(map[string][]FacetCount, len(dims))
	for _, dim := range dims {
		facets[dim.name] = []FacetCount{}
	}
	for _, dim := range dims {
		trimmed := filter
		dim.clear(&trimmed)
		// Exclude-self covers condition filters too: drop same-field
		// conditions (without mutating the caller's slice) so counts
		// sum to the total with this dimension removed.
		if dim.field != "" && len(trimmed.Conditions) > 0 {
			kept := make([]ListCondition, 0, len(trimmed.Conditions))
			for _, condition := range trimmed.Conditions {
				if condition.Field != dim.field {
					kept = append(kept, condition)
				}
			}
			trimmed.Conditions = kept
		}
		query, args, _, err := listFilteredQuery(workspace, 0, trimmed, plan, access)
		if err != nil {
			return nil, err
		}
		expr := dim.expr
		if dim.client {
			visible := creatorPredicate(access.clients, "lc.created_by_user_id", &args)
			expr = "(CASE WHEN EXISTS (SELECT 1 FROM clients lc WHERE lc.workspace_id = e.workspace_id AND lc.id = e.client_id AND " + visible + ") THEN e.client_id END)"
		}
		sqlText := "SELECT " + expr + ", COUNT(*)" + query[strings.Index(query, " FROM "):] +
			" AND CAST($2 AS BIGINT) >= 0 GROUP BY " + expr + " ORDER BY (" + expr + " IS NULL), " + expr
		rows, err := s.db.QueryContext(ctx, sqlText, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var count int
			entry := FacetCount{}
			if dim.isID != nil {
				var v sql.NullInt64
				if err := rows.Scan(&v, &count); err != nil {
					rows.Close()
					return nil, err
				}
				entry.Value, entry.Count = dim.isID(v), count
			} else {
				if err := rows.Scan(&entry.Value, &count); err != nil {
					rows.Close()
					return nil, err
				}
				entry.Count = count
			}
			facets[dim.name] = append(facets[dim.name], entry)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	return facets, nil
}
