package workspaceai

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func exceptionCatalogTestTools() []workspacetools.Tool {
	makeTool := func(name string, classification workspacetools.ActionClassification, candidate bool) workspacetools.Tool {
		return workspacetools.Tool{
			Name: name, Title: name, Description: name,
			Permission: identity.WorkspaceRead, Risk: workspacetools.RiskWrite,
			Classification: classification, AuditAction: "audit." + name, Recovery: "restore backup",
			ExceptionCandidate: candidate,
			Schema:             json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{},"required":[]}`),
			Execute: func(context.Context, identity.Principal, identity.WorkspaceID, json.RawMessage) (workspacetools.Result, error) {
				return workspacetools.Result{}, nil
			},
			Propose: func(context.Context, identity.Principal, identity.WorkspaceID, json.RawMessage) (workspacetools.Proposal, error) {
				return workspacetools.Proposal{}, nil
			},
		}
	}
	return []workspacetools.Tool{
		makeTool("clients_update_v1", workspacetools.OrdinaryAction(), false),
		makeTool("clients_delete_v1", workspacetools.HighRiskAction(workspacetools.ActionCategoryDestructive), true),
		{
			Name: "clients_list_v1", Title: "List clients", Risk: workspacetools.RiskRead,
			Schema: json.RawMessage(`{"type":"object"}`),
			Execute: func(context.Context, identity.Principal, identity.WorkspaceID, json.RawMessage) (workspacetools.Result, error) {
				return workspacetools.Result{}, nil
			},
		},
	}
}

func configureExceptionsMember(t *testing.T, f fixture, member identity.Principal) {
	t.Helper()
	ctx := context.Background()
	settings, err := f.service.Get(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	input := unfilledSaveInput(settings)
	if settings.Provider == "" {
		input.Provider = ProviderOpenAI
	}
	if settings.Model == "" {
		input.Model = "gpt-approved"
	}
	if !settings.APIKeySet {
		input.APIKey = "sk-exceptions-test"
	}
	input.RoleGrants = []RoleGrantInput{
		{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: true}, {Role: identity.Viewer, Granted: false},
	}
	input.AutoRoleGrants = []RoleGrantInput{
		{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: true}, {Role: identity.Viewer, Granted: false},
	}
	input.UnrestrictedRoleGrants = []RoleGrantInput{
		{Role: identity.Admin, Granted: false}, {Role: identity.Member, Granted: true}, {Role: identity.Viewer, Granted: false},
	}
	input.AutoMemberGrants = []int64{int64(member.UserID)}
	input.UnrestrictedMemberGrants = []int64{int64(member.UserID)}
	input.ConfirmAutoChange = true
	input.ConfirmUnrestrictedChange = true
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, input, identity.AuditContext{}); err != nil {
		t.Fatalf("configure AI grants: %v", err)
	}
}

func TestUnrestrictedExceptionsCatalogActivationAndTwoLevelGrants(t *testing.T) {
	exerciseUnrestrictedExceptions(t, newSQLiteFixture(t, false), "sqlite")
}

func TestUnrestrictedExceptionsCatalogActivationAndTwoLevelGrantsPostgres(t *testing.T) {
	exerciseUnrestrictedExceptions(t, newPostgresFixture(t, false), "postgres")
}

func exerciseUnrestrictedExceptions(t *testing.T, f fixture, name string) {
	t.Helper()
	ctx := context.Background()
	member := insertMemberPrincipal(t, f, "exception-member@example.com", identity.Member)
	otherMember := insertMemberPrincipal(t, f, "exception-other@example.com", identity.Member)
	admin := insertMemberPrincipal(t, f, "exception-admin@example.com", identity.Admin)
	configureExceptionsMember(t, f, member)
	configureExceptionsMember(t, f, otherMember)
	f.service.SetUnrestrictedCatalog(exceptionCatalogTestTools)

	// Production activation is closed: the catalog cannot be enabled by an owner.
	f.service.SetUnrestrictedCatalogFixture(false)
	view, err := f.service.Exceptions(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatalf("%s Exceptions: %v", name, err)
	}
	if len(view.Actions) != 2 {
		t.Fatalf("%s modification catalog actions = %d, want 2 (read tools excluded)", name, len(view.Actions))
	}
	for _, action := range view.Actions {
		if action.Activation != workspacetools.ActivationPendingSecurityReview || action.Enabled {
			t.Fatalf("%s production catalog action = %+v, want pending and disabled", name, action)
		}
	}
	if _, err := f.service.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: 1, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{"clients_delete_v1"}, Confirmed: true,
	}, identity.AuditContext{}); !errors.Is(err, ErrExceptionNotApproved) {
		t.Fatalf("%s owner enabling pending action error = %v, want not approved", name, err)
	}

	f.service.SetUnrestrictedCatalogFixture(true)
	// Validation and authority checks.
	if _, err := f.service.SaveExceptions(ctx, member, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: 1, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{"clients_delete_v1"}, Confirmed: true,
	}, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("%s non-owner save error = %v, want forbidden", name, err)
	}
	if _, err := f.service.SaveExceptions(ctx, admin, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: 1, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{"clients_delete_v1"}, Confirmed: true,
	}, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("%s admin save error = %v, want forbidden", name, err)
	}
	if _, err := f.service.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: 1, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{"clients_delete_v1"},
	}, identity.AuditContext{}); !errors.Is(err, ErrExceptionConfirmation) {
		t.Fatalf("%s unconfirmed change error = %v", name, err)
	}
	if _, err := f.service.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: 1, CatalogVersion: "old-catalog",
		EnabledActions: []string{"clients_delete_v1"}, Confirmed: true,
	}, identity.AuditContext{}); !errors.Is(err, ErrExceptionCatalogStale) {
		t.Fatalf("%s stale catalog error = %v", name, err)
	}
	var invalid *InvalidError
	if _, err := f.service.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: 1, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{"*"}, Confirmed: true,
	}, identity.AuditContext{}); !errors.As(err, &invalid) || invalid.Fields["enabledActions"] == "" {
		t.Fatalf("%s wildcard action error = %v, want InvalidError", name, err)
	}
	if _, err := f.service.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: 1, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{"clients_delete_v1"},
		Grants:         []ExceptionGrantInput{{UserID: int64(member.UserID), Action: "clients_update_v1"}},
		Confirmed:      true,
	}, identity.AuditContext{}); !errors.Is(err, ErrExceptionNotEnabled) {
		t.Fatalf("%s grant for non-enabled action error = %v", name, err)
	}
	if _, err := f.service.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: 1, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{"clients_delete_v1"},
		Grants:         []ExceptionGrantInput{{UserID: 999999, Action: "clients_delete_v1"}},
		Confirmed:      true,
	}, identity.AuditContext{}); !errors.As(err, &invalid) || invalid.Fields["grants"] == "" {
		t.Fatalf("%s non-member grant error = %v, want InvalidError", name, err)
	}
	if _, err := f.service.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: 1, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{"clients_delete_v1"},
		Grants:         []ExceptionGrantInput{{UserID: int64(member.UserID), Action: "client*"}},
		Confirmed:      true,
	}, identity.AuditContext{}); !errors.As(err, &invalid) || invalid.Fields["grants"] == "" {
		t.Fatalf("%s wildcard grant error = %v, want InvalidError", name, err)
	}

	// Level one: workspace enablement without a member grant never authorizes use.
	enabled, err := f.service.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: 1, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{"clients_delete_v1"}, Confirmed: true,
	}, identity.AuditContext{RequestID: "exceptions-enable"})
	if err != nil {
		t.Fatalf("%s enable workspace action: %v", name, err)
	}
	if enabled.Revision != 2 || len(enabled.Grants) != 0 {
		t.Fatalf("%s enabled view = %+v", name, enabled)
	}
	enabledFound := false
	for _, action := range enabled.Actions {
		if action.Action == "clients_delete_v1" {
			enabledFound = action.Enabled && action.Activation == workspacetools.ActivationApproved
		}
	}
	if !enabledFound {
		t.Fatalf("%s enabled action not reported enabled: %+v", name, enabled.Actions)
	}
	if decision, err := f.service.ExceptionFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member, "clients_delete_v1"); err != nil || decision.Allowed || decision.Reason != "not_granted" {
		t.Fatalf("%s decision before grant = %+v, %v", name, decision, err)
	}

	// Level two: a named member grant enables only that member and action.
	granted, err := f.service.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: 2, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{"clients_delete_v1"},
		Grants:         []ExceptionGrantInput{{UserID: int64(member.UserID), Action: "clients_delete_v1"}},
		Confirmed:      true,
	}, identity.AuditContext{RequestID: "exceptions-grant"})
	if err != nil {
		t.Fatalf("%s grant member action: %v", name, err)
	}
	if granted.Revision != 3 || len(granted.Grants) != 1 || !granted.Grants[0].Active {
		t.Fatalf("%s granted view = %+v", name, granted)
	}
	firstDecision, err := f.service.ExceptionFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member, "clients_delete_v1")
	if err != nil || !firstDecision.Allowed || firstDecision.GrantVersion == "" || firstDecision.CatalogVersion != workspacetools.UnrestrictedCatalogVersion {
		t.Fatalf("%s granted decision = %+v, %v", name, firstDecision, err)
	}
	if decision, err := f.service.ExceptionFor(ctx, f.boot.WorkspaceID, otherMember.UserID, identity.Member, "clients_delete_v1"); err != nil || decision.Allowed || decision.Reason != "not_granted" {
		t.Fatalf("%s ungranted member decision = %+v, %v", name, decision, err)
	}
	if decision, err := f.service.ExceptionFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member, "clients_update_v1"); err != nil || decision.Allowed || decision.Reason != "not_enabled" {
		t.Fatalf("%s non-enabled action decision = %+v, %v", name, decision, err)
	}
	if decision, err := f.service.ExceptionFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Viewer, "clients_delete_v1"); err != nil || decision.Allowed || decision.Reason != "mode_not_allowed" {
		t.Fatalf("%s demoted role decision = %+v, %v", name, decision, err)
	}
	otherWorkspace, err := f.service.auth.CreateWorkspace(ctx, f.owner, identity.WorkspaceCreateInput{Name: "Beta"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if decision, err := f.service.ExceptionFor(ctx, otherWorkspace, member.UserID, identity.Member, "clients_delete_v1"); err != nil || decision.Allowed || decision.Reason != "not_enabled" {
		t.Fatalf("%s cross-workspace decision = %+v, %v", name, decision, err)
	}

	// Activation cannot be self-enabled by workspace state or payloads.
	view, err = f.service.Exceptions(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Actions) != 2 {
		t.Fatalf("%s catalog count changed", name)
	}
	for _, action := range view.Actions {
		if action.Action == "clients_update_v1" && (action.Enabled || action.Activation != workspacetools.ActivationApproved) {
			t.Fatalf("%s ordinary action state = %+v", name, action)
		}
	}
	if _, err := f.db.Exec(f.service.bind(`UPDATE ai_unrestricted_exception_settings SET revision = revision WHERE workspace_id = ?`), f.boot.WorkspaceID); err != nil {
		t.Fatal(err)
	}

	// Audit records exist for enablement, grant and summary update.
	var enabledAudit, grantAudit int
	if err := f.db.QueryRow(f.service.bind(`SELECT COUNT(*) FROM audit_events WHERE workspace_id = ? AND event_type = 'assistant.exception.workspace_enabled'`), f.boot.WorkspaceID).Scan(&enabledAudit); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow(f.service.bind(`SELECT COUNT(*) FROM audit_events WHERE workspace_id = ? AND event_type = 'assistant.exception.granted'`), f.boot.WorkspaceID).Scan(&grantAudit); err != nil {
		t.Fatal(err)
	}
	if enabledAudit < 1 || grantAudit < 1 {
		t.Fatalf("%s audit counts enabled=%d granted=%d", name, enabledAudit, grantAudit)
	}

	// Audit failure rolls back the revocation in the same transaction.
	if f.service.driver == config.SQLite {
		if _, err := f.db.Exec(`CREATE TRIGGER fail_exception_audit BEFORE INSERT ON audit_events WHEN NEW.event_type = 'assistant.exception.revoked' BEGIN SELECT RAISE(ABORT, 'audit failure'); END`); err != nil {
			t.Fatal(err)
		}
		_, err := f.service.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, SaveExceptionsInput{
			Revision: 3, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
			EnabledActions: []string{"clients_delete_v1"},
			Confirmed:      true,
		}, identity.AuditContext{})
		if err == nil {
			t.Fatalf("%s audit failure save succeeded", name)
		}
		if _, err := f.db.Exec(`DROP TRIGGER fail_exception_audit`); err != nil {
			t.Fatal(err)
		}
		afterFailure, err := f.service.Exceptions(ctx, f.owner, f.boot.WorkspaceID)
		if err != nil {
			t.Fatal(err)
		}
		if afterFailure.Revision != 3 || len(afterFailure.Grants) != 1 || !afterFailure.Grants[0].Active {
			t.Fatalf("%s audit failure did not roll back: %+v", name, afterFailure)
		}
	}

	// Revocation denies immediately; restoring creates a new grant version so an
	// older queued proposal can never revive with matching identity.
	revoked, err := f.service.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: 3, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{"clients_delete_v1"}, Confirmed: true,
	}, identity.AuditContext{RequestID: "exceptions-revoke"})
	if err != nil || revoked.Revision != 4 || len(revoked.Grants) != 0 {
		t.Fatalf("%s revoke view = %+v, %v", name, revoked, err)
	}
	if decision, err := f.service.ExceptionFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member, "clients_delete_v1"); err != nil || decision.Allowed || decision.Reason != "not_granted" {
		t.Fatalf("%s revoked decision = %+v, %v", name, decision, err)
	}
	regranted, err := f.service.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: 4, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{"clients_delete_v1"},
		Grants:         []ExceptionGrantInput{{UserID: int64(member.UserID), Action: "clients_delete_v1"}},
		Confirmed:      true,
	}, identity.AuditContext{RequestID: "exceptions-regrant"})
	if err != nil {
		t.Fatalf("%s regrant: %v", name, err)
	}
	secondDecision, err := f.service.ExceptionFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member, "clients_delete_v1")
	if err != nil || !secondDecision.Allowed || secondDecision.GrantVersion == firstDecision.GrantVersion {
		t.Fatalf("%s restored decision = %+v, first=%+v, %v", name, secondDecision, firstDecision, err)
	}

	// Stale stored catalog versions are denied until reloaded and saved.
	if _, err := f.db.Exec(f.service.bind(`UPDATE ai_unrestricted_action_enablements SET catalog_version = 'old' WHERE workspace_id = ? AND action_name = ?`), f.boot.WorkspaceID, "clients_delete_v1"); err != nil {
		t.Fatal(err)
	}
	if decision, err := f.service.ExceptionFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member, "clients_delete_v1"); err != nil || decision.Allowed || decision.Reason != "catalog_stale" {
		t.Fatalf("%s stale enablement decision = %+v, %v", name, decision, err)
	}
	view, err = f.service.Exceptions(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range view.Actions {
		if action.Action == "clients_delete_v1" && (!action.Stale || action.Enabled) {
			t.Fatalf("%s stale action view = %+v", name, action)
		}
	}
	// Saving again with the current catalog version clears stale rows.
	if _, err := f.service.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: regranted.Revision, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{"clients_delete_v1"},
		Grants:         []ExceptionGrantInput{{UserID: int64(member.UserID), Action: "clients_delete_v1"}},
		Confirmed:      true,
	}, identity.AuditContext{}); err != nil {
		t.Fatalf("%s refresh stale catalog: %v", name, err)
	}
	freshDecision, err := f.service.ExceptionFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member, "clients_delete_v1")
	if err != nil || !freshDecision.Allowed {
		t.Fatalf("%s refreshed decision = %+v, %v", name, freshDecision, err)
	}

	// Closing activation in server code denies previously granted work.
	f.service.SetUnrestrictedCatalogFixture(false)
	if decision, err := f.service.ExceptionFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member, "clients_delete_v1"); err != nil || decision.Allowed || decision.Reason != "pending_security_review" {
		t.Fatalf("%s closed activation decision = %+v, %v", name, decision, err)
	}
	f.service.SetUnrestrictedCatalogFixture(true)

	// Disabling the workspace action denies every member grant.
	disabled, err := f.service.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, SaveExceptionsInput{
		Revision: regranted.Revision + 1, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{}, Confirmed: true,
	}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("%s disable action: %v", name, err)
	}
	if len(disabled.Grants) != 0 {
		t.Fatalf("%s disabled still has grants: %+v", name, disabled.Grants)
	}
	if decision, err := f.service.ExceptionFor(ctx, f.boot.WorkspaceID, member.UserID, identity.Member, "clients_delete_v1"); err != nil || decision.Allowed || decision.Reason != "not_enabled" {
		t.Fatalf("%s disabled action decision = %+v, %v", name, decision, err)
	}
	var metadata string
	if err := f.db.QueryRow(f.service.bind(`SELECT metadata FROM audit_events WHERE workspace_id = ? AND event_type = 'assistant.exception.revoked' ORDER BY id DESC LIMIT 1`), f.boot.WorkspaceID).Scan(&metadata); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(metadata, `"action":"clients_delete_v1"`) || !strings.Contains(metadata, `"grantVersion"`) {
		t.Fatalf("%s revocation audit = %s", name, metadata)
	}
}
