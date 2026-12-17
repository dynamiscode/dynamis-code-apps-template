package scheduling

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for scheduling resource
// mutations. Working-hours and time-zone updates remain single aggregate
// workspace actions.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"scheduling_resource_create_v1",
		"scheduling_resource_update_v1",
	})
}
