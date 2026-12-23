package listviews

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for saved list view create,
// update, and delete.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"list_view_create",
		"list_view_update",
		"list_view_delete",
	})
}
