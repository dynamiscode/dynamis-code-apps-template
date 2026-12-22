package finance

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type StripeCollectionAttestation struct {
	Amount, Currency, Locale, EvidenceReference, Reason, OperationKey string
	FileID                                                            int64
	Attested                                                          bool
}

func (s *Service) AttestStripeCollection(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input StripeCollectionAttestation) error {
	_, err := retryProvider(ctx, func() (struct{}, error) {
		return struct{}{}, s.attestStripeCollection(ctx, actor, workspace, id, input)
	})
	return err
}

func (s *Service) attestStripeCollection(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id int64, input StripeCollectionAttestation) error {
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.EvidenceReference = strings.TrimSpace(input.EvidenceReference)
	input.Reason = strings.TrimSpace(input.Reason)
	input.OperationKey = strings.TrimSpace(input.OperationKey)
	amount, err := transactions.ParseAmount(input.Amount, input.Currency, input.Locale)
	if id <= 0 || err != nil || amount <= 0 || !input.Attested || input.FileID < 0 || input.EvidenceReference == "" || !validText(input.EvidenceReference, 1000) || input.Reason == "" || !validText(input.Reason, 1000) || input.OperationKey == "" || !validText(input.OperationKey, 200) {
		return ErrInvalidInput
	}
	hash, err := receiptHash(struct {
		ID                          int64
		Amount                      int64
		Currency, Reference, Reason string
		FileID                      int64
	}{id, amount, input.Currency, input.EvidenceReference, input.Reason, input.FileID})
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.cardAccess(ctx, tx, actor, workspace, "finance_accounts:read", "finance_accounts:update"); err != nil {
		return err
	}
	var receivableID ReceivableID
	if err = tx.QueryRowContext(ctx, `SELECT receivable_id FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, workspace, id).Scan(&receivableID); errors.Is(err, sql.ErrNoRows) {
		return identity.ErrNotFound
	} else if err != nil {
		return err
	}
	var locked int64
	if err = tx.QueryRowContext(ctx, `UPDATE finance_receivables SET revision=revision WHERE workspace_id=$1 AND id=$2 RETURNING id`, workspace, receivableID).Scan(&locked); err != nil {
		return err
	}
	c, err := scanProviderCollection(tx.QueryRowContext(ctx, `SELECT `+providerCollectionFields+` FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, workspace, id))
	if err != nil {
		return err
	}
	if _, err = s.providerReceivable(ctx, tx, actor, workspace, c.ReceivableID); err != nil {
		return err
	}
	if c.SettlementID != nil {
		settlement, e := loadProviderSettlement(ctx, tx, workspace, *c.SettlementID)
		if e != nil {
			return e
		}
		if e = s.requireKnownSources(ctx, tx, actor, workspace, int64(settlement.AccountID)); e != nil {
			return e
		}
		for _, line := range settlement.Lines {
			if line.Kind == "fee" {
				if e = s.authorize(ctx, tx, actor, workspace, "expense_categories:read"); e != nil {
					return e
				}
			}
		}
		for _, collectionID := range settlement.CollectionIDs {
			var rid ReceivableID
			if e = tx.QueryRowContext(ctx, `SELECT receivable_id FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, workspace, collectionID).Scan(&rid); e != nil {
				return e
			}
			if _, e = s.providerReceivable(ctx, tx, actor, workspace, rid); e != nil {
				return e
			}
		}
	}
	if err = s.cardEvidence(ctx, tx, actor, workspace, input.FileID); err != nil {
		return err
	}
	var oldHash string
	var oldActor identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT request_hash,actor_id FROM finance_stripe_collection_attestations WHERE workspace_id=$1 AND operation_key=$2`, workspace, input.OperationKey).Scan(&oldHash, &oldActor)
	if err == nil {
		if oldHash != hash || oldActor != actor.UserID {
			return ErrConflict
		}
		return tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if c.Provider != "stripe" || c.ProviderObjectType != "payment_intent" || c.AmountMinor != amount || c.Currency != input.Currency {
		return ErrConflict
	}
	var conflict bool
	var watermark sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT MAX(id),COALESCE(MAX(CASE WHEN (received_amount_minor IS NOT NULL AND received_amount_minor<>$5) OR (received_currency IS NOT NULL AND UPPER(received_currency)<>$6) OR (received_status IS NOT NULL AND received_status<>'succeeded') THEN 1 ELSE 0 END),0)<>0 FROM finance_stripe_events WHERE workspace_id=$1 AND stripe_account_id=$2 AND environment=$3 AND object_type='payment_intent' AND object_id=$4`, workspace, c.ProviderAccount, c.ProviderEnvironment, c.ProviderReference, amount, c.Currency).Scan(&watermark, &conflict)
	if err != nil {
		return err
	}
	if conflict {
		return ErrConflict
	}
	var file any
	if input.FileID != 0 {
		file = input.FileID
	}
	var event any
	if watermark.Valid {
		event = watermark.Int64
	}
	now := time.Now().UTC()
	var attestationID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO finance_stripe_collection_attestations(workspace_id,collection_id,amount_minor,evidence_reference,reason,file_id,actor_id,created_at,operation_key,request_hash,evidence_event_row_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, workspace, id, amount, input.EvidenceReference, input.Reason, file, actor.UserID, now.Format(time.RFC3339Nano), input.OperationKey, hash, event).Scan(&attestationID)
	if err != nil {
		return err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "finance.stripe.collection_attested", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "finance_provider_collection", TargetKey: id, Action: "finance.stripe.collection_attest", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return err
	}
	return tx.Commit()
}
