package catalog

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for catalog entry and price
// mutations. catalog_delete_v1 stays single-action because deletion is
// approval-gated.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"catalog_create_v1",
		"catalog_update_v1",
		"catalog_archive_v1",
		"catalog_unarchive_v1",
		"catalog_price_add_v1",
		"catalog_price_update_v1",
		"catalog_price_delete_v1",
	})
}
