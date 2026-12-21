package uiapi

import (
	"net/http"
	"strconv"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func (h *Handler) communicationPreferences(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	clientID := clientDetailID(r)
	if clientID == 0 {
		writeProblem(w, http.StatusNotFound, "client-not-found", "The requested client is not available.", requestID(r))
		return
	}
	principal, ok := h.clientDetailActor(w, r, session, workspaceID, "clients:read")
	if !ok {
		return
	}
	client, err := h.clientDetail.Get(r.Context(), principal, workspaceID, clientID)
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	current, canRecord, err := h.clientDetail.CurrentCommunicationPreferences(r.Context(), principal, workspaceID, clientID)
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	page := 1
	if value := r.URL.Query().Get("page"); value != "" {
		page, err = strconv.Atoi(value)
		if err != nil || page < 1 || page > 1000000 {
			writeProblem(w, http.StatusBadRequest, "invalid-page", "Invalid page.", requestID(r))
			return
		}
	}
	history, err := h.clientDetail.ListCommunicationPreferences(r.Context(), principal, workspaceID, clientID, 20, page)
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	more := len(history) == 20 && page < 1000000
	writeJSON(w, http.StatusOK, map[string]any{"client": detailClientJSON(client), "current": current, "canRecord": canRecord, "history": history, "page": page, "hasMore": more})
}

func (h *Handler) communicationDispatches(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	clientID := clientDetailID(r)
	if clientID == 0 {
		writeProblem(w, http.StatusNotFound, "client-not-found", "The requested client is not available.", requestID(r))
		return
	}
	principal, ok := h.clientDetailActor(w, r, session, workspaceID, "clients:read")
	if !ok {
		return
	}
	page := 1
	if value := r.URL.Query().Get("page"); value != "" {
		var err error
		page, err = strconv.Atoi(value)
		if err != nil || page < 1 || page > 1000000 {
			writeProblem(w, http.StatusBadRequest, "invalid-page", "Invalid page.", requestID(r))
			return
		}
	}
	dispatches, err := h.clientDetail.ListEmailDispatches(r.Context(), principal, workspaceID, clientID, 20, page)
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	more := len(dispatches) == 20 && page < 1000000
	writeJSON(w, http.StatusOK, map[string]any{"dispatches": dispatches, "page": page, "hasMore": more})
}

type recordCommunicationPreferenceInput struct {
	Purpose         string `json:"purpose"`
	Decision        string `json:"decision"`
	Source          string `json:"source"`
	PolicyVersion   string `json:"policyVersion"`
	Wording         string `json:"wording"`
	ExpectedVersion int64  `json:"expectedVersion"`
}

func (h *Handler) recordCommunicationPreference(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, clientID, ok := h.clientDetailMutation(w, r, "clients:read")
	if !ok {
		return
	}
	var input recordCommunicationPreferenceInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	event, err := h.clientDetail.RecordCommunicationPreference(r.Context(), principal, workspaceID, clientID, appclients.CommunicationPreferenceInput{Purpose: input.Purpose, Channel: "email", Decision: input.Decision, Source: input.Source, PolicyVersion: input.PolicyVersion, Wording: input.Wording, ExpectedVersion: input.ExpectedVersion}, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, event)
}
