package provider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// OpenAICompatible adapts chat-completions style providers (OpenRouter,
// Mistral, xAI and custom compatible endpoints). It emits a single final text
// and tool-call event set; callers still receive the same streaming contract.
type OpenAICompatible struct {
	Client *http.Client
}

func (o *OpenAICompatible) endpoint(request Request) (string, map[string]string, error) {
	headers := map[string]string{"Content-Type": "application/json"}
	if request.Provider == "azure_openai" {
		base := strings.TrimRight(request.Endpoint, "/")
		if base == "" {
			return "", nil, ErrInvalidRequest
		}
		apiVersion := "2024-06-01"
		deployment := request.Deployment
		if deployment == "" {
			deployment = request.Model
		}
		if deployment == "" {
			return "", nil, ErrInvalidRequest
		}
		endpoint := base + "/openai/deployments/" + url.PathEscape(deployment) + "/chat/completions?api-version=" + apiVersion
		headers["api-key"] = request.Credential
		return endpoint, headers, nil
	}
	base := strings.TrimRight(request.BaseURL, "/")
	if base == "" {
		switch request.Provider {
		case "openrouter":
			base = "https://openrouter.ai/api/v1"
		case "mistral":
			base = "https://api.mistral.ai/v1"
		case "xai":
			base = "https://api.x.ai/v1"
		case "openai":
			base = "https://api.openai.com/v1"
		default:
			return "", nil, ErrInvalidRequest
		}
	}
	headers["Authorization"] = "Bearer " + request.Credential
	return base + "/chat/completions", headers, nil
}

func (o *OpenAICompatible) Stream(ctx context.Context, request Request, emit func(Event) error) (Result, error) {
	if strings.TrimSpace(request.Credential) == "" && request.Endpoint == "" {
		return Result{}, ErrProviderUnavailable
	}
	if request.Model == "" {
		return Result{}, fmt.Errorf("%w: provider model is required", ErrInvalidRequest)
	}
	endpoint, headers, err := o.endpoint(request)
	if err != nil {
		return Result{}, err
	}
	body := map[string]any{
		"model":      request.Model,
		"messages":   chatMessages(request.Messages),
		"max_tokens": request.MaxOutputTokens,
		"stream":     false,
	}
	if len(request.Tools) > 0 {
		tools := make([]map[string]any, 0, len(request.Tools))
		for _, tool := range request.Tools {
			var schema any
			if len(tool.Schema) > 0 {
				if json.Unmarshal(tool.Schema, &schema) != nil {
					return Result{}, fmt.Errorf("%w: provider tool schema is invalid", ErrInvalidRequest)
				}
			} else {
				schema = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			tools = append(tools, map[string]any{"type": "function", "function": map[string]any{
				"name": tool.Name, "description": tool.Description, "parameters": schema,
			}})
		}
		body["tools"] = tools
		body["tool_choice"] = "auto"
	}
	if request.ReasoningLevel != "" {
		if request.Provider == "openrouter" {
			body["reasoning"] = map[string]any{"effort": request.ReasoningLevel}
		} else {
			body["reasoning_effort"] = request.ReasoningLevel
		}
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return Result{}, ErrInvalidRequest
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encoded))
	if err != nil {
		return Result{}, ErrInvalidRequest
	}
	for key, value := range headers {
		httpRequest.Header.Set(key, value)
	}
	httpRequest.Header.Set("Accept", "application/json")
	client := o.Client
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(httpRequest)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{}, fmt.Errorf("%w: transport error after request dispatch", ErrAmbiguousOutcome)
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return Result{}, fmt.Errorf("%w: provider response could not be read", ErrAmbiguousOutcome)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		if response.StatusCode == http.StatusRequestTimeout {
			return Result{}, fmt.Errorf("%w: provider request timed out", ErrAmbiguousOutcome)
		}
		if response.StatusCode >= 500 {
			return Result{}, ErrProviderUnavailable
		}
		return Result{}, fmt.Errorf("%w (status %d)", ErrProviderRejected, response.StatusCode)
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content          string           `json:"content"`
				Reasoning        string           `json:"reasoning"`
				ReasoningContent string           `json:"reasoning_content"`
				ReasoningDetails []map[string]any `json:"reasoning_details"`
				ToolCalls        []struct {
					ID       string `json:"id"`
					Type     string `json:"type"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens      int `json:"prompt_tokens"`
			CompletionTokens  int `json:"completion_tokens"`
			CompletionDetails struct {
				ReasoningTokens int `json:"reasoning_tokens"`
			} `json:"completion_tokens_details"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil || len(parsed.Choices) == 0 {
		return Result{}, ErrProviderUnavailable
	}
	choice := parsed.Choices[0]
	thinkingText := strings.TrimSpace(choice.Message.ReasoningContent)
	if thinkingText == "" {
		thinkingText = strings.TrimSpace(choice.Message.Reasoning)
	}
	if thinkingText == "" {
		parts := make([]string, 0, len(choice.Message.ReasoningDetails))
		for _, detail := range choice.Message.ReasoningDetails {
			for _, key := range []string{"text", "summary"} {
				if value, ok := detail[key].(string); ok && strings.TrimSpace(value) != "" {
					parts = append(parts, strings.TrimSpace(value))
					break
				}
			}
		}
		thinkingText = strings.Join(parts, "\n")
	}
	if thinkingText != "" {
		if err := emit(Event{Type: "thinking_delta", Delta: thinkingText}); err != nil {
			return Result{}, err
		}
	}
	var thinking []ThinkingBlock
	if thinkingText != "" {
		thinking = append(thinking, ThinkingBlock{Text: thinkingText})
	}
	if choice.Message.Content != "" {
		if err := emit(Event{Type: "text_delta", Delta: choice.Message.Content}); err != nil {
			return Result{}, err
		}
	}
	stop := "completed"
	for _, call := range choice.Message.ToolCalls {
		if call.Function.Name == "" {
			continue
		}
		stop = "completed"
		callID := call.ID
		if callID == "" {
			callID = call.Function.Name
		}
		if err := emit(Event{Type: "tool_call", ToolCall: &ToolCall{CallID: callID, Name: call.Function.Name, Arguments: call.Function.Arguments}}); err != nil {
			return Result{}, err
		}
	}
	return Result{StopReason: stop, Usage: Usage{
		InputTokens: parsed.Usage.PromptTokens, OutputTokens: parsed.Usage.CompletionTokens,
		ReasoningTokens: parsed.Usage.CompletionDetails.ReasoningTokens,
	}, Thinking: thinking}, nil
}

func chatMessages(messages []Message) []map[string]any {
	result := make([]map[string]any, 0, len(messages))
	for _, message := range messages {
		entry := map[string]any{"role": message.Role, "content": message.Content}
		if message.Role == "tool" {
			entry["role"] = "tool"
			entry["tool_call_id"] = message.ToolCallID
			if message.Name != "" {
				entry["name"] = message.Name
			}
		}
		if len(message.ToolCalls) > 0 {
			calls := make([]map[string]any, 0, len(message.ToolCalls))
			for _, call := range message.ToolCalls {
				calls = append(calls, map[string]any{"id": call.CallID, "type": "function", "function": map[string]any{"name": call.Name, "arguments": call.Arguments}})
			}
			entry["tool_calls"] = calls
		}
		result = append(result, entry)
	}
	return result
}

func reasoningBudget(level string, maxOutput int) int {
	if strings.TrimSpace(level) == "" {
		return 0
	}
	budget := 2048
	switch strings.ToLower(level) {
	case "minimal", "low":
		budget = 1024
	case "medium":
		budget = 4096
	case "high":
		budget = 8192
	case "xhigh", "max":
		budget = 16384
	}
	if maxOutput > 0 && budget >= maxOutput {
		budget = maxOutput - 1024
	}
	if budget < 1024 {
		return 0
	}
	return budget
}

// Anthropic implements the Messages API adapter.
type Anthropic struct{ Client *http.Client }

func (a *Anthropic) Stream(ctx context.Context, request Request, emit func(Event) error) (Result, error) {
	if request.Credential == "" {
		return Result{}, ErrProviderUnavailable
	}
	var system []string
	messages := make([]map[string]any, 0, len(request.Messages))
	for _, message := range request.Messages {
		switch message.Role {
		case "system", "developer":
			if message.Content != "" {
				system = append(system, message.Content)
			}
		case "tool":
			messages = append(messages, map[string]any{"role": "user", "content": []map[string]any{{"type": "tool_result", "tool_use_id": message.ToolCallID, "content": message.Content}}})
		case "assistant":
			content := make([]map[string]any, 0)
			for _, thinking := range message.Thinking {
				if thinking.Redacted != "" {
					content = append(content, map[string]any{"type": "redacted_thinking", "data": thinking.Redacted})
				} else if thinking.Text != "" || thinking.Signature != "" {
					content = append(content, map[string]any{"type": "thinking", "thinking": thinking.Text, "signature": thinking.Signature})
				}
			}
			if message.Content != "" {
				content = append(content, map[string]any{"type": "text", "text": message.Content})
			}
			for _, call := range message.ToolCalls {
				var input any = map[string]any{}
				_ = json.Unmarshal([]byte(call.Arguments), &input)
				content = append(content, map[string]any{"type": "tool_use", "id": call.CallID, "name": call.Name, "input": input})
			}
			if len(content) > 0 {
				messages = append(messages, map[string]any{"role": "assistant", "content": content})
			}
		default:
			messages = append(messages, map[string]any{"role": "user", "content": message.Content})
		}
	}
	body := map[string]any{
		"model": request.Model, "max_tokens": request.MaxOutputTokens, "messages": messages,
	}
	if len(system) > 0 {
		body["system"] = strings.Join(system, "\n\n")
	}
	if len(request.Tools) > 0 {
		tools := make([]map[string]any, 0, len(request.Tools))
		for _, tool := range request.Tools {
			var schema any = map[string]any{"type": "object", "properties": map[string]any{}}
			if len(tool.Schema) > 0 {
				_ = json.Unmarshal(tool.Schema, &schema)
			}
			tools = append(tools, map[string]any{"name": tool.Name, "description": tool.Description, "input_schema": schema})
		}
		body["tools"] = tools
	}
	if budget := reasoningBudget(request.ReasoningLevel, request.MaxOutputTokens); budget > 0 {
		body["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
	}
	base := strings.TrimRight(request.BaseURL, "/")
	if base == "" {
		base = "https://api.anthropic.com"
	}
	encoded, _ := json.Marshal(body)
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/messages", bytes.NewReader(encoded))
	if err != nil {
		return Result{}, ErrInvalidRequest
	}
	httpRequest.Header.Set("x-api-key", request.Credential)
	httpRequest.Header.Set("anthropic-version", "2023-06-01")
	httpRequest.Header.Set("content-type", "application/json")
	client := a.Client
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(httpRequest)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{}, fmt.Errorf("%w: transport error after request dispatch", ErrAmbiguousOutcome)
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return Result{}, fmt.Errorf("%w: provider response could not be read", ErrAmbiguousOutcome)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		if response.StatusCode >= 500 {
			return Result{}, ErrProviderUnavailable
		}
		return Result{}, fmt.Errorf("%w (status %d)", ErrProviderRejected, response.StatusCode)
	}
	var parsed struct {
		Content []struct {
			Type      string          `json:"type"`
			Text      string          `json:"text"`
			Thinking  string          `json:"thinking"`
			Signature string          `json:"signature"`
			Data      string          `json:"data"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Input     json.RawMessage `json:"input"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
		Usage      struct {
			InputTokens         int `json:"input_tokens"`
			OutputTokens        int `json:"output_tokens"`
			OutputTokensDetails struct {
				ThinkingTokens int `json:"thinking_tokens"`
			} `json:"output_tokens_details"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return Result{}, ErrProviderUnavailable
	}
	stop := "completed"
	thinking := make([]ThinkingBlock, 0)
	for _, block := range parsed.Content {
		switch block.Type {
		case "thinking":
			if block.Thinking != "" {
				if err := emit(Event{Type: "thinking_delta", Delta: block.Thinking}); err != nil {
					return Result{}, err
				}
			}
			thinking = append(thinking, ThinkingBlock{Text: block.Thinking, Signature: block.Signature})
		case "redacted_thinking":
			thinking = append(thinking, ThinkingBlock{Redacted: block.Data})
		case "text":
			if block.Text != "" {
				if err := emit(Event{Type: "text_delta", Delta: block.Text}); err != nil {
					return Result{}, err
				}
			}
		case "tool_use":
			stop = "completed"
			args := string(block.Input)
			if args == "" {
				args = "{}"
			}
			if err := emit(Event{Type: "tool_call", ToolCall: &ToolCall{CallID: block.ID, Name: block.Name, Arguments: args}}); err != nil {
				return Result{}, err
			}
		}
	}
	return Result{StopReason: stop, Usage: Usage{
		InputTokens: parsed.Usage.InputTokens, OutputTokens: parsed.Usage.OutputTokens,
		ReasoningTokens: parsed.Usage.OutputTokensDetails.ThinkingTokens,
	}, Thinking: thinking}, nil
}

// Gemini implements the Google Generative Language API adapter.
type Gemini struct{ Client *http.Client }

func (g *Gemini) Stream(ctx context.Context, request Request, emit func(Event) error) (Result, error) {
	if request.Credential == "" {
		return Result{}, ErrProviderUnavailable
	}
	contents := make([]map[string]any, 0)
	var systemParts []string
	for _, message := range request.Messages {
		switch message.Role {
		case "system", "developer":
			if message.Content != "" {
				systemParts = append(systemParts, message.Content)
			}
		case "tool":
			contents = append(contents, map[string]any{"role": "user", "parts": []map[string]any{{"functionResponse": map[string]any{"name": message.Name, "response": map[string]any{"content": message.Content}}}}})
		case "assistant":
			parts := make([]map[string]any, 0)
			for _, thinking := range message.Thinking {
				if thinking.Text != "" || thinking.Signature != "" {
					part := map[string]any{"text": thinking.Text, "thought": true}
					if thinking.Signature != "" {
						part["thoughtSignature"] = thinking.Signature
					}
					parts = append(parts, part)
				}
			}
			if message.Content != "" {
				parts = append(parts, map[string]any{"text": message.Content})
			}
			for _, call := range message.ToolCalls {
				var args any = map[string]any{}
				_ = json.Unmarshal([]byte(call.Arguments), &args)
				part := map[string]any{"functionCall": map[string]any{"name": call.Name, "args": args}}
				if call.Signature != "" {
					part["thoughtSignature"] = call.Signature
				}
				parts = append(parts, part)
			}
			if len(parts) > 0 {
				contents = append(contents, map[string]any{"role": "model", "parts": parts})
			}
		default:
			contents = append(contents, map[string]any{"role": "user", "parts": []map[string]any{{"text": message.Content}}})
		}
	}
	generationConfig := map[string]any{"maxOutputTokens": request.MaxOutputTokens}
	if request.ReasoningLevel != "" {
		thinkingConfig := map[string]any{"includeThoughts": true}
		if strings.Contains(strings.ToLower(request.Model), "gemini-3") {
			thinkingConfig["thinkingLevel"] = strings.ToLower(request.ReasoningLevel)
		} else if budget := reasoningBudget(request.ReasoningLevel, request.MaxOutputTokens); budget > 0 {
			thinkingConfig["thinkingBudget"] = budget
		}
		generationConfig["thinkingConfig"] = thinkingConfig
	}
	body := map[string]any{"contents": contents, "generationConfig": generationConfig}
	if len(systemParts) > 0 {
		body["systemInstruction"] = map[string]any{"parts": []map[string]any{{"text": strings.Join(systemParts, "\n\n")}}}
	}
	if len(request.Tools) > 0 {
		declarations := make([]map[string]any, 0, len(request.Tools))
		for _, tool := range request.Tools {
			var schema any = map[string]any{"type": "object", "properties": map[string]any{}}
			if len(tool.Schema) > 0 {
				_ = json.Unmarshal(tool.Schema, &schema)
			}
			declarations = append(declarations, map[string]any{"name": tool.Name, "description": tool.Description, "parameters": schema})
		}
		body["tools"] = []map[string]any{{"functionDeclarations": declarations}}
	}
	base := strings.TrimRight(request.BaseURL, "/")
	if base == "" {
		base = "https://generativelanguage.googleapis.com/v1beta"
	}
	endpoint := base + "/models/" + url.PathEscape(request.Model) + ":generateContent?key=" + url.QueryEscape(request.Credential)
	encoded, _ := json.Marshal(body)
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encoded))
	if err != nil {
		return Result{}, ErrInvalidRequest
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	client := g.Client
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(httpRequest)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{}, fmt.Errorf("%w: transport error after request dispatch", ErrAmbiguousOutcome)
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return Result{}, fmt.Errorf("%w: provider response could not be read", ErrAmbiguousOutcome)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		if response.StatusCode >= 500 {
			return Result{}, ErrProviderUnavailable
		}
		return Result{}, fmt.Errorf("%w (status %d)", ErrProviderRejected, response.StatusCode)
	}
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text             string `json:"text"`
					Thought          bool   `json:"thought"`
					ThoughtSignature string `json:"thoughtSignature"`
					FunctionCall     *struct {
						ID   string          `json:"id"`
						Name string          `json:"name"`
						Args json.RawMessage `json:"args"`
					} `json:"functionCall"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
			ThoughtsTokenCount   int `json:"thoughtsTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil || len(parsed.Candidates) == 0 {
		return Result{}, ErrProviderUnavailable
	}
	stop := "completed"
	thinking := make([]ThinkingBlock, 0)
	var fallbackPrefix string
	for i, part := range parsed.Candidates[0].Content.Parts {
		if part.Thought {
			if part.Text != "" {
				if err := emit(Event{Type: "thinking_delta", Delta: part.Text}); err != nil {
					return Result{}, err
				}
			}
			thinking = append(thinking, ThinkingBlock{Text: part.Text, Signature: part.ThoughtSignature})
		} else if part.ThoughtSignature != "" && part.FunctionCall == nil {
			thinking = append(thinking, ThinkingBlock{Signature: part.ThoughtSignature})
		}
		if !part.Thought && part.Text != "" {
			if err := emit(Event{Type: "text_delta", Delta: part.Text}); err != nil {
				return Result{}, err
			}
		}
		if part.FunctionCall != nil {
			stop = "completed"
			args := string(part.FunctionCall.Args)
			if args == "" {
				args = "{}"
			}
			id := part.FunctionCall.ID
			if id == "" {
				if fallbackPrefix == "" {
					fallbackPrefix = fmt.Sprintf("gemini-%x", sha256.Sum256(encoded))
				}
				id = fmt.Sprintf("%s-%d", fallbackPrefix, i)
			}
			if err := emit(Event{Type: "tool_call", ToolCall: &ToolCall{CallID: id, Name: part.FunctionCall.Name, Arguments: args, Signature: part.ThoughtSignature}}); err != nil {
				return Result{}, err
			}
		}
	}
	return Result{StopReason: stop, Usage: Usage{
		InputTokens: parsed.UsageMetadata.PromptTokenCount, OutputTokens: parsed.UsageMetadata.CandidatesTokenCount,
		ReasoningTokens: parsed.UsageMetadata.ThoughtsTokenCount,
	}, Thinking: thinking}, nil
}

// Bedrock implements AWS Bedrock Converse API with SigV4 signing.
type Bedrock struct {
	Client *http.Client
}

func (b *Bedrock) Stream(ctx context.Context, request Request, emit func(Event) error) (Result, error) {
	if request.Region == "" || request.AccessKeyID == "" || request.SecretAccessKey == "" {
		return Result{}, ErrProviderUnavailable
	}
	var system []map[string]any
	messages := make([]map[string]any, 0)
	for _, message := range request.Messages {
		if message.Role == "system" || message.Role == "developer" {
			system = append(system, map[string]any{"text": message.Content})
			continue
		}
		role := "user"
		if message.Role == "assistant" {
			role = "assistant"
		}
		content := make([]map[string]any, 0)
		if message.Role == "assistant" {
			for _, thinking := range message.Thinking {
				if thinking.Redacted != "" {
					content = append(content, map[string]any{"reasoningContent": map[string]any{"redactedContent": thinking.Redacted}})
				} else if thinking.Text != "" || thinking.Signature != "" {
					content = append(content, map[string]any{"reasoningContent": map[string]any{"reasoningText": map[string]any{"text": thinking.Text, "signature": thinking.Signature}}})
				}
			}
		}
		if message.Role == "tool" {
			var result any
			if json.Unmarshal([]byte(message.Content), &result) != nil {
				result = map[string]any{"text": message.Content}
			}
			content = append(content, map[string]any{"toolResult": map[string]any{"toolUseId": message.ToolCallID, "content": []map[string]any{{"json": result}}}})
		} else if message.Content != "" {
			content = append(content, map[string]any{"text": message.Content})
		}
		for _, call := range message.ToolCalls {
			var input any = map[string]any{}
			_ = json.Unmarshal([]byte(call.Arguments), &input)
			content = append(content, map[string]any{"toolUse": map[string]any{"toolUseId": call.CallID, "name": call.Name, "input": input}})
		}
		if len(content) > 0 {
			messages = append(messages, map[string]any{"role": role, "content": content})
		}
	}
	body := map[string]any{"messages": messages, "inferenceConfig": map[string]any{"maxTokens": request.MaxOutputTokens}}
	if strings.Contains(strings.ToLower(request.Model), "claude") || strings.Contains(strings.ToLower(request.Model), "anthropic") {
		if budget := reasoningBudget(request.ReasoningLevel, request.MaxOutputTokens); budget > 0 {
			body["additionalModelRequestFields"] = map[string]any{"thinking": map[string]any{"type": "enabled", "budget_tokens": budget}}
		}
	}
	if len(system) > 0 {
		body["system"] = system
	}
	if len(request.Tools) > 0 {
		tools := make([]map[string]any, 0, len(request.Tools))
		for _, tool := range request.Tools {
			var schema any = map[string]any{"type": "object", "properties": map[string]any{}}
			if len(tool.Schema) > 0 {
				_ = json.Unmarshal(tool.Schema, &schema)
			}
			tools = append(tools, map[string]any{"toolSpec": map[string]any{"name": tool.Name, "description": tool.Description, "inputSchema": map[string]any{"json": schema}}})
		}
		body["toolConfig"] = map[string]any{"tools": tools}
	}
	encoded, _ := json.Marshal(body)
	endpoint := fmt.Sprintf("https://bedrock-runtime.%s.amazonaws.com/model/%s/converse", request.Region, url.PathEscape(request.Model))
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encoded))
	if err != nil {
		return Result{}, ErrInvalidRequest
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	signAWSV4(httpRequest, encoded, request.Region, "bedrock", request.AccessKeyID, request.SecretAccessKey, "bedrock")
	client := b.Client
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(httpRequest)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{}, fmt.Errorf("%w: transport error after request dispatch", ErrAmbiguousOutcome)
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return Result{}, fmt.Errorf("%w: provider response could not be read", ErrAmbiguousOutcome)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		if response.StatusCode >= 500 {
			return Result{}, ErrProviderUnavailable
		}
		return Result{}, fmt.Errorf("%w (status %d)", ErrProviderRejected, response.StatusCode)
	}
	var parsed struct {
		Output struct {
			Message struct {
				Content []struct {
					Text    string `json:"text"`
					ToolUse *struct {
						ToolUseID string          `json:"toolUseId"`
						Name      string          `json:"name"`
						Input     json.RawMessage `json:"input"`
					} `json:"toolUse"`
					ReasoningContent *struct {
						ReasoningText *struct {
							Text      string `json:"text"`
							Signature string `json:"signature"`
						} `json:"reasoningText"`
						RedactedContent string `json:"redactedContent"`
					} `json:"reasoningContent"`
				} `json:"content"`
			} `json:"message"`
		} `json:"output"`
		StopReason string `json:"stopReason"`
		Usage      struct {
			InputTokens  int `json:"inputTokens"`
			OutputTokens int `json:"outputTokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return Result{}, ErrProviderUnavailable
	}
	stop := "completed"
	thinking := make([]ThinkingBlock, 0)
	for _, block := range parsed.Output.Message.Content {
		if block.ReasoningContent != nil {
			if block.ReasoningContent.ReasoningText != nil {
				reasoning := block.ReasoningContent.ReasoningText
				if reasoning.Text != "" {
					if err := emit(Event{Type: "thinking_delta", Delta: reasoning.Text}); err != nil {
						return Result{}, err
					}
				}
				thinking = append(thinking, ThinkingBlock{Text: reasoning.Text, Signature: reasoning.Signature})
			}
			if block.ReasoningContent.RedactedContent != "" {
				thinking = append(thinking, ThinkingBlock{Redacted: block.ReasoningContent.RedactedContent})
			}
		}
		if block.Text != "" {
			if err := emit(Event{Type: "text_delta", Delta: block.Text}); err != nil {
				return Result{}, err
			}
		}
		if block.ToolUse != nil {
			stop = "completed"
			args := string(block.ToolUse.Input)
			if args == "" {
				args = "{}"
			}
			id := block.ToolUse.ToolUseID
			if id == "" {
				id = block.ToolUse.Name
			}
			if err := emit(Event{Type: "tool_call", ToolCall: &ToolCall{CallID: id, Name: block.ToolUse.Name, Arguments: args}}); err != nil {
				return Result{}, err
			}
		}
	}
	return Result{StopReason: stop, Usage: Usage{InputTokens: parsed.Usage.InputTokens, OutputTokens: parsed.Usage.OutputTokens}, Thinking: thinking}, nil
}
