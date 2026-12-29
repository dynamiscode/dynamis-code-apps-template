// Package contractgen renders deterministic, registry-derived surface contracts
// for the public API, private UI, MCP, and assistant surfaces.
package contractgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

// ContractVersion identifies the generated artifact shape.
const ContractVersion = "v1"

// Contracts holds the structured surface contracts for one registry/exposure
// pair.
type Contracts struct {
	PublicAPI PublicAPIContract
	PrivateUI PrivateUIContract
	MCP       MCPContract
	Assistant AssistantContract
}

// PublicAPIContract is the public HTTP API route and schema contract.
type PublicAPIContract struct {
	ContractVersion string           `json:"contractVersion"`
	Surface         usecases.Surface `json:"surface"`
	Routes          []RouteContract  `json:"routes"`
}

// PrivateUIContract is the private UI route and schema contract.
type PrivateUIContract struct {
	ContractVersion string           `json:"contractVersion"`
	Surface         usecases.Surface `json:"surface"`
	Routes          []RouteContract  `json:"routes"`
}

// RouteContract describes one HTTP route bound to a use case.
type RouteContract struct {
	UseCase                string                        `json:"useCase"`
	UseCaseVersion         string                        `json:"useCaseVersion"`
	Title                  string                        `json:"title"`
	Description            string                        `json:"description"`
	Method                 string                        `json:"method"`
	Path                   string                        `json:"path"`
	SuccessStatus          int                           `json:"successStatus"`
	Permissions            []identity.Permission         `json:"permissions"`
	Risk                   usecases.Risk                 `json:"risk"`
	Classification         usecases.ActionClassification `json:"classification"`
	Idempotent             bool                          `json:"idempotent"`
	RequiresIdempotencyKey bool                          `json:"requiresIdempotencyKey"`
	Batch                  *usecases.BatchSpec           `json:"batch,omitempty"`
	InputSchema            json.RawMessage               `json:"inputSchema"`
	OutputSchema           json.RawMessage               `json:"outputSchema,omitempty"`
}

// MCPContract is the MCP tool definition contract.
type MCPContract struct {
	ContractVersion string              `json:"contractVersion"`
	Surface         usecases.Surface    `json:"surface"`
	Tools           []MCPToolDefinition `json:"tools"`
}

// MCPToolDefinition mirrors the tool metadata the MCP adapter registers.
type MCPToolDefinition struct {
	Name                   string                        `json:"name"`
	Description            string                        `json:"description"`
	InputSchema            json.RawMessage               `json:"inputSchema"`
	OutputSchema           json.RawMessage               `json:"outputSchema,omitempty"`
	Annotations            MCPToolAnnotations            `json:"annotations"`
	Permissions            []identity.Permission         `json:"permissions"`
	Risk                   usecases.Risk                 `json:"risk"`
	Classification         usecases.ActionClassification `json:"classification"`
	Idempotent             bool                          `json:"idempotent"`
	RequiresIdempotencyKey bool                          `json:"requiresIdempotencyKey"`
	Batch                  *usecases.BatchSpec           `json:"batch,omitempty"`
}

// MCPToolAnnotations mirrors MCP tool annotation hints.
type MCPToolAnnotations struct {
	Title          string `json:"title"`
	ReadOnlyHint   bool   `json:"readOnlyHint"`
	IdempotentHint bool   `json:"idempotentHint"`
}

// AssistantContract is the workspace assistant tool definition contract.
type AssistantContract struct {
	ContractVersion string                    `json:"contractVersion"`
	Surface         usecases.Surface          `json:"surface"`
	Tools           []AssistantToolDefinition `json:"tools"`
}

// AssistantToolDefinition mirrors the assistant tool metadata derived from a
// use case descriptor.
type AssistantToolDefinition struct {
	Name                   string                        `json:"name"`
	Title                  string                        `json:"title"`
	Description            string                        `json:"description"`
	Permissions            []identity.Permission         `json:"permissions"`
	Risk                   usecases.Risk                 `json:"risk"`
	Classification         usecases.ActionClassification `json:"classification"`
	InputSchema            json.RawMessage               `json:"inputSchema"`
	OutputSchema           json.RawMessage               `json:"outputSchema,omitempty"`
	AuditAction            string                        `json:"auditAction,omitempty"`
	Recovery               string                        `json:"recovery,omitempty"`
	ExceptionCandidate     bool                          `json:"exceptionCandidate"`
	NonDelegable           bool                          `json:"nonDelegable"`
	Proposal               bool                          `json:"proposal"`
	Idempotent             bool                          `json:"idempotent"`
	RequiresIdempotencyKey bool                          `json:"requiresIdempotencyKey"`
	Batch                  *usecases.BatchSpec           `json:"batch,omitempty"`
}

// Artifact is one generated contract file.
type Artifact struct {
	Name    string
	Content []byte
}

// Artifacts holds rendered files for every surface contract.
type Artifacts struct {
	PublicAPI []byte
	PrivateUI []byte
	MCP       []byte
	Assistant []byte
}

// Files returns the rendered artifacts in stable file-name order.
func (a Artifacts) Files() []Artifact {
	return []Artifact{
		{Name: "public-api.json", Content: append([]byte(nil), a.PublicAPI...)},
		{Name: "private-ui.ts", Content: append([]byte(nil), a.PrivateUI...)},
		{Name: "mcp-tools.json", Content: append([]byte(nil), a.MCP...)},
		{Name: "assistant-tools.json", Content: append([]byte(nil), a.Assistant...)},
	}
}

// Generate validates the registry/exposure metadata and builds all surface
// contracts from the registered descriptors.
func Generate(registry *usecases.Registry, exposure usecases.Exposure) (Contracts, error) {
	if err := ValidateSurfaceMetadata(registry, exposure); err != nil {
		return Contracts{}, err
	}
	publicRoutes, err := buildRouteContracts(registry, exposure, usecases.SurfaceAPI)
	if err != nil {
		return Contracts{}, err
	}
	privateUIRoutes, err := buildRouteContracts(registry, exposure, usecases.SurfacePrivateUI)
	if err != nil {
		return Contracts{}, err
	}
	mcpTools, err := buildMCPTools(registry, exposure)
	if err != nil {
		return Contracts{}, err
	}
	assistantTools, err := buildAssistantTools(registry, exposure)
	if err != nil {
		return Contracts{}, err
	}
	return Contracts{
		PublicAPI: PublicAPIContract{
			ContractVersion: ContractVersion,
			Surface:         usecases.SurfaceAPI,
			Routes:          publicRoutes,
		},
		PrivateUI: PrivateUIContract{
			ContractVersion: ContractVersion,
			Surface:         usecases.SurfacePrivateUI,
			Routes:          privateUIRoutes,
		},
		MCP: MCPContract{
			ContractVersion: ContractVersion,
			Surface:         usecases.SurfaceMCP,
			Tools:           mcpTools,
		},
		Assistant: AssistantContract{
			ContractVersion: ContractVersion,
			Surface:         usecases.SurfaceAssistant,
			Tools:           assistantTools,
		},
	}, nil
}

// RenderArtifacts serializes structured contracts into deterministic artifacts.
func RenderArtifacts(contracts Contracts) (Artifacts, error) {
	publicAPI, err := marshalJSON(contracts.PublicAPI)
	if err != nil {
		return Artifacts{}, fmt.Errorf("render public API contract: %w", err)
	}
	privateUI, err := renderPrivateUITypeScript(contracts.PrivateUI)
	if err != nil {
		return Artifacts{}, fmt.Errorf("render private UI contract: %w", err)
	}
	mcp, err := marshalJSON(contracts.MCP)
	if err != nil {
		return Artifacts{}, fmt.Errorf("render MCP contract: %w", err)
	}
	assistant, err := marshalJSON(contracts.Assistant)
	if err != nil {
		return Artifacts{}, fmt.Errorf("render assistant contract: %w", err)
	}
	return Artifacts{PublicAPI: publicAPI, PrivateUI: privateUI, MCP: mcp, Assistant: assistant}, nil
}

// GenerateArtifacts validates metadata, builds contracts, and renders all
// artifact files.
func GenerateArtifacts(registry *usecases.Registry, exposure usecases.Exposure) (Artifacts, error) {
	contracts, err := Generate(registry, exposure)
	if err != nil {
		return Artifacts{}, err
	}
	return RenderArtifacts(contracts)
}

// WriteArtifacts writes the generated artifact files into dir.
func WriteArtifacts(registry *usecases.Registry, exposure usecases.Exposure, dir string) error {
	artifacts, err := GenerateArtifacts(registry, exposure)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, file := range artifacts.Files() {
		if err := os.WriteFile(filepath.Join(dir, file.Name), file.Content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func buildRouteContracts(registry *usecases.Registry, exposure usecases.Exposure, surface usecases.Surface) ([]RouteContract, error) {
	routes := make([]RouteContract, 0)
	descriptors := registry.All()
	if surface == usecases.SurfacePrivateUI {
		descriptors = registry.LatestForSurface(surface)
	}
	for _, descriptor := range descriptors {
		if !exposure.Allows(registry, descriptor, surface) {
			continue
		}
		inputSchema, err := canonicalJSON(descriptor.InputSchema())
		if err != nil {
			return nil, fmt.Errorf("use case %q input schema: %w", descriptor.ID, err)
		}
		outputSchema, err := canonicalJSON(descriptor.OutputSchema())
		if err != nil {
			return nil, fmt.Errorf("use case %q output schema: %w", descriptor.ID, err)
		}
		for _, binding := range descriptor.Routes() {
			if binding.Surface != surface {
				continue
			}
			routes = append(routes, RouteContract{
				UseCase:                descriptor.ID,
				UseCaseVersion:         descriptor.EffectiveVersion(),
				Title:                  descriptor.Title,
				Description:            descriptor.Description,
				Method:                 binding.Method,
				Path:                   binding.Path,
				SuccessStatus:          binding.SuccessStatus,
				Permissions:            sortedPermissions(descriptor.Permissions),
				Risk:                   descriptor.Risk,
				Classification:         descriptor.Classification,
				Idempotent:             descriptor.Idempotent,
				RequiresIdempotencyKey: descriptor.RequiresKey,
				Batch:                  cloneBatch(descriptor.Batch),
				InputSchema:            inputSchema,
				OutputSchema:           outputSchema,
			})
		}
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Path != routes[j].Path {
			return routes[i].Path < routes[j].Path
		}
		if routes[i].Method != routes[j].Method {
			return routes[i].Method < routes[j].Method
		}
		return routes[i].UseCase < routes[j].UseCase
	})
	return routes, nil
}

func buildMCPTools(registry *usecases.Registry, exposure usecases.Exposure) ([]MCPToolDefinition, error) {
	tools := make([]MCPToolDefinition, 0)
	for _, descriptor := range registry.LatestForSurface(usecases.SurfaceMCP) {
		if !exposure.Allows(registry, descriptor, usecases.SurfaceMCP) {
			continue
		}
		inputSchema, err := canonicalJSON(descriptor.InputSchema())
		if err != nil {
			return nil, fmt.Errorf("use case %q input schema: %w", descriptor.ID, err)
		}
		outputSchema, err := canonicalJSON(descriptor.OutputSchema())
		if err != nil {
			return nil, fmt.Errorf("use case %q output schema: %w", descriptor.ID, err)
		}
		tools = append(tools, MCPToolDefinition{
			Name:         descriptor.ID,
			Description:  descriptor.Title + ": " + descriptor.Description,
			InputSchema:  inputSchema,
			OutputSchema: outputSchema,
			Annotations: MCPToolAnnotations{
				Title:          descriptor.Title,
				ReadOnlyHint:   !descriptor.Writable(),
				IdempotentHint: descriptor.Idempotent,
			},
			Permissions:            sortedPermissions(descriptor.Permissions),
			Risk:                   descriptor.Risk,
			Classification:         descriptor.Classification,
			Idempotent:             descriptor.Idempotent,
			RequiresIdempotencyKey: descriptor.RequiresKey,
			Batch:                  cloneBatch(descriptor.Batch),
		})
	}
	sort.Slice(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	return tools, nil
}

func buildAssistantTools(registry *usecases.Registry, exposure usecases.Exposure) ([]AssistantToolDefinition, error) {
	tools := make([]AssistantToolDefinition, 0)
	for _, descriptor := range registry.LatestForSurface(usecases.SurfaceAssistant) {
		if !exposure.Allows(registry, descriptor, usecases.SurfaceAssistant) {
			continue
		}
		// The assistant adapter keeps writable tools without a proposal handler
		// (for example batch wrappers) off the catalog.
		if descriptor.Writable() && descriptor.Propose() == nil {
			continue
		}
		inputSchema, err := canonicalJSON(descriptor.InputSchema())
		if err != nil {
			return nil, fmt.Errorf("use case %q input schema: %w", descriptor.ID, err)
		}
		outputSchema, err := canonicalJSON(descriptor.OutputSchema())
		if err != nil {
			return nil, fmt.Errorf("use case %q output schema: %w", descriptor.ID, err)
		}
		tools = append(tools, AssistantToolDefinition{
			Name:                   descriptor.ID,
			Title:                  descriptor.Title,
			Description:            descriptor.Description,
			Permissions:            sortedPermissions(descriptor.Permissions),
			Risk:                   descriptor.Risk,
			Classification:         descriptor.Classification,
			InputSchema:            inputSchema,
			OutputSchema:           outputSchema,
			AuditAction:            descriptor.AuditAction,
			Recovery:               descriptor.Recovery,
			ExceptionCandidate:     descriptor.ExceptionCandidate,
			NonDelegable:           descriptor.NonDelegable,
			Proposal:               descriptor.Writable() && descriptor.Propose() != nil,
			Idempotent:             descriptor.Idempotent,
			RequiresIdempotencyKey: descriptor.RequiresKey,
			Batch:                  cloneBatch(descriptor.Batch),
		})
	}
	sort.Slice(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	return tools, nil
}

func renderPrivateUITypeScript(contract PrivateUIContract) ([]byte, error) {
	payload, err := json.MarshalIndent(contract, "", "  ")
	if err != nil {
		return nil, err
	}
	var out strings.Builder
	out.WriteString("// Code generated by internal/usecases/contractgen; DO NOT EDIT.\n\n")
	out.WriteString(`export type PrivateUISurface = "private_ui";

export interface PrivateUIRouteContract {
  useCase: string;
  useCaseVersion: string;
  title: string;
  description: string;
  method: string;
  path: string;
  successStatus: number;
  permissions: readonly string[] | null;
  risk: "read" | "write";
  classification: {
    class: string;
    category?: string;
    version?: string;
  };
  idempotent: boolean;
  requiresIdempotencyKey: boolean;
  batch?: {
    action: string;
    maxItems: number;
    mode: "atomic" | "partial";
    deduplicate: boolean;
  };
  inputSchema: unknown;
  outputSchema?: unknown;
}

export interface PrivateUIContract {
  contractVersion: string;
  surface: PrivateUISurface;
  routes: readonly PrivateUIRouteContract[];
}

export const privateUIContract: PrivateUIContract = `)
	out.Write(payload)
	out.WriteString(";\n")
	return []byte(out.String()), nil
}

func marshalJSON(value any) ([]byte, error) {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func canonicalJSON(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("trailing JSON value")
		}
		return nil, err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(encoded), nil
}

func sortedPermissions(values []identity.Permission) []identity.Permission {
	result := append([]identity.Permission(nil), values...)
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func cloneBatch(batch *usecases.BatchSpec) *usecases.BatchSpec {
	if batch == nil {
		return nil
	}
	copied := *batch
	return &copied
}
