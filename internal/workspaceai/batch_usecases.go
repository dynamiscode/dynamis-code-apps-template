package workspaceai

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for workspace AI provider,
// model allowlist, skill enablement, and approval exception mutations.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"workspace_ai_provider_save",
		"workspace_ai_provider_delete",
		"workspace_ai_model_default_set",
		"workspace_ai_model_enabled_set",
		"workspace_ai_model_delete",
		"workspace_ai_skills_update",
		"workspace_ai_exceptions_update",
	})
}
