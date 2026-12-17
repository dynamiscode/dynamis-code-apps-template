package notifications

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns a bounded batch wrapper for marking notifications read.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"notification_mark_read_v1",
	})
}
