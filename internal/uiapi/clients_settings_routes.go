package uiapi

import "net/http"

// ClientsSettingsRoutes registers the Clients capability's settings HTTP routes.
var ClientsSettingsRoutes = SettingsRouteSet{
	ID:       "clients",
	Register: registerClientsSettingsRoutes,
}

func init() { registerDefaultSettingsRouteSet(ClientsSettingsRoutes) }

func registerClientsSettingsRoutes(mux *http.ServeMux, h *Handler) {
	if h.home != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/engagement-stages", h.engagementStagesContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/engagement-stages", h.createEngagementStage)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/engagement-stages/batch", h.createEngagementStageConfiguration)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/engagement-stages/label", h.setEngagementStageLabel)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/engagement-stages/{stageId}/rename", h.renameEngagementStage)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/engagement-stages/reorder", h.reorderEngagementStages)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/engagement-stages/{stageId}/archive", h.archiveEngagementStage)
	}
	if h.intake != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/authorities/intake-email", h.workspaceIntakeEmailAuthority)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/authorities/intake-email/save", h.saveIntakeEmailAuthority)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/authorities/intake-email/clear", h.clearIntakeEmailAuthority)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/authorities/intake-email/retry", h.retryIntakeEmailDeliveries)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/intake", h.workspaceIntakeSettings)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/intake/{action}", h.intakeSettingsMutation)
	}
	if h.clientFields != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/client-fields", h.clientFieldsContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/client-fields", h.createClientField)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/client-fields/batch", h.createClientFieldBatch)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/client-fields/{fieldId}/archive", h.archiveClientField)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/client-fields/{fieldId}/restore", h.restoreClientField)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/client-fields/{fieldId}/delete", h.deleteClientField)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/client-fields/{fieldId}/options", h.createClientFieldOption)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/client-fields/{fieldId}/options/{optionId}/delete", h.deleteClientFieldOption)
	}
	mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/settings/general/terminology", h.updateWorkspaceGeneralTerminology)
}
