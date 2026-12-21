package uiapi

import (
	"errors"
	"net/http"
	"strconv"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type sendOutboundMessageRequest struct {
	RequestKey string `json:"requestKey"`
	Channel    string `json:"channel"`
	Purpose    string `json:"purpose"`
	Subject    string `json:"subject"`
	Body       string `json:"body"`
	Confirmed  bool   `json:"confirmed"`
}

type reconcileOutboundMessageRequest struct {
	Note      string `json:"note"`
	Confirmed bool   `json:"confirmed"`
}

func (h *Handler) outboundMessages(w http.ResponseWriter, r *http.Request) {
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
	messages, err := h.clientDetail.ListOutboundMessages(r.Context(), principal, workspaceID, clientID, 20, page)
	if err != nil {
		h.outboundMessageProblem(w, r, err)
		return
	}
	more := len(messages) == 20 && page < 1000000
	writeJSON(w, http.StatusOK, map[string]any{"messages": messages, "page": page, "hasMore": more})
}

func (h *Handler) outboundMessageCompose(w http.ResponseWriter, r *http.Request) {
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
	context, err := h.clientDetail.OutboundMessageComposeContext(r.Context(), principal, workspaceID, clientID)
	if err != nil {
		h.outboundMessageProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, context)
}

func (h *Handler) sendOutboundMessage(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, clientID, ok := h.clientDetailMutation(w, r, "clients:read")
	if !ok {
		return
	}
	var input sendOutboundMessageRequest
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	message, created, err := h.clientDetail.SendOutboundMessage(r.Context(), principal, workspaceID, clientID, appclients.OutboundMessageInput{
		Purpose: input.Purpose, Channel: input.Channel, Subject: input.Subject, Body: input.Body,
		RequestKey: input.RequestKey, Confirmed: input.Confirmed,
	}, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.outboundMessageProblem(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, message)
}

func (h *Handler) reconcileOutboundMessage(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, clientID, ok := h.clientDetailMutation(w, r, "clients:read")
	if !ok {
		return
	}
	messageID, err := strconv.ParseInt(r.PathValue("messageId"), 10, 64)
	if err != nil || messageID <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-message-id", "The message is invalid.", requestID(r))
		return
	}
	var input reconcileOutboundMessageRequest
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	message, err := h.clientDetail.ReconcileOutboundMessage(r.Context(), principal, workspaceID, clientID, messageID, appclients.OutboundMessageReconcileInput{
		Note: input.Note, Confirmed: input.Confirmed,
	}, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.outboundMessageProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, message)
}

func outboundBlockCode(reason string) string {
	switch reason {
	case "consent-withdrawn":
		return "message-consent-withdrawn"
	case "consent-missing":
		return "message-consent-missing"
	case "email-unverified":
		return "message-email-unverified"
	case "address-mismatch", "address-changed", "address-changed-after-grant":
		return "message-address-changed"
	case "client-archived":
		return "message-client-archived"
	case "operational-basis-missing":
		return "message-operational-basis-missing"
	case "operational-basis-withdrawn":
		return "message-operational-basis-withdrawn"
	case "operational-basis-changed":
		return "message-operational-basis-changed"
	case "message-pending":
		return "message-pending"
	case "reconciliation-required":
		return "message-reconciliation-required"
	}
	return "message-blocked"
}

func outboundBlockDetail(reason string) string {
	switch reason {
	case "consent-withdrawn":
		return "The message was not queued because permission is withdrawn. Review the current decision before sending again."
	case "consent-missing":
		return "The message was not queued because no current permission supports this purpose."
	case "email-unverified":
		return "The message was not queued because the email address is not verified."
	case "address-mismatch", "address-changed", "address-changed-after-grant":
		return "The message was not queued because the address changed."
	case "client-archived":
		return "The message was not queued because the client is archived."
	case "operational-basis-missing":
		return "The message was not queued because the workspace has no approved operational email lawful basis."
	case "operational-basis-withdrawn":
		return "The message was not queued because the workspace operational email approval was withdrawn."
	case "operational-basis-changed":
		return "The message was not queued because the approved operational email policy changed and must be approved again."
	case "message-pending":
		return "The message was not queued because an earlier message is still pending. Wait for its outcome before sending another."
	case "reconciliation-required":
		return "The message was not queued because an earlier ambiguous outcome needs reconciliation first."
	}
	return "The message was not queued because current permission or eligibility changed."
}

func (h *Handler) outboundMessageProblem(w http.ResponseWriter, r *http.Request, err error) {
	var blocked *appclients.OutboundMessageBlockedError
	switch {
	case errors.As(err, &blocked):
		writeProblem(w, http.StatusConflict, outboundBlockCode(blocked.Reason), outboundBlockDetail(blocked.Reason), requestID(r))
	case errors.Is(err, appclients.ErrOutboundMessageConflict):
		writeProblem(w, http.StatusConflict, "message-request-conflict", "This request key already belongs to a different message.", requestID(r))
	case errors.Is(err, appclients.ErrOutboundMessageNotReconcilable):
		writeProblem(w, http.StatusConflict, "message-reconcile-conflict", "This message is not awaiting reconciliation.", requestID(r))
	case errors.Is(err, appclients.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "message-invalid", "Check the message fields and explicit confirmation, then try again.", requestID(r))
	case errors.Is(err, appclients.ErrOutboundMessageUnavailable):
		writeProblem(w, http.StatusServiceUnavailable, "message-unavailable", "Message dispatch is unavailable.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "client-detail-denied", "The requested client action is not available.", requestID(r))
	case errors.Is(err, appclients.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "client-not-found", "The requested client is not available.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "message-failed", "Unable to complete the message request.", requestID(r))
	}
}
