package transactions

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func TestAssistantToolsCallAuthorizedTransactionsUseCases(t *testing.T) {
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "tool-tx@example.com", Password: "long-enough-password", WorkspaceName: "Money"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	if _, err := service.Create(ctx, actor, owner.WorkspaceID, Input{Description: "Payment", Direction: "in", AmountMinor: 2500, Currency: "usd", PaymentMethod: "cash"}); err != nil {
		t.Fatal(err)
	}
	tools := service.AssistantTools()
	byName := map[string]workspacetools.Tool{}
	for _, tool := range tools {
		if !tool.ReadOnly() && !tool.Writable() {
			t.Fatalf("tool %s is neither a read tool nor a supported write tool", tool.Name)
		}
		byName[tool.Name] = tool
	}
	updateTool, ok := byName["transactions_update_v1"]
	if !ok || !updateTool.Writable() {
		t.Fatal("missing supported write tool transactions_update_v1")
	}
	entries, _, err := service.ListPage(ctx, actor, owner.WorkspaceID, ListFilter{Page: 1, Limit: 1})
	if err != nil || len(entries) != 1 {
		t.Fatalf("seed entries = %+v, %v", entries, err)
	}
	updateArgs := `{"entryId":"` + entries[0].ID.String() + `","expectedRevision":` + strconv.FormatInt(entries[0].Revision, 10) + `,"field":"note","value":"Updated note"}`
	proposal, err := updateTool.Propose(ctx, actor, owner.WorkspaceID, json.RawMessage(updateArgs))
	if err != nil || proposal.PreconditionHash == "" || !strings.Contains(proposal.TargetSummary, "Payment") {
		t.Fatalf("transaction update proposal = %+v, %v", proposal, err)
	}
	executed, err := updateTool.Execute(ctx, actor, owner.WorkspaceID, json.RawMessage(updateArgs))
	if err != nil || !strings.Contains(executed.Summary, "Payment") {
		t.Fatalf("transaction update execute = %+v, %v", executed, err)
	}
	if _, err := updateTool.Execute(ctx, actor, owner.WorkspaceID, json.RawMessage(updateArgs)); !errors.Is(err, workspacetools.ErrPreconditionFailed) {
		t.Fatalf("stale transaction update err = %v", err)
	}
	list, err := byName["transactions_list_v1"].Execute(ctx, actor, owner.WorkspaceID, json.RawMessage(`{"limit":5}`))
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(list.Output)
	if !strings.Contains(string(encoded), `"description":"Payment"`) || !strings.Contains(list.Summary, "1 of 1") {
		t.Fatalf("transactions list result = %s summary=%q", encoded, list.Summary)
	}
	queried, err := byName["transactions_list_v1"].Execute(ctx, actor, owner.WorkspaceID, json.RawMessage(`{"query":"direction=in&limit=1&page=1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if encoded, _ := json.Marshal(queried.Output); !strings.Contains(string(encoded), `"description":"Payment"`) || !strings.Contains(queried.Summary, "1 of 1") {
		t.Fatalf("transactions query result = %s summary=%q", encoded, queried.Summary)
	}
	if _, err := byName["transactions_list_v1"].Execute(ctx, actor, owner.WorkspaceID, json.RawMessage(`{"query":"sort=bogus"}`)); !errors.Is(err, workspacetools.ErrInvalidArguments) {
		t.Fatalf("invalid transaction query err = %v", err)
	}
	totals, err := byName["transactions_totals_v1"].Execute(ctx, actor, owner.WorkspaceID, json.RawMessage(`{"period":"this_month"}`))
	if err != nil || !strings.Contains(totals.Summary, "Calculated totals") {
		t.Fatalf("totals result = %+v, %v", totals, err)
	}
	if result, err := byName["transactions_methods_v1"].Execute(ctx, actor, owner.WorkspaceID, json.RawMessage(`{}`)); err != nil || !strings.Contains(result.Summary, "payment method") {
		t.Fatalf("methods result = %+v, %v", result, err)
	}
	if result, err := byName["transactions_categories_v1"].Execute(ctx, actor, owner.WorkspaceID, json.RawMessage(`{}`)); err != nil || !strings.Contains(result.Summary, "expense categor") {
		t.Fatalf("categories result = %+v, %v", result, err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := byName["transactions_list_v1"].Execute(ctx, actor, other, json.RawMessage(`{"limit":5}`)); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-workspace tool execution err = %v", err)
	}
}

func TestAssistantTransactionUpdateClassificationIsHighRiskFinancial(t *testing.T) {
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
	service := NewService(db, auth)
	for _, tool := range service.AssistantTools() {
		if tool.Name == "transactions_update_v1" {
			got := tool.Classify()
			if got.Class != workspacetools.ActionClassHighRisk || got.Category != workspacetools.ActionCategoryFinancial {
				t.Fatalf("transactions_update_v1 classification = %+v", got)
			}
			return
		}
	}
	t.Fatal("transactions_update_v1 tool not found")
}
