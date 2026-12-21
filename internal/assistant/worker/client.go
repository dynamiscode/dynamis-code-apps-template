package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/assistant/provider"
)

// HTTPBackend calls the Go UI backend's private worker operations with the
// dedicated worker service credential and the backend-issued delegation. It
// never supplies an actor ID or accesses product tables.
type providerConfigResponse struct {
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	ReasoningLevel   string `json:"reasoningLevel"`
	APIKey           string `json:"apiKey"`
	BaseURL          string `json:"baseUrl"`
	Endpoint         string `json:"endpoint"`
	Region           string `json:"region"`
	Deployment       string `json:"deployment"`
	AccessKeyID      string `json:"accessKeyId"`
	SecretAccessKey  string `json:"secretAccessKey"`
	TraitsKnown      bool   `json:"traitsKnown"`
	Tools            bool   `json:"tools"`
	Vision           bool   `json:"vision"`
	StructuredOutput bool   `json:"structuredOutput"`
	MaxOutputTokens  int    `json:"maxOutputTokens"`
	RequestKey       string `json:"requestKey"`
}

func (r providerConfigResponse) config() ProviderConfig {
	return ProviderConfig{
		Provider: r.Provider, Model: r.Model, ReasoningLevel: r.ReasoningLevel, APIKey: r.APIKey,
		BaseURL: r.BaseURL, Endpoint: r.Endpoint, Region: r.Region, Deployment: r.Deployment,
		AccessKeyID: r.AccessKeyID, SecretAccessKey: r.SecretAccessKey,
		TraitsKnown: r.TraitsKnown, Tools: r.Tools, Vision: r.Vision, StructuredOutput: r.StructuredOutput,
		MaxOutputTokens: r.MaxOutputTokens, RequestKey: r.RequestKey,
	}
}

type HTTPBackend struct {
	BaseURL    string
	Credential string
	Client     *http.Client
}

func NewHTTPBackend(baseURL, credential string) *HTTPBackend {
	return &HTTPBackend{BaseURL: strings.TrimRight(baseURL, "/"), Credential: credential, Client: &http.Client{Timeout: 30 * time.Second}}
}

func (b *HTTPBackend) client() *http.Client {
	if b.Client != nil {
		return b.Client
	}
	return http.DefaultClient
}

func (b *HTTPBackend) post(ctx context.Context, path string, ref RunRef, delegation string, body any, out any) error {
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, b.BaseURL+path, bytes.NewReader(encoded))
	if err != nil {
		return &RemoteError{Code: "backend_unavailable"}
	}
	request.Header.Set("Authorization", "Bearer "+b.Credential)
	request.Header.Set("X-Assistant-Delegation", delegation)
	request.Header.Set("Content-Type", "application/json")
	response, err := b.client().Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &RemoteError{Code: "backend_unavailable"}
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var problem struct {
			Code string `json:"code"`
		}
		_ = json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&problem)
		return &RemoteError{StatusCode: response.StatusCode, Code: problem.Code}
	}
	if out != nil && response.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(io.LimitReader(response.Body, 2*1024*1024)).Decode(out); err != nil {
			return &RemoteError{Code: "backend_response_invalid"}
		}
	}
	return nil
}

func runBody(ref RunRef) map[string]any {
	return map[string]any{"workspaceId": ref.WorkspaceID, "conversationId": ref.ConversationID, "runId": ref.RunID}
}

func runPath(ref RunRef, suffix string) string {
	return "/worker/runs/" + strconv.FormatInt(ref.RunID, 10) + "/" + suffix
}

func (b *HTTPBackend) RunContext(ctx context.Context, ref RunRef, delegation string) (ConversationContext, error) {
	var response struct {
		Provider string             `json:"provider"`
		Model    string             `json:"model"`
		Mode     string             `json:"mode"`
		Policy   string             `json:"policy"`
		Guidance []string           `json:"guidance"`
		Tools    []provider.ToolDef `json:"tools"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
			Status  string `json:"status"`
		} `json:"messages"`
		ProviderState json.RawMessage `json:"providerState"`
		References    []struct {
			Kind      string          `json:"kind"`
			Type      string          `json:"type"`
			Available bool            `json:"available"`
			Label     string          `json:"label"`
			Summary   string          `json:"summary"`
			Query     string          `json:"query"`
			Context   json.RawMessage `json:"context"`
		} `json:"references"`
	}
	if err := b.post(ctx, runPath(ref, "context"), ref, delegation, runBody(ref), &response); err != nil {
		return ConversationContext{}, err
	}
	messages := make([]provider.Message, 0, len(response.Messages))
	for _, message := range response.Messages {
		if message.Content == "" {
			continue
		}
		if message.Role == "user" || (message.Role == "assistant" && message.Status == "complete") {
			messages = append(messages, provider.Message{Role: message.Role, Content: message.Content})
		}
	}
	references := make([]string, 0, len(response.References))
	for _, reference := range response.References {
		payload := map[string]any{"kind": reference.Kind, "type": reference.Type, "available": reference.Available}
		if reference.Available {
			payload["label"] = reference.Label
			payload["summary"] = reference.Summary
			if reference.Query != "" {
				payload["query"] = reference.Query
			}
			if len(reference.Context) > 0 && json.Valid(reference.Context) {
				payload["data"] = reference.Context
			}
		} else {
			payload["note"] = "Reference is unavailable; no data is provided."
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			continue
		}
		references = append(references, string(encoded))
	}
	return ConversationContext{
		Provider: response.Provider, Model: response.Model, Messages: messages, Mode: response.Mode,
		Policy: response.Policy, Guidance: response.Guidance, Tools: response.Tools,
		References: references, ProviderState: response.ProviderState,
	}, nil
}

func (b *HTTPBackend) BeginTool(ctx context.Context, ref RunRef, delegation string, call provider.ToolCall) (ToolCallState, error) {
	body := runBody(ref)
	body["callId"] = call.CallID
	body["toolName"] = call.Name
	body["arguments"] = json.RawMessage(call.Arguments)
	var response ToolCallState
	if err := b.post(ctx, runPath(ref, "tools/begin"), ref, delegation, body, &response); err != nil {
		return ToolCallState{}, err
	}
	return response, nil
}

func (b *HTTPBackend) ExecuteTool(ctx context.Context, ref RunRef, delegation, callID string) (ToolCallState, error) {
	body := runBody(ref)
	body["callId"] = callID
	var response ToolCallState
	if err := b.post(ctx, runPath(ref, "tools/execute"), ref, delegation, body, &response); err != nil {
		return ToolCallState{}, err
	}
	return response, nil
}

func (b *HTTPBackend) ProviderConfig(ctx context.Context, ref RunRef, delegation string) (ProviderConfig, error) {
	var response providerConfigResponse
	if err := b.post(ctx, runPath(ref, "provider-config"), ref, delegation, runBody(ref), &response); err != nil {
		return ProviderConfig{}, err
	}
	return response.config(), nil
}

func (b *HTTPBackend) AppendThinking(ctx context.Context, ref RunRef, delegation, requestKey, text string) error {
	body := runBody(ref)
	body["requestKey"] = requestKey
	body["text"] = text
	return b.post(ctx, runPath(ref, "thinking"), ref, delegation, body, nil)
}

func (b *HTTPBackend) CompleteThinking(ctx context.Context, ref RunRef, delegation, requestKey string) error {
	body := runBody(ref)
	body["requestKey"] = requestKey
	return b.post(ctx, runPath(ref, "thinking/complete"), ref, delegation, body, nil)
}

func (b *HTTPBackend) SaveReasoningState(ctx context.Context, ref RunRef, delegation string, state json.RawMessage) error {
	body := runBody(ref)
	body["state"] = state
	return b.post(ctx, runPath(ref, "provider-state"), ref, delegation, body, nil)
}

func (b *HTTPBackend) AppendText(ctx context.Context, ref RunRef, delegation, text string) error {
	body := runBody(ref)
	body["text"] = text
	return b.post(ctx, runPath(ref, "events"), ref, delegation, body, nil)
}

func (b *HTTPBackend) Complete(ctx context.Context, ref RunRef, delegation, text string) error {
	body := runBody(ref)
	body["text"] = text
	return b.post(ctx, runPath(ref, "complete"), ref, delegation, body, nil)
}

func (b *HTTPBackend) Fail(ctx context.Context, ref RunRef, delegation, code string, ambiguous bool) error {
	body := runBody(ref)
	body["code"] = code
	body["ambiguous"] = ambiguous
	return b.post(ctx, runPath(ref, "fail"), ref, delegation, body, nil)
}

func (b *HTTPBackend) RecordOperation(ctx context.Context, ref RunRef, delegation, operationID, operation string, arguments json.RawMessage, outcome string, unknown bool) (bool, error) {
	body := runBody(ref)
	body["operationId"] = operationID
	body["operation"] = operation
	body["arguments"] = arguments
	body["outcome"] = outcome
	body["unknown"] = unknown
	var response struct {
		Replayed bool `json:"replayed"`
	}
	if err := b.post(ctx, runPath(ref, "operations"), ref, delegation, body, &response); err != nil {
		return false, err
	}
	return response.Replayed, nil
}

func (b *HTTPBackend) ReserveModelRequest(ctx context.Context, ref RunRef, delegation, requestKey string, promptBytes int64) (ProviderConfig, error) {
	body := runBody(ref)
	body["requestKey"] = requestKey
	body["promptBytes"] = promptBytes
	var response providerConfigResponse
	if err := b.post(ctx, runPath(ref, "budget/reserve"), ref, delegation, body, &response); err != nil {
		return ProviderConfig{}, err
	}
	return response.config(), nil
}

func (b *HTTPBackend) SettleModelRequest(ctx context.Context, ref RunRef, delegation, requestKey, outcome string, usage provider.Usage, actualCents *int64, reason string) error {
	body := runBody(ref)
	body["requestKey"] = requestKey
	body["outcome"] = outcome
	body["inputTokens"] = usage.InputTokens
	body["outputTokens"] = usage.OutputTokens
	body["reasoningTokens"] = usage.ReasoningTokens
	if actualCents != nil {
		body["actualCents"] = *actualCents
		body["actualKnown"] = true
	}
	body["reason"] = reason
	return b.post(ctx, runPath(ref, "budget/settle"), ref, delegation, body, nil)
}

var _ Backend = (*HTTPBackend)(nil)
var _ ThinkingBackend = (*HTTPBackend)(nil)
var _ ReasoningStateBackend = (*HTTPBackend)(nil)

var _ ToolBackend = (*HTTPBackend)(nil)

var _ UsageBackend = (*HTTPBackend)(nil)
