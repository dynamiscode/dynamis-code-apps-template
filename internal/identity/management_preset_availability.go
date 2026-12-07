package identity

import (
	"context"
	"errors"
	"fmt"
)

var ErrManagementPresetUnavailable = errors.New("management preset control is unavailable")

func (s *Service) validatePresetAvailability(ctx context.Context, q rowQueryer, controls ManagementPresetControls) error {
	versions := map[string]int{"clients": 22, "catalog": 40, "transactions": 57, "files": 14}
	needed := make(map[string]bool, len(controls.Features)+1)
	for feature := range controls.Features {
		needed[feature] = true
	}
	if controls.Clients != nil {
		needed["clients"] = true
	}
	if controls.RetainedBytes != nil {
		needed["files"] = true
	}
	for feature := range needed {
		var installed int
		if err := s.queryRow(ctx, q, `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, versions[feature]).Scan(&installed); err != nil {
			return err
		}
		if installed == 0 {
			return fmt.Errorf("%w: %s", ErrManagementPresetUnavailable, feature)
		}
	}
	return nil
}
