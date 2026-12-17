package files

import (
	"fmt"

	"example.com/dynamis-code/apps-template/api"
	appfiles "example.com/dynamis-code/apps-template/internal/files"
	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
)

// FileResponse is the public file payload shape shared with the use-case
// descriptors in internal/files.
type FileResponse struct {
	appfiles.File
	UploadURL     string            `json:"uploadUrl,omitempty"`
	UploadHeaders map[string]string `json:"uploadHeaders,omitempty"`
	CompleteURL   string            `json:"completeUrl,omitempty"`
	StatusURL     string            `json:"statusUrl,omitempty"`
	DownloadURL   string            `json:"downloadUrl,omitempty"`
}

// Register publishes the files OpenAPI contract while every operation is
// served by registry descriptors mounted by the use-case adapters. Operations
// stay excluded here so the legacy router never shadows a descriptor route.
func Register(router *httpapi.Router, service *appfiles.Service) error {
	if service == nil {
		return fmt.Errorf("register files HTTP: nil service")
	}
	spec, err := api.Compose("files")
	if err != nil {
		return err
	}
	excluded := map[string]bool{
		"listFiles": true, "createFile": true, "getFile": true, "getFileContent": true,
		"initiateFileUpload": true, "completeFileUpload": true, "uploadFileContent": true,
		"getFileUploadStatus": true, "cancelFileUpload": true, "copyFile": true,
		"listFileVersions": true, "initiateFileVersion": true,
	}
	return router.RegisterExcept(spec, nil, excluded)
}
