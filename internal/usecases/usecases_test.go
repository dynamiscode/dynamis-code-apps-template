package usecases_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

type fakeAuthorizer struct {
	allowed map[identity.Permission]bool
	calls   []identity.Permission
}

func (f *fakeAuthorizer) PlanResourceAccess(_ context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.ResourceAccessPlan, error) {
	f.calls = append(f.calls, permission)
	if !f.allowed[permission] {
		return identity.ResourceAccessPlan{}, identity.ErrForbidden
	}
	return identity.ResourceAccessPlan{UserID: actor.UserID, Grants: [][]identity.RoleCondition{nil}}, nil
}

type testActor struct {
	principal identity.Principal
	kind      usecases.PrincipalKind
	workspace identity.WorkspaceID
}

func actorFixture() testActor {
	return testActor{
		principal: identity.Principal{UserID: 7, WorkspaceID: 3, Role: identity.Admin, Permissions: map[identity.Permission]bool{"clients:read": true}},
		kind:      usecases.PrincipalUser, workspace: 3,
	}
}

func testMeta(id string) usecases.Meta {
	return usecases.Meta{
		ID: id, Title: "List records", Description: "List records for the workspace.",
		Permissions: []identity.Permission{"clients:read"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.ActionClassification{},
	}
}

var errOutputSchema = errors.New("output schema unavailable")

type invalidSchemaOutput struct{}

func (invalidSchemaOutput) OutputJSONSchema() (json.RawMessage, error) {
	return nil, errOutputSchema
}

func TestDefinePropagatesCustomOutputSchemaError(t *testing.T) {
	_, err := usecases.Define[struct{}, invalidSchemaOutput](
		testMeta("invalid_output_schema_v1"),
		func(context.Context, usecases.Execution, struct{}) (usecases.Reply[invalidSchemaOutput], error) {
			return usecases.Reply[invalidSchemaOutput]{}, nil
		},
	)
	if !errors.Is(err, errOutputSchema) {
		t.Fatalf("Define error = %v, want %v", err, errOutputSchema)
	}
}

func TestDefineAndDefineRawCloneCallerPermissions(t *testing.T) {
	type input struct {
		Name string `json:"name"`
	}
	type output struct {
		Greeting string `json:"greeting"`
	}
	permissions := []identity.Permission{"clients:read"}
	meta := testMeta("records_clone_v1")
	meta.Permissions = permissions
	descriptor, err := usecases.Define[input, output](meta, func(_ context.Context, _ usecases.Execution, in input) (usecases.Reply[output], error) {
		return usecases.Reply[output]{Data: output{Greeting: in.Name}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	permissions[0] = "mutated:read"
	if descriptor.Permissions[0] != "clients:read" {
		t.Fatalf("mutating caller slice after Define mutated descriptor: %v", descriptor.Permissions)
	}

	rawPermissions := []identity.Permission{"clients:read"}
	rawMeta := testMeta("records_clone_raw_v1")
	rawMeta.Permissions = rawPermissions
	rawDescriptor, err := usecases.DefineRaw(rawMeta, json.RawMessage(`{"type":"object"}`), nil, func(_ context.Context, _ usecases.Execution, _ json.RawMessage) (usecases.Response, error) {
		return usecases.Response{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rawPermissions[0] = "mutated:read"
	if rawDescriptor.Permissions[0] != "clients:read" {
		t.Fatalf("mutating caller slice after DefineRaw mutated descriptor: %v", rawDescriptor.Permissions)
	}
}

func TestKernelAuthorizesAndRunsTypedUseCase(t *testing.T) {
	registry := usecases.NewRegistry()
	type input struct {
		Name string `json:"name"`
	}
	type output struct {
		Greeting string `json:"greeting"`
	}
	descriptor, err := usecases.Define[input, output](testMeta("records_list_v1"), func(_ context.Context, ex usecases.Execution, in input) (usecases.Reply[output], error) {
		if len(ex.Plans) != 1 {
			t.Fatalf("expected one authorization plan, got %#v", ex.Plans)
		}
		return usecases.Reply[output]{Data: output{Greeting: "Hi " + in.Name}, Summary: "Greeted", Reference: &usecases.Reference{Type: "record", ID: "42", Title: in.Name}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(descriptor); err != nil {
		t.Fatal(err)
	}
	authorizer := &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:read": true}}
	kernel, err := usecases.NewKernel(registry, authorizer)
	if err != nil {
		t.Fatal(err)
	}
	actor := actorFixture()
	response, err := kernel.Execute(context.Background(), usecases.Request{
		UseCase: descriptor.ID, Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind,
		Actor: actor.principal, WorkspaceID: actor.workspace, Input: json.RawMessage(`{"name":"Ada"}`), RequestID: "req-1",
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if response.Summary != "Greeted" || response.Reference == nil || response.Reference.ID != "42" {
		t.Fatalf("unexpected response: %#v", response)
	}
	if len(authorizer.calls) != 1 || authorizer.calls[0] != "clients:read" {
		t.Fatalf("expected one permission check, got %#v", authorizer.calls)
	}
}

func TestKernelRejectsInvalidInputAndWrongWorkspace(t *testing.T) {
	registry := usecases.NewRegistry()
	type input struct {
		Count int `json:"count"`
	}
	descriptor, err := usecases.Define[input, string](testMeta("records_count_v1"), func(_ context.Context, _ usecases.Execution, in input) (usecases.Reply[string], error) {
		return usecases.Reply[string]{Data: "ok"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(descriptor); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:read": true}})
	if err != nil {
		t.Fatal(err)
	}
	actor := actorFixture()
	_, err = kernel.Execute(context.Background(), usecases.Request{UseCase: descriptor.ID, Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind, Actor: actor.principal, WorkspaceID: actor.workspace, Input: json.RawMessage(`{"count":"bad"}`)})
	if !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("expected invalid input, got %v", err)
	}
	_, err = kernel.Execute(context.Background(), usecases.Request{UseCase: descriptor.ID, Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind, Actor: actor.principal, WorkspaceID: 99, Input: json.RawMessage(`{"count":1}`)})
	if !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestExposureConfigNarrowsAndEnablesOnlySupportedSurfaces(t *testing.T) {
	registry := usecases.NewRegistry()
	disabled := false
	descriptor, err := usecases.Define[struct{}, string](testMeta("records_custom_v1"), func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
		return usecases.Reply[string]{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	descriptor.DefaultSurfaces = []usecases.Surface{usecases.SurfaceAPI}
	descriptor.SupportedSurfaces = []usecases.Surface{usecases.SurfaceAPI, usecases.SurfaceMCP}
	if err := registry.Register(descriptor); err != nil {
		t.Fatal(err)
	}
	exposure := usecases.Exposure{UseCases: map[string]usecases.ExposureRule{
		descriptor.ID: {Allow: []usecases.Surface{usecases.SurfaceMCP}, Deny: []usecases.Surface{usecases.SurfaceAPI}},
	}}
	if err := exposure.Validate(registry); err != nil {
		t.Fatalf("validate exposure: %v", err)
	}
	if !exposure.Allows(registry, descriptor, usecases.SurfaceMCP) || exposure.Allows(registry, descriptor, usecases.SurfaceAPI) || exposure.Allows(registry, descriptor, usecases.SurfaceAssistant) {
		t.Fatalf("unexpected exposure decision")
	}
	bad := usecases.Exposure{UseCases: map[string]usecases.ExposureRule{descriptor.ID: {Allow: []usecases.Surface{usecases.SurfaceAssistant}}}}
	if err := bad.Validate(registry); err == nil {
		t.Fatal("expected unsupported surface allow to fail validation")
	}
	bad = usecases.Exposure{UseCases: map[string]usecases.ExposureRule{descriptor.ID: {Enabled: &disabled, Allow: []usecases.Surface{usecases.SurfaceMCP}}}}
	if err := bad.Validate(registry); err == nil {
		t.Fatal("expected disabled+allow to fail validation")
	}
	disabledExposure := usecases.Exposure{DisabledUseCases: []string{descriptor.ID}}
	if err := disabledExposure.Validate(registry); err != nil {
		t.Fatal(err)
	}
	if disabledExposure.Allows(registry, descriptor, usecases.SurfaceMCP) {
		t.Fatal("globally disabled use case must not be exposed")
	}
}

func TestLoadExposureFromEnvRejectsUnknownFields(t *testing.T) {
	exposure, err := usecases.LoadExposureFromEnv(func(key string) (string, bool) {
		if key == "USECASE_EXPOSURE_JSON" {
			return `{"disableAll":true}`, true
		}
		return "", false
	})
	if err != nil || !exposure.DisableAll {
		t.Fatalf("load exposure: %#v %v", exposure, err)
	}
	_, err = usecases.LoadExposureFromEnv(func(key string) (string, bool) {
		if key == "USECASE_EXPOSURE_JSON" {
			return `{"unexpected":true}`, true
		}
		return "", false
	})
	if err == nil {
		t.Fatal("expected unknown config field to fail")
	}
}

type memoryAudit struct{ events []usecases.AuditEvent }

func (m *memoryAudit) RecordUseCase(_ context.Context, event usecases.AuditEvent) error {
	m.events = append(m.events, event)
	return nil
}

func TestKernelIdempotencyAuditAndScopeResolver(t *testing.T) {
	registry := usecases.NewRegistry()
	type input struct {
		ID string `json:"id"`
	}
	calls := 0
	sawPlan := false
	descriptor, err := usecases.Define[input, string](usecases.Meta{
		ID: "records_create_v1", Title: "Create record", Description: "Create a record.",
		Permissions: []identity.Permission{"clients:update"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
		Idempotent: true, RequiresKey: true,
		AuditAction: "records.record.created",
	}, func(_ context.Context, ex usecases.Execution, in input) (usecases.Reply[string], error) {
		calls++
		sawPlan = ex.Plans["clients:update"].UserID == 7
		return usecases.Reply[string]{Data: "created-" + in.ID, Summary: "Created record", Reference: &usecases.Reference{Type: "record", ID: in.ID}}, nil
	}, usecases.WithScopeResolver(func(_ context.Context, ex usecases.Execution, value any) error {
		if value.(input).ID == "" {
			return errors.New("missing id")
		}
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(descriptor); err != nil {
		t.Fatal(err)
	}
	audit := &memoryAudit{}
	store := usecases.NewMemoryIdempotencyStore(func() time.Time { return time.Unix(100, 0) })
	kernel, err := usecases.NewKernel(registry, &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:update": true}}, usecases.WithAuditSink(audit), usecases.WithIdempotencyStore(store, time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	actor := actorFixture()
	request := usecases.Request{
		UseCase: descriptor.ID, Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind,
		Actor: actor.principal, WorkspaceID: actor.workspace, Input: json.RawMessage(`{"id":"r1"}`), IdempotencyKey: "same-request",
	}
	first, err := kernel.Execute(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	second, err := kernel.Execute(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || first.Reference == nil || second.Reference == nil || first.Reference.ID != second.Reference.ID {
		t.Fatalf("expected replay without rerun: calls=%d first=%#v second=%#v", calls, first, second)
	}
	if !sawPlan {
		t.Fatal("scope/handler did not receive the resource access plan")
	}
	if len(audit.events) != 1 || !audit.events[0].Success || audit.events[0].AuditAction != "records.record.created" {
		t.Fatalf("unexpected audit events: %#v", audit.events)
	}
	request.IdempotencyKey = ""
	if _, err := kernel.Execute(context.Background(), request); !errors.Is(err, usecases.ErrIdempotencyKeyRequired) {
		t.Fatalf("expected required idempotency key error, got %v", err)
	}
}

func TestBatchDeduplicatesEnforcesLimitAndReportsItems(t *testing.T) {
	registry := usecases.NewRegistry()
	type item struct {
		ID string `json:"id"`
	}
	parent, err := usecases.Define[item, string](testMeta("records_archive_v1"), func(_ context.Context, _ usecases.Execution, _ item) (usecases.Reply[string], error) {
		return usecases.Reply[string]{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(parent); err != nil {
		t.Fatal(err)
	}
	batchMeta := testMeta("records_archive_batch_v1")
	batchMeta.Title = "Archive records"
	batchMeta.Batch = &usecases.BatchSpec{Action: parent.ID, MaxItems: 2, Mode: usecases.BatchModePartial, Deduplicate: true}
	seen := 0
	batch, err := usecases.DefineBatch[item, string](batchMeta, func(_ context.Context, _ usecases.Execution, input usecases.BatchInput[item]) (usecases.BatchReply[string], error) {
		seen = len(input.Items)
		items := make([]usecases.BatchItem[string], 0, len(input.Items))
		for index, value := range input.Items {
			items = append(items, usecases.BatchItem[string]{Index: index, Status: "ok", Result: &usecases.Reply[string]{Data: value.ID}})
		}
		return usecases.BatchReply[string]{Mode: usecases.BatchModePartial, Items: items}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(batch); err != nil {
		t.Fatal(err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:read": true}})
	if err != nil {
		t.Fatal(err)
	}
	actor := actorFixture()
	response, err := kernel.Execute(context.Background(), usecases.Request{
		UseCase: batch.ID, Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind,
		Actor: actor.principal, WorkspaceID: actor.workspace,
		Input: json.RawMessage(`{"items":[{"id":"a"},{"id":"a"}]}`),
	})
	if err != nil {
		t.Fatalf("execute batch: %v", err)
	}
	if seen != 1 {
		t.Fatalf("expected duplicate to be removed, handler saw %d", seen)
	}
	reply, ok := response.Data.(usecases.BatchReply[string])
	if !ok || len(reply.Items) != 1 || reply.Items[0].Result == nil || reply.Items[0].Result.Data != "a" {
		t.Fatalf("unexpected batch reply: %#v", response.Data)
	}
	_, err = kernel.Execute(context.Background(), usecases.Request{
		UseCase: batch.ID, Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind,
		Actor: actor.principal, WorkspaceID: actor.workspace,
		Input: json.RawMessage(`{"items":[{"id":"a"},{"id":"b"},{"id":"c"}]}`),
	})
	if !errors.Is(err, usecases.ErrInvalidInput) {
		t.Fatalf("expected max item failure, got %v", err)
	}
}

func TestHTTPAdapterUsesSurfaceExposureAndAuth(t *testing.T) {
	registry := usecases.NewRegistry()
	type input struct {
		Name string `json:"name"`
	}
	descriptor, err := usecases.Define[input, string](testMeta("records_http_v1"), func(_ context.Context, _ usecases.Execution, in input) (usecases.Reply[string], error) {
		return usecases.Reply[string]{Data: in.Name, Summary: "ok"}, nil
	}, usecases.WithRoute(usecases.RouteBinding{Surface: usecases.SurfaceAPI, Method: http.MethodGet, Path: "/api/v1/demo", DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
		return json.RawMessage(`{"name":"` + r.URL.Query().Get("name") + `"}`), nil
	}}))
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(descriptor); err != nil {
		t.Fatal(err)
	}
	actor := actorFixture()
	exposure := usecases.Exposure{UseCases: map[string]usecases.ExposureRule{descriptor.ID: {Deny: []usecases.Surface{usecases.SurfaceAPI}}}}
	if err := exposure.Validate(registry); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:read": true}}, usecases.WithExposure(exposure))
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := httpadapter.New(registry, kernel, usecases.SurfaceAPI, exposure, func(_ *http.Request) (httpadapter.Authentication, error) {
		return httpadapter.Authentication{Actor: actor.principal, WorkspaceID: actor.workspace, PrincipalKind: actor.kind}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := adapter.Register(mux); err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/demo?name=Ada", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("disabled route should not be registered: %d", recorder.Code)
	}

	enabledExposure := usecases.Exposure{}
	kernel, err = usecases.NewKernel(registry, &fakeAuthorizer{allowed: map[identity.Permission]bool{"clients:read": true}}, usecases.WithExposure(enabledExposure))
	if err != nil {
		t.Fatal(err)
	}
	adapter, err = httpadapter.New(registry, kernel, usecases.SurfaceAPI, enabledExposure, func(_ *http.Request) (httpadapter.Authentication, error) {
		return httpadapter.Authentication{Actor: actor.principal, WorkspaceID: actor.workspace, PrincipalKind: actor.kind}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	mux = http.NewServeMux()
	if err := adapter.Register(mux); err != nil {
		t.Fatal(err)
	}
	recorder = httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/demo?name=Ada", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"Ada"`) {
		t.Fatalf("unexpected response: %d %s", recorder.Code, recorder.Body.String())
	}
}
