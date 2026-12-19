package engagement

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestActionQueue(t *testing.T) {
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
	boot, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, boot.UserID, boot.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db, config.SQLite, auth)
	open, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	won, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Won", Kind: "won"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	client, err := clients.NewService(db, config.SQLite, auth, 50).Create(ctx, owner, boot.WorkspaceID, clients.Input{DisplayName: "Client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	dates := []string{today.AddDate(0, 0, -1).Format("2006-01-02"), today.Format("2006-01-02"), today.AddDate(0, 0, 1).Format("2006-01-02"), "", today.Format("2006-01-02")}
	var ids []ID
	for i, date := range dates {
		e, err := svc.Create(ctx, owner, boot.WorkspaceID, Input{Name: "Engagement", ClientID: client.ID, StageID: open.ID}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, e.ID)
		if err := svc.SetNextAction(ctx, owner, boot.WorkspaceID, e.ID, NextAction{Text: "Action", DueDate: date, OwnerID: boot.UserID}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		if i == 2 || i == 3 || i == 4 {
			if err := svc.Move(ctx, owner, boot.WorkspaceID, e.ID, won.ID, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
		}
	}
	home, err := svc.ClientDetailHome(ctx, owner, boot.WorkspaceID, client.ID)
	if err != nil || len(home.Engagements) != 5 {
		t.Fatalf("client engagement context = %+v, %v", home, err)
	}
	if home.Engagements[0].ID != ids[1].String() || home.Engagements[1].ID != ids[0].String() || !home.Engagements[0].Open || home.Engagements[2].Open {
		t.Fatalf("client engagement order = %+v", home.Engagements)
	}
	if got := home.Engagements[0]; got.NextActionText != "Action" || got.NextActionDueDate != dates[1] || got.NextActionOwner != "owner@example.com" {
		t.Fatalf("client action context = %+v", got)
	}
	if err := svc.ArchiveStage(ctx, owner, boot.WorkspaceID, open.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	dashboard, err := svc.Dashboard(ctx, owner, boot.WorkspaceID, 1, 10)
	if err != nil || dashboard.Overdue != 1 || dashboard.Today != 1 || len(dashboard.Stages) != 1 || dashboard.Stages[0].Stage.ID != open.ID || !dashboard.Stages[0].Stage.Archived || dashboard.Stages[0].Count != 2 {
		t.Fatalf("dashboard: %+v %v", dashboard, err)
	}
	if len(dashboard.OverdueActions) != 1 || dashboard.OverdueActions[0].EngagementID != ids[0] || len(dashboard.TodayActions) != 1 || dashboard.TodayActions[0].EngagementID != ids[1] || dashboard.TodayActions[0].ClientName != "Client" {
		t.Fatalf("dashboard previews: %+v", dashboard)
	}
	secondOpen, err := svc.CreateStage(ctx, owner, boot.WorkspaceID, StageInput{Name: "Empty", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	firstDashboard, err := svc.Dashboard(ctx, owner, boot.WorkspaceID, 1, 1)
	if err != nil || !firstDashboard.HasMore || len(firstDashboard.Stages) != 1 || firstDashboard.Stages[0].Stage.ID != open.ID {
		t.Fatalf("first dashboard page: %+v %v", firstDashboard, err)
	}
	secondDashboard, err := svc.Dashboard(ctx, owner, boot.WorkspaceID, 2, 1)
	if err != nil || secondDashboard.HasMore || len(secondDashboard.Stages) != 1 || secondDashboard.Stages[0].Stage.ID != secondOpen.ID || secondDashboard.Stages[0].Count != 0 {
		t.Fatalf("second dashboard page: %+v %v", secondDashboard, err)
	}
	if _, err := svc.Dashboard(ctx, owner, boot.WorkspaceID, 0, 1); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid dashboard page: %v", err)
	}
	if _, err := svc.Dashboard(ctx, identity.Principal{}, boot.WorkspaceID, 1, 10); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("dashboard unauthorized: %v", err)
	}
	for _, tc := range []struct {
		filter ActionQueueFilter
		want   []ID
	}{{ActionQueueUrgent, ids[:2]}, {ActionQueueOverdue, ids[:1]}, {ActionQueueToday, ids[1:2]}, {ActionQueueUpcoming, ids[2:3]}, {ActionQueueUndated, ids[3:4]}} {
		p, err := svc.ListActionQueue(ctx, owner, boot.WorkspaceID, ActionQueueOptions{Filter: tc.filter, Page: 1, Limit: 10})
		if err != nil || len(p.Entries) != len(tc.want) {
			t.Fatalf("filter %q: %+v %v", tc.filter, p, err)
		}
		for i, id := range tc.want {
			if p.Entries[i].EngagementID != id || p.Entries[i].ClientName != "Client" || p.Entries[i].OwnerEmail != "owner@example.com" {
				t.Fatalf("entry: %+v", p.Entries[i])
			}
		}
	}
	for _, zone := range []string{"Pacific/Kiritimati", "Pacific/Honolulu"} {
		location, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `UPDATE workspaces SET time_zone = ? WHERE id = ?`, zone, boot.WorkspaceID); err != nil {
			t.Fatal(err)
		}
		localToday := time.Now().In(location).Format("2006-01-02")
		p, err := svc.ListActionQueue(ctx, owner, boot.WorkspaceID, ActionQueueOptions{Filter: ActionQueueToday, Page: 1, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		var want []ID
		for i, date := range dates[:2] {
			if date == localToday {
				want = append(want, ids[i])
			}
		}
		if len(p.Entries) != len(want) || len(want) > 0 && p.Entries[0].EngagementID != want[0] {
			t.Fatalf("today in %s: %+v, want %v", zone, p.Entries, want)
		}
	}
	if _, err := db.ExecContext(ctx, `UPDATE workspaces SET time_zone = 'UTC' WHERE id = ?`, boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	first, err := svc.ListActionQueue(ctx, owner, boot.WorkspaceID, ActionQueueOptions{Page: 1, Limit: 1})
	if err != nil || !first.HasMore || len(first.Entries) != 1 || first.Entries[0].EngagementID != ids[0] {
		t.Fatalf("first: %+v %v", first, err)
	}
	second, err := svc.ListActionQueue(ctx, owner, boot.WorkspaceID, ActionQueueOptions{Page: 2, Limit: 1})
	if err != nil || second.HasMore || len(second.Entries) != 1 || second.Entries[0].EngagementID != ids[1] {
		t.Fatalf("second: %+v %v", second, err)
	}
	if err := svc.RescheduleNextAction(ctx, owner, boot.WorkspaceID, ids[0], 1, "2030-02-30", identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid date: %v", err)
	}
	if err := svc.RescheduleNextAction(ctx, owner, boot.WorkspaceID, ids[0], 1, "2030-02-28", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := svc.RescheduleNextAction(ctx, owner, boot.WorkspaceID, ids[0], 1, "", identity.AuditContext{}); !errors.Is(err, ErrStaleNextAction) {
		t.Fatalf("stale reschedule: %v", err)
	}
	updated, err := svc.Get(ctx, owner, boot.WorkspaceID, ids[0])
	if err != nil || updated.NextAction.DueDate != "2030-02-28" || updated.NextAction.Text != "Action" || updated.NextAction.OwnerID != boot.UserID || updated.NextAction.Version != 2 {
		t.Fatalf("rescheduled action: %+v %v", updated.NextAction, err)
	}
	if err := svc.CompleteNextAction(ctx, owner, boot.WorkspaceID, ids[4], 1, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	p, err := svc.ListActionQueue(ctx, owner, boot.WorkspaceID, ActionQueueOptions{Filter: ActionQueueCompleted, OwnerID: &boot.UserID, Page: 1, Limit: 10})
	if err != nil || len(p.Entries) != 1 || p.Entries[0].EngagementID != ids[4] || p.Entries[0].HistoryID == 0 || p.Entries[0].CompletedAt == "" {
		t.Fatalf("completed: %+v %v", p, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE engagement_action_history SET owner_id = NULL WHERE id = ?`, p.Entries[0].HistoryID); err != nil {
		t.Fatal(err)
	}
	unassigned := identity.UserID(0)
	p, err = svc.ListActionQueue(ctx, owner, boot.WorkspaceID, ActionQueueOptions{Filter: ActionQueueCompleted, OwnerID: &unassigned, Page: 1, Limit: 10})
	if err != nil || len(p.Entries) != 1 || p.Entries[0].OwnerEmail != "" {
		t.Fatalf("unassigned: %+v %v", p, err)
	}
	other, err := auth.CreateWorkspace(ctx, owner, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherOwner, err := auth.Authorize(ctx, boot.UserID, other, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	emptyDashboard, err := svc.Dashboard(ctx, otherOwner, other, 1, 10)
	if err != nil || emptyDashboard.Overdue != 0 || emptyDashboard.Today != 0 || len(emptyDashboard.Stages) != 0 {
		t.Fatalf("dashboard isolation: %+v %v", emptyDashboard, err)
	}
	p, err = svc.ListActionQueue(ctx, otherOwner, other, ActionQueueOptions{Page: 1, Limit: 10})
	if err != nil || len(p.Entries) != 0 {
		t.Fatalf("isolation: %+v %v", p, err)
	}
	if _, err := svc.ListActionQueue(ctx, identity.Principal{}, boot.WorkspaceID, ActionQueueOptions{Page: 1, Limit: 10}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized: %v", err)
	}
	for _, opt := range []ActionQueueOptions{{Page: 0, Limit: 1}, {Page: 1, Limit: 101}, {Page: 1, Limit: 1, Filter: "bad"}} {
		if _, err := svc.ListActionQueue(ctx, owner, boot.WorkspaceID, opt); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid %+v: %v", opt, err)
		}
	}
	for i := 0; i < 7; i++ {
		e, err := svc.Create(ctx, owner, boot.WorkspaceID, Input{Name: "Extra", ClientID: client.ID, StageID: secondOpen.ID}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.SetNextAction(ctx, owner, boot.WorkspaceID, e.ID, NextAction{Text: "Extra", DueDate: dates[0]}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, date := range []string{dates[2], ""} {
		e, err := svc.Create(ctx, owner, boot.WorkspaceID, Input{Name: "Not urgent", ClientID: client.ID, StageID: secondOpen.ID}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.SetNextAction(ctx, owner, boot.WorkspaceID, e.ID, NextAction{Text: "Not urgent", DueDate: date}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	dashboard, err = svc.Dashboard(ctx, owner, boot.WorkspaceID, 1, 10)
	if err != nil || dashboard.Overdue != 7 || len(dashboard.OverdueActions) != 5 || len(dashboard.TodayActions) != 1 {
		t.Fatalf("bounded previews: %+v %v", dashboard, err)
	}
	var user identity.UserID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "queue-member@example.com", now).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?) RETURNING id`, boot.WorkspaceID, user, identity.Member, now).Scan(&member); err != nil {
		t.Fatal(err)
	}
	assigned := []identity.RoleCondition{identity.RoleConditionAssignedToCurrentMember}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Assigned queue", Grants: []identity.RoleGrant{
		{Permission: "engagements:read", Conditions: assigned},
		{Permission: "engagements:update", Conditions: assigned},
	}}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, owner, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, owner)
	if err != nil || len(roles) != 1 {
		t.Fatalf("roles: %v %v", roles, err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, []identity.WorkspaceRoleID{roles[0].ID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetAssignee(ctx, owner, boot.WorkspaceID, ids[1], user, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	actor := identity.Principal{UserID: user, WorkspaceID: boot.WorkspaceID, AuthMethod: "test"}
	p, err = svc.ListActionQueue(ctx, actor, boot.WorkspaceID, ActionQueueOptions{Page: 1, Limit: 1})
	if err != nil || len(p.Entries) != 1 || p.HasMore || p.Entries[0].EngagementID != ids[1] || p.Entries[0].ClientID != 0 || p.Entries[0].ClientName != "" || p.Entries[0].Action.OwnerID != 0 || p.Entries[0].OwnerEmail != "" {
		t.Fatalf("conditional queue: %+v %v", p, err)
	}
	p, err = svc.ListActionQueue(ctx, actor, boot.WorkspaceID, ActionQueueOptions{OwnerID: &boot.UserID, Page: 1, Limit: 1})
	if err != nil || len(p.Entries) != 0 || p.HasMore {
		t.Fatalf("hidden owner filter: %+v %v", p, err)
	}
	due, err := svc.ListDue(ctx, actor, boot.WorkspaceID, dates[1])
	if err != nil || len(due) != 1 || due[0].ID != ids[1] || due[0].ClientID != 0 || due[0].NextAction.OwnerID != 0 || due[0].AssigneeID != user {
		t.Fatalf("conditional due: %+v %v", due, err)
	}
	if err := svc.SetQuote(ctx, actor, boot.WorkspaceID, ids[0], Quote{Status: "sent"}, identity.AuditContext{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("hidden quote update: %v", err)
	}
	if _, _, err := svc.ListActionHistory(ctx, actor, boot.WorkspaceID, ids[0], 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("hidden action history: %v", err)
	}
	if _, _, err := svc.ListActivity(ctx, actor, boot.WorkspaceID, ids[0], 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("hidden activity: %v", err)
	}
	for name, operation := range map[string]func() error{
		"agreement": func() error {
			return svc.SetAgreement(ctx, actor, boot.WorkspaceID, ids[0], Agreement{Recorded: true}, identity.AuditContext{})
		},
		"set action": func() error {
			return svc.SetNextAction(ctx, actor, boot.WorkspaceID, ids[0], NextAction{Text: "Denied"}, identity.AuditContext{})
		},
		"complete": func() error {
			return svc.CompleteNextAction(ctx, actor, boot.WorkspaceID, ids[0], 2, identity.AuditContext{})
		},
		"reschedule": func() error {
			return svc.RescheduleNextAction(ctx, actor, boot.WorkspaceID, ids[0], 2, dates[1], identity.AuditContext{})
		},
		"reopen": func() error {
			return svc.ReopenNextAction(ctx, actor, boot.WorkspaceID, ids[0], 1, 2, identity.AuditContext{})
		},
		"assignee": func() error {
			return svc.SetAssignee(ctx, actor, boot.WorkspaceID, ids[0], user, identity.AuditContext{})
		},
	} {
		if err := operation(); !errors.Is(err, ErrNotFound) {
			t.Fatalf("hidden %s: %v", name, err)
		}
	}
	if err := svc.SetAssignee(ctx, actor, boot.WorkspaceID, ids[1], boot.UserID, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reassign outside grant: %v", err)
	}
	if err := svc.SetQuote(ctx, actor, boot.WorkspaceID, ids[1], Quote{Status: "sent"}, identity.AuditContext{}); err != nil {
		t.Fatalf("assigned quote update: %v", err)
	}
	if err := svc.SetNextAction(ctx, actor, boot.WorkspaceID, ids[1], NextAction{Text: "Replacement", OwnerID: user}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	history, _, err := svc.ListActionHistory(ctx, actor, boot.WorkspaceID, ids[1], 1)
	if err != nil || len(history) != 1 || history[0].OwnerName != "" || history[0].ActorName != "queue-member@example.com" {
		t.Fatalf("masked history: %+v %v", history, err)
	}
	activity, _, err := svc.ListActivity(ctx, actor, boot.WorkspaceID, ids[1], 1)
	if err != nil || len(activity) != 1 || activity[0].OwnerName != "" || activity[0].ActorName != "queue-member@example.com" {
		t.Fatalf("masked activity: %+v %v", activity, err)
	}
	token, err := auth.CreateAPIToken(ctx, actor, "queue read", []identity.Permission{"engagements:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	credential, err := auth.AuthenticateAPIToken(ctx, token.Secret, "engagements:read", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.ListActionHistory(ctx, credential, boot.WorkspaceID, ids[1], 1); err != nil {
		t.Fatalf("scoped history: %v", err)
	}
	if err := svc.SetQuote(ctx, credential, boot.WorkspaceID, ids[1], Quote{Status: "sent"}, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("token update outside scope: %v", err)
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, owner, member, nil, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.ListActionHistory(ctx, credential, boot.WorkspaceID, ids[1], 1); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("revoked history: %v", err)
	}
}
