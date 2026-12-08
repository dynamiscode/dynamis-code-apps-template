package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/appctl"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

// This file is the authorization and isolation matrix for Clients. Each row is
// one action, and each row lists the roles that may perform it. Every row runs
// on every surface the row defines (REST, web, and MCP). appctl rows are added
// the same way, as a further surface on clientAuthorizationRow, reusing the same
// fixture and the same role table.

const matrixPassword = "long-enough-password"

// matrixMissingID is a well-formed key that names no record in any workspace.
const matrixMissingID = 999999

var clientAuthorizationRoles = []identity.Role{identity.Owner, identity.Admin, identity.Member, identity.Viewer}

var (
	allMatrixRoles = clientAuthorizationRoles
	writerRoles    = []identity.Role{identity.Owner, identity.Admin, identity.Member}
	managerRoles   = []identity.Role{identity.Owner, identity.Admin}
)

// matrixWorkspace names the workspace a request addresses and the record keys
// it uses. Foreign and missing variants reuse the same struct with other keys.
type matrixWorkspace struct {
	id             identity.WorkspaceID
	client         clients.ClientID
	archivedClient clients.ClientID
	version        int64
	textField      clients.FieldID
	choiceField    clients.FieldID
	option         clients.OptionID
	archiveField   clients.FieldID
	restoreField   clients.FieldID
	deleteField    clients.FieldID
}

type matrixRequest struct {
	method  string
	path    string
	body    string
	form    url.Values
	ifMatch string
	// mcpName is the tool an MCP request calls, sent as the Mcp-Name header.
	mcpName string
}

type clientAuthorizationRow struct {
	action string
	allow  []identity.Role
	// rest builds the REST request; restOK is the status an allowed role gets.
	rest   func(ws matrixWorkspace) matrixRequest
	restOK int
	// web builds the browser form request; webOK is the status an allowed role gets.
	web   func(ws matrixWorkspace) matrixRequest
	webOK int
	// mcp builds the tools/call request for the same action. Its success is
	// reported as restOK, the REST status for the same action, and a refusal as
	// the REST status for its safe message.
	mcp func(ws matrixWorkspace) matrixRequest
	// appctl builds the arguments of the appctl command for the action. Rows
	// without it have no appctl surface. Allowed roles exit 0.
	appctl func(ws matrixWorkspace) []string
}

func restBase(ws matrixWorkspace) string { return "/api/v1/workspaces/" + ws.id.String() }
func webBase(ws matrixWorkspace) string  { return "/workspaces/" + ws.id.String() }

func versionTag(version int64) string { return `"v` + strconv.FormatInt(version, 10) + `"` }

// mcpCall is one tools/call request on the stateless MCP endpoint. Its arguments
// name the same records the REST request addresses.
func mcpCall(tool string, arguments map[string]any) matrixRequest {
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{
			"name": tool, "arguments": arguments,
			// The stateless 2026 protocol carries its version and capabilities in _meta on every request.
			"_meta": map[string]any{
				"io.modelcontextprotocol/protocolVersion":    "2026-07-28",
				"io.modelcontextprotocol/clientCapabilities": map[string]any{},
			},
		},
	})
	if err != nil {
		panic(err)
	}
	return matrixRequest{method: http.MethodPost, path: "/mcp", body: string(body), mcpName: tool}
}

// mcpStatus is the REST status for each safe MCP refusal message. A message not
// listed here is a failing cell, because it maps to 500.
var mcpStatus = map[string]int{
	"access is denied":        http.StatusForbidden,
	"client not found":        http.StatusNotFound,
	"workspace not found":     http.StatusNotFound,
	"custom field not found":  http.StatusNotFound,
	"choice option not found": http.StatusNotFound,
}

// matrixApprovalID is the human-approval input that destructive MCP tools request.
const matrixApprovalID = "human-approval"

// serveMatrixMCP sends one tools/call and normalizes the outcome. A destructive
// call first returns an MRTR input request. The cell accepts it, because the role
// check runs after approval, so the recorded outcome is the authorization result.
func serveMatrixMCP(handler http.Handler, actor matrixActor, req matrixRequest, successStatus int) *httptest.ResponseRecorder {
	response := postMatrixMCP(handler, actor, req)
	if response.Code != http.StatusOK {
		return response
	}
	result, ok := decodeMatrixMCP(response)
	if !ok {
		return matrixStatusOnly(http.StatusInternalServerError, response.Body.String())
	}
	if len(result.InputRequests) > 0 {
		confirmed, ok := matrixConfirm(req.body, result.RequestState)
		if !ok {
			return matrixStatusOnly(http.StatusInternalServerError, "approval body")
		}
		req.body = confirmed
		response = postMatrixMCP(handler, actor, req)
		if response.Code != http.StatusOK {
			return response
		}
		if result, ok = decodeMatrixMCP(response); !ok {
			return matrixStatusOnly(http.StatusInternalServerError, response.Body.String())
		}
	}
	if len(result.InputRequests) > 0 {
		return matrixStatusOnly(http.StatusInternalServerError, "approval still required")
	}
	if !result.IsError {
		success := httptest.NewRecorder()
		success.Header().Set("Content-Type", "application/json")
		success.WriteHeader(successStatus)
		success.WriteString(response.Body.String())
		return success
	}
	text := ""
	if len(result.Content) > 0 {
		text = result.Content[0].Text
	}
	code, known := mcpStatus[text]
	if !known {
		code = http.StatusInternalServerError
	}
	return matrixStatusOnly(code, text)
}

func postMatrixMCP(handler http.Handler, actor matrixActor, req matrixRequest) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, req.path, strings.NewReader(req.body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Authorization", "Bearer "+actor.token)
	request.Header.Set("MCP-Protocol-Version", "2026-07-28")
	request.Header.Set("Mcp-Method", "tools/call")
	request.Header.Set("Mcp-Name", req.mcpName)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// matrixMCPResult is the part of a tools/call result the matrix reads.
type matrixMCPResult struct {
	IsError bool `json:"isError"`
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
	InputRequests map[string]json.RawMessage `json:"inputRequests"`
	RequestState  string                     `json:"requestState"`
}

func decodeMatrixMCP(response *httptest.ResponseRecorder) (matrixMCPResult, bool) {
	var reply struct {
		Result *matrixMCPResult `json:"result"`
	}
	if json.Unmarshal(response.Body.Bytes(), &reply) != nil || reply.Result == nil {
		return matrixMCPResult{}, false
	}
	return *reply.Result, true
}

// matrixConfirm echoes the server's request state and accepts the approval, the
// second round trip the client host makes after its confirmation.
func matrixConfirm(body, state string) (string, bool) {
	var request map[string]any
	if json.Unmarshal([]byte(body), &request) != nil {
		return "", false
	}
	params, ok := request["params"].(map[string]any)
	if !ok {
		return "", false
	}
	params["inputResponses"] = map[string]any{
		matrixApprovalID: map[string]any{"action": "accept", "content": map[string]any{"confirm": true}},
	}
	params["requestState"] = state
	encoded, err := json.Marshal(request)
	return string(encoded), err == nil
}

func matrixStatusOnly(code int, body string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	response.Header().Set("Content-Type", "text/plain")
	response.WriteHeader(code)
	response.WriteString(body)
	return response
}

var clientAuthorizationMatrix = []clientAuthorizationRow{
	{
		action: "list clients", allow: allMatrixRoles,
		appctl: func(ws matrixWorkspace) []string {
			return []string{"clients", "list", "--workspace", ws.id.String()}
		},
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("clients_list_v1", map[string]any{"workspaceId": ws.id.String()})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodGet, path: restBase(ws) + "/clients"}
		},
		restOK: http.StatusOK,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodGet, path: webBase(ws) + "/clients"}
		},
		webOK: http.StatusOK,
	},
	{
		action: "get client", allow: allMatrixRoles,
		appctl: func(ws matrixWorkspace) []string {
			return []string{"clients", "show", "--workspace", ws.id.String(), "--client", ws.client.String()}
		},
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("clients_get_v1", map[string]any{"workspaceId": ws.id.String(), "clientId": ws.client.String()})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodGet, path: restBase(ws) + "/clients/" + ws.client.String()}
		},
		restOK: http.StatusOK,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodGet, path: webBase(ws) + "/clients/" + ws.client.String()}
		},
		webOK: http.StatusOK,
	},
	{
		action: "create client", allow: writerRoles,
		appctl: func(ws matrixWorkspace) []string {
			return []string{"clients", "create", "--workspace", ws.id.String(), "--display-name", "Matrix"}
		},
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("clients_create_v1", map[string]any{"workspaceId": ws.id.String(), "displayName": "Matrix"})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: restBase(ws) + "/clients", body: `{"displayName":"Matrix"}`}
		},
		restOK: http.StatusCreated,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/clients", form: url.Values{"display_name": {"Matrix"}}}
		},
		webOK: http.StatusSeeOther,
	},
	{
		action: "edit client", allow: writerRoles,
		appctl: func(ws matrixWorkspace) []string {
			return []string{"clients", "edit", "--workspace", ws.id.String(), "--client", ws.client.String(),
				"--version", strconv.FormatInt(ws.version, 10), "--set-display-name", "Edited"}
		},
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("clients_update_v1", map[string]any{
				"workspaceId": ws.id.String(), "clientId": ws.client.String(), "version": ws.version, "displayName": "Edited",
			})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPatch, path: restBase(ws) + "/clients/" + ws.client.String(),
				body: `{"displayName":"Edited"}`, ifMatch: versionTag(ws.version)}
		},
		restOK: http.StatusOK,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/clients/" + ws.client.String(),
				form: url.Values{"display_name": {"Edited"}, "version": {strconv.FormatInt(ws.version, 10)}}}
		},
		webOK: http.StatusSeeOther,
	},
	{
		action: "set value", allow: writerRoles,
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("clients_value_set_v1", map[string]any{
				"workspaceId": ws.id.String(), "clientId": ws.client.String(), "version": ws.version,
				"fieldId": ws.textField.String(), "value": "Matrix",
			})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPut, path: restBase(ws) + "/clients/" + ws.client.String() + "/values/" + ws.textField.String(),
				body: `{"value":"Matrix"}`, ifMatch: versionTag(ws.version)}
		},
		restOK: http.StatusOK,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/clients/" + ws.client.String() + "/values/" + ws.textField.String(),
				form: url.Values{"value": {"Matrix"}, "version": {strconv.FormatInt(ws.version, 10)}}}
		},
		webOK: http.StatusSeeOther,
	},
	{
		action: "clear value", allow: writerRoles,
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("clients_value_clear_v1", map[string]any{
				"workspaceId": ws.id.String(), "clientId": ws.client.String(), "version": ws.version,
				"fieldId": ws.textField.String(),
			})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodDelete, path: restBase(ws) + "/clients/" + ws.client.String() + "/values/" + ws.textField.String(),
				ifMatch: versionTag(ws.version)}
		},
		restOK: http.StatusOK,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/clients/" + ws.client.String() + "/values/" + ws.textField.String() + "/clear",
				form: url.Values{"version": {strconv.FormatInt(ws.version, 10)}}}
		},
		webOK: http.StatusSeeOther,
	},
	{
		action: "archive client", allow: writerRoles,
		appctl: func(ws matrixWorkspace) []string {
			return []string{"clients", "archive", "--workspace", ws.id.String(), "--client", ws.client.String()}
		},
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("clients_archive_v1", map[string]any{"workspaceId": ws.id.String(), "clientId": ws.client.String()})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: restBase(ws) + "/clients/" + ws.client.String() + "/archive"}
		},
		restOK: http.StatusOK,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/clients/" + ws.client.String() + "/archive", form: url.Values{"confirm_archive": {"yes"}}}
		},
		webOK: http.StatusSeeOther,
	},
	{
		action: "unarchive client", allow: writerRoles,
		appctl: func(ws matrixWorkspace) []string {
			return []string{"clients", "unarchive", "--workspace", ws.id.String(), "--client", ws.archivedClient.String()}
		},
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("clients_unarchive_v1", map[string]any{"workspaceId": ws.id.String(), "clientId": ws.archivedClient.String()})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: restBase(ws) + "/clients/" + ws.archivedClient.String() + "/unarchive"}
		},
		restOK: http.StatusOK,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/clients/" + ws.archivedClient.String() + "/unarchive"}
		},
		webOK: http.StatusSeeOther,
	},
	{
		action: "delete client", allow: managerRoles,
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("clients_delete_v1", map[string]any{"workspaceId": ws.id.String(), "clientId": ws.client.String()})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodDelete, path: restBase(ws) + "/clients/" + ws.client.String()}
		},
		restOK: http.StatusNoContent,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/clients/" + ws.client.String() + "/delete", form: url.Values{"confirm_delete": {"yes"}}}
		},
		webOK: http.StatusSeeOther,
	},
	{
		action: "define field", allow: managerRoles,
		appctl: func(ws matrixWorkspace) []string {
			return []string{"fields", "define", "--workspace", ws.id.String(), "--label", "Tier", "--type", "text"}
		},
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("client_fields_define_v1", map[string]any{"workspaceId": ws.id.String(), "label": "Tier", "type": "text"})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: restBase(ws) + "/client-fields", body: `{"label":"Tier","type":"text"}`}
		},
		restOK: http.StatusCreated,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/client-fields", form: url.Values{"label": {"Tier"}, "type": {"text"}}}
		},
		webOK: http.StatusSeeOther,
	},
	{
		action: "archive field", allow: managerRoles,
		appctl: func(ws matrixWorkspace) []string {
			return []string{"fields", "archive", "--workspace", ws.id.String(), "--field", ws.archiveField.String()}
		},
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("client_fields_archive_v1", map[string]any{"workspaceId": ws.id.String(), "fieldId": ws.archiveField.String()})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: restBase(ws) + "/client-fields/" + ws.archiveField.String() + "/archive"}
		},
		restOK: http.StatusOK,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/client-fields/" + ws.archiveField.String() + "/archive"}
		},
		webOK: http.StatusSeeOther,
	},
	{
		action: "restore field", allow: managerRoles,
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("client_fields_restore_v1", map[string]any{"workspaceId": ws.id.String(), "fieldId": ws.restoreField.String()})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: restBase(ws) + "/client-fields/" + ws.restoreField.String() + "/restore"}
		},
		restOK: http.StatusOK,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/client-fields/" + ws.restoreField.String() + "/restore"}
		},
		webOK: http.StatusSeeOther,
	},
	{
		action: "delete field", allow: managerRoles,
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("client_fields_delete_v1", map[string]any{"workspaceId": ws.id.String(), "fieldId": ws.deleteField.String()})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodDelete, path: restBase(ws) + "/client-fields/" + ws.deleteField.String()}
		},
		restOK: http.StatusNoContent,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/client-fields/" + ws.deleteField.String() + "/delete", form: url.Values{"confirm_delete": {"yes"}}}
		},
		webOK: http.StatusSeeOther,
	},
	{
		action: "add option", allow: managerRoles,
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("client_field_options_add_v1", map[string]any{
				"workspaceId": ws.id.String(), "fieldId": ws.choiceField.String(), "label": "Silver",
			})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: restBase(ws) + "/client-fields/" + ws.choiceField.String() + "/options", body: `{"label":"Silver"}`}
		},
		restOK: http.StatusCreated,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/client-fields/" + ws.choiceField.String() + "/options", form: url.Values{"label": {"Silver"}}}
		},
		webOK: http.StatusSeeOther,
	},
	{
		action: "delete option", allow: managerRoles,
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("client_field_options_delete_v1", map[string]any{
				"workspaceId": ws.id.String(), "fieldId": ws.choiceField.String(), "optionId": ws.option.String(),
			})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodDelete, path: restBase(ws) + "/client-fields/" + ws.choiceField.String() + "/options/" + ws.option.String()}
		},
		restOK: http.StatusNoContent,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/client-fields/" + ws.choiceField.String() + "/options/" + ws.option.String() + "/delete"}
		},
		webOK: http.StatusSeeOther,
	},
	{
		action: "list fields", allow: allMatrixRoles,
		mcp: func(ws matrixWorkspace) matrixRequest {
			return mcpCall("client_fields_list_v1", map[string]any{"workspaceId": ws.id.String()})
		},
		rest: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodGet, path: restBase(ws) + "/client-fields"}
		},
		restOK: http.StatusOK,
		web: func(ws matrixWorkspace) matrixRequest {
			return matrixRequest{method: http.MethodGet, path: webBase(ws) + "/client-fields"}
		},
		webOK: http.StatusOK,
	},
}

// matrixActor is one signed-in identity in a workspace.
type matrixActor struct {
	cookies []*http.Cookie
	csrf    string
	token   string
}

// matrixFixture is a fresh application with workspace A seeded for every row.
// Isolation cases also have workspace B with an admin who is not a member of A.
type matrixFixture struct {
	app    *App
	a      matrixWorkspace
	actor  matrixActor
	b      matrixWorkspace
	bAdmin matrixActor
}

func newClientAuthorizationFixture(t *testing.T, role identity.Role, isolation bool) matrixFixture {
	t.Helper()
	started := time.Now()
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns = 1
	cfg.Database.MaxIdleConns = 1
	cfg.WorkspaceMode = config.WorkspaceModeMulti
	app, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	auth := app.Identity
	audit := identity.AuditContext{}

	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: matrixPassword, WorkspaceName: "Matrix A",
	}, audit)
	if err != nil {
		t.Fatal(err)
	}
	ownerPrincipal, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	f := matrixFixture{app: app}
	if isolation {
		workspaceB, err := auth.CreateWorkspace(ctx, ownerPrincipal, identity.WorkspaceCreateInput{Name: "Matrix B"}, audit)
		if err != nil {
			t.Fatal(err)
		}
		bAdminID := matrixInvite(t, auth, owner.UserID, workspaceB, "b-admin@example.com", identity.Admin)
		f.bAdmin = matrixSignIn(t, auth, bAdminID, workspaceB)
		f.b = matrixWorkspace{id: workspaceB}
	} else {
		userID := owner.UserID
		if role != identity.Owner {
			userID = matrixInvite(t, auth, owner.UserID, owner.WorkspaceID, string(role)+"@example.com", role)
		}
		f.actor = matrixSignIn(t, auth, userID, owner.WorkspaceID)
	}

	f.a = seedMatrixWorkspace(t, app, cfg.Data.ClientFieldsMaxPerWorkspace, ownerPrincipal, owner.WorkspaceID)
	t.Logf("authorization fixture setup: %s", time.Since(started))
	return f
}

// seedMatrixWorkspace creates the records each row targets. The service is
// called directly so setup does not depend on the surfaces under test.
func seedMatrixWorkspace(t *testing.T, app *App, maxFields int, owner identity.Principal, wsID identity.WorkspaceID) matrixWorkspace {
	t.Helper()
	ctx := context.Background()
	audit := identity.AuditContext{}
	svc := clients.NewService(app.DB, config.SQLite, app.Identity, maxFields)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ws := matrixWorkspace{id: wsID}

	active, err := svc.Create(ctx, owner, wsID, clients.Input{DisplayName: "Acme"}, audit)
	must(err)
	archived, err := svc.Create(ctx, owner, wsID, clients.Input{DisplayName: "Old Account"}, audit)
	must(err)
	_, err = svc.Archive(ctx, owner, wsID, archived.ID, audit)
	must(err)

	text, err := svc.DefineField(ctx, owner, wsID, clients.FieldInput{Label: "Source", Type: clients.FieldTypeText}, audit)
	must(err)
	choice, err := svc.DefineField(ctx, owner, wsID, clients.FieldInput{Label: "Tier", Type: clients.FieldTypeSingleChoice}, audit)
	must(err)
	option, err := svc.AddOption(ctx, owner, wsID, choice.ID, "Gold", audit)
	must(err)
	archiveField, err := svc.DefineField(ctx, owner, wsID, clients.FieldInput{Label: "Notes", Type: clients.FieldTypeText}, audit)
	must(err)
	restoreField, err := svc.DefineField(ctx, owner, wsID, clients.FieldInput{Label: "Legacy", Type: clients.FieldTypeText}, audit)
	must(err)
	_, err = svc.ArchiveField(ctx, owner, wsID, restoreField.ID, audit)
	must(err)
	deleteField, err := svc.DefineField(ctx, owner, wsID, clients.FieldInput{Label: "Retired", Type: clients.FieldTypeText}, audit)
	must(err)
	_, err = svc.ArchiveField(ctx, owner, wsID, deleteField.ID, audit)
	must(err)

	valued, err := svc.SetValue(ctx, owner, wsID, active.ID, active.Version, text.ID, "Referral", audit)
	must(err)

	ws.client = active.ID
	ws.archivedClient = archived.ID
	ws.version = valued.Version
	ws.textField = text.ID
	ws.choiceField = choice.ID
	ws.option = option.ID
	ws.archiveField = archiveField.ID
	ws.restoreField = restoreField.ID
	ws.deleteField = deleteField.ID
	return ws
}

func matrixInvite(t *testing.T, auth *identity.Service, ownerID identity.UserID, wsID identity.WorkspaceID, email string, role identity.Role) identity.UserID {
	t.Helper()
	ctx := context.Background()
	principal, err := auth.Authorize(ctx, ownerID, wsID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	var roleIDs []identity.WorkspaceRoleID
	if role == identity.Member || role == identity.Viewer {
		grants := []identity.RoleGrant{{Permission: identity.WorkspaceRead}, {Permission: identity.MembersRead},
			{Permission: "clients:read"}, {Permission: "client_fields:read"}}
		if role == identity.Member {
			grants = append(grants,
				identity.RoleGrant{Permission: "clients:create"}, identity.RoleGrant{Permission: "clients:update"},
				identity.RoleGrant{Permission: "clients:archive"}, identity.RoleGrant{Permission: "clients:restore"})
		}
		change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: email, Grants: grants}}
		preview, err := auth.PreviewWorkspaceRoleChange(ctx, principal, change, identity.RoleImpactQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if err := auth.ApplyWorkspaceRoleChange(ctx, principal, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		roles, err := auth.ListWorkspaceRoles(ctx, principal)
		if err != nil {
			t.Fatal(err)
		}
		for _, workspaceRole := range roles {
			if workspaceRole.Name == email {
				roleIDs = append(roleIDs, workspaceRole.ID)
			}
		}
		if len(roleIDs) != 1 {
			t.Fatalf("role for %s not found", email)
		}
	}
	invitation, err := auth.CreateInvitation(ctx, principal, email, role, time.Hour, identity.AuditContext{}, roleIDs...)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := auth.BeginInvitationEmailVerification(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	userID, _, err := auth.CreateInvitedLocalUser(ctx, proof.Secret, matrixPassword, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return userID
}

// matrixSignIn gives a user a browser session and an API token whose scopes
// are the workspace permissions the user holds, as a real client would obtain.
func matrixSignIn(t *testing.T, auth *identity.Service, userID identity.UserID, wsID identity.WorkspaceID) matrixActor {
	t.Helper()
	ctx := context.Background()
	principal, err := auth.Authorize(ctx, userID, wsID, "clients:read")
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, userID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var scopes []identity.Permission
	for _, permission := range []identity.Permission{
		identity.WorkspaceRead, identity.WorkspaceUpdate, identity.ResourcesRead, identity.ResourcesWrite,
		"clients:read", "clients:create", "clients:update", "clients:archive", "clients:restore", "clients:delete",
		"client_fields:read", "client_fields:create", "client_fields:archive", "client_fields:restore", "client_fields:delete",
		"engagements:delete",
	} {
		if principal.Permissions[permission] {
			scopes = append(scopes, permission)
		}
	}
	token, err := auth.CreateAPIToken(ctx, principal, "matrix", scopes, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return matrixActor{
		cookies: []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}},
		csrf:    session.CSRFSecret,
		token:   token.Secret,
	}
}

func serveMatrixREST(handler http.Handler, actor matrixActor, req matrixRequest) *httptest.ResponseRecorder {
	request := httptest.NewRequest(req.method, req.path, bytes.NewBufferString(req.body))
	request.Header.Set("Authorization", "Bearer "+actor.token)
	if req.body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if req.ifMatch != "" {
		request.Header.Set("If-Match", req.ifMatch)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func serveMatrixWeb(handler http.Handler, actor matrixActor, req matrixRequest) *httptest.ResponseRecorder {
	form := url.Values{}
	for key, values := range req.form {
		form[key] = values
	}
	if req.method != http.MethodGet {
		form.Set("csrf", actor.csrf)
	}
	request := httptest.NewRequest(req.method, req.path, strings.NewReader(form.Encode()))
	request.Host = "example.com"
	request.RemoteAddr = "192.0.2.1:1234"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, cookie := range actor.cookies {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// refusedCode reports whether a surface's code is a refusal: an HTTP status of
// 400 or more, or a nonzero appctl exit status.
func refusedCode(surface string, code int) bool {
	if surface == "appctl" {
		return code != 0
	}
	return code >= 400
}

// serveMatrixAppctl runs one appctl command over httptest, authenticated as the
// actor's API token. The recorder's code is the appctl exit status, which is how
// the matrix compares it: 0 for success, 3 for authorization, 4 for not found.
// Stderr on a failure is the server's Problem Details body, so it is marked as
// one and compared the same way as REST.
func serveMatrixAppctl(handler http.Handler, actor matrixActor, args []string) *httptest.ResponseRecorder {
	server := httptest.NewServer(handler)
	defer server.Close()
	env := func(key string) string {
		switch key {
		case "APPCTL_BASE_URL":
			return server.URL
		case "APPCTL_TOKEN":
			return actor.token
		default:
			return ""
		}
	}
	var stdout, stderr bytes.Buffer
	code := appctl.Run(args, env, &stdout, &stderr)
	response := httptest.NewRecorder()
	if code == 0 {
		response.WriteString(stdout.String())
	} else {
		response.Header().Set("Content-Type", "application/problem+json")
		response.WriteString(stderr.String())
	}
	// Set last: writing the body records status 200, which would hide the exit code.
	response.Code = code
	return response
}

// matrixProblem keeps the parts of a Problem Details body that must match
// between a foreign and a missing record. Request IDs and instances differ per
// request by design.
func matrixProblem(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	if response.Header().Get("Content-Type") != "application/problem+json" {
		return response.Body.String()
	}
	var value map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	delete(value, "requestId")
	delete(value, "instance")
	normalized, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(normalized)
}

func matrixRecords(t *testing.T, f matrixFixture) string {
	t.Helper()
	var snapshot bytes.Buffer
	for _, table := range []string{"clients", "client_fields", "client_field_options", "client_events", "client_timeline_entries"} {
		rows, err := f.app.DB.Query("SELECT * FROM " + table + " ORDER BY id")
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			rows.Close()
			t.Fatal(err)
		}
		for rows.Next() {
			values := make([]any, len(columns))
			dest := make([]any, len(columns))
			for i := range values {
				dest[i] = &values[i]
			}
			if err := rows.Scan(dest...); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			if err := json.NewEncoder(&snapshot).Encode(values); err != nil {
				rows.Close()
				t.Fatal(err)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		rows.Close()
	}
	return snapshot.String()
}

func TestClientAuthorizationMatrix(t *testing.T) {
	t.Parallel()
	// denied is the code an out-of-role caller gets: 403 on REST, web, and MCP,
	// and exit 3, the authorization failure, on appctl. supports, when set, limits
	// a surface to the rows that define it.
	surfaces := []struct {
		name     string
		allowed  func(row clientAuthorizationRow) int
		denied   int
		supports func(row clientAuthorizationRow) bool
		call     func(f matrixFixture, actor matrixActor, row clientAuthorizationRow) *httptest.ResponseRecorder
	}{
		{
			name:    "rest",
			allowed: func(row clientAuthorizationRow) int { return row.restOK },
			denied:  http.StatusForbidden,
			call: func(f matrixFixture, actor matrixActor, row clientAuthorizationRow) *httptest.ResponseRecorder {
				return serveMatrixREST(f.app.Handler, actor, row.rest(f.a))
			},
		},
		{
			name:    "web",
			allowed: func(row clientAuthorizationRow) int { return row.webOK },
			denied:  http.StatusForbidden,
			call: func(f matrixFixture, actor matrixActor, row clientAuthorizationRow) *httptest.ResponseRecorder {
				return serveMatrixWeb(f.app.Handler, actor, row.web(f.a))
			},
		},
		{
			name:    "mcp",
			allowed: func(row clientAuthorizationRow) int { return row.restOK },
			denied:  http.StatusForbidden,
			call: func(f matrixFixture, actor matrixActor, row clientAuthorizationRow) *httptest.ResponseRecorder {
				return serveMatrixMCP(f.app.Handler, actor, row.mcp(f.a), row.restOK)
			},
		},
		{
			name:     "appctl",
			allowed:  func(clientAuthorizationRow) int { return 0 },
			denied:   3,
			supports: func(row clientAuthorizationRow) bool { return row.appctl != nil },
			call: func(f matrixFixture, actor matrixActor, row clientAuthorizationRow) *httptest.ResponseRecorder {
				return serveMatrixAppctl(f.app.Handler, actor, row.appctl(f.a))
			},
		},
	}
	for _, surface := range surfaces {
		for _, row := range clientAuthorizationMatrix {
			if surface.supports != nil && !surface.supports(row) {
				continue
			}
			for _, role := range clientAuthorizationRoles {
				t.Run(surface.name+"/"+row.action+"/"+string(role), func(t *testing.T) {
					t.Parallel()
					f := newClientAuthorizationFixture(t, role, false)
					var before string
					deniedWrite := !slices.Contains(row.allow, role) && row.rest(f.a).method != http.MethodGet
					if deniedWrite {
						before = matrixRecords(t, f)
					}
					response := surface.call(f, f.actor, row)
					if slices.Contains(row.allow, role) {
						if want := surface.allowed(row); response.Code != want {
							t.Fatalf("%s %s as %s = %d, want %d: %s", surface.name, row.action, role, response.Code, want, response.Body.String())
						}
						return
					}
					if response.Code != surface.denied {
						t.Fatalf("%s %s as %s = %d, want %d: %s", surface.name, row.action, role, response.Code, surface.denied, response.Body.String())
					}
					if deniedWrite && matrixRecords(t, f) != before {
						t.Fatalf("%s %s as %s changed persisted client data despite refusal", surface.name, row.action, role)
					}
				})
			}
		}
	}
}

// TestClientAuthorizationIsolatesWorkspaces checks that a caller in workspace B
// reaching workspace A's records gets the same response as for a record that
// does not exist. Workspace B's admin is used because that role passes the
// permission check in B, so the answer comes from the data layer.
func TestClientAuthorizationIsolatesWorkspaces(t *testing.T) {
	t.Parallel()
	for _, surface := range []string{"rest", "web", "mcp", "appctl"} {
		for _, row := range clientAuthorizationMatrix {
			if surface == "appctl" && row.appctl == nil {
				continue
			}
			t.Run(surface+"/"+row.action, func(t *testing.T) {
				t.Parallel()
				f := newClientAuthorizationFixture(t, identity.Owner, true)
				call := func(ws matrixWorkspace) *httptest.ResponseRecorder {
					switch surface {
					case "rest":
						return serveMatrixREST(f.app.Handler, f.bAdmin, row.rest(ws))
					case "mcp":
						return serveMatrixMCP(f.app.Handler, f.bAdmin, row.mcp(ws), row.restOK)
					case "appctl":
						return serveMatrixAppctl(f.app.Handler, f.bAdmin, row.appctl(ws))
					}
					return serveMatrixWeb(f.app.Handler, f.bAdmin, row.web(ws))
				}
				foreign := f.a
				foreign.id = f.b.id
				missing := matrixWorkspace{
					id: f.b.id, client: matrixMissingID, archivedClient: matrixMissingID, version: f.a.version,
					textField: matrixMissingID, choiceField: matrixMissingID, option: matrixMissingID,
					archiveField: matrixMissingID, restoreField: matrixMissingID, deleteField: matrixMissingID,
				}
				// Rows that name a record in the path compare the foreign key with a
				// missing key. Rows that name none (list, create, define) have the
				// same path for both, so they are checked on what they return.
				namesRecord := row.rest(foreign).path != row.rest(missing).path || row.web(foreign).path != row.web(missing).path ||
					row.mcp(foreign).body != row.mcp(missing).body
				if namesRecord {
					before := matrixRecords(t, f)
					foreignResponse := call(foreign)
					missingResponse := call(missing)
					concealedRedirect := surface == "web" && foreignResponse.Code == http.StatusSeeOther && missingResponse.Code == http.StatusSeeOther
					if concealedRedirect {
						location := foreignResponse.Header().Get("Location")
						if location == "" || location != missingResponse.Header().Get("Location") {
							t.Fatalf("foreign and missing %s returned different redirect destinations", row.action)
						}
						page := serveMatrixWeb(f.app.Handler, f.bAdmin, matrixRequest{method: http.MethodGet, path: location})
						if page.Code != http.StatusOK || strings.Contains(page.Body.String(), "Acme") || strings.Contains(page.Body.String(), "Referral") {
							t.Fatalf("foreign %s redirect disclosed workspace A data or failed: %d", row.action, page.Code)
						}
					} else if !refusedCode(surface, foreignResponse.Code) || !refusedCode(surface, missingResponse.Code) {
						t.Fatalf("B admin reached %s with status %d/%d, want a refusal or concealed redirect", row.action, foreignResponse.Code, missingResponse.Code)
					}
					if foreignResponse.Code != missingResponse.Code || matrixProblem(t, foreignResponse) != matrixProblem(t, missingResponse) {
						t.Fatalf("foreign %s = %d %s, missing = %d %s; want identical",
							row.action, foreignResponse.Code, foreignResponse.Body.String(), missingResponse.Code, missingResponse.Body.String())
					}
					if row.rest(foreign).method != http.MethodGet && matrixRecords(t, f) != before {
						t.Fatalf("foreign or missing %s changed persisted client data despite refusal", row.action)
					}
				} else if strings.HasPrefix(row.action, "list ") {
					listed := call(foreign)
					want := row.restOK
					if surface == "web" {
						want = row.webOK
					} else if surface == "appctl" {
						want = 0
					}
					if listed.Code != want {
						t.Fatalf("B admin %s = %d, want %d: %s", row.action, listed.Code, want, listed.Body.String())
					}
					for _, key := range []string{f.a.client.String(), f.a.archivedClient.String(), f.a.textField.String(), f.a.choiceField.String(), f.a.option.String()} {
						if strings.Contains(listed.Body.String(), key) {
							t.Fatalf("B admin %s lists workspace A record %s: %s", row.action, key, listed.Body.String())
						}
					}
				}

				// A caller in B naming workspace A itself is refused as not found on
				// every surface, regardless of whether the record exists in A.
				wantOwn := http.StatusNotFound
				if surface == "appctl" {
					wantOwn = 4 // exit status for not found, per docs/cli.md
				}
				ownWorkspace := f.a
				beforeOwn := matrixRecords(t, f)
				ownResponse := call(ownWorkspace)
				if ownResponse.Code != wantOwn {
					t.Fatalf("B admin on workspace A %s = %d, want %d: %s", row.action, ownResponse.Code, wantOwn, ownResponse.Body.String())
				}
				if row.rest(ownWorkspace).method != http.MethodGet && matrixRecords(t, f) != beforeOwn {
					t.Fatalf("workspace A %s changed persisted client data despite refusal", row.action)
				}
				if surface == "mcp" && namesRecord {
					missingWorkspaceRecord := missing
					missingWorkspaceRecord.id = f.a.id
					missingResponse := call(missingWorkspaceRecord)
					if ownResponse.Code != missingResponse.Code || ownResponse.Body.String() != missingResponse.Body.String() {
						t.Fatalf("B admin on workspace A %s distinguished a foreign record from a missing record", row.action)
					}
					if row.rest(ownWorkspace).method != http.MethodGet && matrixRecords(t, f) != beforeOwn {
						t.Fatalf("missing workspace A %s changed persisted client data", row.action)
					}
				}
			})
		}
	}
}
