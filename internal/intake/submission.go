package intake

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

type Submission struct {
	DisplayName, Email, Phone, Notes string
	Consent                          bool
	ConsentVersion                   string
	EntryID, PriceID                 int64
	EntryRevision, PriceRevision     int64
	RequestKey                       string
}

// resolvePublicForm resolves an open public intake link. The query uses the
// numbered placeholder both SQLite and PostgreSQL accept so token-scoped API
// authentication can verify a link without a configured database driver.
func resolvePublicForm(ctx context.Context, db *sql.DB, auth *identity.Service, token string) (identity.WorkspaceID, string, error) {
	if token == "" || db == nil || auth == nil {
		return 0, "", ErrNotFound
	}
	var workspace identity.WorkspaceID
	var consent string
	err := db.QueryRowContext(ctx, `SELECT l.workspace_id, l.consent_text FROM public_intake_links l WHERE l.token_hash = $1 AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = l.workspace_id) AND EXISTS (SELECT 1 FROM engagement_stages s WHERE s.workspace_id = l.workspace_id AND s.kind = 'open' AND s.archived_at IS NULL)`, hashToken(token)).Scan(&workspace, &consent)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", ErrNotFound
	}
	if err != nil {
		return 0, "", err
	}
	available, err := auth.FeatureAvailable(ctx, workspace, "clients")
	if err != nil {
		return 0, "", err
	}
	if !available {
		return 0, "", ErrNotFound
	}
	return workspace, consent, nil
}

func (s *Service) PublicForm(ctx context.Context, token string) (string, error) {
	_, consent, err := resolvePublicForm(ctx, s.db, s.auth, token)
	return consent, err
}

// VerifyPublicIntakeToken verifies a public intake link token at a transport
// boundary and returns its non-secret workspace subject.
func VerifyPublicIntakeToken(ctx context.Context, db *sql.DB, auth *identity.Service, token string) (string, error) {
	workspace, _, err := resolvePublicForm(ctx, db, auth, token)
	if err != nil {
		return "", err
	}
	return workspace.String(), nil
}

func (s *Service) Submit(ctx context.Context, token string, input Submission, audit identity.AuditContext) (result error) {
	if !input.Consent || strings.TrimSpace(input.DisplayName) == "" || (strings.TrimSpace(input.Email) == "" && strings.TrimSpace(input.Phone) == "") || !utf8.ValidString(input.Notes) || utf8.RuneCountInString(input.Notes) > 2000 {
		return ErrInvalidInput
	}
	if token == "" {
		return ErrNotFound
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	var workspace identity.WorkspaceID
	var consentText string
	defer func() {
		if workspace != 0 && errors.Is(result, identity.ErrManagedWorkspaceCapacityUncertain) {
			result = s.auth.ReportManagedCapacityUncertainty(ctx, identity.Principal{AuthMethod: "public_intake"}, workspace, audit, result)
		}
	}()
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT l.workspace_id, l.consent_text FROM public_intake_links l WHERE l.token_hash = ? AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = l.workspace_id)`), hashToken(token)).Scan(&workspace, &consentText)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspace, "clients")
	if err != nil {
		return err
	}
	if !available {
		return ErrNotFound
	}
	var offering Offering
	var requestKey, requestDigest string
	if input.EntryID != 0 || input.PriceID != 0 || input.RequestKey != "" {
		if !s.catalog {
			return ErrNotFound
		}
		if input.EntryID <= 0 || input.PriceID <= 0 || len(input.RequestKey) < 32 || len(input.RequestKey) > 128 {
			return ErrInvalidInput
		}
		requestKey = hashToken(input.RequestKey)
		encoded, err := json.Marshal(input)
		if err != nil {
			return err
		}
		mac := hmac.New(sha256.New, []byte(token))
		_, _ = mac.Write(encoded)
		requestDigest = hex.EncodeToString(mac.Sum(nil))
		var existing string
		err = tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT request_digest FROM intake_offering_requests WHERE workspace_id = ? AND request_key = ?`), workspace, requestKey).Scan(&existing)
		if err == nil {
			if !hmac.Equal([]byte(existing), []byte(requestDigest)) {
				return ErrInvalidInput
			}
			return tx.Commit()
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if input.ConsentVersion == "" || !hmac.Equal([]byte(input.ConsentVersion), []byte(ConsentVersion(consentText))) {
			return ErrConsentChanged
		}
		offering, err = s.offeringInTx(ctx, tx, workspace, input.EntryID, input.PriceID)
		if err != nil {
			return err
		}
		if offering.EntryRevision != input.EntryRevision || offering.PriceRevision != input.PriceRevision {
			return ErrNotFound
		}
	} else if input.ConsentVersion != "" && !hmac.Equal([]byte(input.ConsentVersion), []byte(ConsentVersion(consentText))) {
		return ErrConsentChanged
	}
	client, err := s.clients.CreateIntakeInTx(ctx, tx, token, workspace, clients.Input{DisplayName: input.DisplayName, Email: input.Email, Phone: input.Phone, Notes: input.Notes}, audit)
	if errors.Is(err, clients.ErrInvalidInput) {
		return ErrInvalidInput
	}
	if errors.Is(err, identity.ErrForbidden) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if input.ConsentVersion != "" && hmac.Equal([]byte(input.ConsentVersion), []byte(ConsentVersion(consentText))) {
		if _, err := tx.ExecContext(ctx, database.Rebind(s.driver, `UPDATE clients SET intake_consent_text = ?, intake_consent_version = ? WHERE workspace_id = ? AND id = ?`), consentText, input.ConsentVersion, workspace, client.ID); err != nil {
			return err
		}
	}
	engagementRecord, err := s.engagement.CreateIntakeInTx(ctx, tx, token, workspace, &client, audit)
	if errors.Is(err, engagement.ErrNoOpenStage) || errors.Is(err, identity.ErrForbidden) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if requestKey != "" {
		_, err = tx.ExecContext(ctx, database.Rebind(s.driver, `INSERT INTO intake_offering_requests (workspace_id, engagement_id, client_id, entry_id, price_id, offering_name, price_mode, price_amount, price_currency, price_variant, price_eligibility, recorded_at, request_key, request_digest) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`), workspace, engagementRecord.ID, client.ID, offering.EntryID, offering.PriceID, offering.Name, offering.Mode, offering.Amount, offering.Currency, offering.Variant, offering.Eligibility, time.Now().UTC().Format(time.RFC3339Nano), requestKey, requestDigest)
		if err != nil {
			return err
		}
	}
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT m.user_id, u.email FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE m.workspace_id = ? AND m.role IN ('owner', 'admin')`), workspace)
	if err != nil {
		return err
	}
	var recipients []identity.UserID
	var emails []string
	for rows.Next() {
		var recipient identity.UserID
		var email string
		if err := rows.Scan(&recipient, &email); err != nil {
			rows.Close()
			return err
		}
		recipients = append(recipients, recipient)
		emails = append(emails, email)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	path := "/workspaces/" + workspace.String() + "/clients/" + client.ID.String()
	for _, recipient := range recipients {
		_, err := s.auth.CreateNotificationInTx(ctx, tx, identity.Principal{AuthMethod: "system"}, identity.NotificationInput{
			RecipientUserID: recipient, WorkspaceID: workspace, NotificationType: "public_intake",
			Title: "New intake submission", Body: path,
		}, audit)
		if err != nil {
			return err
		}
	}
	if s.queue != nil && len(emails) > 0 {
		// Email uses a distinct path because a short workspace ID can contain only digits.
		emailURL := s.publicURL + "/intake-client/" + workspace.String() + "/" + client.ID.String()
		if err := jobs.EnqueueIntakeEmailTx(ctx, s.queue, tx, workspace, int64(client.ID), hashToken(token), jobs.Email{
			Recipients: emails, Subject: "New intake submission", Body: emailURL,
		}, time.Now().UTC()); err != nil {
			return err
		}
	}
	return tx.Commit()
}
