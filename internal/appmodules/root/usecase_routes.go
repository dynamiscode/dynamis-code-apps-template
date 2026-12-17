package root

import (
	"fmt"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

func mountUseCaseAPIRoutes(shared *base.Services, registry *usecases.Registry, kernel *usecases.Kernel, exposure usecases.Exposure) error {
	if shared == nil || shared.Router == nil {
		return fmt.Errorf("mount use-case API routes: router is required")
	}
	adapter, err := httpadapter.New(registry, kernel, usecases.SurfaceAPI, exposure, func(request *http.Request) (httpadapter.Authentication, error) {
		parts := strings.Fields(request.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			return httpadapter.Authentication{}, fmt.Errorf("%w: bearer token required", identity.ErrForbidden)
		}
		principal, err := shared.Identity.AuthenticateAPIToken(request.Context(), parts[1], "", identity.AuditContext{RequestID: request.Header.Get("X-Request-ID")})
		if err != nil {
			return httpadapter.Authentication{}, fmt.Errorf("%w: %v", identity.ErrForbidden, err)
		}
		workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
		return httpadapter.Authentication{
			Actor: principal, WorkspaceID: workspaceID, PrincipalKind: usecases.PrincipalAPIToken,
			RequestID: request.Header.Get("X-Request-ID"), IdempotencyKey: request.Header.Get("Idempotency-Key"),
		}, nil
	})
	if err != nil {
		return fmt.Errorf("compose API use-case adapter: %w", err)
	}
	mux := http.NewServeMux()
	if err := adapter.Register(mux); err != nil {
		return fmt.Errorf("register API use-case routes: %w", err)
	}
	for _, descriptor := range registry.ForSurface(usecases.SurfaceAPI) {
		if !exposure.Allows(registry, descriptor, usecases.SurfaceAPI) {
			continue
		}
		for _, binding := range descriptor.Routes() {
			if binding.Surface != usecases.SurfaceAPI {
				continue
			}
			if err := shared.Router.Handle(binding.Path, mux); err != nil {
				return fmt.Errorf("mount use-case API route %s: %w", binding.Path, err)
			}
		}
	}
	return nil
}
