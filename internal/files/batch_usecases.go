package files

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for JSON file control actions.
// Binary content transfer and download stay outside use-case batches.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"files_create_v1",
		"files_upload_initiate_v1",
		"files_upload_complete_v1",
		"files_upload_cancel_v1",
		"files_upload_acknowledge_v1",
		"files_copy_v1",
		"files_version_upload_v1",
	})
}
