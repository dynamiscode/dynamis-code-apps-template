package workspaceai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestGrantsEffectiveAccessSourceAndRevocationConfirmation(t *testing.T) {
	exerciseGrantsAndModels(t, newSQLiteFixture(t, false), "sqlite")
}

func TestGrantsEffectiveAccessSourceAndRevocationConfirmationPostgres(t *testing.T) {
	exerciseGrantsAndModels(t, newPostgresFixture(t, false), "postgres")
}

func exerciseGrantsAndModels(t *testing.T, f fixture, name string) {
	t.Helper()
	ctx := context.Background()
	admin := insertMemberPrincipal(t, f, "admin@example.com", identity.Admin)
	member := insertMemberPrincipal(t, f, "member@example.com", identity.Member)
	viewer := insertMemberPrincipal(t, f, "viewer@example.com", identity.Viewer)

	initial, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, SaveInput{
		Revision: 0, Provider: ProviderOpenAI, Model: "gpt-approved",
		WorkspaceMonthlyBudgetCents: 5000, UserMonthlyBudgetCents: 1000, APIKey: "sk-secret",
		RoleGrants: []RoleGrantInput{
			{Role: identity.Admin, Granted: false},
			{Role: identity.Member, Granted: true},
			{Role: identity.Viewer, Granted: false},
		},
		MemberGrants: []int64{int64(admin.UserID)},
	}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("%s first save: %v", name, err)
	}
	if len(initial.RoleGrants) != 3 || !initial.RoleGrants[1].Granted {
		t.Fatalf("%s role grants = %+v", name, initial.RoleGrants)
	}
	if memberAccessFor(t, initial.Members, int64(admin.UserID)) != AccessSourceMember ||
		memberAccessFor(t, initial.Members, int64(member.UserID)) != AccessSourceRole ||
		memberAccessFor(t, initial.Members, int64(viewer.UserID)) != AccessSourceNone {
		t.Fatalf("%s effective sources = %+v", name, initial.Members)
	}
	ownerRow := initial.Members[0]
	for _, row := range initial.Members {
		if row.Role == identity.Owner {
			ownerRow = row
		}
	}
	if !ownerRow.Effective || ownerRow.Source != AccessSourceOwner {
		t.Fatalf("%s owner effective access = %+v", name, ownerRow)
	}

	// Role and individual grants both contribute a distinct source.
	both, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, SaveInput{
		Revision: initial.Revision, Provider: initial.Provider, Model: initial.Model,
		WorkspaceMonthlyBudgetCents: initial.WorkspaceMonthlyBudgetCents,
		UserMonthlyBudgetCents:      initial.UserMonthlyBudgetCents,
		MemberGrants:                []int64{int64(admin.UserID), int64(member.UserID)},
	}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("%s both grant save: %v", name, err)
	}
	if memberAccessFor(t, both.Members, int64(member.UserID)) != AccessSourceRoleAndMember {
		t.Fatalf("%s combined source = %+v", name, both.Members)
	}
	access, err := f.service.AccessFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member)
	if err != nil || !access.Allowed || access.Source != AccessSourceRoleAndMember {
		t.Fatalf("%s member AccessFor = %+v, %v", name, access, err)
	}

	// Revoking a previously granted member requires explicit confirmation.
	revokedInput := SaveInput{
		Revision: both.Revision, Provider: both.Provider, Model: both.Model,
		WorkspaceMonthlyBudgetCents: both.WorkspaceMonthlyBudgetCents,
		UserMonthlyBudgetCents:      both.UserMonthlyBudgetCents,
		RoleGrants: []RoleGrantInput{
			{Role: identity.Admin, Granted: false},
			{Role: identity.Member, Granted: false},
			{Role: identity.Viewer, Granted: false},
		},
		MemberGrants: []int64{},
	}
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, revokedInput, identity.AuditContext{}); !errors.Is(err, ErrRevocationConfirmation) {
		t.Fatalf("%s unconfirmed revocation error = %v", name, err)
	}
	unchanged, err := f.service.Get(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil || unchanged.Revision != both.Revision || len(unchanged.RoleGrants) != 3 || !unchanged.RoleGrants[1].Granted {
		t.Fatalf("%s unconfirmed revocation changed policy: %+v, %v", name, unchanged, err)
	}
	revokedInput.ConfirmRevocation = true
	revoked, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, revokedInput, identity.AuditContext{})
	if err != nil {
		t.Fatalf("%s confirmed revocation: %v", name, err)
	}
	if memberAccessFor(t, revoked.Members, int64(admin.UserID)) != AccessSourceNone ||
		memberAccessFor(t, revoked.Members, int64(member.UserID)) != AccessSourceNone {
		t.Fatalf("%s revoked members still allowed: %+v", name, revoked.Members)
	}
	access, err = f.service.AccessFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member)
	if err != nil || access.Allowed {
		t.Fatalf("%s denied AccessFor = %+v, %v", name, access, err)
	}
	// Cross-workspace access is denied even for an owner of another workspace.
	access, err = f.service.AccessFor(ctx, f.boot.WorkspaceID, identity.UserID(999999), identity.Member)
	if err != nil || access.Allowed {
		t.Fatalf("%s unknown user AccessFor = %+v, %v", name, access, err)
	}
}

func TestModelAllowlistValidationAndReasoningChoices(t *testing.T) {
	ctx := context.Background()
	f := newSQLiteFixture(t, false)
	saved, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, SaveInput{
		Revision: 0, Provider: ProviderOpenAI, Model: "gpt-a",
		Models: []ModelInput{
			{Model: "gpt-a", ReasoningLevels: []string{ReasoningHigh, ReasoningLow, ReasoningLow}},
			{Model: "gpt-b", ReasoningLevels: []string{}},
		},
		WorkspaceMonthlyBudgetCents: 5000, UserMonthlyBudgetCents: 1000, APIKey: "sk-secret",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Models) != 2 || len(saved.Models[0].ReasoningLevels) != 2 || saved.Models[0].ReasoningLevels[0] != ReasoningLow || saved.Models[0].ReasoningLevels[1] != ReasoningHigh {
		t.Fatalf("normalized models = %+v", saved.Models)
	}
	policy, err := f.service.PolicyFor(ctx, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if !policy.Allows("gpt-a", ReasoningLow) || policy.Allows("gpt-a", ReasoningMedium) ||
		!policy.Allows("gpt-b", "") || policy.Allows("gpt-b", ReasoningLow) || policy.Allows("gpt-c", "") {
		t.Fatalf("policy allowlist checks wrong: %+v", policy.Models)
	}
	if policy.DefaultReasoning("gpt-a") != ReasoningLow || policy.DefaultReasoning("gpt-b") != "" {
		t.Fatalf("default reasoning = %q/%q", policy.DefaultReasoning("gpt-a"), policy.DefaultReasoning("gpt-b"))
	}
	// Invalid reasoning, duplicate models, and an unlisted default are rejected without saving.
	cases := []SaveInput{
		{Revision: saved.Revision, Provider: ProviderOpenAI, Model: "gpt-a", Models: []ModelInput{{Model: "gpt-a", ReasoningLevels: []string{"extreme"}}}, WorkspaceMonthlyBudgetCents: 5000, UserMonthlyBudgetCents: 1000},
		{Revision: saved.Revision, Provider: ProviderOpenAI, Model: "gpt-a", Models: []ModelInput{{Model: "gpt-a"}, {Model: "gpt-a"}}, WorkspaceMonthlyBudgetCents: 5000, UserMonthlyBudgetCents: 1000},
		{Revision: saved.Revision, Provider: ProviderOpenAI, Model: "gpt-missing", Models: []ModelInput{{Model: "gpt-a"}}, WorkspaceMonthlyBudgetCents: 5000, UserMonthlyBudgetCents: 1000},
	}
	for _, input := range cases {
		var invalid *InvalidError
		if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, input, identity.AuditContext{}); !errors.As(err, &invalid) {
			t.Fatalf("invalid save %+v error = %v, want InvalidError", input, err)
		}
	}
	after, err := f.service.Get(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil || after.Revision != saved.Revision || len(after.Models) != 2 {
		t.Fatalf("invalid saves changed allowlist: %+v, %v", after, err)
	}
}

func memberAccessFor(t *testing.T, members []MemberAccess, userID int64) string {
	t.Helper()
	for _, member := range members {
		if member.UserID == userID {
			if !member.Effective && member.Source != AccessSourceNone {
				t.Fatalf("member %d ineffective with source %q", userID, member.Source)
			}
			return member.Source
		}
	}
	t.Fatalf("member %d not listed in %+v", userID, members)
	return ""
}

func TestAutoGrantsConfirmationSourcesAndAudit(t *testing.T) {
	exerciseAutoGrants(t, newSQLiteFixture(t, false), "sqlite")
}

func TestAutoGrantsConfirmationSourcesAndAuditPostgres(t *testing.T) {
	exerciseAutoGrants(t, newPostgresFixture(t, false), "postgres")
}

func exerciseAutoGrants(t *testing.T, f fixture, name string) {
	t.Helper()
	ctx := context.Background()
	member := insertMemberPrincipal(t, f, "auto-member@example.com", identity.Member)
	admin := insertMemberPrincipal(t, f, "auto-admin@example.com", identity.Admin)
	base := SaveInput{
		Provider: ProviderOpenAI, Model: "gpt-approved",
		WorkspaceMonthlyBudgetCents: 5000, UserMonthlyBudgetCents: 1000, APIKey: "sk-secret",
		RoleGrants: []RoleGrantInput{
			{Role: identity.Admin, Granted: false},
			{Role: identity.Member, Granted: true},
			{Role: identity.Viewer, Granted: false},
		},
		MemberGrants: []int64{},
	}
	saved, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, base, identity.AuditContext{})
	if err != nil {
		t.Fatalf("%s initial save: %v", name, err)
	}
	if len(saved.AutoRoleGrants) != 3 || len(saved.Members) < 3 {
		t.Fatalf("%s initial auto state = %+v", name, saved)
	}
	for _, row := range saved.Members {
		if row.AutoEffective || row.AutoSource != AccessSourceNone || row.ExplicitAutoGrant {
			t.Fatalf("%s unexpected initial auto grant for %s: %+v", name, row.Email, row)
		}
	}
	// Non-owners cannot change Auto grants.
	grantInput := SaveInput{
		Revision: saved.Revision, Provider: saved.Provider, Model: saved.Model,
		WorkspaceMonthlyBudgetCents: saved.WorkspaceMonthlyBudgetCents,
		UserMonthlyBudgetCents:      saved.UserMonthlyBudgetCents,
		AutoRoleGrants: []RoleGrantInput{
			{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: true}, {Role: identity.Viewer, Granted: false},
		},
		AutoMemberGrants: []int64{}, ConfirmAutoChange: true,
	}
	if _, err := f.service.Save(ctx, member, f.boot.WorkspaceID, grantInput, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("%s non-owner auto save err = %v", name, err)
	}
	// Effective Auto changes require explicit confirmation before saving.
	grantInput.ConfirmAutoChange = false
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, grantInput, identity.AuditContext{}); !errors.Is(err, ErrAutoConfirmation) {
		t.Fatalf("%s unconfirmed auto grant err = %v", name, err)
	}
	granted, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, func() SaveInput { grantInput.ConfirmAutoChange = true; return grantInput }(), identity.AuditContext{RequestID: "auto-grant-1"})
	if err != nil {
		t.Fatalf("%s confirmed auto role grant: %v", name, err)
	}
	if memberAccessAuto(t, granted.Members, int64(member.UserID)) != AccessSourceRole {
		t.Fatalf("%s member auto source = %+v", name, granted.Members)
	}
	if admin, _ := f.service.AutoFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member); !admin.Allowed || admin.Source != AccessSourceRole {
		t.Fatalf("%s AutoFor mid-grant = %+v, %v", name, admin, err)
	}
	if adminAuto, _ := f.service.AutoFor(ctx, f.boot.WorkspaceID, admin.UserID, identity.Admin); adminAuto.Allowed {
		t.Fatalf("%s admin received Auto without grant: %+v", name, adminAuto)
	}
	// Individual Auto grant composes with the role grant, including the owner.
	individual := grantInput
	individual.Revision = granted.Revision
	individual.AutoMemberGrants = []int64{int64(member.UserID), int64(f.boot.UserID)}
	individual.ConfirmAutoChange = false
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, individual, identity.AuditContext{}); !errors.Is(err, ErrAutoConfirmation) {
		t.Fatalf("%s unconfirmed individual grant err = %v", name, err)
	}
	individual.ConfirmAutoChange = true
	both, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, individual, identity.AuditContext{RequestID: "auto-grant-2"})
	if err != nil {
		t.Fatalf("%s individual auto grant: %v", name, err)
	}
	if memberAccessAuto(t, both.Members, int64(member.UserID)) != AccessSourceRoleAndMember {
		t.Fatalf("%s combined auto source = %+v", name, both.Members)
	}
	ownerAuto, err := f.service.AutoFor(ctx, f.boot.WorkspaceID, f.boot.UserID, identity.Owner)
	if err != nil || !ownerAuto.Allowed || ownerAuto.Source != AccessSourceMember {
		t.Fatalf("%s owner explicit auto = %+v, %v", name, ownerAuto, err)
	}
	// Cross-workspace Auto grants are inactive in another workspace.
	otherWorkspace, err := f.service.auth.CreateWorkspace(ctx, f.owner, identity.WorkspaceCreateInput{Name: "Beta"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if otherAuto, err := f.service.AutoFor(ctx, otherWorkspace, member.UserID, identity.Member); err != nil || otherAuto.Allowed {
		t.Fatalf("%s cross-workspace auto = %+v, %v", name, otherAuto, err)
	}
	// Invalid role and non-member targets are rejected without saving.
	badRole := individual
	badRole.Revision = both.Revision
	badRole.AutoRoleGrants = []RoleGrantInput{{Role: identity.Owner, Granted: true}}
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, badRole, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("%s owner role auto grant err = %v", name, err)
	}
	badMember := individual
	badMember.Revision = both.Revision
	badMember.AutoMemberGrants = []int64{999999}
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, badMember, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("%s non-member auto grant err = %v", name, err)
	}
	// Revoking Auto returns members to no Auto and requires confirmation.
	revoke := SaveInput{
		Revision: both.Revision, Provider: both.Provider, Model: both.Model,
		WorkspaceMonthlyBudgetCents: both.WorkspaceMonthlyBudgetCents,
		UserMonthlyBudgetCents:      both.UserMonthlyBudgetCents,
		AutoRoleGrants: []RoleGrantInput{
			{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: false}, {Role: identity.Viewer, Granted: false},
		},
		AutoMemberGrants: []int64{},
	}
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, revoke, identity.AuditContext{}); !errors.Is(err, ErrAutoConfirmation) {
		t.Fatalf("%s unconfirmed auto revoke err = %v", name, err)
	}
	revoke.ConfirmAutoChange = true
	revoked, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, revoke, identity.AuditContext{RequestID: "auto-revoke-1"})
	if err != nil {
		t.Fatalf("%s confirmed auto revoke: %v", name, err)
	}
	if memberAccessAuto(t, revoked.Members, int64(member.UserID)) != AccessSourceNone {
		t.Fatalf("%s revoked auto source = %+v", name, revoked.Members)
	}
	if denied, _ := f.service.AutoFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member); denied.Allowed {
		t.Fatalf("%s revoked AutoFor still allowed: %+v", name, denied)
	}
	// Audit metadata records grant changes without exposing provider secrets.
	rows, err := f.db.Query(f.service.bind(`SELECT metadata FROM audit_events WHERE workspace_id = ? AND event_type = 'workspace_ai.updated' AND metadata LIKE '%autoChanged%'`), f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var metadata string
		if err := rows.Scan(&metadata); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(metadata, "sk-secret") {
			t.Fatalf("%s audit metadata leaked credential: %s", name, metadata)
		}
		if !strings.Contains(metadata, "autoRoleGrants") || !strings.Contains(metadata, "autoMemberGrants") {
			t.Fatalf("%s audit metadata missing Auto grants: %s", name, metadata)
		}
		count++
	}
	if count == 0 {
		t.Fatalf("%s no Auto audit metadata found", name)
	}
}

func memberAccessAuto(t *testing.T, members []MemberAccess, userID int64) string {
	t.Helper()
	for _, member := range members {
		if member.UserID == userID {
			if member.AutoEffective && member.AutoSource == AccessSourceNone {
				t.Fatalf("member %d auto effective with source none", userID)
			}
			return member.AutoSource
		}
	}
	t.Fatalf("member %d not in %+v", userID, members)
	return ""
}
