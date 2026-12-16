package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func exceptionCandidateTool(name string, state *string, executes *int32) workspacetools.Tool {
	return testWriteTool(name, identity.WorkspaceRead, state, executes, func(tool *workspacetools.Tool) {
		tool.Title = "Delete approved record"
		tool.Classification = workspacetools.HighRiskAction(workspacetools.ActionCategoryDestructive)
		tool.AuditAction = "record.delete"
		tool.Recovery = "Restore from an operator-encrypted backup; no in-app undo."
		tool.ExceptionCandidate = true
	})
}

func enableExceptionForMember(t *testing.T, f *fixture, member identity.Principal, action string, grant bool) workspaceai.ExceptionsView {
	t.Helper()
	ctx := context.Background()
	current, err := f.settings.Exceptions(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	input := workspaceai.SaveExceptionsInput{
		Revision: current.Revision, CatalogVersion: current.CatalogVersion,
		EnabledActions: []string{action}, Confirmed: true,
	}
	if grant {
		input.Grants = []workspaceai.ExceptionGrantInput{{UserID: int64(member.UserID), Action: action}}
	}
	view, err := f.settings.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, input, identity.AuditContext{RequestID: "test-exceptions"})
	if err != nil {
		t.Fatalf("save exceptions: %v", err)
	}
	return view
}

func revokeExceptionForMember(t *testing.T, f *fixture, action string, revision int64) {
	t.Helper()
	if _, err := f.settings.SaveExceptions(context.Background(), f.owner, f.boot.WorkspaceID, workspaceai.SaveExceptionsInput{
		Revision: revision, CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		EnabledActions: []string{action}, Confirmed: true,
	}, identity.AuditContext{RequestID: "test-exception-revoke"}); err != nil {
		t.Errorf("revoke exception: %v", err)
	}
}

func TestUnrestrictedExceptionExecutionAutoParityAndScope(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	member, memberSession := grantMemberUnrestrictedRole(t, f)
	state := "1"
	var executes int32
	candidate := exceptionCandidateTool("transactions_void_v1", &state, &executes)
	nonDelegable := testWriteTool("credentials_rotate_v1", identity.WorkspaceRead, &state, &executes, func(tool *workspacetools.Tool) {
		tool.Classification = workspacetools.HighRiskAction(workspacetools.ActionCategoryCredentials)
		tool.AuditAction = "credentials.rotate"
		tool.Recovery = "Restore from backup."
		tool.NonDelegable = true
	})
	f.service.RegisterTools(candidate, nonDelegable)
	f.settings.SetUnrestrictedCatalog(func() []workspacetools.Tool { return []workspacetools.Tool{candidate, nonDelegable} })
	f.settings.SetUnrestrictedCatalogFixture(true)

	catalog, err := f.settings.Exceptions(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Actions) != 1 || catalog.Actions[0].Action != candidate.Name || !catalog.Actions[0].Candidate {
		t.Fatalf("exception catalog = %+v", catalog.Actions)
	}
	if _, err := f.settings.SaveExceptions(ctx, f.owner, f.boot.WorkspaceID, workspaceai.SaveExceptionsInput{
		Revision: 1, CatalogVersion: catalog.CatalogVersion,
		EnabledActions: []string{nonDelegable.Name}, Confirmed: true,
	}, identity.AuditContext{}); err == nil {
		t.Fatalf("non-delegable control was accepted into the exception catalog")
	}

	created, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Exceptions"})
	if err != nil {
		t.Fatal(err)
	}
	convKey, _ := ParseConversationID(created.ID)
	activateUnrestrictedConversation(t, f, member, memberSession, convKey)
	args := json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`)

	// Enabled at workspace level only: no member grant, so mandatory approval remains.
	enableExceptionForMember(t, f, member, candidate.Name, false)
	contextBeforeGrant, err := f.service.Context(ctx, member, memberSession, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(contextBeforeGrant.ExceptionScope) != 0 {
		t.Fatalf("scope before grant = %+v", contextBeforeGrant.ExceptionScope)
	}
	if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, convKey, SendInput{Content: "Delete without grant", ClientRequestID: "exception-no-grant"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	req := f.dispatcher.last()
	begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-ungranted", candidate.Name, args)
	if err != nil || begin.Status != ToolStatusAwaitingApproval {
		t.Fatalf("ungranted exception begin = %+v, %v", begin, err)
	}
	if atomic.LoadInt32(&executes) != 0 {
		t.Fatalf("ungranted exception executed")
	}
	view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
	if err != nil || len(view.Approvals) != 1 || view.Approvals[0].ExceptionUsed {
		t.Fatalf("ungranted approval = %+v, %v", view.Approvals, err)
	}
	if _, err := f.service.DecideApproval(ctx, member, memberSession, f.boot.WorkspaceID, convKey, approvalKey(t, view.Approvals[0]), ApprovalDecisionReject, identity.AuditContext{}); err != nil {
		t.Fatalf("reject approval: %v", err)
	}

	// Named grant enables only that member and action, and only in active Unrestricted.
	enableExceptionForMember(t, f, member, candidate.Name, true)
	contextAfterGrant, err := f.service.Context(ctx, member, memberSession, f.boot.WorkspaceID)
	if err != nil || len(contextAfterGrant.ExceptionScope) != 1 || contextAfterGrant.ExceptionScope[0].Action != candidate.Name {
		t.Fatalf("scope after grant = %+v, %v", contextAfterGrant.ExceptionScope, err)
	}
	if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, convKey, SendInput{Content: "Delete with grant", ClientRequestID: "exception-granted"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	req = f.dispatcher.last()
	executed, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-granted", candidate.Name, args)
	if err != nil || executed.Status != ToolStatusCompleted {
		t.Fatalf("granted exception begin = %+v, %v", executed, err)
	}
	if atomic.LoadInt32(&executes) != 1 {
		t.Fatalf("granted exception executes = %d, want 1", executes)
	}
	replay, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-granted", candidate.Name, args)
	if err != nil || replay.Status != ToolStatusCompleted || atomic.LoadInt32(&executes) != 1 {
		t.Fatalf("replayed exception = %+v executes=%d err=%v", replay, executes, err)
	}
	view, err = f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
	if err != nil || len(view.Approvals) != 2 {
		t.Fatalf("exception approvals = %+v, %v", view.Approvals, err)
	}
	last := view.Approvals[len(view.Approvals)-1]
	if last.Decision != ApprovalDecisionAuto || !last.ExceptionUsed || last.ExceptionCatalogVersion != workspacetools.UnrestrictedCatalogVersion || last.Status != ApprovalStatusCompleted {
		t.Fatalf("exception approval = %+v", last)
	}
	var useAudit string
	if err := f.db.QueryRow(`SELECT metadata FROM audit_events WHERE workspace_id = ? AND event_type = 'assistant.exception.used' ORDER BY id DESC LIMIT 1`, f.boot.WorkspaceID).Scan(&useAudit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(useAudit, `"exceptionUsed":true`) || !strings.Contains(useAudit, `"exceptionCatalogVersion":"`+workspacetools.UnrestrictedCatalogVersion+`"`) {
		t.Fatalf("exception use audit = %s", useAudit)
	}
	if err := f.service.WorkerComplete(ctx, delegationRequest(req, OperationRunComplete), "done"); err != nil {
		t.Fatal(err)
	}

	// Auto mode never inherits an Unrestricted exception.
	if _, err := f.service.SetConversationMode(ctx, member, memberSession, f.boot.WorkspaceID, convKey, ConversationModeInput{
		Mode: ModeAuto, Confirmed: true,
	}, identity.AuditContext{}); err != nil {
		t.Fatalf("switch to Auto: %v", err)
	}
	if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, convKey, SendInput{Content: "Delete in Auto", ClientRequestID: "exception-auto"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	req = f.dispatcher.last()
	autoBegin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-auto", candidate.Name, args)
	if err != nil || autoBegin.Status != ToolStatusAwaitingApproval {
		t.Fatalf("Auto exception begin = %+v, %v", autoBegin, err)
	}
	if atomic.LoadInt32(&executes) != 1 {
		t.Fatalf("Auto mode used Unrestricted exception: executes=%d", executes)
	}
}

func TestUnrestrictedExceptionDispatchRecheckRevocationAndStaleCatalog(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(t *testing.T, f *fixture, rev int64, action string)
		reason string
	}{
		{
			name: "revoked grant",
			mutate: func(t *testing.T, f *fixture, rev int64, action string) {
				revokeExceptionForMember(t, f, action, rev)
			},
			reason: "revoked",
		},
		{
			name: "stale catalog",
			mutate: func(t *testing.T, f *fixture, rev int64, action string) {
				if _, err := f.db.Exec(`UPDATE ai_unrestricted_action_enablements SET catalog_version = 'old' WHERE workspace_id = ? AND action_name = ?`, f.boot.WorkspaceID, action); err != nil {
					t.Errorf("stale enablement: %v", err)
				}
			},
			reason: "catalog_stale",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			f := newFixture(t)
			member, memberSession := grantMemberUnrestrictedRole(t, f)
			state := "1"
			var executes int32
			base := exceptionCandidateTool("transactions_void_v1", &state, &executes)
			var proposeCalls int32
			var exceptionRevision int64 = 2
			base.Propose = func(callCtx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, arguments json.RawMessage) (workspacetools.Proposal, error) {
				call := atomic.AddInt32(&proposeCalls, 1)
				if call == 2 {
					tc.mutate(t, f, exceptionRevision, base.Name)
				}
				return workspacetools.Proposal{
					TargetType: "record", TargetKey: 7,
					TargetSummary:       "Record r1 (version 1)",
					Consequences:        "Deletes record r1.",
					PreconditionHash:    "state:1",
					PreconditionSummary: "Record state 1.",
				}, nil
			}
			f.service.RegisterTools(base)
			f.settings.SetUnrestrictedCatalog(func() []workspacetools.Tool { return []workspacetools.Tool{base} })
			f.settings.SetUnrestrictedCatalogFixture(true)
			created, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Dispatch recheck"})
			if err != nil {
				t.Fatal(err)
			}
			convKey, _ := ParseConversationID(created.ID)
			activateUnrestrictedConversation(t, f, member, memberSession, convKey)
			savedExceptions := enableExceptionForMember(t, f, member, base.Name, true)
			exceptionRevision = savedExceptions.Revision
			if _, err := f.service.SendMessage(ctx, member, memberSession, f.boot.WorkspaceID, convKey, SendInput{Content: "Delete after change", ClientRequestID: "exception-dispatch-" + strings.ReplaceAll(tc.name, " ", "-")}, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
			req := f.dispatcher.last()
			result, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-recheck", base.Name, json.RawMessage(`{"recordId":"r1","version":1,"value":"new"}`))
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != ToolStatusFailed || result.ErrorCode != tc.reason {
				t.Fatalf("dispatch recheck result = %+v, want failed %s", result, tc.reason)
			}
			if atomic.LoadInt32(&executes) != 0 {
				t.Fatalf("changed exception executed: %d", executes)
			}
			view, err := f.service.GetConversation(ctx, member, f.boot.WorkspaceID, convKey)
			if err != nil || len(view.Approvals) != 1 {
				t.Fatalf("approvals = %+v, %v", view.Approvals, err)
			}
			if view.Approvals[0].Status != ApprovalStatusCanceled || view.Approvals[0].ErrorCode != tc.reason {
				t.Fatalf("approval after recheck = %+v", view.Approvals[0])
			}
			// Restoring the grant does not revive canceled work.
			if tc.reason == "revoked" {
				enableExceptionForMember(t, f, member, base.Name, true)
			} else {
				if _, err := f.db.Exec(`UPDATE ai_unrestricted_action_enablements SET catalog_version = ? WHERE workspace_id = ? AND action_name = ?`, workspacetools.UnrestrictedCatalogVersion, f.boot.WorkspaceID, base.Name); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := f.service.DecideApproval(ctx, member, memberSession, f.boot.WorkspaceID, convKey, approvalKey(t, view.Approvals[0]), ApprovalDecisionApprove, identity.AuditContext{}); err != nil && !errors.Is(err, ErrApprovalNotPending) && !errors.Is(err, ErrRunNotActive) {
				t.Fatalf("approving canceled exception proposal: %v", err)
			}
			if atomic.LoadInt32(&executes) != 0 {
				t.Fatalf("restored exception revived work: %d", executes)
			}
		})
	}
}
