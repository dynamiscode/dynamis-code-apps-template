package contractgen

import (
	"fmt"
	"sort"
	"strings"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

func surfacePathPrefix(surface usecases.Surface, version string) string {
	switch surface {
	case usecases.SurfaceAPI:
		return "/api/" + version + "/"
	case usecases.SurfacePrivateUI:
		return "/_internal/ui/" + version + "/"
	default:
		return ""
	}
}

// ValidateSurfaceMetadata checks that registered routes and tools agree with
// descriptor surface declarations, exposure policy, and the principal kinds
// each surface adapter can authenticate.
func ValidateSurfaceMetadata(registry *usecases.Registry, exposure usecases.Exposure) error {
	if registry == nil {
		return fmt.Errorf("use case registry is required")
	}
	problems := make([]string, 0)
	if err := registry.Validate(); err != nil {
		problems = append(problems, err.Error())
	}
	if err := exposure.Validate(registry); err != nil {
		problems = append(problems, err.Error())
	}

	descriptors := registry.All()
	sort.Slice(descriptors, func(i, j int) bool { return descriptors[i].ID < descriptors[j].ID })
	seenRoutes := make(map[string]string)
	for _, descriptor := range descriptors {
		if len(descriptor.InputSchema()) == 0 {
			problems = append(problems, fmt.Sprintf("use case %q has an empty input schema", descriptor.ID))
		}
		for _, route := range descriptor.Routes() {
			if !descriptor.Supports(route.Surface) {
				problems = append(problems, fmt.Sprintf("use case %q route %s %s targets unsupported surface %q", descriptor.ID, route.Method, route.Path, route.Surface))
			}
			prefix := surfacePathPrefix(route.Surface, descriptor.EffectiveVersion())
			httpSurface := prefix != ""
			switch {
			case !httpSurface:
				problems = append(problems, fmt.Sprintf("use case %q route %s %s targets non-HTTP surface %q", descriptor.ID, route.Method, route.Path, route.Surface))
			case !strings.HasPrefix(route.Path, prefix):
				problems = append(problems, fmt.Sprintf("use case %q route %s %s must use prefix %q for surface %q", descriptor.ID, route.Method, route.Path, prefix, route.Surface))
			}
			if httpSurface && exposure.Allows(registry, descriptor, route.Surface) && !allowsRoutePrincipal(descriptor, route.Surface) {
				problems = append(problems, fmt.Sprintf("use case %q route %s %s on %q does not allow a principal kind that surface can authenticate (%s)", descriptor.ID, route.Method, route.Path, route.Surface, routePrincipalRequirement(descriptor, route.Surface)))
			}
			key := string(route.Surface) + "\x00" + route.Method + "\x00" + route.Path
			if existing, found := seenRoutes[key]; found {
				problems = append(problems, fmt.Sprintf("route %s %s on surface %q is declared by both %q and %q", route.Method, route.Path, route.Surface, existing, descriptor.ID))
			} else {
				seenRoutes[key] = descriptor.ID
			}
		}
		for _, surface := range []usecases.Surface{usecases.SurfaceMCP, usecases.SurfaceAssistant} {
			if !exposure.Allows(registry, descriptor, surface) {
				continue
			}
			if !allowsToolPrincipalForSurface(descriptor.PrincipalKinds, surface) {
				problems = append(problems, fmt.Sprintf("use case %q is exposed on %q but does not allow a principal kind that surface can authenticate (%s)", descriptor.ID, surface, surfacePrincipalRequirement(surface)))
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}
	sort.Strings(problems)
	return fmt.Errorf("surface metadata validation failed: %s", strings.Join(problems, "; "))
}

func allowsRoutePrincipal(descriptor *usecases.Descriptor, surface usecases.Surface) bool {
	switch surface {
	case usecases.SurfaceAPI:
		return containsPrincipal(descriptor.PrincipalKinds, routeAPIPrincipal(descriptor))
	case usecases.SurfacePrivateUI:
		return containsPrincipal(descriptor.PrincipalKinds, routePrivateUIPrincipal(descriptor))
	default:
		return false
	}
}

func routeAPIPrincipal(descriptor *usecases.Descriptor) usecases.PrincipalKind {
	if descriptor.Scope == usecases.ScopeToken {
		return usecases.PrincipalCapabilityToken
	}
	return usecases.PrincipalAPIToken
}

func routePrivateUIPrincipal(descriptor *usecases.Descriptor) usecases.PrincipalKind {
	switch descriptor.Scope {
	case usecases.ScopeToken:
		return usecases.PrincipalCapabilityToken
	case usecases.ScopePlatform:
		return usecases.PrincipalPrivateUIService
	default:
		return usecases.PrincipalUser
	}
}

func routePrincipalRequirement(descriptor *usecases.Descriptor, surface usecases.Surface) string {
	if surface == usecases.SurfacePrivateUI {
		return string(routePrivateUIPrincipal(descriptor))
	}
	return string(routeAPIPrincipal(descriptor))
}

func allowsToolPrincipalForSurface(kinds []usecases.PrincipalKind, surface usecases.Surface) bool {
	switch surface {
	case usecases.SurfaceMCP:
		return containsPrincipal(kinds, usecases.PrincipalAPIToken) || containsPrincipal(kinds, usecases.PrincipalUser)
	case usecases.SurfaceAssistant:
		return containsPrincipal(kinds, usecases.PrincipalAssistantDelegation)
	default:
		return false
	}
}

func surfacePrincipalRequirement(surface usecases.Surface) string {
	switch surface {
	case usecases.SurfaceMCP:
		return string(usecases.PrincipalAPIToken) + " or " + string(usecases.PrincipalUser)
	case usecases.SurfaceAssistant:
		return string(usecases.PrincipalAssistantDelegation)
	default:
		return ""
	}
}

func containsPrincipal(kinds []usecases.PrincipalKind, wanted usecases.PrincipalKind) bool {
	for _, kind := range kinds {
		if kind == wanted {
			return true
		}
	}
	return false
}
