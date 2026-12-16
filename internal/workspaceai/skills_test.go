package workspaceai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestPlatformSkillsDefaultEnabledOwnerSaveRevisionAndGuidance(t *testing.T) {
	ctx := context.Background()
	f := newSQLiteFixture(t, true)

	initial, err := f.service.Skills(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if initial.Revision != 1 || len(initial.Skills) != len(PlatformSkills) {
		t.Fatalf("initial skills = %+v", initial)
	}
	for _, skill := range initial.Skills {
		if !skill.Enabled || skill.Name == "" || skill.Purpose == "" {
			t.Fatalf("skill = %+v", skill)
		}
	}

	updated, err := f.service.UpdateSkills(ctx, f.owner, f.boot.WorkspaceID, initial.Revision, []SkillSelection{
		{ID: "clients_overview", Enabled: false},
		{ID: "data_safety", Enabled: true},
	}, identity.AuditContext{RequestID: "skills-save-1"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Revision != 2 {
		t.Fatalf("revision = %d", updated.Revision)
	}
	enabled := map[string]bool{}
	for _, skill := range updated.Skills {
		enabled[skill.ID] = skill.Enabled
	}
	if enabled["clients_overview"] || !enabled["client_timeline"] || !enabled["data_safety"] {
		t.Fatalf("enabled = %+v", enabled)
	}

	if _, err := f.service.UpdateSkills(ctx, f.owner, f.boot.WorkspaceID, initial.Revision, []SkillSelection{{ID: "client_timeline", Enabled: false}}, identity.AuditContext{}); !errors.Is(err, ErrSkillsStale) {
		t.Fatalf("stale save err = %v", err)
	}
	if _, err := f.service.UpdateSkills(ctx, f.owner, f.boot.WorkspaceID, updated.Revision, []SkillSelection{{ID: "custom_skill", Enabled: true}}, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("custom skill err = %v", err)
	}

	guidance, err := f.service.EnabledSkills(ctx, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(guidance))
	for _, skill := range guidance {
		ids = append(ids, skill.ID)
	}
	if strings.Contains(strings.Join(ids, ","), "clients_overview") || !strings.Contains(strings.Join(ids, ","), "data_safety") {
		t.Fatalf("enabled skill ids = %v", ids)
	}

	var auditCount int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE workspace_id = ? AND event_type = 'workspace_ai.skills_updated'`, f.boot.WorkspaceID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("skills audit count = %d", auditCount)
	}

	// Non-owners cannot manage skills.
	member := insertMemberPrincipal(t, f, "member-skills@example.com", identity.Member)
	if _, err := f.service.Skills(ctx, member, f.boot.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("member skills read err = %v", err)
	}
	if _, err := f.service.UpdateSkills(ctx, member, f.boot.WorkspaceID, updated.Revision, nil, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("member skills update err = %v", err)
	}
}
