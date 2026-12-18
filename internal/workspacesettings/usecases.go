// Package workspacesettings exposes workspace home, settings, general,
// terminology, notification preference, audit history, and reminder authority
// use cases over the existing identity, engagement, and scheduling services.
package workspacesettings

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

const uiPrefix = "/_internal/ui/v1"

// ReminderAuthority is the scheduling service slice used for reminder delivery
// authority settings.
type ReminderAuthority interface {
	SetReminderAuthority(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, user identity.UserID, token identity.APITokenID) error
	ReminderStatus(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (catalogclients.ReminderStatus, error)
}

// Service aggregates the workspace-settings dependencies.
type Service struct {
	auth      *identity.Service
	home      *engagement.Service
	reminders ReminderAuthority
}

func NewService(auth *identity.Service, home *engagement.Service, reminders ReminderAuthority) *Service {
	return &Service{auth: auth, home: home, reminders: reminders}
}

type homeActionView struct {
	ClientID       string `json:"clientId"`
	ClientName     string `json:"clientName"`
	EngagementID   string `json:"engagementId"`
	EngagementName string `json:"engagementName"`
	Text           string `json:"text"`
	DueDate        string `json:"dueDate"`
	Overdue        bool   `json:"overdue"`
}

type homeStageView struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count *int   `json:"count"`
}

type homeActivityView struct {
	Kind           string  `json:"kind"`
	ClientID       *string `json:"clientId"`
	ClientName     string  `json:"clientName"`
	EngagementID   *string `json:"engagementId"`
	EngagementName string  `json:"engagementName"`
	Type           string  `json:"type"`
	Text           string  `json:"text"`
	FromStageName  string  `json:"fromStageName"`
	ToStageName    string  `json:"toStageName"`
	CreatedAt      string  `json:"createdAt"`
}

type workspaceHomeView struct {
	WorkspaceID       int64              `json:"workspaceId"`
	WorkspaceName     string             `json:"workspaceName"`
	Permissions       []string           `json:"permissions"`
	OverdueCount      int                `json:"overdueCount"`
	TodayCount        int                `json:"todayCount"`
	ActionsAvailable  bool               `json:"actionsAvailable"`
	DueActions        []homeActionView   `json:"dueActions"`
	StagesAvailable   bool               `json:"stagesAvailable"`
	Stages            []homeStageView    `json:"stages"`
	ActivityAvailable bool               `json:"activityAvailable"`
	Activity          []homeActivityView `json:"activity"`
}

type settingsFeaturesView struct {
	Clients      bool `json:"clients"`
	Transactions bool `json:"transactions"`
	Files        bool `json:"files"`
	Finance      bool `json:"finance"`
}

type workspaceSettingsLandingView struct {
	WorkspaceID   int64                `json:"workspaceId"`
	WorkspaceName string               `json:"workspaceName"`
	Role          identity.Role        `json:"role"`
	Permissions   []string             `json:"permissions"`
	Features      settingsFeaturesView `json:"features"`
}

type notificationPreferenceView struct {
	Scope            string `json:"scope"`
	NotificationType string `json:"notificationType"`
	Enabled          bool   `json:"enabled"`
}

type workspaceGeneralView struct {
	WorkspaceID             int64                        `json:"workspaceId"`
	WorkspaceName           string                       `json:"workspaceName"`
	Role                    identity.Role                `json:"role"`
	Locale                  string                       `json:"locale"`
	CanRead                 bool                         `json:"canRead"`
	CanManage               bool                         `json:"canManage"`
	CatalogEnabled          bool                         `json:"catalogEnabled"`
	NotificationPreferences []notificationPreferenceView `json:"notificationPreferences"`
	WorkItemLabelsAvailable bool                         `json:"workItemLabelsAvailable,omitempty"`
	WorkItemLabelSingular   string                       `json:"workItemLabelSingular,omitempty"`
	WorkItemLabelPlural     string                       `json:"workItemLabelPlural,omitempty"`
}

type workspaceGeneralUpdateInput struct {
	Locale string `json:"locale"`
}

type workspaceTerminologyInput struct {
	SingularLabel *string `json:"singularLabel"`
	PluralLabel   *string `json:"pluralLabel"`
}

type workspaceNotificationPreferenceInput struct {
	NotificationType string `json:"notificationType"`
	Enabled          *bool  `json:"enabled"`
}

type auditHistoryEventView struct {
	CreatedAt            string `json:"createdAt"`
	EventType            string `json:"eventType"`
	ActorUserID          int64  `json:"actorUserId"`
	ActorEmail           string `json:"actorEmail"`
	AuthMethod           string `json:"authMethod"`
	Action               string `json:"action"`
	Outcome              string `json:"outcome"`
	TargetType           string `json:"targetType"`
	TargetLabel          string `json:"targetLabel"`
	CategoryName         string `json:"categoryName"`
	CategoryPreviousName string `json:"categoryPreviousName"`
	CategoryNewName      string `json:"categoryNewName"`
	AIAction             bool   `json:"aiAction"`
	Operation            string `json:"operation"`
	ApprovalDecision     string `json:"approvalDecision"`
	ActionMode           string `json:"actionMode"`
	ExceptionUsed        bool   `json:"exceptionUsed"`
}

type auditHistoryView struct {
	WorkspaceID int64                   `json:"workspaceId"`
	Events      []auditHistoryEventView `json:"events"`
}

type reminderTokenView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type reminderAuthorityView struct {
	WorkspaceID      int64               `json:"workspaceId"`
	Status           string              `json:"status"`
	FailedDeliveries bool                `json:"failedDeliveries"`
	Tokens           []reminderTokenView `json:"tokens"`
}

type reminderAuthorityInput struct {
	Action  string `json:"action"`
	TokenID string `json:"tokenId,omitempty"`
}

func sortedPermissions(principal identity.Principal) []string {
	permissions := make([]string, 0, len(principal.Permissions))
	for permission, allowed := range principal.Permissions {
		if allowed {
			permissions = append(permissions, string(permission))
		}
	}
	slices.Sort(permissions)
	return permissions
}

func settingsUseCaseError(err error) error {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		return fmt.Errorf("%w: %w", identity.ErrForbidden, err)
	case errors.Is(err, identity.ErrInvalidLocale), errors.Is(err, identity.ErrInvalidProfile),
		errors.Is(err, engagement.ErrInvalidInput):
		return fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)
	default:
		return err
	}
}

func settingsMeta(id, title, description, auditAction, recovery string, risk usecases.Risk, permission identity.Permission) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: []identity.Permission{permission}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: risk, Classification: usecases.OrdinaryAction(), AuditAction: auditAction, Recovery: recovery,
		SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAssistant},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAssistant},
	}
}

func settingsMetaHighRisk(id, title, description, auditAction, recovery string, permission identity.Permission, category string) usecases.Meta {
	meta := settingsMeta(id, title, description, auditAction, recovery, usecases.RiskWrite, permission)
	meta.Classification = usecases.HighRiskAction(category)
	return meta
}

func settingsArguments(value any) json.RawMessage {
	raw, err := json.Marshal(value)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return raw
}

func (s *Service) workspaceName(ctx context.Context, userID identity.UserID, workspaceID identity.WorkspaceID) string {
	summaries, err := s.auth.ListWorkspaces(ctx, userID)
	if err != nil {
		return ""
	}
	for _, summary := range summaries {
		if summary.ID == workspaceID {
			return summary.Name
		}
	}
	return ""
}

func (s *Service) workspaceLocale(ctx context.Context, userID identity.UserID, workspaceID identity.WorkspaceID) string {
	summaries, err := s.auth.ListWorkspaces(ctx, userID)
	if err != nil {
		return ""
	}
	for _, summary := range summaries {
		if summary.ID == workspaceID {
			return summary.Locale
		}
	}
	return ""
}

func (s *Service) generalView(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (workspaceGeneralView, error) {
	canRead := actor.Permissions[identity.WorkspaceRead]
	canManage := actor.Permissions[identity.WorkspaceUpdate]
	view := workspaceGeneralView{
		WorkspaceID: int64(workspaceID), WorkspaceName: s.workspaceName(ctx, actor.UserID, workspaceID),
		Role: actor.Role, CanRead: canRead, CanManage: canManage,
		NotificationPreferences: []notificationPreferenceView{},
		WorkItemLabelsAvailable: s.home != nil,
	}
	if canRead {
		view.Locale = s.workspaceLocale(ctx, actor.UserID, workspaceID)
		stored, err := s.auth.GetNotificationPreferences(ctx, actor.UserID, workspaceID)
		if err != nil {
			return workspaceGeneralView{}, settingsUseCaseError(err)
		}
		for _, preference := range stored {
			view.NotificationPreferences = append(view.NotificationPreferences, notificationPreferenceView{
				Scope: preference.Scope, NotificationType: preference.NotificationType, Enabled: preference.Enabled,
			})
		}
		if available, err := s.auth.FeatureAvailable(ctx, workspaceID, "catalog"); err == nil {
			view.CatalogEnabled = available
		}
	}
	if canRead && s.home != nil {
		labels, err := s.home.Labels(ctx, actor, workspaceID)
		if err != nil && !errors.Is(err, identity.ErrForbidden) {
			return workspaceGeneralView{}, settingsUseCaseError(err)
		}
		if err == nil {
			view.WorkItemLabelSingular, view.WorkItemLabelPlural = labels.Singular, labels.Plural
		}
	}
	return view, nil
}

func (s *Service) reminderView(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (reminderAuthorityView, error) {
	if s.reminders == nil {
		return reminderAuthorityView{}, errors.New("workspace settings reminder authority is unavailable")
	}
	status, err := s.reminders.ReminderStatus(ctx, actor, workspaceID)
	if err != nil {
		return reminderAuthorityView{}, settingsUseCaseError(err)
	}
	tokens, err := s.auth.ListAPITokens(ctx, actor)
	if err != nil {
		return reminderAuthorityView{}, settingsUseCaseError(err)
	}
	name := "disabled"
	if status.Configured {
		name = "invalid"
		if status.Enabled {
			name = "enabled"
		}
	}
	active := make([]reminderTokenView, 0, len(tokens))
	now := time.Now()
	for _, token := range tokens {
		if token.RevokedAt == nil && (token.ExpiresAt == nil || token.ExpiresAt.After(now)) {
			active = append(active, reminderTokenView{ID: token.ID.String(), Name: token.Name})
		}
	}
	return reminderAuthorityView{
		WorkspaceID: int64(workspaceID), Status: name,
		FailedDeliveries: status.FailedDeliveries, Tokens: active,
	}, nil
}

// UseCases registers workspace home, settings landing, general settings,
// terminology, notification preference, audit history, and reminder authority
// use cases.
func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	if s == nil || s.auth == nil {
		return nil, errors.New("workspace settings use cases require the identity service")
	}
	descriptors := make([]*usecases.Descriptor, 0, 12)

	home, err := usecases.Define(
		settingsMeta(
			"workspace_home_get_v1", "Read workspace home",
			"Read the workspace resume dashboard: due actions, stage counts, and recent activity the caller may see.",
			"", "", usecases.RiskRead, identity.WorkspaceRead,
		),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[workspaceHomeView], error) {
			if s.home == nil {
				return usecases.Reply[workspaceHomeView]{}, errors.New("workspace home is unavailable")
			}
			home, err := s.home.WorkspaceHome(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[workspaceHomeView]{}, settingsUseCaseError(err)
			}
			view := workspaceHomeView{
				WorkspaceID: int64(ex.WorkspaceID), WorkspaceName: s.workspaceName(ctx, ex.Actor.UserID, ex.WorkspaceID),
				Permissions: sortedPermissions(ex.Actor), OverdueCount: home.OverdueCount, TodayCount: home.TodayCount,
				ActionsAvailable: home.ActionsAvailable, DueActions: make([]homeActionView, 0, len(home.DueActions)),
				StagesAvailable: home.StagesAvailable, Stages: make([]homeStageView, 0, len(home.Stages)),
				ActivityAvailable: home.ActivityAvailable, Activity: make([]homeActivityView, 0, len(home.Activity)),
			}
			for _, action := range home.DueActions {
				view.DueActions = append(view.DueActions, homeActionView{
					ClientID: action.ClientID.String(), ClientName: action.ClientName,
					EngagementID: action.EngagementID.String(), EngagementName: action.EngagementName,
					Text: action.Text, DueDate: action.DueDate, Overdue: action.Overdue,
				})
			}
			for _, stage := range home.Stages {
				view.Stages = append(view.Stages, homeStageView{ID: stage.Stage.ID.String(), Name: stage.Stage.Name, Count: stage.Count})
			}
			for _, event := range home.Activity {
				entry := homeActivityView{
					Kind: event.Kind, ClientName: event.ClientName, EngagementName: event.EngagementName,
					Type: event.Type, Text: event.Text, FromStageName: event.FromStageName,
					ToStageName: event.ToStageName, CreatedAt: event.CreatedAt,
				}
				if event.ClientID != nil {
					value := event.ClientID.String()
					entry.ClientID = &value
				}
				if event.EngagementID != nil {
					value := event.EngagementID.String()
					entry.EngagementID = &value
				}
				view.Activity = append(view.Activity, entry)
			}
			return usecases.Reply[workspaceHomeView]{
				Data: view, Summary: "Read the workspace home.",
				Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: uiPrefix + "/workspaces/{workspaceId}/home", DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	descriptors = append(descriptors, home)

	landing, err := usecases.Define(
		settingsMeta(
			"workspace_settings_landing_get_v1", "Read workspace settings landing",
			"Read workspace identity, current role and permissions, and available feature modules for the settings hub.",
			"", "", usecases.RiskRead, identity.WorkspaceRead,
		),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[workspaceSettingsLandingView], error) {
			feature := func(name string) bool {
				available, err := s.auth.FeatureAvailable(ctx, ex.WorkspaceID, name)
				return err == nil && available
			}
			return usecases.Reply[workspaceSettingsLandingView]{
				Data: workspaceSettingsLandingView{
					WorkspaceID: int64(ex.WorkspaceID), WorkspaceName: s.workspaceName(ctx, ex.Actor.UserID, ex.WorkspaceID),
					Role: ex.Actor.Role, Permissions: sortedPermissions(ex.Actor),
					Features: settingsFeaturesView{Clients: feature("clients"), Transactions: feature("transactions"), Files: feature("files"), Finance: feature("finance")},
				},
				Summary:   "Read workspace settings landing.",
				Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings", DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	descriptors = append(descriptors, landing)

	general, err := usecases.Define(
		settingsMeta(
			"workspace_general_get_v1", "Read workspace general settings",
			"Read workspace name, locale fallback, catalog availability, terminology labels, and the caller's notification preferences.",
			"", "", usecases.RiskRead, identity.WorkspaceRead,
		),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[workspaceGeneralView], error) {
			view, err := s.generalView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[workspaceGeneralView]{}, err
			}
			return usecases.Reply[workspaceGeneralView]{
				Data: view, Summary: "Read workspace general settings.",
				Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/general", DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	descriptors = append(descriptors, general)

	generalUpdate, err := usecases.Define(
		settingsMeta(
			"workspace_general_update_v1", "Update workspace general settings",
			"Save the workspace locale fallback used when members have no explicit locale.",
			"workspace.locale.update", "Set the previous workspace locale fallback again.",
			usecases.RiskWrite, identity.WorkspaceUpdate,
		),
		func(ctx context.Context, ex usecases.Execution, input workspaceGeneralUpdateInput) (usecases.Reply[workspaceGeneralView], error) {
			if err := s.auth.UpdateWorkspaceLocale(ctx, ex.Actor, input.Locale, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[workspaceGeneralView]{}, settingsUseCaseError(err)
			}
			view, err := s.generalView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[workspaceGeneralView]{}, err
			}
			return usecases.Reply[workspaceGeneralView]{
				Data: view, Summary: "Updated workspace general settings.",
				Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPatch,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/general", DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(workspaceGeneralUpdateInput)
			current, err := s.auth.GetWorkspaceLocale(ctx, ex.WorkspaceID)
			if err != nil {
				return nil, err
			}
			sum := sha256.Sum256([]byte("workspace-locale:" + current))
			return workspacetools.Proposal{
				TargetType: "workspace", TargetKey: int64(ex.WorkspaceID),
				TargetSummary:       "Update workspace locale fallback",
				Consequences:        "Changes the locale used by members and email delivery without an explicit locale preference.",
				PreconditionHash:    hex.EncodeToString(sum[:]),
				PreconditionSummary: "The workspace locale fallback is " + current + ".",
				Arguments:           settingsArguments(input),
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	descriptors = append(descriptors, generalUpdate)

	terminology, err := usecases.Define(
		settingsMeta(
			"workspace_terminology_update_v1", "Update workspace terminology",
			"Save the workspace singular and plural work-item labels together, or clear both to reset the default terminology.",
			"engagement_label.update", "Save the previous singular and plural work-item labels again.",
			usecases.RiskWrite, identity.WorkspaceUpdate,
		),
		func(ctx context.Context, ex usecases.Execution, input workspaceTerminologyInput) (usecases.Reply[workspaceGeneralView], error) {
			if s.home == nil {
				return usecases.Reply[workspaceGeneralView]{}, errors.New("workspace terminology is unavailable")
			}
			if input.SingularLabel == nil || input.PluralLabel == nil {
				return usecases.Reply[workspaceGeneralView]{}, fmt.Errorf("%w: both singularLabel and pluralLabel are required", usecases.ErrInvalidInput)
			}
			if err := s.home.SetLabels(ctx, ex.Actor, ex.WorkspaceID, *input.SingularLabel, *input.PluralLabel, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[workspaceGeneralView]{}, settingsUseCaseError(err)
			}
			view, err := s.generalView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[workspaceGeneralView]{}, err
			}
			return usecases.Reply[workspaceGeneralView]{
				Data: view, Summary: "Updated workspace terminology.",
				Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPatch,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/general/terminology", DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(workspaceTerminologyInput)
			if input.SingularLabel == nil || input.PluralLabel == nil {
				return nil, fmt.Errorf("%w: both singularLabel and pluralLabel are required", usecases.ErrInvalidInput)
			}
			current := engagement.Labels{}
			if s.home != nil {
				if labels, err := s.home.Labels(ctx, ex.Actor, ex.WorkspaceID); err == nil {
					current = labels
				}
			}
			sum := sha256.Sum256([]byte(current.Singular + "|" + current.Plural))
			return workspacetools.Proposal{
				TargetType: "workspace", TargetKey: int64(ex.WorkspaceID),
				TargetSummary:       "Update workspace terminology",
				Consequences:        "Replaces the singular and plural work-item labels across workspace views and forms.",
				PreconditionHash:    hex.EncodeToString(sum[:]),
				PreconditionSummary: "Current labels are " + current.Singular + " / " + current.Plural + ".",
				Arguments:           settingsArguments(input),
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	descriptors = append(descriptors, terminology)

	notification, err := usecases.Define(
		settingsMeta(
			"workspace_notification_preferences_update_v1", "Update workspace notification preference",
			"Save one workspace notification preference (security, workspace, or system) for the caller.",
			"notification.preference.update", "Set the previous enabled value for the notification type again.",
			usecases.RiskWrite, identity.WorkspaceRead,
		),
		func(ctx context.Context, ex usecases.Execution, input workspaceNotificationPreferenceInput) (usecases.Reply[workspaceGeneralView], error) {
			if input.Enabled == nil {
				return usecases.Reply[workspaceGeneralView]{}, fmt.Errorf("%w: enabled is required", usecases.ErrInvalidInput)
			}
			switch input.NotificationType {
			case "security", "workspace", "system":
			default:
				return usecases.Reply[workspaceGeneralView]{}, fmt.Errorf("%w: notificationType is invalid", usecases.ErrInvalidInput)
			}
			if err := s.auth.SetWorkspaceNotificationPreference(ctx, ex.Actor, input.NotificationType, *input.Enabled, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[workspaceGeneralView]{}, settingsUseCaseError(err)
			}
			view, err := s.generalView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[workspaceGeneralView]{}, err
			}
			return usecases.Reply[workspaceGeneralView]{
				Data: view, Summary: "Updated workspace notification preference.",
				Reference: &usecases.Reference{Type: "notification_preference", ID: input.NotificationType, WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPatch,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/general/notification-preferences", DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(workspaceNotificationPreferenceInput)
			preferences, err := s.auth.GetNotificationPreferences(ctx, ex.Actor.UserID, ex.WorkspaceID)
			if err != nil {
				return nil, settingsUseCaseError(err)
			}
			previous := true
			for _, preference := range preferences {
				if preference.Scope == "workspace" && preference.NotificationType == input.NotificationType {
					previous = preference.Enabled
					break
				}
			}
			sum := sha256.Sum256([]byte(fmt.Sprintf("notification-preference:%s:%t", input.NotificationType, previous)))
			return workspacetools.Proposal{
				TargetType: "notification_preference", TargetKey: int64(ex.WorkspaceID),
				TargetSummary:       "Update " + input.NotificationType + " notification preference",
				Consequences:        "Changes only the caller's workspace notification preference for this type.",
				PreconditionHash:    hex.EncodeToString(sum[:]),
				PreconditionSummary: fmt.Sprintf("The current %s preference is %t.", input.NotificationType, previous),
				Arguments:           settingsArguments(input),
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	descriptors = append(descriptors, notification)

	audit, err := usecases.Define(
		settingsMeta(
			"workspace_audit_list_v1", "List workspace audit history",
			"Read the bounded workspace audit history, naming actors only when the caller can also read members.",
			"", "", usecases.RiskRead, identity.AuditRead,
		),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[auditHistoryView], error) {
			history, err := s.auth.ListAuditHistory(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[auditHistoryView]{}, settingsUseCaseError(err)
			}
			emails := map[identity.UserID]string{}
			if len(history) > 0 {
				if members, err := s.auth.ListMembers(ctx, ex.Actor); err == nil {
					for _, member := range members {
						emails[member.UserID] = member.Email
					}
				}
			}
			events := make([]auditHistoryEventView, 0, len(history))
			for _, entry := range history {
				events = append(events, auditHistoryEventView{
					CreatedAt: entry.CreatedAt.Format(time.RFC3339Nano), EventType: entry.EventType,
					ActorUserID: int64(entry.ActorUserID), ActorEmail: emails[entry.ActorUserID],
					AuthMethod: entry.AuthMethod, Action: entry.Action, Outcome: entry.Outcome,
					TargetType: entry.TargetType, TargetLabel: entry.TargetLabel,
					CategoryName: entry.CategoryName, CategoryPreviousName: entry.CategoryPreviousName,
					CategoryNewName: entry.CategoryNewName, AIAction: entry.AIAction,
					Operation: entry.Operation, ApprovalDecision: entry.ApprovalDecision,
					ActionMode: entry.ActionMode, ExceptionUsed: entry.ExceptionUsed,
				})
			}
			return usecases.Reply[auditHistoryView]{
				Data:      auditHistoryView{WorkspaceID: int64(ex.WorkspaceID), Events: events},
				Summary:   fmt.Sprintf("Listed %d audit event(s).", len(events)),
				Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/audit", DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	descriptors = append(descriptors, audit)

	reminderGet, err := usecases.Define(
		settingsMeta(
			"reminder_authority_get_v1", "Read reminder delivery authority",
			"Read the workspace reminder delivery status and active member API tokens by id and name only.",
			"", "", usecases.RiskRead, identity.WorkspaceUpdate,
		),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[reminderAuthorityView], error) {
			view, err := s.reminderView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[reminderAuthorityView]{}, err
			}
			return usecases.Reply[reminderAuthorityView]{
				Data: view, Summary: "Read reminder delivery authority.",
				Reference: &usecases.Reference{Type: "reminder_authority", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/reminder-authority", DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	descriptors = append(descriptors, reminderGet)

	reminderUpdate, err := usecases.Define(
		settingsMetaHighRisk(
			"reminder_authority_update_v1", "Update reminder delivery authority",
			"Save or clear the member API token used for workspace booking reminder delivery.",
			"booking.reminder.authority.update", "Save the previous reminder delivery token or clear the designation.",
			identity.WorkspaceUpdate, usecases.ActionCategoryExternalDelivery,
		),
		func(ctx context.Context, ex usecases.Execution, input reminderAuthorityInput) (usecases.Reply[reminderAuthorityView], error) {
			if s.reminders == nil {
				return usecases.Reply[reminderAuthorityView]{}, errors.New("workspace settings reminder authority is unavailable")
			}
			var token identity.APITokenID
			switch input.Action {
			case "save":
				parsed, err := identity.ParseAPITokenID(strings.TrimSpace(input.TokenID))
				if err != nil || parsed == 0 {
					return usecases.Reply[reminderAuthorityView]{}, fmt.Errorf("%w: tokenId is invalid", usecases.ErrInvalidInput)
				}
				token = parsed
			case "clear":
				token = 0
			default:
				return usecases.Reply[reminderAuthorityView]{}, fmt.Errorf("%w: action must be save or clear", usecases.ErrInvalidInput)
			}
			if err := s.reminders.SetReminderAuthority(ctx, ex.Actor, ex.WorkspaceID, ex.Actor.UserID, token); err != nil {
				if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrNotFound) {
					return usecases.Reply[reminderAuthorityView]{}, fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)
				}
				return usecases.Reply[reminderAuthorityView]{}, err
			}
			view, err := s.reminderView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[reminderAuthorityView]{}, err
			}
			return usecases.Reply[reminderAuthorityView]{
				Data: view, Summary: "Updated reminder delivery authority.",
				Reference: &usecases.Reference{Type: "reminder_authority", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/reminder-authority", DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			if s.reminders == nil {
				return nil, errors.New("workspace settings reminder authority is unavailable")
			}
			input := value.(reminderAuthorityInput)
			status, err := s.reminders.ReminderStatus(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return nil, settingsUseCaseError(err)
			}
			sum := sha256.Sum256([]byte(fmt.Sprintf("reminder-authority:%t:%t", status.Configured, status.Enabled)))
			return workspacetools.Proposal{
				TargetType: "reminder_authority", TargetKey: int64(ex.WorkspaceID),
				TargetSummary:       "Update reminder delivery authority",
				Consequences:        "Changes the API token used to deliver booking reminders for the workspace.",
				PreconditionHash:    hex.EncodeToString(sum[:]),
				PreconditionSummary: fmt.Sprintf("Reminder delivery is configured=%t enabled=%t.", status.Configured, status.Enabled),
				Arguments:           settingsArguments(input),
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	descriptors = append(descriptors, reminderUpdate)

	return descriptors, nil
}
