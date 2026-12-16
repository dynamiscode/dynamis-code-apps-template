package assistant

import (
	"context"

	"example.com/dynamis-code/apps-template/internal/assistantrefs"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type referenceAdapter struct {
	core *assistantrefs.Resolver
}

// NewReferenceResolver adapts the capability-neutral reference resolver to
// the assistant service contract.
func NewReferenceResolver(core *assistantrefs.Resolver) ReferenceResolver {
	return &referenceAdapter{core: core}
}

func (a *referenceAdapter) Resolve(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, refs []ReferenceInput) ([]ResolvedReference, error) {
	inputs := make([]assistantrefs.Reference, 0, len(refs))
	for _, ref := range refs {
		inputs = append(inputs, assistantrefs.Reference{Kind: ref.Kind, Type: ref.Type, ID: ref.ID, Query: ref.Query})
	}
	resolved, err := a.core.Resolve(ctx, actor, workspaceID, inputs)
	if err != nil {
		return nil, err
	}
	out := make([]ResolvedReference, 0, len(resolved))
	for _, item := range resolved {
		out = append(out, ResolvedReference{
			Kind: item.Kind, Type: item.Type, Available: item.Available,
			Label: item.Label, Summary: item.Summary, Query: item.Query, Context: item.Context,
		})
	}
	return out, nil
}
