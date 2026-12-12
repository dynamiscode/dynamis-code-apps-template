package identity

import (
	"context"
	"database/sql"
)

func (s *Service) lockManagedGrantGraph(ctx context.Context, tx *sql.Tx) error {
	result, err := s.exec(ctx, tx, `UPDATE managed_workspace_capacity_revision SET revision = revision + 1 WHERE id = 1`)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrManagedWorkspaceCapacityUncertain
	}
	return nil
}
