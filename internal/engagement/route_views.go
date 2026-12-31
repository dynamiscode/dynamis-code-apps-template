package engagement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type engagementSavedResult struct {
	EngagementID string `json:"engagementId"`
	Saved        bool   `json:"saved"`
}

type engagementStageSavedResult struct {
	Stage *stageView `json:"stage"`
	Saved bool       `json:"saved"`
}

type engagementStageReorderResult struct {
	Saved                bool       `json:"saved"`
	ConfirmationRequired bool       `json:"confirmationRequired"`
	Stage                *stageView `json:"stage"`
	NewKind              string     `json:"newKind"`
	Count                int        `json:"count"`
	BeforeID             string     `json:"beforeId"`
}

type engagementStageLabelResult struct {
	Saved bool   `json:"saved"`
	Label string `json:"label"`
}

type engagementStageBatchResult struct {
	Saved  bool        `json:"saved"`
	Stages []stageView `json:"stages"`
}

type engagementStageCountResult struct {
	Count int `json:"count"`
}

type engagementLabelResult struct {
	Label string `json:"label"`
}

type engagementDueActionSavedResult struct {
	EngagementID string `json:"engagementId"`
	Operation    string `json:"operation"`
	Saved        bool   `json:"saved"`
}

type engagementDueRecoveryResult struct {
	EngagementID string `json:"engagementId"`
	Name         string `json:"name"`
	ActionText   string `json:"actionText"`
	DueDate      string `json:"dueDate"`
	Version      int64  `json:"version"`
}

type engagementBulkMoveUIResult struct {
	Moved   int    `json:"moved"`
	StageID string `json:"stageId"`
}

type engagementCreateResultView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ClientID string `json:"clientId"`
	StageID  string `json:"stageId"`
	Notes    string `json:"notes"`
}

type engagementCreateUIResult struct {
	Engagement engagementCreateResultView `json:"engagement"`
}

type engagementCreateAPIResult struct {
	Engagement
}

func (r engagementCreateAPIResult) HTTPStatusCode() int {
	if r.ID == 0 {
		return http.StatusNoContent
	}
	return http.StatusCreated
}

type engagementStageCreateAPIResult struct {
	Stage
}

func (r engagementStageCreateAPIResult) HTTPStatusCode() int {
	if r.ID == 0 {
		return http.StatusNoContent
	}
	return http.StatusCreated
}

type engagementListUIItem struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ClientID   string `json:"clientId"`
	ClientName string `json:"clientName"`
	StageID    string `json:"stageId"`
	AssigneeID string `json:"assigneeId"`
	CanUpdate  bool   `json:"canUpdate"`
}

type engagementMemberView struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type engagementDetailMemberView struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

type engagementStageContextView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Archived bool   `json:"archived"`
	Count    *int   `json:"count"`
}

type engagementListUIView struct {
	WorkspaceID           int64                   `json:"workspaceId"`
	Locale                string                  `json:"locale"`
	Engagements           []engagementListUIItem  `json:"engagements"`
	Total                 int                     `json:"total"`
	TotalAll              int                     `json:"totalAll"`
	Page                  int                     `json:"page"`
	Limit                 int                     `json:"limit"`
	Stages                []stageView             `json:"stages"`
	Members               []engagementMemberView  `json:"members"`
	Facets                map[string][]FacetCount `json:"facets"`
	CanCreate             bool                    `json:"canCreate"`
	CanReadStages         bool                    `json:"canReadStages"`
	Selectable            bool                    `json:"selectable"`
	CanManageLabel        bool                    `json:"canManageLabel,omitempty"`
	WorkItemLabelSingular string                  `json:"workItemLabelSingular,omitempty"`
	WorkItemLabelPlural   string                  `json:"workItemLabelPlural,omitempty"`
}

type engagementStagesUIView struct {
	WorkspaceID    int64                        `json:"workspaceId"`
	Label          string                       `json:"label"`
	LabelPlural    string                       `json:"labelPlural,omitempty"`
	CanCreate      bool                         `json:"canCreate"`
	CanUpdate      bool                         `json:"canUpdate"`
	CanArchive     bool                         `json:"canArchive"`
	CanManageLabel bool                         `json:"canManageLabel"`
	Stages         []engagementStageContextView `json:"stages"`
	Snapshot       string                       `json:"snapshot"`
}

type engagementDetailNextActionView struct {
	Text    string `json:"text"`
	DueDate string `json:"dueDate"`
	OwnerID int64  `json:"ownerId"`
	Version int64  `json:"version"`
}

type engagementDetailQuoteView struct {
	Status   string `json:"status"`
	Amount   string `json:"amount"`
	DateSent string `json:"dateSent"`
}

type engagementDetailAgreementView struct {
	Recorded bool   `json:"recorded"`
	FileID   string `json:"fileId"`
}

type engagementDetailEngagementView struct {
	ID            string                         `json:"id"`
	Name          string                         `json:"name"`
	ClientID      string                         `json:"clientId"`
	ClientName    string                         `json:"clientName"`
	StageID       string                         `json:"stageId"`
	Notes         string                         `json:"notes"`
	NotesRevision string                         `json:"notesRevision"`
	NextAction    engagementDetailNextActionView `json:"nextAction"`
	ActionVersion int64                          `json:"actionVersion"`
	Quote         engagementDetailQuoteView      `json:"quote"`
	AssigneeID    int64                          `json:"assigneeId"`
	Agreement     engagementDetailAgreementView  `json:"agreement"`
}

type engagementDetailActivityView struct {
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

type AgreementFileOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type AgreementFilePage struct {
	Files []AgreementFileOption
	Page  int
	Total int
}

type engagementDetailUIView struct {
	WorkspaceID             int64                          `json:"workspaceId"`
	Locale                  string                         `json:"locale"`
	Engagement              engagementDetailEngagementView `json:"engagement"`
	CanUpdate               bool                           `json:"canUpdate"`
	CanReadStages           bool                           `json:"canReadStages"`
	Stages                  []stageView                    `json:"stages"`
	Members                 []engagementDetailMemberView   `json:"members"`
	Activity                []engagementDetailActivityView `json:"activity"`
	ActivityPage            int                            `json:"activityPage"`
	ActivityHasMore         bool                           `json:"activityHasMore"`
	AgreementFiles          []AgreementFileOption          `json:"agreementFiles"`
	AgreementFilesAvailable bool                           `json:"agreementFilesAvailable"`
	AgreementFilesPage      int                            `json:"agreementFilesPage"`
	AgreementFilesTotal     int                            `json:"agreementFilesTotal"`
	WorkItemLabelSingular   string                         `json:"workItemLabelSingular,omitempty"`
	WorkItemLabelPlural     string                         `json:"workItemLabelPlural,omitempty"`
}

type engagementDueActionEntryView struct {
	ClientID       string `json:"clientId"`
	ClientName     string `json:"clientName"`
	EngagementID   string `json:"engagementId"`
	EngagementName string `json:"engagementName"`
	StageID        string `json:"stageId"`
	StageName      string `json:"stageName"`
	ActionText     string `json:"actionText"`
	DueDate        string `json:"dueDate"`
	OwnerID        string `json:"ownerId"`
	OwnerEmail     string `json:"ownerEmail"`
	Version        int64  `json:"version"`
	HistoryID      int64  `json:"historyId"`
	CompletedAt    string `json:"completedAt"`
	CanUpdate      bool   `json:"canUpdate"`
}

type engagementQueueItemView struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Href  string `json:"href"`
}

type engagementDueActionsUIView struct {
	WorkspaceID           int64                          `json:"workspaceId"`
	Filter                string                         `json:"filter"`
	Owner                 string                         `json:"owner"`
	Page                  int                            `json:"page"`
	HasMore               bool                           `json:"hasMore"`
	Entries               []engagementDueActionEntryView `json:"entries"`
	Members               []engagementMemberView         `json:"members"`
	ReviewCases           []engagementQueueItemView      `json:"reviewCases"`
	Bookings              []engagementQueueItemView      `json:"bookings"`
	WorkItemLabelSingular string                         `json:"workItemLabelSingular,omitempty"`
	WorkItemLabelPlural   string                         `json:"workItemLabelPlural,omitempty"`
}

type engagementBoardStageView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Archived bool   `json:"archived"`
}

type engagementBoardItemView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ClientID   string `json:"clientId"`
	ClientName string `json:"clientName"`
	StageID    string `json:"stageId"`
	CanUpdate  bool   `json:"canUpdate"`
}

type engagementBoardColumnView struct {
	Stage       engagementBoardStageView  `json:"stage"`
	Engagements []engagementBoardItemView `json:"engagements"`
	Total       int                       `json:"total"`
}

type engagementBoardUIView struct {
	WorkspaceID           int64                       `json:"workspaceId"`
	Kind                  string                      `json:"kind"`
	Columns               []engagementBoardColumnView `json:"columns"`
	MoveTargets           []engagementBoardStageView  `json:"moveTargets"`
	WorkItemLabelSingular string                      `json:"workItemLabelSingular,omitempty"`
	WorkItemLabelPlural   string                      `json:"workItemLabelPlural,omitempty"`
}

type engagementBoardMoveResult struct {
	EngagementID string `json:"engagementId"`
	StageID      string `json:"stageId"`
	Saved        bool   `json:"saved"`
}

// engagementStageProblem carries the legacy private-UI stage problem
// contract; the root private-UI adapter reads it structurally. The public
// API adapter keeps mapping the wrapped sentinel itself.
type engagementStageProblem struct {
	status int
	code   string
	detail string
	cause  error
}

func (e engagementStageProblem) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return e.code + ": " + e.detail
}

func (e engagementStageProblem) Unwrap() error { return e.cause }

func (e engagementStageProblem) HTTPProblem() (int, string, string) {
	return e.status, e.code, e.detail
}

// engagementStageReorderError restores the legacy uiapi stage codes the
// settings UI keys its stale/invalid handling on. Without them the kernel
// adapter surfaces a stale snapshot as a generic 500 and the UI never
// refetches the fresh stage list.
func engagementStageReorderError(surface usecases.Surface, err error) error {
	if err == nil {
		return nil
	}
	if surface == usecases.SurfacePrivateUI {
		switch {
		case errors.Is(err, ErrStaleStages):
			return engagementStageProblem{status: http.StatusConflict, code: "engagement-stages-stale", detail: "Stages or the number of affected engagements changed. Review the current stages and try again.", cause: err}
		case errors.Is(err, ErrConfirmationRequired):
			return engagementStageProblem{status: http.StatusUnprocessableEntity, code: "invalid-stage-move", detail: "This stage move is not valid. Review the stages and try again.", cause: err}
		}
	}
	return engagementContractError(surface, err)
}

func engagementDueActionError(surface usecases.Surface, err error) error {
	if surface == usecases.SurfacePrivateUI && err != nil {
		switch {
		case errors.Is(err, ErrStaleNextAction):
			return engagementStageProblem{status: http.StatusConflict, code: "due-actions-stale", detail: "This action has changed or is no longer available. Review the current queue and try again.", cause: err}
		case errors.Is(err, ErrInvalidInput):
			return engagementStageProblem{status: http.StatusUnprocessableEntity, code: "due-actions-invalid-date", detail: "Enter a valid due date.", cause: err}
		case errors.Is(err, identity.ErrForbidden):
			return engagementStageProblem{status: http.StatusForbidden, code: "due-actions-denied", detail: "The requested due-action queue action is not available.", cause: err}
		case errors.Is(err, ErrNotFound):
			return engagementStageProblem{status: http.StatusNotFound, code: "due-actions-not-found", detail: "The requested action is not available.", cause: err}
		}
	}
	return engagementContractError(surface, err)
}

func engagementContractError(surface usecases.Surface, err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, ErrNotFound):
		if surface == usecases.SurfacePrivateUI {
			return fmt.Errorf("%w: %v", usecases.ErrNotExposed, err)
		}
		return fmt.Errorf("%w: %v", identity.ErrNotFound, err)
	case errors.Is(err, identity.ErrForbidden):
		return fmt.Errorf("%w: %v", identity.ErrForbidden, err)
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrInvalidName), errors.Is(err, ErrInvalidStage),
		errors.Is(err, ErrInvalidNotes), errors.Is(err, ErrNoOpenStage), errors.Is(err, ErrFilesUnavailable):
		return fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	default:
		return err
	}
}

func (s *Service) canAuthorize(ctx context.Context, userID identity.UserID, workspaceID identity.WorkspaceID, permission identity.Permission) bool {
	if userID == 0 {
		return false
	}
	_, err := s.auth.Authorize(ctx, userID, workspaceID, permission)
	return err == nil
}

func (s *Service) canPlanEmpty(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, permission identity.Permission) bool {
	plan, err := s.auth.PlanResourceAccess(ctx, actor, workspaceID, permission)
	return err == nil && plan.Allows(identity.ResourceAttributes{})
}

func (s *Service) hasPlan(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, permission identity.Permission) bool {
	_, err := s.auth.PlanResourceAccess(ctx, actor, workspaceID, permission)
	return err == nil
}

func (s *Service) degradedLabels(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (Labels, error) {
	labels, err := s.Labels(ctx, actor, workspaceID)
	if errors.Is(err, identity.ErrForbidden) {
		return Labels{}, nil
	}
	return labels, err
}

func (s *Service) engagementListUIView(ctx context.Context, ex usecases.Execution, input engagementListInput) (engagementListUIView, error) {
	values, err := url.ParseQuery(input.Query)
	if err != nil {
		return engagementListUIView{}, fmt.Errorf("%w: query is invalid", usecases.ErrInvalidInput)
	}
	overlay := func(key, value string) {
		if value != "" {
			values.Set(key, value)
		}
	}
	overlay("q", input.Search)
	overlay("stage", input.StageID)
	overlay("assignee", input.AssigneeID)
	overlay("sort", input.Sort)
	overlay("direction", input.Direction)
	if input.Page != 0 {
		values.Set("page", strconv.Itoa(input.Page))
	}
	parsed, err := ParseListQuery(values)
	if err != nil {
		return engagementListUIView{}, fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	}
	parsed.Limit = 25
	page, err := s.List(ctx, ex.Actor, ex.WorkspaceID, parsed)
	if err != nil {
		return engagementListUIView{}, engagementContractError(usecases.SurfacePrivateUI, err)
	}
	var locale string
	if profile, profileErr := s.auth.GetUserProfile(ctx, ex.Actor.UserID); profileErr == nil {
		locale = profile.Locale
	}
	totalAll := page.Total
	filtered := strings.TrimSpace(parsed.Search) != "" || parsed.StageID != 0 || parsed.AssigneeID != nil
	if page.Total == 0 && filtered {
		all, allErr := s.List(ctx, ex.Actor, ex.WorkspaceID, ListInput{Page: 1, Limit: 1, Sort: parsed.Sort, Direction: parsed.Direction})
		if allErr != nil {
			return engagementListUIView{}, engagementContractError(usecases.SurfacePrivateUI, allErr)
		}
		totalAll = all.Total
	}
	stageList, err := s.ListStages(ctx, ex.Actor, ex.WorkspaceID)
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		return engagementListUIView{}, err
	}
	memberList, err := s.auth.ListMembers(ctx, ex.Actor)
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		return engagementListUIView{}, err
	}
	labels, err := s.degradedLabels(ctx, ex.Actor, ex.WorkspaceID)
	if err != nil {
		return engagementListUIView{}, err
	}
	result := engagementListUIView{
		WorkspaceID: int64(ex.WorkspaceID), Locale: locale,
		Engagements: []engagementListUIItem{}, Total: page.Total, TotalAll: totalAll,
		Page: parsed.Page, Limit: 25, Stages: []stageView{}, Members: []engagementMemberView{},
		Facets: map[string][]FacetCount{}, CanCreate: s.canPlanEmpty(ctx, ex.Actor, ex.WorkspaceID, "engagements:create"),
		CanReadStages:         s.hasPlan(ctx, ex.Actor, ex.WorkspaceID, "engagement_stages:read"),
		CanManageLabel:        s.canAuthorize(ctx, ex.Actor.UserID, ex.WorkspaceID, identity.WorkspaceUpdate),
		WorkItemLabelSingular: labels.Singular, WorkItemLabelPlural: labels.Plural,
	}
	for _, stage := range stageList {
		result.Stages = append(result.Stages, stageView{ID: stage.ID.String(), Name: stage.Name, Kind: stage.Kind, Archived: stage.Archived})
	}
	for _, member := range memberList {
		result.Members = append(result.Members, engagementMemberView{ID: member.UserID.String(), Email: member.Email})
	}
	for dimension, entries := range page.Facets {
		copied := make([]FacetCount, len(entries))
		copy(copied, entries)
		result.Facets[dimension] = copied
	}
	if s.hasPlan(ctx, ex.Actor, ex.WorkspaceID, "engagements:update") {
		for _, stage := range stageList {
			if !stage.Archived {
				result.Selectable = true
				break
			}
		}
	}
	for _, item := range page.Engagements {
		assignee := ""
		if item.AssigneeID != 0 {
			assignee = item.AssigneeID.String()
		}
		result.Engagements = append(result.Engagements, engagementListUIItem{
			ID: item.ID.String(), Name: item.Name, ClientID: item.ClientID.String(),
			ClientName: item.ClientName, StageID: item.StageID.String(), AssigneeID: assignee,
			CanUpdate: s.AuthorizeClientEngagementUpdate(ctx, ex.Actor, ex.WorkspaceID, item.ClientID, item.ID) == nil,
		})
	}
	return result, nil
}

func engagementStagesUIViewOf(s *Service, ctx context.Context, ex usecases.Execution) (engagementStagesUIView, error) {
	stages, err := s.ListStages(ctx, ex.Actor, ex.WorkspaceID)
	if err != nil {
		return engagementStagesUIView{}, engagementContractError(usecases.SurfacePrivateUI, err)
	}
	snapshotBytes, err := json.Marshal(stages)
	if err != nil {
		return engagementStagesUIView{}, err
	}
	labels, err := s.degradedLabels(ctx, ex.Actor, ex.WorkspaceID)
	if err != nil {
		return engagementStagesUIView{}, err
	}
	counts, err := s.StageEngagementCounts(ctx, ex.Actor, ex.WorkspaceID)
	if err != nil {
		return engagementStagesUIView{}, err
	}
	items := make([]engagementStageContextView, 0, len(stages))
	for _, stage := range stages {
		count := counts[stage.ID]
		items = append(items, engagementStageContextView{
			ID: stage.ID.String(), Name: stage.Name, Kind: stage.Kind, Archived: stage.Archived, Count: &count,
		})
	}
	return engagementStagesUIView{
		WorkspaceID: int64(ex.WorkspaceID), Label: labels.Singular, LabelPlural: labels.Plural,
		CanCreate:      s.canAuthorize(ctx, ex.Actor.UserID, ex.WorkspaceID, "engagement_stages:create"),
		CanUpdate:      s.canAuthorize(ctx, ex.Actor.UserID, ex.WorkspaceID, "engagement_stages:update"),
		CanArchive:     s.canAuthorize(ctx, ex.Actor.UserID, ex.WorkspaceID, "engagement_stages:archive"),
		CanManageLabel: s.canAuthorize(ctx, ex.Actor.UserID, ex.WorkspaceID, identity.WorkspaceUpdate),
		Stages:         items, Snapshot: string(snapshotBytes),
	}, nil
}

func (s *Service) engagementDetailUIView(ctx context.Context, ex usecases.Execution, input engagementGetInput) (engagementDetailUIView, error) {
	engagementID := ParseID(input.EngagementID)
	item, err := s.Get(ctx, ex.Actor, ex.WorkspaceID, engagementID)
	if err != nil {
		return engagementDetailUIView{}, engagementContractError(usecases.SurfacePrivateUI, err)
	}
	profile, err := s.auth.GetUserProfile(ctx, ex.Actor.UserID)
	if err != nil {
		return engagementDetailUIView{}, err
	}
	labels, err := s.degradedLabels(ctx, ex.Actor, ex.WorkspaceID)
	if err != nil {
		return engagementDetailUIView{}, err
	}
	activityPage := input.ActivityPage
	if activityPage == 0 {
		activityPage = 1
	}
	agreementPage := input.AgreementPage
	if agreementPage == 0 {
		agreementPage = 1
	}
	result := engagementDetailUIView{
		WorkspaceID: int64(ex.WorkspaceID), Locale: profile.Locale,
		Engagement: engagementDetailEngagementView{
			ID: item.ID.String(), Name: item.Name, ClientID: item.ClientID.String(),
			StageID: item.StageID.String(), Notes: item.Notes, NotesRevision: NotesRevision(item.Notes),
			NextAction: engagementDetailNextActionView{
				Text: item.NextAction.Text, DueDate: item.NextAction.DueDate,
				OwnerID: int64(item.NextAction.OwnerID), Version: item.NextAction.Version,
			},
			ActionVersion: item.ActionVersion,
			Quote:         engagementDetailQuoteView{Status: item.Quote.Status, Amount: item.Quote.Amount, DateSent: item.Quote.DateSent},
			AssigneeID:    int64(item.AssigneeID),
			Agreement:     engagementDetailAgreementView{Recorded: item.Agreement.Recorded, FileID: item.Agreement.FileID},
		},
		CanUpdate:               s.AuthorizeClientEngagementUpdate(ctx, ex.Actor, ex.WorkspaceID, item.ClientID, item.ID) == nil,
		Stages:                  []stageView{},
		Members:                 []engagementDetailMemberView{},
		Activity:                []engagementDetailActivityView{},
		ActivityPage:            activityPage,
		AgreementFiles:          []AgreementFileOption{},
		AgreementFilesAvailable: false,
		AgreementFilesPage:      agreementPage,
		WorkItemLabelSingular:   labels.Singular,
		WorkItemLabelPlural:     labels.Plural,
	}
	if client, clientErr := clients.NewService(s.db, s.driver, s.auth, 0).Get(ctx, ex.Actor, ex.WorkspaceID, item.ClientID); clientErr == nil {
		result.Engagement.ClientName = client.DisplayName
	}
	stages, stageErr := s.ListStages(ctx, ex.Actor, ex.WorkspaceID)
	if stageErr != nil && !errors.Is(stageErr, identity.ErrForbidden) {
		return engagementDetailUIView{}, stageErr
	}
	if stageErr == nil {
		result.CanReadStages = true
		for _, stage := range stages {
			result.Stages = append(result.Stages, stageView{ID: stage.ID.String(), Name: stage.Name, Kind: stage.Kind, Archived: stage.Archived})
		}
	}
	memberList, memberErr := s.auth.ListMembers(ctx, ex.Actor)
	if memberErr != nil && !errors.Is(memberErr, identity.ErrForbidden) {
		return engagementDetailUIView{}, memberErr
	}
	for _, member := range memberList {
		result.Members = append(result.Members, engagementDetailMemberView{ID: int64(member.UserID), Email: member.Email})
	}
	if result.CanUpdate && s.agreementFileList != nil {
		page, listErr := s.agreementFileList(ctx, ex.Actor, ex.WorkspaceID, agreementPage)
		if listErr != nil && !errors.Is(listErr, identity.ErrForbidden) {
			return engagementDetailUIView{}, listErr
		}
		if listErr == nil {
			result.AgreementFilesAvailable = true
			result.AgreementFiles = page.Files
			result.AgreementFilesPage = page.Page
			result.AgreementFilesTotal = page.Total
		}
	}
	activity, hasMore, err := s.ListActivity(ctx, ex.Actor, ex.WorkspaceID, engagementID, activityPage)
	if err != nil {
		return engagementDetailUIView{}, engagementContractError(usecases.SurfacePrivateUI, err)
	}
	result.ActivityHasMore = hasMore
	for _, entry := range activity {
		fromStage, toStage := entry.FromStageID, entry.ToStageID
		if !result.CanReadStages {
			fromStage, toStage = 0, 0
		}
		result.Activity = append(result.Activity, engagementDetailActivityView{
			Kind: entry.Kind, Text: entry.Text, DueDate: entry.DueDate, OwnerName: entry.OwnerName,
			Outcome: entry.Outcome, ActorName: entry.ActorName, CreatedAt: entry.CreatedAt,
			FromStageID: fromStage.String(), ToStageID: toStage.String(),
		})
	}
	return result, nil
}

func (s *Service) engagementDueActionsUIView(ctx context.Context, ex usecases.Execution, input engagementDueInput) (engagementDueActionsUIView, error) {
	filter := ActionQueueFilter(input.Filter)
	switch filter {
	case ActionQueueUrgent, ActionQueueOverdue, ActionQueueToday,
		ActionQueueUpcoming, ActionQueueUndated, ActionQueueCompleted:
	default:
		return engagementDueActionsUIView{}, fmt.Errorf("%w: filter is invalid", usecases.ErrInvalidInput)
	}
	pageNumber := input.Page
	if pageNumber == 0 {
		pageNumber = 1
	}
	if pageNumber < 1 || pageNumber > 1000000 {
		return engagementDueActionsUIView{}, fmt.Errorf("%w: page is invalid", usecases.ErrInvalidInput)
	}
	options := ActionQueueOptions{Filter: filter, Page: pageNumber, Limit: 20}
	if input.Owner != "" {
		var owner identity.UserID
		if input.Owner != "unassigned" {
			parsed, err := identity.ParseUserID(input.Owner)
			if err != nil || parsed == 0 {
				return engagementDueActionsUIView{}, fmt.Errorf("%w: owner is invalid", usecases.ErrInvalidInput)
			}
			owner = parsed
		}
		options.OwnerID = &owner
	}
	page, err := s.ListActionQueue(ctx, ex.Actor, ex.WorkspaceID, options)
	if err != nil {
		return engagementDueActionsUIView{}, engagementContractError(usecases.SurfacePrivateUI, err)
	}
	stages, stageErr := s.ListStages(ctx, ex.Actor, ex.WorkspaceID)
	if stageErr != nil && !errors.Is(stageErr, identity.ErrForbidden) {
		return engagementDueActionsUIView{}, stageErr
	}
	stageNames := map[StageID]string{}
	for _, stage := range stages {
		stageNames[stage.ID] = stage.Name
	}
	memberList, memberErr := s.auth.ListMembers(ctx, ex.Actor)
	if memberErr != nil && !errors.Is(memberErr, identity.ErrForbidden) {
		return engagementDueActionsUIView{}, memberErr
	}
	labels, err := s.degradedLabels(ctx, ex.Actor, ex.WorkspaceID)
	if err != nil {
		return engagementDueActionsUIView{}, err
	}
	result := engagementDueActionsUIView{
		WorkspaceID: int64(ex.WorkspaceID), Filter: string(filter), Owner: input.Owner,
		Page: pageNumber, HasMore: page.HasMore,
		Entries: []engagementDueActionEntryView{}, Members: []engagementMemberView{},
		WorkItemLabelSingular: labels.Singular, WorkItemLabelPlural: labels.Plural,
	}
	base := "/workspaces/" + strconv.FormatInt(int64(ex.WorkspaceID), 10)
	clientService := clients.NewService(s.db, s.driver, s.auth, 0)
	for casePage := 1; ; casePage++ {
		cases, caseErr := clientService.ListReviewCases(ctx, ex.Actor, ex.WorkspaceID, 0, 0, false, 100, casePage)
		if errors.Is(caseErr, identity.ErrForbidden) {
			result.ReviewCases = nil
			break
		}
		if caseErr != nil {
			return engagementDueActionsUIView{}, caseErr
		}
		if result.ReviewCases == nil {
			result.ReviewCases = []engagementQueueItemView{}
		}
		for _, item := range cases {
			result.ReviewCases = append(result.ReviewCases, engagementQueueItemView{ID: item.ID.String(), Title: item.Reason + " · " + item.ClientName, Href: base + "/review-cases/" + item.ID.String() + "?clientId=" + item.ClientID.String()})
		}
		if len(cases) < 100 {
			break
		}
	}
	if s.queueBookings != nil {
		bookings, bookingErr := s.queueBookings(ctx, ex.Actor, ex.WorkspaceID, time.Now())
		if bookingErr != nil && !errors.Is(bookingErr, identity.ErrForbidden) {
			return engagementDueActionsUIView{}, bookingErr
		}
		if bookingErr == nil {
			result.Bookings = []engagementQueueItemView{}
			for _, item := range bookings {
				result.Bookings = append(result.Bookings, engagementQueueItemView{ID: item.ID, Title: item.Title, Href: base + "/scheduling?booking=" + item.ID})
			}
		}
	}
	for _, member := range memberList {
		result.Members = append(result.Members, engagementMemberView{ID: member.UserID.String(), Email: member.Email})
	}
	for _, item := range page.Entries {
		ownerID := ""
		if item.Action.OwnerID != 0 {
			ownerID = item.Action.OwnerID.String()
		}
		clientID := ""
		if item.ClientID != 0 {
			clientID = item.ClientID.String()
		}
		result.Entries = append(result.Entries, engagementDueActionEntryView{
			ClientID: clientID, ClientName: item.ClientName,
			EngagementID: item.EngagementID.String(), EngagementName: item.EngagementName,
			StageID: item.StageID.String(), StageName: stageNames[item.StageID],
			ActionText: item.Action.Text, DueDate: item.Action.DueDate,
			OwnerID: ownerID, OwnerEmail: item.OwnerEmail,
			Version: item.Action.Version, HistoryID: item.HistoryID, CompletedAt: item.CompletedAt,
			CanUpdate: s.AuthorizeClientEngagementUpdate(ctx, ex.Actor, ex.WorkspaceID, item.ClientID, item.EngagementID) == nil,
		})
	}
	return result, nil
}

func (s *Service) engagementBoardUIView(ctx context.Context, ex usecases.Execution, input engagementBoardInput) (engagementBoardUIView, error) {
	kind := input.Kind
	if kind == "" {
		kind = "open"
	}
	if kind != "open" && kind != "won" && kind != "lost" {
		return engagementBoardUIView{}, fmt.Errorf("%w: kind is invalid", usecases.ErrInvalidInput)
	}
	stages, err := s.ListStages(ctx, ex.Actor, ex.WorkspaceID)
	if err != nil {
		return engagementBoardUIView{}, engagementContractError(usecases.SurfacePrivateUI, err)
	}
	labels, err := s.degradedLabels(ctx, ex.Actor, ex.WorkspaceID)
	if err != nil {
		return engagementBoardUIView{}, err
	}
	result := engagementBoardUIView{
		WorkspaceID: int64(ex.WorkspaceID), Kind: kind,
		Columns: []engagementBoardColumnView{}, MoveTargets: []engagementBoardStageView{},
		WorkItemLabelSingular: labels.Singular, WorkItemLabelPlural: labels.Plural,
	}
	for _, stage := range stages {
		entry := engagementBoardStageView{ID: stage.ID.String(), Name: stage.Name, Kind: stage.Kind, Archived: stage.Archived}
		if !stage.Archived {
			result.MoveTargets = append(result.MoveTargets, entry)
		}
		if stage.Kind != kind {
			continue
		}
		page, err := s.List(ctx, ex.Actor, ex.WorkspaceID, ListInput{StageID: stage.ID, Page: 1, Limit: 25})
		if err != nil {
			return engagementBoardUIView{}, engagementContractError(usecases.SurfacePrivateUI, err)
		}
		items := make([]engagementBoardItemView, 0, len(page.Engagements))
		for _, item := range page.Engagements {
			items = append(items, engagementBoardItemView{
				ID: item.ID.String(), Name: item.Name, ClientID: item.ClientID.String(),
				ClientName: item.ClientName, StageID: item.StageID.String(),
				CanUpdate: s.AuthorizeClientEngagementUpdate(ctx, ex.Actor, ex.WorkspaceID, item.ClientID, item.ID) == nil,
			})
		}
		result.Columns = append(result.Columns, engagementBoardColumnView{Stage: entry, Engagements: items, Total: page.Total})
	}
	return result, nil
}

func stageViewOf(stage Stage) stageView {
	return stageView{ID: stage.ID.String(), Name: stage.Name, Kind: stage.Kind, Archived: stage.Archived}
}

func stageViewPointerOf(stage Stage) *stageView {
	if stage.ID == 0 {
		return nil
	}
	view := stageViewOf(stage)
	return &view
}
