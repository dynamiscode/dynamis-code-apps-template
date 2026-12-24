package catalogclients

import "example.com/dynamis-code/apps-template/internal/usecases"

// BatchUseCases returns bounded batch wrappers for scheduling booking
// mutations.
func BatchUseCases(parents []*usecases.Descriptor) ([]*usecases.Descriptor, error) {
	return usecases.DefineBatchActionsForIDs(parents, []string{
		"scheduling_booking_create",
		"scheduling_booking_move",
		"scheduling_booking_status_set",
		"scheduling_booking_engagement_set",
	})
}
