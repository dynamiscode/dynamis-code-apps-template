package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestWorkerThinkingMessagesAndEncryptedProviderState(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	var stateAtResume string
	var rawStored string
	f.dispatcher.on = func(ctx context.Context, req DispatchRequest) error {
		key := fmt.Sprintf("run:%d:request:1", req.RunID)
		if err := f.service.WorkerAppendThinking(ctx, delegationRequest(req, OperationRunEmit), key, "Step one "); err != nil {
			return err
		}
		if err := f.service.WorkerAppendThinking(ctx, delegationRequest(req, OperationRunEmit), key, "Step two"); err != nil {
			return err
		}
		if err := f.service.WorkerCompleteThinking(ctx, delegationRequest(req, OperationRunEmit), key); err != nil {
			return err
		}
		state := json.RawMessage(`[{"role":"assistant","content":"","thinking":[{"text":"visible","signature":"secret-signature"}],"toolCalls":[{"callId":"call-1","name":"clients_list_v1","arguments":"{}"}]}]`)
		if err := f.service.WorkerSaveProviderState(ctx, delegationRequest(req, OperationProviderState), state); err != nil {
			return err
		}
		if err := f.db.QueryRow(`SELECT provider_state FROM ai_runs WHERE id = ?`, req.RunID).Scan(&rawStored); err != nil {
			return err
		}
		runCtx, err := f.service.WorkerRunContext(ctx, delegationRequest(req, OperationRunContext))
		if err != nil {
			return err
		}
		stateAtResume = string(runCtx.ProviderState)
		return f.service.WorkerComplete(ctx, delegationRequest(req, OperationRunComplete), "Done")
	}
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Think", ClientRequestID: "thinking-1"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if rawStored == "" || strings.Contains(rawStored, "secret-signature") || strings.Contains(rawStored, "visible") {
		t.Fatalf("provider state was not encrypted: %q", rawStored)
	}
	if !strings.Contains(stateAtResume, "secret-signature") || !strings.Contains(stateAtResume, "call-1") {
		t.Fatalf("provider state did not decrypt for resume: %s", stateAtResume)
	}
	thinkingFound := false
	for _, message := range view.Messages {
		if message.Role == "thinking" && message.Content == "Step one Step two" && message.Status == "complete" {
			thinkingFound = true
		}
	}
	if !thinkingFound {
		t.Fatalf("thinking message missing: %+v", view.Messages)
	}
	var cleared string
	if err := f.db.QueryRow(`SELECT provider_state FROM ai_runs WHERE id = ?`, f.dispatcher.last().RunID).Scan(&cleared); err != nil {
		t.Fatal(err)
	}
	if cleared != "" {
		t.Fatalf("provider state survived completion: %q", cleared)
	}
}
