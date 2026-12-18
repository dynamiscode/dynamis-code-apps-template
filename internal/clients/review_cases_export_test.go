package clients

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestReviewCaseExportHonorsCurrentRecordAccess(t *testing.T) {
	ownClient := []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}
	ownCase := []identity.RoleCondition{identity.RoleConditionAssignedToCurrentMember}
	f, actor, _ := conditionalFixture(t, []identity.RoleGrant{
		{Permission: clientRead, Conditions: ownClient}, {Permission: clientCreate}, {Permission: clientUpdate, Conditions: ownClient},
		{Permission: "review_cases:read", Conditions: ownCase}, {Permission: "review_cases:create", Conditions: ownCase},
	})
	audit := identity.AuditContext{}
	visibleClient, err := f.service.Create(f.ctx, actor, f.workspaceID, Input{DisplayName: "Visible"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	visibleSource, err := f.service.AddTimelineEntry(f.ctx, actor, f.workspaceID, visibleClient.ID, TimelineInput{Type: "note", Text: "Visible source"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	visible, err := f.service.CreateReviewCase(f.ctx, actor, f.workspaceID, ReviewCaseInput{ClientID: visibleClient.ID, AssigneeID: actor.UserID, SourceID: &visibleSource.ID, Reason: "Visible case", NextAction: "Call", RequestKey: "visible"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	hiddenClient, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Hidden"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	hiddenSource, err := f.service.AddTimelineEntry(f.ctx, f.owner, f.workspaceID, hiddenClient.ID, TimelineInput{Type: "note", Text: "Secret source"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.CreateReviewCase(f.ctx, f.owner, f.workspaceID, ReviewCaseInput{ClientID: hiddenClient.ID, AssigneeID: f.owner.UserID, SourceID: &hiddenSource.ID, Reason: "Secret case", NextAction: "Review", RequestKey: "hidden"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := f.db.BeginTx(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, count, err := (ReviewCasesExportSource{f.service}).ExportSection(f.ctx, tx, actor, f.workspaceID, 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(sections)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 || !strings.Contains(string(data), visible.ID.String()) || !strings.Contains(string(data), "Visible source") || strings.Contains(string(data), "Secret") || strings.Contains(string(data), "requestKey") {
		t.Fatalf("scoped export: %s, count %d", data, count)
	}
	if _, err := f.db.ExecContext(f.ctx, `DELETE FROM workspace_role_assignments WHERE workspace_id = ? AND member_id IN (SELECT id FROM workspace_members WHERE user_id = ?)`, f.workspaceID, actor.UserID); err != nil {
		t.Fatal(err)
	}
	tx, err = f.db.BeginTx(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if values, _, err := (ReviewCasesExportSource{f.service}).ExportSection(f.ctx, tx, actor, f.workspaceID, 100); !errors.Is(err, identity.ErrForbidden) || values != nil {
		t.Fatalf("revoked export = %v, %v", values, err)
	}
}
