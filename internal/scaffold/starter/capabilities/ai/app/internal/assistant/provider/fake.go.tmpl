package provider

import (
	"context"
	"sync"
)

// ScriptedResponse is one deterministic fake-provider response.
type ScriptedResponse struct {
	Deltas         []string
	ThinkingDeltas []string
	Thinking       []ThinkingBlock
	ToolCalls      []ToolCall
	Usage          Usage
	StopReason     string
	Err            error
	// OnStream observes the request and may cancel a simulated interruption.
	OnStream func(context.Context, Request)
}

// Fake is a deterministic in-memory provider seam. It never uses the network.
type Fake struct {
	mu        sync.Mutex
	responses []ScriptedResponse
	requests  []Request
}

func NewFake(responses ...ScriptedResponse) *Fake {
	return &Fake{responses: append([]ScriptedResponse(nil), responses...)}
}

func (f *Fake) Requests() []Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Request, len(f.requests))
	copy(out, f.requests)
	return out
}

func (f *Fake) Stream(ctx context.Context, request Request, emit func(Event) error) (Result, error) {
	f.mu.Lock()
	f.requests = append(f.requests, request)
	var response ScriptedResponse
	if len(f.responses) > 0 {
		response = f.responses[0]
		f.responses = f.responses[1:]
	}
	f.mu.Unlock()
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	if response.OnStream != nil {
		response.OnStream(ctx, request)
	}
	for _, delta := range response.ThinkingDeltas {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		if err := emit(Event{Type: "thinking_delta", Delta: delta}); err != nil {
			return Result{}, err
		}
	}
	for _, delta := range response.Deltas {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		if err := emit(Event{Type: "text_delta", Delta: delta}); err != nil {
			return Result{}, err
		}
	}
	for _, call := range response.ToolCalls {
		if err := emit(Event{Type: "tool_call", ToolCall: &call}); err != nil {
			return Result{}, err
		}
	}
	if response.Err != nil {
		return Result{}, response.Err
	}
	stop := response.StopReason
	if stop == "" {
		stop = "completed"
	}
	return Result{StopReason: stop, Usage: response.Usage, Thinking: response.Thinking}, nil
}
