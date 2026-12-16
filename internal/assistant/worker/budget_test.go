package worker

import (
	"context"
	"testing"

	"example.com/dynamis-code/apps-template/internal/assistant/provider"
)

type usageBackendBase struct {
	reserves []struct {
		key         string
		promptBytes int64
	}
	settles []struct {
		key     string
		outcome string
		usage   provider.Usage
		reason  string
		actual  *int64
	}
	reserveConfig ProviderConfig
	reserveErr    error
	settleErr     error
}

func (b *usageBackendBase) ReserveModelRequest(_ context.Context, _ RunRef, _ string, requestKey string, promptBytes int64) (ProviderConfig, error) {
	b.reserves = append(b.reserves, struct {
		key         string
		promptBytes int64
	}{requestKey, promptBytes})
	if b.reserveErr != nil {
		return ProviderConfig{}, b.reserveErr
	}
	return b.reserveConfig, nil
}

func (b *usageBackendBase) SettleModelRequest(_ context.Context, _ RunRef, _ string, requestKey, outcome string, usage provider.Usage, actualCents *int64, reason string) error {
	b.settles = append(b.settles, struct {
		key     string
		outcome string
		usage   provider.Usage
		reason  string
		actual  *int64
	}{requestKey, outcome, usage, reason, actualCents})
	return b.settleErr
}

type toolUsageBackend struct {
	*toolTestBackend
	usageBackendBase
}

type plainUsageBackend struct {
	*fakeBackend
	usageBackendBase
}

func TestWorkflowUsageBackendReservesEachModelRoundAndSettlesUsage(t *testing.T) {
	inner := &toolTestBackend{
		context:      ConversationContext{Model: "gpt-approved", Mode: "require_approval", Tools: toolTestTools(), Messages: []provider.Message{{Role: "user", Content: "List"}}},
		config:       ProviderConfig{Provider: "openai", Model: "gpt-approved", APIKey: "key", MaxOutputTokens: 128},
		executeState: ToolCallState{CallID: "call-1", ToolName: "clients_list_v1", Status: "completed", Summary: "ok", Output: []byte(`{"clients":[]}`)},
	}
	backend := &toolUsageBackend{toolTestBackend: inner}
	backend.reserveConfig = ProviderConfig{Provider: "openai", Model: "gpt-approved", APIKey: "key", MaxOutputTokens: 128}
	fake := provider.NewFake(
		provider.ScriptedResponse{ToolCalls: []provider.ToolCall{{CallID: "call-1", Name: "clients_list_v1", Arguments: `{"query":"acme"}`}}, Usage: provider.Usage{InputTokens: 10, OutputTokens: 5}},
		provider.ScriptedResponse{Deltas: []string{"Done"}, Usage: provider.Usage{InputTokens: 20, OutputTokens: 7}},
	)
	store := NewDelegationStore()
	store.Set(42, "delegation")
	result, err := runWorkflowTest(t, &Activities{Backend: backend, Provider: fake, Delegations: store}, RunWorkflowInput{WorkspaceID: 1, ConversationID: 2, RunID: 42, StartIntentID: "i"})
	if err != nil || result.Status != "completed" {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	if len(backend.reserves) != 1 || backend.reserves[0].key != "run:42:request:2" || backend.reserves[0].promptBytes <= 0 {
		t.Fatalf("reserves = %+v", backend.reserves)
	}
	if len(backend.settles) != 2 || backend.settles[0].key != "run:42:request:1" || backend.settles[1].key != "run:42:request:2" ||
		backend.settles[0].outcome != "success" || backend.settles[1].outcome != "success" ||
		backend.settles[0].usage.InputTokens != 10 || backend.settles[1].usage.OutputTokens != 7 {
		t.Fatalf("settles = %+v", backend.settles)
	}
}

func TestWorkflowProviderFailuresClassifyNoChargeAndUnknownSettlement(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus string
		wantCode   string
		wantSettle string
	}{
		{"unavailable", provider.ErrProviderUnavailable, "failed", "provider_unavailable", "failed_no_charge"},
		{"ambiguous", provider.ErrAmbiguousOutcome, "outcome_unknown", "provider_outcome_unknown", "unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inner := &fakeBackend{
				context: ConversationContext{Model: "gpt-approved", Mode: "require_approval", Messages: []provider.Message{{Role: "user", Content: "Hi"}}},
				config:  ProviderConfig{Provider: "openai", Model: "gpt-approved", APIKey: "key", MaxOutputTokens: 128},
			}
			backend := &plainUsageBackend{fakeBackend: inner}
			fake := provider.NewFake(provider.ScriptedResponse{Err: tc.err})
			store := NewDelegationStore()
			store.Set(9, "delegation")
			result, err := runWorkflowTest(t, &Activities{Backend: backend, Provider: fake, Delegations: store}, RunWorkflowInput{WorkspaceID: 1, ConversationID: 2, RunID: 9, StartIntentID: "i"})
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != tc.wantStatus || result.ErrorCode != tc.wantCode {
				t.Fatalf("result = %+v", result)
			}
			if len(backend.settles) != 1 || backend.settles[0].key != "run:9:request:1" || backend.settles[0].outcome != tc.wantSettle {
				t.Fatalf("settles = %+v", backend.settles)
			}
		})
	}
}

func TestWorkflowNextRoundReservationFailureFailsHonestly(t *testing.T) {
	inner := &toolTestBackend{
		context:      ConversationContext{Model: "gpt-approved", Mode: "require_approval", Tools: toolTestTools(), Messages: []provider.Message{{Role: "user", Content: "List"}}},
		config:       ProviderConfig{Provider: "openai", Model: "gpt-approved", APIKey: "key", MaxOutputTokens: 128},
		executeState: ToolCallState{CallID: "call-1", ToolName: "clients_list_v1", Status: "completed", Summary: "ok", Output: []byte(`{"clients":[]}`)},
	}
	backend := &toolUsageBackend{toolTestBackend: inner}
	backend.reserveErr = &RemoteError{StatusCode: 409, Code: "assistant-budget-user-exceeded"}
	fake := provider.NewFake(provider.ScriptedResponse{ToolCalls: []provider.ToolCall{{CallID: "call-1", Name: "clients_list_v1", Arguments: `{"query":"acme"}`}}})
	store := NewDelegationStore()
	store.Set(44, "delegation")
	result, err := runWorkflowTest(t, &Activities{Backend: backend, Provider: fake, Delegations: store}, RunWorkflowInput{WorkspaceID: 1, ConversationID: 2, RunID: 44, StartIntentID: "i"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "failed" || result.ErrorCode != "assistant-budget-user-exceeded" {
		t.Fatalf("result = %+v", result)
	}
	if len(backend.executeCalls) != 1 {
		t.Fatalf("tool execution was interrupted: %+v", backend.executeCalls)
	}
	if len(backend.settles) != 1 || backend.settles[0].key != "run:44:request:1" || backend.settles[0].outcome != "success" {
		t.Fatalf("first request usage not settled: %+v", backend.settles)
	}
	if len(fake.Requests()) != 1 {
		t.Fatalf("provider called after failed reservation: %d", len(fake.Requests()))
	}
}
