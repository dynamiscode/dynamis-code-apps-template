package managementinput

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

func ownedPrivateUIBindings(t *testing.T, registry *usecases.Registry) map[string]usecases.RouteBinding {
	t.Helper()
	bindings := map[string]usecases.RouteBinding{}
	for _, descriptor := range registry.All() {
		for _, binding := range descriptor.Routes() {
			if binding.Surface == usecases.SurfacePrivateUI {
				bindings[binding.Method+" "+binding.Path] = binding
			}
		}
	}
	return bindings
}

func TestOwnedPrivateUIRouteBindingsMatchLegacyPaths(t *testing.T) {
	service, _ := newFixture(t)
	connections := workspaceemail.NewService(nil, config.SQLite, service, secretbox.New(map[int][]byte{1: make([]byte, 32)}, 1), nil, nil)
	registry, _ := registerAll(t, service, connections)
	bindings := ownedPrivateUIBindings(t, registry)
	want := []string{
		http.MethodGet + " /_internal/ui/v1/workspaces/{workspaceId}/managed-workspaces",
		http.MethodGet + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/presets",
		http.MethodGet + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/preset-invitations",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/preset-invitations/review",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/preset-invitations/send",
		http.MethodGet + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/features",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/features",
		http.MethodGet + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/grants",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/grants/preview",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/grants/apply",
		http.MethodGet + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits/preview",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits/apply",
		http.MethodGet + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/connections",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/connections/apply",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/connections/remove",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/presets/apply/{targetId}/preview",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/presets/apply/{targetId}/apply",
		http.MethodGet + " /_internal/ui/v1/workspaces/{workspaceId}/settings/deletion",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/deletion/schedule",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/deletion/cancel",
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/deletion/delete",
		http.MethodGet + " /_internal/ui/v1/workspaces/recoverable",
		http.MethodPost + " /_internal/ui/v1/workspaces/recoverable/{workspaceId}/restore",
		http.MethodPost + " /_internal/ui/v1/managed-invitations/start",
		http.MethodPost + " /_internal/ui/v1/managed-invitations/proof/check",
		http.MethodPost + " /_internal/ui/v1/managed-invitations/proof/complete",
		http.MethodPost + " /_internal/ui/v1/managed-invitations/continue/check",
		http.MethodPost + " /_internal/ui/v1/managed-invitations/continue/accept",
		http.MethodPost + " /_internal/ui/v1/managed-invitations/continue/decline",
	}
	for _, key := range want {
		if _, ok := bindings[key]; !ok {
			t.Errorf("missing private UI route binding %q", key)
		}
	}
}

func TestPrivateUIRouteDecodersReadLegacyTransport(t *testing.T) {
	service, _ := newFixture(t)
	connections := workspaceemail.NewService(nil, config.SQLite, service, secretbox.New(map[int][]byte{1: make([]byte, 32)}, 1), nil, nil)
	registry, _ := registerAll(t, service, connections)
	bindings := ownedPrivateUIBindings(t, registry)
	decode := func(key string, request *http.Request) map[string]any {
		t.Helper()
		binding, ok := bindings[key]
		if !ok {
			t.Fatalf("missing binding %q", key)
		}
		raw, err := binding.DecodeRequest(request)
		if err != nil {
			t.Fatalf("%s decode: %v", key, err)
		}
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatal(err)
		}
		return body
	}

	features := httptest.NewRequest(http.MethodGet, "/", nil)
	features.SetPathValue("targetId", "42")
	if body := decode(http.MethodGet+" /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/features", features); body["targetId"] != "42" {
		t.Fatalf("features decoder = %#v", body)
	}

	search := httptest.NewRequest(http.MethodGet, "/?preset=preset-ref", nil)
	if body := decode(http.MethodGet+" /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/presets", search); body["preset"] != "preset-ref" {
		t.Fatalf("presets decoder = %#v", body)
	}

	schedule := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{"confirm":true,"consequenceToken":"token","at":"2030-01-02T03:04:05Z"}`))
	if body := decode(http.MethodPost+" /_internal/ui/v1/workspaces/{workspaceId}/settings/deletion/schedule", schedule); body["confirm"] != true || body["consequenceToken"] != "token" || body["at"] == nil {
		t.Fatalf("schedule decoder = %#v", body)
	}

	recoverable := httptest.NewRequest(http.MethodGet, "/", nil)
	recoverable.AddCookie(&http.Cookie{Name: "session", Value: "secret-session"})
	if body := decode(http.MethodGet+" /_internal/ui/v1/workspaces/recoverable", recoverable); body["sessionSecret"] != "secret-session" {
		t.Fatalf("recoverable decoder = %#v", body)
	}

	restore := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{"confirm":true}`))
	restore.SetPathValue("workspaceId", "77")
	restore.AddCookie(&http.Cookie{Name: "session", Value: "secret-session"})
	restoreBody := decode(http.MethodPost+" /_internal/ui/v1/workspaces/recoverable/{workspaceId}/restore", restore)
	if restoreBody["workspaceId"] != "77" || restoreBody["confirm"] != true || restoreBody["sessionSecret"] != "secret-session" {
		t.Fatalf("restore decoder = %#v", restoreBody)
	}

	continuation := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{"handoffToken":"h","handoffBinding":"b"}`))
	continuation.Header.Set("X-CSRF-Token", "csrf-secret")
	continuation.AddCookie(&http.Cookie{Name: "session", Value: "secret-session"})
	continuationBody := decode(http.MethodPost+" /_internal/ui/v1/managed-invitations/continue/accept", continuation)
	if continuationBody["handoffToken"] != "h" || continuationBody["handoffBinding"] != "b" || continuationBody["sessionSecret"] != "secret-session" || continuationBody["csrf"] != "csrf-secret" {
		t.Fatalf("continuation decoder = %#v", continuationBody)
	}
}

func TestLegacyUIViewJSONShapes(t *testing.T) {
	now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	marshal := func(value any) map[string]any {
		t.Helper()
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if err := json.Unmarshal(encoded, &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	assertNumber := func(body map[string]any, key string, want int64) {
		t.Helper()
		value, ok := body[key].(float64)
		if !ok || int64(value) != want {
			t.Errorf("%s = %#v, want number %d", key, body[key], want)
		}
	}

	grants := marshal(managedGrantsUIViewOf(1, 2, "Child", identity.ManagedGrantView{
		WorkspaceID: 2, ManagingWorkspaceID: 1, ManagingWorkspaceName: "Root", Revision: 3,
		Pending: &identity.ManagedGrantProposal{ID: 9, Grants: identity.ManagementGrants{}, ExpiresAt: now},
		Changes: []identity.ManagedGrantChange{{Action: "updated", Actor: 7, ManagingWorkspace: "Root", CreatedAt: now}},
	}))
	assertNumber(grants, "workspaceId", 1)
	assertNumber(grants, "targetId", 2)
	pending, _ := grants["pending"].(map[string]any)
	if _, hasID := pending["id"]; hasID {
		t.Errorf("pending exposes id: %#v", pending)
	}
	if _, ok := pending["controls"]; !ok || pending["controls"] != nil {
		t.Errorf("pending controls = %#v, want null", pending["controls"])
	}
	if pending["connection"] != nil {
		t.Errorf("pending connection = %#v, want null", pending["connection"])
	}
	if pending["expiresAt"] != "2030-01-02T03:04:05.000000000Z" {
		t.Errorf("pending expiresAt = %#v", pending["expiresAt"])
	}
	changes, _ := grants["changes"].([]any)
	change, _ := changes[0].(map[string]any)
	if _, hasActor := change["actorId"]; hasActor {
		t.Errorf("change exposes actorId: %#v", change)
	}
	if change["createdAt"] != "2030-01-02T03:04:05.000000000Z" {
		t.Errorf("change createdAt = %#v", change["createdAt"])
	}

	descendants := int64(4)
	limits := marshal(managedLimitsUIView{
		WorkspaceID: 1, TargetID: 2, TargetName: "Child", Editable: true, Revision: 5,
		Direct:    managedLimitsValuesView{Descendants: &descendants},
		Inherited: []managedLimitsSourceUIView{{WorkspaceName: "Root", Descendants: &descendants}},
	})
	assertNumber(limits, "workspaceId", 1)
	inherited, _ := limits["inherited"].([]any)
	source, _ := inherited[0].(map[string]any)
	if _, nested := source["limits"]; nested {
		t.Errorf("inherited limits nested: %#v", source)
	}
	if source["workspaceName"] != "Root" || source["descendants"] != float64(4) {
		t.Errorf("inherited source = %#v", source)
	}

	connections := marshal(managedConnectionsUIView{
		WorkspaceID: 1, TargetID: 2, TargetName: "Child",
		Effective: managedConnectionSummaryUIView{ManagerID: 3, Provider: "smtp"},
	})
	assertNumber(connections, "workspaceId", 1)
	effective, _ := connections["effective"].(map[string]any)
	assertNumber(effective, "managerId", 3)
	if _, hasLocal := connections["local"]; hasLocal {
		t.Errorf("connection context exposes local: %#v", connections)
	}

	presets := marshal(managementPresetsListUIView{
		WorkspaceID: 1, Presets: []managementPresetUIView{{Key: "preset-key", Name: "Small"}},
	})
	assertNumber(presets, "workspaceId", 1)
	items, _ := presets["presets"].([]any)
	preset, _ := items[0].(map[string]any)
	if preset["key"] != "preset-key" {
		t.Errorf("preset key = %#v", preset["key"])
	}
	if _, hasID := preset["id"]; hasID {
		t.Errorf("preset item exposes id: %#v", preset)
	}

	preview := marshal(managementPresetPreviewUIView{ReviewToken: "review", Controls: identity.ManagementPresetControls{}})
	if _, hasRevision := preview["revision"]; hasRevision {
		t.Errorf("preset preview exposes revision: %#v", preview)
	}
	if _, ok := preview["connection"]; !ok || preview["connection"] != nil {
		t.Errorf("preset preview connection = %#v, want null", preview["connection"])
	}

	deletion := marshal(deletionPreviewUIView{
		WorkspaceID: 1, ManagerID: 2, DirectChildren: []deletionPreviewUIChild{{ID: 3, Name: "Child"}},
	})
	assertNumber(deletion, "workspaceId", 1)
	assertNumber(deletion, "managerId", 2)
	children, _ := deletion["directChildren"].([]any)
	child, _ := children[0].(map[string]any)
	assertNumber(child, "id", 3)

	recoverable := marshal(recoverableWorkspacesUIView{Workspaces: []recoverableWorkspaceUIView{{WorkspaceID: 1, ManagerID: 2}}})
	workspaces, _ := recoverable["workspaces"].([]any)
	workspace, _ := workspaces[0].(map[string]any)
	assertNumber(workspace, "workspaceId", 1)
	assertNumber(workspace, "managerId", 2)

	restored := marshal(workspaceRestoreUIView{WorkspaceID: 4, Restored: true})
	assertNumber(restored, "workspaceId", 4)
	if restored["restored"] != true {
		t.Errorf("restore result = %#v", restored)
	}

	accept := marshal(managedContinuationAcceptView{WorkspaceID: 8})
	assertNumber(accept, "workspaceId", 8)
	if len(accept) != 1 {
		t.Errorf("managed continuation accept result = %#v, want workspaceId only", accept)
	}
}

func TestPrivateUIStatusAndHeaderBindings(t *testing.T) {
	service, _ := newFixture(t)
	connections := workspaceemail.NewService(nil, config.SQLite, service, secretbox.New(map[int][]byte{1: make([]byte, 32)}, 1), nil, nil)
	registry, _ := registerAll(t, service, connections)
	bindings := ownedPrivateUIBindings(t, registry)
	for key := range map[string]struct{}{
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/deletion/schedule": {},
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/deletion/cancel":   {},
		http.MethodPost + " /_internal/ui/v1/workspaces/{workspaceId}/settings/deletion/delete":   {},
	} {
		binding, found := bindings[key]
		if !found {
			t.Fatalf("missing binding %s", key)
		}
		if binding.SuccessStatus == http.StatusNoContent {
			t.Errorf("%s should return a JSON body", key)
		}
	}
}
