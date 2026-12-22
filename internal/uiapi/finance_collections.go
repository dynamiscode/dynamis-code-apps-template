package uiapi

import (
	"net/http"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func (h *Handler) collectionSchedule(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	_, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	id, err := finance.ParseReceivableID(r.PathValue("receivableId"))
	if err != nil {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	schedule, err := h.receivables.GetCollectionSchedule(r.Context(), actor, workspace, id)
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, schedule)
}

func (h *Handler) scheduleCollection(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := finance.ParseReceivableID(r.PathValue("receivableId"))
	if err != nil {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	var body struct {
		ExpectedOn   string `json:"expectedOn"`
		Revision     int64  `json:"revision"`
		OperationKey string `json:"operationKey"`
	}
	if !decodeTxnBody(w, r, &body) {
		return
	}
	if err := h.receivables.ScheduleCollection(r.Context(), actor, workspace, id, body.ExpectedOn, body.Revision, body.OperationKey); err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id.String()})
}
