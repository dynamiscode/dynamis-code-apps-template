package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"net/http"
	"strconv"
	"strings"
)

// Engagement detail contract (DCS-421): the browser returns only to
// /workspaces/$workspaceId/engagements/$engagementId. Go owns the read via
// GET /_internal/ui/v1/workspaces/{workspaceId}/engagements/{engagementId}/detail
// (activity_page and agreement_page queries; short or numeric engagement id)
// and the session + CSRF mutations POST .../detail/name, .../notes,
// .../stage, .../next-action, .../quote, .../agreement, and .../assignee —
// the /detail segment keeps the 5-segment BFF paths clear of the
// recoverable-workspace mux patterns. The gate mirrors the legacy page:
// engagements:read for the read (403 for a member without it, 404 concealing
// the workspace from a non-member or an engagement outside the caller's
// resource plan); stage names only under engagement_stages:read; member
// identities degrade like the legacy page (the engagement service masks
// assignee/owner/activity identities without members:read); the agreement
// file picker loads only for writers. Every mutation runs through the
// existing engagement service operations, which re-authorize
// engagements:update per engagement in their own transactions. A stale
// notes revision or action version is a 409 and nothing persists. The BFF
// carries no permission rule.

type engagementDetailService interface {
	Get(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, engagementID engagement.ID) (engagement.Engagement, error)
	ListStages(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]engagement.Stage, error)
	ListActivity(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, engagementID engagement.ID, page int) ([]engagement.ActivityEntry, bool, error)
	AuthorizeClientEngagementUpdate(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID, engagementID engagement.ID) error
	SetName(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, engagementID engagement.ID, name string, audit identity.AuditContext) error
	SetNotes(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, engagementID engagement.ID, notes string, revision *string, audit identity.AuditContext) error
	MoveIfStage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, engagementID engagement.ID, stageID, expected engagement.StageID, audit identity.AuditContext) error
	SetNextActionIfVersion(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, engagementID engagement.ID, action engagement.NextAction, expectedVersion int64, audit identity.AuditContext) error
	SetQuote(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, engagementID engagement.ID, quote engagement.Quote, audit identity.AuditContext) error
	SetAgreement(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, engagementID engagement.ID, agreement engagement.Agreement, audit identity.AuditContext) error
	SetAssignee(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, engagementID engagement.ID, assignee identity.UserID, audit identity.AuditContext) error
}

type engagementDetailClients interface {
	Get(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID appclients.ClientID) (appclients.Client, error)
}

type engagementDetailFiles interface {
	ListPage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input appfiles.ListInput) (appfiles.Page, error)
}

// WithEngagementDetail enables the engagement-detail operations backed by
// the engagement service (plus the clients read for the client name and the
// optional files list for the agreement picker). Without the engagement
// service the operations stay unavailable (404), matching the legacy page
// registration.
func WithEngagementDetail(service engagementDetailService, clients engagementDetailClients, files engagementDetailFiles) Option {
	return func(h *Handler) {
		h.engagementDetail = service
		h.engagementDetailClients = clients
		h.engagementDetailFiles = files
	}
}

type engagementDetailNextActionJSON struct {
	Text    string `json:"text"`
	DueDate string `json:"dueDate"`
	OwnerID int64  `json:"ownerId"`
	Version int64  `json:"version"`
}

type engagementDetailQuoteJSON struct {
	Status   string `json:"status"`
	Amount   string `json:"amount"`
	DateSent string `json:"dateSent"`
}

type engagementDetailAgreementJSON struct {
	Recorded bool   `json:"recorded"`
	FileID   string `json:"fileId"`
}

type engagementDetailEngagementJSON struct {
	ID            string                         `json:"id"`
	Name          string                         `json:"name"`
	ClientID      string                         `json:"clientId"`
	ClientName    string                         `json:"clientName"`
	StageID       string                         `json:"stageId"`
	Notes         string                         `json:"notes"`
	NotesRevision string                         `json:"notesRevision"`
	NextAction    engagementDetailNextActionJSON `json:"nextAction"`
	ActionVersion int64                          `json:"actionVersion"`
	Quote         engagementDetailQuoteJSON      `json:"quote"`
	AssigneeID    int64                          `json:"assigneeId"`
	Agreement     engagementDetailAgreementJSON  `json:"agreement"`
}

type engagementDetailStageJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Archived bool   `json:"archived"`
}

type engagementDetailMemberJSON struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

type engagementDetailActivityJSON struct {
	Kind        string `json:"kind"`
	Text        string `json:"text"`
	DueDate     string `json:"dueDate"`
	OwnerName   string `json:"ownerName"`
	Outcome     string `json:"outcome"`
	ActorName   string `json:"actorName"`
	CreatedAt   string `json:"createdAt"`
	FromStageID string `json:"fromStageId"`
	ToStageID   string `json:"toStageId"`
}

type engagementDetailFileJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type engagementDetailContextJSON struct {
	WorkspaceID             int64                          `json:"workspaceId"`
	Locale                  string                         `json:"locale"`
	Engagement              engagementDetailEngagementJSON `json:"engagement"`
	CanUpdate               bool                           `json:"canUpdate"`
	CanReadStages           bool                           `json:"canReadStages"`
	Stages                  []engagementDetailStageJSON    `json:"stages"`
	Members                 []engagementDetailMemberJSON   `json:"members"`
	Activity                []engagementDetailActivityJSON `json:"activity"`
	ActivityPage            int                            `json:"activityPage"`
	ActivityHasMore         bool                           `json:"activityHasMore"`
	AgreementFiles          []engagementDetailFileJSON     `json:"agreementFiles"`
	AgreementFilesAvailable bool                           `json:"agreementFilesAvailable"`
	AgreementFilesPage      int                            `json:"agreementFilesPage"`
	AgreementFilesTotal     int                            `json:"agreementFilesTotal"`
	WorkItemLabelSingular   string                         `json:"workItemLabelSingular,omitempty"`
	WorkItemLabelPlural     string                         `json:"workItemLabelPlural,omitempty"`
}

type engagementDetailResultJSON struct {
	EngagementID string `json:"engagementId"`
	Saved        bool   `json:"saved"`
}

type setEngagementNameInput struct {
	Name string `json:"name"`
}

type setEngagementNotesInput struct {
	Notes    string  `json:"notes"`
	Revision *string `json:"revision"`
}

type moveEngagementDetailInput struct {
	StageID         string `json:"stageId"`
	ExpectedStageID string `json:"expectedStageId"`
}

type setEngagementNextActionInput struct {
	Text    string `json:"text"`
	DueDate string `json:"dueDate"`
	OwnerID int64  `json:"ownerId"`
	Version int64  `json:"version"`
	Clear   bool   `json:"clear"`
}

type setEngagementQuoteInput struct {
	Status   string `json:"status"`
	Amount   string `json:"amount"`
	DateSent string `json:"dateSent"`
}

type setEngagementAgreementInput struct {
	Recorded bool   `json:"recorded"`
	FileID   string `json:"fileId"`
}

type setEngagementAssigneeInput struct {
	AssigneeID int64 `json:"assigneeId"`
}

func engagementDetailID(r *http.Request) engagement.ID {
	raw := strings.TrimSpace(r.PathValue("engagementId"))
	if id := engagement.ParseID(raw); id != 0 {
		return id
	}
	if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
		return engagement.ID(n)
	}
	return 0
}

func (h *Handler) engagementDetailDenied(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) {
	status, code := http.StatusNotFound, "engagement-not-found"
	if h.workspaceExportIsMember(r, session.UserID, workspaceID) {
		status, code = http.StatusForbidden, "engagement-detail-denied"
	}
	writeProblem(w, status, code, "The requested engagement is not available.", requestID(r))
}

func (h *Handler) engagementDetailActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Principal, bool) {
	secret, _ := sessionSecret(r)
	principal, err := h.identity.AuthenticateSessionForWorkspace(r.Context(), secret, workspaceID, permission)
	if err != nil {
		h.engagementDetailDenied(w, r, session, workspaceID)
		return identity.Principal{}, false
	}
	return principal, true
}

func engagementDetailPageParam(w http.ResponseWriter, r *http.Request, key string) (int, bool) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return 1, true
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed < 1 || parsed > 1000000 {
		writeProblem(w, http.StatusBadRequest, "invalid-engagement-detail-query", "The engagement detail selection is invalid.", requestID(r))
		return 0, false
	}
	return parsed, true
}

func (h *Handler) engagementDetailContext(w http.ResponseWriter, r *http.Request) {
	if h.engagementDetail == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.engagementDetailActor(w, r, session, workspaceID, "engagements:read")
	if !ok {
		return
	}
	engagementID := engagementDetailID(r)
	if engagementID == 0 {
		writeProblem(w, http.StatusNotFound, "engagement-not-found", "The requested engagement is not available.", requestID(r))
		return
	}
	activityPage, ok := engagementDetailPageParam(w, r, "activity_page")
	if !ok {
		return
	}
	filePage, ok := engagementDetailPageParam(w, r, "agreement_page")
	if !ok {
		return
	}
	ctx := r.Context()
	item, err := h.engagementDetail.Get(ctx, principal, workspaceID, engagementID)
	if errors.Is(err, engagement.ErrNotFound) || errors.Is(err, identity.ErrForbidden) {
		writeProblem(w, http.StatusNotFound, "engagement-not-found", "The requested engagement is not available.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "engagement-detail-failed", "Unable to load the engagement.", requestID(r))
		return
	}
	profile, err := h.identity.GetUserProfile(ctx, session.UserID)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "engagement-detail-failed", "Unable to load the engagement.", requestID(r))
		return
	}
	result := engagementDetailContextJSON{
		WorkspaceID: int64(workspaceID), Locale: profile.Locale,
		Stages: []engagementDetailStageJSON{}, Members: []engagementDetailMemberJSON{},
		Activity: []engagementDetailActivityJSON{}, ActivityPage: activityPage,
		AgreementFiles: []engagementDetailFileJSON{}, AgreementFilesPage: filePage,
	}
	if labels, labelErr := h.workItemLabels(ctx, principal, workspaceID); labelErr == nil {
		result.WorkItemLabelSingular = labels.Singular
		result.WorkItemLabelPlural = labels.Plural
	} else if !errors.Is(labelErr, identity.ErrForbidden) {
		writeProblem(w, http.StatusInternalServerError, "engagement-detail-failed", "Unable to load the engagement.", requestID(r))
		return
	}
	result.Engagement = engagementDetailEngagementJSON{
		ID: item.ID.String(), Name: item.Name, ClientID: item.ClientID.String(),
		StageID: item.StageID.String(), Notes: item.Notes, NotesRevision: engagement.NotesRevision(item.Notes),
		NextAction: engagementDetailNextActionJSON{
			Text: item.NextAction.Text, DueDate: item.NextAction.DueDate,
			OwnerID: int64(item.NextAction.OwnerID), Version: item.NextAction.Version,
		},
		ActionVersion: item.ActionVersion,
		Quote: engagementDetailQuoteJSON{
			Status: item.Quote.Status, Amount: item.Quote.Amount, DateSent: item.Quote.DateSent,
		},
		AssigneeID: int64(item.AssigneeID),
		Agreement: engagementDetailAgreementJSON{
			Recorded: item.Agreement.Recorded, FileID: item.Agreement.FileID,
		},
	}
	if h.engagementDetailClients != nil {
		if client, clientErr := h.engagementDetailClients.Get(ctx, principal, workspaceID, item.ClientID); clientErr == nil {
			result.Engagement.ClientName = client.DisplayName
		}
	}
	result.CanUpdate = h.engagementDetail.AuthorizeClientEngagementUpdate(ctx, principal, workspaceID, item.ClientID, item.ID) == nil

	// Stages and members degrade like the legacy page: a reader without the
	// matching read permission sees empty lists, never an error.
	stages, stageErr := h.engagementDetail.ListStages(ctx, principal, workspaceID)
	if stageErr != nil && !errors.Is(stageErr, identity.ErrForbidden) {
		writeProblem(w, http.StatusInternalServerError, "engagement-detail-failed", "Unable to load the engagement.", requestID(r))
		return
	}
	if stageErr == nil {
		result.CanReadStages = true
		for _, stage := range stages {
			result.Stages = append(result.Stages, engagementDetailStageJSON{
				ID: stage.ID.String(), Name: stage.Name, Kind: stage.Kind, Archived: stage.Archived,
			})
		}
	}
	memberList, memberErr := h.identity.ListMembers(ctx, principal)
	if memberErr != nil && !errors.Is(memberErr, identity.ErrForbidden) {
		writeProblem(w, http.StatusInternalServerError, "engagement-detail-failed", "Unable to load the engagement.", requestID(r))
		return
	}
	for _, member := range memberList {
		result.Members = append(result.Members, engagementDetailMemberJSON{
			ID: int64(member.UserID), Email: member.Email,
		})
	}

	activity, hasMore, err := h.engagementDetail.ListActivity(ctx, principal, workspaceID, engagementID, activityPage)
	if errors.Is(err, engagement.ErrInvalidInput) {
		writeProblem(w, http.StatusBadRequest, "invalid-engagement-detail-query", "The engagement detail selection is invalid.", requestID(r))
		return
	}
	if errors.Is(err, engagement.ErrNotFound) || errors.Is(err, identity.ErrForbidden) {
		writeProblem(w, http.StatusNotFound, "engagement-not-found", "The requested engagement is not available.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "engagement-detail-failed", "Unable to load the engagement.", requestID(r))
		return
	}
	result.ActivityHasMore = hasMore
	for _, entry := range activity {
		if !result.CanReadStages {
			entry.FromStageID, entry.ToStageID = 0, 0
		}
		result.Activity = append(result.Activity, engagementDetailActivityJSON{
			Kind: entry.Kind, Text: entry.Text, DueDate: entry.DueDate, OwnerName: entry.OwnerName,
			Outcome: entry.Outcome, ActorName: entry.ActorName, CreatedAt: entry.CreatedAt,
			FromStageID: entry.FromStageID.String(), ToStageID: entry.ToStageID.String(),
		})
	}

	if result.CanUpdate && h.engagementDetailFiles != nil {
		page, filesErr := h.engagementDetailFiles.ListPage(ctx, principal, workspaceID, appfiles.ListInput{Limit: 100, Page: filePage, Sort: "original_name"})
		if filesErr == nil && page.Page > max(1, (page.Total+99)/100) {
			page, filesErr = h.engagementDetailFiles.ListPage(ctx, principal, workspaceID, appfiles.ListInput{Limit: 100, Page: max(1, (page.Total+99)/100), Sort: "original_name"})
		}
		if filesErr != nil && !errors.Is(filesErr, identity.ErrForbidden) {
			writeProblem(w, http.StatusInternalServerError, "engagement-detail-failed", "Unable to load the engagement.", requestID(r))
			return
		}
		if filesErr == nil {
			result.AgreementFilesAvailable = true
			result.AgreementFilesPage = page.Page
			result.AgreementFilesTotal = page.Total
			for _, file := range page.Files {
				result.AgreementFiles = append(result.AgreementFiles, engagementDetailFileJSON{ID: file.ID.String(), Name: file.OriginalName})
			}
		}
	}
	writeJSON(w, http.StatusOK, result)
}

func writeEngagementDetailFields(w http.ResponseWriter, r *http.Request, code, detail string, fields map[string]string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	body := map[string]any{
		"type": "urn:dynamis-code:problem:" + code, "title": http.StatusText(http.StatusUnprocessableEntity),
		"status": http.StatusUnprocessableEntity, "detail": detail,
		"instance": "urn:request:" + requestID(r), "code": code, "requestId": requestID(r),
	}
	if fields != nil {
		body["fields"] = fields
	}
	_ = json.NewEncoder(w).Encode(body)
}

func (h *Handler) engagementDetailServiceProblem(w http.ResponseWriter, r *http.Request, err error, field, message string) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "engagement-detail-denied", "The requested engagement action is not available.", requestID(r))
	case errors.Is(err, engagement.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "engagement-not-found", "The requested engagement is not available.", requestID(r))
	case errors.Is(err, engagement.ErrInvalidInput):
		writeEngagementDetailFields(w, r, "engagement-invalid", "Check the highlighted fields, then try again.", map[string]string{field: message})
	default:
		writeProblem(w, http.StatusInternalServerError, "engagement-detail-failed", "Unable to save the engagement.", requestID(r))
	}
}

func (h *Handler) engagementDetailMutation(w http.ResponseWriter, r *http.Request) (identity.Principal, identity.WorkspaceID, engagement.ID, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, 0, 0, false
	}
	workspaceID, ok := txnWorkspaceID(w, r)
	if !ok {
		return identity.Principal{}, 0, 0, false
	}
	if !h.accountCSRF(w, r, session) {
		return identity.Principal{}, 0, 0, false
	}
	engagementID := engagementDetailID(r)
	if engagementID == 0 {
		writeProblem(w, http.StatusNotFound, "engagement-not-found", "The requested engagement is not available.", requestID(r))
		return identity.Principal{}, 0, 0, false
	}
	principal, ok := h.engagementDetailActor(w, r, session, workspaceID, "engagements:update")
	if !ok {
		return identity.Principal{}, 0, 0, false
	}
	item, err := h.engagementDetail.Get(r.Context(), principal, workspaceID, engagementID)
	if err != nil {
		h.engagementDetailServiceProblem(w, r, err, "", "")
		return identity.Principal{}, 0, 0, false
	}
	if err := h.engagementDetail.AuthorizeClientEngagementUpdate(r.Context(), principal, workspaceID, item.ClientID, engagementID); err != nil {
		h.engagementDetailServiceProblem(w, r, err, "", "")
		return identity.Principal{}, 0, 0, false
	}
	return principal, workspaceID, engagementID, true
}

func decodeEngagementDetailBody(w http.ResponseWriter, r *http.Request, input any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return false
	}
	return true
}

func engagementDetailAudit(r *http.Request) identity.AuditContext {
	return identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
}

func (h *Handler) engagementDetailSaved(w http.ResponseWriter, r *http.Request, engagementID engagement.ID) {
	writeJSON(w, http.StatusOK, engagementDetailResultJSON{EngagementID: engagementID.String(), Saved: true})
}

func (h *Handler) setEngagementDetailName(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, engagementID, ok := h.engagementDetailMutation(w, r)
	if !ok {
		return
	}
	var input setEngagementNameInput
	if !decodeEngagementDetailBody(w, r, &input) {
		return
	}
	err := h.engagementDetail.SetName(r.Context(), principal, workspaceID, engagementID, input.Name, engagementDetailAudit(r))
	if err != nil {
		h.engagementDetailServiceProblem(w, r, err, "name", "Enter a valid name of up to 200 characters.")
		return
	}
	h.engagementDetailSaved(w, r, engagementID)
}

func (h *Handler) setEngagementDetailNotes(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, engagementID, ok := h.engagementDetailMutation(w, r)
	if !ok {
		return
	}
	var input setEngagementNotesInput
	if !decodeEngagementDetailBody(w, r, &input) {
		return
	}
	if input.Revision == nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The notes revision is required.", requestID(r))
		return
	}
	err := h.engagementDetail.SetNotes(r.Context(), principal, workspaceID, engagementID, input.Notes, input.Revision, engagementDetailAudit(r))
	if errors.Is(err, engagement.ErrNotesConflict) {
		writeProblem(w, http.StatusConflict, "engagement-notes-conflict", "These notes changed. Review the current notes and your draft before retrying.", requestID(r))
		return
	}
	if err != nil {
		h.engagementDetailServiceProblem(w, r, err, "notes", "Notes must be valid text of at most 5,000 characters.")
		return
	}
	h.engagementDetailSaved(w, r, engagementID)
}

func (h *Handler) moveEngagementDetail(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, engagementID, ok := h.engagementDetailMutation(w, r)
	if !ok {
		return
	}
	var input moveEngagementDetailInput
	if !decodeEngagementDetailBody(w, r, &input) {
		return
	}
	targetID := engagement.ParseStageID(input.StageID)
	writeStageInvalid := func() {
		writeEngagementDetailFields(w, r, "engagement-invalid", "Check the highlighted fields, then try again.", map[string]string{"stageId": "Select an available stage."})
	}
	if targetID <= 0 {
		writeStageInvalid()
		return
	}
	err := h.engagementDetail.MoveIfStage(r.Context(), principal, workspaceID, engagementID, targetID, engagement.ParseStageID(input.ExpectedStageID), engagementDetailAudit(r))
	if errors.Is(err, engagement.ErrStaleStage) {
		writeProblem(w, http.StatusConflict, "engagement-stage-conflict", "This engagement has already moved. Review the current stage and try again.", requestID(r))
		return
	}
	if err != nil {
		h.engagementDetailServiceProblem(w, r, err, "stageId", "Select an available stage.")
		return
	}
	h.engagementDetailSaved(w, r, engagementID)
}

func (h *Handler) setEngagementDetailNextAction(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, engagementID, ok := h.engagementDetailMutation(w, r)
	if !ok {
		return
	}
	var input setEngagementNextActionInput
	if !decodeEngagementDetailBody(w, r, &input) {
		return
	}
	if input.Version < 0 || input.OwnerID < 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	action := engagement.NextAction{Text: input.Text, DueDate: input.DueDate, OwnerID: identity.UserID(input.OwnerID)}
	if input.Clear {
		action = engagement.NextAction{}
	}
	textInvalid, dateInvalid, _ := engagement.InvalidNextActionFields(action)
	fields := map[string]string{}
	if textInvalid {
		fields["text"] = "Enter an action of up to 5,000 characters when an owner or due date is set."
	}
	if dateInvalid {
		fields["dueDate"] = "Enter a valid date in YYYY-MM-DD format."
	}
	if len(fields) > 0 {
		writeEngagementDetailFields(w, r, "engagement-invalid", "Check the highlighted fields, then try again.", fields)
		return
	}
	err := h.engagementDetail.SetNextActionIfVersion(r.Context(), principal, workspaceID, engagementID, action, input.Version, engagementDetailAudit(r))
	if errors.Is(err, engagement.ErrStaleNextAction) {
		writeProblem(w, http.StatusConflict, "engagement-action-conflict", "This action changed. Review the current action and your draft before retrying.", requestID(r))
		return
	}
	if err != nil {
		h.engagementDetailServiceProblem(w, r, err, "ownerId", "Select a valid workspace member as owner.")
		return
	}
	h.engagementDetailSaved(w, r, engagementID)
}

func (h *Handler) setEngagementDetailQuote(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, engagementID, ok := h.engagementDetailMutation(w, r)
	if !ok {
		return
	}
	var input setEngagementQuoteInput
	if !decodeEngagementDetailBody(w, r, &input) {
		return
	}
	quote := engagement.Quote{Status: input.Status, Amount: input.Amount, DateSent: input.DateSent}
	statusInvalid, amountInvalid, dateInvalid := engagement.InvalidQuoteFields(quote)
	fields := map[string]string{}
	if statusInvalid {
		fields["status"] = "Select a valid quote status."
	}
	if amountInvalid {
		fields["amount"] = "Enter a non-negative amount with up to 12 digits and two decimal places."
	}
	if dateInvalid {
		fields["dateSent"] = "Enter a valid date in YYYY-MM-DD format."
	}
	if len(fields) > 0 {
		writeEngagementDetailFields(w, r, "engagement-invalid", "Check the highlighted fields, then try again.", fields)
		return
	}
	err := h.engagementDetail.SetQuote(r.Context(), principal, workspaceID, engagementID, quote, engagementDetailAudit(r))
	if err != nil {
		h.engagementDetailServiceProblem(w, r, err, "status", "Select a valid quote status.")
		return
	}
	h.engagementDetailSaved(w, r, engagementID)
}

func (h *Handler) setEngagementDetailAgreement(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, engagementID, ok := h.engagementDetailMutation(w, r)
	if !ok {
		return
	}
	var input setEngagementAgreementInput
	if !decodeEngagementDetailBody(w, r, &input) {
		return
	}
	err := h.engagementDetail.SetAgreement(r.Context(), principal, workspaceID, engagementID, engagement.Agreement{Recorded: input.Recorded, FileID: input.FileID}, engagementDetailAudit(r))
	if errors.Is(err, engagement.ErrFilesUnavailable) {
		writeEngagementDetailFields(w, r, "engagement-invalid", "Check the highlighted fields, then try again.", map[string]string{"fileId": "Enter a valid file ID for this workspace."})
		return
	}
	if err != nil {
		h.engagementDetailServiceProblem(w, r, err, "fileId", "Enter a valid file ID for this workspace.")
		return
	}
	h.engagementDetailSaved(w, r, engagementID)
}

func (h *Handler) setEngagementDetailAssignee(w http.ResponseWriter, r *http.Request) {
	principal, workspaceID, engagementID, ok := h.engagementDetailMutation(w, r)
	if !ok {
		return
	}
	var input setEngagementAssigneeInput
	if !decodeEngagementDetailBody(w, r, &input) {
		return
	}
	if input.AssigneeID < 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	err := h.engagementDetail.SetAssignee(r.Context(), principal, workspaceID, engagementID, identity.UserID(input.AssigneeID), engagementDetailAudit(r))
	if err != nil {
		h.engagementDetailServiceProblem(w, r, err, "assigneeId", "Select a valid workspace member.")
		return
	}
	h.engagementDetailSaved(w, r, engagementID)
}
