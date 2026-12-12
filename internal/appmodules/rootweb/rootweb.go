package rootweb

import (
	"net/http"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	clientmodule "example.com/dynamis-code/apps-template/internal/appmodules/clients"
	"example.com/dynamis-code/apps-template/internal/appmodules/core"
	"example.com/dynamis-code/apps-template/internal/appmodules/files"
	"example.com/dynamis-code/apps-template/internal/oidcflow"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/realtime"
	"example.com/dynamis-code/apps-template/internal/transfer"
)

func Handler(shared *base.Services, rootConfig config.RootConfig, coreServices *core.Services, fileServices *files.Services, clientServices *clientmodule.Services, streams *realtime.Handler) (http.Handler, error) {
	shared.Identity.SetWorkspaceMode(rootConfig.WorkspaceMode)
	mux := http.NewServeMux()
	oidc := oidcflow.New(shared.Identity, shared.OIDC)
	mux.HandleFunc("GET /auth/oidc/{providerId}", oidc.Begin)
	mux.HandleFunc("GET /auth/oidc/{providerId}/callback", oidc.Callback)
	mux.HandleFunc("GET /notifications/events", streams.Notifications)
	mux.HandleFunc("GET /workspaces/{workspaceId}/clients/events", streams.Clients(clientServices.Clients))
	transfers := transfer.New(shared.Identity, coreServices.Portability, shared.Logger)
	mux.HandleFunc("GET /workspaces/{workspaceId}/settings/export/download", transfers.ExportWorkspace)
	if fileServices.Files != nil {
		mux.HandleFunc("POST /workspaces/{workspaceId}/files", transfers.Upload(fileServices.Files, rootConfig.Storage.MaxObjectBytes))
		mux.HandleFunc("POST /workspaces/{workspaceId}/files/{fileId}/versions", transfers.Upload(fileServices.Files, rootConfig.Storage.MaxObjectBytes))
		mux.HandleFunc("GET /workspaces/{workspaceId}/files/{fileId}/content", transfers.Download(fileServices.Files))
	}
	return mux, nil
}
