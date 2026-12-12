package identity

import (
	"context"
	"database/sql"
	"errors"
	"sort"
)

// applyPresetControlsInTx applies only explicitly included controls.
// The caller must hold the management graph lock and commit the transaction.
func (s *Service) applyPresetControlsInTx(ctx context.Context, tx *sql.Tx, actor Principal, target WorkspaceID, controls ManagementPresetControls, connection []byte, audit AuditContext) error {
	if err := s.validatePresetAvailability(ctx, tx, controls); err != nil {
		return err
	}
	if controls.Descendants != nil || controls.Memberships != nil || controls.Clients != nil || controls.RetainedBytes != nil {
		var descendants, memberships, clients, retainedBytes sql.NullInt64
		err := s.queryRow(ctx, tx, `SELECT descendant_workspace_limit, membership_limit, client_limit, retained_file_bytes_limit FROM managed_workspace_limits WHERE workspace_id = ?`, target).Scan(&descendants, &memberships, &clients, &retainedBytes)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		limits := ManagedWorkspaceLimits{}
		if descendants.Valid {
			limits.Descendants = &descendants.Int64
		}
		if memberships.Valid {
			limits.Memberships = &memberships.Int64
		}
		if clients.Valid {
			limits.Clients = &clients.Int64
		}
		if retainedBytes.Valid {
			limits.RetainedBytes = &retainedBytes.Int64
		}
		set := func(control *PresetLimit, value **int64) {
			if control == nil {
				return
			}
			if control.Action == PresetReset {
				*value = nil
			} else {
				*value = &control.Value
			}
		}
		set(controls.Descendants, &limits.Descendants)
		set(controls.Memberships, &limits.Memberships)
		set(controls.Clients, &limits.Clients)
		set(controls.RetainedBytes, &limits.RetainedBytes)
		if err := s.setManagedLimitsInTx(ctx, tx, actor, target, limits, audit, false, false); err != nil {
			return err
		}
	}
	features := make([]string, 0, len(controls.Features))
	for feature := range controls.Features {
		features = append(features, feature)
	}
	sort.Strings(features)
	for _, feature := range features {
		if err := s.setManagedFeatureRestrictionInTx(ctx, tx, actor, target, feature, controls.Features[feature] == PresetSet, audit); err != nil {
			return err
		}
	}
	if controls.Connection != "" {
		if s.presetConnections == nil {
			return ErrInvalidProfile
		}
		if controls.Connection == PresetSet {
			if err := s.presetConnections.ApplyPresetConnection(ctx, tx, actor, target, connection, audit); err != nil {
				return err
			}
		} else if err := s.presetConnections.ResetPresetConnection(ctx, tx, actor, target, audit); err != nil {
			return err
		}
	}
	return nil
}
