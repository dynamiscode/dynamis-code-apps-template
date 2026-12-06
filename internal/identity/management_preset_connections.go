package identity

import (
	"context"
	"database/sql"
	"encoding/base64"
)

type PresetConnectionSummary struct {
	Provider      string `json:"provider"`
	SenderAddress string `json:"senderAddress"`
	SenderName    string `json:"senderName"`
}

// ManagedPresetConnections handles encrypted connection snapshots inside the caller's transaction.
type ManagedPresetConnections interface {
	CapturePresetConnection(context.Context, *sql.Tx, Principal) ([]byte, error)
	DescribePresetConnection([]byte) (PresetConnectionSummary, error)
	ApplyPresetConnection(context.Context, *sql.Tx, Principal, WorkspaceID, []byte, AuditContext) error
	ResetPresetConnection(context.Context, *sql.Tx, Principal, WorkspaceID, AuditContext) error
}

// SetManagedPresetConnections configures connection snapshot handling before serving requests.
func (s *Service) SetManagedPresetConnections(connections ManagedPresetConnections) {
	s.presetConnections = connections
}

func (s *Service) describePresetConnection(controls *ManagementPresetControls, encoded string) (*PresetConnectionSummary, error) {
	if controls == nil || controls.Connection != PresetSet {
		return nil, nil
	}
	if s.presetConnections == nil {
		return nil, ErrInvalidProfile
	}
	snapshot, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	summary, err := s.presetConnections.DescribePresetConnection(snapshot)
	if err != nil {
		return nil, err
	}
	return &summary, nil
}
