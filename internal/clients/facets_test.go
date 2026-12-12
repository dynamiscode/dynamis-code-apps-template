package clients

import (
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func facetSum(entries []FacetCount) int {
	total := 0
	for _, entry := range entries {
		total += entry.Count
	}
	return total
}

func facetCount(entries []FacetCount, value string) int {
	for _, entry := range entries {
		if entry.Value == value {
			return entry.Count
		}
	}
	return 0
}

func TestListFacetsArchivedConditionalReader(t *testing.T) {
	own := []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}
	f, actor, _ := conditionalFixture(t, []identity.RoleGrant{{Permission: clientRead, Conditions: own}, {Permission: clientCreate}, {Permission: clientArchive}})
	audit := identity.AuditContext{}
	hiddenActive, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "match hidden active"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	hiddenArchived, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "match hidden archived"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Archive(f.ctx, f.owner, f.workspaceID, hiddenArchived.ID, audit); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Create(f.ctx, actor, f.workspaceID, Input{DisplayName: "match own active"}, audit); err != nil {
		t.Fatal(err)
	}
	_ = hiddenActive
	ownArchived, err := f.service.Create(f.ctx, actor, f.workspaceID, Input{DisplayName: "match own archived"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Archive(f.ctx, actor, f.workspaceID, ownArchived.ID, audit); err != nil {
		t.Fatal(err)
	}

	// The conditional reader's archived facets exclude the owner's hidden
	// rows and sum to the visible total with the selector removed.
	page, err := f.service.List(f.ctx, actor, f.workspaceID, ListInput{Page: 1, Limit: 10, Search: "match"})
	if err != nil || page.Total != 1 {
		t.Fatalf("conditional active list: %+v %v", page, err)
	}
	archived := page.Facets["archived"]
	if facetCount(archived, ArchivedActive) != 1 || facetCount(archived, ArchivedOnly) != 1 || facetSum(archived) != 2 {
		t.Fatalf("archived facets = %+v, want active 1 + archived 1", archived)
	}
	page, err = f.service.List(f.ctx, actor, f.workspaceID, ListInput{Page: 1, Limit: 10, Search: "match", Archived: ArchivedOnly})
	if err != nil || page.Total != 1 {
		t.Fatalf("conditional archived list: %+v %v", page, err)
	}
	if got := facetSum(page.Facets["archived"]); got != 2 {
		t.Fatalf("archived facet sum = %d, want 2: %+v", got, page.Facets["archived"])
	}
	// No client_fields:read grant: no custom-field dimensions (degraded-empty).
	for dimension := range page.Facets {
		if dimension != "archived" {
			t.Fatalf("unexpected facet dimension %q without field read", dimension)
		}
	}

	// The owner sees every row in the same facets.
	page, err = f.service.List(f.ctx, f.owner, f.workspaceID, ListInput{Page: 1, Limit: 10, Search: "match"})
	if err != nil || page.Total != 2 {
		t.Fatalf("owner active list: %+v %v", page, err)
	}
	archived = page.Facets["archived"]
	if facetCount(archived, ArchivedActive) != 2 || facetCount(archived, ArchivedOnly) != 2 || facetSum(archived) != 4 {
		t.Fatalf("owner archived facets = %+v, want active 2 + archived 2", archived)
	}
}

func TestListFacetsChoiceAndYesNoFields(t *testing.T) {
	f := newFixture(t)
	audit := identity.AuditContext{}
	tier, err := f.service.DefineField(f.ctx, f.owner, f.workspaceID, FieldInput{Label: "Tier", Type: FieldTypeSingleChoice}, audit)
	if err != nil {
		t.Fatal(err)
	}
	gold, err := f.service.AddOption(f.ctx, f.owner, f.workspaceID, tier.ID, "Gold", audit)
	if err != nil {
		t.Fatal(err)
	}
	silver, err := f.service.AddOption(f.ctx, f.owner, f.workspaceID, tier.ID, "Silver", audit)
	if err != nil {
		t.Fatal(err)
	}
	vip, err := f.service.DefineField(f.ctx, f.owner, f.workspaceID, FieldInput{Label: "VIP", Type: FieldTypeYesNo}, audit)
	if err != nil {
		t.Fatal(err)
	}
	create := func(name string) Client {
		t.Helper()
		client, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: name}, audit)
		if err != nil {
			t.Fatal(err)
		}
		return client
	}
	set := func(client Client, fieldID FieldID, value string) Client {
		t.Helper()
		updated, err := f.service.SetValue(f.ctx, f.owner, f.workspaceID, client.ID, client.Version, fieldID, value, audit)
		if err != nil {
			t.Fatal(err)
		}
		return updated
	}
	ada := set(create("Ada"), tier.ID, gold.ID.String())
	ada = set(ada, vip.ID, "true")
	bea := set(create("Bea"), tier.ID, gold.ID.String())
	bea = set(bea, vip.ID, "false")
	set(create("Cy"), tier.ID, silver.ID.String())

	// Filtered by tier=gold: tier facets exclude their own filter (counts
	// still sum to the full filtered total), vip facets keep it.
	page, err := f.service.List(f.ctx, f.owner, f.workspaceID, ListInput{Page: 1, Limit: 10, Filters: []FilterInput{{Field: tier.ID.String(), Op: OpEquals, Value: gold.ID.String()}}})
	if err != nil || page.Total != 2 {
		t.Fatalf("tier-filtered list: %+v %v", page, err)
	}
	tierFacets := page.Facets[tier.ID.String()]
	if facetCount(tierFacets, gold.ID.String()) != 2 || facetCount(tierFacets, silver.ID.String()) != 1 || facetCount(tierFacets, "") != 0 || facetSum(tierFacets) != 3 {
		t.Fatalf("tier facets = %+v, want gold 2 + silver 1", tierFacets)
	}
	vipFacets := page.Facets[vip.ID.String()]
	if facetCount(vipFacets, "true") != 1 || facetCount(vipFacets, "false") != 1 || facetSum(vipFacets) != page.Total {
		t.Fatalf("vip facets = %+v, want true 1 + false 1", vipFacets)
	}
	if got := facetSum(page.Facets["archived"]); got != page.Total {
		t.Fatalf("archived facet sum = %d, want total %d", got, page.Total)
	}

	// Unfiltered: the unset bucket appears on tier (Cy has silver; add one
	// client with no tier to prove the "" bucket sums to the total).
	create("Dan")
	page, err = f.service.List(f.ctx, f.owner, f.workspaceID, ListInput{Page: 1, Limit: 10})
	if err != nil || page.Total != 4 {
		t.Fatalf("unfiltered list: %+v %v", page, err)
	}
	tierFacets = page.Facets[tier.ID.String()]
	if facetCount(tierFacets, "") != 1 || facetSum(tierFacets) != 4 {
		t.Fatalf("tier facets = %+v, want gold 2 + silver 1 + unset 1", tierFacets)
	}
	_ = bea
}
