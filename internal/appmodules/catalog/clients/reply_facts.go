package clients

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/replysources"
)

type replyFacts struct{}

func (replyFacts) Resolve(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, source *replysources.ReplySource) error {
	var name string
	var duration *int
	var revision int64
	var archived sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT name, duration_minutes, revision, archived_at FROM catalog_entries WHERE workspace_id=$1 AND id=$2`, workspace, source.EntryID).Scan(&name, &duration, &revision, &archived)
	if errors.Is(err, sql.ErrNoRows) || archived.Valid {
		return replysources.ErrNotFound
	}
	if err != nil {
		return err
	}
	source.EntryRevision = &revision
	if source.Kind == "catalog_entry" {
		content, err := json.Marshal(struct {
			Name     string `json:"name"`
			Duration *int   `json:"durationMinutes"`
		}{name, duration})
		if err != nil {
			return err
		}
		source.Content = string(content)
		return nil
	}
	var mode, currency, variant, eligibility string
	var amount *string
	var priceRevision int64
	err = tx.QueryRowContext(ctx, `SELECT p.mode, p.amount, p.currency, p.variant, p.eligibility, r.revision FROM catalog_prices p JOIN catalog_price_revision_seeds r ON r.price_id=p.id WHERE p.entry_id=$1 AND p.id=$2`, source.EntryID, source.PriceID).Scan(&mode, &amount, &currency, &variant, &eligibility, &priceRevision)
	if errors.Is(err, sql.ErrNoRows) {
		return replysources.ErrNotFound
	}
	if err != nil {
		return err
	}
	source.PriceRevision = &priceRevision
	content, err := json.Marshal(struct {
		Entry       string  `json:"entry"`
		Mode        string  `json:"mode"`
		Amount      *string `json:"amount"`
		Currency    string  `json:"currency"`
		Variant     string  `json:"variant"`
		Eligibility string  `json:"eligibility"`
	}{name, mode, amount, currency, variant, eligibility})
	if err != nil {
		return err
	}
	source.Content = string(content)
	return nil
}
