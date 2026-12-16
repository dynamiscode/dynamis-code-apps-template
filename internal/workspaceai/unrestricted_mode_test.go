package workspaceai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestUnrestrictedGrantsRequireAutoAndConfirmation(t *testing.T) {
	exerciseUnrestrictedGrants(t, newSQLiteFixture(t, false), "sqlite")
}

func TestUnrestrictedGrantsRequireAutoAndConfirmationPostgres(t *testing.T) {
	exerciseUnrestrictedGrants(t, newPostgresFixture(t, false), "postgres")
}

func exerciseUnrestrictedGrants(t *testing.T, f fixture, name string) {
	t.Helper()
	ctx := context.Background()
	member := insertMemberPrincipal(t, f, "unrestricted-member@example.com", identity.Member)
	admin := insertMemberPrincipal(t, f, "unrestricted-admin@example.com", identity.Admin)
	apiKey := "sk-unrestricted-secret"
	base := SaveInput{
		Provider: ProviderOpenAI, Model: "gpt-approved",
		WorkspaceMonthlyBudgetCents: 5000, UserMonthlyBudgetCents: 1000, APIKey: apiKey,
		RoleGrants: []RoleGrantInput{
			{Role: identity.Admin, Granted: false},
			{Role: identity.Member, Granted: true},
			{Role: identity.Viewer, Granted: false},
		},
		MemberGrants: []int64{},
	}
	initial, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, base, identity.AuditContext{})
	if err != nil {
		t.Fatalf("%s initial save: %v", name, err)
	}
	for _, row := range initial.Members {
		if row.UnrestrictedEffective || row.UnrestrictedSource != AccessSourceNone || row.ExplicitUnrestrictedGrant {
			t.Fatalf("%s unexpected initial unrestricted grant: %+v", name, row)
		}
	}

	// An owner cannot grant Unrestricted without a live Auto grant.
	withoutAuto := unfilledSaveInput(initial)
	withoutAuto.UnrestrictedRoleGrants = []RoleGrantInput{
		{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: true}, {Role: identity.Viewer, Granted: false},
	}
	withoutAuto.UnrestrictedMemberGrants = []int64{int64(member.UserID)}
	withoutAuto.ConfirmAutoChange = true
	withoutAuto.ConfirmUnrestrictedChange = true
	var invalid *InvalidError
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, withoutAuto, identity.AuditContext{}); !errors.As(err, &invalid) || invalid.Fields["unrestrictedRoleGrants"] == "" {
		t.Fatalf("%s Unrestricted without Auto error = %v, want InvalidError", name, err)
	}

	// Non-owners cannot change Unrestricted grants.
	if _, err := f.service.Save(ctx, member, f.boot.WorkspaceID, withoutAuto, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("%s non-owner Unrestricted save error = %v", name, err)
	}
	if _, err := f.service.Save(ctx, admin, f.boot.WorkspaceID, withoutAuto, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("%s admin Unrestricted save error = %v", name, err)
	}

	// Granting Unrestricted with Auto requires both confirmations in order.
	withAuto := withoutAuto
	withAuto.AutoRoleGrants = []RoleGrantInput{
		{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: true}, {Role: identity.Viewer, Granted: false},
	}
	// Add a member Auto grant as well so the individual Unrestricted grant has a live Auto source.
	withAuto.AutoMemberGrants = []int64{int64(member.UserID)}
	withAuto.ConfirmAutoChange = false
	withAuto.ConfirmUnrestrictedChange = false
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, withAuto, identity.AuditContext{}); !errors.Is(err, ErrAutoConfirmation) {
		t.Fatalf("%s unconfirmed Auto error = %v", name, err)
	}
	withAuto.ConfirmAutoChange = true
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, withAuto, identity.AuditContext{}); !errors.Is(err, ErrUnrestrictedConfirmation) {
		t.Fatalf("%s unconfirmed Unrestricted error = %v", name, err)
	}
	withAuto.ConfirmUnrestrictedChange = true
	granted, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, withAuto, identity.AuditContext{RequestID: "unrestricted-grant"})
	if err != nil {
		t.Fatalf("%s confirmed Unrestricted grant: %v", name, err)
	}
	if len(granted.UnrestrictedRoleGrants) != 3 {
		t.Fatalf("%s unrestricted role grants = %+v", name, granted.UnrestrictedRoleGrants)
	}
	var memberRow MemberAccess
	for _, row := range granted.Members {
		if row.UserID == int64(member.UserID) {
			memberRow = row
		}
	}
	if !memberRow.ExplicitUnrestrictedGrant || !memberRow.UnrestrictedEffective || memberRow.UnrestrictedSource != AccessSourceRoleAndMember {
		t.Fatalf("%s member unrestricted fields = %+v", name, memberRow)
	}
	if decision, err := f.service.UnrestrictedFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member); err != nil || !decision.Allowed || decision.Source != AccessSourceRoleAndMember {
		t.Fatalf("%s UnrestrictedFor = %+v, %v", name, decision, err)
	}
	// The owner has no AI access without a grant and cannot gain Unrestricted as a side effect.
	if decision, err := f.service.UnrestrictedFor(ctx, f.boot.WorkspaceID, f.boot.UserID, identity.Owner); err != nil || decision.Allowed {
		t.Fatalf("%s owner UnrestrictedFor = %+v, %v", name, decision, err)
	}
	// Removing an effective Unrestricted grant requires explicit confirmation.
	unconfirmedRevoke := unfilledSaveInput(granted)
	unconfirmedRevoke.UnrestrictedRoleGrants = []RoleGrantInput{
		{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: false}, {Role: identity.Viewer, Granted: false},
	}
	unconfirmedRevoke.UnrestrictedMemberGrants = []int64{}
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, unconfirmedRevoke, identity.AuditContext{}); !errors.Is(err, ErrUnrestrictedConfirmation) {
		t.Fatalf("%s unconfirmed effective Unrestricted revoke error = %v", name, err)
	}

	// Invalid role and non-member targets fail validation.
	badRole := withAuto
	badRole.Revision = granted.Revision
	badRole.AutoRoleGrants = nil
	badRole.AutoMemberGrants = nil
	badRole.UnrestrictedRoleGrants = []RoleGrantInput{{Role: identity.Owner, Granted: true}}
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, badRole, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("%s owner role Unrestricted error = %v", name, err)
	}
	badMember := withAuto
	badMember.Revision = granted.Revision
	badMember.UnrestrictedMemberGrants = []int64{999999}
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, badMember, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("%s non-member Unrestricted error = %v", name, err)
	}

	// Cross-workspace grants never apply in another workspace.
	otherWorkspace, err := f.service.auth.CreateWorkspace(ctx, f.owner, identity.WorkspaceCreateInput{Name: "Beta"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if decision, err := f.service.UnrestrictedFor(ctx, otherWorkspace, member.UserID, identity.Member); err != nil || decision.Allowed {
		t.Fatalf("%s cross-workspace UnrestrictedFor = %+v, %v", name, decision, err)
	}

	// Revoking Auto also removes effective Unrestricted eligibility while keeping
	// stored grants inactive; no silent privilege survives.
	revokeAuto := unfilledSaveInput(granted)
	revokeAuto.AutoRoleGrants = []RoleGrantInput{
		{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: false}, {Role: identity.Viewer, Granted: false},
	}
	revokeAuto.AutoMemberGrants = []int64{}
	revokeAuto.UnrestrictedRoleGrants = roleGrantInputs(granted.UnrestrictedRoleGrants)
	revokeAuto.UnrestrictedMemberGrants = []int64{int64(member.UserID)}
	revokeAuto.ConfirmAutoChange = true
	revokeAuto.ConfirmUnrestrictedChange = true
	noAuto, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, revokeAuto, identity.AuditContext{RequestID: "unrestricted-auto-revoke"})
	if err != nil {
		t.Fatalf("%s revoke Auto with stored Unrestricted: %v", name, err)
	}
	for _, row := range noAuto.Members {
		if row.UserID == int64(member.UserID) && (row.UnrestrictedEffective || row.UnrestrictedSource != AccessSourceNone) {
			t.Fatalf("%s unrestricted still effective after Auto revoke: %+v", name, row)
		}
	}
	if decision, err := f.service.UnrestrictedFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member); err != nil || decision.Allowed {
		t.Fatalf("%s UnrestrictedFor after Auto revoke = %+v, %v", name, decision, err)
	}

	// Removing the now-ineffective stored Unrestricted grants needs no extra
	// confirmation because effective access does not change.
	revokeUnrestricted := unfilledSaveInput(noAuto)
	revokeUnrestricted.UnrestrictedRoleGrants = []RoleGrantInput{
		{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: false}, {Role: identity.Viewer, Granted: false},
	}
	revokeUnrestricted.UnrestrictedMemberGrants = []int64{}
	revokeUnrestricted.ConfirmUnrestrictedChange = false
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, revokeUnrestricted, identity.AuditContext{}); err != nil {
		t.Fatalf("%s removing inactive Unrestricted grants: %v", name, err)
	}

	// Audit records Unrestricted grant state without exposing the provider key.
	rows, err := f.db.Query(f.service.bind(`SELECT metadata FROM audit_events WHERE workspace_id = ? AND event_type = 'workspace_ai.updated' AND metadata LIKE '%unrestrictedChanged%'`), f.boot.WorkspaceID)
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
		if strings.Contains(metadata, apiKey) {
			t.Fatalf("%s audit leaked credential: %s", name, metadata)
		}
		if !strings.Contains(metadata, "unrestrictedRoleGrants") || !strings.Contains(metadata, "unrestrictedMemberGrants") {
			t.Fatalf("%s audit missing Unrestricted grants: %s", name, metadata)
		}
		count++
	}
	if count == 0 {
		t.Fatalf("%s no Unrestricted audit metadata", name)
	}
}

func unfilledSaveInput(settings Settings) SaveInput {
	input := SaveInput{
		Revision: settings.Revision, Provider: settings.Provider, Model: settings.Model,
		WorkspaceMonthlyBudgetCents: settings.WorkspaceMonthlyBudgetCents,
		UserMonthlyBudgetCents:      settings.UserMonthlyBudgetCents,
	}
	for _, option := range settings.Models {
		input.Models = append(input.Models, ModelInput{Model: option.Model, ReasoningLevels: append([]string(nil), option.ReasoningLevels...)})
	}
	for _, grant := range settings.RoleGrants {
		input.RoleGrants = append(input.RoleGrants, RoleGrantInput{Role: grant.Role, Granted: grant.Granted})
	}
	input.MemberGrants = []int64{}
	for _, member := range settings.Members {
		if member.ExplicitGrant {
			input.MemberGrants = append(input.MemberGrants, member.UserID)
		}
	}
	return input
}

func roleGrantInputs(grants []RoleGrant) []RoleGrantInput {
	result := make([]RoleGrantInput, 0, len(grants))
	for _, grant := range grants {
		result = append(result, RoleGrantInput{Role: grant.Role, Granted: grant.Granted})
	}
	return result
}
