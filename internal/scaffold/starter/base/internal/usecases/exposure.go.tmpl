package usecases

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// ExposureRule narrows or enables a use case's configured surfaces. Config can
// only select surfaces declared in metadata; it never grants permissions or
// supplies handlers.
type ExposureRule struct {
	Enabled *bool     `json:"enabled,omitempty"`
	Allow   []Surface `json:"allow,omitempty"`
	Deny    []Surface `json:"deny,omitempty"`
}

// Exposure is the startup deployment policy loaded from one versioned file or
// JSON environment override. Changes require restart so exposure is auditable.
type Exposure struct {
	DisableAll       bool                    `json:"disableAll,omitempty"`
	DisabledUseCases []string                `json:"disabledUseCases,omitempty"`
	DisabledSurfaces []Surface               `json:"disabledSurfaces,omitempty"`
	UseCases         map[string]ExposureRule `json:"useCases,omitempty"`
}

// LoadExposureFromEnv loads USECASE_EXPOSURE_FILE or USECASE_EXPOSURE_JSON.
// Both are optional; absence yields empty config (descriptor defaults apply).
func LoadExposureFromEnv(lookup func(string) (string, bool)) (Exposure, error) {
	if lookup == nil {
		lookup = os.LookupEnv
	}
	inline, hasInline := lookup("USECASE_EXPOSURE_JSON")
	path, hasPath := lookup("USECASE_EXPOSURE_FILE")
	inline = strings.TrimSpace(inline)
	path = strings.TrimSpace(path)
	if hasInline && inline != "" && hasPath && path != "" {
		return Exposure{}, fmt.Errorf("set only one of USECASE_EXPOSURE_JSON and USECASE_EXPOSURE_FILE")
	}
	var raw []byte
	switch {
	case hasInline && inline != "":
		raw = []byte(inline)
	case hasPath && path != "":
		data, err := os.ReadFile(path)
		if err != nil {
			return Exposure{}, fmt.Errorf("read use-case exposure file: %w", err)
		}
		raw = data
	default:
		return Exposure{}, nil
	}
	var exposure Exposure
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&exposure); err != nil {
		return Exposure{}, fmt.Errorf("decode use-case exposure config: %w", err)
	}
	if decoder.More() {
		return Exposure{}, fmt.Errorf("decode use-case exposure config: trailing data")
	}
	return exposure, nil
}

// Validate verifies that every referenced use case and surface exists and that
// an Allow entry can only target a surface declared by the descriptor.
func (e Exposure) Validate(registry *Registry) error {
	if registry == nil {
		return fmt.Errorf("use-case registry is required")
	}
	seenSurfaces := make(map[Surface]bool)
	for _, surface := range e.DisabledSurfaces {
		if !surface.Valid() {
			return fmt.Errorf("exposure disables unknown surface %q", surface)
		}
		if seenSurfaces[surface] {
			return fmt.Errorf("exposure disables duplicate surface %q", surface)
		}
		seenSurfaces[surface] = true
	}
	seenIDs := make(map[string]bool)
	for _, id := range e.DisabledUseCases {
		if _, ok := registry.Get(id); !ok {
			return fmt.Errorf("exposure disables unknown use case %q", id)
		}
		if seenIDs[id] {
			return fmt.Errorf("exposure disables duplicate use case %q", id)
		}
		seenIDs[id] = true
	}
	for id, rule := range e.UseCases {
		descriptor, ok := registry.Get(id)
		if !ok {
			return fmt.Errorf("exposure references unknown use case %q", id)
		}
		if err := validateSurfaceList(rule.Allow); err != nil {
			return fmt.Errorf("exposure use case %q allow: %w", id, err)
		}
		if err := validateSurfaceList(rule.Deny); err != nil {
			return fmt.Errorf("exposure use case %q deny: %w", id, err)
		}
		for _, surface := range rule.Allow {
			if !descriptor.Supports(surface) {
				return fmt.Errorf("exposure use case %q cannot allow unsupported surface %q", id, surface)
			}
		}
		if rule.Enabled != nil && !*rule.Enabled {
			for _, surface := range rule.Allow {
				return fmt.Errorf("exposure use case %q cannot enable surfaces while disabled (%q)", id, surface)
			}
		}
	}
	return nil
}

func validateSurfaceList(surfaces []Surface) error {
	seen := make(map[Surface]bool, len(surfaces))
	for _, surface := range surfaces {
		if !surface.Valid() {
			return fmt.Errorf("unknown surface %q", surface)
		}
		if seen[surface] {
			return fmt.Errorf("duplicate surface %q", surface)
		}
		seen[surface] = true
	}
	return nil
}

// Allows reports whether a registered descriptor may be invoked through surface
// under this deployment policy. Precedence: global disable > surface disable >
// use-case disable > default surfaces > Allow > Deny.
func (e Exposure) Allows(registry *Registry, descriptor *Descriptor, surface Surface) bool {
	if descriptor == nil || !surface.Valid() || !descriptor.Supports(surface) {
		return false
	}
	if e.DisableAll || containsSurface(e.DisabledSurfaces, surface) {
		return false
	}
	for _, id := range e.DisabledUseCases {
		if id == descriptor.ID {
			return false
		}
	}
	allowed := allowedSurfaces(descriptor)
	if rule, ok := e.UseCases[descriptor.ID]; ok {
		if rule.Enabled != nil && !*rule.Enabled {
			return false
		}
		for _, candidate := range rule.Allow {
			if descriptor.Supports(candidate) && !containsSurface(allowed, candidate) {
				allowed = append(allowed, candidate)
			}
		}
		filtered := allowed[:0]
		for _, candidate := range allowed {
			if !containsSurface(rule.Deny, candidate) {
				filtered = append(filtered, candidate)
			}
		}
		allowed = filtered
	}
	return containsSurface(allowed, surface)
}

func allowedSurfaces(descriptor *Descriptor) []Surface {
	defaults := normalizedSurfaces(firstNonEmptySurfaces(descriptor.DefaultSurfaces, descriptor.SupportedSurfaces), AllSurfaces())
	result := make([]Surface, 0, len(defaults))
	for _, surface := range defaults {
		if descriptor.Supports(surface) {
			result = append(result, surface)
		}
	}
	return result
}
