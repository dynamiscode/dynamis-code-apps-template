package engagement

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type routeExpectation struct {
	surface usecases.Surface
	method  string
	path    string
	status  int
}

func TestEngagementRouteInventory(t *testing.T) {
	f := newEngagementUseCaseFixture(t)
	expected := map[string][]routeExpectation{
		"engagements_list": {
			{usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/engagements", http.StatusOK},
		},
		"engagements_get": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/engagements/{engagementId}", http.StatusOK},
			{usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail", http.StatusOK},
		},
		"engagements_create": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/engagements", http.StatusCreated},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/new", http.StatusCreated},
		},
		"engagements_rename": {
			{usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/engagements/{engagementId}/name", http.StatusNoContent},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail/name", http.StatusOK},
		},
		"engagements_notes_set": {
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail/notes", http.StatusOK},
		},
		"engagements_move": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/engagements/{engagementId}/stage", http.StatusNoContent},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail/stage", http.StatusOK},
		},
		"engagements_bulk_move": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/engagements/bulk-move", http.StatusOK},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/bulk-move", http.StatusOK},
		},
		"engagements_set_assignee": {
			{usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/engagements/{engagementId}/assignee", http.StatusNoContent},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail/assignee", http.StatusOK},
		},
		"engagements_set_next_action": {
			{usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/engagements/{engagementId}/next-action", http.StatusNoContent},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail/next-action", http.StatusOK},
		},
		"engagements_set_quote": {
			{usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/engagements/{engagementId}/quote", http.StatusNoContent},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail/quote", http.StatusOK},
		},
		"engagements_set_agreement": {
			{usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/engagements/{engagementId}/agreement", http.StatusNoContent},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail/agreement", http.StatusOK},
		},
		"engagements_due_list": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/engagements/due", http.StatusOK},
			{usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/actions", http.StatusOK},
		},
		"engagements_due_action": {
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/actions/{operation}", http.StatusOK},
		},
		"engagements_due_recovery_get": {
			{usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/actions/{engagementId}/recovery", http.StatusOK},
		},
		"engagements_stages_list": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/engagement-stages", http.StatusOK},
			{usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/engagement-stages", http.StatusOK},
		},
		"engagement_stages_create": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/engagement-stages", http.StatusCreated},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/engagement-stages", http.StatusCreated},
		},
		"engagement_stages_batch_create": {
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/engagement-stages/batch", http.StatusOK},
		},
		"engagement_stages_rename": {
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/engagement-stages/{stageId}/rename", http.StatusOK},
		},
		"engagement_stages_reorder": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/engagement-stages/reorder", http.StatusNoContent},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/engagement-stages/reorder", http.StatusOK},
		},
		"engagement_stages_label_set": {
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/engagement-stages/label", http.StatusOK},
		},
		"engagement_stages_archive": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/engagement-stages/{stageId}/archive", http.StatusNoContent},
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/engagement-stages/{stageId}/archive", http.StatusOK},
		},
		"engagement_stages_count_get": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/engagement-stages/{stageId}/engagement-count", http.StatusOK},
		},
		"engagement_label_get": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/engagement-label", http.StatusOK},
		},
		"engagement_label_set": {
			{usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/engagement-label", http.StatusNoContent},
		},
		"engagement_board_get": {
			{usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/board", http.StatusOK},
		},
		"engagement_board_move": {
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/engagements/board/move", http.StatusOK},
		},
	}
	for id, wants := range expected {
		descriptor, ok := f.registry.Get(id)
		if !ok {
			t.Fatalf("missing descriptor %q", id)
		}
		routes := descriptor.Routes()
		if len(routes) != len(wants) {
			t.Fatalf("%s route count = %d, want %d: %+v", id, len(routes), len(wants), routes)
		}
		for _, want := range wants {
			found := false
			for _, route := range routes {
				if route.Surface == want.surface && route.Method == want.method && route.Path == want.path {
					found = true
					if route.SuccessStatus != want.status {
						t.Fatalf("%s route %s %s status = %d, want %d", id, route.Method, route.Path, route.SuccessStatus, want.status)
					}
					if !descriptor.Supports(route.Surface) {
						t.Fatalf("%s route surface %q is not declared supported", id, route.Surface)
					}
				}
			}
			if !found {
				t.Fatalf("%s missing route %s %s %s", id, want.surface, want.method, want.path)
			}
		}
	}
	seen := map[string]string{}
	for _, descriptor := range f.registry.All() {
		for _, route := range descriptor.Routes() {
			key := string(route.Surface) + "\x00" + route.Method + "\x00" + route.Path
			if previous, found := seen[key]; found {
				t.Fatalf("duplicate route %s %s %s by %s and %s", route.Surface, route.Method, route.Path, previous, descriptor.ID)
			}
			seen[key] = descriptor.ID
		}
	}
	if err := f.registry.Validate(); err != nil {
		t.Fatal(err)
	}
}

func decodeRouteRequest(t *testing.T, descriptor *usecases.Descriptor, surface usecases.Surface, pathValues map[string]string, rawQuery, body string, api bool) (json.RawMessage, error) {
	t.Helper()
	var binding *usecases.RouteBinding
	for _, candidate := range descriptor.Routes() {
		if candidate.Surface != surface {
			continue
		}
		if (surface == usecases.SurfaceAPI && strings.HasPrefix(candidate.Path, "/api/v1/")) ||
			(surface == usecases.SurfacePrivateUI && strings.HasPrefix(candidate.Path, "/_internal/ui/v1/")) {
			copy := candidate
			binding = &copy
			break
		}
	}
	if binding == nil {
		t.Fatalf("%s has no %s route", descriptor.ID, surface)
	}
	target := "http://example.test/route"
	if rawQuery != "" {
		target += "?" + rawQuery
	}
	request := httptest.NewRequest(binding.Method, target, strings.NewReader(body))
	for key, value := range pathValues {
		request.SetPathValue(key, value)
	}
	if api {
		request.Header.Set("Content-Type", "application/json")
	}
	return binding.DecodeRequest(request)
}

func TestEngagementRouteDecoders(t *testing.T) {
	f := newEngagementUseCaseFixture(t)
	descriptor := func(id string) *usecases.Descriptor {
		d, ok := f.registry.Get(id)
		if !ok {
			t.Fatalf("missing descriptor %s", id)
		}
		return d
	}
	userID := int64(f.owner.UserID)

	// API create requires JSON content type, rejects unknown keys, and decodes the legacy body.
	create := descriptor("engagements_create")
	request := httptest.NewRequest(http.MethodPost, "http://example.test/create", strings.NewReader(`{"name":"A","clientId":"`+f.client.ID.String()+`","stageId":"`+f.open.ID.String()+`"}`))
	if _, err := create.Routes()[0].DecodeRequest(request); err == nil {
		t.Fatal("API create decoder accepted a missing Content-Type")
	}
	if _, err := decodeRouteRequest(t, create, usecases.SurfaceAPI, nil, "", `{"name":"A","clientId":"`+f.client.ID.String()+`","stageId":"`+f.open.ID.String()+`","extra":true}`, true); err == nil {
		t.Fatal("API create decoder accepted an unknown field")
	}
	raw, err := decodeRouteRequest(t, create, usecases.SurfaceAPI, nil, "", `{"name":"A","clientId":"`+f.client.ID.String()+`","stageId":"`+f.open.ID.String()+`","notes":"n"}`, true)
	if err != nil {
		t.Fatal(err)
	}
	var createInput engagementCreateInput
	if err := json.Unmarshal(raw, &createInput); err != nil || createInput.Name != "A" || createInput.Notes != "n" {
		t.Fatalf("create input = %+v, err = %v", createInput, err)
	}

	// UI get accepts numeric engagement ids and page query keys.
	decodedEngagement := f.createEngagement("Decode")
	get := descriptor("engagements_get")
	raw, err = decodeRouteRequest(t, get, usecases.SurfacePrivateUI, map[string]string{"engagementId": strconv.FormatInt(int64(decodedEngagement.ID), 10)}, "activity_page=2&agreement_page=3", "", false)
	if err != nil {
		t.Fatal(err)
	}
	var getInput engagementGetInput
	if err := json.Unmarshal(raw, &getInput); err != nil || getInput.EngagementID != decodedEngagement.ID.String() || getInput.ActivityPage != 2 || getInput.AgreementPage != 3 {
		t.Fatalf("UI get input = %+v, err = %v", getInput, err)
	}
	if _, err := decodeRouteRequest(t, get, usecases.SurfacePrivateUI, map[string]string{"engagementId": f.open.ID.String()}, "activity_page=0", "", false); err == nil {
		t.Fatal("UI get decoder accepted page 0")
	}

	// List query is passed through raw and validated by the use case.
	list := descriptor("engagements_list")
	raw, err = decodeRouteRequest(t, list, usecases.SurfacePrivateUI, nil, "q=alpha&stage="+f.open.ID.String()+"&page=2", "", false)
	if err != nil {
		t.Fatal(err)
	}
	var listInput engagementListInput
	if err := json.Unmarshal(raw, &listInput); err != nil || !strings.Contains(listInput.Query, "q=alpha") || !strings.Contains(listInput.Query, "page=2") {
		t.Fatalf("list input = %+v, err = %v", listInput, err)
	}

	// Next action API uses a short user id; UI uses an integer key and a required version field.
	next := descriptor("engagements_set_next_action")
	raw, err = decodeRouteRequest(t, next, usecases.SurfaceAPI, map[string]string{"engagementId": decodedEngagement.ID.String()}, "", `{"text":"Call","dueDate":"2026-01-02","ownerId":"`+f.owner.UserID.String()+`"}`, true)
	if err != nil {
		t.Fatal(err)
	}
	var nextInput engagementNextActionUseCaseInput
	if err := json.Unmarshal(raw, &nextInput); err != nil || nextInput.OwnerID != f.owner.UserID.String() || nextInput.Version != nil {
		t.Fatalf("API next action input = %+v, err = %v", nextInput, err)
	}
	raw, err = decodeRouteRequest(t, next, usecases.SurfacePrivateUI, map[string]string{"engagementId": decodedEngagement.ID.String()}, "", `{"text":"Call","dueDate":"2026-01-02","ownerId":`+strconv.FormatInt(userID, 10)+`,"version":0,"clear":false}`, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &nextInput); err != nil || nextInput.OwnerID != f.owner.UserID.String() || nextInput.Version == nil || *nextInput.Version != 0 {
		t.Fatalf("UI next action input = %+v, err = %v", nextInput, err)
	}
	if _, err := decodeRouteRequest(t, next, usecases.SurfacePrivateUI, map[string]string{"engagementId": decodedEngagement.ID.String()}, "", `{"text":"Call","ownerId":-1,"version":0}`, false); err == nil {
		t.Fatal("UI next action decoder accepted a negative owner id")
	}

	// Move and assignee decoders translate path ids and UI integer assignees.
	move := descriptor("engagements_move")
	raw, err = decodeRouteRequest(t, move, usecases.SurfacePrivateUI, map[string]string{"engagementId": decodedEngagement.ID.String()}, "", `{"stageId":"`+f.working.ID.String()+`","expectedStageId":"`+f.open.ID.String()+`"}`, false)
	if err != nil {
		t.Fatal(err)
	}
	var moveInput engagementMoveInput
	if err := json.Unmarshal(raw, &moveInput); err != nil || moveInput.ExpectedStageID != f.open.ID.String() || moveInput.StageID != f.working.ID.String() {
		t.Fatalf("move input = %+v, err = %v", moveInput, err)
	}
	assignee := descriptor("engagements_set_assignee")
	raw, err = decodeRouteRequest(t, assignee, usecases.SurfacePrivateUI, map[string]string{"engagementId": decodedEngagement.ID.String()}, "", `{"assigneeId":`+strconv.FormatInt(userID, 10)+`}`, false)
	if err != nil {
		t.Fatal(err)
	}
	var assigneeInput engagementAssigneeInput
	if err := json.Unmarshal(raw, &assigneeInput); err != nil || assigneeInput.AssigneeID != f.owner.UserID.String() {
		t.Fatalf("UI assignee input = %+v, err = %v", assigneeInput, err)
	}

	// Bulk move UI decoder enforces confirmation, dedupes ids, and normalizes to the batch envelope.
	bulk := descriptor("engagements_bulk_move")
	bulkBody := `{"engagementIds":["` + decodedEngagement.ID.String() + `","` + decodedEngagement.ID.String() + `"],"stageId":"` + f.working.ID.String() + `","confirm":true}`
	raw, err = decodeRouteRequest(t, bulk, usecases.SurfacePrivateUI, nil, "", bulkBody, false)
	if err != nil {
		t.Fatal(err)
	}
	var batch usecases.BatchInput[engagementBulkMoveItem]
	if err := json.Unmarshal(raw, &batch); err != nil || len(batch.Items) != 1 || batch.Items[0].StageID != f.working.ID.String() {
		t.Fatalf("bulk UI input = %+v, err = %v", batch, err)
	}
	if _, err := decodeRouteRequest(t, bulk, usecases.SurfacePrivateUI, nil, "", `{"engagementIds":["`+decodedEngagement.ID.String()+`"],"stageId":"`+f.working.ID.String()+`","confirm":false}`, false); err == nil {
		t.Fatal("bulk UI decoder accepted confirm=false")
	}

	// Archive API ignores the request body; UI requires confirm.
	archive := descriptor("engagement_stages_archive")
	if _, err := decodeRouteRequest(t, archive, usecases.SurfaceAPI, map[string]string{"stageId": f.open.ID.String()}, "", `{broken`, false); err != nil {
		t.Fatalf("API archive decoder should ignore body: %v", err)
	}
	if _, err := decodeRouteRequest(t, archive, usecases.SurfacePrivateUI, map[string]string{"stageId": f.open.ID.String()}, "", `{"confirm":false}`, false); err == nil {
		t.Fatal("UI archive decoder accepted confirm=false")
	}

	// Due list query validation.
	dueList := descriptor("engagements_due_list")
	raw, err = decodeRouteRequest(t, dueList, usecases.SurfacePrivateUI, nil, "filter=overdue&owner=unassigned&page=2", "", false)
	if err != nil {
		t.Fatal(err)
	}
	var dueInput engagementDueInput
	if err := json.Unmarshal(raw, &dueInput); err != nil || dueInput.Filter != "overdue" || dueInput.Owner != "unassigned" || dueInput.Page != 2 {
		t.Fatalf("due list input = %+v, err = %v", dueInput, err)
	}
	if _, err := decodeRouteRequest(t, dueList, usecases.SurfacePrivateUI, nil, "filter=bogus", "", false); err == nil {
		t.Fatal("due list decoder accepted an unknown filter")
	}
	if _, err := decodeRouteRequest(t, dueList, usecases.SurfacePrivateUI, nil, "owner=not-a-user", "", false); err == nil {
		t.Fatal("due list decoder accepted an invalid owner")
	}

	// Due action validation.
	dueAction := descriptor("engagements_due_action")
	raw, err = decodeRouteRequest(t, dueAction, usecases.SurfacePrivateUI, map[string]string{"operation": "reschedule"}, "", `{"engagementId":"`+decodedEngagement.ID.String()+`","version":1,"dueDate":"2026-02-02"}`, false)
	if err != nil {
		t.Fatal(err)
	}
	var actionInput engagementDueActionInput
	if err := json.Unmarshal(raw, &actionInput); err != nil || actionInput.Operation != "reschedule" || actionInput.DueDate == nil || *actionInput.DueDate != "2026-02-02" {
		t.Fatalf("due action input = %+v, err = %v", actionInput, err)
	}
	if _, err := decodeRouteRequest(t, dueAction, usecases.SurfacePrivateUI, map[string]string{"operation": "reschedule"}, "", `{"engagementId":"`+decodedEngagement.ID.String()+`","version":1}`, false); err == nil {
		t.Fatal("reschedule decoder accepted a missing dueDate")
	}
	if _, err := decodeRouteRequest(t, dueAction, usecases.SurfacePrivateUI, map[string]string{"operation": "reopen"}, "", `{"engagementId":"`+decodedEngagement.ID.String()+`","version":1}`, false); err == nil {
		t.Fatal("reopen decoder accepted a missing historyId")
	}

	// Reorder decoders: API requires all fields; UI computes ordered ids from the snapshot string.
	reorder := descriptor("engagement_stages_reorder")
	snapshotList, err := f.service.ListStages(f.ctx, f.owner, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	snapshotJSON, _ := json.Marshal(snapshotList)
	uiReorderBody := `{"stageId":"` + f.working.ID.String() + `","kind":"open","beforeId":"` + f.open.ID.String() + `","snapshot":` + strconv.Quote(string(snapshotJSON)) + `,"confirmMove":false,"count":0}`
	raw, err = decodeRouteRequest(t, reorder, usecases.SurfacePrivateUI, nil, "", uiReorderBody, false)
	if err != nil {
		t.Fatal(err)
	}
	var reorderInput engagementStageReorderInput
	if err := json.Unmarshal(raw, &reorderInput); err != nil || reorderInput.MovedID != f.working.ID.String() || len(reorderInput.IDs) != 2 || reorderInput.IDs[0] != f.working.ID.String() || reorderInput.SnapshotRaw != string(snapshotJSON) {
		t.Fatalf("UI reorder input = %+v, err = %v", reorderInput, err)
	}
	apiReorderBody := `{"ids":["` + f.working.ID.String() + `","` + f.open.ID.String() + `"],"snapshot":` + string(snapshotJSON) + `,"movedId":"` + f.working.ID.String() + `","newKind":"open","expectedCount":0,"confirmed":false}`
	raw, err = decodeRouteRequest(t, reorder, usecases.SurfaceAPI, nil, "", apiReorderBody, true)
	if err != nil {
		t.Fatal(err)
	}
	var apiReorder engagementStageReorderInput
	if err := json.Unmarshal(raw, &apiReorder); err != nil || apiReorder.MovedID != f.working.ID.String() || len(apiReorder.Snapshot) != 2 || apiReorder.Confirmed {
		t.Fatalf("API reorder input = %+v, err = %v", apiReorder, err)
	}
	if _, err := decodeRouteRequest(t, reorder, usecases.SurfaceAPI, nil, "", `{"ids":["`+f.open.ID.String()+`"]}`, true); err == nil {
		t.Fatal("API reorder decoder accepted missing fields")
	}

	// Label setter and board move validation.
	labelSet := descriptor("engagement_label_set")
	if _, err := decodeRouteRequest(t, labelSet, usecases.SurfaceAPI, nil, "", `{}`, true); err == nil {
		t.Fatal("label setter decoder accepted a missing label")
	}
	raw, err = decodeRouteRequest(t, labelSet, usecases.SurfaceAPI, nil, "", `{"label":""}`, true)
	if err != nil {
		t.Fatal(err)
	}
	var labelInput engagementLabelSetInput
	if err := json.Unmarshal(raw, &labelInput); err != nil || labelInput.Label != "" {
		t.Fatalf("label setter input = %+v, err = %v", labelInput, err)
	}
	boardMove := descriptor("engagement_board_move")
	if _, err := decodeRouteRequest(t, boardMove, usecases.SurfacePrivateUI, nil, "", `{"engagementId":"missing","stageId":"`+f.open.ID.String()+`"}`, false); err == nil {
		t.Fatal("board move decoder accepted an invalid engagement id")
	}
	raw, err = decodeRouteRequest(t, boardMove, usecases.SurfacePrivateUI, nil, "", `{"engagementId":"`+decodedEngagement.ID.String()+`","stageId":"`+f.working.ID.String()+`","expectedStageId":"`+f.open.ID.String()+`"}`, false)
	if err != nil {
		t.Fatal(err)
	}
	var boardMoveInput engagementBoardMoveInput
	if err := json.Unmarshal(raw, &boardMoveInput); err != nil || boardMoveInput.StageID != f.working.ID.String() || boardMoveInput.ExpectedStageID != f.open.ID.String() {
		t.Fatalf("board move input = %+v, err = %v", boardMoveInput, err)
	}

	// Stage create, rename, batch, label, and count decoders.
	stageCreate := descriptor("engagement_stages_create")
	raw, err = decodeRouteRequest(t, stageCreate, usecases.SurfaceAPI, nil, "", `{"name":"Won","kind":"won"}`, true)
	if err != nil {
		t.Fatal(err)
	}
	var stageCreateInput engagementStageCreateInput
	if err := json.Unmarshal(raw, &stageCreateInput); err != nil || stageCreateInput.Name != "Won" || stageCreateInput.Kind != "won" {
		t.Fatalf("stage create input = %+v, err = %v", stageCreateInput, err)
	}
	raw, err = decodeRouteRequest(t, descriptor("engagement_stages_rename"), usecases.SurfacePrivateUI, map[string]string{"stageId": f.open.ID.String()}, "", `{"name":"Renamed"}`, false)
	if err != nil {
		t.Fatal(err)
	}
	var renameInput engagementStageRenameInput
	if err := json.Unmarshal(raw, &renameInput); err != nil || renameInput.StageID != f.open.ID.String() || renameInput.Name != "Renamed" {
		t.Fatalf("stage rename input = %+v, err = %v", renameInput, err)
	}
	raw, err = decodeRouteRequest(t, descriptor("engagement_stages_batch_create"), usecases.SurfacePrivateUI, nil, "", `{"stages":[{"name":"Open","kind":"open"}]}`, false)
	if err != nil {
		t.Fatal(err)
	}
	var batchStageInput engagementStageBatchCreateInput
	if err := json.Unmarshal(raw, &batchStageInput); err != nil || len(batchStageInput.Stages) != 1 || batchStageInput.Stages[0].Name != "Open" {
		t.Fatalf("stage batch input = %+v, err = %v", batchStageInput, err)
	}
	raw, err = decodeRouteRequest(t, descriptor("engagement_stages_label_set"), usecases.SurfacePrivateUI, nil, "", `{"label":"Matter"}`, false)
	if err != nil {
		t.Fatal(err)
	}
	var stageLabelInput engagementStageLabelSetInput
	if err := json.Unmarshal(raw, &stageLabelInput); err != nil || stageLabelInput.Label != "Matter" {
		t.Fatalf("stage label input = %+v, err = %v", stageLabelInput, err)
	}
	raw, err = decodeRouteRequest(t, descriptor("engagement_stages_count_get"), usecases.SurfaceAPI, map[string]string{"stageId": f.open.ID.String()}, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	var countInput engagementStageCountInput
	if err := json.Unmarshal(raw, &countInput); err != nil || countInput.StageID != f.open.ID.String() {
		t.Fatalf("stage count input = %+v, err = %v", countInput, err)
	}
	raw, err = decodeRouteRequest(t, descriptor("engagement_board_get"), usecases.SurfacePrivateUI, nil, "kind=won", "", false)
	if err != nil {
		t.Fatal(err)
	}
	var boardInput engagementBoardInput
	if err := json.Unmarshal(raw, &boardInput); err != nil || boardInput.Kind != "won" {
		t.Fatalf("board input = %+v, err = %v", boardInput, err)
	}
}

func (f *engagementUseCaseFixture) executeOn(surface usecases.Surface, kind usecases.PrincipalKind, id string, input any) (usecases.Response, error) {
	f.t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		f.t.Fatal(err)
	}
	return f.kernel.Execute(f.ctx, usecases.Request{
		UseCase: id, Surface: surface, PrincipalKind: kind,
		Actor: f.owner, WorkspaceID: f.workspace, Input: raw, RequestID: "req-contract-routes",
	})
}

func responseMap(t *testing.T, response usecases.Response) map[string]any {
	t.Helper()
	raw, err := json.Marshal(response.Data)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("response data %s is not an object: %v", raw, err)
	}
	return result
}

func responseList(t *testing.T, response usecases.Response) []any {
	t.Helper()
	raw, err := json.Marshal(response.Data)
	if err != nil {
		t.Fatal(err)
	}
	var result []any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("response data %s is not an array: %v", raw, err)
	}
	return result
}

func testEngagementRoutePathValues(f *engagementUseCaseFixture, engagementID, stageID, operation string) map[string]string {
	values := map[string]string{
		"workspaceId": strconv.FormatInt(int64(f.workspace), 10),
	}
	if engagementID != "" {
		values["engagementId"] = engagementID
	}
	if stageID != "" {
		values["stageId"] = stageID
	}
	if operation != "" {
		values["operation"] = operation
	}
	return values
}

func TestEngagementPublicAPIContractResponses(t *testing.T) {
	f := newEngagementUseCaseFixture(t)
	descriptor := func(id string) *usecases.Descriptor {
		d, ok := f.registry.Get(id)
		if !ok {
			t.Fatalf("missing descriptor %s", id)
		}
		return d
	}
	runAPI := func(id string, raw json.RawMessage) usecases.Response {
		t.Helper()
		response, err := f.kernel.Execute(f.ctx, usecases.Request{
			UseCase: id, Surface: usecases.SurfaceAPI, PrincipalKind: usecases.PrincipalAPIToken,
			Actor: f.owner, WorkspaceID: f.workspace, Input: raw, RequestID: "req-api-contract",
		})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		return response
	}

	createRaw, err := decodeRouteRequest(t, descriptor("engagements_create"), usecases.SurfaceAPI, nil, "", `{"name":"Contract","clientId":"`+f.client.ID.String()+`","stageId":"`+f.open.ID.String()+`","notes":"Initial"}`, true)
	if err != nil {
		t.Fatal(err)
	}
	created := responseMap(t, runAPI("engagements_create", createRaw))
	for _, key := range []string{"id", "name", "clientId", "stageId", "notes", "nextAction", "quote", "assigneeId", "agreement", "history"} {
		if _, ok := created[key]; !ok {
			t.Fatalf("created engagement missing %q: %v", key, created)
		}
	}
	createdID, _ := created["id"].(string)
	if createdID == "" {
		t.Fatal("created engagement missing id")
	}

	getRaw, _ := decodeRouteRequest(t, descriptor("engagements_get"), usecases.SurfaceAPI, testEngagementRoutePathValues(f, createdID, "", ""), "", "", false)
	got := responseMap(t, runAPI("engagements_get", getRaw))
	if got["id"] != createdID || got["name"] != "Contract" {
		t.Fatalf("get engagement = %v", got)
	}
	for _, key := range []string{"nextAction", "quote", "assigneeId", "agreement", "history"} {
		if _, ok := got[key]; !ok {
			t.Fatalf("get engagement missing %q", key)
		}
	}

	stagesRaw, _ := decodeRouteRequest(t, descriptor("engagements_stages_list"), usecases.SurfaceAPI, nil, "", "", false)
	stages := responseList(t, runAPI("engagements_stages_list", stagesRaw))
	if len(stages) != 2 {
		t.Fatalf("API stages = %v", stages)
	}
	if first, ok := stages[0].(map[string]any); !ok || first["id"] != f.open.ID.String() || first["name"] != "New" {
		t.Fatalf("API stage item = %v", stages[0])
	}

	renameRaw, _ := decodeRouteRequest(t, descriptor("engagements_rename"), usecases.SurfaceAPI, testEngagementRoutePathValues(f, createdID, "", ""), "", `{"name":"Renamed"}`, true)
	runAPI("engagements_rename", renameRaw)
	if value, err := f.service.Get(f.ctx, f.owner, f.workspace, ParseID(createdID)); err != nil || value.Name != "Renamed" {
		t.Fatalf("renamed engagement = %+v, err = %v", value, err)
	}

	assigneeRaw, _ := decodeRouteRequest(t, descriptor("engagements_set_assignee"), usecases.SurfaceAPI, testEngagementRoutePathValues(f, createdID, "", ""), "", `{"assigneeId":"`+f.owner.UserID.String()+`"}`, true)
	runAPI("engagements_set_assignee", assigneeRaw)
	if value, err := f.service.Get(f.ctx, f.owner, f.workspace, ParseID(createdID)); err != nil || value.AssigneeID != f.owner.UserID {
		t.Fatalf("assigned engagement = %+v, err = %v", value, err)
	}
	unassignRaw, _ := decodeRouteRequest(t, descriptor("engagements_set_assignee"), usecases.SurfaceAPI, testEngagementRoutePathValues(f, createdID, "", ""), "", `{}`, true)
	runAPI("engagements_set_assignee", unassignRaw)
	if value, err := f.service.Get(f.ctx, f.owner, f.workspace, ParseID(createdID)); err != nil || value.AssigneeID != 0 {
		t.Fatalf("unassigned engagement = %+v, err = %v", value, err)
	}

	quoteRaw, _ := decodeRouteRequest(t, descriptor("engagements_set_quote"), usecases.SurfaceAPI, testEngagementRoutePathValues(f, createdID, "", ""), "", `{"status":"sent","amount":"120.50","dateSent":"2026-01-01"}`, true)
	runAPI("engagements_set_quote", quoteRaw)
	if value, err := f.service.Get(f.ctx, f.owner, f.workspace, ParseID(createdID)); err != nil || value.Quote.Status != "sent" || value.Quote.Amount != "120.50" {
		t.Fatalf("quote engagement = %+v, err = %v", value, err)
	}

	agreementRaw, _ := decodeRouteRequest(t, descriptor("engagements_set_agreement"), usecases.SurfaceAPI, testEngagementRoutePathValues(f, createdID, "", ""), "", `{"recorded":true}`, true)
	runAPI("engagements_set_agreement", agreementRaw)
	if value, err := f.service.Get(f.ctx, f.owner, f.workspace, ParseID(createdID)); err != nil || !value.Agreement.Recorded {
		t.Fatalf("agreement engagement = %+v, err = %v", value, err)
	}

	actionRaw, _ := decodeRouteRequest(t, descriptor("engagements_set_next_action"), usecases.SurfaceAPI, testEngagementRoutePathValues(f, createdID, "", ""), "", `{"text":"Call","dueDate":"2020-01-01","ownerId":"`+f.owner.UserID.String()+`"}`, true)
	runAPI("engagements_set_next_action", actionRaw)
	actionEngagement, err := f.service.Get(f.ctx, f.owner, f.workspace, ParseID(createdID))
	if err != nil || actionEngagement.NextAction.Text != "Call" || actionEngagement.NextAction.DueDate != "2020-01-01" {
		t.Fatalf("action engagement = %+v, err = %v", actionEngagement, err)
	}
	dueRaw, _ := decodeRouteRequest(t, descriptor("engagements_due_list"), usecases.SurfaceAPI, nil, "", "", false)
	due := responseList(t, runAPI("engagements_due_list", dueRaw))
	foundDue := false
	for _, item := range due {
		if entry, ok := item.(map[string]any); ok && entry["id"] == createdID {
			foundDue = true
		}
	}
	if !foundDue {
		t.Fatalf("API due list missing %s: %v", createdID, due)
	}

	countRaw, _ := decodeRouteRequest(t, descriptor("engagement_stages_count_get"), usecases.SurfaceAPI, testEngagementRoutePathValues(f, "", f.open.ID.String(), ""), "", "", false)
	countResponse := responseMap(t, runAPI("engagement_stages_count_get", countRaw))
	if _, ok := countResponse["count"]; !ok {
		t.Fatalf("stage count response = %v", countResponse)
	}

	labelRaw, _ := decodeRouteRequest(t, descriptor("engagement_label_set"), usecases.SurfaceAPI, nil, "", `{"label":"Matter"}`, true)
	runAPI("engagement_label_set", labelRaw)
	labelGetRaw, _ := decodeRouteRequest(t, descriptor("engagement_label_get"), usecases.SurfaceAPI, nil, "", "", false)
	labelResponse := responseMap(t, runAPI("engagement_label_get", labelGetRaw))
	if labelResponse["label"] != "Matter" {
		t.Fatalf("get label response = %v", labelResponse)
	}
	clearLabelRaw, _ := decodeRouteRequest(t, descriptor("engagement_label_set"), usecases.SurfaceAPI, nil, "", `{"label":""}`, true)
	runAPI("engagement_label_set", clearLabelRaw)
	if label, err := f.service.Label(f.ctx, f.owner, f.workspace); err != nil || label != "" {
		t.Fatalf("cleared label = %q, err = %v", label, err)
	}

	stageCreateRaw, _ := decodeRouteRequest(t, descriptor("engagement_stages_create"), usecases.SurfaceAPI, nil, "", `{"name":"Won","kind":"won"}`, true)
	stageCreated := responseMap(t, runAPI("engagement_stages_create", stageCreateRaw))
	wonID, _ := stageCreated["id"].(string)
	if wonID == "" || stageCreated["kind"] != "won" {
		t.Fatalf("created stage = %v", stageCreated)
	}

	snapshot, err := f.service.ListStages(f.ctx, f.owner, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{f.working.ID.String(), f.open.ID.String(), wonID}
	snapshotJSON, _ := json.Marshal(snapshot)
	reorderBody := `{"ids":["` + ids[0] + `","` + ids[1] + `","` + ids[2] + `"],"snapshot":` + string(snapshotJSON) + `,"movedId":"` + f.working.ID.String() + `","newKind":"open","expectedCount":0,"confirmed":false}`
	reorderRaw, err := decodeRouteRequest(t, descriptor("engagement_stages_reorder"), usecases.SurfaceAPI, nil, "", reorderBody, true)
	if err != nil {
		t.Fatal(err)
	}
	runAPI("engagement_stages_reorder", reorderRaw)
	afterReorder, err := f.service.ListStages(f.ctx, f.owner, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	if afterReorder[0].ID != f.working.ID {
		t.Fatalf("reordered stages = %+v", afterReorder)
	}

	archiveRaw, _ := decodeRouteRequest(t, descriptor("engagement_stages_archive"), usecases.SurfaceAPI, testEngagementRoutePathValues(f, "", wonID, ""), "", `{broken`, false)
	runAPI("engagement_stages_archive", archiveRaw)
	afterArchive, err := f.service.ListStages(f.ctx, f.owner, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	archived := false
	for _, stage := range afterArchive {
		if stage.ID == ParseStageID(wonID) && stage.Archived {
			archived = true
		}
	}
	if !archived {
		t.Fatalf("archived stage not found: %+v", afterArchive)
	}
}

func TestEngagementPrivateUIContractResponses(t *testing.T) {
	f := newEngagementUseCaseFixture(t)
	descriptor := func(id string) *usecases.Descriptor {
		d, ok := f.registry.Get(id)
		if !ok {
			t.Fatalf("missing descriptor %s", id)
		}
		return d
	}
	runUI := func(id string, raw json.RawMessage) usecases.Response {
		t.Helper()
		response, err := f.kernel.Execute(f.ctx, usecases.Request{
			UseCase: id, Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalUser,
			Actor: f.owner, WorkspaceID: f.workspace, Input: raw, RequestID: "req-ui-contract",
		})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		return response
	}
	userIDText := strconv.FormatInt(int64(f.owner.UserID), 10)

	createRaw, err := decodeRouteRequest(t, descriptor("engagements_create"), usecases.SurfacePrivateUI, nil, "", `{"name":"Ui contract","clientId":"`+f.client.ID.String()+`","stageId":"`+f.open.ID.String()+`","notes":"Initial"}`, false)
	if err != nil {
		t.Fatal(err)
	}
	created := responseMap(t, runUI("engagements_create", createRaw))
	createdBody, ok := created["engagement"].(map[string]any)
	if !ok {
		t.Fatalf("UI create response = %v", created)
	}
	createdID, _ := createdBody["id"].(string)
	if createdID == "" || createdBody["name"] != "Ui contract" || createdBody["clientId"] != f.client.ID.String() {
		t.Fatalf("UI created engagement = %v", createdBody)
	}

	listRaw, _ := decodeRouteRequest(t, descriptor("engagements_list"), usecases.SurfacePrivateUI, nil, "q=Ui&page=1", "", false)
	list := responseMap(t, runUI("engagements_list", listRaw))
	for _, key := range []string{"workspaceId", "locale", "engagements", "total", "totalAll", "page", "limit", "stages", "members", "facets", "canCreate", "canReadStages", "selectable"} {
		if _, ok := list[key]; !ok {
			t.Fatalf("UI list missing %q: %v", key, list)
		}
	}
	if list["limit"].(float64) != 25 || list["total"].(float64) != 1 {
		t.Fatalf("UI list page = %v", list)
	}
	items, _ := list["engagements"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != createdID {
		t.Fatalf("UI list items = %v", items)
	}

	detailRaw, _ := decodeRouteRequest(t, descriptor("engagements_get"), usecases.SurfacePrivateUI, testEngagementRoutePathValues(f, createdID, "", ""), "activity_page=1&agreement_page=1", "", false)
	detail := responseMap(t, runUI("engagements_get", detailRaw))
	if detail["agreementFilesAvailable"] != false {
		t.Fatal("agreement picker offered without Files")
	}
	f.service.SetAgreementFileList(func(_ context.Context, actor identity.Principal, workspace identity.WorkspaceID, page int) (AgreementFilePage, error) {
		if actor.UserID != f.owner.UserID || workspace != f.workspace {
			t.Fatal("file listing lost the requesting principal or workspace")
		}
		if page == 1 {
			return AgreementFilePage{}, identity.ErrForbidden
		}
		return AgreementFilePage{Files: []AgreementFileOption{{ID: "file", Name: "Contract.pdf"}}, Page: page, Total: 101}, nil
	})
	denied := responseMap(t, runUI("engagements_get", detailRaw))
	if denied["agreementFilesAvailable"] != false || len(denied["agreementFiles"].([]any)) != 0 {
		t.Fatal("denied file list exposed agreement choices")
	}
	second, err := decodeRouteRequest(t, descriptor("engagements_get"), usecases.SurfacePrivateUI, testEngagementRoutePathValues(f, createdID, "", ""), "agreement_page=2", "", false)
	if err != nil {
		t.Fatal(err)
	}
	allowed := responseMap(t, runUI("engagements_get", second))
	files := allowed["agreementFiles"].([]any)
	if allowed["agreementFilesAvailable"] != true || allowed["agreementFilesPage"] != float64(2) || allowed["agreementFilesTotal"] != float64(101) || len(files) != 1 || files[0].(map[string]any)["name"] != "Contract.pdf" {
		t.Fatalf("unexpected agreement choices: %v", allowed)
	}
	for _, key := range []string{"workspaceId", "locale", "engagement", "canUpdate", "canReadStages", "stages", "members", "activity", "activityPage", "activityHasMore", "agreementFiles", "agreementFilesAvailable", "agreementFilesPage", "agreementFilesTotal"} {
		if _, ok := detail[key]; !ok {
			t.Fatalf("UI detail missing %q: %v", key, detail)
		}
	}
	detailEngagement, _ := detail["engagement"].(map[string]any)
	if detailEngagement["id"] != createdID || detailEngagement["notesRevision"] == "" {
		t.Fatalf("UI detail engagement = %v", detailEngagement)
	}
	if stages, _ := detail["stages"].([]any); len(stages) != 2 {
		t.Fatalf("UI detail stages = %v", detail["stages"])
	}
	if members, _ := detail["members"].([]any); len(members) == 0 {
		t.Fatalf("UI detail members = %v", detail["members"])
	}

	stagesRaw, _ := decodeRouteRequest(t, descriptor("engagements_stages_list"), usecases.SurfacePrivateUI, nil, "", "", false)
	stagesContext := responseMap(t, runUI("engagements_stages_list", stagesRaw))
	if stagesContext["snapshot"] == "" || stagesContext["label"] == nil {
		t.Fatalf("UI stages context = %v", stagesContext)
	}
	contextStages, _ := stagesContext["stages"].([]any)
	if len(contextStages) != 2 {
		t.Fatalf("UI stages = %v", contextStages)
	}
	if _, ok := contextStages[0].(map[string]any)["count"]; !ok {
		t.Fatalf("UI stage count missing: %v", contextStages[0])
	}

	renameRaw, _ := decodeRouteRequest(t, descriptor("engagements_rename"), usecases.SurfacePrivateUI, testEngagementRoutePathValues(f, createdID, "", ""), "", `{"name":"Ui renamed"}`, false)
	renamed := responseMap(t, runUI("engagements_rename", renameRaw))
	if renamed["engagementId"] != createdID || renamed["saved"] != true {
		t.Fatalf("UI rename response = %v", renamed)
	}

	assigneeRaw, _ := decodeRouteRequest(t, descriptor("engagements_set_assignee"), usecases.SurfacePrivateUI, testEngagementRoutePathValues(f, createdID, "", ""), "", `{"assigneeId":`+userIDText+`}`, false)
	assigned := responseMap(t, runUI("engagements_set_assignee", assigneeRaw))
	if assigned["saved"] != true {
		t.Fatalf("UI assignee response = %v", assigned)
	}

	notesWithoutRevision, _ := decodeRouteRequest(t, descriptor("engagements_notes_set"), usecases.SurfacePrivateUI, testEngagementRoutePathValues(f, createdID, "", ""), "", `{"notes":"No revision"}`, false)
	if _, err := f.kernel.Execute(f.ctx, usecases.Request{
		UseCase: "engagements_notes_set", Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalUser,
		Actor: f.owner, WorkspaceID: f.workspace, Input: notesWithoutRevision, RequestID: "req-ui-contract",
	}); err == nil {
		t.Fatal("UI notes accepted a missing revision")
	}
	value, err := f.service.Get(f.ctx, f.owner, f.workspace, ParseID(createdID))
	if err != nil {
		t.Fatal(err)
	}
	notesRaw, _ := decodeRouteRequest(t, descriptor("engagements_notes_set"), usecases.SurfacePrivateUI, testEngagementRoutePathValues(f, createdID, "", ""), "", `{"notes":"Revised","revision":"`+NotesRevision(value.Notes)+`"}`, false)
	notesResponse := responseMap(t, runUI("engagements_notes_set", notesRaw))
	if notesResponse["saved"] != true {
		t.Fatalf("UI notes response = %v", notesResponse)
	}

	nextVersion := int64(0)
	if value, err := f.service.Get(f.ctx, f.owner, f.workspace, ParseID(createdID)); err != nil {
		t.Fatal(err)
	} else {
		nextVersion = value.ActionVersion
	}
	nextRaw, _ := decodeRouteRequest(t, descriptor("engagements_set_next_action"), usecases.SurfacePrivateUI, testEngagementRoutePathValues(f, createdID, "", ""), "", `{"text":"Ui call","dueDate":"2020-02-02","ownerId":`+userIDText+`,"version":`+strconv.FormatInt(nextVersion, 10)+`,"clear":false}`, false)
	nextResponse := responseMap(t, runUI("engagements_set_next_action", nextRaw))
	if nextResponse["saved"] != true {
		t.Fatalf("UI next action response = %v", nextResponse)
	}

	quoteRaw, _ := decodeRouteRequest(t, descriptor("engagements_set_quote"), usecases.SurfacePrivateUI, testEngagementRoutePathValues(f, createdID, "", ""), "", `{"status":"pending","amount":"10.00","dateSent":""}`, false)
	if responseMap(t, runUI("engagements_set_quote", quoteRaw))["saved"] != true {
		t.Fatal("UI quote not saved")
	}
	agreementRaw, _ := decodeRouteRequest(t, descriptor("engagements_set_agreement"), usecases.SurfacePrivateUI, testEngagementRoutePathValues(f, createdID, "", ""), "", `{"recorded":true,"fileId":""}`, false)
	if responseMap(t, runUI("engagements_set_agreement", agreementRaw))["saved"] != true {
		t.Fatal("UI agreement not saved")
	}

	moveRaw, _ := decodeRouteRequest(t, descriptor("engagements_move"), usecases.SurfacePrivateUI, testEngagementRoutePathValues(f, createdID, "", ""), "", `{"stageId":"`+f.working.ID.String()+`","expectedStageId":"`+f.open.ID.String()+`"}`, false)
	if responseMap(t, runUI("engagements_move", moveRaw))["saved"] != true {
		t.Fatal("UI move not saved")
	}
	boardMoveRaw, _ := decodeRouteRequest(t, descriptor("engagement_board_move"), usecases.SurfacePrivateUI, nil, "", `{"engagementId":"`+createdID+`","stageId":"`+f.open.ID.String()+`","expectedStageId":"`+f.working.ID.String()+`"}`, false)
	boardMove := responseMap(t, runUI("engagement_board_move", boardMoveRaw))
	if boardMove["saved"] != true || boardMove["stageId"] != f.open.ID.String() {
		t.Fatalf("UI board move response = %v", boardMove)
	}
	before, err := f.service.Get(f.ctx, f.owner, f.workspace, ParseID(createdID))
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.kernel.Execute(f.ctx, usecases.Request{
		UseCase: "engagement_board_move", Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalUser,
		Actor: f.owner, WorkspaceID: f.workspace, Input: boardMoveRaw, RequestID: "req-stale-board",
	})
	problem, ok := err.(interface{ HTTPProblem() (int, string, string) })
	if !ok {
		t.Fatalf("stale board move returned %v, want HTTP problem", err)
	}
	if status, code, _ := problem.HTTPProblem(); status != http.StatusConflict || code != "engagement-board-stale" {
		t.Fatalf("stale board move returned %d %q", status, code)
	}
	after, err := f.service.Get(f.ctx, f.owner, f.workspace, ParseID(createdID))
	if err != nil || after.StageID != before.StageID || len(after.History) != len(before.History) {
		t.Fatalf("stale board move changed stage or history: %v", err)
	}

	boardRaw, _ := decodeRouteRequest(t, descriptor("engagement_board_get"), usecases.SurfacePrivateUI, nil, "kind=open", "", false)
	board := responseMap(t, runUI("engagement_board_get", boardRaw))
	if board["kind"] != "open" {
		t.Fatalf("UI board = %v", board)
	}
	columns, _ := board["columns"].([]any)
	foundOnBoard := false
	for _, column := range columns {
		items, _ := column.(map[string]any)["engagements"].([]any)
		for _, item := range items {
			if item.(map[string]any)["id"] == createdID {
				foundOnBoard = true
			}
		}
	}
	if !foundOnBoard {
		t.Fatalf("UI board missing engagement %s: %v", createdID, board)
	}

	bulkRaw, _ := decodeRouteRequest(t, descriptor("engagements_bulk_move"), usecases.SurfacePrivateUI, nil, "", `{"engagementIds":["`+createdID+`","`+createdID+`"],"stageId":"`+f.working.ID.String()+`","confirm":true}`, false)
	bulk := responseMap(t, runUI("engagements_bulk_move", bulkRaw))
	if bulk["moved"].(float64) != 1 || bulk["stageId"] != f.working.ID.String() {
		t.Fatalf("UI bulk move response = %v", bulk)
	}

	dueRaw, _ := decodeRouteRequest(t, descriptor("engagements_due_list"), usecases.SurfacePrivateUI, nil, "filter=overdue&page=1", "", false)
	due := responseMap(t, runUI("engagements_due_list", dueRaw))
	for _, key := range []string{"workspaceId", "filter", "owner", "page", "hasMore", "entries", "members"} {
		if _, ok := due[key]; !ok {
			t.Fatalf("UI due actions missing %q: %v", key, due)
		}
	}
	entries, _ := due["entries"].([]any)
	if len(entries) != 1 || entries[0].(map[string]any)["engagementId"] != createdID || entries[0].(map[string]any)["stageName"] == "" {
		t.Fatalf("UI due entries = %v", entries)
	}

	recoveryRaw, _ := decodeRouteRequest(t, descriptor("engagements_due_recovery_get"), usecases.SurfacePrivateUI, testEngagementRoutePathValues(f, createdID, "", ""), "", "", false)
	recovery := responseMap(t, runUI("engagements_due_recovery_get", recoveryRaw))
	if recovery["engagementId"] != createdID || recovery["actionText"] != "Ui call" {
		t.Fatalf("UI recovery response = %v", recovery)
	}
	current, err := f.service.Get(f.ctx, f.owner, f.workspace, ParseID(createdID))
	if err != nil {
		t.Fatal(err)
	}
	completeRaw, _ := decodeRouteRequest(t, descriptor("engagements_due_action"), usecases.SurfacePrivateUI, map[string]string{"operation": "complete"}, "", `{"engagementId":"`+createdID+`","version":`+strconv.FormatInt(current.NextAction.Version, 10)+`}`, false)
	completed := responseMap(t, runUI("engagements_due_action", completeRaw))
	if completed["operation"] != "complete" || completed["saved"] != true {
		t.Fatalf("UI due complete response = %v", completed)
	}

	if err := f.service.SetNextAction(f.ctx, f.owner, f.workspace, ParseID(createdID), NextAction{Text: "Reschedule", DueDate: "2020-02-02", OwnerID: f.owner.UserID}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	current, err = f.service.Get(f.ctx, f.owner, f.workspace, ParseID(createdID))
	if err != nil {
		t.Fatal(err)
	}
	rescheduleRaw, _ := decodeRouteRequest(t, descriptor("engagements_due_action"), usecases.SurfacePrivateUI, map[string]string{"operation": "reschedule"}, "", `{"engagementId":"`+createdID+`","version":`+strconv.FormatInt(current.NextAction.Version, 10)+`,"dueDate":"2020-03-03"}`, false)
	rescheduled := responseMap(t, runUI("engagements_due_action", rescheduleRaw))
	if rescheduled["operation"] != "reschedule" || rescheduled["saved"] != true {
		t.Fatalf("UI due reschedule response = %v", rescheduled)
	}
	rescheduledEngagement, err := f.service.Get(f.ctx, f.owner, f.workspace, ParseID(createdID))
	if err != nil || rescheduledEngagement.NextAction.DueDate != "2020-03-03" {
		t.Fatalf("rescheduled action = %+v, err = %v", rescheduledEngagement, err)
	}
	completeAgainRaw, _ := decodeRouteRequest(t, descriptor("engagements_due_action"), usecases.SurfacePrivateUI, map[string]string{"operation": "complete"}, "", `{"engagementId":"`+createdID+`","version":`+strconv.FormatInt(rescheduledEngagement.NextAction.Version, 10)+`}`, false)
	runUI("engagements_due_action", completeAgainRaw)
	completedPage, err := f.service.ListActionQueue(f.ctx, f.owner, f.workspace, ActionQueueOptions{Filter: ActionQueueCompleted, Page: 1, Limit: 20})
	if err != nil || len(completedPage.Entries) == 0 {
		t.Fatalf("completed action queue = %+v, err = %v", completedPage, err)
	}
	completedEntry := completedPage.Entries[0]
	reopenRaw, _ := decodeRouteRequest(t, descriptor("engagements_due_action"), usecases.SurfacePrivateUI, map[string]string{"operation": "reopen"}, "", `{"engagementId":"`+createdID+`","version":`+strconv.FormatInt(completedEntry.Action.Version, 10)+`,"historyId":`+strconv.FormatInt(completedEntry.HistoryID, 10)+`}`, false)
	reopened := responseMap(t, runUI("engagements_due_action", reopenRaw))
	if reopened["operation"] != "reopen" || reopened["saved"] != true {
		t.Fatalf("UI due reopen response = %v", reopened)
	}
	if value, err := f.service.Get(f.ctx, f.owner, f.workspace, ParseID(createdID)); err != nil || value.NextAction.Text != "Reschedule" {
		t.Fatalf("reopened action = %+v, err = %v", value, err)
	}

	stageCreateRaw, _ := decodeRouteRequest(t, descriptor("engagement_stages_create"), usecases.SurfacePrivateUI, nil, "", `{"name":"Extra","kind":"open"}`, false)
	stageCreated := responseMap(t, runUI("engagement_stages_create", stageCreateRaw))
	createdStage, _ := stageCreated["stage"].(map[string]any)
	if stageCreated["saved"] != true || createdStage == nil {
		t.Fatalf("UI stage create response = %v", stageCreated)
	}
	extraID := createdStage["id"].(string)

	renameStageRaw, _ := decodeRouteRequest(t, descriptor("engagement_stages_rename"), usecases.SurfacePrivateUI, testEngagementRoutePathValues(f, "", extraID, ""), "", `{"name":"Extra renamed"}`, false)
	renamedStage := responseMap(t, runUI("engagement_stages_rename", renameStageRaw))
	if renamedStage["saved"] != true || renamedStage["stage"].(map[string]any)["name"] != "Extra renamed" {
		t.Fatalf("UI stage rename response = %v", renamedStage)
	}

	activeStages, err := f.service.ListStages(f.ctx, f.owner, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	stageInputs := make([]StageInput, 0, len(activeStages))
	for _, stage := range activeStages {
		if !stage.Archived {
			stageInputs = append(stageInputs, StageInput{Name: stage.Name, Kind: stage.Kind})
		}
	}
	batchStageBody, _ := json.Marshal(map[string]any{"stages": stageInputs})
	batchStageRaw, _ := decodeRouteRequest(t, descriptor("engagement_stages_batch_create"), usecases.SurfacePrivateUI, nil, "", string(batchStageBody), false)
	batchStageResponse := responseMap(t, runUI("engagement_stages_batch_create", batchStageRaw))
	if batchStageResponse["saved"] != true {
		t.Fatalf("UI stage batch response = %v", batchStageResponse)
	}
	batchStages, _ := batchStageResponse["stages"].([]any)
	if len(batchStages) != len(stageInputs) {
		t.Fatalf("UI stage batch stages = %v", batchStageResponse)
	}

	snapshotStages, err := f.service.ListStages(f.ctx, f.owner, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	snapshotJSON, _ := json.Marshal(snapshotStages)
	reorderUI := `{"stageId":"` + extraID + `","kind":"open","beforeId":"","snapshot":` + strconv.Quote(string(snapshotJSON)) + `,"confirmMove":false,"count":0}`
	reorderRaw, err := decodeRouteRequest(t, descriptor("engagement_stages_reorder"), usecases.SurfacePrivateUI, nil, "", reorderUI, false)
	if err != nil {
		t.Fatal(err)
	}
	reordered := responseMap(t, runUI("engagement_stages_reorder", reorderRaw))
	if reordered["saved"] != true || reordered["confirmationRequired"] != false {
		t.Fatalf("UI reorder response = %v", reordered)
	}

	snapshotStages, err = f.service.ListStages(f.ctx, f.owner, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	snapshotJSON, _ = json.Marshal(snapshotStages)
	confirmUI := `{"stageId":"` + extraID + `","kind":"won","beforeId":"","snapshot":` + strconv.Quote(string(snapshotJSON)) + `,"confirmMove":false,"count":0}`
	confirmRaw, err := decodeRouteRequest(t, descriptor("engagement_stages_reorder"), usecases.SurfacePrivateUI, nil, "", confirmUI, false)
	if err != nil {
		t.Fatal(err)
	}
	confirmation := responseMap(t, runUI("engagement_stages_reorder", confirmRaw))
	if confirmation["saved"] != false || confirmation["confirmationRequired"] != true {
		t.Fatalf("UI reorder confirmation response = %v", confirmation)
	}

	stageLabelRaw, _ := decodeRouteRequest(t, descriptor("engagement_stages_label_set"), usecases.SurfacePrivateUI, nil, "", `{"label":"Matter"}`, false)
	stageLabel := responseMap(t, runUI("engagement_stages_label_set", stageLabelRaw))
	if stageLabel["saved"] != true || stageLabel["label"] != "Matter" {
		t.Fatalf("UI stage label response = %v", stageLabel)
	}

	archiveUI := `{"confirm":true}`
	archiveRaw, _ := decodeRouteRequest(t, descriptor("engagement_stages_archive"), usecases.SurfacePrivateUI, testEngagementRoutePathValues(f, "", extraID, ""), "", archiveUI, false)
	archivedResponse := responseMap(t, runUI("engagement_stages_archive", archiveRaw))
	if archivedResponse["saved"] != true {
		t.Fatalf("UI archive response = %v", archivedResponse)
	}
}
