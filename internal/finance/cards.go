package finance

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type Card struct {
	ID                                                                    int64
	Name, Currency, OpeningOn, OpeningReference, OpeningReason, CreatedAt string
	LiabilityAsOf                                                         string
	OpeningAmountMinor, CurrentLiabilityMinor, Revision                   int64
	EvidenceFileID                                                        int64
	EvidenceAvailable                                                     *bool
	CanUpdate                                                             bool
}

type CardCorrection struct {
	ID, AmountMinor                int64
	EffectiveOn, Reason, CreatedAt string
}

type CardCreateInput struct {
	Name, Currency, Amount, Locale, OpeningOn, Reference, Reason, OperationKey string
	Attested                                                                   bool
	EvidenceFileID                                                             int64
}

type CardCorrectionInput struct {
	Amount, Locale, EffectiveOn, Reason, OperationKey string
	Revision                                          int64
}

type CardCorrectionPreview struct {
	Revision, Original, CurrentRecorded, ProposedRecorded, Delta, BeforeEffective, AfterEffective int64
	Currency, EffectiveOn                                                                         string
}

func validateCardCorrection(id int64, input *CardCorrectionInput) error {
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	if id <= 0 || input.Revision <= 0 || !validReceivableDate(input.EffectiveOn) || input.Reason == "" || !validText(input.Reason, 1000) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
		return ErrInvalidInput
	}
	return nil
}

func cardCorrectionCalculation(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, card Card, input CardCorrectionInput, amount int64) (CardCorrectionPreview, error) {
	if card.Revision != input.Revision {
		return CardCorrectionPreview{}, ErrConflict
	}
	if err := cardStatementBoundary(ctx, tx, workspace, card.ID, input.EffectiveOn); err != nil {
		return CardCorrectionPreview{}, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT amount,effective_on FROM (SELECT amount_minor AS amount,effective_on FROM finance_card_corrections WHERE workspace_id=$1 AND card_id=$2 UNION ALL SELECT CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END,effective_on FROM finance_card_payable_purchases WHERE workspace_id=$1 AND card_id=$2 UNION ALL SELECT -amount_minor,effective_on FROM finance_card_payable_credits WHERE workspace_id=$1 AND card_id=$2 AND status='applied' UNION ALL SELECT -amount_minor,effective_on FROM finance_card_payments WHERE workspace_id=$1 AND card_id=$2 UNION ALL SELECT amount_minor,effective_on FROM finance_card_statement_adjustments WHERE workspace_id=$1 AND card_id=$2) events ORDER BY effective_on`, workspace, card.ID)
	if err != nil {
		return CardCorrectionPreview{}, err
	}
	defer rows.Close()
	total := big.NewInt(card.OpeningAmountMinor)
	for rows.Next() {
		var delta int64
		var effectiveOn string
		if err := rows.Scan(&delta, &effectiveOn); err != nil {
			return CardCorrectionPreview{}, err
		}
		if effectiveOn > input.EffectiveOn {
			return CardCorrectionPreview{}, ErrConflict
		}
		total.Add(total, big.NewInt(delta))
	}
	if err := rows.Err(); err != nil {
		return CardCorrectionPreview{}, err
	}
	if !total.IsInt64() || total.Sign() < 0 {
		return CardCorrectionPreview{}, ErrConflict
	}
	current := total.Int64()
	if current == amount {
		return CardCorrectionPreview{}, ErrInvalidInput
	}
	return CardCorrectionPreview{Revision: card.Revision, Original: card.OpeningAmountMinor, CurrentRecorded: current, ProposedRecorded: amount, Delta: amount - current, BeforeEffective: current, AfterEffective: amount, Currency: card.Currency, EffectiveOn: input.EffectiveOn}, nil
}

func (s *Service) PreviewCardCorrection(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input CardCorrectionInput) (CardCorrectionPreview, error) {
	ctx = withReadFeatureAccess(ctx)
	if err := validateCardCorrection(id, &input); err != nil {
		return CardCorrectionPreview{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return CardCorrectionPreview{}, err
	}
	defer tx.Rollback()
	if err := s.cardAccess(ctx, tx, actor, workspace, "finance_accounts:read", "finance_accounts:update"); err != nil {
		return CardCorrectionPreview{}, err
	}
	card, file, err := scanCard(tx.QueryRowContext(ctx, `SELECT `+cardFields+` FROM finance_cards WHERE workspace_id=$1 AND id=$2`, workspace, id))
	if err != nil {
		return CardCorrectionPreview{}, err
	}
	if err := s.cardEvidence(ctx, tx, actor, workspace, file); err != nil && !errors.Is(err, identity.ErrNotFound) {
		return CardCorrectionPreview{}, err
	}
	if err := s.setCardLiability(ctx, tx, actor, workspace, &card); err != nil {
		return CardCorrectionPreview{}, err
	}
	amount, err := transactions.ParseAmount(input.Amount, card.Currency, input.Locale)
	if err != nil || amount < 0 || input.EffectiveOn < card.OpeningOn {
		return CardCorrectionPreview{}, ErrInvalidInput
	}
	var used int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM finance_card_corrections WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&used)
	if err == nil {
		return CardCorrectionPreview{}, ErrConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return CardCorrectionPreview{}, err
	}
	preview, err := cardCorrectionCalculation(ctx, tx, workspace, card, input, amount)
	if err != nil {
		return CardCorrectionPreview{}, err
	}
	if err := tx.Rollback(); err != nil {
		return CardCorrectionPreview{}, err
	}
	return preview, nil
}

func cardHash(value any) string {
	encoded, _ := json.Marshal(value)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}

func (s *Service) cardAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, permissions ...identity.Permission) error {
	for _, permission := range permissions {
		if err := s.authorize(ctx, tx, actor, workspace, permission); err != nil {
			return err
		}
	}
	var role identity.Role
	if err := tx.QueryRowContext(ctx, `SELECT role FROM workspace_members WHERE workspace_id=$1 AND user_id=$2`, workspace, actor.UserID).Scan(&role); errors.Is(err, sql.ErrNoRows) {
		return identity.ErrForbidden
	} else if err != nil {
		return err
	}
	if role != identity.Owner && role != identity.Admin {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Service) cardEvidence(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, fileID int64) error {
	if fileID == 0 {
		return nil
	}
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspace, "files")
	if err != nil {
		return err
	}
	if !available {
		return identity.ErrNotFound
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "files:read")
	if err != nil {
		return err
	}
	var owner sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT owner_user_id FROM files WHERE workspace_id=$1 AND id=$2 AND status='ready'`, workspace, fileID).Scan(&owner); errors.Is(err, sql.ErrNoRows) {
		return identity.ErrNotFound
	} else if err != nil {
		return err
	}
	if !plan.Allows(identity.ResourceAttributes{CreatedBy: identity.UserID(owner.Int64)}) {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Service) cardEvidenceStatus(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, fileID int64) (bool, error) {
	err := s.cardEvidence(ctx, tx, actor, workspace, fileID)
	if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) setCardEvidenceStatus(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, card *Card, fileID int64) error {
	if fileID == 0 {
		card.EvidenceFileID = 0
		return nil
	}
	available, err := s.cardEvidenceStatus(ctx, tx, actor, workspace, fileID)
	if err != nil {
		return err
	}
	card.EvidenceAvailable = &available
	if available {
		card.EvidenceFileID = fileID
	} else {
		card.EvidenceFileID = 0
	}
	return nil
}

const cardFields = `id,name,currency,opening_amount_minor,opening_on,opening_reference,opening_reason,created_at,revision,COALESCE(evidence_file_id,0)`

func scanCard(row interface{ Scan(...any) error }) (Card, int64, error) {
	var c Card
	var evidence int64
	err := row.Scan(&c.ID, &c.Name, &c.Currency, &c.OpeningAmountMinor, &c.OpeningOn, &c.OpeningReference, &c.OpeningReason, &c.CreatedAt, &c.Revision, &evidence)
	if errors.Is(err, sql.ErrNoRows) {
		return Card{}, 0, identity.ErrNotFound
	}
	return c, evidence, err
}

func (s *Service) cardReadPlan(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) (identity.ResourceAccessPlan, error) {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "finance_accounts:read")
	if err != nil {
		return plan, err
	}
	for _, feature := range []string{"transactions", "finance"} {
		available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspace, feature)
		if err != nil {
			return plan, err
		}
		if !available {
			return plan, identity.ErrForbidden
		}
	}
	return plan, nil
}

func (s *Service) ListCards(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]Card, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	plan, err := s.cardReadPlan(ctx, tx, actor, workspace)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+cardFields+`,created_by FROM finance_cards WHERE workspace_id=$1 ORDER BY id`, workspace)
	if err != nil {
		return nil, err
	}
	cards := []Card{}
	var evidence []int64
	for rows.Next() {
		var card Card
		var file int64
		var creator identity.UserID
		if err := rows.Scan(&card.ID, &card.Name, &card.Currency, &card.OpeningAmountMinor, &card.OpeningOn, &card.OpeningReference, &card.OpeningReason, &card.CreatedAt, &card.Revision, &file, &creator); err != nil {
			rows.Close()
			return nil, err
		}
		if plan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
			cards = append(cards, card)
			evidence = append(evidence, file)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	visible := make([]Card, 0, len(cards))
	for i, file := range evidence {
		if err := s.setCardEvidenceStatus(ctx, tx, actor, workspace, &cards[i], file); err != nil {
			return nil, err
		}
		if err := s.setCardLiability(ctx, tx, actor, workspace, &cards[i]); err != nil {
			if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrNotFound) {
				continue
			}
			return nil, err
		}
		visible = append(visible, cards[i])
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return visible, nil
}

func (s *Service) GetCard(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64) (Card, []CardCorrection, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Card{}, nil, err
	}
	defer tx.Rollback()
	if _, err := s.cardReadPlan(ctx, tx, actor, workspace); err != nil {
		return Card{}, nil, err
	}
	if err := s.cardPurchaseReadAccess(ctx, tx, actor, workspace, id); err != nil {
		return Card{}, nil, err
	}
	card, file, err := scanCard(tx.QueryRowContext(ctx, `SELECT `+cardFields+` FROM finance_cards WHERE workspace_id=$1 AND id=$2`, workspace, id))
	if err != nil {
		return Card{}, nil, err
	}
	var creator identity.UserID
	if err := tx.QueryRowContext(ctx, `SELECT created_by FROM finance_cards WHERE workspace_id=$1 AND id=$2`, workspace, id).Scan(&creator); err != nil {
		return Card{}, nil, err
	}
	updatePlan, updateErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "finance_accounts:update")
	card.CanUpdate = updateErr == nil && updatePlan.Allows(identity.ResourceAttributes{CreatedBy: creator})
	if err := s.setCardEvidenceStatus(ctx, tx, actor, workspace, &card, file); err != nil {
		return Card{}, nil, err
	}
	if err := s.setCardLiability(ctx, tx, actor, workspace, &card); err != nil {
		return Card{}, nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,amount_minor,effective_on,reason,created_at FROM finance_card_corrections WHERE workspace_id=$1 AND card_id=$2 ORDER BY effective_on,id`, workspace, id)
	if err != nil {
		return Card{}, nil, err
	}
	corrections := []CardCorrection{}
	for rows.Next() {
		var c CardCorrection
		if err := rows.Scan(&c.ID, &c.AmountMinor, &c.EffectiveOn, &c.Reason, &c.CreatedAt); err != nil {
			rows.Close()
			return Card{}, nil, err
		}
		corrections = append(corrections, c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Card{}, nil, err
	}
	if err := rows.Close(); err != nil {
		return Card{}, nil, err
	}
	if err := tx.Commit(); err != nil {
		return Card{}, nil, err
	}
	return card, corrections, nil
}

func (s *Service) CreateCard(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input CardCreateInput) (Card, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.Reference = strings.TrimSpace(input.Reference)
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	amount, err := transactions.ParseAmount(input.Amount, input.Currency, input.Locale)
	if err != nil || amount < 0 || input.Name == "" || !validText(input.Name, 200) || input.Reference == "" || !validText(input.Reference, 1000) || input.Reason == "" || !validText(input.Reason, 1000) || !input.Attested || input.EvidenceFileID < 0 || !validReceivableDate(input.OpeningOn) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
		return Card{}, ErrInvalidInput
	}
	hash := cardHash(struct {
		Name, Currency, OpeningOn, Reference, Reason string
		Amount, Evidence                             int64
	}{input.Name, input.Currency, input.OpeningOn, input.Reference, input.Reason, amount, input.EvidenceFileID})
	for attempt := 0; ; attempt++ {
		card, err := s.createCard(ctx, actor, workspace, input, amount, hash)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return card, err
		}
		if err := ctx.Err(); err != nil {
			return Card{}, err
		}
	}
}

func (s *Service) createCard(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input CardCreateInput, amount int64, hash string) (Card, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Card{}, err
	}
	defer tx.Rollback()
	if err := s.cardAccess(ctx, tx, actor, workspace, "finance_accounts:read", "finance_accounts:create", "currencies:read"); err != nil {
		return Card{}, err
	}
	var existingHash string
	var creator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT request_hash,created_by FROM finance_cards WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&existingHash, &creator)
	if err == nil {
		if existingHash != hash || creator != actor.UserID {
			return Card{}, ErrConflict
		}
		card, file, err := scanCard(tx.QueryRowContext(ctx, `SELECT `+cardFields+` FROM finance_cards WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey))
		if err != nil {
			return Card{}, err
		}
		if err := s.setCardEvidenceStatus(ctx, tx, actor, workspace, &card, file); err != nil {
			return Card{}, err
		}
		if err := tx.Commit(); err != nil {
			return Card{}, err
		}
		return card, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Card{}, err
	}
	if err := enabledReceivableCurrency(ctx, tx, workspace, input.Currency); err != nil {
		return Card{}, err
	}
	if err := s.cardEvidence(ctx, tx, actor, workspace, input.EvidenceFileID); err != nil {
		return Card{}, err
	}
	var evidence any
	if input.EvidenceFileID != 0 {
		evidence = input.EvidenceFileID
	}
	now := time.Now().UTC()
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_cards(workspace_id,name,currency,opening_amount_minor,opening_on,opening_reference,opening_reason,evidence_file_id,created_by,created_at,operation_key,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`, workspace, input.Name, input.Currency, amount, input.OpeningOn, input.Reference, input.Reason, evidence, actor.UserID, now.Format(time.RFC3339Nano), input.OperationKey, hash).Scan(&id)
	if err != nil {
		return Card{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.card.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_card", TargetKey: id, Action: "finance.card.create", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Card{}, err
	}
	card := Card{ID: id, Name: input.Name, Currency: input.Currency, OpeningAmountMinor: amount, OpeningOn: input.OpeningOn, OpeningReference: input.Reference, OpeningReason: input.Reason, CreatedAt: now.Format(time.RFC3339Nano), Revision: 1}
	if err := tx.Commit(); err != nil {
		return Card{}, err
	}
	return card, nil
}

func (s *Service) CorrectCard(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input CardCorrectionInput) error {
	if err := validateCardCorrection(id, &input); err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		err := s.correctCard(ctx, actor, workspace, id, input)
		var state interface{ SQLState() string }
		if attempt == 2 || !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505") {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

func (s *Service) correctCard(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input CardCorrectionInput) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.cardAccess(ctx, tx, actor, workspace, "finance_accounts:read", "finance_accounts:update"); err != nil {
		return err
	}
	var locked int64
	if err := tx.QueryRowContext(ctx, `UPDATE finance_cards SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING revision`, workspace, id).Scan(&locked); errors.Is(err, sql.ErrNoRows) {
		return identity.ErrNotFound
	} else if err != nil {
		return err
	}
	card, file, err := scanCard(tx.QueryRowContext(ctx, `SELECT `+cardFields+` FROM finance_cards WHERE workspace_id=$1 AND id=$2`, workspace, id))
	if err != nil {
		return err
	}
	if err := s.cardEvidence(ctx, tx, actor, workspace, file); err != nil && !errors.Is(err, identity.ErrNotFound) {
		return err
	}
	if err := s.setCardLiability(ctx, tx, actor, workspace, &card); err != nil {
		return err
	}
	amount, err := transactions.ParseAmount(input.Amount, card.Currency, input.Locale)
	if err != nil || amount < 0 || input.EffectiveOn < card.OpeningOn {
		return ErrInvalidInput
	}
	hash := cardHash(struct {
		ID, Revision, Amount int64
		EffectiveOn, Reason  string
	}{id, input.Revision, amount, input.EffectiveOn, input.Reason})
	var existingHash string
	var creator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT request_hash,created_by FROM finance_card_corrections WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&existingHash, &creator)
	if err == nil {
		if existingHash != hash || creator != actor.UserID {
			return ErrConflict
		}
		return tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	preview, err := cardCorrectionCalculation(ctx, tx, workspace, card, input, amount)
	if err != nil {
		return err
	}
	delta := preview.Delta
	now := time.Now().UTC()
	_, err = tx.ExecContext(ctx, `INSERT INTO finance_card_corrections(workspace_id,card_id,amount_minor,effective_on,reason,created_by,created_at,operation_key,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, workspace, id, delta, input.EffectiveOn, input.Reason, actor.UserID, now.Format(time.RFC3339Nano), input.OperationKey, hash)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE finance_cards SET revision=revision+1 WHERE workspace_id=$1 AND id=$2`, workspace, id); err != nil {
		return err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.card.corrected", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_card", TargetKey: id, Action: "finance.card.correct", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return err
	}
	return tx.Commit()
}
