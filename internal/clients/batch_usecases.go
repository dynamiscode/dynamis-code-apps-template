package clients

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for client and custom-field
// actions that do not already have one. Bulk archive and unarchive are
// registered by BulkUseCases and intentionally excluded here.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	ids := []string{
		"clients_create_v1",
		"clients_update_v1",
		"clients_value_set_v1",
		"clients_value_clear_v1",
		"clients_timeline_add_v1",
		"client_fields_define_v1",
		"client_fields_archive_v1",
		"client_fields_restore_v1",
		"client_field_options_add_v1",
		"client_field_options_delete_v1",
	}
	specs := make([]usecases.BatchActionSpec, 0, len(ids))
	for _, id := range ids {
		specs = append(specs, usecases.BatchActionSpec{
			ParentID:          id,
			SupportedSurfaces: []usecases.Surface{usecases.SurfaceAssistant},
			DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAssistant},
		})
	}
	return usecases.DefineBatchActions(parents, specs)
}
