package root

import (
	"fmt"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func mountUseCaseAPIRoutes(shared *base.Services, registry *usecases.Registry, kernel *usecases.Kernel, exposure usecases.Exposure) error {
	if shared == nil || shared.Router == nil {
		return fmt.Errorf("mount use-case API routes: router is required")
	}
	return httpapi.MountUseCaseAPIRoutes(shared.Router, registry, kernel, exposure)
}
