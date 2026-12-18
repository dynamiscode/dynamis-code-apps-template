package uiapi

import (
	"errors"
	"net/http"
	"strconv"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func (h *Handler) reviewCaseActor(w http.ResponseWriter, r *http.Request, mutation bool) (identity.Principal, identity.WorkspaceID, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return identity.Principal{}, 0, false
	}
	if mutation && !h.accountCSRF(w, r, session) {
		return identity.Principal{}, 0, false
	}
	secret, _ := sessionSecret(r)
	actor, err := h.identity.AuthenticateSessionForWorkspace(r.Context(), secret, workspace, "")
	if err != nil {
		h.clientDetailDenied(w, r, session, workspace)
		return identity.Principal{}, 0, false
	}
	return actor, workspace, true
}

func (h *Handler) reviewCaseError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, appclients.ErrReviewCaseConflict):
		writeProblem(w, http.StatusConflict, "review-case-conflict", "This case changed or the request was already used. Review its current state.", requestID(r))
	case errors.Is(err, appclients.ErrInvalidInput):
		writeProblem(w, http.StatusBadRequest, "review-case-invalid", "Check the case details and try again.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "review-case-denied", "This case action is not available.", requestID(r))
	case errors.Is(err, appclients.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "review-case-not-found", "The case is not available.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "review-case-failed", "The case action could not be completed.", requestID(r))
	}
}

func (h *Handler) reviewCasesList(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.reviewCaseActor(w, r, false)
	if !ok {
		return
	}
	query := r.URL.Query()
	var client appclients.ClientID
	if raw := query.Get("clientId"); raw != "" {
		client = appclients.ParseClientIDOrZero(raw)
		if client == 0 {
			h.reviewCaseError(w, r, appclients.ErrInvalidInput)
			return
		}
	}
	var assignee identity.UserID
	if raw := query.Get("assigneeId"); raw != "" {
		var err error
		assignee, err = identity.ParseUserID(raw)
		if err != nil {
			h.reviewCaseError(w, r, appclients.ErrInvalidInput)
			return
		}
	}
	status := query.Get("status")
	if status != "" && status != "open" && status != "resolved" {
		h.reviewCaseError(w, r, appclients.ErrInvalidInput)
		return
	}
	page := 1
	if raw := query.Get("page"); raw != "" {
		var err error
		page, err = strconv.Atoi(raw)
		if err != nil {
			h.reviewCaseError(w, r, appclients.ErrInvalidInput)
			return
		}
	}
	values, err := h.clientDetail.ListReviewCases(r.Context(), actor, workspace, client, assignee, status == "resolved", 50, page)
	if err != nil {
		h.reviewCaseError(w, r, err)
		return
	}
	type memberChoice struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	members := []memberChoice{}
	list, memberErr := h.identity.ListMembers(r.Context(), actor)
	if memberErr != nil && !errors.Is(memberErr, identity.ErrForbidden) {
		h.reviewCaseError(w, r, memberErr)
		return
	}
	for _, member := range list {
		members = append(members, memberChoice{ID: member.UserID.String(), Email: member.Email})
	}
	createPlan, createErr := h.identity.PlanResourceAccess(r.Context(), actor, workspace, "review_cases:create")
	eligible := []memberChoice{}
	if createErr == nil && client != 0 {
		self := memberChoice{ID: actor.UserID.String(), Email: "You"}
		candidates := append([]memberChoice{self}, members...)
		seen := map[string]bool{}
		for _, candidate := range candidates {
			if seen[candidate.ID] {
				continue
			}
			seen[candidate.ID] = true
			user, parseErr := identity.ParseUserID(candidate.ID)
			if parseErr != nil || !createPlan.Allows(identity.ResourceAttributes{AssignedTo: user}) {
				continue
			}
			principal := identity.Principal{UserID: user, WorkspaceID: workspace}
			readPlan, readErr := h.identity.PlanResourceAccess(r.Context(), principal, workspace, "review_cases:read")
			if errors.Is(readErr, identity.ErrForbidden) {
				continue
			}
			if readErr != nil {
				h.reviewCaseError(w, r, readErr)
				return
			}
			if !readPlan.Allows(identity.ResourceAttributes{AssignedTo: user}) {
				continue
			}
			if _, readErr = h.clientDetail.Get(r.Context(), principal, workspace, client); errors.Is(readErr, identity.ErrForbidden) || errors.Is(readErr, appclients.ErrNotFound) {
				continue
			} else if readErr != nil {
				h.reviewCaseError(w, r, readErr)
				return
			}
			eligible = append(eligible, candidate)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"cases": values, "page": page, "members": members, "eligibleAssignees": eligible, "currentUserId": actor.UserID.String(), "canCreate": createErr == nil})
}

func (h *Handler) reviewCaseGet(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.reviewCaseActor(w, r, false)
	if !ok {
		return
	}
	key, err := appclients.ParseReviewCaseID(r.PathValue("caseId"))
	if err != nil {
		h.reviewCaseError(w, r, appclients.ErrNotFound)
		return
	}
	value, err := h.clientDetail.GetReviewCase(r.Context(), actor, workspace, key)
	if err != nil {
		h.reviewCaseError(w, r, err)
		return
	}
	plan, planErr := h.identity.PlanResourceAccess(r.Context(), actor, workspace, "review_cases:resolve")
	canResolve := planErr == nil && plan.Allows(identity.ResourceAttributes{AssignedTo: value.AssigneeID}) && value.ResolvedAt == ""
	sourcePage := 0
	if value.SourceID != nil {
		sourcePage, err = h.clientDetail.TimelineEntryNewestPage(r.Context(), actor, workspace, value.ClientID, *value.SourceID, 50)
		if err != nil {
			h.reviewCaseError(w, r, err)
			return
		}
	}
	assigneeName := ""
	members, memberErr := h.identity.ListMembers(r.Context(), actor)
	if memberErr != nil && !errors.Is(memberErr, identity.ErrForbidden) {
		h.reviewCaseError(w, r, memberErr)
		return
	}
	for _, member := range members {
		if member.UserID == value.AssigneeID {
			assigneeName = member.Email
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"case": value, "canResolve": canResolve, "sourcePage": sourcePage, "assigneeName": assigneeName, "currentUserId": actor.UserID.String()})
}

type reviewCaseCreateInput struct {
	ClientID   string `json:"clientId"`
	AssigneeID string `json:"assigneeId"`
	SourceID   string `json:"sourceId"`
	Reason     string `json:"reason"`
	NextAction string `json:"nextAction"`
	RequestKey string `json:"requestKey"`
}

func (h *Handler) reviewCaseCreate(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.reviewCaseActor(w, r, true)
	if !ok {
		return
	}
	var input reviewCaseCreateInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	client := appclients.ParseClientIDOrZero(input.ClientID)
	assignee, err := identity.ParseUserID(input.AssigneeID)
	if client == 0 || err != nil {
		h.reviewCaseError(w, r, appclients.ErrInvalidInput)
		return
	}
	var source *appclients.TimelineEntryID
	if input.SourceID != "" {
		id, err := appclients.ParseTimelineEntryID(input.SourceID)
		if err != nil {
			h.reviewCaseError(w, r, appclients.ErrInvalidInput)
			return
		}
		source = &id
	}
	value, err := h.clientDetail.CreateReviewCase(r.Context(), actor, workspace, appclients.ReviewCaseInput{ClientID: client, AssigneeID: assignee, SourceID: source, Reason: input.Reason, NextAction: input.NextAction, RequestKey: input.RequestKey}, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.reviewCaseError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (h *Handler) reviewCaseResolve(w http.ResponseWriter, r *http.Request) {
	actor, workspace, ok := h.reviewCaseActor(w, r, true)
	if !ok {
		return
	}
	key, err := appclients.ParseReviewCaseID(r.PathValue("caseId"))
	if err != nil {
		h.reviewCaseError(w, r, appclients.ErrNotFound)
		return
	}
	var input struct {
		Note       string `json:"note"`
		RequestKey string `json:"requestKey"`
	}
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	value, err := h.clientDetail.ResolveReviewCase(r.Context(), actor, workspace, key, input.RequestKey, input.Note, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.reviewCaseError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}
