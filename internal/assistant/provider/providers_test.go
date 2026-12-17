package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpenAICompatibleStreamsTextAndToolCalls(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Hello","tool_calls":[{"id":"call-1","type":"function","function":{"name":"clients_list_v1","arguments":"{\"limit\":1}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":12,"completion_tokens":3}}`))
	}))
	defer server.Close()
	adapter := &OpenAICompatible{Client: server.Client()}
	var text string
	var calls []ToolCall
	result, err := adapter.Stream(context.Background(), Request{
		Provider: "openai_compatible", Model: "mock-model", Credential: "secret", BaseURL: server.URL + "/v1", MaxOutputTokens: 64,
		Messages: []Message{{Role: "user", Content: "Hello"}},
		Tools:    []ToolDef{{Name: "clients_list_v1", Schema: json.RawMessage(`{"type":"object","properties":{}}`)}},
	}, func(event Event) error {
		if event.Type == "text_delta" {
			text += event.Delta
		}
		if event.Type == "tool_call" && event.ToolCall != nil {
			calls = append(calls, *event.ToolCall)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if text != "Hello" || len(calls) != 1 || calls[0].CallID != "call-1" || calls[0].Name != "clients_list_v1" {
		t.Fatalf("events text=%q calls=%+v", text, calls)
	}
	if result.StopReason != "completed" || result.Usage.InputTokens != 12 || result.Usage.OutputTokens != 3 {
		t.Fatalf("result = %+v", result)
	}
	if body["model"] != "mock-model" || body["tools"] == nil {
		t.Fatalf("request body = %#v", body)
	}
}
