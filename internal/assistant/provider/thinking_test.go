package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAIReasoningSummaryAndEncryptedStateRoundTrip(t *testing.T) {
	var firstBody, secondBody map[string]any
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if calls == 1 {
			firstBody = body
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"type\":\"response.reasoning_summary_text.delta\",\"delta\":\"Plan\"}\n\n")
			fmt.Fprint(w, "data: {\"type\":\"response.output_item.done\",\"item\":{\"type\":\"reasoning\",\"id\":\"rs_1\",\"encrypted_content\":\"opaque\",\"summary\":[{\"text\":\"Plan\"}]}}\n\n")
			fmt.Fprint(w, "data: {\"type\":\"response.output_item.done\",\"item\":{\"type\":\"function_call\",\"name\":\"clients_list_v1\",\"call_id\":\"call_1\",\"arguments\":\"{\\\"limit\\\":1}\"}}\n\n")
			fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"usage\":{\"input_tokens\":5,\"output_tokens\":7,\"output_tokens_details\":{\"reasoning_tokens\":3}}}}\n\n")
			return
		}
		secondBody = body
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"Done\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"usage\":{\"input_tokens\":8,\"output_tokens\":2}}}\n\n")
	}))
	defer server.Close()

	adapter := &OpenAI{Client: server.Client(), BaseURL: server.URL + "/v1"}
	tools := []ToolDef{{Name: "clients_list_v1", Schema: json.RawMessage(`{"type":"object","properties":{"limit":{"type":"integer"}},"additionalProperties":false}`)}}
	var thinking strings.Builder
	var callsOut []ToolCall
	result, err := adapter.Stream(context.Background(), Request{
		Model: "gpt-approved", Credential: "k", MaxOutputTokens: 128, ReasoningLevel: "high",
		Messages: []Message{{Role: "user", Content: "List clients"}}, Tools: tools,
	}, func(event Event) error {
		switch event.Type {
		case "thinking_delta":
			thinking.WriteString(event.Delta)
		case "tool_call":
			callsOut = append(callsOut, *event.ToolCall)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if thinking.String() != "Plan" || len(callsOut) != 1 || callsOut[0].CallID != "call_1" {
		t.Fatalf("thinking=%q calls=%+v", thinking.String(), callsOut)
	}
	if result.Usage.ReasoningTokens != 3 || len(result.Thinking) != 1 || result.Thinking[0].Encrypted != "opaque" || result.Thinking[0].ProviderID != "rs_1" {
		t.Fatalf("result=%+v", result)
	}
	reasoning, ok := firstBody["reasoning"].(map[string]any)
	if !ok || reasoning["effort"] != "high" || reasoning["summary"] != "auto" {
		t.Fatalf("reasoning request = %#v", firstBody["reasoning"])
	}
	if includes, _ := firstBody["include"].([]any); len(includes) != 1 || includes[0] != "reasoning.encrypted_content" {
		t.Fatalf("include = %#v", firstBody["include"])
	}

	_, err = adapter.Stream(context.Background(), Request{
		Model: "gpt-approved", Credential: "k", MaxOutputTokens: 128,
		Messages: []Message{
			{Role: "user", Content: "List clients"},
			{Role: "assistant", ToolCalls: callsOut, Thinking: result.Thinking},
			{Role: "tool", ToolCallID: "call_1", Name: "clients_list_v1", Content: "[]"},
		},
		Tools: tools,
	}, func(Event) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	input, _ := secondBody["input"].([]any)
	foundReasoning := false
	for _, raw := range input {
		item, _ := raw.(map[string]any)
		if item["type"] == "reasoning" && item["id"] == "rs_1" && item["encrypted_content"] == "opaque" {
			foundReasoning = true
		}
	}
	if !foundReasoning {
		t.Fatalf("second request did not round-trip reasoning item: %#v", input)
	}
}

func TestAnthropicThinkingBlocksAndBudgetMapping(t *testing.T) {
	var request map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&request)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"thinking","thinking":"Reasoning","signature":"sig-1"},{"type":"redacted_thinking","data":"redacted-1"},{"type":"text","text":"Answer"}],"stop_reason":"end_turn","usage":{"input_tokens":4,"output_tokens":9,"output_tokens_details":{"thinking_tokens":2}}}`))
	}))
	defer server.Close()
	adapter := &Anthropic{Client: server.Client()}
	var thinking strings.Builder
	var text strings.Builder
	result, err := adapter.Stream(context.Background(), Request{
		Model: "claude", Credential: "k", BaseURL: server.URL, MaxOutputTokens: 4096, ReasoningLevel: "low",
		Messages: []Message{{Role: "user", Content: "Hi"}},
	}, func(event Event) error {
		if event.Type == "thinking_delta" {
			thinking.WriteString(event.Delta)
		}
		if event.Type == "text_delta" {
			text.WriteString(event.Delta)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if thinking.String() != "Reasoning" || text.String() != "Answer" {
		t.Fatalf("thinking=%q text=%q", thinking.String(), text.String())
	}
	if len(result.Thinking) != 2 || result.Thinking[0].Signature != "sig-1" || result.Thinking[1].Redacted != "redacted-1" {
		t.Fatalf("thinking blocks = %+v", result.Thinking)
	}
	if result.Usage.ReasoningTokens != 2 {
		t.Fatalf("usage = %+v", result.Usage)
	}
	thinkingConfig, ok := request["thinking"].(map[string]any)
	if !ok || thinkingConfig["type"] != "enabled" || thinkingConfig["budget_tokens"].(float64) != 1024 {
		t.Fatalf("thinking config = %#v", request["thinking"])
	}
}

func TestGeminiThoughtSummarySignatureAndConfig(t *testing.T) {
	var request map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&request)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"Think","thought":true,"thoughtSignature":"sig-g"},{"text":"Answer"}]}}],"usageMetadata":{"promptTokenCount":2,"candidatesTokenCount":3,"thoughtsTokenCount":1}}`))
	}))
	defer server.Close()
	adapter := &Gemini{Client: server.Client()}
	var thinking, text strings.Builder
	result, err := adapter.Stream(context.Background(), Request{
		Model: "gemini-2.5-pro", Credential: "k", BaseURL: server.URL, MaxOutputTokens: 4096, ReasoningLevel: "medium",
		Messages: []Message{{Role: "user", Content: "Hi"}},
	}, func(event Event) error {
		if event.Type == "thinking_delta" {
			thinking.WriteString(event.Delta)
		}
		if event.Type == "text_delta" {
			text.WriteString(event.Delta)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if thinking.String() != "Think" || text.String() != "Answer" {
		t.Fatalf("thinking=%q text=%q", thinking.String(), text.String())
	}
	if len(result.Thinking) != 1 || result.Thinking[0].Signature != "sig-g" || result.Usage.ReasoningTokens != 1 {
		t.Fatalf("result = %+v", result)
	}
	config, _ := request["generationConfig"].(map[string]any)
	thinkingConfig, _ := config["thinkingConfig"].(map[string]any)
	if thinkingConfig["includeThoughts"] != true {
		t.Fatalf("thinkingConfig = %#v", thinkingConfig)
	}
}

func TestBedrockClaudeThinkingRequestAndResponse(t *testing.T) {
	var body map[string]any
	stream := `{"output":{"message":{"content":[{"reasoningContent":{"reasoningText":{"text":"Reasoning","signature":"sig-b"}}},{"text":"Answer"},{"toolUse":{"toolUseId":"call-1","name":"clients_list_v1","input":{"limit":1}}}]}},"stopReason":"tool_use","usage":{"inputTokens":3,"outputTokens":7}}`
	adapter := &Bedrock{Client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		return &http.Response{StatusCode: 200, Body: ioNopCloser{strings.NewReader(stream)}, Header: make(http.Header)}, nil
	})}}
	var thinking, text strings.Builder
	var calls []ToolCall
	result, err := adapter.Stream(context.Background(), Request{
		Model: "anthropic.claude-v4", Region: "us-east-1", AccessKeyID: "ak", SecretAccessKey: "sk",
		MaxOutputTokens: 8192, ReasoningLevel: "medium", Messages: []Message{{Role: "user", Content: "Hi"}},
	}, func(event Event) error {
		switch event.Type {
		case "thinking_delta":
			thinking.WriteString(event.Delta)
		case "text_delta":
			text.WriteString(event.Delta)
		case "tool_call":
			calls = append(calls, *event.ToolCall)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if thinking.String() != "Reasoning" || text.String() != "Answer" || len(calls) != 1 || calls[0].CallID != "call-1" {
		t.Fatalf("thinking=%q text=%q calls=%+v", thinking.String(), text.String(), calls)
	}
	if len(result.Thinking) != 1 || result.Thinking[0].Signature != "sig-b" {
		t.Fatalf("thinking blocks = %+v", result.Thinking)
	}
	extra, _ := body["additionalModelRequestFields"].(map[string]any)
	thinkingConfig, _ := extra["thinking"].(map[string]any)
	if thinkingConfig["type"] != "enabled" || thinkingConfig["budget_tokens"].(float64) != 4096 {
		t.Fatalf("thinking request = %#v", body["additionalModelRequestFields"])
	}
}

func TestOpenAICompatibleReasoningFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK","reasoning_content":"thought"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":2,"completion_tokens_details":{"reasoning_tokens":1}}}`))
	}))
	defer server.Close()
	adapter := &OpenAICompatible{Client: server.Client()}
	var thinking, text strings.Builder
	result, err := adapter.Stream(context.Background(), Request{
		Provider: "openrouter", Model: "m", Credential: "k", BaseURL: server.URL, MaxOutputTokens: 64,
		ReasoningLevel: "high", Messages: []Message{{Role: "user", Content: "Hi"}},
	}, func(event Event) error {
		if event.Type == "thinking_delta" {
			thinking.WriteString(event.Delta)
		}
		if event.Type == "text_delta" {
			text.WriteString(event.Delta)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if thinking.String() != "thought" || text.String() != "OK" || result.Usage.ReasoningTokens != 1 {
		t.Fatalf("thinking=%q text=%q result=%+v", thinking.String(), text.String(), result)
	}
}
