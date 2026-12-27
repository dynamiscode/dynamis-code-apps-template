package uiapi

import "net/http"

// ClientsCatalogSettingsRoutes registers the Clients+Catalog composition's settings HTTP routes.
var ClientsCatalogSettingsRoutes = SettingsRouteSet{
	ID:       "clients-catalog",
	Register: registerClientsCatalogSettingsRoutes,
}

func init() { registerDefaultSettingsRouteSet(ClientsCatalogSettingsRoutes) }

func registerClientsCatalogSettingsRoutes(mux *http.ServeMux, h *Handler) {
	if h.reminderAuthority != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/reminder-authority", h.workspaceReminderAuthority)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/reminder-authority", h.updateReminderAuthority)
	}
}
