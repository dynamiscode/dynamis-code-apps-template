package managementinput

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for managed-workspace grant,
// limit, and management preset mutations.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"managed_grants_update_v1",
		"managed_limits_update_v1",
		"management_preset_create_v1",
		"management_preset_update_v1",
		"management_preset_delete_v1",
	})
}
