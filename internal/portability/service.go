package portability

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

var (
	ErrLimit = errors.New("workspace export limit reached")
)

const FormatVersion = "dynamis-code.workspace/v1"

type Export struct {
	FormatVersion    string            `json:"formatVersion"`
	ExportedAt       time.Time         `json:"exportedAt"`
	Workspace        Workspace         `json:"workspace"`
	Members          []Member          `json:"members"`
	EngagementStages []EngagementStage `json:"engagementStages"`
	// ClientExport adds the additive client keys. It is nil, and the keys are
	// absent, unless a ClientSource is wired (the Clients profile).
	*ClientExport
	AuditEvents []AuditEvent `json:"auditEvents"`
	Excluded    []string     `json:"excluded"`
	Warnings    []string     `json:"warnings"`
}

// ClientSource supplies the client section of an export. The Clients module
// attaches its implementation after Core constructs the shared exporter.
type ClientSource interface {
	ExportClients(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, limit int) (ClientExport, error)
}

// Source contributes authorized, additive sections within the export transaction.
type Source interface {
	ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, limit int) (map[string]any, int, error)
}

// ClientExport is the additive client section of dynamis-code.workspace/v1.
// Its keys are documented in docs/contracts/data-lifecycle.md.
type ClientExport struct {
	Clients                  []ClientRecord            `json:"clients"`
	ClientTimeline           []ClientTimelineEntry     `json:"clientTimeline"`
	CommunicationPreferences []CommunicationPreference `json:"communicationPreferences"`
	EmailDispatches          []EmailDispatch           `json:"emailDispatches"`
	OutboundMessages         []OutboundMessage         `json:"outboundMessages"`
	FollowUps                []FollowUp                `json:"followUps"`
	FollowUpSettings         []FollowUpSettings        `json:"followUpSettings"`
	ClientFields             []ClientField             `json:"clientFields"`
	ClientFieldOptions       []ClientFieldOption       `json:"clientFieldOptions"`
	Engagements              []EngagementRecord        `json:"engagements"`
	EngagementNextActions    []EngagementNextAction    `json:"engagementNextActions"`
	EngagementActionHistory  []EngagementActionHistory `json:"engagementActionHistory"`
	EngagementStageHistory   []EngagementStageHistory  `json:"engagementStageHistory"`
}

// The client record types are declared here, not in the Clients package, so
// this package does not import internal/clients. The generator prunes that
// package from apps without the Clients profile, and the export ships in every
// app. IDs are short IDs.

// EmailDispatch is one authorized outbound email record. Tokens, hashes,
// credentials and message bodies are never exported.
type EmailDispatch struct {
	ID                string     `json:"id"`
	ClientID          string     `json:"clientId"`
	Purpose           string     `json:"purpose"`
	Channel           string     `json:"channel"`
	Template          string     `json:"template"`
	SourceType        string     `json:"sourceType"`
	SourceID          int64      `json:"sourceId"`
	SourceVersion     string     `json:"sourceVersion"`
	RecipientAddress  string     `json:"recipientAddress"`
	GrantVersion      int64      `json:"grantVersion"`
	Status            string     `json:"status"`
	AttemptCount      int        `json:"attemptCount"`
	LastError         string     `json:"lastError"`
	ProviderMessageID string     `json:"providerMessageId"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
	FirstAttemptAt    *time.Time `json:"firstAttemptAt"`
	LastAttemptAt     *time.Time `json:"lastAttemptAt"`
	CompletedAt       *time.Time `json:"completedAt"`
}

// OutboundMessage is one authorized staff-authored client message. Request
// keys, idempotency keys, tokens and hashes are never exported.
type OutboundMessage struct {
	ID                    string     `json:"id"`
	ClientID              string     `json:"clientId"`
	Purpose               string     `json:"purpose"`
	Channel               string     `json:"channel"`
	RecipientAddress      string     `json:"recipientAddress"`
	Subject               string     `json:"subject"`
	Body                  string     `json:"body"`
	GrantVersion          int64      `json:"grantVersion"`
	DispatchID            string     `json:"dispatchId"`
	Status                string     `json:"status"`
	AttemptCount          int        `json:"attemptCount"`
	LastError             string     `json:"lastError"`
	ProviderMessageID     string     `json:"providerMessageId"`
	CreatedAt             time.Time  `json:"createdAt"`
	UpdatedAt             time.Time  `json:"updatedAt"`
	FirstAttemptAt        *time.Time `json:"firstAttemptAt"`
	LastAttemptAt         *time.Time `json:"lastAttemptAt"`
	CompletedAt           *time.Time `json:"completedAt"`
	ReconciledAt          *time.Time `json:"reconciledAt"`
	ReconciliationOutcome string     `json:"reconciliationOutcome"`
	ReconciliationNote    string     `json:"reconciliationNote"`
}

// FollowUp is one authorized consented follow-up request. Request keys,
// idempotency keys, tokens, hashes and credentials are never exported.
type FollowUp struct {
	ID                string     `json:"id"`
	ClientID          string     `json:"clientId"`
	EventType         string     `json:"eventType"`
	EventID           string     `json:"eventId"`
	BookingID         string     `json:"bookingId"`
	EventLabel        string     `json:"eventLabel"`
	Purpose           string     `json:"purpose"`
	Channel           string     `json:"channel"`
	Template          string     `json:"template"`
	TemplateRevision  int64      `json:"templateRevision"`
	RecipientAddress  string     `json:"recipientAddress"`
	Subject           string     `json:"subject"`
	Body              string     `json:"body"`
	ScheduledAt       time.Time  `json:"scheduledAt"`
	Status            string     `json:"status"`
	Reason            string     `json:"reason"`
	AttemptCount      int        `json:"attemptCount"`
	ProviderMessageID string     `json:"providerMessageId"`
	DispatchID        string     `json:"dispatchId"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
	FirstAttemptAt    *time.Time `json:"firstAttemptAt"`
	LastAttemptAt     *time.Time `json:"lastAttemptAt"`
	CompletedAt       *time.Time `json:"completedAt"`
	CanceledAt        *time.Time `json:"canceledAt"`
}

// FollowUpSettings is the workspace-approved follow-up template and enablement.
type FollowUpSettings struct {
	Enabled   bool             `json:"enabled"`
	Template  string           `json:"template"`
	Revision  int64            `json:"revision"`
	Subject   string           `json:"subject"`
	Body      string           `json:"body"`
	UpdatedAt time.Time        `json:"updatedAt"`
	UpdatedBy *identity.UserID `json:"updatedBy,omitempty"`
}

type CommunicationPreference struct {
	Version       int64            `json:"version"`
	ClientID      string           `json:"clientId"`
	ActorID       *identity.UserID `json:"actorId"`
	Purpose       string           `json:"purpose"`
	Channel       string           `json:"channel"`
	Decision      string           `json:"decision"`
	Source        string           `json:"source"`
	PolicyVersion string           `json:"policyVersion"`
	Wording       string           `json:"wording"`
	Address       string           `json:"address"`
	CreatedAt     time.Time        `json:"createdAt"`
}

type ClientTimelineEntry struct {
	ID         string           `json:"id"`
	ClientID   string           `json:"clientId"`
	AuthorID   *identity.UserID `json:"authorId"`
	Type       string           `json:"type"`
	Channel    string           `json:"channel"`
	Direction  string           `json:"direction,omitempty"`
	Text       string           `json:"text"`
	CorrectsID *string          `json:"correctsId"`
	CreatedAt  time.Time        `json:"createdAt"`
}

// ClientRecord is one client. CustomValues is keyed by field short ID.
type ClientRecord struct {
	ID                   string               `json:"id"`
	WorkspaceID          identity.WorkspaceID `json:"workspaceId"`
	CreatedByUserID      *identity.UserID     `json:"createdByUserId"`
	DisplayName          string               `json:"displayName"`
	Email                string               `json:"email"`
	Phone                string               `json:"phone"`
	Notes                string               `json:"notes"`
	ArchivedAt           *time.Time           `json:"archivedAt"`
	IntakeConsentedAt    *time.Time           `json:"intakeConsentedAt"`
	IntakeConsentText    *string              `json:"intakeConsentText"`
	IntakeConsentVersion *string              `json:"intakeConsentVersion"`
	PossibleDuplicate    bool                 `json:"possibleDuplicate"`
	Version              int64                `json:"version"`
	CreatedAt            time.Time            `json:"createdAt"`
	UpdatedAt            time.Time            `json:"updatedAt"`
	CustomValues         map[string]string    `json:"customValues"`
}

// ClientField is a workspace-defined custom field, archived ones included.
type ClientField struct {
	ID          string               `json:"id"`
	WorkspaceID identity.WorkspaceID `json:"workspaceId"`
	Label       string               `json:"label"`
	Type        string               `json:"type"`
	ArchivedAt  *time.Time           `json:"archivedAt"`
	CreatedAt   time.Time            `json:"createdAt"`
	UpdatedAt   time.Time            `json:"updatedAt"`
}

// ClientFieldOption is one choice of a single-choice client field.
type ClientFieldOption struct {
	ID        string    `json:"id"`
	FieldID   string    `json:"fieldId"`
	Label     string    `json:"label"`
	CreatedAt time.Time `json:"createdAt"`
}

type Workspace struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Locale    string    `json:"locale"`
	CreatedAt time.Time `json:"createdAt"`
}

type Member struct {
	UserID    identity.UserID `json:"userId"`
	Email     string          `json:"email"`
	Role      identity.Role   `json:"role"`
	CreatedAt time.Time       `json:"createdAt"`
}

type AuditEvent struct {
	ID            string               `json:"id"`
	EventType     string               `json:"eventType"`
	ActorUserID   string               `json:"actorUserId,omitempty"`
	AuthMethod    string               `json:"authMethod"`
	WorkspaceID   identity.WorkspaceID `json:"workspaceId,omitempty"`
	TargetType    string               `json:"targetType"`
	TargetID      string               `json:"targetId,omitempty"`
	Action        string               `json:"action"`
	Outcome       string               `json:"outcome"`
	RequestID     string               `json:"requestId,omitempty"`
	SourceAddress string               `json:"sourceAddress,omitempty"`
	Metadata      json.RawMessage      `json:"metadata"`
	CreatedAt     time.Time            `json:"createdAt"`
}

type Service struct {
	db         *sql.DB
	driver     config.DatabaseDriver
	identity   *identity.Service
	clients    ClientSource
	sources    []Source
	maxRecords int
	maxBytes   int
	now        func() time.Time
}

// NewService constructs the shared exporter. Apps without Clients pass nil and
// omit the client section; the Clients module may attach a source with SetClientSource.
func NewService(
	db *sql.DB,
	driver config.DatabaseDriver,
	identityService *identity.Service,
	maxRecords int,
	maxBytes int,
	clients ClientSource,
) *Service {
	return &Service{
		db: db, driver: driver, identity: identityService,
		maxRecords: maxRecords, maxBytes: maxBytes,
		clients: clients, now: time.Now,
	}
}

func (s *Service) SetClientSource(source ClientSource) {
	s.clients = source
}

func (s *Service) AddSource(source Source) {
	s.sources = append(s.sources, source)
}

func (s *Service) Export(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	audit identity.AuditContext,
) ([]byte, error) {
	catalog, catalogErr := s.identity.ListWorkspaceRoleCatalog(ctx, actor)
	if catalogErr != nil && !errors.Is(catalogErr, identity.ErrForbidden) {
		return nil, catalogErr
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	exportPlan, err := s.identity.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "exports:create")
	if err != nil {
		return nil, err
	}
	if !exportPlan.Allows(identity.ResourceAttributes{}) {
		return nil, identity.ErrForbidden
	}
	plans := make(map[identity.Permission]identity.ResourceAccessPlan)
	access := func(permission identity.Permission) error {
		plan, err := s.identity.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, permission)
		if errors.Is(err, identity.ErrForbidden) {
			plan, err = s.identity.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspaceID, permission)
		}
		if err != nil && !errors.Is(err, identity.ErrForbidden) {
			return err
		}
		plans[permission] = plan
		return nil
	}
	for _, permission := range []identity.Permission{"members:read", "engagement_stages:read", "audit:read", "workspace:read", "clients:read", "engagements:read", "files:read"} {
		if err := access(permission); err != nil {
			return nil, err
		}
	}
	membersRead := plans["members:read"].Allows(identity.ResourceAttributes{})
	stagesRead := plans["engagement_stages:read"].Allows(identity.ResourceAttributes{})
	auditRead := plans["audit:read"].Allows(identity.ResourceAttributes{})
	workspaceRead := plans["workspace:read"].Allows(identity.ResourceAttributes{})
	clientPlan := plans["clients:read"]
	engagementPlan := plans["engagements:read"]
	fileRead := plans["files:read"].Allows(identity.ResourceAttributes{})
	safeAudit := catalogErr == nil && len(catalog) > 0
	for _, entry := range catalog {
		if !safeAudit {
			break
		}
		if _, ok := plans[entry.Permission]; !ok {
			if err := access(entry.Permission); err != nil {
				return nil, err
			}
		}
		safeAudit = plans[entry.Permission].Allows(identity.ResourceAttributes{})
	}
	result := Export{
		FormatVersion: FormatVersion, ExportedAt: s.now().UTC(),
		Members: []Member{}, AuditEvents: []AuditEvent{},
		Warnings: []string{"File contents are excluded from this export. File-reference metadata may be included; back up files separately."},
		Excluded: []string{
			"credentials", "sessions", "apiTokens", "externalIdentities", "reservationCheckinCodes",
			"invitations", "oidcTransactions", "idempotencyRecords", "realtimeReplay",
			"notifications", "notificationPreferences",
			"webhooks", "webhookDeliveries", "backgroundJobs",
			"privateAssistantConversations", "assistantConversationContent",
			"assistantRunEvents", "assistantApprovals", "assistantToolActivity",
			"assistantDelegations", "assistantProviderCredentials",
			"assistantDeletionTombstones", "fileBytes",
		},
	}
	if s.clients == nil {
		result.Excluded = append(result.Excluded, "clientTimelineEntries")
	}
	var createdAt string
	var workspaceKey identity.WorkspaceID
	if err := s.queryRow(ctx, tx,
		"SELECT id, name, locale, created_at FROM workspaces WHERE id = ?", workspaceID,
	).Scan(&workspaceKey, &result.Workspace.Name, &result.Workspace.Locale, &createdAt); err != nil {
		return nil, err
	}
	result.Workspace.ID = workspaceKey.String()
	result.Workspace.CreatedAt, err = parseTime(createdAt)
	if err != nil {
		return nil, err
	}
	if !workspaceRead {
		result.Workspace.Name, result.Workspace.Locale = "", ""
		result.Workspace.CreatedAt = time.Time{}
	}
	if membersRead {
		if result.Members, err = s.members(ctx, tx, workspaceID); err != nil {
			return nil, err
		}
	}
	result.EngagementStages = []EngagementStage{}
	if stagesRead {
		if result.EngagementStages, err = s.engagementStages(ctx, tx, workspaceID); err != nil {
			return nil, err
		}
	}
	if s.clients != nil {
		section, err := s.clients.ExportClients(ctx, tx, actor, workspaceID, s.maxRecords+1)
		if err != nil {
			return nil, err
		}
		filter, args := engagementExportFilter(clientPlan, engagementPlan)
		section.Engagements, err = s.engagements(ctx, tx, workspaceID, filter, args)
		if err != nil {
			return nil, err
		}
		section.EngagementNextActions, err = s.engagementNextActions(ctx, tx, workspaceID, filter, args)
		if err != nil {
			return nil, err
		}
		section.EngagementActionHistory, err = s.engagementActionHistory(ctx, tx, workspaceID, filter, args)
		if err != nil {
			return nil, err
		}
		section.EngagementStageHistory, err = s.engagementStageHistory(ctx, tx, workspaceID, filter, args)
		if err != nil {
			return nil, err
		}
		stageIDs := make(map[string]bool, len(result.EngagementStages))
		for _, stage := range result.EngagementStages {
			stageIDs[stage.ID] = true
		}
		validStage := func(stageID string) bool {
			return stagesRead && (stageIDs[stageID] || len(result.EngagementStages) > s.maxRecords)
		}
		for i := range section.Engagements {
			e := &section.Engagements[i]
			if !validStage(e.StageID) {
				return nil, identity.ErrForbidden
			}
			if !membersRead && e.AssigneeID != nil && *e.AssigneeID != actor.UserID {
				e.AssigneeID = nil
			}
			if e.AgreementFileID != nil {
				if !fileRead {
					return nil, identity.ErrForbidden
				}
				key, err := id.DecodeKey(id.TypeFile, *e.AgreementFileID)
				if err != nil {
					return nil, identity.ErrForbidden
				}
				var found int
				err = s.queryRow(ctx, tx, `SELECT 1 FROM files WHERE workspace_id = ? AND id = ? AND status = 'ready'`, workspaceID, key).Scan(&found)
				if errors.Is(err, sql.ErrNoRows) {
					return nil, identity.ErrForbidden
				}
				if err != nil {
					return nil, err
				}
			}
		}
		for i := range section.EngagementNextActions {
			a := &section.EngagementNextActions[i]
			if !membersRead && a.OwnerID != nil && *a.OwnerID != actor.UserID {
				a.OwnerID = nil
			}
		}
		for i := range section.EngagementActionHistory {
			a := &section.EngagementActionHistory[i]
			if !membersRead && a.OwnerID != nil && *a.OwnerID != actor.UserID {
				a.OwnerID = nil
			}
			if !membersRead && a.ActorUserID != nil && *a.ActorUserID != actor.UserID {
				a.ActorUserID = nil
			}
		}
		for i := range section.EngagementStageHistory {
			h := &section.EngagementStageHistory[i]
			if !membersRead && h.ActorUserID != actor.UserID {
				h.ActorUserID = 0
			}
			if !validStage(h.FromStageID) || !validStage(h.ToStageID) {
				return nil, identity.ErrForbidden
			}
		}
		result.ClientExport = &section
	}
	if auditRead {
		if result.AuditEvents, err = s.auditEvents(ctx, tx, workspaceID); err != nil {
			return nil, err
		}
		for i := range result.AuditEvents {
			event := &result.AuditEvents[i]
			if !membersRead && event.ActorUserID != actor.UserID.String() {
				event.ActorUserID = ""
			}
			if !safeAudit {
				event.TargetID = ""
				event.Metadata = json.RawMessage("{}")
			}
		}
	}
	records := 1 + len(result.Members) + len(result.AuditEvents) + len(result.EngagementStages)
	if result.ClientExport != nil {
		records += len(result.Clients) + len(result.ClientTimeline) + len(result.CommunicationPreferences) + len(result.EmailDispatches) + len(result.OutboundMessages) + len(result.FollowUps) + len(result.FollowUpSettings) + len(result.ClientFields) + len(result.ClientFieldOptions) + len(result.Engagements) + len(result.EngagementNextActions) + len(result.EngagementActionHistory) + len(result.EngagementStageHistory)
	}
	base, encodeErr := json.Marshal(result)
	if encodeErr != nil {
		return nil, encodeErr
	}
	var sections map[string]json.RawMessage
	if err := json.Unmarshal(base, &sections); err != nil {
		return nil, err
	}
	overLimit := records > s.maxRecords
	for _, source := range s.sources {
		if overLimit {
			break
		}
		values, count, err := source.ExportSection(ctx, tx, actor, workspaceID, s.maxRecords-records+1)
		if errors.Is(err, ErrLimit) {
			overLimit = true
			break
		}
		if err != nil {
			return nil, err
		}
		records += count
		if records > s.maxRecords {
			overLimit = true
			break
		}
		for key, value := range values {
			if _, exists := sections[key]; exists {
				return nil, fmt.Errorf("duplicate workspace export section %q", key)
			}
			sections[key], err = json.Marshal(value)
			if err != nil {
				return nil, err
			}
		}
	}
	encoded, encodeErr := json.Marshal(sections)
	if overLimit || (encodeErr == nil && len(encoded) > s.maxBytes) {
		if err := s.recordAudit(ctx, tx, actor, workspaceID, "failure", audit, result.ExportedAt); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return nil, ErrLimit
	}
	if encodeErr != nil {
		return nil, encodeErr
	}
	if err := s.recordAudit(ctx, tx, actor, workspaceID, "success", audit, result.ExportedAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return encoded, nil
}

func (s *Service) members(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID) ([]Member, error) {
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT m.user_id, u.email, m.role, m.created_at
		FROM workspace_members m JOIN users u ON u.id = m.user_id
		WHERE m.workspace_id = ? ORDER BY m.created_at, m.user_id LIMIT ?
	`), workspaceID, s.maxRecords+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Member, 0)
	for rows.Next() {
		var value Member
		var createdAt string
		if err := rows.Scan(&value.UserID, &value.Email, &value.Role, &createdAt); err != nil {
			return nil, err
		}
		value.CreatedAt, err = parseTime(createdAt)
		if err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

func (s *Service) auditEvents(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID) ([]AuditEvent, error) {
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT id, event_type, actor_user_id, auth_method, workspace_id,
			target_type, target_key, action, outcome, request_id,
			source_address, metadata, created_at
		FROM audit_events WHERE workspace_id = ? ORDER BY created_at, id LIMIT ?
	`), workspaceID, s.maxRecords+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]AuditEvent, 0)
	for rows.Next() {
		var value AuditEvent
		var actor sql.NullInt64
		var target sql.NullInt64
		var requestID, source sql.NullString
		var scope sql.NullInt64
		var metadata, createdAt string
		var key int64
		if err := rows.Scan(
			&key, &value.EventType, &actor, &value.AuthMethod, &scope,
			&value.TargetType, &target, &value.Action, &value.Outcome, &requestID,
			&source, &metadata, &createdAt,
		); err != nil {
			return nil, err
		}
		value.ID = id.EncodeKey(id.TypeAuditEvent, key)
		if actor.Valid {
			value.ActorUserID = identity.UserID(actor.Int64).String()
		}
		if target.Valid {
			// The short ID is derived from the row's type and key; key-less targets have none.
			value.TargetID = id.EncodeKey(id.TypeCode(value.TargetType), target.Int64)
		}
		if scope.Valid {
			value.WorkspaceID = identity.WorkspaceID(scope.Int64)
		}
		value.RequestID, value.SourceAddress = requestID.String, source.String
		if !json.Valid([]byte(metadata)) {
			return nil, errors.New("audit metadata is invalid")
		}
		value.Metadata = json.RawMessage(metadata)
		value.CreatedAt, err = parseTime(createdAt)
		if err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

func (s *Service) recordAudit(
	ctx context.Context,
	tx *sql.Tx,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	outcome string,
	audit identity.AuditContext,
	now time.Time,
) error {
	return s.identity.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "workspace.exported", ActorUserID: actor.UserID,
		AuthMethod: actor.AuthMethod, WorkspaceID: workspaceID,
		TargetType: "workspace", TargetKey: int64(workspaceID), Action: "workspace.export",
		Outcome: outcome, RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata: fmt.Sprintf(`{"format_version":%q}`, FormatVersion), CreatedAt: now,
	})
}

func (s *Service) bind(query string) string {
	return database.Rebind(s.driver, query)
}

func (s *Service) queryRow(ctx context.Context, tx *sql.Tx, query string, args ...any) *sql.Row {
	return tx.QueryRowContext(ctx, s.bind(query), args...)
}

func parseTime(value string) (time.Time, error) {
	return time.Parse(time.RFC3339Nano, value)
}
