package engagement

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type stageSnapshotInput struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Archived bool   `json:"archived"`
}

type engagementStageReorderInput struct {
	StageID       string               `json:"stageId,omitempty"`
	MovedID       string               `json:"movedId,omitempty"`
	BeforeID      string               `json:"beforeId,omitempty"`
	IDs           []string             `json:"ids,omitempty"`
	Snapshot      []stageSnapshotInput `json:"snapshot,omitempty"`
	SnapshotRaw   string               `json:"snapshotRaw,omitempty"`
	NewKind       string               `json:"newKind,omitempty"`
	ExpectedCount int                  `json:"expectedCount,omitempty"`
	Confirmed     bool                 `json:"confirmed,omitempty"`
}

type engagementNextActionUseCaseInput struct {
	EngagementID string `json:"engagementId"`
	Text         string `json:"text,omitempty"`
	DueDate      string `json:"dueDate,omitempty"`
	OwnerID      string `json:"ownerId,omitempty"`
	Version      *int64 `json:"version,omitempty"`
	Clear        bool   `json:"clear,omitempty"`
}

type engagementQuoteUseCaseInput struct {
	EngagementID string `json:"engagementId"`
	Status       string `json:"status,omitempty"`
	Amount       string `json:"amount,omitempty"`
	DateSent     string `json:"dateSent,omitempty"`
}

type engagementAgreementUseCaseInput struct {
	EngagementID string `json:"engagementId"`
	Recorded     bool   `json:"recorded,omitempty"`
	FileID       string `json:"fileId,omitempty"`
}

type engagementDueActionInput struct {
	Operation    string  `json:"operation"`
	EngagementID string  `json:"engagementId"`
	Version      int64   `json:"version"`
	DueDate      *string `json:"dueDate,omitempty"`
	HistoryID    int64   `json:"historyId,omitempty"`
}

type engagementStageBatchCreateInput struct {
	Stages []StageInput `json:"stages"`
}

type engagementStageLabelSetInput struct {
	Label string `json:"label"`
}

type engagementStageCountInput struct {
	StageID string `json:"stageId"`
}

type engagementLabelSetInput struct {
	Label string `json:"label"`
}

type engagementBoardInput struct {
	Kind string `json:"kind,omitempty"`
}

type engagementBoardMoveInput struct {
	EngagementID    string `json:"engagementId"`
	StageID         string `json:"stageId"`
	ExpectedStageID string `json:"expectedStageId,omitempty"`
}

func routeJSON(value any) (json.RawMessage, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

func decodeEngagementPathID(raw string) string {
	raw = strings.TrimSpace(raw)
	if value := ParseID(raw); value > 0 {
		return value.String()
	}
	if parsed, err := strconv.ParseInt(raw, 10, 64); err == nil && parsed > 0 {
		return ID(parsed).String()
	}
	return raw
}

func decodeStagePathID(raw string) (string, error) {
	value := ParseStageID(strings.TrimSpace(raw))
	if value <= 0 {
		return "", errors.New("stageId is invalid")
	}
	return value.String(), nil
}

func decodeAPIRouteJSON(request *http.Request, target any) error {
	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return errors.New("Content-Type must be application/json")
	}
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON value")
	}
	return nil
}

func decodeUIRouteJSON(request *http.Request, target any) error {
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func decodeEmptyRoute(_ *http.Request) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func decodeEngagementListUIRoute(request *http.Request) (json.RawMessage, error) {
	return routeJSON(engagementListInput{Query: request.URL.RawQuery})
}

func decodeEngagementGetAPIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	return routeJSON(engagementGetInput{EngagementID: id})
}

func decodeEngagementGetUIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	page := func(key string) (int, error) {
		raw := request.URL.Query().Get(key)
		if raw == "" {
			return 1, nil
		}
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 1000000 {
			return 0, errors.New("query page is invalid")
		}
		return parsed, nil
	}
	activityPage, err := page("activity_page")
	if err != nil {
		return nil, err
	}
	agreementPage, err := page("agreement_page")
	if err != nil {
		return nil, err
	}
	return routeJSON(engagementGetInput{EngagementID: id, ActivityPage: activityPage, AgreementPage: agreementPage})
}

type engagementCreateBody struct {
	Name     string `json:"name"`
	ClientID string `json:"clientId"`
	StageID  string `json:"stageId,omitempty"`
	Notes    string `json:"notes,omitempty"`
}

func decodeEngagementCreateAPIRoute(request *http.Request) (json.RawMessage, error) {
	var body engagementCreateBody
	if err := decodeAPIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(engagementCreateInput{Name: body.Name, ClientID: body.ClientID, StageID: body.StageID, Notes: body.Notes})
}

func decodeEngagementCreateUIRoute(request *http.Request) (json.RawMessage, error) {
	var body engagementCreateBody
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(engagementCreateInput{Name: body.Name, ClientID: body.ClientID, StageID: body.StageID, Notes: body.Notes})
}

func decodeEngagementRenameAPIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeAPIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(engagementRenameInput{EngagementID: id, Name: body.Name})
}

func decodeEngagementRenameUIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(engagementRenameInput{EngagementID: id, Name: body.Name})
}

func decodeEngagementNotesUIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	var body struct {
		Notes    string  `json:"notes"`
		Revision *string `json:"revision"`
	}
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(engagementNotesInput{EngagementID: id, Notes: body.Notes, Revision: body.Revision})
}

func decodeEngagementAssigneeAPIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	var body struct {
		AssigneeID string `json:"assigneeId"`
	}
	if err := decodeAPIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(engagementAssigneeInput{EngagementID: id, AssigneeID: body.AssigneeID})
}

func decodeEngagementAssigneeUIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	var body struct {
		AssigneeID int64 `json:"assigneeId"`
	}
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	if body.AssigneeID < 0 {
		return nil, errors.New("assigneeId is invalid")
	}
	assignee := ""
	if body.AssigneeID != 0 {
		assignee = identity.UserID(body.AssigneeID).String()
	}
	return routeJSON(engagementAssigneeInput{EngagementID: id, AssigneeID: assignee})
}

func decodeEngagementMoveAPIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	var body struct {
		StageID string `json:"stageId"`
	}
	if err := decodeAPIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(engagementMoveInput{EngagementID: id, StageID: body.StageID})
}

func decodeEngagementMoveUIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	var body struct {
		StageID         string `json:"stageId"`
		ExpectedStageID string `json:"expectedStageId"`
	}
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(engagementMoveInput{EngagementID: id, StageID: body.StageID, ExpectedStageID: body.ExpectedStageID})
}

func decodeEngagementBulkMoveUIRoute(request *http.Request) (json.RawMessage, error) {
	var body struct {
		EngagementIDs []string `json:"engagementIds"`
		StageID       string   `json:"stageId"`
		Confirm       bool     `json:"confirm"`
	}
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	if !body.Confirm {
		return nil, errors.New("confirmation is required")
	}
	stageID, err := decodeStagePathID(body.StageID)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(body.EngagementIDs))
	items := make([]engagementBulkMoveItem, 0, len(body.EngagementIDs))
	for _, raw := range body.EngagementIDs {
		id := decodeEngagementPathID(raw)
		if ParseID(id) <= 0 {
			return nil, errors.New("engagementId is invalid")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		items = append(items, engagementBulkMoveItem{EngagementID: id, StageID: stageID})
	}
	if len(items) == 0 {
		return nil, errors.New("engagementIds are required")
	}
	return routeJSON(usecases.BatchInput[engagementBulkMoveItem]{Items: items})
}

func decodeStageCreateAPIRoute(request *http.Request) (json.RawMessage, error) {
	var body engagementStageCreateInput
	if err := decodeAPIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(body)
}

func decodeStageCreateUIRoute(request *http.Request) (json.RawMessage, error) {
	var body engagementStageCreateInput
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(body)
}

func decodeStageRenameUIRoute(request *http.Request) (json.RawMessage, error) {
	stageID, err := decodeStagePathID(request.PathValue("stageId"))
	if err != nil {
		return nil, err
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(engagementStageRenameInput{StageID: stageID, Name: body.Name})
}

func decodeStageArchiveAPIRoute(request *http.Request) (json.RawMessage, error) {
	stageID, err := decodeStagePathID(request.PathValue("stageId"))
	if err != nil {
		return nil, err
	}
	return routeJSON(engagementStageArchiveInput{StageID: stageID})
}

func decodeStageArchiveUIRoute(request *http.Request) (json.RawMessage, error) {
	stageID, err := decodeStagePathID(request.PathValue("stageId"))
	if err != nil {
		return nil, err
	}
	var body struct {
		Confirm bool `json:"confirm"`
	}
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	if !body.Confirm {
		return nil, errors.New("confirmation is required")
	}
	return routeJSON(engagementStageArchiveInput{StageID: stageID})
}

func decodeSetNextActionAPIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	var body struct {
		Text    string `json:"text"`
		DueDate string `json:"dueDate"`
		OwnerID string `json:"ownerId"`
	}
	if err := decodeAPIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(engagementNextActionUseCaseInput{
		EngagementID: id, Text: body.Text, DueDate: body.DueDate, OwnerID: body.OwnerID,
	})
}

func decodeSetNextActionUIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	var body struct {
		Text    string `json:"text"`
		DueDate string `json:"dueDate"`
		OwnerID int64  `json:"ownerId"`
		Version int64  `json:"version"`
		Clear   bool   `json:"clear"`
	}
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	if body.OwnerID < 0 || body.Version < 0 {
		return nil, errors.New("request body is invalid")
	}
	owner := ""
	if body.OwnerID != 0 {
		owner = identity.UserID(body.OwnerID).String()
	}
	version := body.Version
	return routeJSON(engagementNextActionUseCaseInput{
		EngagementID: id, Text: body.Text, DueDate: body.DueDate,
		OwnerID: owner, Version: &version, Clear: body.Clear,
	})
}

func decodeSetQuoteAPIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	var body struct {
		Status   string `json:"status"`
		Amount   string `json:"amount"`
		DateSent string `json:"dateSent"`
	}
	if err := decodeAPIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(engagementQuoteUseCaseInput{
		EngagementID: id, Status: body.Status, Amount: body.Amount, DateSent: body.DateSent,
	})
}

func decodeSetQuoteUIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	var body struct {
		Status   string `json:"status"`
		Amount   string `json:"amount"`
		DateSent string `json:"dateSent"`
	}
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(engagementQuoteUseCaseInput{
		EngagementID: id, Status: body.Status, Amount: body.Amount, DateSent: body.DateSent,
	})
}

func decodeSetAgreementAPIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	var body struct {
		Recorded bool   `json:"recorded"`
		FileID   string `json:"fileId"`
	}
	if err := decodeAPIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(engagementAgreementUseCaseInput{EngagementID: id, Recorded: body.Recorded, FileID: body.FileID})
}

func decodeSetAgreementUIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	var body struct {
		Recorded bool   `json:"recorded"`
		FileID   string `json:"fileId"`
	}
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(engagementAgreementUseCaseInput{EngagementID: id, Recorded: body.Recorded, FileID: body.FileID})
}

func decodeDueActionUIRoute(request *http.Request) (json.RawMessage, error) {
	operation := request.PathValue("operation")
	var body struct {
		EngagementID string  `json:"engagementId"`
		Version      int64   `json:"version"`
		DueDate      *string `json:"dueDate"`
		HistoryID    int64   `json:"historyId"`
	}
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	id := decodeEngagementPathID(body.EngagementID)
	if ParseID(id) <= 0 {
		return nil, errors.New("engagementId is invalid")
	}
	if body.Version < 1 {
		return nil, errors.New("version is invalid")
	}
	if operation == "reschedule" && body.DueDate == nil {
		return nil, errors.New("dueDate is required")
	}
	if operation == "reopen" && body.HistoryID < 1 {
		return nil, errors.New("historyId is required")
	}
	return routeJSON(engagementDueActionInput{
		Operation: operation, EngagementID: id, Version: body.Version,
		DueDate: body.DueDate, HistoryID: body.HistoryID,
	})
}

// Decode the due-action queue query exactly like the legacy private UI page.
func decodeDueListUIRoute(request *http.Request) (json.RawMessage, error) {
	query := request.URL.Query()
	filter := query.Get("filter")
	switch filter {
	case "", "overdue", "today", "upcoming", "undated", "completed":
	default:
		return nil, errors.New("filter is invalid")
	}
	page := 1
	if raw := query.Get("page"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 1000000 {
			return nil, errors.New("page is invalid")
		}
		page = parsed
	}
	owner := query.Get("owner")
	if owner != "" && owner != "unassigned" {
		parsed, err := identity.ParseUserID(owner)
		if err != nil || parsed == 0 {
			return nil, errors.New("owner is invalid")
		}
	}
	return routeJSON(engagementDueInput{Filter: filter, Owner: owner, Page: page})
}

func decodeDueRecoveryUIRoute(request *http.Request) (json.RawMessage, error) {
	id := decodeEngagementPathID(request.PathValue("engagementId"))
	return routeJSON(engagementGetInput{EngagementID: id})
}

func decodeStageBatchCreateUIRoute(request *http.Request) (json.RawMessage, error) {
	var body engagementStageBatchCreateInput
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(body)
}

func decodeStageReorderAPIRoute(request *http.Request) (json.RawMessage, error) {
	var body struct {
		IDs      *[]string `json:"ids"`
		Snapshot *[]struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Kind     string `json:"kind"`
			Archived *bool  `json:"archived"`
		} `json:"snapshot"`
		MovedID       *string `json:"movedId"`
		NewKind       *string `json:"newKind"`
		ExpectedCount *int    `json:"expectedCount"`
		Confirmed     *bool   `json:"confirmed"`
	}
	if err := decodeAPIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	if body.IDs == nil || body.Snapshot == nil || body.MovedID == nil || *body.MovedID == "" ||
		body.NewKind == nil || *body.NewKind == "" || body.ExpectedCount == nil || body.Confirmed == nil {
		return nil, errors.New("stage move requires a snapshot and confirmation details")
	}
	snapshot := make([]stageSnapshotInput, len(*body.Snapshot))
	for i, stage := range *body.Snapshot {
		if stage.ID == "" || stage.Name == "" || stage.Kind == "" || stage.Archived == nil {
			return nil, errors.New("stage snapshot is invalid")
		}
		snapshot[i] = stageSnapshotInput{ID: stage.ID, Name: stage.Name, Kind: stage.Kind, Archived: *stage.Archived}
	}
	return routeJSON(engagementStageReorderInput{
		IDs: *body.IDs, Snapshot: snapshot, MovedID: *body.MovedID,
		NewKind: *body.NewKind, ExpectedCount: *body.ExpectedCount, Confirmed: *body.Confirmed,
	})
}

func decodeStageReorderUIRoute(request *http.Request) (json.RawMessage, error) {
	var body struct {
		StageID     string `json:"stageId"`
		Kind        string `json:"kind"`
		BeforeID    string `json:"beforeId"`
		Snapshot    string `json:"snapshot"`
		ConfirmMove bool   `json:"confirmMove"`
		Count       int    `json:"count"`
	}
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	if body.ConfirmMove && body.Count < 0 {
		return nil, errors.New("count is invalid")
	}
	var entries []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Kind     string `json:"kind"`
		Archived *bool  `json:"archived"`
	}
	if err := json.Unmarshal([]byte(body.Snapshot), &entries); err != nil || len(entries) == 0 {
		return nil, errors.New("snapshot is invalid")
	}
	snapshot := make([]Stage, len(entries))
	canonical := make([]stageSnapshotInput, len(entries))
	for i, entry := range entries {
		if entry.Archived == nil {
			return nil, errors.New("snapshot is invalid")
		}
		snapshot[i] = Stage{ID: ParseStageID(entry.ID), Name: entry.Name, Kind: entry.Kind, Archived: *entry.Archived}
		canonical[i] = stageSnapshotInput{ID: entry.ID, Name: entry.Name, Kind: entry.Kind, Archived: *entry.Archived}
	}
	stageID := ParseStageID(body.StageID)
	beforeID := ParseStageID(body.BeforeID)
	if stageID <= 0 || (body.BeforeID != "" && beforeID <= 0) || (body.Kind != "open" && body.Kind != "won" && body.Kind != "lost") {
		return nil, errors.New("stage move is invalid")
	}
	ids, _, valid := orderedStageIDs(snapshot, stageID, body.Kind, beforeID)
	if !valid {
		return nil, errors.New("stage move is invalid")
	}
	normalizedIDs := make([]string, len(ids))
	for i, id := range ids {
		normalizedIDs[i] = id.String()
	}
	return routeJSON(engagementStageReorderInput{
		StageID: body.StageID, MovedID: stageID.String(), BeforeID: body.BeforeID,
		IDs: normalizedIDs, Snapshot: canonical, SnapshotRaw: body.Snapshot,
		NewKind: body.Kind, ExpectedCount: body.Count, Confirmed: body.ConfirmMove,
	})
}

func orderedStageIDs(snapshot []Stage, stageID StageID, kind string, beforeID StageID) ([]StageID, Stage, bool) {
	var moved Stage
	ids := make([]StageID, 0, len(snapshot))
	for _, stage := range snapshot {
		if stage.ID == stageID {
			moved = stage
		} else {
			ids = append(ids, stage.ID)
		}
	}
	if moved.ID == 0 || moved.Archived || beforeID == stageID {
		return nil, moved, false
	}
	insert := len(ids)
	if beforeID != 0 {
		insert = -1
		for i, id := range ids {
			for _, stage := range snapshot {
				if stage.ID == id && id == beforeID && !stage.Archived && stage.Kind == kind {
					insert = i
				}
			}
		}
		if insert < 0 {
			return nil, moved, false
		}
	} else {
		rank := map[string]int{"open": 0, "won": 1, "lost": 2}
		for i, id := range ids {
			for _, stage := range snapshot {
				if stage.ID == id && rank[stage.Kind] > rank[kind] {
					insert = i
					break
				}
			}
			if insert == i {
				break
			}
		}
	}
	ids = append(ids, 0)
	copy(ids[insert+1:], ids[insert:])
	ids[insert] = stageID
	return ids, moved, true
}

func decodeStageLabelSetUIRoute(request *http.Request) (json.RawMessage, error) {
	var body engagementStageLabelSetInput
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	return routeJSON(body)
}

func decodeStageCountAPIRoute(request *http.Request) (json.RawMessage, error) {
	return routeJSON(engagementStageCountInput{StageID: request.PathValue("stageId")})
}

func decodeLabelSetAPIRoute(request *http.Request) (json.RawMessage, error) {
	var body struct {
		Label *string `json:"label"`
	}
	if err := decodeAPIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	if body.Label == nil {
		return nil, errors.New("label is required")
	}
	return routeJSON(engagementLabelSetInput{Label: *body.Label})
}

func decodeBoardGetUIRoute(request *http.Request) (json.RawMessage, error) {
	return routeJSON(engagementBoardInput{Kind: request.URL.Query().Get("kind")})
}

func decodeBoardMoveUIRoute(request *http.Request) (json.RawMessage, error) {
	var body struct {
		EngagementID    string `json:"engagementId"`
		StageID         string `json:"stageId"`
		ExpectedStageID string `json:"expectedStageId"`
	}
	if err := decodeUIRouteJSON(request, &body); err != nil {
		return nil, err
	}
	engagementID := decodeEngagementPathID(body.EngagementID)
	if ParseID(engagementID) <= 0 {
		return nil, errors.New("engagementId is invalid")
	}
	stageID, err := decodeStagePathID(body.StageID)
	if err != nil {
		return nil, err
	}
	return routeJSON(engagementBoardMoveInput{
		EngagementID: engagementID, StageID: stageID, ExpectedStageID: body.ExpectedStageID,
	})
}

func apiRoute(method, path string, status int, decode func(*http.Request) (json.RawMessage, error)) usecases.RouteBinding {
	return usecases.RouteBinding{Surface: usecases.SurfaceAPI, Method: method, Path: path, SuccessStatus: status, DecodeRequest: decode}
}

func uiRoute(method, path string, status int, decode func(*http.Request) (json.RawMessage, error)) usecases.RouteBinding {
	return usecases.RouteBinding{Surface: usecases.SurfacePrivateUI, Method: method, Path: path, SuccessStatus: status, DecodeRequest: decode}
}
