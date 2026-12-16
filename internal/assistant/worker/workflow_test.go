package worker

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/assistant/provider"
	"go.temporal.io/sdk/testsuite"
)

type fakeBackend struct {
	context      ConversationContext
	config       ProviderConfig
	appendCalls  []string
	completeText string
	completed    bool
	failedCode   string
	failedAmbig  bool
	ops          []string
	delegations  []string
	contextErr   error
}

func (f *fakeBackend) RunContext(_ context.Context, _ RunRef, delegation string) (ConversationContext, error) {
	f.delegations = append(f.delegations, delegation)
	if f.contextErr != nil {
		return ConversationContext{}, f.contextErr
	}
	return f.context, nil
}
func (f *fakeBackend) ProviderConfig(_ context.Context, _ RunRef, delegation string) (ProviderConfig, error) {
	f.delegations = append(f.delegations, delegation)
	return f.config, nil
}
func (f *fakeBackend) AppendText(_ context.Context, _ RunRef, _ string, text string) error {
	f.appendCalls = append(f.appendCalls, text)
	return nil
}
func (f *fakeBackend) Complete(_ context.Context, _ RunRef, _ string, text string) error {
	f.completeText = text
	f.completed = true
	return nil
}
func (f *fakeBackend) Fail(_ context.Context, _ RunRef, _ string, code string, ambiguous bool) error {
	f.failedCode = code
	f.failedAmbig = ambiguous
	return nil
}
func (f *fakeBackend) RecordOperation(_ context.Context, _ RunRef, _ string, operationID, operation string, _ json.RawMessage, _ string, _ bool) (bool, error) {
	f.ops = append(f.ops, operationID+":"+operation)
	return false, nil
}

func runWorkflowTest(t *testing.T, activities *Activities, input RunWorkflowInput) (RunWorkflowResult, error) {
	t.Helper()
	suite := &testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(ConversationRunWorkflow)
	env.RegisterActivity(activities.ExecuteRun)
	env.ExecuteWorkflow(ConversationRunWorkflow, input)
	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	var result RunWorkflowResult
	if err := env.GetWorkflowResult(&result); err != nil {
		return RunWorkflowResult{}, err
	}
	if err := env.GetWorkflowError(); err != nil {
		return result, err
	}
	return result, nil
}

func TestWorkflowRunsProviderActivityWithOpaqueHistory(t *testing.T) {
	backend := &fakeBackend{
		context: ConversationContext{Model: "gpt-approved", Mode: "require_approval", Messages: []provider.Message{{Role: "user", Content: "secret prompt"}}},
		config:  ProviderConfig{Provider: "openai", Model: "gpt-approved", APIKey: "sk-provider-secret", MaxOutputTokens: 128},
	}
	fake := provider.NewFake(provider.ScriptedResponse{Deltas: []string{"Hello ", "world"}})
	store := NewDelegationStore()
	store.Set(42, "delegation-secret")
	activities := &Activities{Backend: backend, Provider: fake, Delegations: store}

	input := RunWorkflowInput{WorkspaceID: 7, ConversationID: 9, RunID: 42, StartIntentID: "intent-1"}
	encodedInput, _ := json.Marshal(input)
	if strings.Contains(string(encodedInput), "secret prompt") || strings.Contains(string(encodedInput), "sk-provider-secret") || strings.Contains(string(encodedInput), "delegation-secret") {
		t.Fatalf("workflow input leaked sensitive content: %s", encodedInput)
	}
	result, err := runWorkflowTest(t, activities, input)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "completed" {
		t.Fatalf("result = %+v", result)
	}
	if strings.Join(backend.appendCalls, "") != "Hello world" || !backend.completed || backend.completeText != "Hello world" {
		t.Fatalf("append=%v complete=%v text=%q", backend.appendCalls, backend.completed, backend.completeText)
	}
	requests := fake.Requests()
	if len(requests) != 1 || requests[0].Credential != "sk-provider-secret" || len(requests[0].Messages) != 1 {
		t.Fatalf("provider requests = %+v", requests)
	}
	if strings.Contains(result.ErrorCode, "secret") || strings.Contains(result.Status, "sk-") {
		t.Fatalf("workflow result leaked sensitive content: %+v", result)
	}
}

func TestWorkflowAmbiguousProviderFailureIsUnknownNotRetried(t *testing.T) {
	backend := &fakeBackend{
		context: ConversationContext{Model: "gpt-approved", Mode: "require_approval"},
		config:  ProviderConfig{Model: "gpt-approved", APIKey: "key", MaxOutputTokens: 128},
	}
	fake := provider.NewFake(provider.ScriptedResponse{Deltas: []string{"partial"}, Err: provider.ErrAmbiguousOutcome})
	store := NewDelegationStore()
	store.Set(5, "delegation")
	result, err := runWorkflowTest(t, &Activities{Backend: backend, Provider: fake, Delegations: store}, RunWorkflowInput{WorkspaceID: 1, ConversationID: 2, RunID: 5, StartIntentID: "i"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "outcome_unknown" || result.ErrorCode != "provider_outcome_unknown" {
		t.Fatalf("result = %+v", result)
	}
	if backend.failedCode != "provider_outcome_unknown" || !backend.failedAmbig {
		t.Fatalf("fail recorded code=%q ambiguous=%v", backend.failedCode, backend.failedAmbig)
	}
	if len(fake.Requests()) != 1 {
		t.Fatalf("ambiguous provider call was retried: %d", len(fake.Requests()))
	}
}

func TestWorkflowRestartWithoutInMemoryDelegationFailsSafeWithoutProviderCall(t *testing.T) {
	backend := &fakeBackend{context: ConversationContext{Model: "gpt-approved", Mode: "require_approval"}}
	fake := provider.NewFake(provider.ScriptedResponse{Deltas: []string{"should not run"}})
	// Fresh process: the delegation secret is not persisted anywhere.
	activities := &Activities{Backend: backend, Provider: fake, Delegations: NewDelegationStore()}
	result, err := runWorkflowTest(t, activities, RunWorkflowInput{WorkspaceID: 1, ConversationID: 2, RunID: 77, StartIntentID: "i"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "failed" || result.ErrorCode != "authority_expired" {
		t.Fatalf("result = %+v", result)
	}
	if len(fake.Requests()) != 0 || len(backend.delegations) != 0 {
		t.Fatalf("provider or backend called after restart: provider=%d backend=%v", len(fake.Requests()), backend.delegations)
	}
}

func TestWorkflowAuthorityErrorDoesNotCallProvider(t *testing.T) {
	backend := &fakeBackend{contextErr: &RemoteError{StatusCode: 401, Code: "delegation-expired"}}
	fake := provider.NewFake(provider.ScriptedResponse{Deltas: []string{"should not run"}})
	store := NewDelegationStore()
	store.Set(11, "delegation")
	result, err := runWorkflowTest(t, &Activities{Backend: backend, Provider: fake, Delegations: store}, RunWorkflowInput{WorkspaceID: 1, ConversationID: 2, RunID: 11, StartIntentID: "i"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "failed" || result.ErrorCode != "delegation-expired" {
		t.Fatalf("result = %+v", result)
	}
	if len(fake.Requests()) != 0 {
		t.Fatal("provider called after delegation failure")
	}
}

func TestWorkflowActivityReturnsErrorsOnlyAsSafeCodes(t *testing.T) {
	backend := &fakeBackend{context: ConversationContext{Model: "m", Mode: "require_approval"}, config: ProviderConfig{Model: "m", APIKey: "secret-key"}}
	fake := provider.NewFake(provider.ScriptedResponse{Deltas: []string{"partial"}, Err: errors.New("network error with secret-key")})
	store := NewDelegationStore()
	store.Set(12, "delegation")
	result, err := runWorkflowTest(t, &Activities{Backend: backend, Provider: fake, Delegations: store}, RunWorkflowInput{WorkspaceID: 1, ConversationID: 2, RunID: 12, StartIntentID: "i"})
	if err != nil {
		t.Fatal(err)
	}
	if result.ErrorCode == "" || strings.Contains(result.ErrorCode, "secret") {
		t.Fatalf("error code = %q", result.ErrorCode)
	}
}
