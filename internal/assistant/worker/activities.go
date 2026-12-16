package worker

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"example.com/dynamis-code/apps-template/internal/assistant/provider"
)

// DelegationStore holds one-time delegation secrets in worker process memory
// only. A restarted worker has no secret and fails safe, requiring the same
// user to explicitly resume from a fresh session.
type DelegationStore struct {
	mu     sync.Mutex
	values map[int64]string
}

func NewDelegationStore() *DelegationStore {
	return &DelegationStore{values: make(map[int64]string)}
}

func (s *DelegationStore) Set(runID int64, secret string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[runID] = secret
}

func (s *DelegationStore) Get(runID int64) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.values[runID]
	return value, ok
}

func (s *DelegationStore) Delete(runID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.values, runID)
}

type ToolCallHandler interface {
	HandleToolCall(ctx context.Context, ref RunRef, delegation string, call provider.ToolCall) error
}

type Activities struct {
	Backend     Backend
	Provider    provider.Provider
	Delegations *DelegationStore
	ToolCalls   ToolCallHandler
}

func (a *Activities) ExecuteRun(ctx context.Context, ref RunRef) (ActivityOutcome, error) {
	if a.Delegations == nil {
		return ActivityOutcome{Status: "failed", ErrorCode: "authority_expired"}, nil
	}
	delegation, ok := a.Delegations.Get(ref.RunID)
	if !ok || delegation == "" {
		return ActivityOutcome{Status: "failed", ErrorCode: "authority_expired"}, nil
	}
	conversation, err := a.Backend.RunContext(ctx, ref, delegation)
	if err != nil {
		return ActivityOutcome{Status: "failed", ErrorCode: ErrorCode(err)}, nil
	}
	config, err := a.Backend.ProviderConfig(ctx, ref, delegation)
	if err != nil {
		code := ErrorCode(err)
		if !authorityErrorCode(code) {
			_ = a.Backend.Fail(context.WithoutCancel(ctx), ref, delegation, "provider_config_unavailable", false)
		}
		return ActivityOutcome{Status: "failed", ErrorCode: code}, nil
	}
	request := provider.Request{
		Model: config.Model, ReasoningLevel: config.ReasoningLevel,
		Messages: conversation.Messages, Credential: config.APIKey,
		MaxOutputTokens: config.MaxOutputTokens,
	}
	var accumulated string
	_, err = a.Provider.Stream(ctx, request, func(event provider.Event) error {
		switch event.Type {
		case "text_delta":
			if event.Delta == "" {
				return nil
			}
			accumulated += event.Delta
			if appendErr := a.Backend.AppendText(ctx, ref, delegation, event.Delta); appendErr != nil {
				return appendErr
			}
			return nil
		case "tool_call":
			if event.ToolCall == nil {
				return provider.ErrInvalidToolArguments
			}
			if a.ToolCalls == nil {
				return &RemoteError{StatusCode: 403, Code: "tool_not_allowed"}
			}
			return a.ToolCalls.HandleToolCall(ctx, ref, delegation, *event.ToolCall)
		default:
			return nil
		}
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			return ActivityOutcome{Status: "stopped", ErrorCode: "canceled"}, nil
		}
		code := "provider_failed"
		ambiguous := false
		switch {
		case errors.Is(err, provider.ErrInvalidToolArguments):
			code = "invalid_tool_arguments"
		case errors.Is(err, provider.ErrProviderUnavailable):
			code = "provider_unavailable"
		case errors.Is(err, provider.ErrAmbiguousOutcome):
			code = "provider_outcome_unknown"
			ambiguous = true
		default:
			var remote *RemoteError
			if errors.As(err, &remote) {
				code = safeCode(remote.Code)
				if authorityErrorCode(code) {
					return ActivityOutcome{Status: "stopped", ErrorCode: code}, nil
				}
			} else {
				ambiguous = true
				code = "provider_outcome_unknown"
			}
		}
		failCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		_ = a.Backend.Fail(failCtx, ref, delegation, code, ambiguous)
		if ambiguous {
			return ActivityOutcome{Status: "outcome_unknown", ErrorCode: code, Ambiguous: true}, nil
		}
		return ActivityOutcome{Status: "failed", ErrorCode: code}, nil
	}
	completeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := a.Backend.Complete(completeCtx, ref, delegation, accumulated); err != nil {
		return ActivityOutcome{Status: "failed", ErrorCode: ErrorCode(err)}, nil
	}
	a.Delegations.Delete(ref.RunID)
	return ActivityOutcome{Status: "completed"}, nil
}

func authorityErrorCode(code string) bool {
	switch code {
	case "delegation-expired", "delegation-invalid", "authority-revoked", "run-not-active",
		"assistant-activation-blocked", "assistant-unavailable", "session-invalid",
		"worker-authentication-required":
		return true
	}
	return false
}

var _ = json.Marshal
