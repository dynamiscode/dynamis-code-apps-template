package api

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
)

//go:embed modules/*.json
var modules embed.FS

type moduleDocument struct {
	OpenAPI           string                                `json:"openapi"`
	JSONSchemaDialect string                                `json:"jsonSchemaDialect,omitempty"`
	Info              json.RawMessage                       `json:"info"`
	Paths             map[string]json.RawMessage            `json:"paths"`
	Components        map[string]map[string]json.RawMessage `json:"components"`
}

// Compose returns an OpenAPI document containing only the named modules.
func Compose(names ...string) ([]byte, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("at least one API module is required")
	}
	var combined moduleDocument
	combined.Paths = make(map[string]json.RawMessage)
	combined.Components = make(map[string]map[string]json.RawMessage)
	seen := make(map[string]bool, len(names)+1)
	for _, name := range names {
		if seen[name] {
			return nil, fmt.Errorf("duplicate API module %q", name)
		}
		seen[name] = true
	}
	if seen["clients"] && seen["catalog"] && !seen["clients_catalog"] {
		names = append(names, "clients_catalog")
		seen["clients_catalog"] = true
	}
	for _, name := range names {
		raw, err := fs.ReadFile(modules, "modules/"+name+".json")
		if err != nil {
			return nil, fmt.Errorf("read API module %q: %w", name, err)
		}
		var module moduleDocument
		if err := json.Unmarshal(raw, &module); err != nil {
			return nil, fmt.Errorf("decode API module %q: %w", name, err)
		}
		if combined.OpenAPI == "" {
			combined.OpenAPI, combined.JSONSchemaDialect, combined.Info = module.OpenAPI, module.JSONSchemaDialect, module.Info
		} else if combined.OpenAPI != module.OpenAPI || combined.JSONSchemaDialect != module.JSONSchemaDialect || string(combined.Info) != string(module.Info) {
			return nil, fmt.Errorf("API module %q has incompatible document metadata", name)
		}
		for path, operation := range module.Paths {
			if _, exists := combined.Paths[path]; exists {
				return nil, fmt.Errorf("API path %q appears in multiple modules", path)
			}
			combined.Paths[path] = operation
		}
		for group, entries := range module.Components {
			if combined.Components[group] == nil {
				combined.Components[group] = make(map[string]json.RawMessage)
			}
			for key, value := range entries {
				if current, exists := combined.Components[group][key]; exists && string(current) != string(value) {
					return nil, fmt.Errorf("API component %s/%s differs between modules", group, key)
				}
				combined.Components[group][key] = value
			}
		}
	}
	return json.MarshalIndent(combined, "", "  ")
}
