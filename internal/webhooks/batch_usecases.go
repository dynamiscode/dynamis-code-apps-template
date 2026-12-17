package webhooks

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for webhook create and delete.
// Secret rotation stays a single credential action.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"webhook_create_v1",
		"webhook_delete_v1",
	})
}
