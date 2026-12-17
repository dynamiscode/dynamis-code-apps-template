package transactions

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for payment method and expense
// category mutations. Financial transaction create, update, and void remain
// single approval-gated actions.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"transactions_method_create_v1",
		"transactions_method_update_v1",
		"transactions_category_create_v1",
		"transactions_category_rename_v1",
		"transactions_category_archive_v1",
	})
}
