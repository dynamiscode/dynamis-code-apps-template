package files

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for JSON file control actions.
// Binary content transfer and download stay outside use-case batches.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"files_create",
		"files_upload_initiate",
		"files_upload_complete",
		"files_upload_cancel",
		"files_upload_acknowledge",
		"files_copy",
		"files_version_upload",
	})
}
