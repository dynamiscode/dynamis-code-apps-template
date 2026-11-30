package jobs

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

const EmailJobKind = "email.delivery"

type Email struct {
	Recipient  string                `json:"recipient"`
	Recipients []string              `json:"recipients,omitempty"`
	Subject    string                `json:"subject"`
	Body       string                `json:"body"`
	Intake     *IntakeEmailAuthority `json:"intake,omitempty"`
}

type IntakeEmailAuthority struct {
	TokenHash   string              `json:"tokenHash"`
	ClientID    int64               `json:"clientId"`
	UserID      identity.UserID     `json:"userId"`
	TokenID     identity.APITokenID `json:"tokenId"`
	ClientsRead bool                `json:"clientsRead"`
}

// EnqueueIntakeEmailTx captures the designated integration credential without its secret.
func EnqueueIntakeEmailTx(ctx context.Context, queue *Queue, tx *sql.Tx, workspaceID identity.WorkspaceID, clientID int64, tokenHash string, message Email, availableAt time.Time) error {
	hash, err := hex.DecodeString(tokenHash)
	if err != nil || len(hash) != 32 || clientID <= 0 {
		return errors.New("email job input is invalid")
	}
	authority := &IntakeEmailAuthority{TokenHash: tokenHash, ClientID: clientID}
	var scopes string
	err = tx.QueryRowContext(ctx, database.Rebind(queue.driver, `SELECT a.user_id, a.token_id, t.scopes FROM workspace_intake_email_authority a JOIN api_tokens t ON t.id = a.token_id AND t.user_id = a.user_id AND t.workspace_id = a.workspace_id WHERE a.workspace_id = ?`), workspaceID).Scan(&authority.UserID, &authority.TokenID, &scopes)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	for _, scope := range strings.Fields(scopes) {
		if scope == "clients:read" {
			authority.ClientsRead = true
			break
		}
	}
	message.Intake = authority
	return EnqueueEmailTx(ctx, queue, tx, workspaceID, clientID, message, availableAt)
}

func intakeEmailAllowed(ctx context.Context, tx *sql.Tx, queue *Queue, auth *identity.Service, workspace identity.WorkspaceID, authority *IntakeEmailAuthority, recipient string) (bool, error) {
	if auth == nil || authority.UserID == 0 || authority.TokenID == 0 || !authority.ClientsRead || authority.ClientID <= 0 || authority.TokenHash == "" {
		return false, nil
	}
	var exists int
	err := tx.QueryRowContext(ctx, database.Rebind(queue.driver, `SELECT 1 FROM public_intake_links l JOIN workspace_intake_email_authority a ON a.workspace_id = l.workspace_id WHERE l.workspace_id = ? AND l.token_hash = ? AND a.user_id = ? AND a.token_id = ?`), workspace, authority.TokenHash, authority.UserID, authority.TokenID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	actor, err := auth.BackgroundPrincipalInTx(ctx, tx, workspace, authority.UserID, authority.TokenID)
	if errors.Is(err, identity.ErrForbidden) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	plan, err := auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
	if errors.Is(err, identity.ErrForbidden) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var creator sql.NullInt64
	err = tx.QueryRowContext(ctx, database.Rebind(queue.driver, `SELECT created_by_user_id FROM clients WHERE workspace_id = ? AND id = ? AND archived_at IS NULL`), workspace, authority.ClientID).Scan(&creator)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !plan.Allows(identity.ResourceAttributes{CreatedBy: identity.UserID(creator.Int64)}) {
		return false, nil
	}
	err = tx.QueryRowContext(ctx, database.Rebind(queue.driver, `SELECT 1 FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE m.workspace_id = ? AND m.role IN ('owner', 'admin') AND u.email = ?`), workspace, recipient).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func EnqueueEmailTx(ctx context.Context, queue *Queue, tx *sql.Tx, workspaceID identity.WorkspaceID, key int64, message Email, availableAt time.Time) error {
	recipients := message.Recipients
	if message.Recipient != "" {
		recipients = append(recipients, message.Recipient)
	}
	if len(recipients) == 0 || strings.ContainsAny(message.Subject, "\r\n") || strings.TrimSpace(message.Subject) == "" || strings.TrimSpace(message.Body) == "" {
		return errors.New("email job input is invalid")
	}
	for _, recipient := range recipients {
		if _, err := mail.ParseAddress(recipient); err != nil || strings.ContainsAny(recipient, "\r\n") {
			return errors.New("email job input is invalid")
		}
	}
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}
	return queue.EnqueueTx(ctx, tx, workspaceID, EmailJobKind, key, string(payload), availableAt)
}

func EmailHandler(queue *Queue, sender appmail.Sender, auth *identity.Service) Handler {
	return func(ctx context.Context, job Job) error {
		var message Email
		if err := json.Unmarshal([]byte(job.Payload), &message); err != nil {
			return Failure{Category: "email-invalid"}
		}
		recipients := message.Recipients
		if message.Recipient != "" {
			recipients = append(recipients, message.Recipient)
		}
		if len(recipients) == 0 {
			return Failure{Category: "email-invalid"}
		}
		message.Recipient = ""
		message.Recipients = recipients
		if message.Intake != nil {
			if auth == nil {
				return Failure{Category: "email-authority-unavailable"}
			}
			return deliverIntakeEmail(ctx, queue, sender, auth, job, message)
		}
		for i := 0; i < len(message.Recipients); {
			recipient := message.Recipients[i]
			if err := appmail.SendFor(ctx, sender, job.WorkspaceID.String(), recipient, message.Subject, message.Body); err != nil {
				i++
				continue
			}
			message.Recipients = append(message.Recipients[:i], message.Recipients[i+1:]...)
			if len(message.Recipients) == 0 {
				return nil
			}
			payload, err := json.Marshal(message)
			if err != nil {
				return Failure{Category: "email-invalid"}
			}
			result, err := queue.db.ExecContext(ctx, database.Rebind(queue.driver, `UPDATE background_jobs SET payload = ? WHERE id = ? AND status = 'running' AND lease_token = ?`), string(payload), job.ID, job.LeaseToken)
			if err != nil {
				return Failure{Category: "email-delivery"}
			}
			if n, err := result.RowsAffected(); err != nil || n != 1 {
				return Failure{Category: "email-delivery"}
			}
		}
		return Failure{Category: "email-delivery"}
	}
}

func deliverIntakeEmail(ctx context.Context, queue *Queue, sender appmail.Sender, auth *identity.Service, job Job, message Email) error {
	if resolver, ok := sender.(interface {
		SenderFor(context.Context, string) (appmail.Sender, error)
	}); ok {
		var err error
		sender, err = resolver.SenderFor(ctx, job.WorkspaceID.String())
		if err != nil {
			return Failure{Category: "email-delivery"}
		}
	}
	for i := 0; i < len(message.Recipients); {
		tx, err := queue.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return err
		}
		lease, err := tx.ExecContext(ctx, database.Rebind(queue.driver, `UPDATE background_jobs SET status = status WHERE id = ? AND status = 'running' AND lease_token = ?`), job.ID, job.LeaseToken)
		if err != nil {
			tx.Rollback()
			return err
		}
		if n, err := lease.RowsAffected(); err != nil || n != 1 {
			tx.Rollback()
			return Failure{Category: "email-delivery"}
		}
		recipient := message.Recipients[i]
		allowed, err := intakeEmailAllowed(ctx, tx, queue, auth, job.WorkspaceID, message.Intake, recipient)
		if err != nil {
			tx.Rollback()
			return err
		}
		if allowed {
			sum := sha256.Sum256([]byte(recipient))
			key := "intake-email/" + strconv.FormatInt(job.ID, 10) + "/" + hex.EncodeToString(sum[:])
			if err := appmail.SendIdempotentFor(ctx, sender, job.WorkspaceID.String(), recipient, message.Subject, message.Body, key); err != nil {
				tx.Rollback()
				i++
				continue
			}
		}
		outcome := "denied"
		method := "api_token"
		if message.Intake.UserID == 0 || message.Intake.TokenID == 0 {
			method = "unconfigured"
		}
		targetKey := int64(0)
		if allowed {
			outcome = "success"
			targetKey = message.Intake.ClientID
		}
		if err := auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
			EventType: "intake.email.delivery", ActorUserID: message.Intake.UserID, AuthMethod: method,
			WorkspaceID: job.WorkspaceID, TargetType: "client", TargetKey: targetKey,
			Action: "intake.email.deliver", Outcome: outcome,
			Metadata: `{"tokenId":` + strconv.FormatInt(int64(message.Intake.TokenID), 10) + `}`, CreatedAt: time.Now().UTC(),
		}); err != nil {
			tx.Rollback()
			return err
		}
		if !allowed {
			if err := tx.Commit(); err != nil {
				return err
			}
			return Failure{Category: "email-authorization"}
		}
		message.Recipients = append(message.Recipients[:i], message.Recipients[i+1:]...)
		payload, err := json.Marshal(message)
		if err != nil {
			tx.Rollback()
			return Failure{Category: "email-invalid"}
		}
		result, err := tx.ExecContext(ctx, database.Rebind(queue.driver, `UPDATE background_jobs SET payload = ? WHERE id = ? AND status = 'running' AND lease_token = ?`), string(payload), job.ID, job.LeaseToken)
		if err != nil {
			tx.Rollback()
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			tx.Rollback()
			return Failure{Category: "email-delivery"}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	if len(message.Recipients) != 0 {
		return Failure{Category: "email-delivery"}
	}
	return nil
}
