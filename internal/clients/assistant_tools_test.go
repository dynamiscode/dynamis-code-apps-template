package clients

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func TestAssistantListToolUsesValidatedListQuerySemantics(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"Alpha One", "Alpha Two", "Beta"} {
		if _, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: name}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	listTool := f.service.AssistantTools()[0]
	result, err := listTool.Execute(f.ctx, f.member, f.workspaceID, json.RawMessage(`{"query":"q=Alpha&limit=1&page=1&sort=displayName&order=desc"}`))
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(result.Output)
	if !strings.Contains(string(encoded), `"displayName":"Alpha Two"`) || !strings.Contains(result.Summary, "Found 1 matching client(s) (2 total)") {
		t.Fatalf("query list result = %s summary=%q", encoded, result.Summary)
	}
	if _, err := listTool.Execute(f.ctx, f.member, f.workspaceID, json.RawMessage(`{"query":"filter=displayName:forged:Alpha"}`)); !errors.Is(err, workspacetools.ErrInvalidArguments) {
		t.Fatalf("forged query err = %v", err)
	}
	if _, err := listTool.Execute(f.ctx, f.member, f.workspaceID, json.RawMessage(`{"query":"unknown=1"}`)); !errors.Is(err, workspacetools.ErrInvalidArguments) {
		t.Fatalf("unknown query key err = %v", err)
	}
}

func TestAssistantToolsCallAuthorizedClientUseCases(t *testing.T) {
	f := newFixture(t)
	client, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Acme"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.AddTimelineEntry(f.ctx, f.owner, f.workspaceID, client.ID, TimelineInput{Type: "note", Text: "Called today"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	tools := f.service.AssistantTools()
	byName := map[string]workspacetools.Tool{}
	for _, tool := range tools {
		if !tool.ReadOnly() && !tool.Writable() {
			t.Fatalf("tool %s is neither a read tool nor a supported write tool", tool.Name)
		}
		if len(tool.Title) == 0 || len(tool.Description) == 0 {
			t.Fatalf("tool %s lacks member-facing metadata", tool.Name)
		}
		byName[tool.Name] = tool
	}
	updateTool, ok := byName["clients_update_v1"]
	if !ok || !updateTool.Writable() {
		t.Fatal("missing supported write tool clients_update_v1")
	}
	proposal, err := updateTool.Propose(f.ctx, f.member, f.workspaceID, json.RawMessage(`{"clientId":"`+client.ID.String()+`","expectedVersion":1,"displayName":"Acme Ltd"}`))
	if err != nil || proposal.PreconditionHash == "" || !strings.Contains(proposal.TargetSummary, "Acme") {
		t.Fatalf("update proposal = %+v, %v", proposal, err)
	}
	updated, err := updateTool.Execute(f.ctx, f.member, f.workspaceID, json.RawMessage(`{"clientId":"`+client.ID.String()+`","expectedVersion":1,"displayName":"Acme Ltd"}`))
	if err != nil || !strings.Contains(updated.Summary, "Acme Ltd") {
		t.Fatalf("update execute = %+v, %v", updated, err)
	}
	staleProposal, err := updateTool.Propose(f.ctx, f.member, f.workspaceID, json.RawMessage(`{"clientId":"`+client.ID.String()+`","expectedVersion":1,"displayName":"Stale"}`))
	if err != nil || staleProposal.PreconditionHash == proposal.PreconditionHash {
		t.Fatalf("stale proposal was not bound to new version: old=%q new=%q err=%v", proposal.PreconditionHash, staleProposal.PreconditionHash, err)
	}
	if _, err := updateTool.Execute(f.ctx, f.member, f.workspaceID, json.RawMessage(`{"clientId":"`+client.ID.String()+`","expectedVersion":1,"displayName":"Stale"}`)); !errors.Is(err, workspacetools.ErrPreconditionFailed) {
		t.Fatalf("stale update execute err = %v", err)
	}
	for _, name := range []string{"clients_list_v1", "clients_get_v1", "client_fields_list_v1", "clients_timeline_list_v1"} {
		if _, ok := byName[name]; !ok {
			t.Fatalf("missing read tool %s", name)
		}
	}
	listTool := byName["clients_list_v1"]
	if err := workspacetools.ValidateArguments(listTool, json.RawMessage(`{"search":"Acme","limit":5}`)); err != nil {
		t.Fatalf("valid list arguments rejected: %v", err)
	}
	if err := workspacetools.ValidateArguments(listTool, json.RawMessage(`{"workspaceId":"other"}`)); !errors.Is(err, workspacetools.ErrInvalidArguments) {
		t.Fatalf("unknown field validation err = %v", err)
	}
	result, err := listTool.Execute(f.ctx, f.member, f.workspaceID, json.RawMessage(`{"search":"Acme","limit":5}`))
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(result.Output)
	if !strings.Contains(string(encoded), `"displayName":"Acme Ltd"`) || !strings.Contains(result.Summary, "Found 1") {
		t.Fatalf("list result = %s summary=%q", encoded, result.Summary)
	}
	getResult, err := byName["clients_get_v1"].Execute(f.ctx, f.member, f.workspaceID, json.RawMessage(`{"clientId":"`+client.ID.String()+`"}`))
	if err != nil || !strings.Contains(getResult.Summary, "Acme") || getResult.TargetType != "client" {
		t.Fatalf("get result = %+v, %v", getResult, err)
	}
	timeline, err := byName["clients_timeline_list_v1"].Execute(f.ctx, f.member, f.workspaceID, json.RawMessage(`{"clientId":"`+client.ID.String()+`","limit":5}`))
	if err != nil {
		t.Fatal(err)
	}
	timelineJSON, _ := json.Marshal(timeline.Output)
	if !strings.Contains(string(timelineJSON), "Called today") || !strings.Contains(timeline.Summary, "Listed 1") {
		t.Fatalf("timeline result = %s summary=%q", timelineJSON, timeline.Summary)
	}
}

func TestAssistantClientUpdateClassificationIsOrdinary(t *testing.T) {
	f := newFixture(t)
	for _, tool := range f.service.AssistantTools() {
		if tool.Name == "clients_update_v1" {
			if got := tool.Classify(); got.Class != workspacetools.ActionClassOrdinary {
				t.Fatalf("clients_update_v1 classification = %+v", got)
			}
			return
		}
	}
	t.Fatal("clients_update_v1 tool not found")
}
