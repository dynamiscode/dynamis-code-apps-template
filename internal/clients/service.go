// Package clients owns client records: the four common fields, validation,
// authorization, and audit. Custom fields arrive in later tickets.
package clients

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

var (
	ErrInvalidInput        = errors.New("client input is invalid")
	ErrDisplayNameRequired = fmt.Errorf("%w: display name is required", ErrInvalidInput)
	ErrInvalidEmail        = fmt.Errorf("%w: email is invalid", ErrInvalidInput)
	ErrNotFound            = errors.New("client not found")
	ErrPreconditionFailed  = errors.New("client version does not match")
	ErrHasFinancialRecords = errors.New("client has linked financial records and can only be archived")
)

const (
	maxDisplayNameRunes = 200
	maxEmailBytes       = 254
	maxPhoneRunes       = 50
	maxNotesRunes       = 5000
)

type Client struct {
	ID                ClientID             `json:"id"`
	WorkspaceID       identity.WorkspaceID `json:"workspaceId"`
	CreatedByUserID   *identity.UserID     `json:"createdByUserId"`
	DisplayName       string               `json:"displayName"`
	Email             string               `json:"email"`
	Phone             string               `json:"phone"`
	Notes             string               `json:"notes"`
	PossibleDuplicate bool                 `json:"possibleDuplicate"`
	ArchivedAt        *time.Time           `json:"archivedAt"`
	Version           int64                `json:"version"`
	CreatedAt         time.Time            `json:"createdAt"`
	UpdatedAt         time.Time            `json:"updatedAt"`
}

// MaxListPage bounds the page number, so the row offset (page minus one, times the limit) stays a small integer.
const MaxListPage = 1000000

type ListInput struct {
	// Page is 1-based. Limit rows make a page; a page past the end is empty.
	Page    int
	Limit   int
	Sort    SortInput
	Filters []FilterInput
	// Search matches text in any common text field or active custom field. It always combines with AND.
	Search string
	// Match is MatchAll when empty or MatchAll, or MatchAny to join the filters with OR.
	Match string
	// Archived is ArchivedActive when empty, ArchivedOnly, or ArchivedAll.
	Archived string
}

// Page is one numbered page of clients. Total counts every client the filters match, across all pages.
type Page struct {
	Clients []Client `json:"clients"`
	Total   int      `json:"total"`
	Page    int      `json:"page"`
	// Facets holds per-dimension counts over the full filtered set under the
	// same read plan (UNBLOCK-A8): "archived" (active/archived values, own
	// selector excluded) plus one dimension per readable single-choice or
	// yes/no custom field (its short ID, own filters excluded, "" for unset).
	// Custom dimensions are omitted when the caller lacks client_fields:read
	// (degraded-empty). json:"-" keeps the public API shape unchanged; the
	// private UI handler maps facets explicitly.
	Facets map[string][]FacetCount `json:"-"`
}

// FacetCount is one value's count within a facet dimension.
type FacetCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// Input carries the common fields. Email, phone, and notes may be empty.
type Input struct {
	DisplayName string
	Email       string
	Phone       string
	Notes       string
}

// UpdateInput changes only the fields it sets. Nil leaves a field as it was.
type UpdateInput struct {
	DisplayName *string
	Email       *string
	Phone       *string
	Notes       *string
}

// EventPublisher writes a webhook event inside the caller's transaction. The
// webhooks service implements it.
type EventPublisher interface {
	PublishInTx(context.Context, *sql.Tx, identity.WorkspaceID, string, []byte, time.Time, int64) error
}

type Service struct {
	db                          *sql.DB
	driver                      config.DatabaseDriver
	auth                        *identity.Service
	now                         func() time.Time
	maxFields                   int
	publisher                   EventPublisher
	emailChange                 func(context.Context, *sql.Tx, identity.WorkspaceID, ClientID) error
	emailChangeHooks            []func(context.Context, *sql.Tx, identity.WorkspaceID, ClientID) error
	communicationPreferenceHook func(context.Context, *sql.Tx, identity.WorkspaceID, ClientID, string, string) error
	emailVerificationDelivery   EmailVerificationDelivery
	emailVerificationURL        string
	home                        ClientDetailHomeProvider
	onboardingPayments          OnboardingPaymentSource
	emailDispatchDelivery       EmailVerificationDelivery
	emailDispatchURL            string
	emailDispatchKeys           secretbox.Keyring
	emailDispatchQueue          *jobs.Queue
	emailDispatchTemplatesMu    sync.RWMutex
	emailDispatchTemplates      map[string]EmailDispatchTemplate
	followUpSourceChecker       FollowUpSourceChecker
}

// DetailEngagement is one related engagement shown on the client detail page.
type DetailEngagement struct {
	ID                string
	Name              string
	StageID           string
	StageName         string
	Open              bool
	NextActionText    string
	NextActionDueDate string
	NextActionOwner   string
}

// ClientDetailHomeContext carries the workspace-home facts the legacy client
// detail page read from the engagement service.
type ClientDetailHomeContext struct {
	LabelSingular string
	LabelPlural   string
	Enabled       bool
	HasOpenStage  bool
	CanReadStages bool
	Engagements   []DetailEngagement
}

// ClientDetailHomeProvider is implemented by the engagement service.
type ClientDetailHomeProvider interface {
	ClientDetailHome(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID) (ClientDetailHomeContext, error)
}

// SetEmailChangeHook registers transactional work for client email changes.
func (s *Service) SetEmailChangeHook(hook func(context.Context, *sql.Tx, identity.WorkspaceID, ClientID) error) {
	s.emailChange = hook
}

// AddEmailChangeHook registers additional transactional work for client email changes.
func (s *Service) AddEmailChangeHook(hook func(context.Context, *sql.Tx, identity.WorkspaceID, ClientID) error) {
	if hook != nil {
		s.emailChangeHooks = append(s.emailChangeHooks, hook)
	}
}

// SetCommunicationPreferenceHook registers transactional work for recorded communication decisions.
func (s *Service) SetCommunicationPreferenceHook(hook func(context.Context, *sql.Tx, identity.WorkspaceID, ClientID, string, string) error) {
	s.communicationPreferenceHook = hook
}

// SetClientDetailHome wires the optional engagement facts shown on the
// private UI client detail page.
func (s *Service) SetClientDetailHome(home ClientDetailHomeProvider) {
	s.home = home
}

// NewService takes at most one publisher. Without one, client changes emit no webhook events.
func NewService(
	db *sql.DB,
	driver config.DatabaseDriver,
	auth *identity.Service,
	maxFields int,
	publishers ...EventPublisher,
) *Service {
	var publisher EventPublisher
	if len(publishers) > 0 {
		publisher = publishers[0]
	}
	return &Service{db: db, driver: driver, auth: auth, now: time.Now, maxFields: maxFields, publisher: publisher}
}

// auditRecord is one Clients audit event. Metadata is a JSON object, and it never
// names a field value.
type auditRecord struct {
	eventType  string
	action     string
	targetType string
	targetKey  int64
	metadata   string
	at         time.Time
}

// recordAudit writes one audit event in the change's transaction.
func (s *Service) recordAudit(
	ctx context.Context,
	tx *sql.Tx,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	audit identity.AuditContext,
	record auditRecord,
) error {
	return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: record.eventType, ActorUserID: actor.UserID,
		AuthMethod: actor.AuthMethod, WorkspaceID: workspaceID,
		TargetType: record.targetType, TargetKey: record.targetKey, Action: record.action,
		Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress, Metadata: record.metadata, CreatedAt: record.at,
	})
}

func (s *Service) Create(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	input Input,
	audit identity.AuditContext,
) (Client, error) {
	for attempt := 0; ; attempt++ {
		client, err := s.create(ctx, actor, workspaceID, input, audit)
		var state interface{ SQLState() string }
		if !errors.As(err, &state) || state.SQLState() != "40001" {
			return client, s.auth.ReportManagedCapacityUncertainty(ctx, actor, workspaceID, audit, err)
		}
		if attempt == 2 || ctx.Err() != nil {
			return Client{}, s.auth.ReportManagedCapacityUncertainty(ctx, actor, workspaceID, audit, identity.ErrManagedWorkspaceCapacityUncertain)
		}
	}
}

func (s *Service) create(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	input Input,
	audit identity.AuditContext,
) (Client, error) {
	normalized, err := normalizeInput(input)
	if err != nil {
		return Client{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Client{}, err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspaceID); err != nil {
		return Client{}, err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, clientCreate)
	if err != nil {
		return Client{}, err
	}
	if !plan.Allows(identity.ResourceAttributes{CreatedBy: plan.UserID}) {
		return Client{}, identity.ErrForbidden
	}
	actor.UserID = plan.UserID
	client, err := s.createInTx(ctx, tx, actor, workspaceID, normalized, audit, nil)
	if err != nil {
		return Client{}, err
	}
	readable := s.readableClient(ctx, tx, actor, workspaceID, client)
	readMembers, readAll := s.clientOutputAccess(ctx, tx, actor, workspaceID)
	if err := tx.Commit(); err != nil {
		return Client{}, err
	}
	if !readable {
		return Client{}, nil
	}
	return maskClient(client, actor, readMembers, readAll), nil
}

// CreateIntakeInTx creates a consented client only for an active workspace link.
func (s *Service) CreateIntakeInTx(ctx context.Context, tx *sql.Tx, token string, workspaceID identity.WorkspaceID, input Input, audit identity.AuditContext) (Client, error) {
	if err := s.auth.LockManagedWorkspaceGraphInTx(ctx, tx); err != nil {
		return Client{}, err
	}
	if err := s.auth.AuthorizeIntakeInTx(ctx, tx, token, workspaceID); err != nil {
		return Client{}, err
	}
	normalized, err := normalizeInput(input)
	if err != nil {
		return Client{}, err
	}
	now := s.now().UTC()
	return s.createInTx(ctx, tx, identity.Principal{AuthMethod: "public_intake"}, workspaceID, normalized, audit, &now)
}

func (s *Service) createInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, normalized Input, audit identity.AuditContext, consent *time.Time) (Client, error) {
	if err := s.auth.AdmitManagedClientGrowthInTx(ctx, tx, workspaceID); err != nil {
		return Client{}, err
	}
	now := s.now().UTC()
	client := Client{
		WorkspaceID: workspaceID,
		DisplayName: normalized.DisplayName, Email: normalized.Email,
		Phone: normalized.Phone, Notes: normalized.Notes,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if consent != nil {
		if err := s.queryRow(ctx, tx, `SELECT EXISTS (SELECT 1 FROM clients WHERE workspace_id = ? AND ((? <> '' AND LOWER(email) = LOWER(?)) OR (? <> '' AND phone = ?)))`, workspaceID, normalized.Email, normalized.Email, normalized.Phone, normalized.Phone).Scan(&client.PossibleDuplicate); err != nil {
			return Client{}, err
		}
	}
	var creator any
	if actor.UserID != 0 {
		client.CreatedByUserID = &actor.UserID
		creator = actor.UserID
	}
	var consentAt any
	if consent != nil {
		consentAt = formatTime(*consent)
	}
	if err := s.queryRow(ctx, tx, `
		INSERT INTO clients (
			workspace_id, created_by_user_id, display_name, email, phone, notes,
			version, created_at, updated_at, intake_consented_at, possible_duplicate
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id
	`, workspaceID, creator, client.DisplayName, client.Email, client.Phone,
		client.Notes, client.Version, formatTime(now), formatTime(now), consentAt, client.PossibleDuplicate).Scan(&client.ID); err != nil {
		return Client{}, err
	}
	if _, err := s.recordChange(ctx, tx, workspaceID, client.ID, "created", client.Version, now); err != nil {
		return Client{}, err
	}
	if err := s.publishEvent(ctx, tx, workspaceID, "client.created", client, now, 0); err != nil {
		return Client{}, err
	}
	if err := s.recordAudit(ctx, tx, actor, workspaceID, audit, auditRecord{
		eventType: "client.created", action: "client.create", targetType: "client",
		targetKey: int64(client.ID), metadata: "{}", at: now,
	}); err != nil {
		return Client{}, err
	}
	return client, nil
}

func (s *Service) Get(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	clientID ClientID,
) (Client, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return Client{}, err
	}
	defer tx.Rollback()
	client, err := s.authorizedClient(ctx, tx, actor, workspaceID, clientID, clientRead)
	if err != nil {
		return Client{}, err
	}
	readMembers, readAll := s.clientOutputAccess(ctx, tx, actor, workspaceID)
	if err := tx.Commit(); err != nil {
		return Client{}, err
	}
	return maskClient(client, actor, readMembers, readAll), nil
}

// GetInTx reads a workspace client within the caller's transaction.
func (s *Service) GetInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID) (Client, error) {
	client, err := s.authorizedClient(ctx, tx, actor, workspaceID, clientID, clientRead)
	if err != nil {
		return Client{}, err
	}
	readMembers, readAll := s.clientOutputAccess(ctx, tx, actor, workspaceID)
	return maskClient(client, actor, readMembers, readAll), nil
}

// Update applies a partial change when version matches the stored client.
// Writers are Member, Admin, and Owner; Viewer is refused.
func (s *Service) Update(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	clientID ClientID,
	version int64,
	input UpdateInput,
	audit identity.AuditContext,
) (updated Client, err error) {
	if version < 1 || (input.DisplayName == nil && input.Email == nil && input.Phone == nil && input.Notes == nil) {
		return Client{}, ErrInvalidInput
	}
	if err := normalizeUpdate(&input); err != nil {
		return Client{}, err
	}
	defer func() {
		var state interface{ SQLState() string }
		if errors.As(err, &state) && state.SQLState() == "40001" {
			err = ErrPreconditionFailed
		}
	}()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Client{}, err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspaceID); err != nil {
		return Client{}, err
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, clientUpdate)
	if err != nil {
		return Client{}, identity.ErrForbidden
	}
	client, err := s.get(ctx, tx, workspaceID, clientID)
	if err != nil {
		return Client{}, err
	}
	if !plan.Allows(clientAttributes(client)) {
		if s.readableClient(ctx, tx, actor, workspaceID, client) {
			return Client{}, identity.ErrForbidden
		}
		return Client{}, ErrNotFound
	}
	readable := s.readableClient(ctx, tx, actor, workspaceID, client)
	if client.Version != version {
		if !readable {
			return Client{}, ErrNotFound
		}
		return Client{}, ErrPreconditionFailed
	}
	emailChanged := input.Email != nil && *input.Email != client.Email
	if input.DisplayName != nil {
		client.DisplayName = *input.DisplayName
	}
	if input.Email != nil {
		client.Email = *input.Email
	}
	if input.Phone != nil {
		client.Phone = *input.Phone
	}
	if input.Notes != nil {
		client.Notes = *input.Notes
	}
	if !plan.Allows(clientAttributes(client)) {
		if readable {
			return Client{}, identity.ErrForbidden
		}
		return Client{}, ErrNotFound
	}
	readable = s.readableClient(ctx, tx, actor, workspaceID, client)
	client.Version++
	client.UpdatedAt = s.now().UTC()
	assignments := make([]string, 0, 6)
	args := make([]any, 0, 9)
	if input.DisplayName != nil {
		assignments = append(assignments, "display_name = ?")
		args = append(args, client.DisplayName)
	}
	if input.Email != nil {
		assignments = append(assignments, "email = ?")
		args = append(args, client.Email)
	}
	if input.Phone != nil {
		assignments = append(assignments, "phone = ?")
		args = append(args, client.Phone)
	}
	if input.Notes != nil {
		assignments = append(assignments, "notes = ?")
		args = append(args, client.Notes)
	}
	assignments = append(assignments, "version = ?", "updated_at = ?")
	args = append(args, client.Version, formatTime(client.UpdatedAt), workspaceID, clientID, version)
	result, err := s.exec(ctx, tx, `UPDATE clients SET `+strings.Join(assignments, ", ")+
		` WHERE workspace_id = ? AND id = ? AND version = ?`, args...)
	if err != nil {
		return Client{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return Client{}, ErrPreconditionFailed
	}
	if emailChanged {
		if err := s.invalidateEmailVerification(ctx, tx, workspaceID, clientID, client.Email, actor.UserID, client.UpdatedAt); err != nil {
			return Client{}, err
		}
		if s.emailChange != nil {
			if err := s.emailChange(ctx, tx, workspaceID, clientID); err != nil {
				return Client{}, err
			}
		}
		for _, hook := range s.emailChangeHooks {
			if err := hook(ctx, tx, workspaceID, clientID); err != nil {
				return Client{}, err
			}
		}
	}
	if _, err := s.recordChange(ctx, tx, workspaceID, client.ID, "updated", client.Version, client.UpdatedAt); err != nil {
		return Client{}, err
	}
	if err := s.publishEvent(ctx, tx, workspaceID, "client.updated", client, client.UpdatedAt, 0); err != nil {
		return Client{}, err
	}
	if err := s.recordAudit(ctx, tx, actor, workspaceID, audit, auditRecord{
		eventType: "client.updated", action: "client.update", targetType: "client",
		targetKey: int64(client.ID), metadata: fmt.Sprintf(`{"version":%d}`, client.Version), at: client.UpdatedAt,
	}); err != nil {
		return Client{}, err
	}
	readMembers, readAll := s.clientOutputAccess(ctx, tx, actor, workspaceID)
	if err := tx.Commit(); err != nil {
		return Client{}, err
	}
	if !readable {
		return Client{}, nil
	}
	return maskClient(client, actor, readMembers, readAll), nil
}

// normalizeUpdate applies the same rules as create to each field the update sets.
func normalizeUpdate(input *UpdateInput) error {
	if input.DisplayName != nil {
		value, err := validDisplayName(*input.DisplayName)
		if err != nil {
			return err
		}
		input.DisplayName = &value
	}
	if input.Email != nil {
		value, err := validEmail(*input.Email)
		if err != nil {
			return err
		}
		input.Email = &value
	}
	if input.Phone != nil {
		value, err := validText(*input.Phone, maxPhoneRunes)
		if err != nil {
			return err
		}
		input.Phone = &value
	}
	if input.Notes != nil {
		value, err := validText(*input.Notes, maxNotesRunes)
		if err != nil {
			return err
		}
		input.Notes = &value
	}
	return nil
}

// List returns one page of clients. The archived selector picks active (the
// default), archived, or all clients. Without a sort the page is newest first.
// A sort orders by one field with empty values last, and a filter narrows the
// rows.
func (s *Service) List(
	ctx context.Context,
	actor identity.Principal,
	workspaceID identity.WorkspaceID,
	input ListInput,
) (Page, error) {
	if input.Limit < 1 || input.Page < 0 || input.Page > MaxListPage {
		return Page{}, ErrInvalidInput
	}
	if input.Page == 0 {
		input.Page = 1
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return Page{}, err
	}
	defer tx.Rollback()
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, clientRead)
	if err != nil {
		return Page{}, identity.ErrForbidden
	}
	readMembers, readAll := s.clientOutputAccess(ctx, tx, actor, workspaceID)
	_, fieldReadErr := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, clientFieldsRead)
	query, err := s.buildListQuery(ctx, tx, workspaceID, input, plan, fieldReadErr == nil)
	if err != nil {
		return Page{}, err
	}
	var total int
	if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, query.countSQL), query.countArgs...).Scan(&total); err != nil {
		return Page{}, err
	}
	offset := (input.Page - 1) * input.Limit
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, query.sql), append(query.args, input.Limit, offset)...)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	clients := make([]Client, 0, input.Limit)
	for rows.Next() {
		var sortValue sql.NullString
		client, err := scanClient(listRow{rows: rows, sortValue: &sortValue})
		if err != nil {
			return Page{}, err
		}
		clients = append(clients, maskClient(client, actor, readMembers, readAll))
	}
	if err := rows.Err(); err != nil {
		return Page{}, err
	}
	if err := rows.Close(); err != nil {
		return Page{}, err
	}
	facets, err := s.listFacets(ctx, tx, workspaceID, input, plan, fieldReadErr == nil)
	if err != nil {
		return Page{}, err
	}
	if err := tx.Commit(); err != nil {
		return Page{}, err
	}
	return Page{Clients: clients, Total: total, Page: input.Page, Facets: facets}, nil
}

// listFacets counts dimension values over the caller's full filtered set
// inside the list transaction's read plan, so a conditional-grant reader
// never counts rows they cannot see. Each dimension excludes only its own
// filters (or the archived selector), so its counts sum to the total with
// that dimension removed. The base WHERE is the count query buildListQuery
// built for the dimension-trimmed input, so search, match mode, and the
// client predicate apply unchanged.
func (s *Service) listFacets(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, input ListInput, plan identity.ResourceAccessPlan, fieldRead bool) (map[string][]FacetCount, error) {
	facets := map[string][]FacetCount{"archived": {}}
	base := input
	base.Archived = ArchivedAll
	query, err := s.buildListQuery(ctx, tx, workspaceID, base, plan, fieldRead)
	if err != nil {
		return nil, err
	}
	archivedCounts, err := s.groupIntCounts(ctx, tx, query, "CASE WHEN archived_at IS NULL THEN 1 ELSE 0 END")
	if err != nil {
		return nil, err
	}
	for _, active := range []int{1, 0} {
		if count, ok := archivedCounts[active]; ok {
			value := ArchivedOnly
			if active == 1 {
				value = ArchivedActive
			}
			facets["archived"] = append(facets["archived"], FacetCount{Value: value, Count: count})
		}
	}
	if !fieldRead {
		return facets, nil
	}
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `
		SELECT id, field_type FROM client_fields
		WHERE workspace_id = ? AND archived_at IS NULL AND field_type IN (?, ?)
		ORDER BY id
	`), workspaceID, FieldTypeSingleChoice, FieldTypeYesNo)
	if err != nil {
		return nil, err
	}
	var fieldIDs []FieldID
	for rows.Next() {
		var fieldID FieldID
		var fieldType string
		if err := rows.Scan(&fieldID, &fieldType); err != nil {
			rows.Close()
			return nil, err
		}
		fieldIDs = append(fieldIDs, fieldID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for _, fieldID := range fieldIDs {
		key := fieldID.String()
		base := input
		base.Filters = nil
		for _, filter := range input.Filters {
			if filter.Field != key {
				base.Filters = append(base.Filters, filter)
			}
		}
		query, err := s.buildListQuery(ctx, tx, workspaceID, base, plan, fieldRead)
		if err != nil {
			return nil, err
		}
		target, err := s.resolveField(ctx, tx, workspaceID, key)
		if err != nil {
			return nil, err
		}
		counts, err := s.groupTextCounts(ctx, tx, query, target.value)
		if err != nil {
			return nil, err
		}
		facets[key] = counts
	}
	return facets, nil
}

const facetCountPrefix = "SELECT COUNT(*) FROM clients WHERE "

func facetWhere(countSQL string) (string, error) {
	where := strings.TrimPrefix(countSQL, facetCountPrefix)
	if where == countSQL {
		return "", fmt.Errorf("%w: facet count query shape", ErrInvalidInput)
	}
	return where, nil
}

func (s *Service) groupIntCounts(ctx context.Context, tx *sql.Tx, query listQuery, expr string) (map[int]int, error) {
	where, err := facetWhere(query.countSQL)
	if err != nil {
		return nil, err
	}
	sqlText := "SELECT " + expr + ", COUNT(*) FROM clients WHERE " + where + " GROUP BY " + expr
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, sqlText), query.countArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[int]int{}
	for rows.Next() {
		var value, count int
		if err := rows.Scan(&value, &count); err != nil {
			return nil, err
		}
		counts[value] = count
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return counts, rows.Close()
}

func (s *Service) groupTextCounts(ctx context.Context, tx *sql.Tx, query listQuery, expr string) ([]FacetCount, error) {
	where, err := facetWhere(query.countSQL)
	if err != nil {
		return nil, err
	}
	sqlText := "SELECT " + expr + ", COUNT(*) FROM clients WHERE " + where + " GROUP BY " + expr
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, sqlText), query.countArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := []FacetCount{}
	for rows.Next() {
		var value sql.NullString
		var count int
		if err := rows.Scan(&value, &count); err != nil {
			return nil, err
		}
		counts = append(counts, FacetCount{Value: value.String, Count: count})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	// Deterministic value order with the unset ("") bucket last.
	for i := 0; i < len(counts); i++ {
		for j := i + 1; j < len(counts); j++ {
			a, b := counts[i].Value, counts[j].Value
			if (a == "" && b != "") || (a != "" && b != "" && a > b) {
				counts[i], counts[j] = counts[j], counts[i]
			}
		}
	}
	return counts, nil
}

func (s *Service) get(
	ctx context.Context,
	queryer interface {
		QueryRowContext(context.Context, string, ...any) *sql.Row
	},
	workspaceID identity.WorkspaceID,
	clientID ClientID,
) (Client, error) {
	if clientID == 0 {
		return Client{}, ErrNotFound
	}
	client, err := scanClient(s.queryRow(ctx, queryer, `
		SELECT id, workspace_id, created_by_user_id, display_name, email, phone, notes,
			version, created_at, updated_at, archived_at, possible_duplicate
		FROM clients
		WHERE workspace_id = ? AND id = ?
	`, workspaceID, clientID))
	if errors.Is(err, sql.ErrNoRows) {
		return Client{}, ErrNotFound
	}
	return client, err
}

type scanner interface {
	Scan(...any) error
}

func scanClient(row scanner) (Client, error) {
	var client Client
	var createdByUserID sql.NullInt64
	var createdAt, updatedAt string
	var archivedAt sql.NullString
	if err := row.Scan(
		&client.ID, &client.WorkspaceID, &createdByUserID, &client.DisplayName,
		&client.Email, &client.Phone, &client.Notes, &client.Version, &createdAt, &updatedAt,
		&archivedAt, &client.PossibleDuplicate,
	); err != nil {
		return Client{}, err
	}
	if createdByUserID.Valid {
		creator := identity.UserID(createdByUserID.Int64)
		client.CreatedByUserID = &creator
	}
	var err error
	if client.CreatedAt, err = parseTime(createdAt); err != nil {
		return Client{}, err
	}
	if client.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return Client{}, err
	}
	if archivedAt.Valid {
		value, err := parseTime(archivedAt.String)
		if err != nil {
			return Client{}, err
		}
		client.ArchivedAt = &value
	}
	return client, nil
}

// normalizeInput trims the common fields and refuses values outside the rules.
func normalizeInput(input Input) (Input, error) {
	displayName, err := validDisplayName(input.DisplayName)
	if err != nil {
		return Input{}, err
	}
	email, err := validEmail(input.Email)
	if err != nil {
		return Input{}, err
	}
	phone, err := validText(input.Phone, maxPhoneRunes)
	if err != nil {
		return Input{}, err
	}
	notes, err := validText(input.Notes, maxNotesRunes)
	if err != nil {
		return Input{}, err
	}
	return Input{DisplayName: displayName, Email: email, Phone: phone, Notes: notes}, nil
}

func validDisplayName(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", ErrDisplayNameRequired
	}
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxDisplayNameRunes {
		return "", ErrInvalidInput
	}
	return value, nil
}

// validEmail allows an empty value. A non-empty value must be a bare address,
// so a display-name form such as "Ada <ada@example.com>" is refused.
func validEmail(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if len(value) > maxEmailBytes || !utf8.ValidString(value) {
		return "", ErrInvalidEmail
	}
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value {
		return "", ErrInvalidEmail
	}
	return value, nil
}

func validText(value string, maxRunes int) (string, error) {
	value = strings.TrimSpace(value)
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxRunes {
		return "", ErrInvalidInput
	}
	return value, nil
}

func (s *Service) exec(
	ctx context.Context,
	executor interface {
		ExecContext(context.Context, string, ...any) (sql.Result, error)
	},
	query string,
	args ...any,
) (sql.Result, error) {
	return executor.ExecContext(ctx, database.Rebind(s.driver, query), args...)
}

func formatTime(value time.Time) string {
	return value.UTC().Format("2006-01-02T15:04:05.000000000Z")
}

func parseTime(value string) (time.Time, error) {
	return time.Parse(time.RFC3339Nano, value)
}

func (s *Service) queryRow(
	ctx context.Context,
	queryer interface {
		QueryRowContext(context.Context, string, ...any) *sql.Row
	},
	query string,
	args ...any,
) *sql.Row {
	return queryer.QueryRowContext(ctx, database.Rebind(s.driver, query), args...)
}
