package root

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/appctl"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

// This file is the authorization and isolation matrix for Clients. Each row is
// one action, and each row lists the roles that may perform it. Every row runs
// on every surface the row defines (REST, private UI API, and MCP). appctl rows
// are added the same way, reusing the same fixture and role table.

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
	// web builds the private UI API request; webOK is the allowed status.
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
func webBase(ws matrixWorkspace) string {
	return "/_internal/ui/v1/workspaces/" + strconv.FormatInt(int64(ws.id), 10)
}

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
	"client has linked financial records; archive the client instead": http.StatusConflict,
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
			return matrixRequest{method: http.MethodGet, path: webBase(ws) + "/clients/" + ws.client.String() + "/detail"}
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
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/clients/new", body: `{"displayName":"Matrix"}`}
		},
		webOK: http.StatusCreated,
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
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/clients/" + ws.client.String() + "/detail",
				body: fmt.Sprintf(`{"displayName":"Edited","version":%d}`, ws.version)}
		},
		webOK: http.StatusOK,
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
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/clients/" + ws.client.String() + "/detail/values/" + ws.textField.String(),
				body: fmt.Sprintf(`{"value":"Matrix","version":%d}`, ws.version)}
		},
		webOK: http.StatusOK,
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
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/clients/" + ws.client.String() + "/detail/values/" + ws.textField.String() + "/clear",
				body: fmt.Sprintf(`{"version":%d}`, ws.version)}
		},
		webOK: http.StatusOK,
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
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/clients/" + ws.client.String() + "/detail/archive", body: `{}`}
		},
		webOK: http.StatusOK,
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
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/clients/" + ws.archivedClient.String() + "/detail/unarchive", body: `{}`}
		},
		webOK: http.StatusOK,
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
		// The private UI has no client-delete operation; REST and MCP still cover it.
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
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/settings/client-fields", body: `{"label":"Tier","type":"text"}`}
		},
		webOK: http.StatusCreated,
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
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/settings/client-fields/" + ws.archiveField.String() + "/archive", body: `{}`}
		},
		webOK: http.StatusOK,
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
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/settings/client-fields/" + ws.restoreField.String() + "/restore", body: `{}`}
		},
		webOK: http.StatusOK,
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
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/settings/client-fields/" + ws.deleteField.String() + "/delete", body: `{}`}
		},
		webOK: http.StatusOK,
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
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/settings/client-fields/" + ws.choiceField.String() + "/options", body: `{"label":"Silver"}`}
		},
		webOK: http.StatusCreated,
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
			return matrixRequest{method: http.MethodPost, path: webBase(ws) + "/settings/client-fields/" + ws.choiceField.String() + "/options/" + ws.option.String() + "/delete", body: `{}`}
		},
		webOK: http.StatusOK,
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
			return matrixRequest{method: http.MethodGet, path: webBase(ws) + "/settings/client-fields"}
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

// matrixFixture is a fresh application database copied from a shared
// template, with workspace A seeded for every row. Isolation cases also have
// workspace B with an admin who is not a member of A.
type matrixFixture struct {
	app      *App
	a        matrixWorkspace
	actor    matrixActor
	actors   map[identity.Role]matrixActor
	b        matrixWorkspace
	bAdmin   matrixActor
	snapshot *matrixSnapshot
}

// matrixMutableTables lists the tables the matrix rows can change and the
// records comparison reads. They are cleared child-first and restored in the
// reverse order inside one transaction, so a fixture can run many cells
// sequentially from the same template state.
var matrixMutableTables = []string{
	"client_timeline_entries",
	"client_events",
	"client_field_options",
	"list_column_preferences",
	"engagements",
	"audit_events",
	"use_case_idempotency_records",
	"clients",
	"client_fields",
}

type matrixTableSnapshot struct {
	name    string
	columns []string
	rows    [][]any
}

type matrixSnapshot struct {
	tables []matrixTableSnapshot
}

func takeMatrixSnapshot(t *testing.T, db *sql.DB) *matrixSnapshot {
	t.Helper()
	snapshot := &matrixSnapshot{tables: make([]matrixTableSnapshot, 0, len(matrixMutableTables))}
	for _, table := range matrixMutableTables {
		rows, err := db.Query("SELECT * FROM " + table)
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			rows.Close()
			t.Fatal(err)
		}
		stored := matrixTableSnapshot{name: table, columns: columns}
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
			stored.rows = append(stored.rows, values)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		rows.Close()
		snapshot.tables = append(snapshot.tables, stored)
	}
	return snapshot
}

// restore returns the fixture database to its template state after a cell.
func (f matrixFixture) restore(t *testing.T) {
	t.Helper()
	if f.snapshot == nil {
		t.Fatal("matrix fixture has no snapshot to restore")
	}
	tx, err := f.app.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, table := range f.snapshot.tables {
		if _, err := tx.Exec("DELETE FROM " + table.name); err != nil {
			t.Fatal(err)
		}
	}
	for i := len(f.snapshot.tables) - 1; i >= 0; i-- {
		table := f.snapshot.tables[i]
		if len(table.rows) == 0 {
			continue
		}
		quoted := make([]string, len(table.columns))
		for j, column := range table.columns {
			quoted[j] = `"` + column + `"`
		}
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(table.columns)), ",")
		query := "INSERT INTO " + table.name + " (" + strings.Join(quoted, ", ") + ") VALUES (" + placeholders + ")"
		for _, row := range table.rows {
			if _, err := tx.Exec(query, row...); err != nil {
				t.Fatalf("restore %s: %v", table.name, err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// matrixFixtureTemplate is a migrated, seeded database built once and copied
// into each test's temp dir so tests never share mutable state.
type matrixFixtureTemplate struct {
	path   string
	a      matrixWorkspace
	b      matrixWorkspace
	actors map[identity.Role]matrixActor
	bAdmin matrixActor
}

type matrixTemplateSpec struct {
	roles      []identity.Role
	workspaceB bool
}

type matrixTemplateKey struct {
	role      identity.Role
	isolation bool
}

type matrixTemplateSlot struct {
	once sync.Once
	tpl  matrixFixtureTemplate
}

var (
	matrixTemplateDirOnce sync.Once
	matrixTemplateDir     string
	matrixTemplateMu      sync.Mutex
	matrixTemplateSlots   = map[matrixTemplateKey]*matrixTemplateSlot{}
	matrixAllActorsOnce   sync.Once
	matrixAllActors       matrixFixtureTemplate
)

func TestMain(m *testing.M) {
	code := m.Run()
	if matrixTemplateDir != "" {
		_ = os.RemoveAll(matrixTemplateDir)
	}
	os.Exit(code)
}

func matrixConfig(t *testing.T) config.RootConfig {
	t.Helper()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.MaxOpenConns = 1
	cfg.Database.MaxIdleConns = 1
	cfg.WorkspaceMode = config.WorkspaceModeMulti
	cfg.PrivateUIServiceCredential = "matrix-service-secret"
	cfg.PublicURL = "https://matrix.example"
	return cfg
}

func matrixTemplateDirectory(t *testing.T) string {
	t.Helper()
	matrixTemplateDirOnce.Do(func() {
		dir, err := os.MkdirTemp("", "apps-template-matrix-*")
		if err != nil {
			t.Fatal(err)
		}
		matrixTemplateDir = dir
	})
	if matrixTemplateDir == "" {
		t.Fatal("matrix template directory was not created")
	}
	return matrixTemplateDir
}

func buildMatrixTemplate(t *testing.T, dbPath string, spec matrixTemplateSpec) matrixFixtureTemplate {
	t.Helper()
	ctx := context.Background()
	cfg := matrixConfig(t)
	cfg.Database.SQLitePath = dbPath
	app, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = app.Close()
		}
	}()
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
	actors := map[identity.Role]matrixActor{}
	for _, role := range spec.roles {
		if role == identity.Owner {
			actors[role] = matrixSignIn(t, auth, owner.UserID, owner.WorkspaceID)
			continue
		}
		userID := matrixInvite(t, auth, owner.UserID, owner.WorkspaceID, string(role)+"@example.com", role)
		actors[role] = matrixSignIn(t, auth, userID, owner.WorkspaceID)
	}
	var b matrixWorkspace
	var bAdmin matrixActor
	if spec.workspaceB {
		workspaceB, err := auth.CreateWorkspace(ctx, ownerPrincipal, identity.WorkspaceCreateInput{Name: "Matrix B"}, audit)
		if err != nil {
			t.Fatal(err)
		}
		bAdminID := matrixInvite(t, auth, owner.UserID, workspaceB, "b-admin@example.com", identity.Admin)
		bAdmin = matrixSignIn(t, auth, bAdminID, workspaceB)
		b = matrixWorkspace{id: workspaceB}
	}
	a := seedMatrixWorkspace(t, app, cfg.ClientFieldsMaxPerWorkspace, ownerPrincipal, owner.WorkspaceID)
	if _, err := app.DB.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}
	closed = true
	return matrixFixtureTemplate{path: dbPath, a: a, b: b, actors: actors, bAdmin: bAdmin}
}

// newClientAuthorizationFixture keeps the original single-role fixture shape
// for other tests, but copies a template migrated once instead of migrating
// and seeding per call.
func newClientAuthorizationFixture(t *testing.T, role identity.Role, isolation bool) matrixFixture {
	t.Helper()
	key := matrixTemplateKey{role: role, isolation: isolation}
	spec := matrixTemplateSpec{roles: []identity.Role{role}}
	if isolation {
		key.role = ""
		spec = matrixTemplateSpec{workspaceB: true}
	}
	matrixTemplateMu.Lock()
	slot := matrixTemplateSlots[key]
	if slot == nil {
		slot = &matrixTemplateSlot{}
		matrixTemplateSlots[key] = slot
	}
	matrixTemplateMu.Unlock()
	slot.once.Do(func() {
		path := filepath.Join(matrixTemplateDirectory(t), fmt.Sprintf("role-%s-isolation-%t.db", key.role, isolation))
		slot.tpl = buildMatrixTemplate(t, path, spec)
	})
	return slot.tpl.fixture(t, role, isolation)
}

func matrixAllActorsTemplate(t *testing.T) matrixFixtureTemplate {
	t.Helper()
	matrixAllActorsOnce.Do(func() {
		path := filepath.Join(matrixTemplateDirectory(t), "all-actors.db")
		matrixAllActors = buildMatrixTemplate(t, path, matrixTemplateSpec{
			roles:      clientAuthorizationRoles,
			workspaceB: true,
		})
	})
	return matrixAllActors
}

func newMatrixAuthorizationFixture(t *testing.T, role identity.Role, isolation bool) matrixFixture {
	t.Helper()
	return matrixAllActorsTemplate(t).fixture(t, role, isolation)
}

func (tpl matrixFixtureTemplate) fixture(t *testing.T, role identity.Role, isolation bool) matrixFixture {
	t.Helper()
	cfg := matrixConfig(t)
	dbPath := filepath.Join(t.TempDir(), "matrix.db")
	data, err := os.ReadFile(tpl.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = dbPath
	app, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	f := matrixFixture{app: app, a: tpl.a, actors: tpl.actors, b: tpl.b, bAdmin: tpl.bAdmin}
	if !isolation {
		actor, ok := tpl.actors[role]
		if !ok {
			t.Fatalf("matrix template has no actor for role %s", role)
		}
		f.actor = actor
	}
	f.snapshot = takeMatrixSnapshot(t, app.DB)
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

func matrixRoleGrants(role identity.Role) []identity.RoleGrant {
	grants := []identity.RoleGrant{{Permission: identity.WorkspaceRead}, {Permission: identity.MembersRead},
		{Permission: "clients:read"}, {Permission: "client_fields:read"}}
	if role == identity.Member {
		grants = append(grants,
			identity.RoleGrant{Permission: "clients:create"}, identity.RoleGrant{Permission: "clients:update"},
			identity.RoleGrant{Permission: "clients:archive"}, identity.RoleGrant{Permission: "clients:restore"})
	}
	return grants
}

func matrixRolePermissions(role identity.Role) map[identity.Permission]bool {
	permissions := map[identity.Permission]bool{}
	if role == identity.Owner || role == identity.Admin {
		for _, declaration := range identity.PermissionDeclarations() {
			permissions[declaration.Permission] = true
		}
		return permissions
	}
	for _, grant := range matrixRoleGrants(role) {
		if len(grant.Conditions) == 0 {
			permissions[grant.Permission] = true
		}
	}
	return permissions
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
		change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: email, Grants: matrixRoleGrants(role)}}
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
	request := httptest.NewRequest(req.method, req.path, strings.NewReader(req.body))
	request.Header.Set("Authorization", "Bearer matrix-service-secret")
	request.Header.Set("Origin", "https://matrix.example")
	request.Header.Set("X-CSRF-Token", actor.csrf)
	if req.body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	for _, cookie := range actor.cookies {
		if cookie.Name == "session" {
			request.AddCookie(cookie)
		}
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

// matrixSurface is one transport the matrix exercises. denied is the code an
// out-of-role caller gets: 403 on REST, web, and MCP, and exit 3, the
// authorization failure, on appctl. supports, when set, limits a surface to the
// rows that define it.
type matrixSurface struct {
	name     string
	allowed  func(row clientAuthorizationRow) int
	denied   int
	supports func(row clientAuthorizationRow) bool
	call     func(f matrixFixture, actor matrixActor, row clientAuthorizationRow) *httptest.ResponseRecorder
}

func (s matrixSurface) supportsRow(row clientAuthorizationRow) bool {
	return s.supports == nil || s.supports(row)
}

var clientAuthorizationSurfaces = []matrixSurface{
	{
		name:    "rest",
		allowed: func(row clientAuthorizationRow) int { return row.restOK },
		denied:  http.StatusForbidden,
		call: func(f matrixFixture, actor matrixActor, row clientAuthorizationRow) *httptest.ResponseRecorder {
			return serveMatrixREST(f.app.Handler, actor, row.rest(f.a))
		},
	},
	{
		name:     "private-ui",
		allowed:  func(row clientAuthorizationRow) int { return row.webOK },
		denied:   http.StatusForbidden,
		supports: func(row clientAuthorizationRow) bool { return row.web != nil },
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

func matrixDescriptors(t *testing.T) map[string]*usecases.Descriptor {
	t.Helper()
	descriptors, err := (&clients.Service{}).UseCases()
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]*usecases.Descriptor, len(descriptors))
	for _, descriptor := range descriptors {
		byID[descriptor.ID] = descriptor
	}
	return byID
}

func matrixRouteFor(descriptor *usecases.Descriptor, surface usecases.Surface, method string) (usecases.RouteBinding, bool) {
	for _, route := range descriptor.Routes() {
		if route.Surface == surface && route.Method == method {
			return route, true
		}
	}
	return usecases.RouteBinding{}, false
}

// TestClientAuthorizationMatrix checks the permission decision for every
// surface, row, and role against the use-case metadata and the role grants,
// then exercises every surface, row, and role cell at runtime: allowed calls
// must return the allowed status, denied calls must return the denied status,
// and refused writes must leave persisted client data unchanged. Each surface
// subtest owns a database copied from the shared template, and each write cell
// restores the template state before the next cell.
func TestClientAuthorizationMatrix(t *testing.T) {
	t.Parallel()
	descriptors := matrixDescriptors(t)
	rolePermissions := make(map[identity.Role]map[identity.Permission]bool, len(clientAuthorizationRoles))
	for _, role := range clientAuthorizationRoles {
		rolePermissions[role] = matrixRolePermissions(role)
	}

	t.Run("decisions", func(t *testing.T) {
		for _, surface := range clientAuthorizationSurfaces {
			for _, row := range clientAuthorizationMatrix {
				if row.mcp == nil {
					t.Fatalf("%s has no MCP tool to identify its use case", row.action)
				}
				tool := row.mcp(matrixWorkspace{}).mcpName
				descriptor, ok := descriptors[tool]
				if !ok {
					t.Fatalf("%s: no use case descriptor %q", row.action, tool)
				}
				if len(descriptor.Permissions) == 0 {
					t.Fatalf("%s: descriptor %q declares no permission", row.action, tool)
				}
				switch surface.name {
				case "rest":
					request := row.rest(matrixWorkspace{})
					route, ok := matrixRouteFor(descriptor, usecases.SurfaceAPI, request.method)
					if !ok || route.SuccessStatus != row.restOK {
						t.Fatalf("%s: %s route %s = %+v", row.action, tool, request.method, route)
					}
				case "private-ui":
					hasRoute := false
					for _, route := range descriptor.Routes() {
						if route.Surface == usecases.SurfacePrivateUI {
							hasRoute = true
							break
						}
					}
					if (row.web != nil) != hasRoute {
						t.Fatalf("%s: private UI row=%t route=%t", row.action, row.web != nil, hasRoute)
					}
					if row.web != nil {
						request := row.web(matrixWorkspace{})
						route, ok := matrixRouteFor(descriptor, usecases.SurfacePrivateUI, request.method)
						if !ok || route.SuccessStatus != row.webOK {
							t.Fatalf("%s: %s private UI route %s = %+v", row.action, tool, request.method, route)
						}
					}
				case "mcp":
					if !descriptor.Supports(usecases.SurfaceMCP) {
						t.Fatalf("%s: descriptor %q does not support MCP", row.action, tool)
					}
				case "appctl":
					if row.appctl != nil {
						request := row.rest(matrixWorkspace{})
						if _, ok := matrixRouteFor(descriptor, usecases.SurfaceAPI, request.method); !ok {
							t.Fatalf("%s: appctl row has no %s REST route", row.action, request.method)
						}
					}
				}
				if !surface.supportsRow(row) {
					continue
				}
				for _, role := range clientAuthorizationRoles {
					permitted := true
					for _, permission := range descriptor.Permissions {
						if !rolePermissions[role][permission] {
							permitted = false
							break
						}
					}
					allowed := slices.Contains(row.allow, role)
					if allowed != permitted {
						t.Fatalf("%s %s as %s: matrix allow=%t, descriptor %s requires %v",
							surface.name, row.action, role, allowed, tool, descriptor.Permissions)
					}
				}
			}
		}
	})

	for _, surface := range clientAuthorizationSurfaces {
		surface := surface
		t.Run("runtime/"+surface.name, func(t *testing.T) {
			t.Parallel()
			f := newMatrixAuthorizationFixture(t, identity.Owner, false)
			for _, row := range clientAuthorizationMatrix {
				if !surface.supportsRow(row) {
					continue
				}
				readOnly := row.rest(f.a).method == http.MethodGet
				for _, role := range clientAuthorizationRoles {
					cell := fmt.Sprintf("%s %s as %s", surface.name, row.action, role)
					if slices.Contains(row.allow, role) {
						response := surface.call(f, f.actors[role], row)
						if want := surface.allowed(row); response.Code != want {
							t.Errorf("%s = %d, want %d: %s", cell, response.Code, want, response.Body.String())
						}
					} else {
						var before string
						if !readOnly {
							before = matrixRecords(t, f)
						}
						response := surface.call(f, f.actors[role], row)
						if response.Code != surface.denied {
							t.Errorf("%s = %d, want %d: %s", cell, response.Code, surface.denied, response.Body.String())
						}
						if !readOnly && matrixRecords(t, f) != before {
							t.Errorf("%s changed persisted client data despite refusal", cell)
						}
					}
					if !readOnly {
						f.restore(t)
					}
				}
			}
		})
	}
}

// TestClientAuthorizationIsolatesWorkspaces checks that a caller in workspace B
// reaching workspace A's records gets the same response as for a record that
// does not exist. Workspace B's admin is used because that role passes the
// permission check in B, so the answer comes from the data layer. Each surface
// subtest owns a database copied from the shared template, and each row
// restores the template state so no row can observe another row's mutations.
func TestClientAuthorizationIsolatesWorkspaces(t *testing.T) {
	t.Parallel()
	for _, surface := range clientAuthorizationSurfaces {
		surface := surface
		t.Run(surface.name, func(t *testing.T) {
			t.Parallel()
			f := newMatrixAuthorizationFixture(t, identity.Owner, true)
			for _, row := range clientAuthorizationMatrix {
				if !surface.supportsRow(row) {
					continue
				}
				call := func(ws matrixWorkspace) *httptest.ResponseRecorder {
					switch surface.name {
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
				namesRecord := row.rest(foreign).path != row.rest(missing).path ||
					row.mcp(foreign).body != row.mcp(missing).body
				if namesRecord {
					before := matrixRecords(t, f)
					foreignResponse := call(foreign)
					missingResponse := call(missing)
					if !refusedCode(surface.name, foreignResponse.Code) || !refusedCode(surface.name, missingResponse.Code) {
						t.Errorf("%s B admin reached %s with status %d/%d, want a refusal", surface.name, row.action, foreignResponse.Code, missingResponse.Code)
					} else if foreignResponse.Code != missingResponse.Code || matrixProblem(t, foreignResponse) != matrixProblem(t, missingResponse) {
						t.Errorf("%s foreign %s = %d %s, missing = %d %s; want identical",
							surface.name, row.action, foreignResponse.Code, foreignResponse.Body.String(), missingResponse.Code, missingResponse.Body.String())
					}
					if row.rest(foreign).method != http.MethodGet && matrixRecords(t, f) != before {
						t.Errorf("%s foreign or missing %s changed persisted client data despite refusal", surface.name, row.action)
					}
				} else if strings.HasPrefix(row.action, "list ") {
					listed := call(foreign)
					want := row.restOK
					if surface.name == "private-ui" {
						want = row.webOK
					} else if surface.name == "appctl" {
						want = 0
					}
					if listed.Code != want {
						t.Errorf("%s B admin %s = %d, want %d: %s", surface.name, row.action, listed.Code, want, listed.Body.String())
					}
					for _, key := range []string{f.a.client.String(), f.a.archivedClient.String(), f.a.textField.String(), f.a.choiceField.String(), f.a.option.String()} {
						if strings.Contains(listed.Body.String(), key) {
							t.Errorf("%s B admin %s lists workspace A record %s: %s", surface.name, row.action, key, listed.Body.String())
						}
					}
				}

				// A caller in B naming workspace A itself is refused, regardless
				// of whether the record exists in A.
				wantOwn := http.StatusNotFound
				if surface.name == "private-ui" && (row.action == "create client" || strings.Contains(row.action, "field") || strings.Contains(row.action, "option")) {
					wantOwn = http.StatusForbidden
				}
				if surface.name == "appctl" {
					wantOwn = 4 // exit status for not found, per docs/cli.md
				}
				ownWorkspace := f.a
				beforeOwn := matrixRecords(t, f)
				ownResponse := call(ownWorkspace)
				if ownResponse.Code != wantOwn {
					t.Errorf("%s B admin on workspace A %s = %d, want %d: %s", surface.name, row.action, ownResponse.Code, wantOwn, ownResponse.Body.String())
				}
				if row.rest(ownWorkspace).method != http.MethodGet && matrixRecords(t, f) != beforeOwn {
					t.Errorf("%s workspace A %s changed persisted client data despite refusal", surface.name, row.action)
				}
				if surface.name == "mcp" && namesRecord {
					missingWorkspaceRecord := missing
					missingWorkspaceRecord.id = f.a.id
					missingResponse := call(missingWorkspaceRecord)
					if ownResponse.Code != missingResponse.Code || ownResponse.Body.String() != missingResponse.Body.String() {
						t.Errorf("%s B admin on workspace A %s distinguished a foreign record from a missing record", surface.name, row.action)
					}
					if row.rest(ownWorkspace).method != http.MethodGet && matrixRecords(t, f) != beforeOwn {
						t.Errorf("%s missing workspace A %s changed persisted client data", surface.name, row.action)
					}
				}
				f.restore(t)
			}
		})
	}
}
