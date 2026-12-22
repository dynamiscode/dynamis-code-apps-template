package catalog

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const checkinTimeLayout = "2006-01-02T15:04:05.000000000Z"

type CheckinCode struct {
	Code      string `json:"code"`
	ExpiresAt string `json:"expiresAt"`
}

func (s *Service) CustomerCheckinCode(ctx context.Context, user identity.UserID, workspace identity.WorkspaceID, booking BookingID, id GroupReservationID) (CheckinCode, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return CheckinCode{}, err
	}
	defer tx.Rollback()
	client, err := s.resolveCustomerClientTx(ctx, tx, user, workspace)
	if err != nil {
		return CheckinCode{}, err
	}
	record, err := s.lockReservationTx(ctx, tx, workspace, booking, id)
	if err != nil {
		return CheckinCode{}, err
	}
	if record.ClientID != client || record.Status != "confirmed" || record.Attendance != "" {
		return CheckinCode{}, ErrNotFound
	}
	var grant string
	err = tx.QueryRowContext(ctx, `SELECT g.token_hash FROM customer_grants g JOIN clients c ON c.workspace_id = g.workspace_id AND c.id = g.client_id JOIN users u ON u.id = g.user_id WHERE g.workspace_id = $1 AND g.user_id = $2 AND g.client_id = $3 AND g.accepted_at IS NOT NULL AND g.revoked_at IS NULL AND c.archived_at IS NULL AND c.email = g.email AND u.email = g.email AND u.email_verified_at IS NOT NULL ORDER BY g.created_at, g.token_hash LIMIT 1`, workspace, user, client).Scan(&grant)
	if err != nil {
		return CheckinCode{}, err
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return CheckinCode{}, err
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return CheckinCode{}, err
	}
	enc := base64.RawURLEncoding
	key := enc.EncodeToString(nonce)
	code := key + "." + enc.EncodeToString(ed25519.Sign(private, nonce))
	now := s.clock()
	expires := now.Add(5 * time.Minute).Format(checkinTimeLayout)
	if _, err := tx.ExecContext(ctx, `DELETE FROM scheduling_checkin_codes WHERE workspace_id = $1 AND expires_at <= $2`, workspace, now.Format(checkinTimeLayout)); err != nil {
		return CheckinCode{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO scheduling_checkin_codes (code_id, public_key, workspace_id, booking_id, reservation_id, user_id, grant_hash, expires_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, key, enc.EncodeToString(public), workspace, booking, id, user, grant, expires); err != nil {
		return CheckinCode{}, err
	}
	if err := tx.Commit(); err != nil {
		return CheckinCode{}, err
	}
	return CheckinCode{Code: code, ExpiresAt: expires}, nil
}

func (s *Service) checkinReservationTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, booking BookingID, code string, consume bool) (GroupReservationID, error) {
	parts := strings.Split(code, ".")
	if len(parts) != 2 || len(parts[0]) != 43 || len(parts[1]) != 86 {
		return 0, ErrNotFound
	}
	enc := base64.RawURLEncoding
	nonce, e1 := enc.DecodeString(parts[0])
	signature, e2 := enc.DecodeString(parts[1])
	if e1 != nil || e2 != nil || len(nonce) != 32 || len(signature) != ed25519.SignatureSize {
		return 0, ErrNotFound
	}
	var public, grant string
	var id GroupReservationID
	var user identity.UserID
	err := tx.QueryRowContext(ctx, `SELECT public_key, reservation_id, user_id, grant_hash FROM scheduling_checkin_codes WHERE code_id = $1 AND workspace_id = $2 AND booking_id = $3 AND expires_at > $4 AND consumed_at IS NULL`, parts[0], workspace, booking, s.clock().Format(checkinTimeLayout)).Scan(&public, &id, &user, &grant)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	key, err := enc.DecodeString(public)
	if err != nil || len(key) != ed25519.PublicKeySize || !ed25519.Verify(ed25519.PublicKey(key), nonce, signature) {
		return 0, ErrNotFound
	}
	client, err := s.resolveCustomerClientTx(ctx, tx, user, workspace)
	if errors.Is(err, identity.ErrForbidden) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	var active int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM customer_grants g JOIN clients c ON c.workspace_id = g.workspace_id AND c.id = g.client_id JOIN users u ON u.id = g.user_id WHERE g.token_hash = $1 AND g.workspace_id = $2 AND g.user_id = $3 AND g.client_id = $4 AND g.accepted_at IS NOT NULL AND g.revoked_at IS NULL AND c.archived_at IS NULL AND c.email = g.email AND u.email = g.email AND u.email_verified_at IS NOT NULL`, grant, workspace, user, client).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	record, err := s.lockReservationTx(ctx, tx, workspace, booking, id)
	if err != nil {
		return 0, err
	}
	if record.ClientID != client || record.Status != "confirmed" || record.Attendance != "" {
		return 0, ErrNotFound
	}
	if consume {
		result, err := tx.ExecContext(ctx, `UPDATE scheduling_checkin_codes SET consumed_at = $1 WHERE code_id = $2 AND consumed_at IS NULL AND expires_at > $1`, s.clock().Format(checkinTimeLayout), parts[0])
		if err != nil {
			return 0, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		if count != 1 {
			return 0, ErrNotFound
		}
	}
	return id, nil
}

func (s *Service) ResolveCheckinCode(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID, code string) (string, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	plan, err := s.staffGroupPlanTx(ctx, tx, actor, workspace, "bookings:update")
	if err != nil {
		return "", err
	}
	id, err := s.checkinReservationTx(ctx, tx, workspace, booking, code, false)
	if err != nil {
		return "", err
	}
	record, err := s.lockReservationTx(ctx, tx, workspace, booking, id)
	if err != nil {
		return "", err
	}
	if !plan.Allows(identity.ResourceAttributes{CreatedBy: record.Creator}) {
		return "", ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return id.String(), nil
}

func (s *Service) ConfirmCheckinCode(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, booking BookingID, code string) (GroupReservation, error) {
	if code == "" {
		return GroupReservation{}, ErrNotFound
	}
	return s.attendanceTransaction(ctx, actor, workspace, booking, 0, "attended", "", "", "", false, code)
}
