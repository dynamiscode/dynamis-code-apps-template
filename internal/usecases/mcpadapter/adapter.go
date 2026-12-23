// Package mcpadapter registers exposed use cases as MCP tools, generating tool
// schemas and annotations from the central use-case registry.
package mcpadapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Identity is resolved from the already-authenticated MCP token context. The
// adapter never reads identity claims from tool arguments.
type Identity struct {
	Actor          identity.Principal
	WorkspaceID    identity.WorkspaceID
	PrincipalKind  usecases.PrincipalKind
	RequestID      string
	IdempotencyKey string
}

// ToolMiddleware wraps a registry-backed tool handler. The MCP server uses it
// to apply transport-level confirmation, audit, and argument compatibility
// without changing the registry descriptor.
type ToolMiddleware = func(*usecases.Descriptor, *mcp.Tool, mcp.ToolHandler) mcp.ToolHandler

type Adapter struct {
	Registry *usecases.Registry
	Kernel   *usecases.Kernel
	Exposure usecases.Exposure
	// Resolve defaults to token-info extraction from the MCP SDK auth context.
	Resolve func(context.Context) (Identity, error)
}

func New(registry *usecases.Registry, kernel *usecases.Kernel, exposure usecases.Exposure, resolve func(context.Context) (Identity, error)) (*Adapter, error) {
	if registry == nil || kernel == nil {
		return nil, fmt.Errorf("use-case registry and kernel are required")
	}
	if err := exposure.Validate(registry); err != nil {
		return nil, err
	}
	if resolve == nil {
		resolve = DefaultIdentity
	}
	return &Adapter{Registry: registry, Kernel: kernel, Exposure: exposure, Resolve: resolve}, nil
}

var (
	errMissingAuthContext = errors.New("MCP authentication context is missing")
	errMissingPrincipal   = errors.New("MCP principal is missing")
)

// DefaultIdentity extracts the principal established by the existing bearer
// token verifier. Workspace API/OAuth tokens are API-token principals.
func DefaultIdentity(ctx context.Context) (Identity, error) {
	info := auth.TokenInfoFromContext(ctx)
	if info == nil {
		return Identity{}, errMissingAuthContext
	}
	principal, ok := info.Extra["principal"].(identity.Principal)
	if !ok {
		return Identity{}, errMissingPrincipal
	}
	kind := usecases.PrincipalAPIToken
	if principal.TokenKind == "" && principal.AuthMethod == "session" {
		kind = usecases.PrincipalUser
	}
	requestID, _ := info.Extra["requestID"].(string)
	idempotencyKey, _ := info.Extra["idempotencyKey"].(string)
	return Identity{
		Actor: principal, WorkspaceID: principal.WorkspaceID, PrincipalKind: kind,
		RequestID: requestID, IdempotencyKey: idempotencyKey,
	}, nil
}

func (a *Adapter) Register(server *mcp.Server) error {
	return a.RegisterWithMiddleware(server, nil)
}

// ToolPermissions returns the scope permissions declared by each exposed MCP
// descriptor. The MCP transport uses them for its per-tool scope gate.
func (a *Adapter) ToolPermissions() map[string][]identity.Permission {
	result := map[string][]identity.Permission{}
	for _, descriptor := range a.Registry.LatestForSurface(usecases.SurfaceMCP) {
		if !a.Exposure.Allows(a.Registry, descriptor, usecases.SurfaceMCP) {
			continue
		}
		result[descriptor.ID] = append([]identity.Permission(nil), descriptor.Permissions...)
	}
	return result
}

// RegisterWithMiddleware registers registry-backed tools and optionally wraps
// each tool handler with surface middleware.
func (a *Adapter) RegisterWithMiddleware(server *mcp.Server, middleware ToolMiddleware) error {
	if server == nil {
		return fmt.Errorf("MCP server is required")
	}
	for _, descriptor := range a.Registry.LatestForSurface(usecases.SurfaceMCP) {
		if !a.Exposure.Allows(a.Registry, descriptor, usecases.SurfaceMCP) {
			continue
		}
		inputSchema := descriptor.InputSchema()
		tool := &mcp.Tool{
			Name:         descriptor.ID,
			Description:  descriptor.Title + ": " + descriptor.Description,
			InputSchema:  json.RawMessage(inputSchema),
			OutputSchema: json.RawMessage(descriptor.OutputSchema()),
			Annotations: &mcp.ToolAnnotations{
				Title:          descriptor.Title,
				ReadOnlyHint:   !descriptor.Writable(),
				IdempotentHint: descriptor.Idempotent,
			},
		}
		handler := a.handler(descriptor)
		if middleware != nil {
			handler = middleware(descriptor, tool, handler)
		}
		server.AddTool(tool, handler)
	}
	return nil
}

func (a *Adapter) handler(descriptor *usecases.Descriptor) mcp.ToolHandler {
	return func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if request == nil || request.Params == nil {
			return toolError(fmt.Errorf("MCP tool request is missing")), nil
		}
		identityContext, err := a.Resolve(ctx)
		if err != nil {
			if !errors.Is(err, identity.ErrForbidden) && !errors.Is(err, errMissingAuthContext) && !errors.Is(err, errMissingPrincipal) {
				return toolError(errors.New("internal failure")), nil
			}
			return toolError(err), nil
		}
		response, err := a.Kernel.Execute(ctx, usecases.Request{
			UseCase: descriptor.ID, UseCaseVersion: descriptor.Version, Surface: usecases.SurfaceMCP, PrincipalKind: identityContext.PrincipalKind,
			Actor: identityContext.Actor, WorkspaceID: identityContext.WorkspaceID,
			Input: request.Params.Arguments, RequestID: identityContext.RequestID,
			IdempotencyKey: identityContext.IdempotencyKey,
		})
		if errors.Is(err, usecases.ErrAuthorizationUnavailable) {
			return toolError(errors.New("internal failure")), nil
		}
		if err != nil {
			return toolError(err), nil
		}
		payload := response.Data
		if payload == nil {
			payload = response
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return toolError(fmt.Errorf("encode tool result failed")), nil
		}
		var structured any
		_ = json.Unmarshal(raw, &structured)
		return &mcp.CallToolResult{
			Content:           []mcp.Content{&mcp.TextContent{Text: string(raw)}},
			StructuredContent: structured,
		}, nil
	}
}

func toolError(err error) *mcp.CallToolResult {
	result := &mcp.CallToolResult{}
	result.SetError(err)
	return result
}
