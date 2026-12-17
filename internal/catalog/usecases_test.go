package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func TestCatalogUseCaseMetadata(t *testing.T) {
	descriptors, err := (&Service{}).UseCases()
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{
		"catalog_list_v1", "catalog_create_v1", "catalog_update_v1", "catalog_archive_v1",
		"catalog_unarchive_v1", "catalog_delete_v1", "catalog_price_add_v1",
		"catalog_price_update_v1", "catalog_price_delete_v1",
	}
	if len(descriptors) != len(ids) {
		t.Fatalf("got %d descriptors, want %d", len(descriptors), len(ids))
	}
	registry := usecases.NewRegistry()
	for i, descriptor := range descriptors {
		if descriptor.ID != ids[i] {
			t.Fatalf("descriptor %d = %q, want %q", i, descriptor.ID, ids[i])
		}
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
		if descriptor.SupportedSurfaces[0] != usecases.SurfaceAPI || !descriptor.Supports(usecases.SurfacePrivateUI) {
			t.Fatalf("%s surfaces = %v", descriptor.ID, descriptor.SupportedSurfaces)
		}
		if !descriptor.Supports(usecases.SurfaceAPI) || !descriptor.Supports(usecases.SurfacePrivateUI) || !descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("%s must support API, private UI, and assistant", descriptor.ID)
		}
		if descriptor.Batch != nil {
			t.Fatalf("%s unexpectedly declares batch metadata", descriptor.ID)
		}
		if descriptor.Risk == usecases.RiskWrite && descriptor.Propose() == nil {
			t.Fatalf("%s has no proposal handler", descriptor.ID)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	deleted, _ := registry.Get("catalog_delete_v1")
	if deleted.Classification.Class != usecases.ActionClassHighRisk || deleted.Classification.Category != usecases.ActionCategoryDestructive || !deleted.ExceptionCandidate {
		t.Fatalf("catalog_delete classification = %+v exceptionCandidate=%v", deleted.Classification, deleted.ExceptionCandidate)
	}
	if len(deleted.Permissions) != 1 || deleted.Permissions[0] != "catalog_entries:delete" {
		t.Fatalf("catalog_delete permissions = %v", deleted.Permissions)
	}
	list, _ := registry.Get("catalog_list_v1")
	if list.Risk != usecases.RiskRead || list.Propose() != nil || list.Permissions[0] != "catalog_entries:read" {
		t.Fatalf("catalog_list metadata = %+v", list.Meta)
	}
}

func catalogKernelFixture(t *testing.T, inUse bool) (*usecases.Kernel, *Service, identity.Principal, identity.WorkspaceID) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "catalog-use-case@example.com", Password: "long-enough-password", WorkspaceName: "Catalog"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "catalog_entries:read")
	if err != nil {
		t.Fatal(err)
	}
	var service *Service
	service = NewService(db, auth, func(context.Context, *sql.Tx, identity.WorkspaceID, EntryID) (bool, error) {
		return inUse, nil
	})
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, auth)
	if err != nil {
		t.Fatal(err)
	}
	return kernel, service, actor, owner.WorkspaceID
}

func catalogExecute(t *testing.T, kernel *usecases.Kernel, actor identity.Principal, useCase string, workspace identity.WorkspaceID, input any) (usecases.Response, error) {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return kernel.Execute(context.Background(), usecases.Request{
		UseCase: useCase, Surface: usecases.SurfaceAPI, PrincipalKind: usecases.PrincipalAPIToken,
		Actor: actor, WorkspaceID: workspace, Input: raw,
	})
}

func TestCatalogUseCasesThroughKernel(t *testing.T) {
	kernel, _, actor, workspace := catalogKernelFixture(t, false)
	amount := "100.00"
	created, err := catalogExecute(t, kernel, actor, "catalog_create_v1", workspace, catalogCreateInput{
		Name: "Consultation", DurationMinutes: new(30),
		Prices: []catalogPriceInput{{Mode: "fixed", Amount: &amount, Currency: "USD", Variant: "Standard"}},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	entry, ok := created.Data.(catalogEntryView)
	if !ok || entry.ID == "" || entry.Revision != 1 || len(entry.Prices) != 1 || entry.Prices[0].ID == "" {
		t.Fatalf("created = %#v", created.Data)
	}
	if created.Reference == nil || created.Reference.Type != "catalog_entry" || created.Reference.ID != entry.ID || created.Reference.Title != "Consultation" {
		t.Fatalf("create reference = %+v", created.Reference)
	}
	entryID, priceID, priceRevision := entry.ID, entry.Prices[0].ID, entry.Prices[0].Revision

	listed, err := catalogExecute(t, kernel, actor, "catalog_list_v1", workspace, catalogListInput{})
	if err != nil {
		t.Fatal(err)
	}
	if entries, ok := listed.Data.([]catalogEntryView); !ok || len(entries) != 1 || entries[0].ID != entryID {
		t.Fatalf("listed = %#v", listed.Data)
	}

	if _, err := catalogExecute(t, kernel, actor, "catalog_update_v1", workspace, catalogUpdateInput{EntryID: entryID, Name: "Stale", Revision: 999}); !errors.Is(err, workspacetools.ErrPreconditionFailed) || !errors.Is(err, ErrConflict) {
		t.Fatalf("stale update error = %v", err)
	}
	if _, err := catalogExecute(t, kernel, actor, "catalog_update_v1", workspace, catalogUpdateInput{EntryID: entryID, Name: "Updated", DurationMinutes: new(45), Revision: 1}); err != nil {
		t.Fatalf("update: %v", err)
	}

	changed := "75.00"
	if _, err := catalogExecute(t, kernel, actor, "catalog_price_update_v1", workspace, catalogPriceUpdateInput{
		EntryID: entryID, PriceID: priceID, Revision: priceRevision + 5,
		Mode: "fixed", Amount: &changed, Currency: "USD", Variant: "Standard",
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale price update error = %v", err)
	}
	updatedPrice, err := catalogExecute(t, kernel, actor, "catalog_price_update_v1", workspace, catalogPriceUpdateInput{
		EntryID: entryID, PriceID: priceID, Revision: priceRevision,
		Mode: "fixed", Amount: &changed, Currency: "USD", Variant: "Standard",
	})
	if err != nil {
		t.Fatalf("price update: %v", err)
	}
	if updatedPrice.Reference == nil || updatedPrice.Reference.Type != "catalog_price" || updatedPrice.Reference.ID != priceID {
		t.Fatalf("price update reference = %+v", updatedPrice.Reference)
	}

	added, err := catalogExecute(t, kernel, actor, "catalog_price_add_v1", workspace, catalogPriceAddInput{
		EntryID: entryID, Mode: "manual", Currency: "USD", Variant: "Follow-up",
	})
	if err != nil {
		t.Fatalf("price add: %v", err)
	}
	addedPrice, ok := added.Data.(catalogPriceView)
	if !ok || addedPrice.ID == "" || addedPrice.Revision == 0 {
		t.Fatalf("added price = %#v", added.Data)
	}
	if _, err := catalogExecute(t, kernel, actor, "catalog_price_delete_v1", workspace, catalogPriceDeleteInput{EntryID: entryID, PriceID: addedPrice.ID}); err != nil {
		t.Fatalf("price delete: %v", err)
	}
	if _, err := catalogExecute(t, kernel, actor, "catalog_price_delete_v1", workspace, catalogPriceDeleteInput{EntryID: entryID, PriceID: priceID}); !errors.Is(err, ErrLastPrice) || !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("last price delete error = %v", err)
	}

	if _, err := catalogExecute(t, kernel, actor, "catalog_archive_v1", workspace, catalogEntryInput{EntryID: entryID}); err != nil {
		t.Fatalf("archive: %v", err)
	}
	active, err := catalogExecute(t, kernel, actor, "catalog_list_v1", workspace, catalogListInput{})
	if err != nil {
		t.Fatal(err)
	}
	if entries, ok := active.Data.([]catalogEntryView); !ok || len(entries) != 0 {
		t.Fatalf("active after archive = %#v", active.Data)
	}
	all, err := catalogExecute(t, kernel, actor, "catalog_list_v1", workspace, catalogListInput{IncludeArchived: true})
	if err != nil {
		t.Fatal(err)
	}
	if entries, ok := all.Data.([]catalogEntryView); !ok || len(entries) != 1 || !entries[0].Archived {
		t.Fatalf("all after archive = %#v", all.Data)
	}
	if _, err := catalogExecute(t, kernel, actor, "catalog_unarchive_v1", workspace, catalogEntryInput{EntryID: entryID}); err != nil {
		t.Fatalf("unarchive: %v", err)
	}

	proposal, err := kernel.Propose(context.Background(), usecases.Request{
		UseCase: "catalog_delete_v1", Surface: usecases.SurfaceAPI, PrincipalKind: usecases.PrincipalAPIToken,
		Actor: actor, WorkspaceID: workspace,
		Input: json.RawMessage(`{"entryId":"` + entryID + `"}`),
	})
	if err != nil {
		t.Fatalf("propose delete: %v", err)
	}
	if p, ok := proposal.(workspacetools.Proposal); !ok || p.TargetType != "catalog_entry" || p.PreconditionHash == "" {
		t.Fatalf("delete proposal = %#v", proposal)
	}
	deleted, err := catalogExecute(t, kernel, actor, "catalog_delete_v1", workspace, catalogEntryInput{EntryID: entryID})
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if deleted.Reference == nil || deleted.Reference.ID != entryID {
		t.Fatalf("delete reference = %+v", deleted.Reference)
	}

	if _, err := catalogExecute(t, kernel, actor, "catalog_list_v1", workspace+1, catalogListInput{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("foreign workspace list error = %v", err)
	}
	if _, err := catalogExecute(t, kernel, actor, "catalog_delete_v1", workspace+1, catalogEntryInput{EntryID: entryID}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("foreign workspace delete error = %v", err)
	}
}
