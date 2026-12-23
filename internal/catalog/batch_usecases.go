package catalog

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for catalog entry and price
// mutations. catalog_delete stays single-action because deletion is
// approval-gated.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"catalog_create",
		"catalog_update",
		"catalog_archive",
		"catalog_unarchive",
		"catalog_price_add",
		"catalog_price_update",
		"catalog_price_delete",
	})
}
