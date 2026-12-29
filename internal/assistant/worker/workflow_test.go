package worker

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"example.com/dynamis-code/apps-template/internal/assistant"
	"example.com/dynamis-code/apps-template/internal/assistant/provider"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"
)

func TestDelegationStoreExpiresStaleStarts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := NewDelegationStore()
		store.Set(1, "ambiguous-start")
		store.Set(2, "previous-attempt")

		time.Sleep(assistant.DelegationMaxLifetime - time.Second)
		if secret, ok := store.Get(1); !ok || secret != "ambiguous-start" {
			t.Fatal("delegation lost before its backend lifetime ended")
		}
		store.Set(2, "new-attempt")

		time.Sleep(time.Second)
		synctest.Wait()
		if _, ok := store.Get(1); ok {
			t.Fatal("stale delegation retained after its backend lifetime")
		}
		if secret, ok := store.Get(2); !ok || secret != "new-attempt" {
			t.Fatal("old deadline expired a replacement delegation")
		}

		time.Sleep(assistant.DelegationMaxLifetime - time.Second)
		synctest.Wait()
		if _, ok := store.Get(2); ok {
			t.Fatal("replacement delegation retained after its backend lifetime")
		}
	})
}

type fakeBackend struct {
	context       ConversationContext
	config        ProviderConfig
	appendCalls   []string
	thinkingCalls []string
	thinkingDone  []string
	savedStates   []json.RawMessage
	completeText  string
	completed     bool
	failedCode    string
	failedAmbig   bool
	ops           []string
	delegations   []string
	contextErr    error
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
func (f *fakeBackend) AppendThinking(_ context.Context, _ RunRef, _ string, requestKey string, text string) error {
	f.thinkingCalls = append(f.thinkingCalls, requestKey+":"+text)
	return nil
}
func (f *fakeBackend) CompleteThinking(_ context.Context, _ RunRef, _ string, requestKey string) error {
	f.thinkingDone = append(f.thinkingDone, requestKey)
	return nil
}
func (f *fakeBackend) SaveReasoningState(_ context.Context, _ RunRef, _ string, state json.RawMessage) error {
	f.savedStates = append(f.savedStates, append(json.RawMessage(nil), state...))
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

func TestWorkflowActivityRecordsHeartbeatDuringProviderWait(t *testing.T) {
	backend := &fakeBackend{
		context: ConversationContext{Model: "gpt-approved", Mode: "require_approval", Messages: []provider.Message{{Role: "user", Content: "Hi"}}},
		config:  ProviderConfig{Provider: "openai", Model: "gpt-approved", APIKey: "key", MaxOutputTokens: 128},
	}
	heartbeat := make(chan string, 1)
	providerDone := make(chan struct{})
	fake := provider.NewFake(provider.ScriptedResponse{Deltas: []string{"Hi"}, OnStream: func(ctx context.Context, _ provider.Request) {
		defer close(providerDone)
		select {
		case <-heartbeat:
		case <-time.After(2 * time.Second):
		}
	}})
	store := NewDelegationStore()
	store.Set(42, "delegation")
	activities := &Activities{Backend: backend, Provider: fake, Delegations: store, heartbeatInterval: 5 * time.Millisecond}
	suite := &testsuite.WorkflowTestSuite{}
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(ConversationRunWorkflow)
	env.RegisterActivity(activities.ExecuteRun)
	env.SetOnActivityHeartbeatListener(func(_ *activity.Info, details converter.EncodedValues) {
		var detail string
		if err := details.Get(&detail); err == nil && detail == "running" {
			select {
			case heartbeat <- detail:
			default:
			}
		}
	})
	env.ExecuteWorkflow(ConversationRunWorkflow, RunWorkflowInput{WorkspaceID: 1, ConversationID: 2, RunID: 42, StartIntentID: "i"})
	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	var result RunWorkflowResult
	if err := env.GetWorkflowResult(&result); err != nil || env.GetWorkflowError() != nil {
		t.Fatalf("result=%+v err=%v workflowErr=%v", result, err, env.GetWorkflowError())
	}
	if result.Status != "completed" {
		t.Fatalf("result = %+v", result)
	}
	select {
	case <-providerDone:
	case <-time.After(time.Second):
		t.Fatal("provider did not finish")
	}
}

func TestHeartbeatLoopStopsOnCancelAndStop(t *testing.T) {
	waitTimeout := func(msg string, wait func()) {
		t.Helper()
		finished := make(chan struct{})
		go func() {
			wait()
			close(finished)
		}()
		select {
		case <-finished:
		case <-time.After(time.Second):
			t.Fatal(msg)
		}
	}
	waitBeat := func(beats <-chan struct{}, msg string) {
		t.Helper()
		select {
		case <-beats:
		case <-time.After(time.Second):
			t.Fatal(msg)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	beats := make(chan struct{}, 64)
	_, done := runHeartbeatLoop(ctx, 2*time.Millisecond, func() {
		select {
		case beats <- struct{}{}:
		default:
		}
	})
	waitBeat(beats, "initial heartbeat missing")
	waitBeat(beats, "periodic heartbeat missing")
	cancel()
	waitTimeout("heartbeat loop did not stop after cancel", func() { <-done })
	for len(beats) > 0 {
		<-beats
	}

	var stopCount atomic.Int64
	stop, stopDone := runHeartbeatLoop(context.Background(), time.Hour, func() {
		stopCount.Add(1)
	})
	if stopCount.Load() != 1 {
		t.Fatal("initial heartbeat missing")
	}
	waitTimeout("heartbeat loop did not stop after stop", stop)
	select {
	case <-stopDone:
	default:
		t.Fatal("heartbeat done signal not closed after stop")
	}
	stop()
	if stopCount.Load() != 1 {
		t.Fatal("heartbeat loop kept recording after stop")
	}
}

func TestWorkflowProviderCancellationRecordsUnknownStateAndHoldsBudget(t *testing.T) {
	inner := &fakeBackend{
		context: ConversationContext{Model: "gpt-approved", Mode: "require_approval", Messages: []provider.Message{{Role: "user", Content: "Hi"}}},
		config:  ProviderConfig{Provider: "openai", Model: "gpt-approved", APIKey: "key", MaxOutputTokens: 128},
	}
	backend := &plainUsageBackend{fakeBackend: inner}
	fake := provider.NewFake(provider.ScriptedResponse{Deltas: []string{"partial"}, Err: context.Canceled})
	store := NewDelegationStore()
	store.Set(23, "delegation")
	result, err := runWorkflowTest(t, &Activities{Backend: backend, Provider: fake, Delegations: store}, RunWorkflowInput{WorkspaceID: 1, ConversationID: 2, RunID: 23, StartIntentID: "i"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "stopped" || result.ErrorCode != "canceled" {
		t.Fatalf("result = %+v", result)
	}
	if inner.failedCode != "canceled" || !inner.failedAmbig {
		t.Fatalf("fail recorded code=%q ambiguous=%v", inner.failedCode, inner.failedAmbig)
	}
	if len(backend.settles) != 1 || backend.settles[0].outcome != "unknown" {
		t.Fatalf("settles = %+v", backend.settles)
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
