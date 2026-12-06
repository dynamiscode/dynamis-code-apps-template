package identity

import (
	"context"
	"database/sql"
)

// ManagedPresetConnections handles encrypted connection snapshots inside the caller's transaction.
type ManagedPresetConnections interface {
	CapturePresetConnection(context.Context, *sql.Tx, Principal) ([]byte, error)
	ApplyPresetConnection(context.Context, *sql.Tx, Principal, WorkspaceID, []byte, AuditContext) error
	ResetPresetConnection(context.Context, *sql.Tx, Principal, WorkspaceID, AuditContext) error
}

// SetManagedPresetConnections configures connection snapshot handling before serving requests.
func (s *Service) SetManagedPresetConnections(connections ManagedPresetConnections) {
	s.presetConnections = connections
}
