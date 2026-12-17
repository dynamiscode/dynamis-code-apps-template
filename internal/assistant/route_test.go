package assistant

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

type assistantRouteExpectation struct {
	id     string
	method string
	path   string
	status int
}

func TestAssistantRouteBindingsExposePrivateUIExpectations(t *testing.T) {
	f := newFixture(t)
	descriptors, err := f.service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	prefix := "/_internal/ui/v1/workspaces/{workspaceId}/assistant"
	expected := []assistantRouteExpectation{
		{"assistant_context_get_v1", http.MethodGet, prefix, http.StatusOK},
		{"assistant_preferences_get_v1", http.MethodGet, prefix + "/preferences", http.StatusOK},
		{"assistant_preferences_save_v1", http.MethodPatch, prefix + "/preferences", http.StatusOK},
		{"assistant_conversations_list_v1", http.MethodGet, prefix + "/conversations", http.StatusOK},
		{"assistant_conversation_create_v1", http.MethodPost, prefix + "/conversations", http.StatusCreated},
		{"assistant_references_resolve_v1", http.MethodPost, prefix + "/references/resolve", http.StatusOK},
		{"assistant_conversation_get_v1", http.MethodGet, prefix + "/conversations/{conversationId}", http.StatusOK},
		{"assistant_conversation_rename_v1", http.MethodPatch, prefix + "/conversations/{conversationId}", http.StatusOK},
		{"assistant_conversation_delete_v1", http.MethodDelete, prefix + "/conversations/{conversationId}", http.StatusOK},
		{"assistant_message_send_v1", http.MethodPost, prefix + "/conversations/{conversationId}/messages", http.StatusOK},
		{"assistant_conversation_model_set_v1", http.MethodPost, prefix + "/conversations/{conversationId}/model", http.StatusOK},
		{"assistant_conversation_mode_set_v1", http.MethodPost, prefix + "/conversations/{conversationId}/mode", http.StatusOK},
		{"assistant_run_stop_v1", http.MethodPost, prefix + "/conversations/{conversationId}/stop", http.StatusOK},
		{"assistant_run_resume_v1", http.MethodPost, prefix + "/conversations/{conversationId}/resume", http.StatusOK},
		{"assistant_tool_detail_get_v1", http.MethodGet, prefix + "/conversations/{conversationId}/tools/{callId}", http.StatusOK},
		{"assistant_approvals_list_v1", http.MethodGet, prefix + "/conversations/{conversationId}/approvals", http.StatusOK},
		{"assistant_approval_decide_v1", http.MethodPost, prefix + "/conversations/{conversationId}/approvals/{approvalId}/decision", http.StatusOK},
		{"assistant_budget_reconcile_v1", http.MethodPost, prefix + "/budget/reconcile", http.StatusOK},
	}
	byID := make(map[string]*usecases.Descriptor, len(descriptors))
	for _, descriptor := range descriptors {
		byID[descriptor.ID] = descriptor
	}
	for _, want := range expected {
		descriptor, ok := byID[want.id]
		if !ok {
			t.Fatalf("missing assistant descriptor %s", want.id)
		}
		routes := descriptor.Routes()
		if len(routes) != 1 {
			t.Fatalf("%s private UI routes = %+v, want exactly one", want.id, routes)
		}
		route := routes[0]
		if route.Surface != usecases.SurfacePrivateUI || route.Method != want.method || route.Path != want.path || route.SuccessStatus != want.status {
			t.Fatalf("%s route = %+v, want %s %s status %d", want.id, route, want.method, want.path, want.status)
		}
		if strings.Contains(route.Path, "/stream") || strings.Contains(route.Path, "/worker/") {
			t.Fatalf("%s exposed excluded transport route %s", want.id, route.Path)
		}
	}
	if len(descriptors) != len(expected) {
		t.Fatalf("assistant descriptors = %d, want %d", len(descriptors), len(expected))
	}
}

func TestAssistantRouteDecodersMatchLegacyShapes(t *testing.T) {
	listRequest := httptest.NewRequest(http.MethodGet, "/conversations?q=%20Help%20&page=2&limit=50", nil)
	raw, err := conversationsListRouteInput(listRequest)
	if err != nil {
		t.Fatal(err)
	}
	var list assistantConversationsListInput
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	if list.Search != "Help" || list.Page != 2 || list.Limit != 50 {
		t.Fatalf("conversation list decoder = %+v, raw %s", list, raw)
	}
	for _, query := range []string{"q=a&q=b", "unknown=1", "page=0", "page=10001", "limit=0", "limit=101"} {
		request := httptest.NewRequest(http.MethodGet, "/conversations?"+query, nil)
		if _, err := conversationsListRouteInput(request); err == nil {
			t.Fatalf("query %q should fail decoding", query)
		}
	}

	sendRequest := httptest.NewRequest(http.MethodPost, "/conversations/new/messages", strings.NewReader(`{"content":"Hello"}`))
	sendRequest.SetPathValue("conversationId", "new")
	raw, err = sendMessageRouteInput(sendRequest)
	if err != nil {
		t.Fatal(err)
	}
	var send map[string]any
	if err := json.Unmarshal(raw, &send); err != nil {
		t.Fatal(err)
	}
	if send["conversationId"] != "new" || send["content"] != "Hello" {
		t.Fatalf("send decoder = %v", send)
	}
	for _, field := range []string{"userId", "actorUserId", "actorId"} {
		request := httptest.NewRequest(http.MethodPost, "/conversations/new/messages", strings.NewReader(`{"content":"Hello","`+field+`":1}`))
		request.SetPathValue("conversationId", "new")
		if _, err := sendMessageRouteInput(request); err == nil {
			t.Fatalf("actor identity field %s should fail decoding", field)
		}
	}

	approvalRequest := httptest.NewRequest(http.MethodPost, "/conversations/abc/approvals/12/decision", strings.NewReader(`{"decision":"approve"}`))
	approvalRequest.SetPathValue("conversationId", "abc")
	approvalRequest.SetPathValue("approvalId", "12")
	raw, err = routeInputWithPath(approvalRequest, "conversationId", "approvalId")
	if err != nil {
		t.Fatal(err)
	}
	var approval map[string]any
	if err := json.Unmarshal(raw, &approval); err != nil {
		t.Fatal(err)
	}
	if approval["conversationId"] != "abc" || approval["approvalId"] != "12" || approval["decision"] != "approve" {
		t.Fatalf("approval decoder = %v", approval)
	}
}

func mountAssistantRoutes(t *testing.T, f *fixture, descriptors []*usecases.Descriptor) *http.ServeMux {
	t.Helper()
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, f.auth)
	if err != nil {
		t.Fatal(err)
	}
	authenticate := func(*http.Request) (httpadapter.Authentication, error) {
		return httpadapter.Authentication{
			Actor: f.owner, WorkspaceID: f.boot.WorkspaceID, PrincipalKind: usecases.PrincipalUser,
			RequestID: "assistant-route",
		}, nil
	}
	adapter, err := httpadapter.New(registry, kernel, usecases.SurfacePrivateUI, usecases.Exposure{}, authenticate,
		httpadapter.WithResponseTransform(func(response usecases.Response) any { return response.Data }))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := adapter.Register(mux); err != nil {
		t.Fatal(err)
	}
	return mux
}

func TestAssistantPrivateUIRoutesServeRawDataWithSession(t *testing.T) {
	f := newFixture(t)
	descriptors, err := f.service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	mux := mountAssistantRoutes(t, f, descriptors)
	prefix := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/assistant", f.boot.WorkspaceID)
	do := func(method, path, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request = request.WithContext(WithSession(request.Context(), f.session))
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	contextResponse := do(http.MethodGet, prefix, "")
	if contextResponse.Code != http.StatusOK {
		t.Fatalf("context status = %d, body = %s", contextResponse.Code, contextResponse.Body.String())
	}
	var contextBody map[string]any
	if err := json.Unmarshal(contextResponse.Body.Bytes(), &contextBody); err != nil {
		t.Fatal(err)
	}
	if _, wrapped := contextBody["data"]; wrapped {
		t.Fatalf("context returned registry envelope: %s", contextResponse.Body.String())
	}
	if contextBody["canUse"] != true || contextBody["model"] != "gpt-approved" {
		t.Fatalf("context body = %v", contextBody)
	}

	preferences := do(http.MethodPatch, prefix+"/preferences", `{"model":"gpt-approved","reasoningLevel":""}`)
	if preferences.Code != http.StatusOK || strings.Contains(preferences.Body.String(), `"data"`) {
		t.Fatalf("save preferences = %d %s", preferences.Code, preferences.Body.String())
	}
	if got := do(http.MethodGet, prefix+"/preferences", ""); got.Code != http.StatusOK {
		t.Fatalf("get preferences = %d %s", got.Code, got.Body.String())
	}

	created := do(http.MethodPost, prefix+"/conversations", `{"title":"Help","model":"gpt-approved","reasoningLevel":"","mode":"require_approval"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create conversation = %d %s", created.Code, created.Body.String())
	}
	var summary struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.ID == "" || strings.Contains(created.Body.String(), `"data"`) {
		t.Fatalf("created summary = %s", created.Body.String())
	}
	conversationPath := prefix + "/conversations/" + summary.ID

	listed := do(http.MethodGet, prefix+"/conversations?q=Help&page=1&limit=10", "")
	if listed.Code != http.StatusOK {
		t.Fatalf("list conversations = %d %s", listed.Code, listed.Body.String())
	}
	var list struct {
		Total         int `json:"total"`
		Conversations []struct {
			ID string `json:"id"`
		} `json:"conversations"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if list.Total != 1 || len(list.Conversations) != 1 || list.Conversations[0].ID != summary.ID {
		t.Fatalf("list body = %s", listed.Body.String())
	}

	if got := do(http.MethodGet, conversationPath, ""); got.Code != http.StatusOK {
		t.Fatalf("get conversation = %d %s", got.Code, got.Body.String())
	}
	renamed := do(http.MethodPatch, conversationPath, `{"title":"Renamed"}`)
	if renamed.Code != http.StatusOK || !strings.Contains(renamed.Body.String(), `"title":"Renamed"`) {
		t.Fatalf("rename = %d %s", renamed.Code, renamed.Body.String())
	}
	if got := do(http.MethodPost, conversationPath+"/model", `{"model":"gpt-approved","reasoningLevel":""}`); got.Code != http.StatusOK {
		t.Fatalf("set model = %d %s", got.Code, got.Body.String())
	}
	if got := do(http.MethodPost, conversationPath+"/mode", `{"mode":"require_approval"}`); got.Code != http.StatusOK {
		t.Fatalf("set mode = %d %s", got.Code, got.Body.String())
	}

	sent := do(http.MethodPost, conversationPath+"/messages", `{"content":"Hello","clientRequestId":"req-route"}`)
	if sent.Code != http.StatusOK {
		t.Fatalf("send message = %d %s", sent.Code, sent.Body.String())
	}
	var sentView struct {
		Conversation struct {
			ID string `json:"id"`
		} `json:"conversation"`
		Run *struct {
			ID string `json:"id"`
		} `json:"run"`
	}
	if err := json.Unmarshal(sent.Body.Bytes(), &sentView); err != nil {
		t.Fatal(err)
	}
	if sentView.Conversation.ID != summary.ID || sentView.Run == nil || sentView.Run.ID == "" {
		t.Fatalf("sent view = %s", sent.Body.String())
	}

	rejected := do(http.MethodPost, conversationPath+"/messages", `{"content":"Hello","userId":1}`)
	if rejected.Code != http.StatusBadRequest {
		t.Fatalf("actor identity rejection = %d %s", rejected.Code, rejected.Body.String())
	}

	approvals := do(http.MethodGet, conversationPath+"/approvals", "")
	if approvals.Code != http.StatusOK || !strings.Contains(approvals.Body.String(), `"approvals"`) {
		t.Fatalf("approvals = %d %s", approvals.Code, approvals.Body.String())
	}
	references := do(http.MethodPost, prefix+"/references/resolve", `{"references":[]}`)
	if references.Code != http.StatusOK || !strings.Contains(references.Body.String(), `"references"`) {
		t.Fatalf("references = %d %s", references.Code, references.Body.String())
	}
	stopped := do(http.MethodPost, conversationPath+"/stop", `{"runId":"`+sentView.Run.ID+`"}`)
	if stopped.Code != http.StatusOK {
		t.Fatalf("stop run = %d %s", stopped.Code, stopped.Body.String())
	}
	deleted := do(http.MethodDelete, conversationPath, "")
	if deleted.Code != http.StatusOK || !strings.Contains(deleted.Body.String(), `"deletionState"`) {
		t.Fatalf("delete conversation = %d %s", deleted.Code, deleted.Body.String())
	}
}
