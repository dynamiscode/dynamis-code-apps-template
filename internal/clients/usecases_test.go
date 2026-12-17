package clients

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func clientUseCaseKernel(t *testing.T, f fixture) *usecases.Kernel {
	t.Helper()
	registry := usecases.NewRegistry()
	descriptors, err := f.service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, f.auth)
	if err != nil {
		t.Fatal(err)
	}
	return kernel
}

func executeClientUseCase(t *testing.T, kernel *usecases.Kernel, useCase string, actor identity.Principal, workspaceID identity.WorkspaceID, input string) (usecases.Response, error) {
	t.Helper()
	return kernel.Execute(context.Background(), usecases.Request{
		UseCase: useCase, Surface: usecases.SurfaceAssistant,
		PrincipalKind: usecases.PrincipalAssistantDelegation,
		Actor:         actor, WorkspaceID: workspaceID, Input: json.RawMessage(input),
	})
}

func TestClientUseCasesCoverInventoryWithoutDuplicates(t *testing.T) {
	s := &Service{}
	descriptors, err := s.UseCases()
	if err != nil {
		t.Fatalf("UseCases() error = %v", err)
	}
	expected := map[string]identity.Permission{
		"clients_list_v1":                clientRead,
		"clients_get_v1":                 clientRead,
		"clients_create_v1":              clientCreate,
		"clients_update_v1":              clientUpdate,
		"clients_archive_v1":             clientArchive,
		"clients_unarchive_v1":           clientRestore,
		"clients_delete_v1":              clientDelete,
		"clients_bulk_archive_v1":        clientArchive,
		"clients_bulk_unarchive_v1":      clientRestore,
		"clients_values_list_v1":         clientFieldsRead,
		"clients_value_set_v1":           clientUpdate,
		"clients_value_clear_v1":         clientUpdate,
		"clients_timeline_list_v1":       clientRead,
		"clients_timeline_add_v1":        clientUpdate,
		"client_fields_list_v1":          clientFieldsRead,
		"client_fields_define_v1":        identity.Permission("client_fields:create"),
		"client_fields_batch_create_v1":  identity.Permission("client_fields:create"),
		"client_fields_archive_v1":       identity.Permission("client_fields:archive"),
		"client_fields_restore_v1":       identity.Permission("client_fields:restore"),
		"client_fields_delete_v1":        identity.Permission("client_fields:delete"),
		"client_field_options_list_v1":   clientFieldsRead,
		"client_field_options_add_v1":    identity.Permission("client_fields:create"),
		"client_field_options_delete_v1": identity.Permission("client_fields:delete"),
	}
	reads := map[string]bool{
		"clients_list_v1": true, "clients_get_v1": true, "clients_values_list_v1": true,
		"clients_timeline_list_v1": true, "client_fields_list_v1": true, "client_field_options_list_v1": true,
	}
	destructive := map[string]bool{
		"clients_delete_v1": true, "client_fields_delete_v1": true, "client_field_options_delete_v1": true,
	}
	withProposal := map[string]bool{
		"clients_create_v1": true, "clients_update_v1": true, "clients_archive_v1": true,
		"clients_unarchive_v1": true, "clients_delete_v1": true,
		"clients_value_set_v1": true, "clients_value_clear_v1": true, "clients_timeline_add_v1": true,
		"client_fields_define_v1": true, "client_fields_batch_create_v1": true,
		"client_fields_archive_v1": true, "client_fields_restore_v1": true,
		"client_fields_delete_v1": true, "client_field_options_add_v1": true, "client_field_options_delete_v1": true,
	}
	if len(descriptors) != len(expected) {
		t.Fatalf("UseCases() returned %d descriptors, want %d", len(descriptors), len(expected))
	}
	registry := usecases.NewRegistry()
	seen := map[string]bool{}
	for _, descriptor := range descriptors {
		if seen[descriptor.ID] {
			t.Fatalf("duplicate use case id %q", descriptor.ID)
		}
		seen[descriptor.ID] = true
		permission, ok := expected[descriptor.ID]
		if !ok {
			t.Fatalf("unexpected use case id %q", descriptor.ID)
		}
		if len(descriptor.Permissions) != 1 || descriptor.Permissions[0] != permission {
			t.Fatalf("%s permissions = %v, want %q", descriptor.ID, descriptor.Permissions, permission)
		}
		if err := registry.Register(descriptor); err != nil {
			t.Fatalf("Register(%s) error = %v", descriptor.ID, err)
		}
		if descriptor.Batch == nil && !descriptor.Supports(usecases.SurfaceAssistant) && !descriptor.Supports(usecases.SurfacePrivateUI) {
			t.Fatalf("%s exposes neither the assistant nor the private UI surface", descriptor.ID)
		}
		if descriptor.Scope != usecases.ScopeWorkspace {
			t.Fatalf("%s scope = %q, want workspace", descriptor.ID, descriptor.Scope)
		}
		if reads[descriptor.ID] {
			if descriptor.Risk != usecases.RiskRead {
				t.Fatalf("%s risk = %q, want read", descriptor.ID, descriptor.Risk)
			}
			if descriptor.Propose() != nil {
				t.Fatalf("%s read use case must not have a proposal handler", descriptor.ID)
			}
			if descriptor.Classification != usecases.OrdinaryAction() {
				t.Fatalf("%s read classification = %+v", descriptor.ID, descriptor.Classification)
			}
		} else {
			if descriptor.Risk != usecases.RiskWrite {
				t.Fatalf("%s risk = %q, want write", descriptor.ID, descriptor.Risk)
			}
			if descriptor.EffectiveClassification().Class == usecases.ActionClassUnclassified {
				t.Fatalf("%s write classification is unclassified", descriptor.ID)
			}
			if withProposal[descriptor.ID] && descriptor.Propose() == nil {
				t.Fatalf("%s has no proposal handler", descriptor.ID)
			}
			if destructive[descriptor.ID] {
				classification := descriptor.EffectiveClassification()
				if classification.Class != usecases.ActionClassHighRisk || classification.Category != usecases.ActionCategoryDestructive || !descriptor.ExceptionCandidate {
					t.Fatalf("%s classification = %+v exceptionCandidate=%v, want destructive high-risk exception candidate", descriptor.ID, classification, descriptor.ExceptionCandidate)
				}
			}
		}
	}
	for id := range expected {
		if !seen[id] {
			t.Fatalf("missing use case %q", id)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry Validate() error = %v", err)
	}
}

func TestClientListUseCaseValidatesListQuery(t *testing.T) {
	f := newFixture(t)
	kernel := clientUseCaseKernel(t, f)
	for _, name := range []string{"Alpha One", "Alpha Two", "Beta"} {
		if _, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: name}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	response, err := executeClientUseCase(t, kernel, "clients_list_v1", f.member, f.workspaceID,
		`{"query":"q=Alpha&limit=1&page=1&sort=displayName&order=desc"}`)
	if err != nil {
		t.Fatal(err)
	}
	page, ok := response.Data.(Page)
	if !ok || len(page.Clients) != 1 || page.Clients[0].DisplayName != "Alpha Two" || !strings.Contains(response.Summary, "Found 1 matching client(s) (2 total)") {
		t.Fatalf("query list response = %+v", response)
	}
	for _, input := range []string{`{"query":"filter=displayName:forged:Alpha"}`, `{"query":"unknown=1"}`} {
		if _, err := executeClientUseCase(t, kernel, "clients_list_v1", f.member, f.workspaceID, input); !errors.Is(err, usecases.ErrInvalidInput) {
			t.Fatalf("invalid list query %s error = %v, want invalid input", input, err)
		}
	}
}

func TestClientUseCasesExecuteReadsWritesAndScopeThroughKernel(t *testing.T) {
	f := newFixture(t)
	kernel := clientUseCaseKernel(t, f)
	ctx := f.ctx
	acme, err := f.service.Create(ctx, f.member, f.workspaceID, Input{DisplayName: "Acme"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	field, err := f.service.DefineField(ctx, f.owner, f.workspaceID, FieldInput{Label: "Source", Type: FieldTypeText}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	choice, err := f.service.DefineField(ctx, f.owner, f.workspaceID, FieldInput{Label: "Tier", Type: FieldTypeSingleChoice}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	option, err := f.service.AddOption(ctx, f.owner, f.workspaceID, choice.ID, "Gold", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	acme, err = f.service.SetValue(ctx, f.member, f.workspaceID, acme.ID, acme.Version, field.ID, "Referral", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}

	response, err := executeClientUseCase(t, kernel, "clients_list_v1", f.viewer, f.workspaceID, `{"search":"Acme","limit":5}`)
	if err != nil {
		t.Fatalf("clients_list_v1 error = %v", err)
	}
	page, ok := response.Data.(Page)
	if !ok || len(page.Clients) != 1 || page.Clients[0].DisplayName != "Acme" || !strings.Contains(response.Summary, "Found 1") {
		t.Fatalf("clients_list_v1 response = %+v", response)
	}

	response, err = executeClientUseCase(t, kernel, "clients_get_v1", f.viewer, f.workspaceID, `{"clientId":"`+acme.ID.String()+`"}`)
	if err != nil {
		t.Fatalf("clients_get_v1 error = %v", err)
	}
	client, ok := response.Data.(Client)
	if !ok || client.ID != acme.ID || response.Reference == nil || response.Reference.Type != "client" || response.Reference.ID != acme.ID.String() {
		t.Fatalf("clients_get_v1 response = %+v", response)
	}

	response, err = executeClientUseCase(t, kernel, "clients_values_list_v1", f.viewer, f.workspaceID, `{"clientId":"`+acme.ID.String()+`"}`)
	if err != nil {
		t.Fatalf("clients_values_list_v1 error = %v", err)
	}
	values, ok := response.Data.(clientValuesUseCaseResult)
	if !ok || len(values.Values) != 2 || values.Values[0].Value == nil || *values.Values[0].Value != "Referral" {
		t.Fatalf("clients_values_list_v1 response = %+v", response)
	}

	response, err = executeClientUseCase(t, kernel, "clients_timeline_list_v1", f.viewer, f.workspaceID, `{"clientId":"`+acme.ID.String()+`","limit":5}`)
	if err != nil {
		t.Fatalf("clients_timeline_list_v1 error = %v", err)
	}
	timeline, ok := response.Data.(clientTimelineListUseCaseResult)
	if !ok || timeline.Page != 1 || timeline.Limit != 5 || response.Reference == nil || response.Reference.ID != acme.ID.String() {
		t.Fatalf("clients_timeline_list_v1 response = %+v", response)
	}

	response, err = executeClientUseCase(t, kernel, "client_fields_list_v1", f.viewer, f.workspaceID, `{"includeArchived":true}`)
	if err != nil {
		t.Fatalf("client_fields_list_v1 error = %v", err)
	}
	fields, ok := response.Data.(clientFieldsUseCaseResult)
	if !ok || len(fields.Fields) != 2 {
		t.Fatalf("client_fields_list_v1 response = %+v", response)
	}

	response, err = executeClientUseCase(t, kernel, "client_field_options_list_v1", f.viewer, f.workspaceID, `{"fieldId":"`+choice.ID.String()+`"}`)
	if err != nil {
		t.Fatalf("client_field_options_list_v1 error = %v", err)
	}
	options, ok := response.Data.(clientOptionsUseCaseResult)
	if !ok || len(options.Options) != 1 || options.Options[0].ID != option.ID || response.Reference == nil || response.Reference.Type != "client_field" || response.Reference.ID != choice.ID.String() {
		t.Fatalf("client_field_options_list_v1 response = %+v", response)
	}

	if _, err := executeClientUseCase(t, kernel, "clients_update_v1", f.member, f.workspaceID, `{"clientId":"`+acme.ID.String()+`","expectedVersion":2,"displayName":"Acme Ltd"}`); err != nil {
		t.Fatalf("clients_update_v1 error = %v", err)
	}
	if _, err := executeClientUseCase(t, kernel, "clients_update_v1", f.member, f.workspaceID, `{"clientId":"`+acme.ID.String()+`","expectedVersion":2,"displayName":"Acme Stale"}`); !errors.Is(err, workspacetools.ErrPreconditionFailed) {
		t.Fatalf("stale clients_update_v1 error = %v, want precondition failed", err)
	}
	if _, err := executeClientUseCase(t, kernel, "clients_update_v1", f.viewer, f.workspaceID, `{"clientId":"`+acme.ID.String()+`","expectedVersion":3,"displayName":"Forbidden"}`); !errors.Is(err, usecases.ErrForbidden) && !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("viewer clients_update_v1 error = %v, want forbidden", err)
	}
	if _, err := executeClientUseCase(t, kernel, "clients_delete_v1", f.member, f.workspaceID, `{"clientId":"`+acme.ID.String()+`","expectedVersion":3}`); !errors.Is(err, usecases.ErrForbidden) && !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("member clients_delete_v1 error = %v, want forbidden", err)
	}
	if _, err := executeClientUseCase(t, kernel, "clients_delete_v1", f.owner, f.workspaceID, `{"clientId":"`+acme.ID.String()+`","expectedVersion":3}`); err != nil {
		t.Fatalf("owner clients_delete_v1 error = %v", err)
	}
	if _, err := f.service.Get(ctx, f.viewer, f.workspaceID, acme.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get() after clients_delete_v1 error = %v, want not found", err)
	}

	if _, err := executeClientUseCase(t, kernel, "client_fields_delete_v1", f.owner, f.workspaceID, `{"fieldId":"`+field.ID.String()+`"}`); !errors.Is(err, workspacetools.ErrPreconditionFailed) {
		t.Fatalf("active client_fields_delete_v1 error = %v, want precondition failed", err)
	}
	if _, err := f.service.ArchiveField(ctx, f.owner, f.workspaceID, field.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := executeClientUseCase(t, kernel, "client_fields_delete_v1", f.owner, f.workspaceID, `{"fieldId":"`+field.ID.String()+`"}`); err != nil {
		t.Fatalf("client_fields_delete_v1 error = %v", err)
	}
	if _, err := executeClientUseCase(t, kernel, "client_field_options_delete_v1", f.owner, f.workspaceID, `{"fieldId":"`+choice.ID.String()+`","optionId":"`+option.ID.String()+`"}`); err != nil {
		t.Fatalf("client_field_options_delete_v1 error = %v", err)
	}
	remaining, err := f.service.ListOptions(ctx, f.viewer, f.workspaceID, choice.ID)
	if err != nil || len(remaining) != 0 {
		t.Fatalf("options after delete = %+v, %v; want none", remaining, err)
	}

	if _, err := executeClientUseCase(t, kernel, "clients_get_v1", f.viewer, f.workspaceID+1, `{"clientId":"`+acme.ID.String()+`"}`); !errors.Is(err, usecases.ErrForbidden) && !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("mismatched workspace clients_get_v1 error = %v, want forbidden", err)
	}
}

func TestClientUseCasesProposalsBindPreconditionsAndVersions(t *testing.T) {
	f := newFixture(t)
	kernel := clientUseCaseKernel(t, f)
	ctx := f.ctx
	client, err := f.service.Create(ctx, f.member, f.workspaceID, Input{DisplayName: "Acme"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	propose := func(useCase string, actor identity.Principal, input string) (workspacetools.Proposal, error) {
		t.Helper()
		value, err := kernel.Propose(ctx, usecases.Request{
			UseCase: useCase, Surface: usecases.SurfaceAssistant,
			PrincipalKind: usecases.PrincipalAssistantDelegation,
			Actor:         actor, WorkspaceID: f.workspaceID, Input: json.RawMessage(input),
		})
		if err != nil {
			return workspacetools.Proposal{}, err
		}
		proposal, ok := value.(workspacetools.Proposal)
		if !ok {
			t.Fatalf("%s proposal type = %T", useCase, value)
		}
		return proposal, nil
	}
	updateProposal, err := propose("clients_update_v1", f.member, `{"clientId":"`+client.ID.String()+`","expectedVersion":1,"displayName":"Acme Ltd"}`)
	if err != nil {
		t.Fatalf("clients_update_v1 proposal error = %v", err)
	}
	if updateProposal.TargetType != "client" || updateProposal.TargetKey != int64(client.ID) || updateProposal.PreconditionHash == "" || !strings.Contains(updateProposal.TargetSummary, "Acme") {
		t.Fatalf("clients_update_v1 proposal = %+v", updateProposal)
	}
	deleteProposal, err := propose("clients_delete_v1", f.owner, `{"clientId":"`+client.ID.String()+`","expectedVersion":1}`)
	if err != nil {
		t.Fatalf("clients_delete_v1 proposal error = %v", err)
	}
	if deleteProposal.TargetType != "client" || deleteProposal.PreconditionHash != updateProposal.PreconditionHash {
		t.Fatalf("clients_delete_v1 proposal = %+v, update hash = %q", deleteProposal, updateProposal.PreconditionHash)
	}
	if _, err := propose("clients_delete_v1", f.owner, `{"clientId":"`+client.ID.String()+`","expectedVersion":2}`); !errors.Is(err, workspacetools.ErrPreconditionFailed) {
		t.Fatalf("stale clients_delete_v1 proposal error = %v, want precondition failed", err)
	}
	archiveProposal, err := propose("clients_archive_v1", f.member, `{"clientId":"`+client.ID.String()+`"}`)
	if err != nil {
		t.Fatalf("clients_archive_v1 proposal error = %v", err)
	}
	if archiveProposal.TargetType != "client" || archiveProposal.PreconditionHash != updateProposal.PreconditionHash || !strings.Contains(string(archiveProposal.Arguments), `"expectedVersion":1`) {
		t.Fatalf("clients_archive_v1 proposal = %+v, update hash = %q", archiveProposal, updateProposal.PreconditionHash)
	}

	field, err := f.service.DefineField(ctx, f.owner, f.workspaceID, FieldInput{Label: "Source", Type: FieldTypeText}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := propose("client_fields_delete_v1", f.owner, `{"fieldId":"`+field.ID.String()+`"}`); !errors.Is(err, workspacetools.ErrPreconditionFailed) {
		t.Fatalf("active client_fields_delete_v1 proposal error = %v, want precondition failed", err)
	}
	if _, err := f.service.ArchiveField(ctx, f.owner, f.workspaceID, field.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	fieldProposal, err := propose("client_fields_delete_v1", f.owner, `{"fieldId":"`+field.ID.String()+`"}`)
	if err != nil {
		t.Fatalf("client_fields_delete_v1 proposal error = %v", err)
	}
	if fieldProposal.TargetType != "client_field" || fieldProposal.PreconditionHash == "" {
		t.Fatalf("client_fields_delete_v1 proposal = %+v", fieldProposal)
	}

	choice, err := f.service.DefineField(ctx, f.owner, f.workspaceID, FieldInput{Label: "Tier", Type: FieldTypeSingleChoice}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	option, err := f.service.AddOption(ctx, f.owner, f.workspaceID, choice.ID, "Gold", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	optionProposal, err := propose("client_field_options_delete_v1", f.owner, `{"fieldId":"`+choice.ID.String()+`","optionId":"`+option.ID.String()+`"}`)
	if err != nil {
		t.Fatalf("client_field_options_delete_v1 proposal error = %v", err)
	}
	if optionProposal.TargetType != "client_field_option" || optionProposal.PreconditionHash == "" {
		t.Fatalf("client_field_options_delete_v1 proposal = %+v", optionProposal)
	}
}
