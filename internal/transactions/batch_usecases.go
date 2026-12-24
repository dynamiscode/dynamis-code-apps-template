package transactions

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for payment method and expense
// category mutations. Financial transaction create, update, and void remain
// single approval-gated actions.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"transactions_method_create",
		"transactions_method_update",
		"transactions_category_create",
		"transactions_category_rename",
		"transactions_category_archive",
	})
}
