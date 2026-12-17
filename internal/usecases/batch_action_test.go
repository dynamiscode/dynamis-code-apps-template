package usecases_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

type batchTestItem struct {
	ID string `json:"id"`
}

func batchTestParent(t *testing.T, id string) *usecases.Descriptor {
	t.Helper()
	parent, err := usecases.Define(batchTestMeta(id), func(_ context.Context, _ usecases.Execution, input batchTestItem) (usecases.Reply[string], error) {
		switch input.ID {
		case "forbidden":
			return usecases.Reply[string]{}, identity.ErrForbidden
		case "invalid":
			return usecases.Reply[string]{}, usecases.ErrInvalidInput
		case "boom":
			return usecases.Reply[string]{}, errors.New("boom")
		default:
			return usecases.Reply[string]{Data: input.ID, Summary: "done"}, nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return parent
}

func batchTestMeta(id string) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: "Archive records", Description: "Archive one record.",
		Permissions: []identity.Permission{"clients:archive"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskWrite, Classification: usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy),
		AuditAction: "record.archive", Recovery: "Restore the record.",
		SupportedSurfaces: []usecases.Surface{usecases.SurfaceAPI, usecases.SurfaceMCP},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAPI},
	}
}

func TestBatchActionInheritsParentMetadataAndValidatesRegistry(t *testing.T) {
	parent := batchTestParent(t, "records_archive_v1")
	registry := usecases.NewRegistry()
	if err := registry.Register(parent); err != nil {
		t.Fatal(err)
	}
	batch, err := usecases.DefineBatchAction(parent, usecases.BatchActionSpec{})
	if err != nil {
		t.Fatal(err)
	}
	if batch.ID != "records_bulk_archive_v1" || batch.Batch == nil {
		t.Fatalf("batch descriptor = %+v", batch.Meta)
	}
	if batch.Batch.Action != parent.ID || batch.Batch.MaxItems != 100 || batch.Batch.Mode != usecases.BatchModePartial || !batch.Batch.Deduplicate {
		t.Fatalf("batch spec = %+v", batch.Batch)
	}
	if batch.Risk != parent.Risk || batch.Classification != parent.Classification || batch.Scope != parent.Scope {
		t.Fatalf("batch metadata did not inherit parent: %+v vs %+v", batch.Meta, parent.Meta)
	}
	if len(batch.Permissions) != 1 || batch.Permissions[0] != parent.Permissions[0] {
		t.Fatalf("batch permissions = %v", batch.Permissions)
	}
	if err := registry.Register(batch); err != nil {
		t.Fatal(err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	missingParent, err := usecases.DefineBatchAction(parent, usecases.BatchActionSpec{ParentID: "other_v1"})
	if err == nil || missingParent != nil {
		t.Fatalf("expected parent mismatch error, got %v %v", missingParent, err)
	}
	oversize, err := usecases.DefineBatchAction(parent, usecases.BatchActionSpec{MaxItems: 101})
	if err == nil || oversize != nil {
		t.Fatalf("expected max items error, got %v %v", oversize, err)
	}
}

func TestBatchActionExecutionDeduplicatesPartialFailuresAndPermissionDenial(t *testing.T) {
	parent := batchTestParent(t, "records_archive_v1")
	registry := usecases.NewRegistry()
	if err := registry.Register(parent); err != nil {
		t.Fatal(err)
	}
	batch, err := usecases.DefineBatchAction(parent, usecases.BatchActionSpec{})
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(batch); err != nil {
		t.Fatal(err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:archive": true}})
	if err != nil {
		t.Fatal(err)
	}
	actor := actorFixture()
	raw := json.RawMessage(`{"items":[{"id":"a"},{"id":"a"},{"id":"forbidden"},{"id":"invalid"},{"id":"boom"}]}`)
	response, err := kernel.Execute(context.Background(), usecases.Request{
		UseCase: batch.ID, Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind,
		Actor: actor.principal, WorkspaceID: actor.workspace, Input: raw,
	})
	if err != nil {
		t.Fatalf("execute batch: %v", err)
	}
	reply, ok := response.Data.(usecases.BatchReply[any])
	if !ok || len(reply.Items) != 4 {
		t.Fatalf("batch reply = %#v", response.Data)
	}
	if reply.Items[0].Status != "completed" || reply.Items[0].Result == nil || reply.Items[0].Result.Data != "a" {
		t.Fatalf("first item = %+v", reply.Items[0])
	}
	if reply.Items[1].Status != "skipped" || reply.Items[1].Code != "forbidden" {
		t.Fatalf("forbidden item = %+v", reply.Items[1])
	}
	if reply.Items[2].Status != "failed" || reply.Items[2].Code != "invalid_input" {
		t.Fatalf("invalid item = %+v", reply.Items[2])
	}
	if reply.Items[3].Status != "failed" || reply.Items[3].Code != "failed" {
		t.Fatalf("failed item = %+v", reply.Items[3])
	}

	items := make([]map[string]string, 0, 101)
	for index := 1; index <= 101; index++ {
		items = append(items, map[string]string{"id": strconv.Itoa(index)})
	}
	tooMany, err := json.Marshal(map[string]any{"items": items})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kernel.Execute(context.Background(), usecases.Request{
		UseCase: batch.ID, Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind,
		Actor: actor.principal, WorkspaceID: actor.workspace, Input: tooMany,
	}); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("expected max item failure, got %v", err)
	}

	deniedRegistry := usecases.NewRegistry()
	if err := deniedRegistry.Register(parent); err != nil {
		t.Fatal(err)
	}
	deniedBatch, err := usecases.DefineBatchAction(parent, usecases.BatchActionSpec{})
	if err != nil {
		t.Fatal(err)
	}
	if err := deniedRegistry.Register(deniedBatch); err != nil {
		t.Fatal(err)
	}
	deniedKernel, err := usecases.NewKernel(deniedRegistry, &fakeAuthorizer{allowed: map[identity.Permission]bool{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deniedKernel.Execute(context.Background(), usecases.Request{
		UseCase: deniedBatch.ID, Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind,
		Actor: actor.principal, WorkspaceID: actor.workspace,
		Input: json.RawMessage(`{"items":[{"id":"a"}]}`),
	}); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("expected permission denial, got %v", err)
	}
}

func TestBatchActionWrapsRawParentSchemaAndHonorsAtomicMode(t *testing.T) {
	parent, err := usecases.DefineRaw(batchTestMeta("raw_records_update_v1"),
		json.RawMessage(`{"type":"object","$defs":{"Name":{"type":"string"}},"properties":{"name":{"$ref":"#/$defs/Name"}},"required":["name"],"additionalProperties":false}`),
		json.RawMessage(`{"type":"object"}`),
		func(_ context.Context, _ usecases.Execution, raw json.RawMessage) (usecases.Response, error) {
			var input struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(raw, &input); err != nil {
				return usecases.Response{}, usecases.ErrInvalidInput
			}
			if input.Name == "bad" {
				return usecases.Response{}, usecases.ErrInvalidInput
			}
			return usecases.Response{Data: input.Name, Summary: "ok"}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := usecases.DefineBatchAction(parent, usecases.BatchActionSpec{Mode: usecases.BatchModeAtomic})
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range []*usecases.Descriptor{parent, batch} {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:archive": true}})
	if err != nil {
		t.Fatal(err)
	}
	actor := actorFixture()
	response, err := kernel.Execute(context.Background(), usecases.Request{
		UseCase: batch.ID, Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind,
		Actor: actor.principal, WorkspaceID: actor.workspace,
		Input: json.RawMessage(`{"items":[{"name":"ok"}]}`),
	})
	if err != nil {
		t.Fatalf("execute raw batch: %v", err)
	}
	reply, ok := response.Data.(usecases.BatchReply[any])
	if !ok || len(reply.Items) != 1 || reply.Items[0].Status != "completed" || reply.Mode != usecases.BatchModeAtomic {
		t.Fatalf("raw batch reply = %#v", response.Data)
	}
	if _, err := kernel.Execute(context.Background(), usecases.Request{
		UseCase: batch.ID, Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind,
		Actor: actor.principal, WorkspaceID: actor.workspace,
		Input: json.RawMessage(`{"items":[{"name":"ok"},{"name":"bad"}]}`),
	}); !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("expected atomic failure, got %v", err)
	}
}

type versionedBatchItem struct {
	ID      string `json:"id"`
	Version int64  `json:"version,omitempty"`
}

func versionedBatchParent(t *testing.T, store map[string]int64) *usecases.Descriptor {
	t.Helper()
	meta := batchTestMeta("records_update_v1")
	meta.SupportedSurfaces = []usecases.Surface{usecases.SurfaceAPI, usecases.SurfaceAssistant}
	meta.DefaultSurfaces = []usecases.Surface{usecases.SurfaceAPI, usecases.SurfaceAssistant}
	parent, err := usecases.Define(meta, func(_ context.Context, _ usecases.Execution, input versionedBatchItem) (usecases.Reply[string], error) {
		current, ok := store[input.ID]
		if !ok || current != input.Version {
			return usecases.Reply[string]{}, fmt.Errorf("%w: stale version for %s", workspacetools.ErrPreconditionFailed, input.ID)
		}
		store[input.ID]++
		return usecases.Reply[string]{Data: input.ID, Summary: "updated", Reference: &usecases.Reference{Type: "record", ID: input.ID}}, nil
	}, usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
		input := value.(versionedBatchItem)
		current, ok := store[input.ID]
		if !ok {
			return nil, usecases.ErrInvalidInput
		}
		canonical, err := json.Marshal(map[string]any{"id": input.ID, "version": current})
		if err != nil {
			return nil, err
		}
		return workspacetools.Proposal{
			TargetType: "record", TargetSummary: "record " + input.ID,
			Consequences: "Updates record " + input.ID + ".", PreconditionHash: fmt.Sprintf("%s:v%d", input.ID, current),
			PreconditionSummary: fmt.Sprintf("record %s at version %d", input.ID, current), Arguments: canonical,
		}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	return parent
}

func TestBatchActionProposalAggregateStaleRejectionAndExecution(t *testing.T) {
	store := map[string]int64{"a": 1, "b": 1}
	parent := versionedBatchParent(t, store)
	batch, err := usecases.DefineBatchAction(parent, usecases.BatchActionSpec{})
	if err != nil {
		t.Fatal(err)
	}
	if batch.Propose() == nil || !batch.Supports(usecases.SurfaceAssistant) {
		t.Fatalf("batch with proposing parent must expose an exact assistant proposal: propose=%v supports=%v", batch.Propose() != nil, batch.Supports(usecases.SurfaceAssistant))
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range []*usecases.Descriptor{parent, batch} {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	actor := actorFixture()
	propose := func(kernel *usecases.Kernel, raw json.RawMessage) (workspacetools.Proposal, error) {
		value, err := kernel.Propose(context.Background(), usecases.Request{
			UseCase: batch.ID, Surface: usecases.SurfaceAssistant, PrincipalKind: usecases.PrincipalAssistantDelegation,
			Actor: actor.principal, WorkspaceID: actor.workspace, Input: raw,
		})
		if err != nil {
			return workspacetools.Proposal{}, err
		}
		proposal, ok := value.(workspacetools.Proposal)
		if !ok {
			return workspacetools.Proposal{}, fmt.Errorf("proposal type %T", value)
		}
		return proposal, nil
	}
	kernel, err := usecases.NewKernel(registry, &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:archive": true}})
	if err != nil {
		t.Fatal(err)
	}
	raw := json.RawMessage(`{"items":[{"id":"a"},{"id":"a"},{"id":"b"}]}`)
	proposal, err := propose(kernel, raw)
	if err != nil {
		t.Fatalf("propose batch: %v", err)
	}
	if !strings.HasPrefix(proposal.PreconditionHash, "batch-v1:") || proposal.TargetType != "record" || proposal.TargetKey != 0 {
		t.Fatalf("aggregate proposal = %+v", proposal)
	}
	if !strings.Contains(proposal.TargetSummary, "record a") || !strings.Contains(proposal.TargetSummary, "record b") ||
		!strings.Contains(proposal.Consequences, "Updates record a") || !strings.Contains(proposal.Consequences, "Updates record b") ||
		!strings.Contains(proposal.PreconditionSummary, "record a at version 1") || !strings.Contains(proposal.PreconditionSummary, "record b at version 1") {
		t.Fatalf("aggregate proposal is not exact: %+v", proposal)
	}
	var envelope struct {
		Items []versionedBatchItem `json:"items"`
	}
	if err := json.Unmarshal(proposal.Arguments, &envelope); err != nil || len(envelope.Items) != 2 ||
		envelope.Items[0] != (versionedBatchItem{ID: "a", Version: 1}) || envelope.Items[1] != (versionedBatchItem{ID: "b", Version: 1}) {
		t.Fatalf("canonical arguments = %s (%v)", proposal.Arguments, err)
	}
	again, err := propose(kernel, raw)
	if err != nil || again.PreconditionHash != proposal.PreconditionHash {
		t.Fatalf("stable re-proposal = %+v %v", again, err)
	}

	// Stale precondition: state moves after proposal, re-proposal must differ
	// and executing the approved (now stale) arguments must not apply b.
	store["b"] = 2
	stale, err := propose(kernel, proposal.Arguments)
	if err != nil {
		t.Fatalf("re-propose stale batch: %v", err)
	}
	if stale.PreconditionHash == proposal.PreconditionHash {
		t.Fatal("stale precondition was not detected by re-proposal")
	}
	execute := func(input json.RawMessage) usecases.BatchReply[any] {
		response, err := kernel.Execute(context.Background(), usecases.Request{
			UseCase: batch.ID, Surface: usecases.SurfaceAssistant, PrincipalKind: usecases.PrincipalAssistantDelegation,
			Actor: actor.principal, WorkspaceID: actor.workspace, Input: input,
		})
		if err != nil {
			t.Fatalf("execute approved batch: %v", err)
		}
		reply, ok := response.Data.(usecases.BatchReply[any])
		if !ok {
			t.Fatalf("batch reply type %T", response.Data)
		}
		return reply
	}
	reply := execute(proposal.Arguments)
	if len(reply.Items) != 2 || reply.Items[0].Status != "completed" || reply.Items[1].Status != "failed" || store["a"] != 2 || store["b"] != 2 {
		t.Fatalf("stale execution applied partially wrong: %+v store=%v", reply.Items, store)
	}

	// Fresh approval executes end to end.
	store["a"], store["b"] = 1, 2
	fresh, err := propose(kernel, json.RawMessage(`{"items":[{"id":"a"},{"id":"b"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	reply = execute(fresh.Arguments)
	if len(reply.Items) != 2 || reply.Items[0].Status != "completed" || reply.Items[1].Status != "completed" || store["a"] != 2 || store["b"] != 3 {
		t.Fatalf("fresh approved batch = %+v store=%v", reply.Items, store)
	}

	deniedKernel, err := usecases.NewKernel(registry, &fakeAuthorizer{allowed: map[identity.Permission]bool{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := propose(deniedKernel, raw); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("expected proposal permission denial, got %v", err)
	}
}

func TestBatchActionWithoutParentProposalStaysOffAssistant(t *testing.T) {
	parent := batchTestParent(t, "records_archive_v1")
	batch, err := usecases.DefineBatchAction(parent, usecases.BatchActionSpec{})
	if err != nil {
		t.Fatal(err)
	}
	if batch.Propose() != nil {
		t.Fatal("batch without a parent proposal handler gained a generic proposal")
	}
	if batch.Supports(usecases.SurfaceAssistant) {
		t.Fatal("batch without a parent proposal handler stayed on the assistant surface")
	}
}
