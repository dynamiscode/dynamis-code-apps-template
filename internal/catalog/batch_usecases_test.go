package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func TestCatalogBatchUseCasesRegister(t *testing.T) {
	parents, err := (&Service{}).UseCases()
	if err != nil {
		t.Fatal(err)
	}
	batches, err := BatchUseCases(parents)
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range append(parents, batches...) {
		if err := registry.Register(descriptor); err != nil {
			t.Fatalf("register %s: %v", descriptor.ID, err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{
		"catalog_bulk_create_v1", "catalog_bulk_update_v1", "catalog_bulk_archive_v1",
		"catalog_bulk_unarchive_v1", "catalog_price_bulk_add_v1", "catalog_price_bulk_update_v1",
		"catalog_price_bulk_delete_v1",
	} {
		if _, ok := registry.Get(id); !ok {
			t.Fatalf("missing batch %q", id)
		}
	}
	if _, ok := registry.Get("catalog_bulk_delete_v1"); ok {
		t.Fatal("approval-gated catalog delete must not have a batch")
	}
	batch, _ := registry.Get("catalog_bulk_update_v1")
	if batch.Propose() == nil || !batch.Supports(usecases.SurfaceAssistant) {
		t.Fatal("catalog bulk update must carry the parent exact proposal to the assistant surface")
	}
	firstID, secondID := EntryID(1).String(), EntryID(2).String()
	value, err := batch.Propose()(context.Background(), usecases.Execution{Descriptor: batch},
		json.RawMessage(fmt.Sprintf(`{"items":[{"entryId":%q,"name":"A","durationMinutes":30,"revision":3},{"entryId":%q,"name":"B","durationMinutes":45,"revision":1}]}`, firstID, secondID)))
	if err != nil {
		t.Fatal(err)
	}
	proposal, ok := value.(workspacetools.Proposal)
	if !ok || !strings.HasPrefix(proposal.PreconditionHash, "batch-v1:") ||
		!strings.Contains(proposal.TargetSummary, "catalog entry "+firstID) || !strings.Contains(proposal.TargetSummary, "catalog entry "+secondID) {
		t.Fatalf("aggregate catalog proposal = %#v", value)
	}
}
