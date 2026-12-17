package notifications

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestNotificationPrivateUIRoutesAndDecoders(t *testing.T) {
	descriptors, err := UseCases(&identity.Service{})
	if err != nil {
		t.Fatal(err)
	}
	bindings := map[string]struct {
		method string
		status int
		decode func(*http.Request) (json.RawMessage, error)
	}{}
	for _, descriptor := range descriptors {
		for _, binding := range descriptor.Routes() {
			if binding.Surface != usecases.SurfacePrivateUI {
				continue
			}
			bindings[binding.Method+" "+binding.Path] = struct {
				method string
				status int
				decode func(*http.Request) (json.RawMessage, error)
			}{method: binding.Method, status: binding.SuccessStatus, decode: binding.DecodeRequest}
		}
	}
	list, ok := bindings[http.MethodGet+" /_internal/ui/v1/notifications"]
	if !ok {
		t.Fatal("missing notifications list private UI binding")
	}
	request := httptest.NewRequest(http.MethodGet, "/?filter=unread&page=2&pageSize=5", nil)
	raw, err := list.decode(request)
	if err != nil {
		t.Fatal(err)
	}
	var input struct {
		Filter   string `json:"filter"`
		Page     int    `json:"page"`
		PageSize int    `json:"pageSize"`
	}
	if err := json.Unmarshal(raw, &input); err != nil || input.Filter != "unread" || input.Page != 2 || input.PageSize != 5 {
		t.Fatalf("notifications list decode = %+v, %v", input, err)
	}
	invalid := httptest.NewRequest(http.MethodGet, "/?page=bad&pageSize=bad", nil)
	raw, err = list.decode(invalid)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &input); err != nil || input.Page != 1 || input.PageSize != 20 {
		t.Fatalf("notifications invalid query decode = %+v, %v", input, err)
	}

	markRead, ok := bindings[http.MethodPost+" /_internal/ui/v1/notifications/{notificationId}/read"]
	if !ok {
		t.Fatal("missing notification mark read private UI binding")
	}
	if markRead.status != http.StatusNoContent {
		t.Fatalf("mark read success status = %d, want 204", markRead.status)
	}
	markRequest := httptest.NewRequest(http.MethodPost, "/", nil)
	markRequest.SetPathValue("notificationId", "notif-1")
	raw, err = markRead.decode(markRequest)
	if err != nil {
		t.Fatal(err)
	}
	var markInput struct {
		NotificationID string `json:"notificationId"`
	}
	if err := json.Unmarshal(raw, &markInput); err != nil || markInput.NotificationID != "notif-1" {
		t.Fatalf("notification mark read decode = %+v, %v", markInput, err)
	}

	encoded, err := json.Marshal(notificationsListView{Notifications: []notificationView{{ID: "n1", WorkspaceID: 42}}})
	if err != nil {
		t.Fatal(err)
	}
	var shape struct {
		Notifications []struct {
			WorkspaceID any `json:"workspaceId"`
		} `json:"notifications"`
	}
	if err := json.Unmarshal(encoded, &shape); err != nil {
		t.Fatal(err)
	}
	if workspaceID, ok := shape.Notifications[0].WorkspaceID.(float64); !ok || workspaceID != 42 {
		t.Fatalf("notification workspaceId = %#v, want integer 42", shape.Notifications[0].WorkspaceID)
	}
}

func TestNotificationUseCasesThroughKernel(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	bootstrap, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Inbox",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	created, err := auth.CreateNotification(ctx, identity.Principal{UserID: bootstrap.UserID, AuthMethod: "system"}, identity.NotificationInput{
		RecipientUserID: bootstrap.UserID, WorkspaceID: bootstrap.WorkspaceID,
		NotificationType: "workspace_recovery", Title: "Recovered", Body: "Workspace restored.",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, bootstrap.UserID, bootstrap.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	descriptors, err := UseCases(auth)
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
		if descriptor.Scope != usecases.ScopeSelf {
			t.Fatalf("%s scope = %q, want self", descriptor.ID, descriptor.Scope)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, auth)
	if err != nil {
		t.Fatal(err)
	}
	listInput, _ := json.Marshal(map[string]any{"filter": "unread", "page": 1, "pageSize": 10})
	list, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "notifications_list_v1", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: actor, WorkspaceID: bootstrap.WorkspaceID, Input: listInput,
	})
	if err != nil {
		t.Fatal(err)
	}
	inbox := list.Data.(notificationsListView)
	if inbox.UnreadCount != 1 || inbox.Total != 1 || len(inbox.Notifications) != 1 || inbox.Notifications[0].ID != created.ID.String() || inbox.Notifications[0].Read {
		t.Fatalf("unread inbox = %#v", inbox)
	}
	markInput, _ := json.Marshal(map[string]any{"notificationId": created.ID.String()})
	marked, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "notification_mark_read_v1", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: actor, WorkspaceID: bootstrap.WorkspaceID, Input: markInput,
	})
	if err != nil {
		t.Fatal(err)
	}
	if marked.Reference == nil || marked.Reference.Type != "notification" || marked.Reference.ID != created.ID.String() {
		t.Fatalf("mark read reference = %+v", marked.Reference)
	}
	if _, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "notification_mark_read_v1", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: actor, WorkspaceID: bootstrap.WorkspaceID, Input: markInput,
	}); err != nil {
		t.Fatalf("repeat mark read is not idempotent: %v", err)
	}
	readInput, _ := json.Marshal(map[string]any{"filter": "read"})
	readList, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "notifications_list_v1", Surface: usecases.SurfacePrivateUI,
		PrincipalKind: usecases.PrincipalUser, Actor: actor, WorkspaceID: bootstrap.WorkspaceID, Input: readInput,
	})
	if err != nil {
		t.Fatal(err)
	}
	readInbox := readList.Data.(notificationsListView)
	if readInbox.UnreadCount != 0 || readInbox.Total != 1 || !readInbox.Notifications[0].Read {
		t.Fatalf("read inbox = %#v", readInbox)
	}
}
