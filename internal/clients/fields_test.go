package clients

import (
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestOwnerAndAdminDefineTextFieldsMembersAndViewersAreRefused(t *testing.T) {
	f := newFixture(t)
	admin := addMember(t, f.ctx, f.db, f.auth, f.owner, f.workspaceID, "admin@example.com", identity.Admin)

	field, err := f.service.DefineField(f.ctx, f.owner, f.workspaceID, FieldInput{Label: "  Referral source  ", Type: FieldTypeText}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("owner DefineField() error = %v", err)
	}
	if field.Label != "Referral source" || field.Type != FieldTypeText || field.ArchivedAt != nil || field.ID == 0 {
		t.Fatalf("DefineField() = %+v", field)
	}
	if _, err := f.service.DefineField(f.ctx, admin, f.workspaceID, FieldInput{Label: "Admin field", Type: FieldTypeText}, identity.AuditContext{}); err != nil {
		t.Fatalf("admin DefineField() error = %v", err)
	}
	for name, actor := range map[string]identity.Principal{"member": f.member, "viewer": f.viewer} {
		if _, err := f.service.DefineField(f.ctx, actor, f.workspaceID, FieldInput{Label: "Blocked", Type: FieldTypeText}, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("%s DefineField() error = %v, want ErrForbidden", name, err)
		}
	}
}

func TestDefinedFieldsKeepValuesIndependent(t *testing.T) {
	f := newFixture(t)
	var ids []FieldID
	for _, label := range []string{"First", "Second", "Third"} {
		field, err := f.service.DefineField(f.ctx, f.owner, f.workspaceID, FieldInput{Label: label, Type: FieldTypeText}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, field.ID)
	}
	client := createClientForValues(t, f, "Ada")
	values := []string{"one", "two", "three"}
	for i, id := range ids {
		updated, err := f.service.SetValue(f.ctx, f.member, f.workspaceID, client.ID, client.Version, id, values[i], identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		client = updated
	}
	for i, id := range ids {
		if got, ok := valueOf(t, f, f.viewer, client.ID, id); !ok || got != values[i] {
			t.Fatalf("field %d value = %q (set=%v), want %q", i, got, ok, values[i])
		}
	}
}

func TestDefineFieldRefusesBlankLongAndUnsupportedTypes(t *testing.T) {
	f := newFixture(t)
	cases := map[string]FieldInput{
		"blank label":      {Label: "   ", Type: FieldTypeText},
		"long label":       {Label: strings.Repeat("x", 101), Type: FieldTypeText},
		"unsupported type": {Label: "Age", Type: "multi_choice"},
	}
	for name, input := range cases {
		if _, err := f.service.DefineField(f.ctx, f.owner, f.workspaceID, input, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("%s: DefineField() error = %v, want ErrInvalidInput", name, err)
		}
	}
	if _, err := f.service.DefineField(f.ctx, f.owner, f.workspaceID, FieldInput{Label: "  ", Type: FieldTypeText}, identity.AuditContext{}); !errors.Is(err, ErrFieldLabelRequired) {
		t.Fatalf("blank label error = %v, want ErrFieldLabelRequired", err)
	}
}

func TestDefineFieldStopsAtConfiguredLimitCountingArchivedFields(t *testing.T) {
	f := newFixture(t)
	limited := NewService(f.db, config.SQLite, f.auth, 2)
	first, err := limited.DefineField(f.ctx, f.owner, f.workspaceID, FieldInput{Label: "One", Type: FieldTypeText}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := limited.DefineField(f.ctx, f.owner, f.workspaceID, FieldInput{Label: "Two", Type: FieldTypeText}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := limited.DefineField(f.ctx, f.owner, f.workspaceID, FieldInput{Label: "Three", Type: FieldTypeText}, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("third DefineField() error = %v, want ErrLimit", err)
	}
	if _, err := limited.ArchiveField(f.ctx, f.owner, f.workspaceID, first.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := limited.DefineField(f.ctx, f.owner, f.workspaceID, FieldInput{Label: "Three", Type: FieldTypeText}, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("archived fields must count: DefineField() error = %v, want ErrLimit", err)
	}
}

func TestArchiveHidesFieldFromFormsKeepsValuesAndRestoreBringsItBack(t *testing.T) {
	f := newFixture(t)
	field, err := f.service.DefineField(f.ctx, f.owner, f.workspaceID, FieldInput{Label: "Source", Type: FieldTypeText}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	client, err := f.service.Create(f.ctx, f.member, f.workspaceID, Input{DisplayName: "Ada"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SetValue(f.ctx, f.member, f.workspaceID, client.ID, client.Version, field.ID, "Friend", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}

	if _, err := f.service.ArchiveField(f.ctx, f.member, f.workspaceID, field.ID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("member ArchiveField() error = %v, want ErrForbidden", err)
	}
	archived, err := f.service.ArchiveField(f.ctx, f.owner, f.workspaceID, field.ID, identity.AuditContext{})
	if err != nil {
		t.Fatalf("ArchiveField() error = %v", err)
	}
	if archived.ArchivedAt == nil {
		t.Fatalf("ArchiveField() left ArchivedAt nil: %+v", archived)
	}
	forms, err := f.service.ListFields(f.ctx, f.member, f.workspaceID, ListFieldsInput{})
	if err != nil || len(forms) != 0 {
		t.Fatalf("form fields after archive = %+v, %v; want none", forms, err)
	}
	all, err := f.service.ListFields(f.ctx, f.owner, f.workspaceID, ListFieldsInput{IncludeArchived: true})
	if err != nil || len(all) != 1 || all[0].ArchivedAt == nil {
		t.Fatalf("management fields after archive = %+v, %v", all, err)
	}

	restored, err := f.service.RestoreField(f.ctx, f.owner, f.workspaceID, field.ID, identity.AuditContext{})
	if err != nil || restored.ArchivedAt != nil {
		t.Fatalf("RestoreField() = %+v, %v", restored, err)
	}
	forms, err = f.service.ListFields(f.ctx, f.member, f.workspaceID, ListFieldsInput{})
	if err != nil || len(forms) != 1 || forms[0].ID != field.ID {
		t.Fatalf("form fields after restore = %+v, %v", forms, err)
	}
	if got, ok := valueOf(t, f, f.viewer, client.ID, field.ID); !ok || got != "Friend" {
		t.Fatalf("restored field value = %q (set=%v), want Friend", got, ok)
	}
}

func TestFieldWritesAreAudited(t *testing.T) {
	f := newFixture(t)
	field, err := f.service.DefineField(f.ctx, f.owner, f.workspaceID, FieldInput{Label: "Audited", Type: FieldTypeText}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.ArchiveField(f.ctx, f.owner, f.workspaceID, field.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.RestoreField(f.ctx, f.owner, f.workspaceID, field.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	for _, eventType := range []string{"client_field.created", "client_field.archived", "client_field.restored"} {
		var events int
		if err := f.db.QueryRowContext(f.ctx,
			`SELECT COUNT(*) FROM audit_events WHERE event_type = ? AND workspace_id = ? AND target_type = ? AND target_key = ?`,
			eventType, f.workspaceID, "client_field", int64(field.ID),
		).Scan(&events); err != nil || events != 1 {
			t.Fatalf("%s audit events = %d, %v; want 1", eventType, events, err)
		}
	}
}

func TestDefineFieldWithOptionsIsAtomic(t *testing.T) {
	f := newFixture(t)
	counts := func() (int, int) {
		var fields, options int
		if err := f.db.QueryRowContext(f.ctx,
			`SELECT COUNT(*) FROM client_fields WHERE workspace_id = ?`, f.workspaceID,
		).Scan(&fields); err != nil {
			t.Fatal(err)
		}
		if err := f.db.QueryRowContext(f.ctx,
			`SELECT COUNT(*) FROM client_field_options WHERE workspace_id = ?`, f.workspaceID,
		).Scan(&options); err != nil {
			t.Fatal(err)
		}
		return fields, options
	}

	field, options, err := f.service.DefineFieldWithOptions(f.ctx, f.owner, f.workspaceID,
		FieldInput{Label: " Tier ", Type: FieldTypeSingleChoice}, []string{" Gold ", "Silver"}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("DefineFieldWithOptions() error = %v", err)
	}
	if field.Label != "Tier" || field.Type != FieldTypeSingleChoice || field.ID == 0 {
		t.Fatalf("DefineFieldWithOptions() field = %+v", field)
	}
	if len(options) != 2 || options[0].Label != "Gold" || options[1].Label != "Silver" || options[0].ID == 0 || options[1].ID == 0 {
		t.Fatalf("DefineFieldWithOptions() options = %+v", options)
	}
	listed, err := f.service.ListOptions(f.ctx, f.owner, f.workspaceID, field.ID)
	if err != nil || len(listed) != 2 || listed[0].ID != options[0].ID || listed[1].ID != options[1].ID {
		t.Fatalf("ListOptions() = %+v, %v", listed, err)
	}
	textField, textOptions, err := f.service.DefineFieldWithOptions(f.ctx, f.owner, f.workspaceID,
		FieldInput{Label: "Note", Type: FieldTypeText}, nil, identity.AuditContext{})
	if err != nil || textField.ID == 0 || len(textOptions) != 0 {
		t.Fatalf("text batch = %+v, %+v, %v", textField, textOptions, err)
	}

	overCap := make([]string, maxFieldOptions+1)
	for i := range overCap {
		overCap[i] = "Option"
	}
	failures := []struct {
		name    string
		actor   identity.Principal
		service *Service
		input   FieldInput
		options []string
		want    error
	}{
		{"blank option", f.owner, f.service, FieldInput{Label: "Blank", Type: FieldTypeSingleChoice}, []string{"Gold", "  "}, ErrOptionLabelRequired},
		{"over-cap options", f.owner, f.service, FieldInput{Label: "Many", Type: FieldTypeSingleChoice}, overCap, ErrOptionLimit},
		{"options on text field", f.owner, f.service, FieldInput{Label: "Choice", Type: FieldTypeText}, []string{"Gold"}, ErrNotChoiceField},
		{"long option", f.owner, f.service, FieldInput{Label: "Long", Type: FieldTypeSingleChoice}, []string{strings.Repeat("x", maxOptionLabelRunes+1)}, ErrInvalidInput},
		{"member refused", f.member, f.service, FieldInput{Label: "Blocked", Type: FieldTypeSingleChoice}, []string{"Gold"}, identity.ErrForbidden},
		{"field limit", f.owner, NewService(f.db, config.SQLite, f.auth, 1), FieldInput{Label: "Extra", Type: FieldTypeSingleChoice}, []string{"Gold"}, ErrLimit},
	}
	for _, tc := range failures {
		beforeFields, beforeOptions := counts()
		if _, _, err := tc.service.DefineFieldWithOptions(f.ctx, tc.actor, f.workspaceID, tc.input, tc.options, identity.AuditContext{}); !errors.Is(err, tc.want) {
			t.Fatalf("%s: DefineFieldWithOptions() error = %v, want %v", tc.name, err, tc.want)
		}
		if fields, options := counts(); fields != beforeFields || options != beforeOptions {
			t.Fatalf("%s: rollback left %d fields/%d options, want %d/%d", tc.name, fields, options, beforeFields, beforeOptions)
		}
	}
}
