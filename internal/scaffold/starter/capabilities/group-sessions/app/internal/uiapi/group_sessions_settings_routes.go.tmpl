package uiapi

import "net/http"

// GroupSessionsSettingsRoutes registers the GroupSessions capability's settings HTTP routes.
var GroupSessionsSettingsRoutes = SettingsRouteSet{
	ID:       "group-sessions",
	Register: registerGroupSessionsSettingsRoutes,
}

func init() { registerDefaultSettingsRouteSet(GroupSessionsSettingsRoutes) }

func registerGroupSessionsSettingsRoutes(mux *http.ServeMux, h *Handler) {
	if h.followUps != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/client-followups", h.clientFollowUpSettings)
		mux.HandleFunc("PATCH "+prefix+"/workspaces/{workspaceId}/settings/client-followups", h.updateClientFollowUpSettings)
	}
}
