package aicatalog

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"
)

var modelsDevProviders = map[string]string{
	"openai":                   "openai",
	"anthropic":                "anthropic",
	"google":                   "gemini",
	"mistral":                  "mistral",
	"xai":                      "xai",
	"openrouter":               "openrouter",
	"azure":                    "azure_openai",
	"azure-cognitive-services": "azure_openai",
	"amazon-bedrock":           "bedrock",
}

type modelsDevProvider struct {
	Name   string                    `json:"name"`
	API    string                    `json:"api"`
	Models map[string]modelsDevModel `json:"models"`
}

type modelsDevModel struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	Attachment       bool   `json:"attachment"`
	Reasoning        bool   `json:"reasoning"`
	ToolCall         bool   `json:"tool_call"`
	StructuredOutput bool   `json:"structured_output"`
	OpenWeights      bool   `json:"open_weights"`
	ReasoningOptions []struct {
		Type   string   `json:"type"`
		Values []string `json:"values"`
	} `json:"reasoning_options"`
	Modalities struct {
		Input  []string `json:"input"`
		Output []string `json:"output"`
	} `json:"modalities"`
	Limit struct {
		Context int64 `json:"context"`
		Input   int64 `json:"input"`
		Output  int64 `json:"output"`
	} `json:"limit"`
	Cost struct {
		Input      float64 `json:"input"`
		Output     float64 `json:"output"`
		CacheRead  float64 `json:"cache_read"`
		CacheWrite float64 `json:"cache_write"`
		Tiers      []struct {
			Input      float64 `json:"input"`
			Output     float64 `json:"output"`
			CacheRead  float64 `json:"cache_read"`
			CacheWrite float64 `json:"cache_write"`
			Tier       struct {
				Type string `json:"type"`
				Size int64  `json:"size"`
			} `json:"tier"`
		} `json:"tiers"`
	} `json:"cost"`
	Knowledge   string `json:"knowledge"`
	ReleaseDate string `json:"release_date"`
	LastUpdated string `json:"last_updated"`
}

func (s *Service) fetchModelsDev(ctx context.Context, now time.Time) ([]Model, error) {
	body, err := s.fetchJSON(ctx, s.opts.ModelsDevURL, nil)
	if err != nil {
		return nil, err
	}
	var providers map[string]modelsDevProvider
	if err := json.Unmarshal(body, &providers); err != nil {
		return nil, err
	}
	var result []Model
	for rawProvider, provider := range providers {
		providerID, ok := modelsDevProviders[rawProvider]
		if !ok {
			continue
		}
		for key, model := range provider.Models {
			id := strings.TrimSpace(model.ID)
			if id == "" {
				id = key
			}
			if id == "" {
				continue
			}
			levels := []string{}
			for _, option := range model.ReasoningOptions {
				if option.Type == "effort" {
					levels = reasoningLevels(option.Values)
					if len(levels) > 0 {
						break
					}
				}
			}
			if len(levels) == 0 && model.Reasoning {
				levels = []string{"low", "medium", "high"}
			}
			longContext := model.Limit.Context
			if model.Limit.Input > 0 && (longContext == 0 || model.Limit.Input < longContext) {
				longContext = model.Limit.Input
			}
			displayName := strings.TrimSpace(model.Name)
			if displayName == "" {
				displayName = id
			}
			tiers := make([]map[string]any, 0, len(model.Cost.Tiers))
			for _, tier := range model.Cost.Tiers {
				tiers = append(tiers, map[string]any{
					"kind": tier.Tier.Type, "threshold": tier.Tier.Size,
					"inputMicrosPerMillion":       microsFromUSDPerMillion(tier.Input),
					"outputMicrosPerMillion":      microsFromUSDPerMillion(tier.Output),
					"cachedInputMicrosPerMillion": microsFromUSDPerMillion(tier.CacheRead),
					"cacheWriteMicrosPerMillion":  microsFromUSDPerMillion(tier.CacheWrite),
				})
			}
			tiersJSON, _ := json.Marshal(tiers)
			meta, _ := json.Marshal(map[string]any{
				"description": model.Description,
				"family":      model.ID,
				"openWeights": model.OpenWeights,
				"knowledge":   model.Knowledge,
				"releaseDate": model.ReleaseDate,
				"lastUpdated": model.LastUpdated,
				"modalities":  model.Modalities,
				"api":         provider.API,
			})
			result = append(result, Model{
				Provider: providerID, Model: id, DisplayName: displayName, Lifecycle: "active",
				ContextLimit: longContext, MaxOutputTokens: model.Limit.Output,
				Tools: model.ToolCall, Vision: containsString(model.Modalities.Input, "image"),
				Streaming: true, StructuredOutput: model.StructuredOutput,
				ReasoningLevels:                  levels,
				InputPriceMicrosPerMillion:       microsFromUSDPerMillion(model.Cost.Input),
				CachedInputPriceMicrosPerMillion: microsFromUSDPerMillion(model.Cost.CacheRead),
				CacheWritePriceMicrosPerMillion:  microsFromUSDPerMillion(model.Cost.CacheWrite),
				OutputPriceMicrosPerMillion:      microsFromUSDPerMillion(model.Cost.Output),
				PriceTiers:                       tiersJSON, Benchmarks: json.RawMessage(`{}`), Metadata: meta,
				Provenance: json.RawMessage(`{}`), CheckedAt: now,
			})
		}
	}
	return result, nil
}

type openRouterModel struct {
	ID            string `json:"id"`
	CanonicalSlug string `json:"canonical_slug"`
	Name          string `json:"name"`
	ContextLength int64  `json:"context_length"`
	Architecture  struct {
		Modality         string   `json:"modality"`
		InputModalities  []string `json:"input_modalities"`
		OutputModalities []string `json:"output_modalities"`
	} `json:"architecture"`
	Pricing struct {
		Prompt          json.Number `json:"prompt"`
		Completion      json.Number `json:"completion"`
		InputCacheRead  json.Number `json:"input_cache_read"`
		InputCacheWrite json.Number `json:"input_cache_write"`
		Overrides       []struct {
			MinPromptTokens int64       `json:"min_prompt_tokens"`
			Prompt          json.Number `json:"prompt"`
			Completion      json.Number `json:"completion"`
			InputCacheRead  json.Number `json:"input_cache_read"`
			InputCacheWrite json.Number `json:"input_cache_write"`
		} `json:"overrides"`
	} `json:"pricing"`
	SupportedParameters []string `json:"supported_parameters"`
	TopProvider         struct {
		ContextLength       int64 `json:"context_length"`
		MaxCompletionTokens int64 `json:"max_completion_tokens"`
	} `json:"top_provider"`
}

func (s *Service) fetchOpenRouter(ctx context.Context, now time.Time) ([]Model, error) {
	body, err := s.fetchJSON(ctx, s.opts.OpenRouterURL, nil)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Data []openRouterModel `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	result := make([]Model, 0, len(payload.Data))
	for _, model := range payload.Data {
		id := strings.TrimSpace(model.ID)
		if id == "" || !containsString(model.Architecture.OutputModalities, "text") {
			continue
		}
		params := map[string]bool{}
		for _, parameter := range model.SupportedParameters {
			params[parameter] = true
		}
		levels := []string{}
		if params["reasoning"] || params["reasoning_effort"] || params["include_reasoning"] {
			levels = []string{"low", "medium", "high"}
		}
		contextLimit := model.TopProvider.ContextLength
		if contextLimit == 0 {
			contextLimit = model.ContextLength
		}
		prompt, _ := parseNumber(model.Pricing.Prompt)
		completion, _ := parseNumber(model.Pricing.Completion)
		cacheRead, _ := parseNumber(model.Pricing.InputCacheRead)
		cacheWrite, _ := parseNumber(model.Pricing.InputCacheWrite)
		tiers := make([]map[string]any, 0, len(model.Pricing.Overrides))
		for _, override := range model.Pricing.Overrides {
			p, _ := parseNumber(override.Prompt)
			c, _ := parseNumber(override.Completion)
			cr, _ := parseNumber(override.InputCacheRead)
			cw, _ := parseNumber(override.InputCacheWrite)
			tiers = append(tiers, map[string]any{
				"kind": "context", "threshold": override.MinPromptTokens,
				"inputMicrosPerMillion":       microsFromUSDPerToken(p),
				"outputMicrosPerMillion":      microsFromUSDPerToken(c),
				"cachedInputMicrosPerMillion": microsFromUSDPerToken(cr),
				"cacheWriteMicrosPerMillion":  microsFromUSDPerToken(cw),
			})
		}
		tiersJSON, _ := json.Marshal(tiers)
		displayName := strings.TrimSpace(model.Name)
		if displayName == "" {
			displayName = id
		}
		meta, _ := json.Marshal(map[string]any{
			"canonicalSlug":       model.CanonicalSlug,
			"modality":            model.Architecture.Modality,
			"inputModalities":     model.Architecture.InputModalities,
			"outputModalities":    model.Architecture.OutputModalities,
			"supportedParameters": model.SupportedParameters,
			"topProvider":         model.TopProvider,
		})
		result = append(result, Model{
			Provider: "openrouter", Model: id, DisplayName: displayName, Lifecycle: "active",
			ContextLimit: contextLimit, MaxOutputTokens: model.TopProvider.MaxCompletionTokens,
			Tools: params["tools"] || params["tool_choice"], Vision: containsString(model.Architecture.InputModalities, "image"),
			Streaming: true, StructuredOutput: params["response_format"] || params["structured_outputs"],
			ReasoningLevels:                  levels,
			InputPriceMicrosPerMillion:       microsFromUSDPerToken(prompt),
			CachedInputPriceMicrosPerMillion: microsFromUSDPerToken(cacheRead),
			CacheWritePriceMicrosPerMillion:  microsFromUSDPerToken(cacheWrite),
			OutputPriceMicrosPerMillion:      microsFromUSDPerToken(completion),
			PriceTiers:                       tiersJSON, Benchmarks: json.RawMessage(`{}`), Metadata: meta,
			Provenance: json.RawMessage(`{}`), CheckedAt: now,
		})
	}
	return result, nil
}

func containsString(values []string, needle string) bool {
	for _, value := range values {
		if strings.EqualFold(value, needle) {
			return true
		}
	}
	return false
}

func parseNumber(value json.Number) (float64, error) {
	if value == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseFloat(value.String(), 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return 0, err
	}
	return parsed, nil
}
