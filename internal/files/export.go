package files

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

type exportFile struct {
	ID        FileID           `json:"id"`
	OwnerID   *identity.UserID `json:"ownerUserId"`
	Name      string           `json:"originalName"`
	MIME      *string          `json:"detectedMime"`
	Size      int64            `json:"size"`
	SHA256    *string          `json:"sha256"`
	CreatedAt string           `json:"createdAt"`
	UpdatedAt string           `json:"updatedAt"`
	RootID    FileID           `json:"rootId"`
	Version   int64            `json:"versionNumber"`
}

func (s *Service) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "files:read")
	if errors.Is(err, identity.ErrForbidden) {
		plan, err = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspace, "files:read")
	}
	if errors.Is(err, identity.ErrForbidden) && actor.WorkspaceID == workspace {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	if !plan.Allows(identity.ResourceAttributes{}) {
		return nil, 0, identity.ErrForbidden
	}
	if limit <= 0 {
		return nil, 0, ErrInvalidInput
	}
	memberPlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "members:read")
	if errors.Is(err, identity.ErrForbidden) {
		memberPlan, err = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspace, "members:read")
	}
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		return nil, 0, err
	}
	readMembers := err == nil && memberPlan.Allows(identity.ResourceAttributes{})
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT f.id, f.owner_user_id, f.original_name, f.detected_mime, f.size, f.sha256, f.created_at, f.updated_at, COALESCE(v.root_id, f.id), COALESCE(v.version_number, 1), root.id FROM files f LEFT JOIN file_version_lineage v ON v.file_id = f.id LEFT JOIN files root ON root.id = COALESCE(v.root_id, f.id) AND root.workspace_id = f.workspace_id AND root.status = 'ready' WHERE f.workspace_id = ? AND f.status = 'ready' ORDER BY f.id LIMIT ?`), workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	files := []exportFile{}
	for rows.Next() {
		var f exportFile
		var root sql.NullInt64
		if err := rows.Scan(&f.ID, &f.OwnerID, &f.Name, &f.MIME, &f.Size, &f.SHA256, &f.CreatedAt, &f.UpdatedAt, &f.RootID, &f.Version, &root); err != nil {
			return nil, 0, err
		}
		if !root.Valid {
			return nil, 0, identity.ErrForbidden
		}
		if f.OwnerID != nil && *f.OwnerID != actor.UserID && !readMembers {
			f.OwnerID = nil
		}
		files = append(files, f)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return map[string]any{"files": files}, len(files), nil
}
