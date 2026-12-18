package clients

import (
	"database/sql"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/portability"
)

func TestClientExportFiltersBeforeLimitAndHidesFields(t *testing.T) {
	f, actor, _ := conditionalFixture(t, []identity.RoleGrant{
		{Permission: clientCreate},
		{Permission: clientRead, Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
	})
	audit := identity.AuditContext{}
	hidden, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "hidden"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	visible, err := f.service.Create(f.ctx, actor, f.workspaceID, Input{DisplayName: "visible"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	hiddenEntry, err := f.service.AddTimelineEntry(f.ctx, f.owner, f.workspaceID, hidden.ID, TimelineInput{Type: "message", Direction: "incoming", Channel: "email", Text: "hidden message", RequestKey: "hidden"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	visibleEntry, err := f.service.AddTimelineEntry(f.ctx, f.owner, f.workspaceID, visible.ID, TimelineInput{Type: "message", Direction: "outgoing", Channel: "phone", Text: "visible message", RequestKey: "visible"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(f.ctx, `UPDATE client_timeline_entries SET corrects_id = ? WHERE id = ?`, hiddenEntry.ID, visibleEntry.ID); err != nil {
		t.Fatal(err)
	}
	field, err := f.service.DefineField(f.ctx, f.owner, f.workspaceID, FieldInput{Label: "Secret", Type: FieldTypeText}, audit)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.SetValue(f.ctx, f.owner, f.workspaceID, visible.ID, visible.Version, field.ID, "secret value", audit); err != nil {
		t.Fatal(err)
	}
	export := func(principal identity.Principal) portability.ClientExport {
		t.Helper()
		tx, err := f.db.BeginTx(f.ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		result, err := f.service.ExportClients(f.ctx, tx, principal, f.workspaceID, 1)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	result := export(actor)
	if len(result.Clients) != 1 || result.Clients[0].DisplayName != "visible" {
		t.Fatalf("visible export = %+v", result.Clients)
	}
	if len(result.ClientTimeline) != 1 || result.ClientTimeline[0].Text != "visible message" || result.ClientTimeline[0].Direction != "outgoing" || result.ClientTimeline[0].AuthorID != nil || result.ClientTimeline[0].CorrectsID != nil {
		t.Fatalf("timeline export leaked or omitted data: %+v", result.ClientTimeline)
	}
	if len(result.ClientFields) != 0 || len(result.ClientFieldOptions) != 0 || len(result.Clients[0].CustomValues) != 0 {
		t.Fatalf("field data leaked: %+v", result)
	}
	roleless := identity.Principal{UserID: actor.UserID, WorkspaceID: f.workspaceID, AuthMethod: "test"}
	if _, err := f.db.ExecContext(f.ctx, `DELETE FROM workspace_role_assignments WHERE member_id = (SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?)`, f.workspaceID, actor.UserID); err != nil {
		t.Fatal(err)
	}
	if got := export(roleless); len(got.Clients) != 0 || len(got.ClientFields) != 0 || len(got.ClientFieldOptions) != 0 {
		t.Fatalf("revoked export = %+v", got)
	}
}

func TestClientExportPropagatesTransactionErrors(t *testing.T) {
	f, _, _ := conditionalFixture(t, []identity.RoleGrant{{Permission: clientRead}})
	tx, err := f.db.BeginTx(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.ExportClients(f.ctx, tx, f.owner, f.workspaceID, 10); !errors.Is(err, sql.ErrTxDone) {
		t.Fatalf("export on closed transaction = %v, want %v", err, sql.ErrTxDone)
	}
}
