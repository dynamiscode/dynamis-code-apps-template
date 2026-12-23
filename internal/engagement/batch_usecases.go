package engagement

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for engagement and stage
// actions. engagements_bulk_move already exists and is excluded.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"engagements_create",
		"engagements_rename",
		"engagements_notes_set",
		"engagements_set_assignee",
		"engagement_stages_create",
		"engagement_stages_rename",
		"engagement_stages_archive",
	})
}
