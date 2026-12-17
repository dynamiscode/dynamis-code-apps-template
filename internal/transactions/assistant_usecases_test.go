package transactions

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func transactionUseCaseFixture(t *testing.T) (*Service, *identity.Service, identity.Principal, identity.WorkspaceID) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "usecase-tx@example.com", Password: "long-enough-password", WorkspaceName: "Use Case Money"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	return NewService(db, auth), auth, actor, owner.WorkspaceID
}

func transactionUseCaseKernel(t *testing.T, auth *identity.Service, descriptors []*usecases.Descriptor) *usecases.Kernel {
	t.Helper()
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
	return kernel
}

func exeContext(t *testing.T) context.Context {
	t.Helper()
	return context.Background()
}

func TestAssistantUseCasesDeclareClassificationAndProposals(t *testing.T) {
	s := &Service{}
	descriptors, err := s.AssistantUseCases()
	if err != nil {
		t.Fatalf("AssistantUseCases() error = %v", err)
	}
	if len(descriptors) != 16 {
		t.Fatalf("AssistantUseCases() returned %d descriptors, want 16", len(descriptors))
	}
	byID := make(map[string]*usecases.Descriptor, len(descriptors))
	for _, descriptor := range descriptors {
		byID[descriptor.ID] = descriptor
		if len(descriptor.Permissions) == 0 {
			t.Fatalf("%s has no permissions", descriptor.ID)
		}
		if descriptor.Writable() {
			if descriptor.Propose() == nil {
				t.Fatalf("%s is writable but has no Propose handler", descriptor.ID)
			}
			if descriptor.EffectiveClassification().Class == usecases.ActionClassUnclassified {
				t.Fatalf("%s has unclassified write risk", descriptor.ID)
			}
		} else if descriptor.Propose() != nil {
			t.Fatalf("%s is read-only but has a Propose handler", descriptor.ID)
		}
	}
	for _, id := range []string{"transactions_list_v1", "transactions_totals_v1", "transactions_methods_v1", "transactions_categories_v1", "payment_methods_check_v1", "expense_category_check_v1", "transaction_settings_get_v1"} {
		descriptor, ok := byID[id]
		if !ok {
			t.Fatalf("missing read use case %s", id)
		}
		if descriptor.Risk != usecases.RiskRead {
			t.Fatalf("%s risk = %s, want read", id, descriptor.Risk)
		}
	}
	for _, id := range []string{"transactions_create_v1", "transactions_update_v1", "transactions_void_v1"} {
		descriptor, ok := byID[id]
		if !ok {
			t.Fatalf("missing financial write use case %s", id)
		}
		classification := descriptor.EffectiveClassification()
		if classification.Class != usecases.ActionClassHighRisk || classification.Category != usecases.ActionCategoryFinancial {
			t.Fatalf("%s classification = %+v, want high_risk financial", id, classification)
		}
	}
	if !byID["transactions_void_v1"].ExceptionCandidate {
		t.Fatal("transactions_void_v1 is not an exception candidate")
	}
	for _, id := range []string{"transactions_method_create_v1", "transactions_method_update_v1", "transactions_category_create_v1", "transactions_category_rename_v1", "transactions_category_archive_v1"} {
		descriptor, ok := byID[id]
		if !ok {
			t.Fatalf("missing write use case %s", id)
		}
		classification := descriptor.EffectiveClassification()
		if classification.Class != usecases.ActionClassOrdinary {
			t.Fatalf("%s classification = %+v, want ordinary", id, classification)
		}
	}
}

func TestTransactionUseCasesReadWriteProposalsAndSettings(t *testing.T) {
	service, auth, actor, workspace := transactionUseCaseFixture(t)
	descriptors, err := service.AssistantUseCases()
	if err != nil {
		t.Fatal(err)
	}
	kernel := transactionUseCaseKernel(t, auth, descriptors)
	ctx := exeContext(t)
	execute := func(id, input string) usecases.Response {
		t.Helper()
		response, err := kernel.Execute(ctx, usecases.Request{
			UseCase: id, Surface: usecases.SurfaceAssistant, PrincipalKind: usecases.PrincipalAssistantDelegation,
			Actor: actor, WorkspaceID: workspace, Input: []byte(input),
		})
		if err != nil {
			t.Fatalf("%s execute error = %v", id, err)
		}
		return response
	}
	propose := func(id, input string) workspacetools.Proposal {
		t.Helper()
		value, err := kernel.Propose(ctx, usecases.Request{
			UseCase: id, Surface: usecases.SurfaceAssistant, PrincipalKind: usecases.PrincipalAssistantDelegation,
			Actor: actor, WorkspaceID: workspace, Input: []byte(input),
		})
		if err != nil {
			t.Fatalf("%s propose error = %v", id, err)
		}
		proposal, ok := value.(workspacetools.Proposal)
		if !ok {
			t.Fatalf("%s proposal type = %T", id, value)
		}
		return proposal
	}

	created := execute("transactions_create_v1", `{"description":"Payment","direction":"in","amountMinor":2500,"currency":"USD","paymentMethod":"cash","occurredOn":"2024-01-15"}`)
	createView, ok := created.Data.(transactionCreateView)
	if !ok || createView.EntryID == "" {
		t.Fatalf("create response = %#v", created.Data)
	}
	if created.Reference == nil || created.Reference.Type != "transaction" || created.Reference.ID != createView.EntryID {
		t.Fatalf("create reference = %#v", created.Reference)
	}

	list := execute("transactions_list_v1", `{"page":1,"limit":5}`)
	listView, ok := list.Data.(transactionListView)
	if !ok || listView.Total != 1 || len(listView.Entries) != 1 || listView.Entries[0].Description != "Payment" {
		t.Fatalf("list response = %#v", list.Data)
	}
	queried := execute("transactions_list_v1", `{"query":"direction=in&limit=1&page=1"}`)
	if view, ok := queried.Data.(transactionListView); !ok || view.Total != 1 || view.Page != 1 {
		t.Fatalf("query list response = %#v", queried.Data)
	}
	if _, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "transactions_list_v1", Surface: usecases.SurfaceAssistant, PrincipalKind: usecases.PrincipalAssistantDelegation,
		Actor: actor, WorkspaceID: workspace, Input: []byte(`{"query":"sort=bogus"}`),
	}); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("invalid list query err = %v", err)
	}
	totals := execute("transactions_totals_v1", `{"period":"custom","start":"2024-01-01","end":"2024-01-31"}`)
	if _, ok := totals.Data.(Totals); !ok {
		t.Fatalf("totals response = %#v", totals.Data)
	}
	methods := execute("transactions_methods_v1", `{}`)
	if view, ok := methods.Data.(transactionMethodsView); !ok || len(view.Methods) == 0 {
		t.Fatalf("methods response = %#v", methods.Data)
	}
	categories := execute("transactions_categories_v1", `{}`)
	if _, ok := categories.Data.(transactionCategoriesView); !ok {
		t.Fatalf("categories response = %#v", categories.Data)
	}

	methodCheck := execute("payment_methods_check_v1", `{"name":"Card Two"}`)
	if view, ok := methodCheck.Data.(transactionNameCheckView); !ok || !view.Available || view.Name != "Card Two" {
		t.Fatalf("method check before create = %#v", methodCheck.Data)
	}
	methodCreated := execute("transactions_method_create_v1", `{"name":"Card Two","enabled":true}`)
	methodView, ok := methodCreated.Data.(transactionMethodView)
	if !ok || methodView.ID == "" {
		t.Fatalf("method create response = %#v", methodCreated.Data)
	}
	methodCheck = execute("payment_methods_check_v1", `{"name":"Card Two"}`)
	if view, ok := methodCheck.Data.(transactionNameCheckView); !ok || view.Available {
		t.Fatalf("method check after create = %#v", methodCheck.Data)
	}
	methodUpdated := execute("transactions_method_update_v1", `{"id":"`+methodView.ID+`","name":"Card Three","enabled":false}`)
	if view, ok := methodUpdated.Data.(transactionMethodView); !ok || view.Name != "Card Three" || view.Enabled {
		t.Fatalf("method update response = %#v", methodUpdated.Data)
	}

	categoryCheck := execute("expense_category_check_v1", `{"name":"Supplies"}`)
	if view, ok := categoryCheck.Data.(transactionNameCheckView); !ok || !view.Available {
		t.Fatalf("category check before create = %#v", categoryCheck.Data)
	}
	categoryCreated := execute("transactions_category_create_v1", `{"name":"Supplies"}`)
	categoryView, ok := categoryCreated.Data.(transactionCategoryView)
	if !ok || categoryView.ID == "" {
		t.Fatalf("category create response = %#v", categoryCreated.Data)
	}
	categoryCheck = execute("expense_category_check_v1", `{"name":"Supplies"}`)
	if view, ok := categoryCheck.Data.(transactionNameCheckView); !ok || view.Available {
		t.Fatalf("category check after create = %#v", categoryCheck.Data)
	}
	renamed := execute("transactions_category_rename_v1", `{"categoryId":"`+categoryView.ID+`","name":"Office"}`)
	if view, ok := renamed.Data.(transactionCategoryView); !ok || view.Name != "Office" {
		t.Fatalf("category rename response = %#v", renamed.Data)
	}
	archived := execute("transactions_category_archive_v1", `{"categoryId":"`+categoryView.ID+`"}`)
	if view, ok := archived.Data.(transactionCategoryView); !ok || !view.Archived {
		t.Fatalf("category archive response = %#v", archived.Data)
	}

	updateInput := `{"entryId":"` + createView.EntryID + `","expectedRevision":1,"field":"note","value":"Updated note"}`
	updateProposal := propose("transactions_update_v1", updateInput)
	if updateProposal.PreconditionHash == "" || updateProposal.TargetType != "transactions_entry" {
		t.Fatalf("update proposal = %+v", updateProposal)
	}
	updated := execute("transactions_update_v1", updateInput)
	updatedEntry, ok := updated.Data.(Entry)
	if !ok || updatedEntry.Note != "Updated note" || updated.Reference == nil {
		t.Fatalf("update response = %#v", updated.Data)
	}
	if _, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "transactions_update_v1", Surface: usecases.SurfaceAssistant, PrincipalKind: usecases.PrincipalAssistantDelegation,
		Actor: actor, WorkspaceID: workspace, Input: []byte(updateInput),
	}); !errors.Is(err, workspacetools.ErrPreconditionFailed) {
		t.Fatalf("stale update err = %v", err)
	}

	voidInput := `{"entryId":"` + createView.EntryID + `","reason":"Duplicate"}`
	voidProposal := propose("transactions_void_v1", voidInput)
	if voidProposal.PreconditionHash == "" || voidProposal.TargetKey != int64(updatedEntry.ID) {
		t.Fatalf("void proposal = %+v", voidProposal)
	}
	voided := execute("transactions_void_v1", voidInput)
	voidedEntry, ok := voided.Data.(Entry)
	if !ok || voidedEntry.VoidedAt == "" || voided.Reference == nil {
		t.Fatalf("void response = %#v", voided.Data)
	}
	if _, err := kernel.Propose(ctx, usecases.Request{
		UseCase: "transactions_void_v1", Surface: usecases.SurfaceAssistant, PrincipalKind: usecases.PrincipalAssistantDelegation,
		Actor: actor, WorkspaceID: workspace, Input: []byte(voidInput),
	}); !errors.Is(err, workspacetools.ErrPreconditionFailed) {
		t.Fatalf("void after void err = %v", err)
	}

	settings := execute("transaction_settings_get_v1", `{}`)
	settingsView, ok := settings.Data.(TransactionSettingsView)
	if !ok || !settingsView.TransactionsEnabled || settingsView.WorkspaceName != "Use Case Money" ||
		!settingsView.CanReadMethods || !settingsView.CanCreateMethod || !settingsView.CanUpdateMethod ||
		!settingsView.CanReadCategories || !settingsView.CanCreateCategory || !settingsView.CanUpdateCategory || !settingsView.CanArchiveCategory {
		t.Fatalf("settings response = %#v", settings.Data)
	}
}

func TestTransactionUseCasesDenyCrossWorkspace(t *testing.T) {
	service, auth, actor, _ := transactionUseCaseFixture(t)
	descriptors, err := service.AssistantUseCases()
	if err != nil {
		t.Fatal(err)
	}
	kernel := transactionUseCaseKernel(t, auth, descriptors)
	other, err := auth.CreateWorkspace(exeContext(t), actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kernel.Execute(exeContext(t), usecases.Request{
		UseCase: "transactions_list_v1", Surface: usecases.SurfaceAssistant, PrincipalKind: usecases.PrincipalAssistantDelegation,
		Actor: actor, WorkspaceID: other, Input: []byte(`{"limit":1}`),
	}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("	cross-workspace list err = %v", err)
	}
}
