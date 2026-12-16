package assistant

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func TestAssistantAuditRecordsRequiredMetadataWithoutSensitiveContent(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	state := "1"
	var executes int32
	tool := testWriteTool("records_update_v1", identity.WorkspaceExport, &state, &executes)
	f.service.RegisterTools(tool)
	const (
		promptSecret     = "PROMPT-BODY-DCS497-SECRET"
		argumentSecret   = "ARGUMENT-BODY-DCS497-SECRET"
		completionSecret = "COMPLETION-BODY-DCS497-SECRET"
	)
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0,
		SendInput{Content: promptSecret, ClientRequestID: "audit-497-1"}, identity.AuditContext{RequestID: "audit-497-start"})
	if err != nil {
		t.Fatal(err)
	}
	req := f.dispatcher.last()
	begin, err := f.service.WorkerBeginTool(ctx, delegationRequest(req, OperationRunTool), "call-1", tool.Name,
		json.RawMessage(`{"recordId":"r1","version":1,"value":"`+argumentSecret+`"}`))
	if err != nil || begin.Status != ToolStatusAwaitingApproval {
		t.Fatalf("begin = %+v, %v", begin, err)
	}
	loaded, err := f.service.GetConversation(ctx, f.owner, f.boot.WorkspaceID, req.ConversationID)
	if err != nil || len(loaded.Approvals) != 1 {
		t.Fatalf("approvals = %+v, %v", loaded.Approvals, err)
	}
	convKey, _ := ParseConversationID(view.Conversation.ID)
	if _, err := f.service.DecideApproval(ctx, f.owner, f.session, f.boot.WorkspaceID, req.ConversationID,
		approvalKey(t, loaded.Approvals[0]), ApprovalDecisionApprove, identity.AuditContext{RequestID: "audit-497-approve"}); err != nil {
		t.Fatal(err)
	}
	if executes != 1 {
		t.Fatalf("executes = %d", executes)
	}

	// A second completed run uses a read tool and records a completion body;
	// neither prompt nor completion bodies may appear in audit metadata.
	readCalls := 0
	readTool := testTool("clients_list_v1", identity.WorkspaceExport, workspacetools.RiskRead, &readCalls,
		workspacetools.Result{Summary: "Found clients."}, nil)
	f.service.RegisterTools(readTool)
	if _, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0,
		SendInput{Content: "SECOND-PROMPT-SECRET", ClientRequestID: "audit-497-2"}, identity.AuditContext{RequestID: "audit-497-second"}); err != nil {
		t.Fatal(err)
	}
	secondReq := f.dispatcher.last()
	if beginRead, err := f.service.WorkerBeginTool(ctx, delegationRequest(secondReq, OperationRunTool), "call-read", readTool.Name,
		json.RawMessage(`{"query":"client"}`)); err != nil || beginRead.Status != ToolStatusPending {
		t.Fatalf("begin read = %+v, %v", beginRead, err)
	}
	executedRead, err := f.service.WorkerExecuteTool(ctx, delegationRequest(secondReq, OperationRunTool), "call-read")
	if err != nil || executedRead.Status != ToolStatusCompleted {
		t.Fatalf("execute read = %+v, %v", executedRead, err)
	}
	settleRunBudget(t, f, secondReq)
	if err := f.service.WorkerComplete(ctx, delegationRequest(secondReq, OperationRunComplete), completionSecret); err != nil {
		t.Fatal(err)
	}

	rows, err := f.db.Query(`SELECT event_type, metadata FROM audit_events WHERE workspace_id = ? ORDER BY id`, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	byType := map[string][]map[string]any{}
	var rawMetadata []string
	for rows.Next() {
		var eventType, metadata string
		if err := rows.Scan(&eventType, &metadata); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		rawMetadata = append(rawMetadata, metadata)
		for _, secret := range []string{promptSecret, "SECOND-PROMPT-SECRET", argumentSecret, completionSecret} {
			if strings.Contains(metadata, secret) {
				rows.Close()
				t.Fatalf("audit metadata for %s leaked sensitive content %q", eventType, secret)
			}
		}
		decoded := map[string]any{}
		if err := json.Unmarshal([]byte(metadata), &decoded); err != nil {
			rows.Close()
			t.Fatalf("audit metadata for %s is invalid JSON: %q", eventType, metadata)
		}
		if _, exists := decoded["arguments"]; exists {
			rows.Close()
			t.Fatalf("audit metadata for %s included arguments: %q", eventType, metadata)
		}
		byType[eventType] = append(byType[eventType], decoded)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	findMetadata := func(eventType string) map[string]any {
		t.Helper()
		items := byType[eventType]
		if len(items) == 0 {
			t.Fatalf("missing audit event %s", eventType)
		}
		return items[len(items)-1]
	}
	proposed := findMetadata("assistant.approval.proposed")
	if proposed["operation"] != tool.Name || proposed["toolName"] != tool.Name || proposed["targetType"] != "record" ||
		proposed["targetSummary"] == "" || proposed["mode"] != ModeRequireApproval || proposed["riskClass"] != "unclassified" {
		t.Fatalf("proposed metadata = %+v", proposed)
	}
	decided := findMetadata("assistant.approval.decided")
	if decided["decision"] != ApprovalDecisionApprove || decided["mode"] != ModeRequireApproval ||
		decided["targetType"] != "record" || decided["targetSummary"] == "" || decided["operation"] != tool.Name {
		t.Fatalf("decided metadata = %+v", decided)
	}
	executed := findMetadata("assistant.approval.executed")
	if executed["decision"] != ApprovalDecisionApprove || executed["mode"] != ModeRequireApproval ||
		executed["outcome"] != "succeeded" || executed["outcomeState"] != OutcomeKnown || executed["status"] != ApprovalStatusCompleted {
		t.Fatalf("executed metadata = %+v", executed)
	}
	toolExecuted := findMetadata("assistant.tool.executed")
	if toolExecuted["operation"] != readTool.Name || toolExecuted["toolName"] != readTool.Name ||
		toolExecuted["mode"] != ModeRequireApproval || toolExecuted["outcome"] != "success" {
		t.Fatalf("tool executed metadata = %+v", toolExecuted)
	}
	started := findMetadata("assistant.run.started")
	if started["mode"] != ModeRequireApproval {
		t.Fatalf("run started metadata = %+v", started)
	}
	if len(rawMetadata) == 0 {
		t.Fatal("no audit metadata recorded")
	}

	auditor, err := f.auth.Authorize(ctx, f.boot.UserID, f.boot.WorkspaceID, identity.AuditRead)
	if err != nil {
		t.Fatal(err)
	}
	history, err := f.auth.ListAuditHistory(ctx, auditor, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	assertProjected := func() {
		t.Helper()
		seen := map[string]bool{}
		for _, entry := range history {
			if !entry.AIAction {
				continue
			}
			seen[entry.EventType] = true
			switch entry.EventType {
			case "assistant.approval.proposed":
				if entry.Operation != tool.Name || !strings.Contains(entry.TargetLabel, "Record r1") ||
					entry.ApprovalDecision != "pending" || entry.ActionMode != ModeRequireApproval || entry.ExceptionUsed {
					t.Fatalf("projected proposed = %+v", entry)
				}
			case "assistant.approval.executed":
				if entry.Operation != tool.Name || !strings.Contains(entry.TargetLabel, "Record r1") ||
					entry.ApprovalDecision != "approved" || entry.ActionMode != ModeRequireApproval || entry.Outcome != "success" {
					t.Fatalf("projected executed = %+v", entry)
				}
			}
		}
		for _, eventType := range []string{"assistant.run.started", "assistant.approval.proposed", "assistant.approval.decided", "assistant.approval.executed", "assistant.tool.executed"} {
			if !seen[eventType] {
				t.Fatalf("projected history missing %s: %+v", eventType, history)
			}
		}
		rendered := ""
		for _, entry := range history {
			rendered += entry.EventType + entry.Action + entry.Operation + entry.TargetLabel + entry.Outcome
		}
		for _, secret := range []string{promptSecret, "SECOND-PROMPT-SECRET", argumentSecret, completionSecret} {
			if strings.Contains(rendered, secret) {
				t.Fatalf("projected history leaked %q", secret)
			}
		}
	}
	assertProjected()

	// Deleting the private conversation removes its content and operational
	// tables but preserves the required AI audit events in the owner view.
	settleRunBudget(t, f, req)
	settleRunBudget(t, f, secondReq)
	deletion, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{RequestID: "audit-497-delete"})
	if err != nil || deletion.DeletionState != DeletionStateDeleted || deletion.ReconciliationRequired {
		t.Fatalf("delete = %+v, %v", deletion, err)
	}
	var messages int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_messages WHERE workspace_id = ? AND conversation_id = ?`, f.boot.WorkspaceID, convKey).Scan(&messages); err != nil || messages != 0 {
		t.Fatalf("messages after delete = %d, %v", messages, err)
	}
	history, err = f.auth.ListAuditHistory(ctx, auditor, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	assertProjected()
	foundDeleted := false
	for _, entry := range history {
		if entry.EventType == "assistant.conversation.deleted" && entry.AIAction {
			foundDeleted = true
		}
	}
	if !foundDeleted {
		t.Fatalf("deletion audit event missing after purge: %+v", history)
	}
}
