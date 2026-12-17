package usecases

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// SQLAuditSink records kernel execution outcomes in audit_events. It uses the
// existing identity audit table so retention, export, and audit history apply
// without a second audit store.
type SQLAuditSink struct {
	db     *sql.DB
	driver config.DatabaseDriver
	now    func() time.Time
}

func NewSQLAuditSink(db *sql.DB, driver config.DatabaseDriver, now func() time.Time) (*SQLAuditSink, error) {
	if db == nil {
		return nil, fmt.Errorf("use-case audit sink requires a database")
	}
	if driver != config.SQLite && driver != config.Postgres {
		return nil, fmt.Errorf("unsupported database driver %q", driver)
	}
	if now == nil {
		now = time.Now
	}
	return &SQLAuditSink{db: db, driver: driver, now: now}, nil
}

type useCaseAuditMetadata struct {
	UseCaseVersion string     `json:"useCaseVersion,omitempty"`
	Surface        string     `json:"surface,omitempty"`
	PrincipalKind  string     `json:"principalKind,omitempty"`
	DurationMs     int64      `json:"durationMs"`
	Reference      *Reference `json:"reference,omitempty"`
	Error          string     `json:"error,omitempty"`
}

// RecordUseCase persists one execution attempt. Reference.ID is a public short
// ID, so it stays in metadata and the typed target_key remains NULL.
func (s *SQLAuditSink) RecordUseCase(ctx context.Context, event AuditEvent) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	metadata, err := json.Marshal(useCaseAuditMetadata{
		UseCaseVersion: event.UseCaseVersion,
		Surface:        string(event.Surface),
		PrincipalKind:  string(event.PrincipalKind),
		DurationMs:     event.Duration.Milliseconds(),
		Reference:      event.Reference,
		Error:          event.Error,
	})
	if err != nil {
		return fmt.Errorf("encode use-case audit metadata: %w", err)
	}
	eventType := event.UseCaseID
	if eventType == "" {
		eventType = event.AuditAction
	}
	if eventType == "" {
		eventType = "use_case.executed"
	}
	action := event.AuditAction
	if action == "" {
		action = eventType
	}
	outcome := "failure"
	if event.Success {
		outcome = "success"
	}
	authMethod := string(event.PrincipalKind)
	if authMethod == "" {
		authMethod = "use_case"
	}
	targetType := "use_case"
	if event.Reference != nil && event.Reference.Type != "" {
		targetType = event.Reference.Type
	}
	var actorUserID, workspaceID any
	if event.ActorUserID > 0 {
		actorUserID = int64(event.ActorUserID)
	}
	if event.WorkspaceID > 0 {
		workspaceID = int64(event.WorkspaceID)
	}
	var requestID any
	if event.RequestID != "" {
		requestID = event.RequestID
	}
	_, err = s.db.ExecContext(ctx, database.Rebind(s.driver, `
		INSERT INTO audit_events (
			event_type, actor_user_id, auth_method, workspace_id,
			target_type, target_key, action, outcome, request_id,
			source_address, metadata, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), eventType, actorUserID, authMethod, workspaceID,
		targetType, nil, action, outcome, requestID,
		nil, string(metadata), stampUseCaseTime(s.now()))
	if err != nil {
		return fmt.Errorf("record use-case audit event: %w", err)
	}
	return nil
}
