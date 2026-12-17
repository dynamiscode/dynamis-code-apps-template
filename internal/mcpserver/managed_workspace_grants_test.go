package mcpserver

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestManagedGrantMCPConsent(t *testing.T) {
	state := newTestStateWith(t, config.MCP{}, true)
	state.handler = managementRegistryHandler(t, state, config.MCP{}, WithManagement())
	ctx := context.Background()
	var child identity.WorkspaceID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := state.db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", now).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := state.db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, child, state.actor.UserID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := state.db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, state.workspaceKey, now); err != nil {
		t.Fatal(err)
	}
	owner, err := state.auth.Authorize(ctx, state.actor.UserID, child, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	ownerToken, err := state.auth.CreateAPIToken(ctx, owner, "child", []identity.Permission{identity.WorkspaceRead, identity.WorkspaceUpdate}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	readOnlyToken, err := state.auth.CreateAPIToken(ctx, owner, "child read only", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	managerReadToken, err := state.auth.CreateAPIToken(ctx, state.actor, "manager read only", []identity.Permission{"invitations:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	managerWriteToken, err := state.auth.CreateAPIToken(ctx, state.actor, "manager write only", []identity.Permission{"invitations:create", identity.WorkspaceUpdate}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	manager := connectClient(t, state.handler, state.token.Secret, true)
	decliningManager := connectClient(t, state.handler, state.token.Secret, false)
	managedOwner := connectClient(t, state.handler, ownerToken.Secret, true)
	readOnlyOwner := connectClient(t, state.handler, readOnlyToken.Secret, true)
	readOnlyManager := connectClient(t, state.handler, managerReadToken.Secret, true)
	writeOnlyManager := connectClient(t, state.handler, managerWriteToken.Secret, true)
	args := map[string]any{"workspaceId": state.workspaceID, "targetId": child.String()}
	result := callTool(t, manager, "managed_grants_get_v1", args)
	if result.IsError {
		t.Fatalf("manager view: %s", contentText(result))
	}
	view := decodeOutput[managedGrantOutput](t, result)
	incomplete, callErr := manager.CallTool(ctx, &mcp.CallToolParams{Name: "managed_grants_update_v1", Arguments: map[string]any{"workspaceId": state.workspaceID, "targetId": child.String(), "revision": view.Revision, "grants": map[string]any{"limits": map[string]any{"exercise": true}}}})
	if callErr == nil && (incomplete == nil || !incomplete.IsError) {
		t.Fatal("incomplete grant snapshot was accepted")
	}
	grants := identity.ManagementGrants{Limits: identity.ManagementRight{Exercise: true}}
	declined := callTool(t, decliningManager, "managed_grants_update_v1", map[string]any{"workspaceId": state.workspaceID, "targetId": child.String(), "revision": view.Revision, "grants": grants})
	if !declined.IsError {
		t.Fatal("unconfirmed grant change was accepted")
	}
	result = callTool(t, manager, "managed_grants_update_v1", map[string]any{"workspaceId": state.workspaceID, "targetId": child.String(), "revision": view.Revision, "grants": grants})
	if result.IsError || decodeOutput[managedGrantMutationOutput](t, result).Status != "approval_requested" {
		t.Fatalf("request: %+v", result)
	}
	result = callTool(t, managedOwner, "management_grants_get_v1", map[string]any{"workspaceId": child.String()})
	if result.IsError {
		t.Fatalf("owner view: %s", contentText(result))
	}
	pending := decodeOutput[managedGrantOutput](t, result)
	if pending.Pending == nil || pending.Direct.Limits.Exercise || !pending.Pending.Grants.Limits.Exercise {
		t.Fatalf("pending: %+v", pending)
	}
	resolve := map[string]any{"workspaceId": child.String(), "proposalId": pending.Pending.ID, "approve": true}
	if result := callTool(t, manager, "management_grants_resolve_v1", resolve); !result.IsError {
		t.Fatal("manager token approved target request")
	}
	if result, err := readOnlyOwner.CallTool(ctx, &mcp.CallToolParams{Name: "management_grants_resolve_v1", Arguments: resolve}); err == nil && (result == nil || !result.IsError) {
		t.Fatal("read-only owner token approved a request")
	}
	if result := callTool(t, managedOwner, "management_grants_resolve_v1", resolve); result.IsError {
		t.Fatalf("approval: %s", contentText(result))
	}
	if result, err := manager.CallTool(ctx, &mcp.CallToolParams{Name: "managed_limits_update_v1", Arguments: map[string]any{"workspaceId": state.workspaceID, "targetId": child.String(), "descendants": 0}}); err == nil && (result == nil || !result.IsError) {
		t.Fatal("incomplete limit snapshot was accepted")
	}
	initial := decodeOutput[managedLimitsOutput](t, callTool(t, manager, "managed_limits_get_v1", args))
	ownerLimits := decodeOutput[managedLimitsOutput](t, callTool(t, managedOwner, "management_limits_get_v1", map[string]any{"workspaceId": child.String()}))
	if initial.Revision != 0 || ownerLimits.Revision != initial.Revision {
		t.Fatalf("initial revisions: manager=%d owner=%d", initial.Revision, ownerLimits.Revision)
	}
	revisionResult := callTool(t, writeOnlyManager, "managed_limits_revision_v1", args)
	revisionFields := decodeOutput[map[string]any](t, revisionResult)
	if len(revisionFields) != 1 || revisionFields["revision"] != float64(initial.Revision) {
		t.Fatalf("revision-only output leaked fields or returned wrong revision: %+v", revisionFields)
	}
	writeOnlyDenied := connectClient(t, state.handler, managerWriteToken.Secret, true)
	if result, err := writeOnlyDenied.CallTool(ctx, &mcp.CallToolParams{Name: "managed_limits_get_v1", Arguments: args}); err == nil && (result == nil || !result.IsError) {
		t.Fatal("write-only manager read limits")
	}
	if result := callTool(t, writeOnlyManager, "managed_limits_revision_v1", map[string]any{"workspaceId": state.workspaceID, "targetId": state.workspaceID}); !result.IsError {
		t.Fatal("manager read revision for an unauthorized target")
	}
	limits := map[string]any{"workspaceId": state.workspaceID, "targetId": child.String(), "descendants": 0, "memberships": nil, "clients": nil, "retainedBytes": 10, "expectedRevision": initial.Revision}
	for _, invalid := range []any{nil, -1, 1.5, "0", true} {
		limits["expectedRevision"] = invalid
		result, err := manager.CallTool(ctx, &mcp.CallToolParams{Name: "managed_limits_update_v1", Arguments: limits})
		if err == nil && (result == nil || !result.IsError) {
			t.Fatalf("invalid revision %#v accepted", invalid)
		}
	}
	delete(limits, "expectedRevision")
	if result, err := manager.CallTool(ctx, &mcp.CallToolParams{Name: "managed_limits_update_v1", Arguments: limits}); err == nil && (result == nil || !result.IsError) {
		t.Fatal("missing revision accepted")
	}
	limits["expectedRevision"] = initial.Revision
	if result, err := readOnlyManager.CallTool(ctx, &mcp.CallToolParams{Name: "managed_limits_update_v1", Arguments: limits}); err == nil && (result == nil || !result.IsError) {
		t.Fatal("read-only manager updated limits")
	}
	refreshRevision := func() int64 {
		t.Helper()
		return decodeOutput[managedLimitsOutput](t, callTool(t, manager, "managed_limits_get_v1", args)).Revision
	}
	if result := callTool(t, decliningManager, "managed_limits_update_v1", limits); !result.IsError {
		t.Fatal("unconfirmed limit change was accepted")
	}
	if result := callTool(t, writeOnlyManager, "managed_limits_update_v1", limits); result.IsError {
		t.Fatalf("limit update: %s", contentText(result))
	}
	store, err := appfiles.NewStore(ctx, config.Storage{Driver: config.StorageLocal, LocalPath: t.TempDir()}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	files := appfiles.NewService(state.db, config.SQLite, state.auth, store, 20, 20, 0, "")
	fileActor, err := state.auth.Authorize(ctx, state.actor.UserID, child, "files:create")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := files.Upload(ctx, fileActor, child, "over.txt", strings.NewReader("12345678901"), identity.AuditContext{}); !errors.Is(err, appfiles.ErrLimit) {
		t.Fatalf("MCP-set retained limit did not block upload: %v", err)
	}
	if _, err := files.Upload(ctx, fileActor, child, "within.txt", strings.NewReader("1234567890"), identity.AuditContext{}); err != nil {
		t.Fatalf("MCP-set retained limit blocked valid upload: %v", err)
	}
	limits["clients"] = 3
	limits["expectedRevision"] = refreshRevision()
	if result := callTool(t, manager, "managed_limits_update_v1", limits); result.IsError {
		t.Fatalf("set client ceiling: %s", contentText(result))
	}
	limits["expectedRevision"] = refreshRevision()
	delete(limits, "clients")
	if result := callTool(t, manager, "managed_limits_update_v1", limits); result.IsError {
		t.Fatalf("legacy limit update: %s", contentText(result))
	}
	preserved := decodeOutput[managedLimitsOutput](t, callTool(t, manager, "managed_limits_get_v1", args))
	if preserved.Direct.Clients == nil || *preserved.Direct.Clients != 3 {
		t.Fatalf("omission changed client ceiling: %+v", preserved.Direct)
	}
	limits["expectedRevision"] = preserved.Revision
	delete(limits, "retainedBytes")
	if result := callTool(t, manager, "managed_limits_update_v1", limits); result.IsError {
		t.Fatalf("legacy retained limit update: %s", contentText(result))
	}
	preserved = decodeOutput[managedLimitsOutput](t, callTool(t, manager, "managed_limits_get_v1", args))
	if preserved.Direct.RetainedBytes == nil || *preserved.Direct.RetainedBytes != 10 {
		t.Fatalf("omission changed retained ceiling: %+v", preserved.Direct)
	}
	limits["expectedRevision"] = preserved.Revision
	limits["retainedBytes"] = nil
	if result := callTool(t, manager, "managed_limits_update_v1", limits); result.IsError {
		t.Fatalf("clear retained ceiling: %s", contentText(result))
	}
	clearedRetained := decodeOutput[managedLimitsOutput](t, callTool(t, manager, "managed_limits_get_v1", args))
	if clearedRetained.Direct.RetainedBytes != nil {
		t.Fatalf("explicit null failed to clear retained ceiling: %+v", clearedRetained.Direct)
	}
	limits["retainedBytes"] = 10
	limits["clients"] = nil
	limits["expectedRevision"] = clearedRetained.Revision
	if result := callTool(t, manager, "managed_limits_update_v1", limits); result.IsError {
		t.Fatalf("clear client ceiling: %s", contentText(result))
	}
	cleared := decodeOutput[managedLimitsOutput](t, callTool(t, manager, "managed_limits_get_v1", args))
	if cleared.Direct.Clients != nil {
		t.Fatalf("explicit null failed to clear client ceiling: %+v", cleared.Direct)
	}
	limitsView := callTool(t, manager, "managed_limits_get_v1", args)
	if limitsView.IsError {
		t.Fatalf("limit view: %s", contentText(limitsView))
	}
	limitsResult := decodeOutput[managedLimitsOutput](t, limitsView)
	if limitsResult.Direct.Descendants == nil || *limitsResult.Direct.Descendants != 0 || limitsResult.Direct.Memberships != nil || limitsResult.Direct.RetainedBytes == nil || *limitsResult.Direct.RetainedBytes != 10 {
		t.Fatalf("unexpected limits: %+v", limitsResult)
	}
	if limitsResult.Revision <= initial.Revision {
		t.Fatalf("revision did not advance: initial=%d current=%d", initial.Revision, limitsResult.Revision)
	}
	limits["expectedRevision"] = initial.Revision
	stale := callTool(t, manager, "managed_limits_update_v1", limits)
	if !stale.IsError || !strings.Contains(contentText(stale), "limits changed") {
		t.Fatalf("stale update did not report conflict: %s", contentText(stale))
	}
	if got := refreshRevision(); got != limitsResult.Revision {
		t.Fatalf("stale update changed revision: got %d, want %d", got, limitsResult.Revision)
	}
	// Change a value and restore it; the earlier revision must remain stale.
	limits["expectedRevision"] = limitsResult.Revision
	limits["descendants"] = 1
	if result := callTool(t, manager, "managed_limits_update_v1", limits); result.IsError {
		t.Fatalf("ABA first update: %s", contentText(result))
	}
	limits["expectedRevision"] = refreshRevision()
	limits["descendants"] = 0
	if result := callTool(t, manager, "managed_limits_update_v1", limits); result.IsError {
		t.Fatalf("ABA restore: %s", contentText(result))
	}
	limits["expectedRevision"] = limitsResult.Revision
	stale = callTool(t, manager, "managed_limits_update_v1", limits)
	if !stale.IsError || !strings.Contains(contentText(stale), "limits changed") {
		t.Fatalf("ABA stale update did not report conflict: %s", contentText(stale))
	}
	afterABA := decodeOutput[managedLimitsOutput](t, callTool(t, manager, "managed_limits_get_v1", args))
	if afterABA.Revision <= limitsResult.Revision || afterABA.Direct.Descendants == nil || *afterABA.Direct.Descendants != 0 {
		t.Fatalf("ABA restore lost: %+v", afterABA)
	}
	if _, err := state.db.Exec(`UPDATE managed_workspace_relationships SET grants = '{}' WHERE workspace_id = ?`, child); err != nil {
		t.Fatal(err)
	}
	if result := callTool(t, manager, "managed_limits_get_v1", args); !result.IsError {
		t.Fatal("revoked manager read limits")
	}
	if result := callTool(t, writeOnlyManager, "managed_limits_revision_v1", args); !result.IsError {
		t.Fatal("revoked manager read revision")
	}
	if result := callTool(t, manager, "managed_limits_update_v1", limits); !result.IsError || strings.Contains(contentText(result), "limits changed") {
		t.Fatal("revoked manager updated limits or learned the revision was stale")
	}
	if result := callTool(t, managedOwner, "management_grants_resolve_v1", resolve); !result.IsError {
		t.Fatal("stale request accepted")
	}
}
