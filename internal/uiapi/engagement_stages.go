package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// Engagement-stage settings (DCS-410). The adapter drives the existing
// engagement service only: ListStages/CreateStage/SetLabel/Label/
// StageEngagementCount/MoveStages/ArchiveStage each re-authorize inside
// their own transaction. The reorder insert computation mirrors the legacy
// handler (internal/web reorderEngagementStages) exactly, including the
// end-of-kind-group insertion when no before_id is given; MoveStages then
// re-validates the snapshot elementwise, so a stale snapshot is a 409 and
// nothing persists.

const (
	permissionEngagementStagesRead    identity.Permission = "engagement_stages:read"
	permissionEngagementStagesCreate  identity.Permission = "engagement_stages:create"
	permissionEngagementStagesUpdate  identity.Permission = "engagement_stages:update"
	permissionEngagementStagesArchive identity.Permission = "engagement_stages:archive"
)

type engagementStageJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Archived bool   `json:"archived"`
	Count    *int   `json:"count,omitempty"`
}

type engagementStagesContextJSON struct {
	WorkspaceID    int64                 `json:"workspaceId"`
	Label          string                `json:"label"`
	LabelPlural    string                `json:"labelPlural,omitempty"`
	CanCreate      bool                  `json:"canCreate"`
	CanUpdate      bool                  `json:"canUpdate"`
	CanArchive     bool                  `json:"canArchive"`
	CanManageLabel bool                  `json:"canManageLabel"`
	Stages         []engagementStageJSON `json:"stages"`
	Snapshot       string                `json:"snapshot"`
}

func engagementStageItem(stage engagement.Stage) engagementStageJSON {
	return engagementStageJSON{ID: stage.ID.String(), Name: stage.Name, Kind: stage.Kind, Archived: stage.Archived}
}

func engagementStageContextItem(stage engagement.Stage, count int) engagementStageJSON {
	item := engagementStageItem(stage)
	item.Count = &count
	return item
}

func writeEngagementStageFields(w http.ResponseWriter, r *http.Request, code, field, message string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "urn:dynamis-code:problem:" + code, "title": http.StatusText(http.StatusUnprocessableEntity),
		"status": http.StatusUnprocessableEntity, "detail": "Check the highlighted fields, then try again.",
		"instance": "urn:request:" + requestID(r), "code": code, "requestId": requestID(r),
		"fields": map[string]string{field: message},
	})
}

func (h *Handler) engagementStageProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, engagement.ErrStaleStages):
		writeProblem(w, http.StatusConflict, "engagement-stages-stale", "Stages or the number of affected engagements changed. Review the current stages and try again.", requestID(r))
	case errors.Is(err, engagement.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid-stage-move", "This stage move is not valid. Review the stages and try again.", requestID(r))
	case errors.Is(err, engagement.ErrConfirmationRequired):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid-stage-move", "This stage move is not valid. Review the stages and try again.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "engagement-stages-denied", "The requested engagement stage action is not available.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "engagement-stages-failed", "Unable to complete the engagement stage request.", requestID(r))
	}
}

func (h *Handler) engagementStageActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permission)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "engagement-stages-denied", "The requested engagement stage action is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

// engagementStageMutation probes session + CSRF + the operation permission
// once, returning the authorized principal for the service call.
func (h *Handler) engagementStageMutation(w http.ResponseWriter, r *http.Request, permission identity.Permission) (identity.Principal, identity.WorkspaceID, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	if !h.accountCSRF(w, r, session) {
		return identity.Principal{}, 0, false
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	principal, ok := h.engagementStageActor(w, r, session, workspaceID, permission)
	if !ok {
		return identity.Principal{}, 0, false
	}
	return principal, workspaceID, true
}

func decodeEngagementStageBody(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return false
	}
	return true
}

func (h *Handler) engagementStagesAudit(r *http.Request) identity.AuditContext {
	return identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
}

// engagementStagesContext serves the legacy read: snapshot is the exact JSON
// encoding of the full stage list that MoveStages compares elementwise.
func (h *Handler) engagementStagesContext(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.engagementStageActor(w, r, session, workspaceID, permissionEngagementStagesRead)
	if !ok {
		return
	}
	ctx := r.Context()
	stages, err := h.home.ListStages(ctx, principal, workspaceID)
	if err != nil {
		h.engagementStageProblem(w, r, err)
		return
	}
	snapshotBytes, err := json.Marshal(stages)
	if err != nil {
		h.engagementStageProblem(w, r, err)
		return
	}
	labels, err := h.home.Labels(ctx, principal, workspaceID)
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		h.engagementStageProblem(w, r, err)
		return
	}
	canCreate, canUpdate, canArchive, canManageLabel := false, false, false, false
	for _, fact := range []struct {
		permission identity.Permission
		grant      *bool
	}{
		{permissionEngagementStagesCreate, &canCreate},
		{permissionEngagementStagesUpdate, &canUpdate},
		{permissionEngagementStagesArchive, &canArchive},
		{identity.WorkspaceUpdate, &canManageLabel},
	} {
		if _, err := h.identity.Authorize(ctx, session.UserID, workspaceID, fact.permission); err == nil {
			*fact.grant = true
		}
	}
	counts, err := h.home.StageEngagementCounts(ctx, principal, workspaceID)
	if err != nil {
		h.engagementStageProblem(w, r, err)
		return
	}
	items := make([]engagementStageJSON, 0, len(stages))
	for _, stage := range stages {
		items = append(items, engagementStageContextItem(stage, counts[stage.ID]))
	}
	writeJSON(w, http.StatusOK, engagementStagesContextJSON{
		WorkspaceID: int64(workspaceID), Label: labels.Singular, LabelPlural: labels.Plural,
		CanCreate: canCreate, CanUpdate: canUpdate, CanArchive: canArchive, CanManageLabel: canManageLabel,
		Stages: items, Snapshot: string(snapshotBytes),
	})
}

type engagementStageResultJSON struct {
	Stage *engagementStageJSON `json:"stage"`
	Saved bool                 `json:"saved"`
}

type engagementStageConfigurationResultJSON struct {
	Saved  bool                  `json:"saved"`
	Stages []engagementStageJSON `json:"stages"`
}

func (h *Handler) createEngagementStage(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.engagementStageMutation(w, r, permissionEngagementStagesCreate)
	if !ok {
		return
	}
	var input struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	if !decodeEngagementStageBody(w, r, &input) {
		return
	}
	stage, err := h.home.CreateStage(r.Context(), principal, workspaceID, engagement.StageInput{Name: input.Name, Kind: input.Kind}, h.engagementStagesAudit(r))
	if errors.Is(err, engagement.ErrInvalidInput) {
		writeEngagementStageFields(w, r, "stage-invalid", "name", "Enter a valid name and kind.")
		return
	}
	if err != nil {
		h.engagementStageProblem(w, r, err)
		return
	}
	result := engagementStageResultJSON{Saved: true}
	if stage.ID != 0 {
		item := engagementStageItem(stage)
		result.Stage = &item
	}
	writeJSON(w, http.StatusCreated, result)
}

func (h *Handler) createEngagementStageConfiguration(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.engagementStageMutation(w, r, permissionEngagementStagesCreate)
	if !ok {
		return
	}
	var input struct {
		Stages []engagement.StageInput `json:"stages"`
	}
	if !decodeEngagementStageBody(w, r, &input) {
		return
	}
	stages, err := h.home.CreateStageConfiguration(r.Context(), principal, workspaceID, input.Stages, h.engagementStagesAudit(r))
	if errors.Is(err, engagement.ErrInvalidInput) {
		writeEngagementStageFields(w, r, "stage-invalid", "name", "Enter a valid name and kind, with at least one open stage.")
		return
	}
	if err != nil {
		h.engagementStageProblem(w, r, err)
		return
	}
	items := make([]engagementStageJSON, 0, len(stages))
	for _, stage := range stages {
		items = append(items, engagementStageItem(stage))
	}
	writeJSON(w, http.StatusOK, engagementStageConfigurationResultJSON{Saved: true, Stages: items})
}

func (h *Handler) renameEngagementStage(w http.ResponseWriter, r *http.Request) {
	stageID := engagement.ParseStageID(r.PathValue("stageId"))
	if stageID == 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-stage", "The engagement stage selection is invalid.", requestID(r))
		return
	}
	principal, workspaceID, ok := h.engagementStageMutation(w, r, permissionEngagementStagesUpdate)
	if !ok {
		return
	}
	var input struct {
		Name string `json:"name"`
	}
	if !decodeEngagementStageBody(w, r, &input) {
		return
	}
	stage, err := h.home.RenameStage(r.Context(), principal, workspaceID, stageID, input.Name, h.engagementStagesAudit(r))
	if errors.Is(err, engagement.ErrInvalidInput) {
		writeEngagementStageFields(w, r, "stage-invalid", "name", "Enter a stage name of 1 to 200 characters.")
		return
	}
	if err != nil {
		h.engagementStageProblem(w, r, err)
		return
	}
	result := engagementStageResultJSON{Saved: true}
	if stage.ID != 0 {
		item := engagementStageItem(stage)
		result.Stage = &item
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) setEngagementStageLabel(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.engagementStageMutation(w, r, identity.WorkspaceUpdate)
	if !ok {
		return
	}
	var input struct {
		Label string `json:"label"`
	}
	if !decodeEngagementStageBody(w, r, &input) {
		return
	}
	err := h.home.SetLabel(r.Context(), principal, workspaceID, input.Label, h.engagementStagesAudit(r))
	if errors.Is(err, engagement.ErrInvalidInput) {
		writeEngagementStageFields(w, r, "stage-label-invalid", "label", "Enter a label of at most 100 characters.")
		return
	}
	if err != nil {
		h.engagementStageProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": true, "label": strings.TrimSpace(input.Label)})
}

type stageSnapshotEntry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Archived bool   `json:"archived"`
}

// orderedStageIDs reproduces the legacy reorder insert computation: the
// moved stage leaves the list, then re-enters before beforeID (same kind,
// not archived), or at the end of its kind group when beforeID is empty.
func orderedStageIDs(snapshot []engagement.Stage, stageID engagement.StageID, kind string, beforeID engagement.StageID) ([]engagement.StageID, engagement.Stage, bool) {
	var moved engagement.Stage
	ids := make([]engagement.StageID, 0, len(snapshot))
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

type reorderEngagementStagesResultJSON struct {
	Saved                bool                 `json:"saved"`
	ConfirmationRequired bool                 `json:"confirmationRequired"`
	Stage                *engagementStageJSON `json:"stage"`
	NewKind              string               `json:"newKind"`
	Count                int                  `json:"count"`
	BeforeID             string               `json:"beforeId"`
}

func (h *Handler) reorderEngagementStages(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, ok := h.engagementStageMutation(w, r, permissionEngagementStagesUpdate)
	if !ok {
		return
	}
	var input struct {
		StageID     string `json:"stageId"`
		Kind        string `json:"kind"`
		BeforeID    string `json:"beforeId"`
		Snapshot    string `json:"snapshot"`
		ConfirmMove bool   `json:"confirmMove"`
		Count       int    `json:"count"`
	}
	if !decodeEngagementStageBody(w, r, &input) {
		return
	}
	invalid := func() {
		writeProblem(w, http.StatusUnprocessableEntity, "invalid-stage-move", "This stage move is not valid. Review the stages and try again.", requestID(r))
	}
	var entries []stageSnapshotEntry
	if json.Unmarshal([]byte(input.Snapshot), &entries) != nil || len(entries) == 0 {
		invalid()
		return
	}
	snapshot := make([]engagement.Stage, len(entries))
	for i, entry := range entries {
		snapshot[i] = engagement.Stage{ID: engagement.ParseStageID(entry.ID), Name: entry.Name, Kind: entry.Kind, Archived: entry.Archived}
	}
	stageID := engagement.ParseStageID(input.StageID)
	beforeID := engagement.ParseStageID(input.BeforeID)
	if stageID == 0 || (input.BeforeID != "" && beforeID == 0) || (input.Kind != "open" && input.Kind != "won" && input.Kind != "lost") {
		invalid()
		return
	}
	ids, moved, valid := orderedStageIDs(snapshot, stageID, input.Kind, beforeID)
	if !valid {
		invalid()
		return
	}
	if moved.Kind != input.Kind && !input.ConfirmMove {
		current, err := h.home.ListStages(r.Context(), principal, workspaceID)
		if err != nil {
			h.engagementStageProblem(w, r, err)
			return
		}
		currentBytes, err := json.Marshal(current)
		if err != nil || string(currentBytes) != input.Snapshot {
			writeProblem(w, http.StatusConflict, "engagement-stages-stale", "Stages or the number of affected engagements changed. Review the current stages and try again.", requestID(r))
			return
		}
		count, err := h.home.StageEngagementCount(r.Context(), principal, workspaceID, stageID)
		if err != nil {
			h.engagementStageProblem(w, r, err)
			return
		}
		item := engagementStageItem(moved)
		writeJSON(w, http.StatusOK, reorderEngagementStagesResultJSON{
			Saved: false, ConfirmationRequired: true, Stage: &item,
			NewKind: input.Kind, Count: count, BeforeID: input.BeforeID,
		})
		return
	}
	if input.ConfirmMove && input.Count < 0 {
		invalid()
		return
	}
	count := 0
	if input.ConfirmMove {
		count = input.Count
	}
	err := h.home.MoveStages(r.Context(), principal, workspaceID, snapshot, ids, stageID, input.Kind, count, input.ConfirmMove, h.engagementStagesAudit(r))
	if err != nil {
		h.engagementStageProblem(w, r, err)
		return
	}
	item := engagementStageItem(moved)
	writeJSON(w, http.StatusOK, reorderEngagementStagesResultJSON{
		Saved: true, ConfirmationRequired: false, Stage: &item,
		NewKind: input.Kind, Count: count, BeforeID: input.BeforeID,
	})
}

func (h *Handler) archiveEngagementStage(w http.ResponseWriter, r *http.Request) {
	stageID := engagement.ParseStageID(r.PathValue("stageId"))
	if stageID == 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-stage", "The engagement stage selection is invalid.", requestID(r))
		return
	}
	principal, workspaceID, ok := h.engagementStageMutation(w, r, permissionEngagementStagesArchive)
	if !ok {
		return
	}
	var input struct {
		Confirm bool `json:"confirm"`
	}
	if !decodeEngagementStageBody(w, r, &input) {
		return
	}
	if !input.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "archive-confirmation-required", "Confirm the consequences before archiving this stage.", requestID(r))
		return
	}
	err := h.home.ArchiveStage(r.Context(), principal, workspaceID, stageID, h.engagementStagesAudit(r))
	if errors.Is(err, engagement.ErrInvalidInput) {
		// Legacy maps a missing/already-archived stage to the stale state.
		writeProblem(w, http.StatusConflict, "engagement-stages-stale", "Stages or the number of affected engagements changed. Review the current stages and try again.", requestID(r))
		return
	}
	if err != nil {
		h.engagementStageProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, engagementStageResultJSON{Saved: true})
}
