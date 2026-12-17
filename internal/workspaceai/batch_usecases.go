package workspaceai

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for workspace AI provider,
// model allowlist, skill enablement, and approval exception mutations.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"workspace_ai_provider_save_v1",
		"workspace_ai_provider_delete_v1",
		"workspace_ai_model_default_set_v1",
		"workspace_ai_model_enabled_set_v1",
		"workspace_ai_model_delete_v1",
		"workspace_ai_skills_update_v1",
		"workspace_ai_exceptions_update_v1",
	})
}
