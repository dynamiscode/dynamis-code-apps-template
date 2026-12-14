package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestClientsListUTCDateBoundaries(t *testing.T) {
	f := newClientsListFixture(t)
	ctx := context.Background()
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		name, timestamp string
		archived        bool
	}{
		{"before", "2025-12-31T23:59:59.999999999Z", true},
		{"start", "2026-01-01T00:00:00Z", false},
		{"end", "2026-01-01T23:59:59.999999999Z", false},
		{"after", "2026-01-02T00:00:00Z", false},
	} {
		client, err := f.clients.Create(ctx, actor, f.owner.WorkspaceID, clients.Input{DisplayName: item.name}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if item.archived {
			if _, err := f.clients.Archive(ctx, actor, f.owner.WorkspaceID, client.ID, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := f.db.Exec(`UPDATE clients SET created_at = ? WHERE id = ?`, item.timestamp, client.ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		filter string
		want   []string
	}{
		{"createdAt:before:2026-01-01T00:00:00Z", []string{"before"}},
		{"createdAt:after:2026-01-01T23:59:59.999999999Z", []string{"after"}},
		{"createdAt:between:2026-01-01T00:00:00Z,2026-01-01T23:59:59.999999999Z", []string{"end", "start"}},
	} {
		t.Run(tc.filter, func(t *testing.T) {
			query := url.Values{"archived": {"all"}, "filter": {tc.filter}}
			rec := f.request(f.path("?"+query.Encode()), f.secret)
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			var got clientsCtxJSON
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			names := make([]string, 0, len(got.Clients))
			for _, client := range got.Clients {
				names = append(names, client.DisplayName)
			}
			sort.Strings(names)
			if len(names) != len(tc.want) {
				t.Fatalf("names %v, want %v", names, tc.want)
			}
			for i := range names {
				if names[i] != tc.want[i] {
					t.Fatalf("names %v, want %v", names, tc.want)
				}
			}
		})
	}
}

func TestTransactionsListVoidedFacetAndSummary(t *testing.T) {
	f := newTxnListFixture(t)
	ctx := context.Background()
	actor, err := f.service.Authorize(ctx, f.owner.UserID, f.owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	voided, err := f.txns.Create(ctx, actor, f.owner.WorkspaceID, transactions.Input{Description: "Voided incoming", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.txns.Void(ctx, actor, f.owner.WorkspaceID, voided.ID, "Correction", "non_refund"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.txns.Create(ctx, actor, f.owner.WorkspaceID, transactions.Input{Description: "Active outgoing", Direction: "out", AmountMinor: 900, Currency: "USD", PaymentMethod: "transfer"}); err != nil {
		t.Fatal(err)
	}
	rec := f.request(http.MethodGet, f.path("?direction=in"), "", f.secret, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var got txnCtxJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Total != 1 || len(got.Entries) != 1 || got.Entries[0].Description != "Voided incoming" || facetCountOf(got.Facets["direction"], "in") != 1 || facetCountOf(got.Facets["direction"], "out") != 1 || len(got.Summary) != 0 {
		t.Fatalf("voided filtered list = %s", rec.Body.String())
	}
}
