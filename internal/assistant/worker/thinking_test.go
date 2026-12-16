package worker

import (
	"context"
	"encoding/json"
	"testing"

	"example.com/dynamis-code/apps-template/internal/assistant/provider"
)

func TestExecuteRunStreamsThinkingAndPersistsProviderState(t *testing.T) {
	backend := &fakeBackend{
		context: ConversationContext{
			Model: "gpt-approved", Mode: "require_approval",
			Messages: []provider.Message{{Role: "user", Content: "Hello"}},
		},
		config: ProviderConfig{Provider: "openai", Model: "gpt-approved", APIKey: "key", MaxOutputTokens: 128},
	}
	thinkingBlocks := []provider.ThinkingBlock{{Text: "Plan", Signature: "sig", ProviderID: "rs_1", Encrypted: "opaque"}}
	fake := provider.NewFake(
		provider.ScriptedResponse{
			ThinkingDeltas: []string{"Plan"},
			Thinking:       thinkingBlocks,
			ToolCalls:      []provider.ToolCall{{CallID: "call_1", Name: "clients_list_v1", Arguments: `{}`}},
			Usage:          provider.Usage{InputTokens: 4, OutputTokens: 5, ReasoningTokens: 2},
		},
		provider.ScriptedResponse{Deltas: []string{"Done"}, Usage: provider.Usage{InputTokens: 8, OutputTokens: 2}},
	)
	store := NewDelegationStore()
	store.Set(42, "delegation")
	activities := &Activities{Backend: backend, Provider: fake, Delegations: store}
	outcome, err := activities.ExecuteRun(context.Background(), RunRef{WorkspaceID: 1, ConversationID: 2, RunID: 42})
	if err != nil || outcome.Status != "completed" {
		t.Fatalf("outcome=%+v err=%v", outcome, err)
	}
	if len(backend.thinkingCalls) != 1 || backend.thinkingCalls[0] != "run:42:request:1:Plan" {
		t.Fatalf("thinking calls = %#v", backend.thinkingCalls)
	}
	if len(backend.thinkingDone) != 1 || backend.thinkingDone[0] != "run:42:request:1" {
		t.Fatalf("thinking completions = %#v", backend.thinkingDone)
	}
	if len(backend.savedStates) != 1 {
		t.Fatalf("saved states = %d", len(backend.savedStates))
	}
	var saved []provider.Message
	if err := json.Unmarshal(backend.savedStates[0], &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 2 || saved[0].Role != "assistant" || len(saved[0].Thinking) != 1 || saved[0].Thinking[0].Signature != "sig" || saved[1].Role != "tool" {
		t.Fatalf("saved state = %+v", saved)
	}
	requests := fake.Requests()
	if len(requests) != 2 || len(requests[1].Messages) < 3 {
		t.Fatalf("provider requests = %+v", requests)
	}
	var assistantRound *provider.Message
	for index := range requests[1].Messages {
		if requests[1].Messages[index].Role == "assistant" && len(requests[1].Messages[index].Thinking) == 1 {
			assistantRound = &requests[1].Messages[index]
		}
	}
	if assistantRound == nil || assistantRound.Thinking[0].ProviderID != "rs_1" || assistantRound.Thinking[0].Encrypted != "opaque" {
		t.Fatalf("assistant thought state was not round-tripped: %+v", requests[1].Messages)
	}
	if backend.completeText != "Done" {
		t.Fatalf("complete text = %q", backend.completeText)
	}
}
