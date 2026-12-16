package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAIResponsesRequestIsForegroundStoredFalseAndSecretFree(t *testing.T) {
	var requestBody map[string]any
	var gotPath, gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"Hi\"}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"usage\":{\"input_tokens\":3,\"output_tokens\":2}}}\n\n")
	}))
	defer server.Close()

	adapter := &OpenAI{Client: server.Client(), BaseURL: server.URL + "/v1"}
	var streamed strings.Builder
	result, err := adapter.Stream(context.Background(), Request{
		Model: "gpt-approved", Credential: "sk-secret-provider-key", MaxOutputTokens: 128,
		Messages: []Message{{Role: "user", Content: "Hello"}},
	}, func(event Event) error {
		if event.Type == "text_delta" {
			streamed.WriteString(event.Delta)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/responses" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Bearer sk-secret-provider-key" {
		t.Fatalf("authorization header = %q", gotAuth)
	}
	if strings.Contains(gotPath, "sk-secret") {
		t.Fatal("provider key leaked into URL")
	}
	if requestBody["store"] != false || requestBody["stream"] != true || requestBody["background"] != false {
		t.Fatalf("request flags = %#v", requestBody)
	}
	if _, present := requestBody["tools"]; present {
		t.Fatalf("unexpected hosted or tool definitions enabled: %#v", requestBody["tools"])
	}
	if streamed.String() != "Hi" || result.Usage.OutputTokens != 2 || result.StopReason != "completed" {
		t.Fatalf("streamed=%q result=%+v", streamed.String(), result)
	}
}

func TestOpenAIOnlyEmitsCompleteSchemaValidToolCalls(t *testing.T) {
	tools := []ToolDef{{
		Name: "create_note", Description: "Create a note",
		Schema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"],"additionalProperties":false}`),
	}}
	stream := strings.Join([]string{
		`data: {"type":"response.function_call_arguments.delta","delta":"{\"text\":\"part"}`,
		`data: {"type":"response.output_item.done","item":{"type":"function_call","name":"create_note","call_id":"call_1","arguments":"{\"text\":\"partial"}}`,
		`data: {"type":"response.completed","response":{"status":"completed"}}`,
	}, "\n\n") + "\n\n"
	adapter := &OpenAI{Client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: ioNopCloser{strings.NewReader(stream)}, Header: make(http.Header)}, nil
	})}, BaseURL: "https://example.invalid"}
	var emitted []Event
	_, err := adapter.Stream(context.Background(), Request{Model: "m", Credential: "k", Tools: tools}, func(event Event) error {
		emitted = append(emitted, event)
		return nil
	})
	if !errors.Is(err, ErrInvalidToolArguments) {
		t.Fatalf("err = %v, want ErrInvalidToolArguments", err)
	}
	for _, event := range emitted {
		if event.Type == "tool_call" {
			t.Fatalf("partial tool arguments were emitted as executable: %+v", event)
		}
	}

	valid := strings.Join([]string{
		`data: {"type":"response.function_call_arguments.done","arguments":"{\"text\":\"complete\"}"}`,
		`data: {"type":"response.output_item.done","item":{"type":"function_call","name":"create_note","call_id":"call_2","arguments":"{\"text\":\"complete\"}"}}`,
		`data: {"type":"response.completed","response":{"status":"completed"}}`,
		"data: [DONE]",
	}, "\n\n") + "\n\n"
	adapter = &OpenAI{Client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: ioNopCloser{strings.NewReader(valid)}, Header: make(http.Header)}, nil
	})}, BaseURL: "https://example.invalid"}
	emitted = nil
	_, err = adapter.Stream(context.Background(), Request{Model: "m", Credential: "k", Tools: tools}, func(event Event) error {
		emitted = append(emitted, event)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(emitted) != 1 || emitted[0].Type != "tool_call" || emitted[0].ToolCall == nil || emitted[0].ToolCall.Arguments != `{"text":"complete"}` {
		t.Fatalf("emitted = %+v", emitted)
	}
}

func TestOpenAIErrorsDoNotLeakCredentialsAndReportAmbiguousStreams(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream rejected sk-secret-provider-key", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	adapter := &OpenAI{Client: server.Client(), BaseURL: server.URL}
	_, err := adapter.Stream(context.Background(), Request{Model: "m", Credential: "sk-secret-provider-key"}, func(Event) error { return nil })
	if !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("err = %v, want ErrProviderUnavailable", err)
	}
	if strings.Contains(err.Error(), "sk-secret") {
		t.Fatalf("error leaked provider credential: %v", err)
	}

	adapter = &OpenAI{Client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: ioNopCloser{strings.NewReader(`data: {"type":"response.output_text.delta","delta":"partial"}`)}, Header: make(http.Header)}, nil
	})}, BaseURL: "https://example.invalid"}
	_, err = adapter.Stream(context.Background(), Request{Model: "m", Credential: "k"}, func(Event) error { return nil })
	if !errors.Is(err, ErrAmbiguousOutcome) {
		t.Fatalf("truncated stream err = %v, want ErrAmbiguousOutcome", err)
	}
}

func TestOpenAITransportFailureIsAmbiguousAndRejectionsAreDefinitive(t *testing.T) {
	adapter := &OpenAI{Client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("connection reset by peer at internal.example.invalid")
	})}, BaseURL: "https://provider.example.invalid/v1"}
	_, err := adapter.Stream(context.Background(), Request{Model: "m", Credential: "sk-secret", Messages: []Message{{Role: "user", Content: "Hi"}}}, func(Event) error { return nil })
	if !errors.Is(err, ErrAmbiguousOutcome) {
		t.Fatalf("transport err = %v, want ErrAmbiguousOutcome", err)
	}
	if strings.Contains(err.Error(), "internal.example.invalid") || strings.Contains(err.Error(), "sk-secret") {
		t.Fatalf("transport error leaked details: %v", err)
	}

	for _, status := range []int{http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusBadRequest} {
		status := status
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "rejected sk-secret-provider-key", status)
		}))
		adapter := &OpenAI{Client: server.Client(), BaseURL: server.URL}
		_, err := adapter.Stream(context.Background(), Request{Model: "m", Credential: "sk-secret-provider-key"}, func(Event) error { return nil })
		server.Close()
		if !errors.Is(err, ErrProviderRejected) {
			t.Fatalf("status %d err = %v, want ErrProviderRejected", status, err)
		}
		if strings.Contains(err.Error(), "sk-secret") {
			t.Fatalf("status %d error leaked credential: %v", status, err)
		}
	}

	timeoutServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "timeout", http.StatusRequestTimeout)
	}))
	defer timeoutServer.Close()
	adapter = &OpenAI{Client: timeoutServer.Client(), BaseURL: timeoutServer.URL}
	if _, err := adapter.Stream(context.Background(), Request{Model: "m", Credential: "k"}, func(Event) error { return nil }); !errors.Is(err, ErrAmbiguousOutcome) {
		t.Fatalf("408 err = %v, want ErrAmbiguousOutcome", err)
	}

	invalid := &OpenAI{Client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Fatal("invalid request reached transport")
		return nil, nil
	})}, BaseURL: "https://provider.example.invalid"}
	if _, err := invalid.Stream(context.Background(), Request{Credential: "k"}, func(Event) error { return nil }); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("invalid model err = %v, want ErrInvalidRequest", err)
	}
}

func TestOpenAIIncompleteResponsePreservesStopReasonAndUsage(t *testing.T) {
	stream := strings.Join([]string{
		`data: {"type":"response.output_text.delta","delta":"partial"}`,
		`data: {"type":"response.incomplete","response":{"status":"incomplete","usage":{"input_tokens":11,"output_tokens":4}}}`,
	}, "\n\n") + "\n\n"
	adapter := &OpenAI{Client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: ioNopCloser{strings.NewReader(stream)}, Header: make(http.Header)}, nil
	})}, BaseURL: "https://example.invalid"}
	var streamed strings.Builder
	result, err := adapter.Stream(context.Background(), Request{Model: "m", Credential: "k"}, func(event Event) error {
		if event.Type == "text_delta" {
			streamed.WriteString(event.Delta)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if streamed.String() != "partial" || result.StopReason != "incomplete" || result.Usage.InputTokens != 11 || result.Usage.OutputTokens != 4 {
		t.Fatalf("streamed=%q result=%+v", streamed.String(), result)
	}

	missingStatus := `data: {"type":"response.incomplete","response":{"usage":{"input_tokens":1,"output_tokens":1}}}` + "\n\n"
	adapter = &OpenAI{Client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: ioNopCloser{strings.NewReader(missingStatus)}, Header: make(http.Header)}, nil
	})}, BaseURL: "https://example.invalid"}
	result, err = adapter.Stream(context.Background(), Request{Model: "m", Credential: "k"}, func(Event) error { return nil })
	if err != nil || result.StopReason != "incomplete" {
		t.Fatalf("missing-status result=%+v err=%v", result, err)
	}
}

func TestFakeProviderIsDeterministicAndRecordsRequests(t *testing.T) {
	fake := NewFake(ScriptedResponse{Deltas: []string{"A", "B"}}, ScriptedResponse{Err: ErrAmbiguousOutcome})
	var first strings.Builder
	_, err := fake.Stream(context.Background(), Request{Model: "m", Credential: "secret"}, func(event Event) error {
		first.WriteString(event.Delta)
		return nil
	})
	if err != nil || first.String() != "AB" {
		t.Fatalf("first = %q, %v", first.String(), err)
	}
	_, err = fake.Stream(context.Background(), Request{Model: "m"}, func(Event) error { return nil })
	if !errors.Is(err, ErrAmbiguousOutcome) {
		t.Fatalf("second err = %v", err)
	}
	if len(fake.Requests()) != 2 {
		t.Fatalf("requests = %d", len(fake.Requests()))
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type ioNopCloser struct{ *strings.Reader }

func (ioNopCloser) Close() error { return nil }
