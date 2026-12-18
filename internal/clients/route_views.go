package clients

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type clientCreatedView struct {
	ID                string `json:"id"`
	DisplayName       string `json:"displayName"`
	Email             string `json:"email"`
	Phone             string `json:"phone"`
	Notes             string `json:"notes"`
	PossibleDuplicate bool   `json:"possibleDuplicate"`
}

type clientCreatedResultView struct {
	Client clientCreatedView `json:"client"`
}

type clientDetailClientView struct {
	ID                string  `json:"id"`
	DisplayName       string  `json:"displayName"`
	Email             string  `json:"email"`
	Phone             string  `json:"phone"`
	Notes             string  `json:"notes"`
	PossibleDuplicate bool    `json:"possibleDuplicate"`
	ArchivedAt        *string `json:"archivedAt"`
	Version           int64   `json:"version"`
	CreatedAt         string  `json:"createdAt"`
	UpdatedAt         string  `json:"updatedAt"`
}

type clientDetailResultView struct {
	Client clientDetailClientView `json:"client"`
}

type clientDetailChoiceView struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type clientDetailValueView struct {
	FieldID      string                   `json:"fieldId"`
	Label        string                   `json:"label"`
	Type         string                   `json:"type"`
	Value        *string                  `json:"value"`
	DisplayValue string                   `json:"displayValue"`
	Choices      []clientDetailChoiceView `json:"choices"`
}

type clientDetailEngagementView struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	StageID           string `json:"stageId"`
	StageName         string `json:"stageName"`
	Open              bool   `json:"open"`
	NextActionText    string `json:"nextActionText"`
	NextActionDueDate string `json:"nextActionDueDate"`
	NextActionOwner   string `json:"nextActionOwner"`
}

type clientDetailContextView struct {
	WorkspaceID            int64                           `json:"workspaceId"`
	Locale                 string                          `json:"locale"`
	Client                 clientDetailClientView          `json:"client"`
	CanUpdate              bool                            `json:"canUpdate"`
	EmailVerification      EmailVerificationStatus         `json:"emailVerification"`
	CanVerifyEmail         bool                            `json:"canVerifyEmail"`
	CanArchive             bool                            `json:"canArchive"`
	CanRestore             bool                            `json:"canRestore"`
	CanManageFields        bool                            `json:"canManageFields"`
	CustomValuesVisible    bool                            `json:"customValuesVisible"`
	CustomValues           []clientDetailValueView         `json:"customValues"`
	Timeline               []clientDetailTimelineEntryView `json:"timeline"`
	TimelinePage           int                             `json:"timelinePage"`
	TimelineHasMore        bool                            `json:"timelineHasMore"`
	EngagementsEnabled     bool                            `json:"engagementsEnabled"`
	Engagements            []clientDetailEngagementView    `json:"engagements"`
	HasOpenStage           bool                            `json:"hasOpenStage"`
	CanCreateEngagement    bool                            `json:"canCreateEngagement"`
	CanReadStages          bool                            `json:"canReadStages"`
	WorkItemLabelSingular  string                          `json:"workItemLabelSingular,omitempty"`
	WorkItemLabelPlural    string                          `json:"workItemLabelPlural,omitempty"`
	Onboarding             *OnboardingState                `json:"onboarding,omitempty"`
	CanUpdateOnboarding    bool                            `json:"canUpdateOnboarding"`
	OnboardingTransactions bool                            `json:"onboardingTransactions"`
}

type clientDetailTimelineEntryView struct {
	ID           string  `json:"id"`
	Type         string  `json:"type"`
	Channel      string  `json:"channel"`
	Direction    string  `json:"direction"`
	Text         string  `json:"text"`
	CorrectsID   *string `json:"correctsId"`
	CorrectsPage int     `json:"correctsPage,omitempty"`
	AuthorEmail  string  `json:"authorEmail"`
	CreatedAt    string  `json:"createdAt"`
}

type clientTimelineResultView struct {
	TimelineEntry clientDetailTimelineEntryView `json:"timelineEntry"`
}

type clientListFieldChoiceView struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type clientListFieldView struct {
	ID      string                      `json:"id"`
	Label   string                      `json:"label"`
	Type    string                      `json:"type"`
	Choices []clientListFieldChoiceView `json:"choices"`
}

type clientFilterView struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

type clientFacetCountView struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

type clientListItemView struct {
	ID                string            `json:"id"`
	DisplayName       string            `json:"displayName"`
	Email             string            `json:"email"`
	Phone             string            `json:"phone"`
	Notes             string            `json:"notes"`
	PossibleDuplicate bool              `json:"possibleDuplicate"`
	ArchivedAt        string            `json:"archivedAt"`
	CreatedAt         string            `json:"createdAt"`
	UpdatedAt         string            `json:"updatedAt"`
	CustomValues      map[string]string `json:"customValues"`
}

type clientsListContextView struct {
	WorkspaceID   int64                             `json:"workspaceId"`
	Locale        string                            `json:"locale"`
	Clients       []clientListItemView              `json:"clients"`
	Total         int                               `json:"total"`
	TotalAll      int                               `json:"totalAll"`
	Page          int                               `json:"page"`
	Limit         int                               `json:"limit"`
	Archived      string                            `json:"archived"`
	Facets        map[string][]clientFacetCountView `json:"facets"`
	ArchivedCount int                               `json:"archivedCount"`
	CanCreate     bool                              `json:"canCreate"`
	CanUpdate     bool                              `json:"canUpdate"`
	CanArchive    bool                              `json:"canArchive"`
	CanRestore    bool                              `json:"canRestore"`
	CanDelete     bool                              `json:"canDelete"`
	Fields        []clientListFieldView             `json:"fields"`
	Filters       []clientFilterView                `json:"filters"`
	Match         string                            `json:"match"`
}

type clientSettingsOptionView struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type clientSettingsFieldView struct {
	ID       string                     `json:"id"`
	Label    string                     `json:"label"`
	Type     string                     `json:"type"`
	Archived bool                       `json:"archived"`
	Options  []clientSettingsOptionView `json:"options"`
}

type clientSettingsContextView struct {
	WorkspaceID int64                     `json:"workspaceId"`
	CanRead     bool                      `json:"canRead"`
	CanCreate   bool                      `json:"canCreate"`
	CanArchive  bool                      `json:"canArchive"`
	CanRestore  bool                      `json:"canRestore"`
	CanDelete   bool                      `json:"canDelete"`
	Fields      []clientSettingsFieldView `json:"fields"`
}

type clientFieldChangeView struct {
	Field  *clientSettingsFieldView  `json:"field"`
	Option *clientSettingsOptionView `json:"option"`
	Saved  bool                      `json:"saved"`
}

type clientFieldListView struct {
	Fields []Field `json:"fields"`
}

func clientCreatedViewOf(client Client) clientCreatedView {
	return clientCreatedView{
		ID: client.ID.String(), DisplayName: client.DisplayName, Email: client.Email,
		Phone: client.Phone, Notes: client.Notes, PossibleDuplicate: client.PossibleDuplicate,
	}
}

func clientDetailClientViewOf(client Client) clientDetailClientView {
	view := clientDetailClientView{
		ID: client.ID.String(), DisplayName: client.DisplayName, Email: client.Email,
		Phone: client.Phone, Notes: client.Notes, PossibleDuplicate: client.PossibleDuplicate,
		Version: client.Version, CreatedAt: client.CreatedAt.Format(time.RFC3339),
		UpdatedAt: client.UpdatedAt.Format(time.RFC3339),
	}
	if client.ArchivedAt != nil {
		archived := client.ArchivedAt.Format(time.RFC3339)
		view.ArchivedAt = &archived
	}
	return view
}

func clientSettingsOptionViewOf(option Option) clientSettingsOptionView {
	return clientSettingsOptionView{ID: option.ID.String(), Label: option.Label}
}

func clientSettingsFieldViewOf(field Field, options []Option) clientSettingsFieldView {
	choices := make([]clientSettingsOptionView, 0, len(options))
	for _, option := range options {
		choices = append(choices, clientSettingsOptionViewOf(option))
	}
	return clientSettingsFieldView{
		ID: field.ID.String(), Label: field.Label, Type: field.Type,
		Archived: field.ArchivedAt != nil, Options: choices,
	}
}

func clientFieldChangeViewFor(field Field, options []Option, option *Option) clientFieldChangeView {
	result := clientFieldChangeView{Saved: true}
	if field.ID != 0 {
		view := clientSettingsFieldViewOf(field, options)
		result.Field = &view
	}
	if option != nil && option.ID != 0 {
		view := clientSettingsOptionViewOf(*option)
		result.Option = &view
	}
	return result
}

func clientListFieldViews(fields []Field, choices map[string][]Option) []clientListFieldView {
	views := make([]clientListFieldView, 0, len(fields))
	for _, field := range fields {
		view := clientListFieldView{
			ID: field.ID.String(), Label: field.Label, Type: field.Type,
			Choices: []clientListFieldChoiceView{},
		}
		if field.Type == FieldTypeSingleChoice {
			for _, option := range choices[field.ID.String()] {
				view.Choices = append(view.Choices, clientListFieldChoiceView{Value: option.ID.String(), Label: option.Label})
			}
		}
		views = append(views, view)
	}
	return views
}

func (s *Service) workspaceLocale(ctx context.Context, userID identity.UserID, workspaceID identity.WorkspaceID) string {
	if summaries, err := s.auth.ListWorkspaces(ctx, userID); err == nil {
		for _, summary := range summaries {
			if summary.ID == workspaceID && summary.Locale != "" {
				return summary.Locale
			}
		}
	}
	if profile, err := s.auth.GetUserProfile(ctx, userID); err == nil && profile.Locale != "" {
		return profile.Locale
	}
	return "en"
}

func (s *Service) clientListQueryFields(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]Field, map[string][]Option, error) {
	fields, err := s.ListFields(ctx, actor, workspaceID, ListFieldsInput{})
	if errors.Is(err, identity.ErrForbidden) {
		return nil, map[string][]Option{}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	choices := make(map[string][]Option)
	for _, field := range fields {
		if field.Type != FieldTypeSingleChoice {
			continue
		}
		options, optionErr := s.ListOptions(ctx, actor, workspaceID, field.ID)
		if errors.Is(optionErr, identity.ErrForbidden) {
			continue
		}
		if optionErr != nil {
			return nil, nil, optionErr
		}
		choices[field.ID.String()] = options
	}
	return fields, choices, nil
}

func (s *Service) parseClientListQuery(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, rawQuery string) (ListQueryResult, []Field, map[string][]Option, error) {
	values, err := url.ParseQuery(strings.TrimSpace(rawQuery))
	if err != nil {
		return ListQueryResult{}, nil, nil, fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	}
	fields, choices, err := s.clientListQueryFields(ctx, actor, workspaceID)
	if err != nil {
		return ListQueryResult{}, nil, nil, err
	}
	parsed, err := ParseListQuery(values, fields, choices)
	if err != nil {
		return ListQueryResult{}, nil, nil, fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
	}
	return parsed, fields, choices, nil
}

func (s *Service) privateUIClientsListContext(ctx context.Context, ex usecases.Execution, parsed ListQueryResult, page Page, fields []Field, choices map[string][]Option) (clientsListContextView, error) {
	all, err := s.List(ctx, ex.Actor, ex.WorkspaceID, ListInput{Page: 1, Limit: 1, Archived: ArchivedAll})
	if err != nil {
		return clientsListContextView{}, err
	}
	archivedCount, err := s.CountArchived(ctx, ex.Actor, ex.WorkspaceID)
	if err != nil {
		return clientsListContextView{}, err
	}
	ids := make([]ClientID, len(page.Clients))
	for i, client := range page.Clients {
		ids[i] = client.ID
	}
	customValues := map[ClientID]map[string]string{}
	if len(ids) > 0 {
		customValues, err = s.ListValuesForClients(ctx, ex.Actor, ex.WorkspaceID, ids)
		if errors.Is(err, identity.ErrForbidden) {
			customValues = map[ClientID]map[string]string{}
		} else if err != nil {
			return clientsListContextView{}, err
		}
	}
	choiceLabels := map[string]map[string]string{}
	for fieldID, options := range choices {
		labels := make(map[string]string, len(options))
		for _, option := range options {
			labels[option.ID.String()] = option.Label
		}
		choiceLabels[fieldID] = labels
	}
	result := clientsListContextView{
		WorkspaceID: int64(ex.WorkspaceID), Locale: s.workspaceLocale(ctx, ex.Actor.UserID, ex.WorkspaceID),
		Clients: []clientListItemView{}, Total: page.Total, TotalAll: all.Total,
		Page: parsed.Input.Page, Limit: parsed.Input.Limit, Archived: parsed.Input.Archived,
		ArchivedCount: archivedCount, Fields: clientListFieldViews(fields, choices),
		Facets:  make(map[string][]clientFacetCountView, len(page.Facets)),
		Filters: make([]clientFilterView, 0, len(parsed.Filters)),
		Match:   parsed.Input.Match,
	}
	for dimension, entries := range page.Facets {
		values := make([]clientFacetCountView, 0, len(entries))
		for _, entry := range entries {
			values = append(values, clientFacetCountView{Value: entry.Value, Count: entry.Count})
		}
		result.Facets[dimension] = values
	}
	for _, filter := range parsed.Filters {
		result.Filters = append(result.Filters, clientFilterView{Field: filter.Field, Op: filter.Op, Value: filter.Value})
	}
	for _, permission := range []struct {
		permission identity.Permission
		field      *bool
	}{
		{"clients:create", &result.CanCreate},
		{"clients:update", &result.CanUpdate},
		{"clients:archive", &result.CanArchive},
		{"clients:restore", &result.CanRestore},
		{"clients:delete", &result.CanDelete},
	} {
		if _, planErr := s.auth.PlanResourceAccess(ctx, ex.Actor, ex.WorkspaceID, permission.permission); planErr == nil {
			*permission.field = true
		}
	}
	for _, client := range page.Clients {
		values := map[string]string{}
		for fieldID, value := range customValues[client.ID] {
			if labels, ok := choiceLabels[fieldID]; ok {
				if label, ok := labels[value]; ok {
					value = label
				}
			}
			values[fieldID] = value
		}
		item := clientListItemView{
			ID: client.ID.String(), DisplayName: client.DisplayName, Email: client.Email,
			Phone: client.Phone, Notes: client.Notes, PossibleDuplicate: client.PossibleDuplicate,
			CreatedAt: client.CreatedAt.Format(time.RFC3339), UpdatedAt: client.UpdatedAt.Format(time.RFC3339),
			CustomValues: values,
		}
		if client.ArchivedAt != nil {
			item.ArchivedAt = client.ArchivedAt.Format(time.RFC3339)
		}
		result.Clients = append(result.Clients, item)
	}
	return result, nil
}

func (s *Service) privateUIClientFieldsContext(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (clientSettingsContextView, error) {
	canRead, canCreate, canArchive, canRestore, canDelete, canUpdateClients := false, false, false, false, false, false
	for _, fact := range []struct {
		permission identity.Permission
		grant      *bool
	}{
		{identity.Permission("client_fields:read"), &canRead},
		{identity.Permission("client_fields:create"), &canCreate},
		{identity.Permission("client_fields:archive"), &canArchive},
		{identity.Permission("client_fields:restore"), &canRestore},
		{identity.Permission("client_fields:delete"), &canDelete},
		{identity.Permission("clients:update"), &canUpdateClients},
	} {
		if _, err := s.auth.Authorize(ctx, actor.UserID, workspaceID, fact.permission); err == nil {
			*fact.grant = true
		}
	}
	if !canRead && !canCreate {
		return clientSettingsContextView{}, identity.ErrForbidden
	}
	fields := []clientSettingsFieldView{}
	if canRead {
		listed, err := s.ListFields(ctx, actor, workspaceID, ListFieldsInput{IncludeArchived: true})
		if err != nil {
			return clientSettingsContextView{}, err
		}
		for _, field := range listed {
			var options []Option
			if field.Type == FieldTypeSingleChoice {
				options, err = s.ListOptions(ctx, actor, workspaceID, field.ID)
				if err != nil {
					return clientSettingsContextView{}, err
				}
			}
			fields = append(fields, clientSettingsFieldViewOf(field, options))
		}
	}
	return clientSettingsContextView{
		WorkspaceID: int64(workspaceID),
		CanRead:     canRead, CanCreate: canCreate, CanArchive: canArchive,
		CanRestore: canRestore, CanDelete: canDelete && canUpdateClients, Fields: fields,
	}, nil
}

func (s *Service) privateUIClientDetailContext(ctx context.Context, ex usecases.Execution, client Client, page int) (clientDetailContextView, error) {
	if page < 1 {
		page = 1
	}
	result := clientDetailContextView{
		WorkspaceID: int64(ex.WorkspaceID), Locale: s.workspaceLocale(ctx, ex.Actor.UserID, ex.WorkspaceID),
		Client: clientDetailClientViewOf(client), TimelinePage: page,
		CustomValues: []clientDetailValueView{}, Timeline: []clientDetailTimelineEntryView{},
		Engagements: []clientDetailEngagementView{},
	}
	attributes := identity.ResourceAttributes{}
	if client.CreatedByUserID != nil {
		attributes.CreatedBy = *client.CreatedByUserID
	}
	onboarding, onboardingErr := s.Onboarding(ctx, ex.Actor, ex.WorkspaceID, client.ID)
	if onboardingErr == nil {
		result.Onboarding = &onboarding
		result.OnboardingTransactions = s.OnboardingTransactionsAvailable()
		if plan, err := s.auth.PlanResourceAccess(ctx, ex.Actor, ex.WorkspaceID, "onboarding:update"); err == nil && plan.Allows(attributes) {
			result.CanUpdateOnboarding = true
		}
	} else if !errors.Is(onboardingErr, identity.ErrForbidden) && !errors.Is(onboardingErr, ErrNotFound) {
		return clientDetailContextView{}, onboardingErr
	}
	verification, err := s.EmailVerification(ctx, ex.Actor, ex.WorkspaceID, client.ID)
	if err != nil {
		return clientDetailContextView{}, err
	}
	result.EmailVerification = verification
	for _, fact := range []struct {
		permission identity.Permission
		field      *bool
	}{
		{clientEmailVerify, &result.CanVerifyEmail},
		{identity.Permission("clients:update"), &result.CanUpdate},
		{identity.Permission("clients:archive"), &result.CanArchive},
		{identity.Permission("clients:restore"), &result.CanRestore},
	} {
		if plan, err := s.auth.PlanResourceAccess(ctx, ex.Actor, ex.WorkspaceID, fact.permission); err == nil && plan.Allows(attributes) {
			*fact.field = true
		}
	}
	for _, permission := range []identity.Permission{
		identity.Permission("client_fields:create"),
		identity.Permission("client_fields:archive"),
		identity.Permission("client_fields:restore"),
		identity.Permission("client_fields:delete"),
	} {
		if _, err := s.auth.PlanResourceAccess(ctx, ex.Actor, ex.WorkspaceID, permission); err == nil {
			result.CanManageFields = true
		}
	}
	values, valuesErr := s.ListValues(ctx, ex.Actor, ex.WorkspaceID, client.ID)
	if valuesErr != nil && !errors.Is(valuesErr, identity.ErrForbidden) {
		return clientDetailContextView{}, valuesErr
	}
	if valuesErr == nil {
		result.CustomValuesVisible = true
		for _, value := range values {
			row := clientDetailValueView{
				FieldID: value.FieldID.String(), Label: value.Label, Type: value.Type,
				Value: value.Value, Choices: []clientDetailChoiceView{},
			}
			if value.Value != nil {
				row.DisplayValue = *value.Value
			}
			if value.Type == FieldTypeSingleChoice {
				options, optErr := s.ListOptions(ctx, ex.Actor, ex.WorkspaceID, value.FieldID)
				if optErr != nil && !errors.Is(optErr, identity.ErrForbidden) {
					return clientDetailContextView{}, optErr
				}
				for _, option := range options {
					row.Choices = append(row.Choices, clientDetailChoiceView{Value: option.ID.String(), Label: option.Label})
					if value.Value != nil && *value.Value == option.ID.String() {
						row.DisplayValue = option.Label
					}
				}
			}
			result.CustomValues = append(result.CustomValues, row)
		}
	}
	entries, err := s.ListTimelineEntriesNewestPage(ctx, ex.Actor, ex.WorkspaceID, client.ID, 50, page)
	if err != nil {
		return clientDetailContextView{}, err
	}
	authors := map[identity.UserID]string{}
	members, memberErr := s.auth.ListMembers(ctx, ex.Actor)
	if memberErr != nil && !errors.Is(memberErr, identity.ErrForbidden) {
		return clientDetailContextView{}, memberErr
	}
	for _, member := range members {
		authors[member.UserID] = member.Email
	}
	if result.Onboarding != nil {
		for i := range result.Onboarding.History {
			event := &result.Onboarding.History[i]
			if event.ActorID != nil {
				event.ActorName = authors[*event.ActorID]
			}
		}
	}
	result.TimelineHasMore = len(entries) == 50 && page < 1000000
	present := make(map[TimelineEntryID]bool, len(entries))
	for _, entry := range entries {
		present[entry.ID] = true
	}
	for _, entry := range entries {
		row := clientDetailTimelineEntryView{
			ID: entry.ID.String(), Type: entry.Type, Channel: entry.Channel, Direction: entry.Direction, Text: entry.Text,
			CreatedAt: entry.CreatedAt.Format(time.RFC3339),
		}
		if entry.AuthorID != nil {
			row.AuthorEmail = authors[*entry.AuthorID]
		}
		if entry.CorrectsID != nil {
			corrects := entry.CorrectsID.String()
			row.CorrectsID = &corrects
			row.CorrectsPage = page
			if !present[*entry.CorrectsID] {
				row.CorrectsPage, err = s.TimelineEntryNewestPage(ctx, ex.Actor, ex.WorkspaceID, client.ID, *entry.CorrectsID, 50)
				if err != nil {
					return clientDetailContextView{}, err
				}
			}
		}
		result.Timeline = append(result.Timeline, row)
	}
	result.CanCreateEngagement = ex.Actor.Permissions["engagements:create"]
	if s.home != nil {
		home, homeErr := s.home.ClientDetailHome(ctx, ex.Actor, ex.WorkspaceID, client.ID)
		if homeErr != nil && !errors.Is(homeErr, identity.ErrForbidden) {
			return clientDetailContextView{}, homeErr
		}
		if homeErr == nil {
			result.WorkItemLabelSingular = home.LabelSingular
			result.WorkItemLabelPlural = home.LabelPlural
			result.EngagementsEnabled = home.Enabled
			result.HasOpenStage = home.HasOpenStage
			result.CanReadStages = home.CanReadStages
			result.Engagements = make([]clientDetailEngagementView, 0, len(home.Engagements))
			for _, item := range home.Engagements {
				result.Engagements = append(result.Engagements, clientDetailEngagementView{
					ID: item.ID, Name: item.Name, StageID: item.StageID, StageName: item.StageName,
					Open: item.Open, NextActionText: item.NextActionText,
					NextActionDueDate: item.NextActionDueDate, NextActionOwner: item.NextActionOwner,
				})
			}
		}
	}
	return result, nil
}

func (s *Service) privateUITimelineEntryView(ctx context.Context, actor identity.Principal, entry TimelineEntry) clientDetailTimelineEntryView {
	view := clientDetailTimelineEntryView{
		ID: entry.ID.String(), Type: entry.Type, Channel: entry.Channel, Direction: entry.Direction, Text: entry.Text,
		CreatedAt: entry.CreatedAt.Format(time.RFC3339),
	}
	if entry.CorrectsID != nil {
		corrects := entry.CorrectsID.String()
		view.CorrectsID = &corrects
	}
	if entry.AuthorID != nil {
		if members, err := s.auth.ListMembers(ctx, actor); err == nil {
			for _, member := range members {
				if member.UserID == *entry.AuthorID {
					view.AuthorEmail = member.Email
					break
				}
			}
		}
	}
	return view
}
