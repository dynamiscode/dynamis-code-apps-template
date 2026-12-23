package clients

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for client and custom-field
// actions that do not already have one. Bulk archive and unarchive are
// registered by BulkUseCases and intentionally excluded here.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	ids := []string{
		"clients_create",
		"clients_update",
		"clients_value_set",
		"clients_value_clear",
		"clients_timeline_add",
		"client_fields_define",
		"client_fields_archive",
		"client_fields_restore",
		"client_field_options_add",
		"client_field_options_delete",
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
