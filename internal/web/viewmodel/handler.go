package viewmodel

import (
	"encoding/json"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	catalogscheduling "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	"example.com/dynamis-code/apps-template/internal/transactions"
	"example.com/dynamis-code/apps-template/internal/webhooks"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
	"time"
)

type TimelineDraft struct {
	Type, Channel, Text, Corrects string
}
type SchedulingBooking struct {
	ID           catalogscheduling.BookingID
	Start, End   time.Time
	EntryName    string
	Status       catalogscheduling.BookingStatus
	EngagementID *engagement.ID
}

type PageData struct {
	EmailSettings              workspaceemail.Settings
	EmailSaved                 bool
	EmailLoginReason           string
	MCPConsent                 *McpConsentView
	Locale                     string
	Theme                      string
	ReturnPath                 string
	Catalog                    *i18n.Catalog
	Title                      string
	NavPage                    string
	NavSection                 string
	Error                      string
	CSRF                       string
	Workspace                  identity.WorkspaceSummary
	Workspaces                 []identity.WorkspaceSummary
	WorkspacePaths             map[identity.WorkspaceID]string
	NavPaths                   map[string]string
	CurrentUserID              identity.UserID
	OwnershipTransfers         []identity.OwnershipTransferRequest
	NotificationWarning        bool
	OwnershipAccepted          bool
	MembershipLeft             bool
	CanViewWorkspaceRoles      bool
	ClientsNavPath             string
	SingleWorkspace            bool
	DefaultWorkspaceHref       string
	Clients                    []clients.Client
	ClientListEmpty            bool
	Client                     clients.Client
	Engagements                []engagement.Engagement
	EngagementBookings         map[engagement.ID][]SchedulingBooking
	Activity                   []engagement.ActivityEntry
	ActivityPrevious           string
	ActivityNext               string
	EngagementDashboard        *engagement.DashboardPage
	DashboardPrevious          string
	DashboardNext              string
	EngagementStages           []engagement.Stage
	OpenEngagementStages       []engagement.Stage
	EngagementName             string
	EngagementStage            string
	StageDraftName             string
	StageDraftKind             string
	StageLabelDraft            string
	EngagementAssignee         string
	EngagementOwner            string
	ActionConflictText         string
	ActionDraftVersion         string
	EngagementQuoteDraft       engagement.Quote
	ActionConflictDueDate      string
	ActionConflictClear        bool
	EngagementOwnerError       bool
	EngagementQuoteStatusError bool
	EngagementQuoteAmountError bool
	EngagementQuoteDateError   bool
	EngagementActionTextError  bool
	EngagementActionDateError  bool
	EngagementOwnerUnavailable bool
	EngagementMembers          []identity.MemberSummary
	AgreementFiles             []appfiles.File
	AgreementFilesTotal        int
	AgreementFilesAvailable    bool
	AgreementFilesPager        ListPager
	AgreementSelectedFile      string
	AgreementDraftFile         string
	AgreementDraftRecorded     bool
	EngagementEnabled          bool
	EngagementLabel            string
	EngagementNotes            string
	EngagementNotesRevision    string
	ClientValues               []ClientValueRow
	ClientTimeline             []clients.TimelineEntry
	TimelinePage               int
	TimelineCorrectionPages    map[clients.TimelineEntryID]int
	TimelineCorrectionResults  []clients.TimelineEntry
	TimelineCorrectionQuery    string
	TimelineCorrectionPage     int
	TimelineCorrectionHasMore  bool
	ClientTransactions         []transactions.Entry
	ClientTransactionsPage     int
	CanReadClientTransactions  bool
	TimelineDraft              TimelineDraft
	ClientDraft                clients.Input
	ClientEditRejected         bool
	ClientInlineField          string
	ClientInlineValue          string
	ClientInlineVersion        string
	ClientValueDraftField      string
	ClientValueDraft           string
	ClientFields               []ClientFieldRow
	FieldDraft                 clients.FieldInput
	CanManageFields            bool
	CanReadClientFields        bool
	CanCreateClientFields      bool
	CanArchiveClientFields     bool
	CanRestoreClientFields     bool
	CanDeleteClientFields      bool
	IntakeEnabled              bool
	IntakeActive               bool
	IntakeReady                bool
	IntakeLink                 string
	IntakeUnavailable          bool
	FieldsPath                 string
	CanEditClients             bool
	CanReadClients             bool
	CanCreateClients           bool
	CanUpdateClients           bool
	CanArchiveClients          bool
	CanRestoreClients          bool
	CanDeleteClients           bool
	ClientsEnabled             bool
	CatalogEnabled             bool
	TransactionsEnabled        bool
	SchedulingEnabled          bool
	ErrorKey                   string
	Files                      []appfiles.File
	FilesEnabled               bool
	ClientQuery                ClientQueryForm
	ClientQueryFields          []clients.Field
	ListColumns                []ListColumn
	ListRows                   []ListRow
	ListTotal                  int
	// ListStart is the 1-based position of the page's first row; zero when the list does not track it.
	ListStart int
	// ListPager is the list's page navigation.
	ListPager ListPager
	// TopbarTitleKey names the page title shown in the top bar; empty shows none.
	TopbarTitleKey          string
	IsMembersList           bool
	IsFilesList             bool
	MemberListQuery         MemberListQuery
	MemberTotal             int
	CanAssignWorkspaceRoles bool
	MemberWorkspaceRoles    map[identity.MemberID][]string
	FileListQuery           FileListQuery
	FileMinSize             string
	FileMaxSize             string
	Filter                  ListFilterView
	ClientPreservedQuery    []ClientHiddenField
	ListPreservedQuery      []ClientHiddenField
	// ListLive makes the list's search update the results region in place.
	ListLive bool
	// ListSelectable adds a selection column and the bulk bar to a list whose rows can be acted on together.
	ListSelectable bool
	// ListFragment is set when the page is the results fragment of a live list, which also refreshes the
	// controls whose links depend on the search.
	ListFragment bool
	// ListSearch is the search text of the list on the page, highlighted in its cells.
	ListSearch string
	// Saved views: the list's views, the query a new view would save, where the view routes live, and whether this
	// list can save (and why not, when archived clients are showing).
	ListViews     []ListViewOption
	ListViewQuery string
	ListViewBase  string
	ListViewRoute string
	// ArchivedClientCount is shown on the footer link to archived clients.
	ArchivedClientCount              int
	ListViewCanShare                 bool
	ListViewSaveReason               string
	HasVisibleClientColumns          bool
	HasClientFilters                 bool
	ClearClientFiltersPath           string
	ClientQuerySuffix                string
	ClientReturnQuery                string
	EngagementReturn                 string
	HiddenClientSort                 string
	HiddenClientSortLabelKey         string
	CreateKey                        string
	NewTitle                         string
	ToastKey                         string
	CurrentPath                      string
	CurrentSessionID                 string
	Email                            string
	UserLocale                       string
	Saved                            bool
	WorkspaceName                    string
	WorkspaceLocale                  string
	SetupTokenRequired               bool
	Members                          []identity.MemberSummary
	MemberProcessed                  bool
	Invitations                      []identity.Invitation
	InvitationRoles                  []identity.WorkspaceRole
	InvitationEmail                  string
	InvitationLifetime               string
	InvitationReplacement            string
	InvitationDraftRole              identity.Role
	InvitationDraftRoleIDs           map[identity.WorkspaceRoleID]bool
	InvitationCanAdmin               bool
	InvitationCanRead                bool
	InvitationProcessed              bool
	InvitationCanCreate              bool
	InvitationCanResend              bool
	InvitationCanDelete              bool
	Tokens                           []identity.APIToken
	TokenScopes                      []identity.RoleCatalogEntry
	TokenDraft                       bool
	TokenName                        string
	TokenExpiry                      string
	TokenSelectedScopes              map[identity.Permission]bool
	Sessions                         []identity.Session
	AuditHistory                     []identity.AuditHistoryEntry
	AuditActorEmails                 map[identity.UserID]string
	AuditLazy                        bool
	Profile                          identity.UserProfile
	NotificationPreferences          []identity.NotificationPreference
	AccountNotificationDraft         struct{ Type, Enabled string }
	WorkspaceNotificationPreferences []identity.NotificationPreference
	Notifications                    []identity.Notification
	NotificationCursor               string
	UnreadNotifications              int
	PasswordResetSecret              string
	PasswordResetCompleted           bool
	CurrentAuthMethod                string
	OIDCProviders                    []identity.OIDCProviderInfo
	Invitation                       identity.Invitation
	InvitationSecret                 string
	InvitationAuthenticated          bool
	InvitationURL                    string
	TokenSecret                      string
	SCIMEndpoint                     string
	SCIMTokenSecret                  string
	SCIMDefaultRole                  identity.WorkspaceRoleID
	SCIMDefaultRoles                 []identity.WorkspaceRole
	DeliveryWarning                  string
	CanManage                        bool
	CanReadWorkspaceSettings         bool
	CanCreateWorkspace               bool
	IsInstanceAdmin                  bool
	CanTransfer                      bool
	CanShare                         bool
	PublicShareURL                   string
	ReturnTo                         string
	MFAChallenge                     string
	MFAOptions                       json.RawMessage
	MFAError                         string
	TOTPEnrollment                   *identity.TOTPEnrollment
	MFARecoveryCodes                 []string
	Passkeys                         []identity.Passkey
	MFAStatus                        identity.MFAStatus
	CanReadWebhook                   bool
	CanReadWorkspaceEmail            bool
	CanCreateWebhook                 bool
	CanDeleteWebhook                 bool
	CanRotateWebhook                 bool
	CanUpdateWorkspaceEmail          bool
	CanCreateEngagement              bool
	CanUpdateEngagement              bool
	CanReadEngagementStages          bool
	CanCreateEngagementStage         bool
	CanUpdateEngagementStage         bool
	CanArchiveEngagementStage        bool
	EngagementCanUpdate              map[engagement.ID]bool
	Webhooks                         []webhooks.Webhook
	SelectedWebhook                  webhooks.Webhook
	WebhookDeliveries                []webhooks.Delivery
	WebhookSecret                    string
	WebhookSecretKeyConfigured       bool
	WebhookReadbackFailed            bool
	WebhookCreateNonce               string
	WebhookDraftName                 string
	WebhookDraftURL                  string
	WebhookDraftEvents               map[string]bool
	WebhookRotateNonce               string
	WebhookRotateNonces              map[webhooks.WebhookID]string
}

type FileListQuery struct {
	Search, MIME, Sort     string
	MinSize, MaxSize       int64
	HasMinSize, HasMaxSize bool
	Match                  string
	Filter                 ListFilterInput
	Limit                  int
	Page                   int
}
