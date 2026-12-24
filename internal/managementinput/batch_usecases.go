package managementinput

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for managed-workspace grant,
// limit, and management preset mutations.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"managed_grants_update",
		"managed_limits_update",
		"management_preset_create",
		"management_preset_update",
		"management_preset_delete",
	})
}
