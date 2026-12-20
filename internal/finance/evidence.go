package finance

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
	platformid "example.com/dynamis-code/apps-template/internal/platform/id"
)

// EvidenceFile is permitted metadata for an authorized ready file reference.
// File bytes are never included in finance reads or workspace exports.
type EvidenceFile struct {
	ID           string  `json:"id"`
	OriginalName string  `json:"originalName"`
	DetectedMIME *string `json:"detectedMime,omitempty"`
	Size         int64   `json:"size"`
}

type CollectionAttestation struct {
	ID                int64           `json:"id,string"`
	CollectionID      int64           `json:"collectionId,string"`
	AmountMinor       int64           `json:"amountMinor,string"`
	Currency          string          `json:"currency"`
	EvidenceReference string          `json:"evidenceReference"`
	Reason            string          `json:"reason"`
	FileID            string          `json:"fileId,omitempty"`
	EvidenceAvailable *bool           `json:"evidenceAvailable,omitempty"`
	File              *EvidenceFile   `json:"file,omitempty"`
	CreatedBy         identity.UserID `json:"createdBy"`
	CreatedAt         string          `json:"createdAt"`
}

func evidenceFileDetails(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, fileID int64) (*EvidenceFile, error) {
	if fileID <= 0 {
		return nil, nil
	}
	var file EvidenceFile
	var mime sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT original_name,detected_mime,size FROM files WHERE workspace_id=$1 AND id=$2 AND status='ready'`, workspace, fileID).Scan(&file.OriginalName, &mime, &file.Size)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	file.ID = platformid.EncodeKey(platformid.TypeFile, fileID)
	if file.ID == "" {
		return nil, nil
	}
	if mime.Valid {
		file.DetectedMIME = &mime.String
	}
	return &file, nil
}

// ListCollectionAttestations returns evidence reviews for one authorized collection.
// Metadata for an inaccessible, insufficiently scoped, non-ready or foreign file is omitted.
func (s *Service) ListCollectionAttestations(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, collectionID int64) ([]CollectionAttestation, error) {
	if collectionID <= 0 {
		return nil, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.providerAccess(ctx, tx, actor, workspace, false); err != nil {
		return nil, err
	}
	collection, err := scanProviderCollection(tx.QueryRowContext(ctx, `SELECT `+providerCollectionFields+` FROM finance_provider_collections WHERE workspace_id=$1 AND id=$2`, workspace, collectionID))
	if err != nil {
		return nil, err
	}
	if _, err = s.providerReceivable(ctx, tx, actor, workspace, collection.ReceivableID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,collection_id,amount_minor,evidence_reference,reason,file_id,actor_id,created_at FROM finance_stripe_collection_attestations WHERE workspace_id=$1 AND collection_id=$2 ORDER BY id`, workspace, collectionID)
	if err != nil {
		return nil, err
	}
	result := []CollectionAttestation{}
	for rows.Next() {
		var item CollectionAttestation
		var fileID sql.NullInt64
		if err = rows.Scan(&item.ID, &item.CollectionID, &item.AmountMinor, &item.EvidenceReference, &item.Reason, &fileID, &item.CreatedBy, &item.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		item.Currency = collection.Currency
		if fileID.Valid {
			available, statusErr := s.cardEvidenceStatus(ctx, tx, actor, workspace, fileID.Int64)
			if statusErr != nil {
				rows.Close()
				return nil, statusErr
			}
			item.EvidenceAvailable = &available
			if available {
				file, fileErr := evidenceFileDetails(ctx, tx, workspace, fileID.Int64)
				if fileErr != nil {
					rows.Close()
					return nil, fileErr
				}
				if file != nil {
					item.FileID = file.ID
					item.File = file
				} else {
					unavailable := false
					item.EvidenceAvailable = &unavailable
				}
			}
		}
		result = append(result, item)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}
