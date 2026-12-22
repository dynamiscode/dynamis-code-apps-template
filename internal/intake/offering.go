package intake

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

type Offering struct {
	EntryID       int64   `json:"entryId"`
	PriceID       int64   `json:"priceId"`
	EntryRevision int64   `json:"entryRevision"`
	PriceRevision int64   `json:"priceRevision"`
	Name          string  `json:"name"`
	Mode          string  `json:"mode"`
	Amount        *string `json:"amount"`
	Currency      string  `json:"currency"`
	Variant       string  `json:"variant"`
	Eligibility   string  `json:"eligibility"`
}

func (s *Service) ConfigureCatalog() { s.catalog = true }

func (s *Service) SetOfferingPublished(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entryID, priceID int64, published bool, audit identity.AuditContext) error {
	if !s.catalog {
		return ErrNotFound
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	principal, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, "public_intake:manage")
	if err != nil || principal.Role != identity.Owner {
		return identity.ErrForbidden
	}
	for _, permission := range []identity.Permission{"catalog_entries:read", "prices:read", "currencies:read"} {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
			return identity.ErrForbidden
		}
	}
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspace, "catalog")
	if err != nil {
		return err
	}
	if !available {
		return ErrNotFound
	}
	if published {
		result, err := tx.ExecContext(ctx, database.Rebind(s.driver, `INSERT INTO intake_offerings (workspace_id, entry_id, price_id) SELECT e.workspace_id, e.id, p.id FROM catalog_entries e JOIN catalog_prices p ON p.entry_id = e.id WHERE e.workspace_id = ? AND e.id = ? AND p.id = ? AND e.archived_at IS NULL ON CONFLICT DO NOTHING`), workspace, entryID, priceID)
		if err != nil {
			return err
		}
		_ = result
		var exists bool
		if err := tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT EXISTS (SELECT 1 FROM intake_offerings o JOIN catalog_entries e ON e.id = o.entry_id JOIN catalog_prices p ON p.id = o.price_id AND p.entry_id = e.id WHERE o.workspace_id = ? AND e.workspace_id = ? AND o.entry_id = ? AND o.price_id = ? AND e.archived_at IS NULL)`), workspace, workspace, entryID, priceID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
	} else {
		if _, err := tx.ExecContext(ctx, database.Rebind(s.driver, `DELETE FROM intake_offerings WHERE workspace_id = ? AND entry_id = ? AND price_id = ?`), workspace, entryID, priceID); err != nil {
			return err
		}
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "public_intake.offering_updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "catalog_entry", TargetKey: entryID, Action: "public_intake.offering_update", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: "{}", CreatedAt: time.Now().UTC()}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) PublicOfferings(ctx context.Context, token string) ([]Offering, error) {
	if !s.catalog {
		return []Offering{}, nil
	}
	workspace, _, err := resolvePublicForm(ctx, s.db, s.auth, token)
	if err != nil {
		return nil, err
	}
	available, err := s.auth.FeatureAvailable(ctx, workspace, "catalog")
	if err != nil {
		return nil, err
	}
	if !available {
		return []Offering{}, nil
	}
	rows, err := s.db.QueryContext(ctx, database.Rebind(s.driver, `SELECT e.id, p.id, e.revision, r.revision, e.name, p.mode, p.amount, p.currency, p.variant, p.eligibility FROM intake_offerings o JOIN catalog_entries e ON e.id = o.entry_id AND e.workspace_id = o.workspace_id JOIN catalog_prices p ON p.id = o.price_id AND p.entry_id = e.id JOIN catalog_price_revision_seeds r ON r.price_id = p.id WHERE o.workspace_id = ? AND e.archived_at IS NULL AND EXISTS (SELECT 1 FROM public_intake_links l WHERE l.workspace_id = o.workspace_id AND l.token_hash = ?) AND EXISTS (SELECT 1 FROM engagement_stages s WHERE s.workspace_id = o.workspace_id AND s.kind = 'open' AND s.archived_at IS NULL) ORDER BY e.name, e.id, p.id`), workspace, hashToken(token))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := []Offering{}
	for rows.Next() {
		var value Offering
		if err := rows.Scan(&value.EntryID, &value.PriceID, &value.EntryRevision, &value.PriceRevision, &value.Name, &value.Mode, &value.Amount, &value.Currency, &value.Variant, &value.Eligibility); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

type OfferingChoice struct {
	Offering
	Published bool `json:"published"`
}

func (s *Service) OfferingChoices(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]OfferingChoice, error) {
	if !s.catalog {
		return []OfferingChoice{}, nil
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	principal, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, "public_intake:manage")
	if err != nil || principal.Role != identity.Owner {
		return nil, identity.ErrForbidden
	}
	for _, permission := range []identity.Permission{"catalog_entries:read", "prices:read", "currencies:read"} {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
			return nil, identity.ErrForbidden
		}
	}
	available, err := s.auth.FeatureAvailableReadTx(ctx, tx, workspace, "catalog")
	if err != nil {
		return nil, err
	}
	if !available {
		return []OfferingChoice{}, nil
	}
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT e.id, p.id, e.revision, r.revision, e.name, p.mode, p.amount, p.currency, p.variant, p.eligibility, EXISTS (SELECT 1 FROM intake_offerings o WHERE o.workspace_id = e.workspace_id AND o.entry_id = e.id AND o.price_id = p.id) FROM catalog_entries e JOIN catalog_prices p ON p.entry_id = e.id JOIN catalog_price_revision_seeds r ON r.price_id = p.id WHERE e.workspace_id = ? AND e.archived_at IS NULL ORDER BY e.name, e.id, p.id`), workspace)
	if err != nil {
		return nil, err
	}
	var choices []OfferingChoice
	for rows.Next() {
		var choice OfferingChoice
		if err := rows.Scan(&choice.EntryID, &choice.PriceID, &choice.EntryRevision, &choice.PriceRevision, &choice.Name, &choice.Mode, &choice.Amount, &choice.Currency, &choice.Variant, &choice.Eligibility, &choice.Published); err != nil {
			rows.Close()
			return nil, err
		}
		choices = append(choices, choice)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return choices, nil
}

type OfferingRequest struct {
	Name        string  `json:"name"`
	Mode        string  `json:"mode"`
	Amount      *string `json:"amount"`
	Currency    string  `json:"currency"`
	Variant     string  `json:"variant"`
	Eligibility string  `json:"eligibility"`
	RecordedAt  string  `json:"recordedAt"`
}

func (s *Service) GetOfferingRequest(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, engagementID engagement.ID) (OfferingRequest, error) {
	if !s.catalog {
		return OfferingRequest{}, ErrNotFound
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return OfferingRequest{}, err
	}
	defer tx.Rollback()
	available, err := s.auth.FeatureAvailableReadTx(ctx, tx, workspace, "catalog")
	if err != nil {
		return OfferingRequest{}, err
	}
	if !available {
		return OfferingRequest{}, ErrNotFound
	}
	for _, permission := range []identity.Permission{"catalog_entries:read", "prices:read", "currencies:read"} {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
			return OfferingRequest{}, identity.ErrForbidden
		}
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "engagements:read")
	if err != nil {
		return OfferingRequest{}, identity.ErrForbidden
	}
	var value OfferingRequest
	var clientID clients.ClientID
	var assignee identity.UserID
	err = tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT e.client_id, COALESCE(e.assignee_id, 0), r.offering_name, r.price_mode, r.price_amount, r.price_currency, r.price_variant, r.price_eligibility, r.recorded_at FROM intake_offering_requests r JOIN engagements e ON e.id = r.engagement_id AND e.workspace_id = r.workspace_id WHERE r.workspace_id = ? AND r.engagement_id = ?`), workspace, engagementID).Scan(&clientID, &assignee, &value.Name, &value.Mode, &value.Amount, &value.Currency, &value.Variant, &value.Eligibility, &value.RecordedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return OfferingRequest{}, ErrNotFound
	}
	if err != nil {
		return OfferingRequest{}, err
	}
	if !plan.Allows(identity.ResourceAttributes{AssignedTo: assignee}) {
		return OfferingRequest{}, identity.ErrForbidden
	}
	if _, err := s.clients.GetInTx(ctx, tx, actor, workspace, clientID); err != nil {
		return OfferingRequest{}, err
	}
	if err := tx.Commit(); err != nil {
		return OfferingRequest{}, err
	}
	return value, nil
}

func (s *Service) offeringInTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entryID, priceID int64) (Offering, error) {
	if !s.catalog {
		return Offering{}, ErrNotFound
	}
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspace, "catalog")
	if err != nil {
		return Offering{}, err
	}
	if !available {
		return Offering{}, ErrNotFound
	}
	var value Offering
	err = tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT e.id, p.id, e.revision, r.revision, e.name, p.mode, p.amount, p.currency, p.variant, p.eligibility FROM intake_offerings o JOIN catalog_entries e ON e.id = o.entry_id AND e.workspace_id = o.workspace_id JOIN catalog_prices p ON p.id = o.price_id AND p.entry_id = e.id JOIN catalog_price_revision_seeds r ON r.price_id = p.id WHERE o.workspace_id = ? AND e.id = ? AND p.id = ? AND e.archived_at IS NULL`), workspace, entryID, priceID).Scan(&value.EntryID, &value.PriceID, &value.EntryRevision, &value.PriceRevision, &value.Name, &value.Mode, &value.Amount, &value.Currency, &value.Variant, &value.Eligibility)
	if errors.Is(err, sql.ErrNoRows) {
		return Offering{}, ErrNotFound
	}
	return value, err
}
