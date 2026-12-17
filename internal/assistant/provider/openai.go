package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

const defaultOpenAIBaseURL = "https://api.openai.com/v1"

// OpenAI implements the foreground Responses API streaming adapter. Requests
// set store:false and enable no hosted shell, remote MCP, file upload, web
// search, or background mode.
type OpenAI struct {
	Client  *http.Client
	BaseURL string
}

func (o *OpenAI) endpoint() string {
	base := strings.TrimRight(o.BaseURL, "/")
	if base == "" {
		base = defaultOpenAIBaseURL
	}
	return base + "/responses"
}

func (o *OpenAI) Stream(ctx context.Context, request Request, emit func(Event) error) (Result, error) {
	if strings.TrimSpace(request.Credential) == "" {
		return Result{}, ErrProviderUnavailable
	}
	if request.Model == "" {
		return Result{}, fmt.Errorf("%w: provider model is required", ErrInvalidRequest)
	}
	body := map[string]any{
		"model":             request.Model,
		"stream":            true,
		"store":             false,
		"background":        false,
		"max_output_tokens": request.MaxOutputTokens,
		"input":             responsesInput(request.Messages),
		"tool_choice":       "auto",
	}
	if request.ReasoningLevel != "" {
		body["reasoning"] = map[string]any{"effort": request.ReasoningLevel, "summary": "auto"}
		body["include"] = []string{"reasoning.encrypted_content"}
	}
	if len(request.Tools) > 0 {
		tools := make([]map[string]any, 0, len(request.Tools))
		for _, tool := range request.Tools {
			entry := map[string]any{"type": "function", "name": tool.Name, "description": tool.Description}
			if len(tool.Schema) > 0 {
				var schema any
				if err := json.Unmarshal(tool.Schema, &schema); err != nil {
					return Result{}, fmt.Errorf("%w: provider tool schema is invalid", ErrInvalidRequest)
				}
				entry["parameters"] = schema
			} else {
				entry["parameters"] = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			tools = append(tools, entry)
		}
		body["tools"] = tools
	} else {
		body["tool_choice"] = "none"
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return Result{}, fmt.Errorf("%w: provider request could not be encoded", ErrInvalidRequest)
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, o.endpoint(), bytes.NewReader(encoded))
	if err != nil {
		return Result{}, fmt.Errorf("%w: provider request could not be created", ErrInvalidRequest)
	}
	httpRequest.Header.Set("Authorization", "Bearer "+request.Credential)
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "text/event-stream")
	client := o.Client
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(httpRequest)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		// A transport failure after dispatch may have reached the provider and
		// started billing; hold the reservation unknown until reconciliation.
		// Never echo the underlying URL or request details; they can carry
		// deployment topology and are not useful to a member.
		return Result{}, fmt.Errorf("%w: transport error after request dispatch", ErrAmbiguousOutcome)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		if response.StatusCode == http.StatusRequestTimeout {
			return Result{}, fmt.Errorf("%w: provider request timed out", ErrAmbiguousOutcome)
		}
		if response.StatusCode >= 500 {
			return Result{}, ErrProviderUnavailable
		}
		return Result{}, fmt.Errorf("%w (status %d)", ErrProviderRejected, response.StatusCode)
	}
	return parseOpenAIStream(response.Body, request.Tools, emit)
}

func responsesInput(messages []Message) []map[string]any {
	input := make([]map[string]any, 0, len(messages))
	for _, message := range messages {
		if message.Role == "tool" {
			input = append(input, map[string]any{
				"type": "function_call_output", "call_id": message.ToolCallID, "output": message.Content,
			})
			continue
		}
		if message.Role == "assistant" && len(message.ToolCalls) > 0 {
			for _, thinking := range message.Thinking {
				if thinking.ProviderID == "" && thinking.Encrypted == "" {
					continue
				}
				item := map[string]any{"type": "reasoning"}
				if thinking.ProviderID != "" {
					item["id"] = thinking.ProviderID
				}
				if thinking.Encrypted != "" {
					item["encrypted_content"] = thinking.Encrypted
				}
				if thinking.Text != "" {
					item["summary"] = []map[string]any{
						{"type": "summary_text", "text": thinking.Text},
					}
				}
				input = append(input, item)
			}
			if message.Content != "" {
				content := map[string]any{"type": "output_text", "text": message.Content}
				input = append(input, map[string]any{
					"role": "assistant", "content": []map[string]any{content},
				})
			}
			for _, call := range message.ToolCalls {
				input = append(input, map[string]any{
					"type": "function_call", "call_id": call.CallID, "name": call.Name, "arguments": call.Arguments,
				})
			}
			continue
		}
		role := message.Role
		contentType := "input_text"
		if role == "assistant" {
			contentType = "output_text"
		}
		if role != "user" && role != "assistant" && role != "system" && role != "developer" {
			role = "user"
		}
		input = append(input, map[string]any{
			"role":    role,
			"content": []map[string]any{map[string]any{"type": contentType, "text": message.Content}},
		})
	}
	return input
}

func parseOpenAIStream(reader io.Reader, tools []ToolDef, emit func(Event) error) (Result, error) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
	result := Result{StopReason: "completed"}
	sawTerminal := false
	emittedThinking := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			sawTerminal = true
			break
		}
		var event struct {
			Type  string `json:"type"`
			Delta string `json:"delta"`
			Item  struct {
				Type             string `json:"type"`
				Name             string `json:"name"`
				CallID           string `json:"call_id"`
				Arguments        string `json:"arguments"`
				ID               string `json:"id"`
				EncryptedContent string `json:"encrypted_content"`
				Summary          []struct {
					Text string `json:"text"`
				} `json:"summary"`
			} `json:"item"`
			Response struct {
				Status string `json:"status"`
				Usage  struct {
					InputTokens         int `json:"input_tokens"`
					OutputTokens        int `json:"output_tokens"`
					OutputTokensDetails struct {
						ReasoningTokens int `json:"reasoning_tokens"`
					} `json:"output_tokens_details"`
				} `json:"usage"`
			} `json:"response"`
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return Result{}, errors.New("provider stream frame is invalid")
		}
		switch event.Type {
		case "response.output_text.delta":
			if event.Delta != "" {
				if err := emit(Event{Type: "text_delta", Delta: event.Delta}); err != nil {
					return Result{}, err
				}
			}
		case "response.reasoning_summary_text.delta":
			if event.Delta != "" {
				emittedThinking = true
				if err := emit(Event{Type: "thinking_delta", Delta: event.Delta}); err != nil {
					return Result{}, err
				}
			}
		case "response.output_item.done":
			if event.Item.Type == "function_call" {
				if err := ValidateToolArguments(event.Item.Name, event.Item.Arguments, tools); err != nil {
					return Result{}, err
				}
				call := ToolCall{CallID: event.Item.CallID, Name: event.Item.Name, Arguments: event.Item.Arguments}
				if err := emit(Event{Type: "tool_call", ToolCall: &call}); err != nil {
					return Result{}, err
				}
			}
			if event.Item.Type == "reasoning" {
				texts := make([]string, 0, len(event.Item.Summary))
				for _, summary := range event.Item.Summary {
					if summary.Text != "" {
						texts = append(texts, summary.Text)
					}
				}
				text := strings.Join(texts, "\n")
				if text != "" && !emittedThinking {
					emittedThinking = true
					if err := emit(Event{Type: "thinking_delta", Delta: text}); err != nil {
						return Result{}, err
					}
				}
				if text != "" || event.Item.ID != "" || event.Item.EncryptedContent != "" {
					result.Thinking = append(result.Thinking, ThinkingBlock{Text: text, ProviderID: event.Item.ID, Encrypted: event.Item.EncryptedContent})
				}
			}
		case "response.completed", "response.incomplete":
			sawTerminal = true
			result.StopReason = event.Response.Status
			if result.StopReason == "" {
				if event.Type == "response.incomplete" {
					result.StopReason = "incomplete"
				} else {
					result.StopReason = "completed"
				}
			}
			result.Usage = Usage{
				InputTokens: event.Response.Usage.InputTokens, OutputTokens: event.Response.Usage.OutputTokens,
				ReasoningTokens: event.Response.Usage.OutputTokensDetails.ReasoningTokens,
			}
		case "response.failed":
			return Result{}, fmt.Errorf("provider failed (%s)", safeProviderCode(event.Error.Code))
		case "error":
			return Result{}, fmt.Errorf("provider error (%s)", safeProviderCode(event.Error.Code))
		}
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return Result{}, err
		}
		return Result{}, ErrAmbiguousOutcome
	}
	if !sawTerminal {
		return Result{}, ErrAmbiguousOutcome
	}
	return result, nil
}

func safeProviderCode(code string) string {
	code = strings.TrimSpace(code)
	if len(code) > 64 {
		code = code[:64]
	}
	for _, r := range code {
		if !(r == '_' || r == '-' || r == '.' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return "unknown"
		}
	}
	if code == "" {
		return "unknown"
	}
	return code
}

var _ Provider = (*OpenAI)(nil)

// Compile-time reminder that the provider credential type remains server-side.
var _ = workspaceai.ProviderOpenAI
