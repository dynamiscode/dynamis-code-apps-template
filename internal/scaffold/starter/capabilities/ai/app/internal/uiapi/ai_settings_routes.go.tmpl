package uiapi

import "net/http"

// AISettingsRoutes registers the AI capability's settings HTTP routes.
var AISettingsRoutes = SettingsRouteSet{
	ID:       "ai",
	Register: registerAISettingsRoutes,
}

func init() { registerDefaultSettingsRouteSet(AISettingsRoutes) }

func registerAISettingsRoutes(mux *http.ServeMux, h *Handler) {
	if h.ai != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ai", h.workspaceAISettings)
		mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/settings/ai", h.updateWorkspaceAISettings)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/enable", h.enableWorkspaceAISettings)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/disable", h.disableWorkspaceAISettings)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ai/skills", h.workspaceAISkills)
		mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/settings/ai/skills", h.updateWorkspaceAISkills)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ai/exceptions", h.workspaceAIExceptions)
		mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/settings/ai/exceptions", h.updateWorkspaceAIExceptions)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ai/provider-privacy", h.workspaceAIProviderPrivacy)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/provider-privacy", h.workspaceAIProviderPrivacy)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ai/providers", h.workspaceAIProviders)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/providers", h.saveWorkspaceAIProvider)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/providers/{connectionId}/delete", h.deleteWorkspaceAIProvider)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ai/models", h.workspaceAIModels)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/models/default", h.setWorkspaceAIModelDefault)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/models/enabled", h.setWorkspaceAIModelEnabled)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/ai/models/delete", h.deleteWorkspaceAIModel)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/ai/catalog", h.workspaceAICatalog)
	}
}
