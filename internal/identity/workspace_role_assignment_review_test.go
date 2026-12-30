package identity

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestMemberRoleReview(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	b := bootstrapOwner(t, s)
	owner := mustAuthorize(t, s, b.UserID, b.WorkspaceID, RolesAssign)
	create := func(draft WorkspaceRoleDraft) WorkspaceRole {
		t.Helper()
		change := RoleChange{Kind: RoleChangeCreate, Draft: draft}
		preview, err := s.PreviewWorkspaceRoleChange(ctx, owner, change, RoleImpactQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.ApplyWorkspaceRoleChange(ctx, owner, change, preview.PreviewToken, AuditContext{}); err != nil {
			t.Fatal(err)
		}
		roles, err := s.ListWorkspaceRoles(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		for _, role := range roles {
			if role.Name == draft.Name {
				return role
			}
		}
		t.Fatal("missing test role")
		return WorkspaceRole{}
	}
	support := create(WorkspaceRoleDraft{Name: "Support", Grants: []RoleGrant{{Permission: WorkspaceRead}}})
	parent := create(WorkspaceRoleDraft{Name: "Directory", Grants: []RoleGrant{{Permission: MembersRead}}})
	reader := create(WorkspaceRoleDraft{Name: "Reader", ParentIDs: []WorkspaceRoleID{parent.ID}})
	user := insertUser(t, s, db, "reader@example.test")
	insertMembership(t, s, db, b.WorkspaceID, user, Member)
	member := memberIDFor(t, s, owner, user)
	set := func(ids ...WorkspaceRoleID) {
		t.Helper()
		if err := s.SetMemberWorkspaceRoles(ctx, owner, member, ids, AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	set(support.ID)
	colleague := insertUser(t, s, db, "colleague@example.test")
	insertMembership(t, s, db, b.WorkspaceID, colleague, Member)
	holder := memberIDFor(t, s, owner, colleague)
	if err := s.SetMemberWorkspaceRoles(ctx, owner, holder, []WorkspaceRoleID{reader.ID, support.ID}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	inspect := func(count int) {
		t.Helper()
		view, err := s.InspectWorkspaceRole(ctx, owner, reader.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(view.EffectiveGrants) != 1 || view.EffectiveGrants[0].Permission != MembersRead || len(view.DirectMembers) != count {
			t.Fatal("wrong effective grants or direct holder count")
		}
		if !slices.ContainsFunc(view.DirectMembers, func(m RoleHolder) bool { return m.ID == holder && m.Status == Member }) {
			t.Fatal("the other reader must retain the direct assignment")
		}
		inherited, err := s.InspectWorkspaceRole(ctx, owner, parent.ID)
		if err != nil || len(inherited.DirectMembers) != 0 {
			t.Fatal("inherited permissions must not count as direct assignments")
		}
	}
	inspect(1)
	session, err := s.CreateSession(ctx, user, "local", "", time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	check := func(permission Permission, want error) {
		t.Helper()
		active, err := s.AuthenticateSession(ctx, session.Secret)
		if err != nil {
			t.Fatal(err)
		}
		actor, err := s.Authorize(ctx, active.UserID, b.WorkspaceID, permission)
		if !errors.Is(err, want) || (err == nil && actor.Role != Member) {
			t.Fatalf("permission %s = %v, want %v with member status", permission, err, want)
		}
	}
	preview := func(change MemberRoleChange) MemberRoleReview {
		t.Helper()
		review, err := s.PreviewMemberRoleChange(ctx, owner, change)
		if err != nil {
			t.Fatal(err)
		}
		return review
	}
	apply := func(change MemberRoleChange, review MemberRoleReview, want error) {
		t.Helper()
		if err := s.ApplyMemberRoleChange(ctx, owner, change, review.PreviewToken, AuditContext{}); !errors.Is(err, want) {
			t.Fatalf("apply %s = %v, want %v", change.Action, err, want)
		}
	}
	add := MemberRoleChange{MemberID: member, RoleID: reader.ID, Action: "add"}
	remove := MemberRoleChange{MemberID: member, RoleID: reader.ID, Action: "remove"}
	review := preview(add)
	if review.RoleName != reader.Name || review.Member.ID != member || !slices.Equal(review.Retained, []string{"Support"}) || !slices.Equal(review.Member.Gains, []Permission{MembersRead}) {
		t.Fatal("review must identify the member, retained role and inherited gain")
	}
	check(MembersRead, ErrForbidden)
	apply(remove, review, ErrRoleConflict)
	apply(add, MemberRoleReview{}, ErrRoleConflict)
	apply(add, review, nil)
	apply(add, review, ErrRoleConflict)
	inspect(2)
	check(MembersRead, nil)
	check(WorkspaceRead, nil)
	check(MembersDelete, ErrForbidden)
	check(RolesAssign, ErrForbidden)
	if _, err := s.PreviewMemberRoleChange(ctx, owner, add); !errors.Is(err, ErrRoleConflict) {
		t.Fatalf("already assigned = %v", err)
	}
	review = preview(remove)
	if !slices.Equal(review.Member.Losses, []Permission{MembersRead}) || review.Member.BecomesRoleless {
		t.Fatal("removal must retain Support and lose only directory access")
	}
	apply(remove, review, nil)
	inspect(1)
	check(MembersRead, ErrForbidden)
	check(WorkspaceRead, nil)

	// Another editor removed Support while the addition was being reviewed.
	review = preview(add)
	set()
	apply(add, review, ErrRoleConflict)
	check(WorkspaceRead, ErrForbidden)
	check(MembersRead, ErrForbidden)
	set(support.ID)
	apply(add, review, ErrRoleConflict)
	review = preview(add)
	change := RoleChange{Kind: RoleChangeUpdate, RoleID: parent.ID, ExpectedVersion: parent.Version, Draft: WorkspaceRoleDraft{Name: parent.Name, Grants: []RoleGrant{{Permission: MembersDelete}}}}
	impact, err := s.PreviewWorkspaceRoleChange(ctx, owner, change, RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyWorkspaceRoleChange(ctx, owner, change, impact.PreviewToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	apply(add, review, ErrRoleConflict)
	check(MembersDelete, ErrForbidden)
	conditional := create(WorkspaceRoleDraft{Name: "Limited", Grants: []RoleGrant{{Permission: "clients:read", Conditions: []RoleCondition{RoleConditionCreatedByCurrentMember}}}})
	limited := preview(MemberRoleChange{MemberID: member, RoleID: conditional.ID, Action: "add"})
	if !limited.Member.Uncertain || len(limited.Member.Gains) != 0 {
		t.Fatal("conditional access must not be promised unconditionally")
	}
	if len(limited.Before) != 1 || limited.Before[0].Permission != WorkspaceRead || len(limited.After) != 2 ||
		!slices.ContainsFunc(limited.After, func(g RoleGrant) bool {
			return g.Permission == "clients:read" && slices.Equal(g.Conditions, []RoleCondition{RoleConditionCreatedByCurrentMember})
		}) {
		t.Fatal("the review must show the existing access and the exact new condition")
	}
	assigner := create(WorkspaceRoleDraft{Name: "Assign only", Grants: []RoleGrant{{Permission: RolesAssign}}})
	set(assigner.ID)
	blind := mustAuthorize(t, s, user, b.WorkspaceID, RolesAssign)
	if _, err := s.InspectWorkspaceRole(ctx, blind, reader.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("blind inspection = %v", err)
	}
	for _, target := range []MemberID{member, 9999999} {
		_, err := s.PreviewMemberRoleChange(ctx, blind, MemberRoleChange{MemberID: target, RoleID: reader.ID, Action: "add"})
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("blind preview should conceal target, got %v", err)
		}
	}
	if err := s.ApplyMemberRoleChange(ctx, blind, add, review.PreviewToken, AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("blind application = %v", err)
	}
	history, err := s.ListAuditHistory(ctx, owner, b.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	success, denied := 0, 0
	for _, event := range history {
		switch event.EventType {
		case "workspace.member.roles_changed":
			success++
		case "workspace.member.denied":
			denied++
		}
	}
	if success != 7 || denied != 1 {
		t.Fatalf("audit events = %d changes and %d denials", success, denied)
	}

	// A scoped reader cannot pass on access to records they cannot read.
	delegator := create(WorkspaceRoleDraft{Name: "Delegate", Grants: []RoleGrant{
		{Permission: RolesAssign}, {Permission: MembersRead}, {Permission: WorkspaceRead},
	}})
	set(delegator.ID, conditional.ID)
	scoped := mustAuthorize(t, s, user, b.WorkspaceID, RolesAssign)
	if err := s.SetMemberWorkspaceRoles(ctx, owner, holder, []WorkspaceRoleID{support.ID}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	full := create(WorkspaceRoleDraft{Name: "Read all clients", Grants: []RoleGrant{{Permission: "clients:read"}}})
	changeGrant := MemberRoleChange{MemberID: holder, RoleID: full.ID, Action: "add"}
	if _, err := s.PreviewMemberRoleChange(ctx, scoped, changeGrant); !errors.Is(err, ErrForbidden) {
		t.Fatalf("unconditional delegation from scoped reader = %v", err)
	}
	changeGrant.RoleID = support.ID
	changeGrant.Action = "remove"
	last, err := s.PreviewMemberRoleChange(ctx, scoped, changeGrant)
	if err != nil || !last.Member.BecomesRoleless || !last.Member.BecomesPermissionless {
		t.Fatalf("last-role removal did not report loss of access: %v", err)
	}
}
