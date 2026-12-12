package transactions

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func facetSumT(entries []FacetCount) int {
	total := 0
	for _, e := range entries {
		total += e.Count
	}
	return total
}

func facetCountT(entries []FacetCount, value string) int {
	for _, e := range entries {
		if e.Value == value {
			return e.Count
		}
	}
	return 0
}

func TestFacetsExactAndExcludeSelf(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "facets@example.com", Password: "long-enough-password", WorkspaceName: "Facets"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	ws := owner.WorkspaceID
	if err := currency.NewService(db, auth).SetCurrencies(ctx, actor, ws, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}}); err != nil {
		t.Fatal(err)
	}
	category, err := s.ChangeCategory(ctx, actor, ws, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	clientSvc := clients.NewService(db, config.SQLite, auth, 10)
	client, err := clientSvc.Create(ctx, actor, ws, clients.Input{DisplayName: "Facet Client"}, identity.AuditContext{})
	if err != nil || client.ID == 0 {
		t.Fatalf("client = %+v, %v", client, err)
	}
	create := func(input Input) {
		t.Helper()
		if _, err := s.Create(ctx, actor, ws, input); err != nil {
			t.Fatalf("create %+v: %v", input, err)
		}
	}
	// Categories exist only on out entries (domain rule).
	create(Input{Description: "A", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01", ClientID: &client.ID})
	create(Input{Description: "B", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "card", OccurredOn: "2024-01-01"})
	create(Input{Description: "C", Direction: "out", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01", CategoryID: &category.ID, ClientID: &client.ID})
	create(Input{Description: "D", Direction: "out", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01", CategoryID: &category.ID})

	facets, err := s.Facets(ctx, actor, ws, ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if facetCountT(facets["direction"], "in") != 2 || facetCountT(facets["direction"], "out") != 2 || facetSumT(facets["direction"]) != 4 {
		t.Fatalf("direction facets = %+v", facets["direction"])
	}
	if facetCountT(facets["payment_method"], "cash") != 3 || facetCountT(facets["payment_method"], "card") != 1 {
		t.Fatalf("payment facets = %+v", facets["payment_method"])
	}
	if facetCountT(facets["category_id"], category.ID.String()) != 2 || facetCountT(facets["category_id"], "") != 2 {
		t.Fatalf("category facets = %+v", facets["category_id"])
	}
	if facetCountT(facets["client_id"], client.ID.String()) != 2 || facetCountT(facets["client_id"], "") != 2 {
		t.Fatalf("client facets = %+v", facets["client_id"])
	}
	if _, ok := facets["currency"]; ok {
		t.Fatalf("unexpected currency facet: %+v", facets)
	}

	// Exclude-self: direction still sums to 4, other dimensions keep it.
	facets, err = s.Facets(ctx, actor, ws, ListFilter{Direction: "in", PaymentMethod: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	if facetCountT(facets["direction"], "in") != 1 || facetCountT(facets["direction"], "out") != 2 || facetSumT(facets["direction"]) != 3 {
		t.Fatalf("exclude-self direction facets = %+v", facets["direction"])
	}
	if facetCountT(facets["payment_method"], "cash") != 1 || facetCountT(facets["payment_method"], "card") != 1 || facetSumT(facets["payment_method"]) != 2 {
		t.Fatalf("payment facets under direction filter = %+v", facets["payment_method"])
	}
	if facetSumT(facets["category_id"]) != 1 || facetSumT(facets["client_id"]) != 1 {
		t.Fatalf("kept-filter facets = %+v", facets)
	}

	// Exclude-self also drops same-field conditions: the direction
	// dimension sums to 4 (condition removed), other dimensions keep it.
	facets, err = s.Facets(ctx, actor, ws, ListFilter{Conditions: []ListCondition{{Field: "direction", Op: "equals", Value: "in"}}})
	if err != nil {
		t.Fatal(err)
	}
	if facetCountT(facets["direction"], "in") != 2 || facetCountT(facets["direction"], "out") != 2 || facetSumT(facets["direction"]) != 4 {
		t.Fatalf("condition exclude-self direction facets = %+v", facets["direction"])
	}
	if facetCountT(facets["payment_method"], "cash") != 1 || facetCountT(facets["payment_method"], "card") != 1 || facetSumT(facets["payment_method"]) != 2 {
		t.Fatalf("condition-kept payment facets = %+v", facets["payment_method"])
	}
	// Same-field condition on payment_method: that dimension sums to 4,
	// direction keeps the cash-only filter.
	facets, err = s.Facets(ctx, actor, ws, ListFilter{Conditions: []ListCondition{{Field: "payment_method", Op: "equals", Value: "cash"}}})
	if err != nil {
		t.Fatal(err)
	}
	if facetCountT(facets["payment_method"], "cash") != 3 || facetCountT(facets["payment_method"], "card") != 1 || facetSumT(facets["payment_method"]) != 4 {
		t.Fatalf("condition exclude-self payment facets = %+v", facets["payment_method"])
	}
	if facetCountT(facets["direction"], "in") != 1 || facetCountT(facets["direction"], "out") != 2 {
		t.Fatalf("condition-kept direction facets = %+v", facets["direction"])
	}
	// Same-field conditions on the id dimensions behave likewise.
	facets, err = s.Facets(ctx, actor, ws, ListFilter{Conditions: []ListCondition{{Field: "category_id", Op: "equals", Value: category.ID.String()}}})
	if err != nil {
		t.Fatal(err)
	}
	if facetCountT(facets["category_id"], category.ID.String()) != 2 || facetSumT(facets["category_id"]) != 4 {
		t.Fatalf("condition exclude-self category facets = %+v", facets["category_id"])
	}
	if facetSumT(facets["direction"]) != 2 {
		t.Fatalf("condition-kept direction facets = %+v", facets["direction"])
	}
	facets, err = s.Facets(ctx, actor, ws, ListFilter{Conditions: []ListCondition{{Field: "client_id", Op: "equals", Value: client.ID.String()}}})
	if err != nil {
		t.Fatal(err)
	}
	if facetCountT(facets["client_id"], client.ID.String()) != 2 || facetSumT(facets["client_id"]) != 4 {
		t.Fatalf("condition exclude-self client facets = %+v", facets["client_id"])
	}
	if facetSumT(facets["direction"]) != 2 {
		t.Fatalf("condition-kept direction facets = %+v", facets["direction"])
	}

	// Search with no matches: dimensions present but empty, never zero rows.
	facets, err = s.Facets(ctx, actor, ws, ListFilter{Search: "no-such-entry"})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"direction", "payment_method", "category_id", "client_id"} {
		entries, ok := facets[name]
		if !ok || entries == nil || len(entries) != 0 {
			t.Fatalf("%s facets = %+v ok=%v", name, entries, ok)
		}
	}
	if _, err := s.Facets(ctx, actor, ws, ListFilter{Direction: "sideways"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid direction err = %v", err)
	}
	// Outsider principal (wrong workspace) gets an error, never counts.
	if got, err := s.Facets(ctx, identity.Principal{UserID: actor.UserID, WorkspaceID: ws + 1}, ws, ListFilter{}); err == nil || got != nil {
		t.Fatalf("outsider facets = %+v, %v", got, err)
	}
}

func TestFacetsConditionalGrantAndDegraded(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	own := []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}
	service, _, owner, actor, _ := transactionAuthorizationFixture(t, []identity.RoleGrant{
		{Permission: "transactions:read", Conditions: own},
		{Permission: "transactions:create"},
		{Permission: "currencies:read"},
		{Permission: "payment_methods:read"},
		{Permission: "expense_categories:read"},
		{Permission: "clients:read"},
	})
	ws := actor.WorkspaceID
	for _, input := range []Input{
		{Description: "Theirs in", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01"},
		{Description: "Theirs out", Direction: "out", AmountMinor: 100, Currency: "USD", PaymentMethod: "card", OccurredOn: "2024-01-01"},
	} {
		if _, err := service.Create(ctx, owner, ws, input); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := service.Create(ctx, actor, ws, Input{Description: "Mine", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01"}); err != nil {
		t.Fatal(err)
	}
	facets, err := service.Facets(ctx, actor, ws, ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if facetCountT(facets["direction"], "in") != 1 || facetCountT(facets["direction"], "out") != 0 || facetSumT(facets["direction"]) != 1 {
		t.Fatalf("conditional direction facets = %+v", facets["direction"])
	}
	if facetCountT(facets["payment_method"], "cash") != 1 || facetCountT(facets["payment_method"], "card") != 0 {
		t.Fatalf("conditional payment facets = %+v", facets["payment_method"])
	}
	if facetCountT(facets["category_id"], "") != 1 || facetCountT(facets["client_id"], "") != 1 {
		t.Fatalf("conditional facets = %+v", facets)
	}

	// Without related reads, those dimensions are omitted (degraded-empty);
	// direction remains.
	service, _, owner, actor, _ = transactionAuthorizationFixture(t, []identity.RoleGrant{
		{Permission: "transactions:read"},
		{Permission: "transactions:create"},
		{Permission: "currencies:read"},
	})
	ws = actor.WorkspaceID
	if _, err := service.Create(ctx, owner, ws, Input{Description: "Sale", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash", OccurredOn: "2024-01-01"}); err != nil {
		t.Fatal(err)
	}
	facets, err = service.Facets(ctx, actor, ws, ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if facetCountT(facets["direction"], "in") != 1 {
		t.Fatalf("degraded direction facets = %+v", facets["direction"])
	}
	for _, name := range []string{"payment_method", "category_id", "client_id"} {
		if _, ok := facets[name]; ok {
			t.Fatalf("unexpected %s facet without related read: %+v", name, facets)
		}
	}
}
