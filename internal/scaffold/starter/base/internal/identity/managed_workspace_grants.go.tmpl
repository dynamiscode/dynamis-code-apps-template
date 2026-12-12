package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// ManagementRight separates authority to use a control from authority to pass it on.
type ManagementRight struct {
	Exercise bool `json:"exercise"`
	Delegate bool `json:"delegate"`
}

type ManagementGrants struct {
	Limits      ManagementRight `json:"limits"`
	Features    ManagementRight `json:"features"`
	Connections ManagementRight `json:"connections"`
}

func (g ManagementGrants) within(allowed ManagementGrants) bool {
	return (!g.Limits.Exercise || allowed.Limits.Exercise) && (!g.Limits.Delegate || allowed.Limits.Delegate) &&
		(!g.Features.Exercise || allowed.Features.Exercise) && (!g.Features.Delegate || allowed.Features.Delegate) &&
		(!g.Connections.Exercise || allowed.Connections.Exercise) && (!g.Connections.Delegate || allowed.Connections.Delegate)
}

// Expands reports whether any proposed right exceeds the current grant.
func (g ManagementGrants) Expands(current ManagementGrants) bool {
	return !g.within(current)
}

func (g ManagementGrants) intersect(other ManagementGrants) ManagementGrants {
	return ManagementGrants{
		Limits:      ManagementRight{g.Limits.Exercise && other.Limits.Exercise, g.Limits.Delegate && other.Limits.Delegate},
		Features:    ManagementRight{g.Features.Exercise && other.Features.Exercise, g.Features.Delegate && other.Features.Delegate},
		Connections: ManagementRight{g.Connections.Exercise && other.Connections.Exercise, g.Connections.Delegate && other.Connections.Delegate},
	}
}

func (g ManagementGrants) union(other ManagementGrants) ManagementGrants {
	return ManagementGrants{
		Limits:      ManagementRight{g.Limits.Exercise || other.Limits.Exercise, g.Limits.Delegate || other.Limits.Delegate},
		Features:    ManagementRight{g.Features.Exercise || other.Features.Exercise, g.Features.Delegate || other.Features.Delegate},
		Connections: ManagementRight{g.Connections.Exercise || other.Connections.Exercise, g.Connections.Delegate || other.Connections.Delegate},
	}
}

func unrestrictedManagementGrants() ManagementGrants {
	return ManagementGrants{ManagementRight{true, true}, ManagementRight{true, true}, ManagementRight{true, true}}
}

func decodeManagementGrants(value string) (ManagementGrants, error) {
	var grants ManagementGrants
	if err := json.Unmarshal([]byte(value), &grants); err != nil {
		return ManagementGrants{}, err
	}
	return grants, nil
}

func encodeManagementGrants(grants ManagementGrants) string {
	value, _ := json.Marshal(grants)
	return string(value)
}

// managementDelegation returns the maximum rights a workspace can grant to a child.
func (s *Service) managementDelegation(ctx context.Context, q rowQueryer, workspace WorkspaceID) (ManagementGrants, error) {
	allowed := unrestrictedManagementGrants()
	seen := map[WorkspaceID]bool{}
	for {
		if seen[workspace] {
			return ManagementGrants{}, ErrForbidden
		}
		seen[workspace] = true
		var parent WorkspaceID
		var encoded string
		err := s.queryRow(ctx, q, `SELECT managing_workspace_id, grants FROM managed_workspace_relationships WHERE workspace_id = ?`, workspace).Scan(&parent, &encoded)
		if errors.Is(err, sql.ErrNoRows) {
			return allowed, nil
		}
		if err != nil {
			return ManagementGrants{}, err
		}
		grants, err := decodeManagementGrants(encoded)
		if err != nil {
			return ManagementGrants{}, err
		}
		allowed = allowed.intersect(ManagementGrants{
			Limits:      ManagementRight{grants.Limits.Exercise && grants.Limits.Delegate, grants.Limits.Exercise && grants.Limits.Delegate},
			Features:    ManagementRight{grants.Features.Exercise && grants.Features.Delegate, grants.Features.Exercise && grants.Features.Delegate},
			Connections: ManagementRight{grants.Connections.Exercise && grants.Connections.Delegate, grants.Connections.Exercise && grants.Connections.Delegate},
		})
		workspace = parent
	}
}
