package workspacetools

import (
	"context"
	"encoding/json"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestRequiredPermissionsReturnsClone(t *testing.T) {
	tool := Tool{
		Permission:  "clients:read",
		Permissions: []identity.Permission{"clients:read", "clients:update"},
	}
	got := tool.RequiredPermissions()
	got[0] = "mutated:read"
	if tool.Permissions[0] != "clients:read" || tool.RequiredPermissions()[0] != "clients:read" {
		t.Fatalf("mutating returned slice mutated tool: Permissions=%v RequiredPermissions=%v", tool.Permissions, tool.RequiredPermissions())
	}
	fallback := Tool{Permission: "clients:read"}
	fallback.RequiredPermissions()[0] = "mutated:read"
	if fallback.RequiredPermissions()[0] != "clients:read" {
		t.Fatalf("mutating fallback slice mutated tool: %v", fallback.RequiredPermissions())
	}
}

func TestActionClassificationFailsClosedUnlessVerifiedOrdinaryOrHighRisk(t *testing.T) {
	base := Tool{
		Name: "records_update_v1", Title: "Update", Description: "Update", Permission: identity.WorkspaceRead,
		Risk: RiskWrite, Schema: json.RawMessage(`{"type":"object"}`),
		Execute: func(context.Context, identity.Principal, identity.WorkspaceID, json.RawMessage) (Result, error) {
			return Result{}, nil
		},
		Propose: func(context.Context, identity.Principal, identity.WorkspaceID, json.RawMessage) (Proposal, error) {
			return Proposal{}, nil
		},
	}
	if got := base.Classify(); got.Class != ActionClassUnclassified {
		t.Fatalf("missing classification = %+v, want unclassified", got)
	}
	ordinary := base
	ordinary.Classification = OrdinaryAction()
	if got := ordinary.Classify(); got.Class != ActionClassOrdinary || got.Version != ActionCatalogVersion {
		t.Fatalf("ordinary classification = %+v", got)
	}
	stale := ordinary
	stale.Classification.Version = "old"
	if got := stale.Classify(); got.Class != ActionClassUnclassified {
		t.Fatalf("stale ordinary classification = %+v, want unclassified", got)
	}
	categorizedOrdinary := ordinary
	categorizedOrdinary.Classification.Category = ActionCategoryFinancial
	if got := categorizedOrdinary.Classify(); got.Class != ActionClassUnclassified {
		t.Fatalf("categorized ordinary classification = %+v, want unclassified", got)
	}
	readTool := ordinary
	readTool.Risk = RiskRead
	if got := readTool.Classify(); got.Class != ActionClassUnclassified {
		t.Fatalf("ordinary read classification = %+v, want unclassified", got)
	}
	high := base
	high.Classification = HighRiskAction(ActionCategoryFinancial)
	if got := high.Classify(); got.Class != ActionClassHighRisk || got.Category != ActionCategoryFinancial {
		t.Fatalf("high-risk classification = %+v", got)
	}
	invalidHigh := base
	invalidHigh.Classification = HighRiskAction("made_up")
	if got := invalidHigh.Classify(); got.Class != ActionClassUnclassified {
		t.Fatalf("invalid high-risk category = %+v, want unclassified", got)
	}
}
