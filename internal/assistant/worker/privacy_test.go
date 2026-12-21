package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"example.com/dynamis-code/apps-template/internal/aiproviders"
	"example.com/dynamis-code/apps-template/internal/assistant/provider"
)

type privacyBlockedBackend struct {
	context       ConversationContext
	config        ProviderConfig
	configErr     error
	reserveErr    error
	appendErr     error
	completeErr   error
	appendCalls   int
	failedCode    string
	failedAmbig   bool
	completeCalls int
}

func (b *privacyBlockedBackend) RunContext(context.Context, RunRef, string) (ConversationContext, error) {
	return b.context, nil
}
func (b *privacyBlockedBackend) ProviderConfig(context.Context, RunRef, string) (ProviderConfig, error) {
	return b.config, b.configErr
}
func (b *privacyBlockedBackend) AppendText(context.Context, RunRef, string, string) error {
	b.appendCalls++
	return b.appendErr
}
func (b *privacyBlockedBackend) Complete(context.Context, RunRef, string, string) error {
	b.completeCalls++
	return b.completeErr
}
func (b *privacyBlockedBackend) Fail(_ context.Context, _ RunRef, _ string, code string, ambiguous bool) error {
	b.failedCode, b.failedAmbig = code, ambiguous
	return nil
}
func (b *privacyBlockedBackend) RecordOperation(context.Context, RunRef, string, string, string, json.RawMessage, string, bool) (bool, error) {
	return false, nil
}
func (b *privacyBlockedBackend) ReserveModelRequest(context.Context, RunRef, string, string, int64) (ProviderConfig, error) {
	return b.config, b.reserveErr
}
func (b *privacyBlockedBackend) SettleModelRequest(context.Context, RunRef, string, string, string, provider.Usage, *int64, string) error {
	return nil
}

func TestWorkflowPrivacyGateBlocksEverySupportedProviderBeforeNetwork(t *testing.T) {
	for _, definition := range aiproviders.Definitions() {
		providerName := definition.Provider
		t.Run(providerName, func(t *testing.T) {
			backend := &privacyBlockedBackend{
				context:   ConversationContext{Provider: providerName, Model: "gpt-approved", Mode: "require_approval", Messages: []provider.Message{{Role: "user", Content: "Hi"}}},
				config:    ProviderConfig{Provider: providerName, Model: "gpt-approved", APIKey: "key", MaxOutputTokens: 128},
				configErr: &RemoteError{StatusCode: http.StatusConflict, Code: "ai-provider-privacy-review"},
			}
			fake := provider.NewFake(provider.ScriptedResponse{Deltas: []string{"must not run"}})
			store := NewDelegationStore()
			store.Set(31, "delegation")
			activities := &Activities{Backend: backend, Providers: map[string]provider.Provider{providerName: fake}, Delegations: store}
			result, err := runWorkflowTest(t, activities, RunWorkflowInput{WorkspaceID: 1, ConversationID: 2, RunID: 31, StartIntentID: "i"})
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != "failed" || result.ErrorCode != "ai-provider-privacy-review" {
				t.Fatalf("result = %+v", result)
			}
			if len(fake.Requests()) != 0 {
				t.Fatalf("%s provider received a blocked request", providerName)
			}
		})
	}
}

func TestWorkflowPrivacyGateBlocksSubsequentCallWithinRun(t *testing.T) {
	backend := &privacyBlockedBackend{
		context: ConversationContext{
			Provider: "openai", Model: "gpt-approved", Mode: "require_approval", Tools: toolTestTools(),
			Messages: []provider.Message{{Role: "user", Content: "List"}},
		},
		config:     ProviderConfig{Provider: "openai", Model: "gpt-approved", APIKey: "key", MaxOutputTokens: 128},
		reserveErr: &RemoteError{StatusCode: http.StatusConflict, Code: "ai-provider-privacy-review"},
	}
	fake := provider.NewFake(provider.ScriptedResponse{ToolCalls: []provider.ToolCall{{CallID: "call-1", Name: "clients_list_v1", Arguments: `{"query":"acme"}`}}})
	store := NewDelegationStore()
	store.Set(32, "delegation")
	activities := &Activities{Backend: backend, Provider: fake, Delegations: store}
	result, err := runWorkflowTest(t, activities, RunWorkflowInput{WorkspaceID: 1, ConversationID: 2, RunID: 32, StartIntentID: "i"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "stopped" || result.ErrorCode != "ai-provider-privacy-review" {
		t.Fatalf("result = %+v", result)
	}
	if len(fake.Requests()) != 1 {
		t.Fatalf("subsequent provider call was not blocked: %d", len(fake.Requests()))
	}
}

func TestWorkflowInFlightRevocationReportsUnknownOutcomeWithoutFurtherCalls(t *testing.T) {
	backend := &privacyBlockedBackend{
		context:   ConversationContext{Provider: "openai", Model: "gpt-approved", Mode: "require_approval", Messages: []provider.Message{{Role: "user", Content: "Hi"}}},
		config:    ProviderConfig{Provider: "openai", Model: "gpt-approved", APIKey: "key", MaxOutputTokens: 128},
		appendErr: &RemoteError{StatusCode: http.StatusConflict, Code: "ai-provider-privacy-review"},
	}
	fake := provider.NewFake(provider.ScriptedResponse{Deltas: []string{"partial"}})
	store := NewDelegationStore()
	store.Set(33, "delegation")
	activities := &Activities{Backend: backend, Provider: fake, Delegations: store}
	result, err := runWorkflowTest(t, activities, RunWorkflowInput{WorkspaceID: 1, ConversationID: 2, RunID: 33, StartIntentID: "i"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "stopped" || result.ErrorCode != "ai-provider-privacy-review" {
		t.Fatalf("result = %+v", result)
	}
	if backend.appendCalls != 1 || len(fake.Requests()) != 1 || backend.completeCalls != 0 {
		t.Fatalf("append=%d provider=%d complete=%d", backend.appendCalls, len(fake.Requests()), backend.completeCalls)
	}
}

func TestWorkflowConfigMismatchNeverSilentlySwitchesModelOrProvider(t *testing.T) {
	cases := []struct {
		name   string
		config ProviderConfig
	}{
		{"model", ProviderConfig{Provider: "openai", Model: "downgraded-model", APIKey: "key", MaxOutputTokens: 128}},
		{"provider", ProviderConfig{Provider: "openrouter", Model: "gpt-approved", APIKey: "key", MaxOutputTokens: 128}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			backend := &privacyBlockedBackend{
				context: ConversationContext{Provider: "openai", Model: "gpt-approved", Mode: "require_approval", Messages: []provider.Message{{Role: "user", Content: "Hi"}}},
				config:  tc.config,
			}
			fake := provider.NewFake(provider.ScriptedResponse{Deltas: []string{"must not run"}})
			store := NewDelegationStore()
			store.Set(34, "delegation")
			activities := &Activities{Backend: backend, Provider: fake, Providers: map[string]provider.Provider{"openai": fake, "openrouter": fake}, Delegations: store}
			result, err := runWorkflowTest(t, activities, RunWorkflowInput{WorkspaceID: 1, ConversationID: 2, RunID: 34, StartIntentID: "i"})
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != "failed" || result.ErrorCode != "provider_config_changed" {
				t.Fatalf("result = %+v", result)
			}
			if len(fake.Requests()) != 0 || backend.failedCode != "provider_config_changed" || backend.failedAmbig {
				t.Fatalf("requests=%d failed=%q ambig=%v", len(fake.Requests()), backend.failedCode, backend.failedAmbig)
			}
		})
	}
}
