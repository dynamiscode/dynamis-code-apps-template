package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGeminiToolCallIDs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[
			{"functionCall":{"name":"list","args":{}}},
			{"functionCall":{"name":"list"}},
			{"functionCall":{"id":"provider-call","name":"list","args":{}}}
		]}}]}`))
	}))
	defer server.Close()
	adapter := &Gemini{Client: server.Client()}
	request := Request{BaseURL: server.URL, Model: "gemini", Credential: "test"}

	collect := func() []ToolCall {
		t.Helper()
		var calls []ToolCall
		_, err := adapter.Stream(context.Background(), request, func(event Event) error {
			if event.ToolCall != nil {
				calls = append(calls, *event.ToolCall)
			}
			return nil
		})
		if err != nil || len(calls) != 3 {
			t.Fatalf("Gemini calls = %+v, err = %v", calls, err)
		}
		return calls
	}
	calls, replay := collect(), collect()
	for i, call := range calls {
		if call.Arguments != "{}" || call.CallID == "" || call.CallID != replay[i].CallID {
			t.Fatalf("call %d = %+v, replay = %+v", i, call, replay[i])
		}
	}
	if calls[0].CallID == calls[1].CallID || calls[0].CallID == calls[2].CallID ||
		calls[1].CallID == calls[2].CallID || calls[2].CallID != "provider-call" {
		t.Fatalf("Gemini call IDs = %+v", calls)
	}
}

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
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Hello","tool_calls":[{"id":"call-1","type":"function","function":{"name":"clients_list","arguments":"{\"limit\":1}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":12,"completion_tokens":3}}`))
	}))
	defer server.Close()
	adapter := &OpenAICompatible{Client: server.Client()}
	var text string
	var calls []ToolCall
	result, err := adapter.Stream(context.Background(), Request{
		Provider: "openai_compatible", Model: "mock-model", Credential: "secret", BaseURL: server.URL + "/v1", MaxOutputTokens: 64,
		Messages: []Message{{Role: "user", Content: "Hello"}},
		Tools:    []ToolDef{{Name: "clients_list", Schema: json.RawMessage(`{"type":"object","properties":{}}`)}},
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
	if text != "Hello" || len(calls) != 1 || calls[0].CallID != "call-1" || calls[0].Name != "clients_list" {
		t.Fatalf("events text=%q calls=%+v", text, calls)
	}
	if result.StopReason != "completed" || result.Usage.InputTokens != 12 || result.Usage.OutputTokens != 3 {
		t.Fatalf("result = %+v", result)
	}
	if body["model"] != "mock-model" || body["tools"] == nil {
		t.Fatalf("request body = %#v", body)
	}
}
