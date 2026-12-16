package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

func completeActiveRun(t *testing.T, f *fixture) {
	t.Helper()
	req := f.dispatcher.last()
	settleRunBudget(t, f, req)
	if err := f.service.WorkerComplete(context.Background(), delegationRequest(req, OperationRunComplete), "done"); err != nil {
		t.Fatalf("complete run: %v", err)
	}
}

func auditCount(t *testing.T, f *fixture, eventType string) int {
	t.Helper()
	var count int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE workspace_id = ? AND event_type = ?`, f.boot.WorkspaceID, eventType).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestConversationListSearchPaginationAndAuthorPrivacy(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	titles := []string{"Alpha plan", "Beta report", "Alpha follow-up", "100% match_test", "Gamma"}
	ids := make([]string, 0, len(titles))
	for _, title := range titles {
		created, err := f.service.CreateConversation(ctx, f.owner, f.session, f.boot.WorkspaceID, CreateConversationInput{Title: title})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, created.ID)
	}
	list, err := f.service.ListConversations(ctx, f.owner, f.boot.WorkspaceID, ListConversationsInput{Limit: 2, Page: 1})
	if err != nil || list.Total != 5 || list.Page != 1 || list.Limit != 2 || len(list.Conversations) != 2 {
		t.Fatalf("page 1 = %+v, %v", list, err)
	}
	page3, err := f.service.ListConversations(ctx, f.owner, f.boot.WorkspaceID, ListConversationsInput{Limit: 2, Page: 3})
	if err != nil || len(page3.Conversations) != 1 || page3.Conversations[0].Title != titles[0] {
		t.Fatalf("page 3 = %+v, %v", page3, err)
	}
	search, err := f.service.ListConversations(ctx, f.owner, f.boot.WorkspaceID, ListConversationsInput{Search: "ALPHA"})
	if err != nil || search.Total != 2 || len(search.Conversations) != 2 {
		t.Fatalf("search = %+v, %v", search, err)
	}
	percent, err := f.service.ListConversations(ctx, f.owner, f.boot.WorkspaceID, ListConversationsInput{Search: "100%"})
	if err != nil || percent.Total != 1 || percent.Conversations[0].Title != "100% match_test" {
		t.Fatalf("percent search = %+v, %v", percent, err)
	}
	underscore, err := f.service.ListConversations(ctx, f.owner, f.boot.WorkspaceID, ListConversationsInput{Search: "_"})
	if err != nil || underscore.Total != 1 {
		t.Fatalf("underscore search = %+v, %v", underscore, err)
	}
	if _, err := f.service.ListConversations(ctx, f.owner, f.boot.WorkspaceID, ListConversationsInput{Search: strings.Repeat("a", 201)}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("long search err = %v", err)
	}
	if _, err := f.service.ListConversations(ctx, f.owner, f.boot.WorkspaceID, ListConversationsInput{Page: maxListPage + 1}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("large page err = %v", err)
	}

	// A workspace owner who is not the author gets no content access.
	member, memberSession := addAssistantMember(t, f, "author@example.com", identity.Member)
	updateWorkspacePolicy(t, f, func(input *workspaceai.SaveInput) {
		for i := range input.RoleGrants {
			if input.RoleGrants[i].Role == identity.Member {
				input.RoleGrants[i].Granted = true
			}
		}
	})
	created, err := f.service.CreateConversation(ctx, member, memberSession, f.boot.WorkspaceID, CreateConversationInput{Title: "Member private"})
	if err != nil {
		t.Fatal(err)
	}
	convKey, _ := ParseConversationID(created.ID)
	if _, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convKey); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("owner read of member conversation err = %v", err)
	}
	ownerList, err := f.service.ListConversations(ctx, f.owner, f.boot.WorkspaceID, ListConversationsInput{Search: "Member private"})
	if err != nil || ownerList.Total != 0 || len(ownerList.Conversations) != 0 {
		t.Fatalf("owner list leaked member conversation: %+v, %v", ownerList, err)
	}
	if _, err := f.service.RenameConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, RenameConversationInput{Title: "Hijacked"}, identity.AuditContext{}); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("owner rename err = %v", err)
	}
	if _, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{}); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("owner delete err = %v", err)
	}
	memberList, err := f.service.ListConversations(ctx, member, f.boot.WorkspaceID, ListConversationsInput{Search: "Member private"})
	if err != nil || memberList.Total != 1 || memberList.Conversations[0].ID != created.ID {
		t.Fatalf("member list = %+v, %v", memberList, err)
	}
	_ = ids
}

func TestRenameConversationValidatesAndAuditsWithoutContent(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	active, err := f.service.CreateConversation(ctx, f.owner, f.session, f.boot.WorkspaceID, CreateConversationInput{Title: "Old title"})
	if err != nil {
		t.Fatal(err)
	}
	convKey, _ := ParseConversationID(active.ID)
	renamed, err := f.service.RenameConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, RenameConversationInput{Title: "  New title  "}, identity.AuditContext{RequestID: "rename-1"})
	if err != nil || renamed.Title != "New title" || renamed.DeletionState != DeletionStateActive {
		t.Fatalf("rename = %+v, %v", renamed, err)
	}
	view, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convKey)
	if err != nil || view.Conversation.Title != "New title" {
		t.Fatalf("persisted title = %+v, %v", view, err)
	}
	if view.Messages == nil {
		t.Fatal("empty conversation messages must serialize as an array")
	}
	for _, invalid := range []string{"", "   ", strings.Repeat("a", 81), "line\nbreak"} {
		_, err := f.service.RenameConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, RenameConversationInput{Title: invalid}, identity.AuditContext{})
		var invalidErr *InvalidError
		if !errors.As(err, &invalidErr) || invalidErr.Fields["title"] == "" {
			t.Fatalf("invalid title %q err = %v", invalid, err)
		}
	}
	var metadata string
	if err := f.db.QueryRow(`SELECT metadata FROM audit_events WHERE workspace_id = ? AND event_type = 'assistant.conversation.renamed'`, f.boot.WorkspaceID).Scan(&metadata); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(metadata, "New title") || strings.Contains(metadata, "Old title") {
		t.Fatalf("audit metadata leaked title: %s", metadata)
	}
}

func TestDeleteInactivePurgesContentPreservesAuditAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	created, err := f.service.CreateConversation(ctx, f.owner, f.session, f.boot.WorkspaceID, CreateConversationInput{Title: "Disposable"})
	if err != nil {
		t.Fatal(err)
	}
	convKey, _ := ParseConversationID(created.ID)
	if _, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, convKey, SendInput{Content: "Remember this", ClientRequestID: "del-1"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	completeActiveRun(t, f)
	startedAudit := auditCount(t, f, "assistant.run.started")
	deletion, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{RequestID: "delete-1"})
	if err != nil || deletion.DeletionState != DeletionStateDeleted || deletion.ReconciliationRequired {
		t.Fatalf("delete = %+v, %v", deletion, err)
	}
	for _, table := range []string{"ai_messages", "ai_runs", "ai_run_events", "ai_run_delegations", "ai_tool_calls", "ai_action_approvals"} {
		var count int
		if err := f.db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE workspace_id = ? AND conversation_id = ?`, f.boot.WorkspaceID, convKey).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s rows after delete = %d, %v", table, count, err)
		}
	}
	var title, deletionState string
	if err := f.db.QueryRow(`SELECT title, deletion_state FROM ai_conversations WHERE id = ?`, convKey).Scan(&title, &deletionState); err != nil || title != "" || deletionState != DeletionStateDeleted {
		t.Fatalf("tombstone = %q %q, %v", title, deletionState, err)
	}
	if auditCount(t, f, "assistant.run.started") != startedAudit {
		t.Fatal("independent audit events were deleted")
	}
	if auditCount(t, f, "assistant.conversation.deleted") != 1 {
		t.Fatalf("delete audit count = %d", auditCount(t, f, "assistant.conversation.deleted"))
	}
	if _, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convKey); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("get after delete err = %v", err)
	}
	if _, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, convKey, SendInput{Content: "Revive", ClientRequestID: "del-2"}, identity.AuditContext{}); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("send after delete err = %v", err)
	}
	if _, err := f.service.RenameConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, RenameConversationInput{Title: "Revive"}, identity.AuditContext{}); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("rename after delete err = %v", err)
	}
	if _, err := f.service.EventsAfter(ctx, f.owner, f.boot.WorkspaceID, convKey, 0); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("events after delete err = %v", err)
	}
	list, err := f.service.ListConversations(ctx, f.owner, f.boot.WorkspaceID, ListConversationsInput{})
	if err != nil || len(list.Conversations) != 0 || list.Total != 0 {
		t.Fatalf("list after delete = %+v, %v", list, err)
	}
	again, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{RequestID: "delete-2"})
	if err != nil || again.DeletionState != DeletionStateDeleted || auditCount(t, f, "assistant.conversation.deleted") != 1 {
		t.Fatalf("retry delete = %+v, %v audits=%d", again, err, auditCount(t, f, "assistant.conversation.deleted"))
	}
}

func TestDeleteActiveWaitsForCancellationAndShowsPendingUntilReconciled(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Active work", ClientRequestID: "active-del-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	convKey, _ := ParseConversationID(view.Conversation.ID)
	req := f.dispatcher.last()
	f.dispatcher.cancelErr = errors.New("worker unavailable")
	pending, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{RequestID: "active-delete-1"})
	if err != nil || pending.DeletionState != DeletionStatePending || !pending.ReconciliationRequired || pending.ActiveRunID == "" {
		t.Fatalf("pending delete = %+v, %v", pending, err)
	}
	if len(f.dispatcher.cancels) != 1 {
		t.Fatalf("cancel requests = %v", f.dispatcher.cancels)
	}
	if err := f.service.WorkerAppendText(ctx, delegationRequest(req, OperationRunEmit), "more"); !errors.Is(err, ErrDelegationInvalid) && !errors.Is(err, ErrRunNotActive) {
		t.Fatalf("worker append after delete request err = %v", err)
	}
	if _, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, convKey); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("pending conversation get err = %v", err)
	}
	if _, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, convKey, SendInput{Content: "Revive"}, identity.AuditContext{}); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("pending conversation send err = %v", err)
	}
	if _, err := f.service.RenameConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, RenameConversationInput{Title: "Revive"}, identity.AuditContext{}); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("pending conversation rename err = %v", err)
	}
	list, err := f.service.ListConversations(ctx, f.owner, f.boot.WorkspaceID, ListConversationsInput{})
	if err != nil || list.Total != 1 || list.Conversations[0].DeletionState != DeletionStatePending || list.Conversations[0].Title != "" || list.Conversations[0].Model != "" || list.Conversations[0].ReasoningLevel != "" {
		t.Fatalf("pending list = %+v, %v", list, err)
	}
	searched, err := f.service.ListConversations(ctx, f.owner, f.boot.WorkspaceID, ListConversationsInput{Search: "Active work"})
	if err != nil || searched.Total != 0 || len(searched.Conversations) != 0 {
		t.Fatalf("pending search disclosed title = %+v, %v", searched, err)
	}
	var status, errorCode string
	var runs int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_runs WHERE conversation_id = ?`, convKey).Scan(&runs); err != nil || runs != 1 {
		t.Fatalf("pending run count = %d, %v", runs, err)
	}
	if err := f.db.QueryRow(`SELECT status, error_code FROM ai_runs WHERE conversation_id = ?`, convKey).Scan(&status, &errorCode); err != nil || status != RunStatusStopped || errorCode != "deleted_by_user" {
		t.Fatalf("pending run = %q %q, %v", status, errorCode, err)
	}
	if auditCount(t, f, "assistant.conversation.deleted") != 1 {
		t.Fatalf("pending audit count = %d", auditCount(t, f, "assistant.conversation.deleted"))
	}
	stillPending, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{})
	if err != nil || stillPending.DeletionState != DeletionStatePending || auditCount(t, f, "assistant.conversation.deleted") != 1 {
		t.Fatalf("retry pending = %+v, %v audits=%d", stillPending, err, auditCount(t, f, "assistant.conversation.deleted"))
	}
	f.dispatcher.cancelErr = nil
	f.oneNow()
	settleRunBudget(t, f, req)
	finalized, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{RequestID: "active-delete-2"})
	if err != nil || finalized.DeletionState != DeletionStateDeleted || finalized.ReconciliationRequired {
		t.Fatalf("finalized delete = %+v, %v", finalized, err)
	}
	var messages int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_messages WHERE conversation_id = ?`, convKey).Scan(&messages); err != nil || messages != 0 {
		t.Fatalf("messages after finalize = %d, %v", messages, err)
	}
	if auditCount(t, f, "assistant.conversation.deleted") != 2 {
		t.Fatalf("reconciled audit count = %d", auditCount(t, f, "assistant.conversation.deleted"))
	}
	if _, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{}); err != nil || auditCount(t, f, "assistant.conversation.deleted") != 2 {
		t.Fatalf("final retry err = %v audits=%d", err, auditCount(t, f, "assistant.conversation.deleted"))
	}
}

func TestDeleteUnknownOutcomeStaysPendingWithoutDuplicateEffects(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Ambiguous", ClientRequestID: "unknown-del-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	convKey, _ := ParseConversationID(view.Conversation.ID)
	req := f.dispatcher.last()
	if err := f.service.WorkerFail(ctx, delegationRequest(req, OperationRunFail), "provider_outcome_unknown", true); err != nil {
		t.Fatal(err)
	}
	pending, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{})
	if err != nil || pending.DeletionState != DeletionStatePending || !pending.ReconciliationRequired {
		t.Fatalf("unknown outcome delete = %+v, %v", pending, err)
	}
	var messages int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_messages WHERE conversation_id = ?`, convKey).Scan(&messages); err != nil || messages != 2 {
		t.Fatalf("unknown outcome content removed early: %d, %v", messages, err)
	}
	cancels := len(f.dispatcher.cancels)
	again, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{})
	if err != nil || again.DeletionState != DeletionStatePending || len(f.dispatcher.cancels) != cancels {
		t.Fatalf("unknown retry = %+v, %v cancels=%v", again, err, f.dispatcher.cancels)
	}
	if auditCount(t, f, "assistant.conversation.deleted") != 1 {
		t.Fatalf("unknown pending audit count = %d", auditCount(t, f, "assistant.conversation.deleted"))
	}
}

func TestConcurrentConversationsRemainDistinctAndWorkspaceIsolation(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	first, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "First run", ClientRequestID: "concurrent-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Second run", ClientRequestID: "concurrent-2"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if f.dispatcher.count() != 2 || first.Run.ID == second.Run.ID || first.Conversation.ID == second.Conversation.ID {
		t.Fatalf("runs not distinct: %d %+v %+v", f.dispatcher.count(), first.Run, second.Run)
	}
	firstKey, _ := ParseConversationID(first.Conversation.ID)
	secondKey, _ := ParseConversationID(second.Conversation.ID)
	reopened, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, firstKey)
	if err != nil || reopened.Run.ID != first.Run.ID || f.dispatcher.count() != 2 {
		t.Fatalf("reopen first = %+v, %v", reopened, err)
	}
	if _, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, firstKey, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	other, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, secondKey)
	if err != nil || other.Run.ID != second.Run.ID || other.Run.Status != RunStatusConnecting {
		t.Fatalf("second conversation affected = %+v, %v", other, err)
	}
	if f.dispatcher.count() != 2 {
		t.Fatalf("duplicate dispatch count = %d", f.dispatcher.count())
	}

	var otherWorkspace int64
	if err := f.db.QueryRow(`INSERT INTO workspaces (name, locale, created_at) VALUES (?, ?, ?) RETURNING id`, "Beta", "en", stamp(f.now)).Scan(&otherWorkspace); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, otherWorkspace, f.boot.UserID, identity.Owner, stamp(f.now)); err != nil {
		t.Fatal(err)
	}
	beta := identity.WorkspaceID(otherWorkspace)
	betaPrincipal, err := f.auth.Authorize(ctx, f.boot.UserID, beta, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.GetConversation(ctx, betaPrincipal, beta, secondKey); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("cross-workspace get err = %v", err)
	}
	if list, err := f.service.ListConversations(ctx, betaPrincipal, beta, ListConversationsInput{}); err != nil || list.Total != 0 {
		t.Fatalf("cross-workspace list = %+v, %v", list, err)
	}
	if _, err := f.service.RenameConversation(ctx, betaPrincipal, beta, secondKey, RenameConversationInput{Title: "Cross"}, identity.AuditContext{}); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("cross-workspace rename err = %v", err)
	}
	if _, err := f.service.DeleteConversation(ctx, betaPrincipal, beta, secondKey, identity.AuditContext{}); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("cross-workspace delete err = %v", err)
	}
}

// oneNow advances the fixture clock to keep later timestamps distinct.
func (f *fixture) oneNow() { f.now = f.now.Add(time.Second) }
