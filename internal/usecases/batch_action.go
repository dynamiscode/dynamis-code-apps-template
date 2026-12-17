package usecases

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

const defaultBatchMaxItems = 100

// BatchActionSpec describes one first-class batch wrapper around an existing
// action descriptor. Metadata not supplied here is inherited from the parent
// so scope, risk, permissions, principal kinds, and classification stay in
// lockstep with the action it batches.
type BatchActionSpec struct {
	ParentID          string
	ID                string
	Title             string
	Description       string
	AuditAction       string
	Recovery          string
	MaxItems          int
	Mode              BatchMode
	SupportedSurfaces []Surface
	DefaultSurfaces   []Surface
}

// BatchActionID derives the conventional batch identifier for a parent action:
// clients_archive_v1 -> clients_bulk_archive_v1.
func BatchActionID(parentID string) string {
	base := strings.TrimSuffix(parentID, "_v1")
	if index := strings.LastIndex(base, "_"); index > 0 {
		return base[:index] + "_bulk_" + base[index+1:] + "_v1"
	}
	return base + "_bulk_v1"
}

// DefineBatchActionsForIDs creates batch wrappers for each parent ID present in
// parents. IDs that are not present are skipped so callers can pass the full
// parent set of a domain whose optional capabilities may not be configured.
func DefineBatchActionsForIDs(parents []*Descriptor, ids []string) ([]*Descriptor, error) {
	byID := make(map[string]*Descriptor, len(parents))
	for _, parent := range parents {
		if parent != nil {
			byID[parent.ID] = parent
		}
	}
	specs := make([]BatchActionSpec, 0, len(ids))
	for _, id := range ids {
		if _, ok := byID[id]; ok {
			specs = append(specs, BatchActionSpec{ParentID: id})
		}
	}
	return DefineBatchActions(parents, specs)
}

// DefineBatchActions creates one bounded batch descriptor per spec, wrapping
// the parent action's handler. Each item is validated and executed
// independently and reports its own success or failure.
func DefineBatchActions(parents []*Descriptor, specs []BatchActionSpec) ([]*Descriptor, error) {
	byID := make(map[string]*Descriptor, len(parents))
	for _, parent := range parents {
		if parent != nil {
			byID[parent.ID] = parent
		}
	}
	descriptors := make([]*Descriptor, 0, len(specs))
	for _, spec := range specs {
		parent, ok := byID[spec.ParentID]
		if !ok {
			return nil, fmt.Errorf("batch action %q requires registered parent use case %q", spec.ParentID, spec.ParentID)
		}
		descriptor, err := DefineBatchAction(parent, spec)
		if err != nil {
			return nil, err
		}
		descriptors = append(descriptors, descriptor)
	}
	return descriptors, nil
}

// DefineBatchAction wraps one parent action descriptor as a first-class batch
// use case. The batch reuses the parent's input schema per item and invokes the
// parent handler for each normalized item.
func DefineBatchAction(parent *Descriptor, spec BatchActionSpec) (*Descriptor, error) {
	if parent == nil {
		return nil, errors.New("batch action requires a parent descriptor")
	}
	if spec.ParentID == "" {
		spec.ParentID = parent.ID
	}
	if spec.ParentID != parent.ID {
		return nil, fmt.Errorf("batch action parent %q does not match descriptor %q", spec.ParentID, parent.ID)
	}
	id := spec.ID
	if id == "" {
		id = BatchActionID(parent.ID)
	}
	maxItems := spec.MaxItems
	if maxItems == 0 {
		maxItems = defaultBatchMaxItems
	}
	if maxItems < 1 || maxItems > defaultBatchMaxItems {
		return nil, fmt.Errorf("batch use case %q maxItems must be between 1 and %d", id, defaultBatchMaxItems)
	}
	mode := spec.Mode
	if mode == "" {
		mode = BatchModePartial
	}
	if !mode.Valid() {
		return nil, fmt.Errorf("batch use case %q has invalid mode %q", id, mode)
	}
	title := spec.Title
	if title == "" {
		title = parent.Title + " in bulk"
	}
	description := spec.Description
	if description == "" {
		description = fmt.Sprintf("Run %q for up to %d items in one bounded batch. Each item is validated, executed, and reported independently.", parent.Title, maxItems)
	}
	auditAction := spec.AuditAction
	if auditAction == "" {
		if parent.AuditAction != "" {
			auditAction = parent.AuditAction + ".bulk"
		} else {
			auditAction = id
		}
	}
	recovery := spec.Recovery
	if recovery == "" {
		recovery = parent.Recovery
	}
	scope := parent.Scope
	if scope == "" {
		scope = ScopeWorkspace
	}
	supported := spec.SupportedSurfaces
	if len(supported) == 0 {
		supported = append([]Surface(nil), parent.SupportedSurfaces...)
	}
	if len(supported) == 0 {
		supported = AllSurfaces()
	}
	// A batch wrapper may join the assistant surface only when the parent
	// carries a real server-owned proposal handler: the wrapper then derives
	// an exact aggregate proposal from the per-item parent proposals (see
	// proposeBatchAction). Without one, the wrapper stays off the assistant
	// surface whenever the parent also supports another transport surface, and
	// the assistant adapter hides writable descriptors without a proposal.
	keepAssistant := parent.Propose() != nil && (parent.Supports(SurfaceAssistant) ||
		containsSurface(spec.SupportedSurfaces, SurfaceAssistant) ||
		containsSurface(spec.DefaultSurfaces, SurfaceAssistant))
	if !keepAssistant {
		supported = withoutAssistantWhenOtherSurface(supported)
	}
	defaults := spec.DefaultSurfaces
	if len(defaults) == 0 {
		defaults = append([]Surface(nil), parent.DefaultSurfaces...)
	}
	if len(defaults) == 0 {
		defaults = supported
	}
	if !keepAssistant {
		defaults = withoutAssistantWhenOtherSurface(defaults)
	}
	meta := Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions:        append([]identity.Permission(nil), parent.Permissions...),
		PrincipalKinds:     append([]PrincipalKind(nil), parent.PrincipalKinds...),
		Risk:               parent.Risk,
		Classification:     parent.Classification,
		AuditAction:        auditAction,
		Recovery:           recovery,
		ExceptionCandidate: parent.ExceptionCandidate,
		Scope:              scope,
		TokenKind:          parent.TokenKind,
		SupportedSurfaces:  supported,
		DefaultSurfaces:    defaults,
		Batch:              &BatchSpec{Action: parent.ID, MaxItems: maxItems, Mode: mode, Deduplicate: true},
	}
	inputSchema, err := batchInputSchema(parent.InputSchema(), maxItems)
	if err != nil {
		return nil, fmt.Errorf("batch use case %q input schema: %w", id, err)
	}
	options := make([]Option, 0, 1)
	if parent.Propose() != nil {
		options = append(options, WithPropose(proposeBatchAction(parent, maxItems)))
	}
	return DefineRaw(
		meta,
		inputSchema,
		json.RawMessage(`{"type":"object"}`),
		func(ctx context.Context, ex Execution, raw json.RawMessage) (Response, error) {
			return executeBatchAction(parent, mode, ctx, ex, raw)
		},
		options...,
	)
}

// maxBatchProposalArgumentsBytes mirrors the assistant service cap on stored
// approval arguments (internal/assistant maxToolArgumentBytes). A batch whose
// canonical arguments exceed it can never be proposed or dispatched, so the
// proposer fails closed instead of surfacing an unusable write.
const maxBatchProposalArgumentsBytes = 4096

// proposeBatchAction builds the exact aggregate proposal for a batch wrapper
// from the parent's own proposal handler. Each item is validated, deduped,
// and limited exactly as the kernel normalizes batch input, then proposed
// through the parent without mutating. The aggregate binds every item's
// target identity and per-item precondition hash into one SHA-256 hash and
// carries the canonical per-item arguments (satisfying any parent-injected
// preconditions such as expectedVersion), so the assistant approval flow can
// re-propose at dispatch, compare hashes, and reject stale state before the
// batch handler rechecks each parent precondition while applying items.
func proposeBatchAction(parent *Descriptor, maxItems int) ProposeHandler {
	return func(ctx context.Context, ex Execution, value any) (any, error) {
		raw, ok := value.(json.RawMessage)
		if !ok {
			return nil, fmt.Errorf("%w: batch proposal input type mismatch", ErrInvalidInput)
		}
		var envelope struct {
			Items []json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return nil, fmt.Errorf("%w: batch items are invalid", ErrInvalidInput)
		}
		if len(envelope.Items) == 0 || len(envelope.Items) > maxItems {
			return nil, fmt.Errorf("%w: batch size must be between 1 and %d", ErrInvalidInput, maxItems)
		}
		seen := make(map[string]bool, len(envelope.Items))
		unique := make([]json.RawMessage, 0, len(envelope.Items))
		for _, item := range envelope.Items {
			var compact bytes.Buffer
			if err := json.Compact(&compact, item); err != nil {
				return nil, fmt.Errorf("%w: batch item is not valid JSON", ErrInvalidInput)
			}
			if seen[compact.String()] {
				continue
			}
			seen[compact.String()] = true
			unique = append(unique, append(json.RawMessage(nil), item...))
		}
		parentEx := ex
		parentEx.Descriptor = parent
		hash := sha256.New()
		canonicalItems := make([]json.RawMessage, 0, len(unique))
		targetSummaries := make([]string, 0, len(unique))
		consequences := make([]string, 0, len(unique))
		preconditions := make([]string, 0, len(unique))
		targetType := ""
		commonTargetType := true
		var targetKey int64
		for index, item := range unique {
			if err := parent.validateInput(item); err != nil {
				return nil, fmt.Errorf("%w: item %d: %v", ErrInvalidInput, index, err)
			}
			decoded, err := parent.decodeInput(item)
			if err != nil {
				return nil, fmt.Errorf("%w: item %d: %v", ErrInvalidInput, index, err)
			}
			if parent.scope != nil {
				if err := parent.scope(ctx, parentEx, decoded); err != nil {
					return nil, err
				}
			}
			result, err := parent.Propose()(ctx, parentEx, decoded)
			if err != nil {
				return nil, err
			}
			proposal, ok := result.(workspacetools.Proposal)
			if !ok {
				return nil, fmt.Errorf("batch parent %q returned an invalid proposal", parent.ID)
			}
			identity := proposal.TargetSummary
			if identity == "" && proposal.TargetType != "" {
				identity = proposal.TargetType + ":" + strconv.FormatInt(proposal.TargetKey, 10)
			}
			if identity == "" {
				return nil, fmt.Errorf("batch parent %q proposal for item %d has no target identity", parent.ID, index)
			}
			canonicalItem := item
			if len(proposal.Arguments) > 0 {
				canonicalItem = proposal.Arguments
			}
			if err := parent.validateInput(canonicalItem); err != nil {
				return nil, fmt.Errorf("%w: item %d canonical arguments: %v", ErrInvalidInput, index, err)
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, canonicalItem); err != nil {
				return nil, fmt.Errorf("%w: item %d canonical arguments are invalid", ErrInvalidInput, index)
			}
			fmt.Fprintf(hash, "%d\x00%s\x00%d\x00%s\x00%s\n", index, proposal.TargetType, proposal.TargetKey, proposal.PreconditionHash, compact.String())
			canonicalItems = append(canonicalItems, append(json.RawMessage(nil), canonicalItem...))
			targetSummaries = append(targetSummaries, identity)
			effect := proposal.Consequences
			if effect == "" {
				effect = identity
			}
			consequences = append(consequences, effect)
			precondition := proposal.PreconditionSummary
			if precondition == "" {
				precondition = proposal.PreconditionHash
			}
			if precondition != "" {
				preconditions = append(preconditions, identity+": "+precondition)
			}
			if index == 0 {
				targetType = proposal.TargetType
			} else if targetType != proposal.TargetType {
				commonTargetType = false
			}
			targetKey = proposal.TargetKey
		}
		encoded, err := json.Marshal(struct {
			Items []json.RawMessage `json:"items"`
		}{Items: canonicalItems})
		if err != nil {
			return nil, err
		}
		if len(encoded) > maxBatchProposalArgumentsBytes {
			return nil, fmt.Errorf("%w: batch proposal exceeds the assistant argument limit", ErrInvalidInput)
		}
		if len(unique) != 1 {
			targetKey = 0
		}
		if !commonTargetType {
			targetType = ""
		}
		return workspacetools.Proposal{
			TargetType:          targetType,
			TargetKey:           targetKey,
			TargetSummary:       strings.Join(targetSummaries, "; "),
			Consequences:        strings.Join(consequences, "; "),
			PreconditionHash:    "batch-v1:" + hex.EncodeToString(hash.Sum(nil)),
			PreconditionSummary: strings.Join(preconditions, "; "),
			Arguments:           encoded,
		}, nil
	}
}

func withoutAssistantWhenOtherSurface(surfaces []Surface) []Surface {
	filtered := make([]Surface, 0, len(surfaces))
	for _, surface := range surfaces {
		if surface != SurfaceAssistant {
			filtered = append(filtered, surface)
		}
	}
	if len(filtered) == 0 {
		return surfaces
	}
	return filtered
}

func executeBatchAction(parent *Descriptor, mode BatchMode, ctx context.Context, ex Execution, raw json.RawMessage) (Response, error) {
	var envelope struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return Response{}, fmt.Errorf("%w: batch items are invalid", ErrInvalidInput)
	}
	if mode == BatchModeAtomic {
		for index, item := range envelope.Items {
			if err := parent.validateInput(item); err != nil {
				return Response{}, fmt.Errorf("%w: item %d: %v", ErrInvalidInput, index, err)
			}
		}
	}
	reply := BatchReply[any]{Mode: mode, Items: make([]BatchItem[any], 0, len(envelope.Items))}
	for index, item := range envelope.Items {
		if err := parent.validateInput(item); err != nil {
			failure := BatchItem[any]{Index: index, Status: "failed", Code: "invalid_input", Error: err.Error()}
			if mode == BatchModeAtomic {
				return Response{}, fmt.Errorf("%w: item %d: %v", ErrInvalidInput, index, err)
			}
			reply.Items = append(reply.Items, failure)
			continue
		}
		decoded, err := parent.decodeInput(item)
		if err != nil {
			failure := BatchItem[any]{Index: index, Status: "failed", Code: "invalid_input", Error: err.Error()}
			if mode == BatchModeAtomic {
				return Response{}, fmt.Errorf("%w: item %d: %v", ErrInvalidInput, index, err)
			}
			reply.Items = append(reply.Items, failure)
			continue
		}
		response, err := parent.invoke(ctx, ex, decoded)
		if err != nil {
			if mode == BatchModeAtomic {
				return Response{}, err
			}
			status, code := "failed", "failed"
			switch {
			case errors.Is(err, identity.ErrForbidden), errors.Is(err, ErrForbidden):
				status, code = "skipped", "forbidden"
			case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrIdempotencyKeyRequired), errors.Is(err, ErrIdempotencyConflict):
				code = "invalid_input"
			}
			reply.Items = append(reply.Items, BatchItem[any]{Index: index, Status: status, Code: code, Error: err.Error()})
			continue
		}
		result := Reply[any]{Data: response.Data, Summary: response.Summary, Reference: response.Reference}
		reply.Items = append(reply.Items, BatchItem[any]{Index: index, Status: "completed", Result: &result})
	}
	return Response{
		Data:    reply,
		Summary: fmt.Sprintf("Batch processed %d item(s).", len(reply.Items)),
	}, nil
}

func batchInputSchema(parentSchema json.RawMessage, maxItems int) (json.RawMessage, error) {
	var itemSchema map[string]any
	if err := json.Unmarshal(parentSchema, &itemSchema); err != nil {
		return nil, err
	}
	root := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"items": map[string]any{
				"type":     "array",
				"minItems": 1,
				"maxItems": maxItems,
				"items":    itemSchema,
			},
		},
		"required":             []any{"items"},
		"additionalProperties": false,
	}
	for _, key := range []string{"$defs", "definitions"} {
		if defs, ok := itemSchema[key]; ok {
			root[key] = defs
			delete(itemSchema, key)
		}
	}
	encoded, err := json.Marshal(root)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(encoded), nil
}
