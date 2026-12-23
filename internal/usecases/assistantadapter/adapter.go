// Package assistantadapter exposes registry use cases as workspace assistant
// tools. Approval policy remains in the assistant service; this adapter only
// translates the shared descriptor and routes execution through the kernel.
package assistantadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type Adapter struct {
	Registry *usecases.Registry
	Kernel   *usecases.Kernel
	Exposure usecases.Exposure
}

func New(registry *usecases.Registry, kernel *usecases.Kernel, exposure usecases.Exposure) (*Adapter, error) {
	if registry == nil || kernel == nil {
		return nil, fmt.Errorf("use-case registry and kernel are required")
	}
	if err := exposure.Validate(registry); err != nil {
		return nil, err
	}
	return &Adapter{Registry: registry, Kernel: kernel, Exposure: exposure}, nil
}

// FromWorkspaceTool registers an existing assistant tool descriptor as a
// first-class use case. Capabilities can migrate to Define incrementally while
// their existing assistant behavior already executes through the kernel.
func FromWorkspaceTool(tool workspacetools.Tool) (*usecases.Descriptor, error) {
	if tool.Name == "" || len(tool.RequiredPermissions()) == 0 || tool.RequiredPermissions()[0] == "" || len(tool.Schema) == 0 {
		return nil, fmt.Errorf("workspace tool requires name, permission, and schema")
	}
	meta := usecases.Meta{
		ID: tool.Name, Version: "v1", Title: tool.Title, Description: tool.Description,
		Permissions:    tool.RequiredPermissions(),
		PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalAssistantDelegation},
		Risk:           usecases.Risk(tool.Risk),
		Classification: usecases.ActionClassification{
			Class: tool.Classification.Class, Category: tool.Classification.Category, Version: tool.Classification.Version,
		},
		AuditAction: tool.AuditAction, Recovery: tool.Recovery,
		ExceptionCandidate: tool.ExceptionCandidate, NonDelegable: tool.NonDelegable,
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAssistant},
	}
	options := make([]usecases.Option, 0, 1)
	if tool.Propose != nil {
		rawPropose := tool.Propose
		options = append(options, usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			raw, ok := value.(json.RawMessage)
			if !ok {
				return nil, fmt.Errorf("workspace tool proposal input type mismatch")
			}
			return rawPropose(ctx, ex.Actor, ex.WorkspaceID, raw)
		}))
	}
	return usecases.DefineRaw(meta, append(json.RawMessage(nil), tool.Schema...), nil, func(ctx context.Context, ex usecases.Execution, raw json.RawMessage) (usecases.Response, error) {
		result, err := tool.Execute(ctx, ex.Actor, ex.WorkspaceID, raw)
		if err != nil {
			return usecases.Response{}, err
		}
		response := usecases.Response{Data: result.Output, Summary: result.Summary}
		if result.TargetType != "" || result.TargetKey != 0 {
			response.Reference = &usecases.Reference{Type: result.TargetType, ID: strconv.FormatInt(result.TargetKey, 10)}
		}
		return response, nil
	}, options...)
}

func (a *Adapter) Tools() []workspacetools.Tool {
	descriptors := a.Registry.LatestForSurface(usecases.SurfaceAssistant)
	tools := make([]workspacetools.Tool, 0, len(descriptors))
	for _, descriptor := range descriptors {
		if !a.Exposure.Allows(a.Registry, descriptor, usecases.SurfaceAssistant) {
			continue
		}
		// A writable assistant tool needs a server-owned proposal handler to
		// preview exact consequences and preconditions. Descriptors without one
		// (for example batch wrappers) stay off the assistant catalog instead of
		// surfacing as an unusable write tool.
		if descriptor.Writable() && descriptor.Propose() == nil {
			continue
		}
		var primaryPermission identity.Permission
		if len(descriptor.Permissions) > 0 {
			primaryPermission = descriptor.Permissions[0]
		}
		tool := workspacetools.Tool{
			Name:        descriptor.ID,
			Title:       descriptor.Title,
			Description: descriptor.Description,
			Permission:  primaryPermission,
			Permissions: append([]identity.Permission(nil), descriptor.Permissions...),
			Risk:        string(descriptor.Risk),
			Classification: workspacetools.ActionClassification{
				Class:    descriptor.Classification.Class,
				Category: descriptor.Classification.Category,
				Version:  descriptor.Classification.Version,
			},
			Schema:             descriptor.InputSchema(),
			AuditAction:        descriptor.AuditAction,
			Recovery:           descriptor.Recovery,
			ExceptionCandidate: descriptor.ExceptionCandidate,
			NonDelegable:       descriptor.NonDelegable,
		}
		tool.Execute = func(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Result, error) {
			response, err := a.Kernel.Execute(ctx, usecases.Request{
				UseCase: descriptor.ID, UseCaseVersion: descriptor.Version, Surface: usecases.SurfaceAssistant,
				PrincipalKind: usecases.PrincipalAssistantDelegation,
				Actor:         actor, WorkspaceID: workspaceID, Input: raw,
			})
			if err != nil {
				return workspacetools.Result{}, err
			}
			result := workspacetools.Result{Output: response.Data, Summary: response.Summary}
			if response.Reference != nil {
				result.TargetType = response.Reference.Type
				if parsed, parseErr := strconv.ParseInt(response.Reference.ID, 10, 64); parseErr == nil {
					result.TargetKey = parsed
				}
			}
			return result, nil
		}
		if descriptor.Writable() && descriptor.Propose() != nil {
			tool.Propose = func(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, raw json.RawMessage) (workspacetools.Proposal, error) {
				value, err := a.Kernel.Propose(ctx, usecases.Request{
					UseCase: descriptor.ID, UseCaseVersion: descriptor.Version, Surface: usecases.SurfaceAssistant,
					PrincipalKind: usecases.PrincipalAssistantDelegation,
					Actor:         actor, WorkspaceID: workspaceID, Input: raw,
				})
				if err != nil {
					return workspacetools.Proposal{}, err
				}
				proposal, ok := value.(workspacetools.Proposal)
				if !ok {
					return workspacetools.Proposal{}, fmt.Errorf("use case %q returned an invalid proposal", descriptor.ID)
				}
				return proposal, nil
			}
		}
		tools = append(tools, tool)
	}
	return tools
}
