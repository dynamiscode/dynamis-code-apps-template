package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestWorkspaceHomeReturnsDueStagesAndActivity(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	eng := engagement.NewService(db, config.SQLite, service)
	stage, err := eng.CreateStage(ctx, principal, owner.WorkspaceID, engagement.StageInput{Name: "Discovery", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	clientSvc := clients.NewService(db, config.SQLite, service, 50)
	client, err := clientSvc.Create(ctx, principal, owner.WorkspaceID, clients.Input{DisplayName: "Acme Client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	created, err := eng.Create(ctx, principal, owner.WorkspaceID, engagement.Input{Name: "Retainer", ClientID: client.ID, StageID: stage.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	if err := eng.SetNextAction(ctx, principal, owner.WorkspaceID, created.ID, engagement.NextAction{Text: "Send proposal", DueDate: yesterday, OwnerID: owner.UserID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := clientSvc.AddTimelineEntry(ctx, principal, owner.WorkspaceID, client.ID, clients.TimelineInput{Type: "note", Text: "Called about renewal"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewWithEngagement(service, eng, "service-secret", "https://app.example")
	get := func(userSession string, target string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, prefix+target, nil)
		request.Header.Set("Authorization", "Bearer service-secret")
		if userSession != "" {
			request.AddCookie(&http.Cookie{Name: "session", Value: userSession})
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	path := "/workspaces/" + strconv.FormatInt(int64(owner.WorkspaceID), 10) + "/home"
	response := get(session.Secret, path)
	if response.Code != http.StatusOK {
		t.Fatalf("owner home status = %d: %s", response.Code, response.Body.String())
	}
	var home struct {
		WorkspaceName string `json:"workspaceName"`
		OverdueCount  int    `json:"overdueCount"`
		Actions       bool   `json:"actionsAvailable"`
		DueActions    []struct {
			Text         string `json:"text"`
			ClientName   string `json:"clientName"`
			Overdue      bool   `json:"overdue"`
			EngagementID string `json:"engagementId"`
		} `json:"dueActions"`
		Stages []struct {
			Name  string `json:"name"`
			Count *int   `json:"count"`
		} `json:"stages"`
		Activity []struct {
			Kind string `json:"kind"`
			Text string `json:"text"`
		} `json:"activity"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &home); err != nil {
		t.Fatal(err)
	}
	if home.WorkspaceName != "Alpha" || home.OverdueCount != 1 || !home.Actions || len(home.DueActions) != 1 ||
		home.DueActions[0].Text != "Send proposal" || home.DueActions[0].ClientName != "Acme Client" || !home.DueActions[0].Overdue || home.DueActions[0].EngagementID == "" {
		t.Fatalf("home due actions: %+v", home)
	}
	if len(home.Stages) != 1 || home.Stages[0].Name != "Discovery" || home.Stages[0].Count == nil || *home.Stages[0].Count != 1 {
		t.Fatalf("home stages: %+v", home.Stages)
	}
	if len(home.Activity) != 1 || home.Activity[0].Kind != "client_timeline" || home.Activity[0].Text != "Called about renewal" {
		t.Fatalf("home activity: %+v", home.Activity)
	}
	if response := get(session.Secret, "/workspaces/999999/home"); response.Code != http.StatusForbidden {
		t.Fatalf("non-member status = %d, want 403", response.Code)
	}
	if response := get("", path); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d, want 401", response.Code)
	}
	if response := get(session.Secret, "/workspaces/not-a-number/home"); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid workspace status = %d, want 400", response.Code)
	}
	if response := get(session.Secret, "/workspaces/0/home"); response.Code != http.StatusBadRequest {
		t.Fatalf("zero workspace status = %d, want 400", response.Code)
	}

	viewerID := insertHomeViewer(t, db, owner.WorkspaceID, "viewer@example.com", []identity.Permission{identity.WorkspaceRead, "engagements:read", "engagement_stages:read"})
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	response = get(viewerSession.Secret, path)
	if response.Code != http.StatusOK {
		t.Fatalf("viewer home status = %d: %s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, leaked := range []string{"Acme Client", "Send proposal", "Called about renewal"} {
		if strings.Contains(body, leaked) {
			t.Fatalf("viewer without clients:read leaked %q: %s", leaked, body)
		}
	}
	if !strings.Contains(body, `"actionsAvailable":false`) || !strings.Contains(body, `"activityAvailable":false`) {
		t.Fatalf("viewer sections should degrade unavailable: %s", body)
	}
	if !strings.Contains(body, `"workspaceName":"Alpha"`) || !strings.Contains(body, `"stagesAvailable":true`) || !strings.Contains(body, `"count":null`) {
		t.Fatalf("viewer should keep workspace name and null stage counts: %s", body)
	}
}

func TestWorkspaceHomeRestrictedMemberSeesOnlyOwnedRows(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	eng := engagement.NewService(db, config.SQLite, service)
	stage, err := eng.CreateStage(ctx, principal, owner.WorkspaceID, engagement.StageInput{Name: "Discovery", Kind: "open"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	clientSvc := clients.NewService(db, config.SQLite, service, 50)
	ownClient, err := clientSvc.Create(ctx, principal, owner.WorkspaceID, clients.Input{DisplayName: "Own Client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherClient, err := clientSvc.Create(ctx, principal, owner.WorkspaceID, clients.Input{DisplayName: "Other Client"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ownEng, err := eng.Create(ctx, principal, owner.WorkspaceID, engagement.Input{Name: "Own Engagement", ClientID: ownClient.ID, StageID: stage.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherEng, err := eng.Create(ctx, principal, owner.WorkspaceID, engagement.Input{Name: "Other Engagement", ClientID: otherClient.ID, StageID: stage.ID}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	for _, action := range []struct {
		engagementID engagement.ID
		text         string
	}{{ownEng.ID, "Own action"}, {otherEng.ID, "Other action"}} {
		if err := eng.SetNextAction(ctx, principal, owner.WorkspaceID, action.engagementID, engagement.NextAction{Text: action.text, DueDate: yesterday, OwnerID: owner.UserID}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, entry := range []struct {
		clientID clients.ClientID
		text     string
	}{{ownClient.ID, "Own note"}, {otherClient.ID, "Other note"}} {
		if _, err := clientSvc.AddTimelineEntry(ctx, principal, owner.WorkspaceID, entry.clientID, clients.TimelineInput{Type: "note", Text: entry.text}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	restrictedID := insertHomeRoleMember(t, db, owner.WorkspaceID, "restricted@example.com", "home-restricted", []identity.RoleGrant{
		{Permission: identity.WorkspaceRead},
		{Permission: "engagement_stages:read"},
		{Permission: "clients:read", Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
		{Permission: "engagements:read", Conditions: []identity.RoleCondition{identity.RoleConditionAssignedToCurrentMember}},
	})
	if _, err := db.Exec(`UPDATE clients SET created_by_user_id = ? WHERE workspace_id = ? AND id = ?`, restrictedID, owner.WorkspaceID, int64(ownClient.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE engagements SET assignee_id = ? WHERE workspace_id = ? AND id = ?`, restrictedID, owner.WorkspaceID, int64(ownEng.ID)); err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, restrictedID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewWithEngagement(service, eng, "service-secret", "https://app.example")
	request := httptest.NewRequest(http.MethodGet, prefix+"/workspaces/"+strconv.FormatInt(int64(owner.WorkspaceID), 10)+"/home", nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("restricted home status = %d: %s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, hidden := range []string{"Other Client", "Other Engagement", "Other action", "Other note"} {
		if strings.Contains(body, hidden) {
			t.Fatalf("restricted home leaked %q: %s", hidden, body)
		}
	}
	var home struct {
		WorkspaceName string   `json:"workspaceName"`
		Permissions   []string `json:"permissions"`
		OverdueCount  int      `json:"overdueCount"`
		DueActions    []struct {
			Text       string `json:"text"`
			ClientName string `json:"clientName"`
		} `json:"dueActions"`
		Stages []struct {
			Count *int `json:"count"`
		} `json:"stages"`
		Activity []struct {
			Text string `json:"text"`
		} `json:"activity"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &home); err != nil {
		t.Fatal(err)
	}
	if home.WorkspaceName != "Alpha" || home.OverdueCount != 1 || len(home.DueActions) != 1 ||
		home.DueActions[0].Text != "Own action" || home.DueActions[0].ClientName != "Own Client" {
		t.Fatalf("restricted home actions: %+v", home)
	}
	if len(home.Stages) != 1 || home.Stages[0].Count == nil || *home.Stages[0].Count != 1 {
		t.Fatalf("restricted home stages: %+v", home.Stages)
	}
	if len(home.Activity) != 1 || home.Activity[0].Text != "Own note" {
		t.Fatalf("restricted home activity: %+v", home.Activity)
	}
	wantPermissions := []string{"engagement_stages:read", "workspace:read"}
	if strings.Join(home.Permissions, ",") != strings.Join(wantPermissions, ",") {
		t.Fatalf("restricted home permissions = %v, want %v", home.Permissions, wantPermissions)
	}
}

func insertHomeViewer(t *testing.T, db *sql.DB, workspaceID identity.WorkspaceID, email string, permissions []identity.Permission) identity.UserID {
	t.Helper()
	grants := make([]identity.RoleGrant, 0, len(permissions))
	for _, permission := range permissions {
		grants = append(grants, identity.RoleGrant{Permission: permission})
	}
	return insertHomeRoleMember(t, db, workspaceID, email, "home-viewer", grants)
}

func insertHomeRoleMember(t *testing.T, db *sql.DB, workspaceID identity.WorkspaceID, email, roleID string, grants []identity.RoleGrant) identity.UserID {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var userID identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, email, "x", now).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, workspaceID, userID, identity.Viewer, now); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(grants)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, ?, 1, ?, '[]', ?)`, workspaceID, roleID, roleID, string(encoded)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, ? FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, roleID, workspaceID, userID); err != nil {
		t.Fatal(err)
	}
	return userID
}
