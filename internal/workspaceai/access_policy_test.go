package workspaceai

import (
	"context"
	"errors"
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
