package uiapi

import "net/http"

// FilesSettingsRoutes registers the Files capability's settings HTTP routes.
var FilesSettingsRoutes = SettingsRouteSet{
	ID:       "files",
	Register: registerFilesSettingsRoutes,
}

func init() { registerDefaultSettingsRouteSet(FilesSettingsRoutes) }

func registerFilesSettingsRoutes(mux *http.ServeMux, h *Handler) {
	if h.files != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/files/export", h.filesExportPage)
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/files/export/{fileId}/download", h.filesExportDownload)
	}
}
