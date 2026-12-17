package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestListAuditHistoryRejectsUnparseableActorRow(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, WorkspaceExport)

	if err := service.RecordAudit(ctx, AuditEvent{
		EventType: "test.corrupt", ActorUserID: owner.UserID, AuthMethod: "session",
		WorkspaceID: bootstrap.WorkspaceID, TargetType: "item", Action: "test.action",
		Outcome: "success", CreatedAt: service.now(),
	}); err != nil {
		t.Fatal(err)
	}
	// Actor keys are positive integers; a zero or negative stored key is corrupt.
	if _, err := db.ExecContext(ctx, `UPDATE audit_events SET actor_user_id = ? WHERE event_type = ?`, -1, "test.corrupt"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ListAuditHistory(ctx, owner, bootstrap.WorkspaceID); !errors.Is(err, ErrInvalidShortID) {
		t.Fatalf("corrupt actor history error = %v, want ErrInvalidShortID", err)
	}
}

func TestListAuditHistoryIsScopedBoundedAndRedacted(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, WorkspaceExport)

	for index := 0; index <= AuditHistoryLimit; index++ {
		if err := service.RecordAudit(ctx, AuditEvent{
			EventType:     fmt.Sprintf("test.%03d", index),
			ActorUserID:   owner.UserID,
			AuthMethod:    "session",
			WorkspaceID:   bootstrap.WorkspaceID,
			TargetType:    "item",
			TargetKey:     987654321,
			Action:        "test.action",
			Outcome:       "success",
			RequestID:     "request-secret",
			SourceAddress: "192.0.2.1",
			Metadata:      `{"invite_secret":"invitation-secret","signed_url":"https://example.test/signed"}`,
			CreatedAt:     service.now().Add(time.Duration(index) * time.Second),
		}); err != nil {
			t.Fatal(err)
		}
	}

	history, err := service.ListAuditHistory(ctx, owner, bootstrap.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != AuditHistoryLimit {
		t.Fatalf("history length = %d, want %d", len(history), AuditHistoryLimit)
	}
	if history[0].EventType != "test.100" || history[len(history)-1].EventType != "test.001" {
		t.Fatalf("history order = %q ... %q", history[0].EventType, history[len(history)-1].EventType)
	}
	if history[0].ActorUserID != owner.UserID || history[0].TargetType != "item" ||
		history[0].Action != "test.action" || history[0].Outcome != "success" {
		t.Fatalf("history entry = %+v", history[0])
	}
	rendered := fmt.Sprintf("%+v", history[0])
	for _, forbidden := range []string{"request-secret", "192.0.2.1", "invitation-secret", "signed_url"} {
		if strings.Contains(rendered, forbidden) {
			t.Fatalf("history projection contains redacted data %q: %s", forbidden, rendered)
		}
	}

	adminID := insertUser(t, service, db, "admin@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, adminID, Admin)
	fixtureGrantRole(t, db, bootstrap.WorkspaceID, adminID, "audit-export", WorkspaceExport)
	admin := mustAuthorize(t, service, adminID, bootstrap.WorkspaceID, WorkspaceExport)
	if _, err := service.ListAuditHistory(ctx, admin, bootstrap.WorkspaceID); err != nil {
		t.Fatalf("admin audit history error = %v", err)
	}

	viewerID := insertUser(t, service, db, "viewer@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, viewerID, Viewer)
	fixtureGrantRole(t, db, bootstrap.WorkspaceID, viewerID, "audit-reader", WorkspaceRead)
	viewer := mustAuthorize(t, service, viewerID, bootstrap.WorkspaceID, WorkspaceRead)
	if _, err := service.ListAuditHistory(ctx, viewer, bootstrap.WorkspaceID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer audit history error = %v", err)
	}

	wrongWorkspace := insertWorkspace(t, service, db, "Wrong")
	if _, err := service.ListAuditHistory(ctx, owner, wrongWorkspace); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-workspace audit history error = %v", err)
	}
}

func TestListAuditHistoryProjectsAssistantEntriesSafely(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, AuditRead)
	base := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	events := []AuditEvent{
		{
			EventType: "assistant.approval.proposed", ActorUserID: bootstrap.UserID, AuthMethod: "session",
			WorkspaceID: bootstrap.WorkspaceID, TargetType: "ai_approval", TargetKey: 1, Action: "clients_update_v1",
			Outcome: "pending", Metadata: `{"operation":"clients_update_v1","toolName":"clients_update_v1","targetType":"client","targetKey":7,"targetSummary":"Client Ada Lovelace (7)","mode":"require_approval","status":"pending","prompt":"PROMPT-BODY-SECRET","completion":"COMPLETION-BODY-SECRET","arguments":{"apiKey":"sk-argument-secret"},"apiKey":"sk-metadata-secret","conversationId":99,"runId":42,"callId":"call-secret","sourceAddress":"192.0.2.10"}`, CreatedAt: base,
		},
		{
			EventType: "assistant.approval.executed", ActorUserID: bootstrap.UserID, AuthMethod: "session",
			WorkspaceID: bootstrap.WorkspaceID, TargetType: "ai_approval", TargetKey: 2, Action: "transactions_update_v1",
			Outcome: "success", Metadata: `{"operation":"transactions_update_v1","toolName":"transactions_update_v1","targetSummary":"Transaction Synthetic description (out 1200 USD on 2026-12-16)","mode":"auto","decision":"approve","exceptionUsed":true,"prompt":"PROMPT-BODY-SECRET","completion":"COMPLETION-BODY-SECRET","arguments":"ARGUMENT-SECRET"}`, CreatedAt: base.Add(time.Minute),
		},
		{
			EventType: "assistant.approval.decided", ActorUserID: bootstrap.UserID, AuthMethod: "session",
			WorkspaceID: bootstrap.WorkspaceID, TargetType: "ai_approval", TargetKey: 3, Action: "clients_delete_v1",
			Outcome: "denied", Metadata: `{"operation":"clients_delete_v1","decision":"reject","mode":"require_approval","targetSummary":"Line one\nLine two\tend"}`, CreatedAt: base.Add(2 * time.Minute),
		},
		{
			EventType: "assistant.tool.executed", ActorUserID: bootstrap.UserID, AuthMethod: "session",
			WorkspaceID: bootstrap.WorkspaceID, TargetType: "ai_tool_call", TargetKey: 4, Action: "clients_list_v1",
			Outcome: "unknown", Metadata: `{"prompt":"PROMPT-BODY-SECRET"`, CreatedAt: base.Add(3 * time.Minute),
		},
		{
			EventType: "assistant.operation", ActorUserID: bootstrap.UserID, AuthMethod: "session",
			WorkspaceID: bootstrap.WorkspaceID, TargetType: "ai_run", TargetKey: 5, Action: "bad operation!",
			Outcome: "failed", Metadata: `{"operation":"bad operation!","targetSummary":123,"decision":"approve\ninjected","mode":"auto\ninjected","exceptionUsed":"yes","toolName":"also bad!"}`, CreatedAt: base.Add(4 * time.Minute),
		},
	}
	for _, event := range events {
		if err := service.RecordAudit(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	otherWorkspace := insertWorkspace(t, service, db, "Other")
	if err := service.RecordAudit(ctx, AuditEvent{
		EventType: "assistant.approval.proposed", ActorUserID: bootstrap.UserID, AuthMethod: "session",
		WorkspaceID: otherWorkspace, TargetType: "ai_approval", Action: "clients_update_v1", Outcome: "pending",
		Metadata: `{"operation":"clients_update_v1","targetSummary":"OTHER-WORKSPACE-SECRET"}`, CreatedAt: base.Add(10 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}

	history, err := service.ListAuditHistory(ctx, owner, bootstrap.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	byType := map[string]AuditHistoryEntry{}
	for _, entry := range history {
		byType[entry.EventType] = entry
	}
	proposed, ok := byType["assistant.approval.proposed"]
	if !ok || !proposed.AIAction || proposed.Operation != "clients_update_v1" || proposed.TargetLabel != "Client Ada Lovelace (7)" ||
		proposed.ApprovalDecision != "pending" || proposed.ActionMode != "require_approval" || proposed.ExceptionUsed {
		t.Fatalf("proposed AI entry = %+v", proposed)
	}
	executed, ok := byType["assistant.approval.executed"]
	if !ok || !executed.AIAction || executed.Operation != "transactions_update_v1" || executed.ApprovalDecision != "approved" ||
		executed.ActionMode != "auto" || !executed.ExceptionUsed || executed.Outcome != "success" ||
		!strings.Contains(executed.TargetLabel, "Transaction Synthetic description") {
		t.Fatalf("executed AI entry = %+v", executed)
	}
	decided, ok := byType["assistant.approval.decided"]
	if !ok || decided.ApprovalDecision != "rejected" || decided.ActionMode != "require_approval" || decided.TargetLabel != "Line one Line two end" || decided.Outcome != "denied" {
		t.Fatalf("decided AI entry = %+v", decided)
	}
	legacy, ok := byType["assistant.tool.executed"]
	if !ok || !legacy.AIAction || legacy.Operation != "clients_list_v1" || legacy.TargetLabel != "" ||
		legacy.ApprovalDecision != "" || legacy.ActionMode != "" || legacy.ExceptionUsed || legacy.Outcome != "unknown" {
		t.Fatalf("legacy AI entry = %+v", legacy)
	}
	rejected, ok := byType["assistant.operation"]
	if !ok || !rejected.AIAction || rejected.Operation != "" || rejected.TargetLabel != "" ||
		rejected.ApprovalDecision != "" || rejected.ActionMode != "" || rejected.ExceptionUsed || rejected.Outcome != "failed" {
		t.Fatalf("sanitized AI entry = %+v", rejected)
	}
	rendered := fmt.Sprintf("%+v", history)
	for _, forbidden := range []string{
		"PROMPT-BODY-SECRET", "COMPLETION-BODY-SECRET", "ARGUMENT-SECRET", "sk-argument-secret",
		"sk-metadata-secret", "call-secret", "192.0.2.10", "OTHER-WORKSPACE-SECRET",
	} {
		if strings.Contains(rendered, forbidden) {
			t.Fatalf("assistant audit history leaked %q: %s", forbidden, rendered)
		}
	}

	readerID := insertUser(t, service, db, "audit-ai-reader@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, readerID, Member)
	fixtureGrantRole(t, db, bootstrap.WorkspaceID, readerID, "audit-ai-reader", AuditRead)
	reader := mustAuthorize(t, service, readerID, bootstrap.WorkspaceID, AuditRead)
	readerHistory, err := service.ListAuditHistory(ctx, reader, bootstrap.WorkspaceID)
	if err != nil {
		t.Fatalf("audit-only reader denied: %v", err)
	}
	foundAI := false
	for _, entry := range readerHistory {
		if entry.AIAction {
			foundAI = true
		}
		if entry.ActorUserID != 0 {
			t.Fatalf("audit-only reader saw actor key: %+v", entry)
		}
	}
	if !foundAI {
		t.Fatal("audit-only reader did not receive assistant entries")
	}
}

func TestAuditMethodTargetRejectsUntrustedMetadata(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, WorkspaceExport)
	if err := service.RecordAudit(ctx, AuditEvent{
		EventType: "transactions.method.updated", ActorUserID: owner.UserID, AuthMethod: "session",
		WorkspaceID: bootstrap.WorkspaceID, TargetType: "transactions_method", Action: "transactions.method.updated",
		Outcome: "success", Metadata: `{"methodId":"method-secret","after":{"name":"private"}}`, CreatedAt: service.now(),
	}); err != nil {
		t.Fatal(err)
	}
	history, err := service.ListAuditHistory(ctx, owner, bootstrap.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range history {
		if entry.EventType == "transactions.method.updated" {
			found = true
			if entry.TargetLabel != "" {
				t.Fatalf("untrusted target exposed: %+v", entry)
			}
		}
	}
	if !found {
		t.Fatal("untrusted method audit event missing from history")
	}
}

func TestTransactionsAuditHistoryLabels(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	owner := mustAuthorize(t, service, bootstrap.UserID, bootstrap.WorkspaceID, WorkspaceExport)
	events := []AuditEvent{
		{EventType: "transactions.method.updated", TargetType: "transactions_method", Metadata: `{"methodId":"cash"}`},
		{EventType: "transactions.category.rename", TargetType: "transactions_category", Metadata: `{"before":"Old","after":"New"}`},
	}
	for _, event := range events {
		event.ActorUserID, event.WorkspaceID, event.AuthMethod = owner.UserID, bootstrap.WorkspaceID, "session"
		event.Action, event.Outcome, event.CreatedAt = event.EventType, "success", service.now()
		if err := service.RecordAudit(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	history, err := service.ListAuditHistory(ctx, owner, bootstrap.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, entry := range history {
		switch entry.EventType {
		case "transactions.method.updated":
			found[entry.EventType] = true
			if entry.TargetType != "transactions_method" || entry.TargetLabel != "cash" {
				t.Fatalf("method label: %+v", entry)
			}
		case "transactions.category.rename":
			found[entry.EventType] = true
			if entry.TargetType != "transactions_category" || entry.CategoryPreviousName != "Old" || entry.CategoryNewName != "New" {
				t.Fatalf("category names: %+v", entry)
			}
		}
	}
	if len(found) != len(events) {
		t.Fatalf("found event types %v, want both method and category events", found)
	}
}

func TestAuditReadIsIndependentOfExport(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	bootstrap := bootstrapOwner(t, service)
	readerID := insertUser(t, service, db, "audit-only@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, readerID, Member)
	fixtureGrantRole(t, db, bootstrap.WorkspaceID, readerID, "audit-only", Permission("audit:read"))
	reader := mustAuthorize(t, service, readerID, bootstrap.WorkspaceID, Permission("audit:read"))
	if err := service.RecordAudit(ctx, AuditEvent{
		EventType: "transactions.category.rename", ActorUserID: bootstrap.UserID, WorkspaceID: bootstrap.WorkspaceID,
		AuthMethod: "session", TargetType: "transactions_category", Action: "transactions.category.rename",
		Outcome: "success", Metadata: `{"before":"private category","after":"secret category"}`, CreatedAt: service.now(),
	}); err != nil {
		t.Fatal(err)
	}
	history, err := service.ListAuditHistory(ctx, reader, bootstrap.WorkspaceID)
	if err != nil {
		t.Fatalf("audit-only reader denied: %v", err)
	}
	for _, entry := range history {
		if entry.ActorUserID != 0 || entry.CategoryPreviousName != "" || entry.CategoryNewName != "" {
			t.Fatalf("audit-only reader saw restricted details: %+v", entry)
		}
	}
	exporterID := insertUser(t, service, db, "export-only@example.com")
	insertMembership(t, service, db, bootstrap.WorkspaceID, exporterID, Member)
	fixtureGrantRole(t, db, bootstrap.WorkspaceID, exporterID, "export-only", Permission("exports:create"))
	exporter := mustAuthorize(t, service, exporterID, bootstrap.WorkspaceID, Permission("exports:create"))
	if _, err := service.ListAuditHistory(ctx, exporter, bootstrap.WorkspaceID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("export-only reader got audit history: %v", err)
	}
}
