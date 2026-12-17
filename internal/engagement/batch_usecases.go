package engagement

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for engagement and stage
// actions. engagements_bulk_move_v1 already exists and is excluded.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"engagements_create_v1",
		"engagements_rename_v1",
		"engagements_notes_set_v1",
		"engagements_set_assignee_v1",
		"engagement_stages_create_v1",
		"engagement_stages_rename_v1",
		"engagement_stages_archive_v1",
	})
}
