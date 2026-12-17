package httpapi

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

type Core struct {
	DB        *sql.DB
	Identity  *identity.Service
	OIDC      *identity.OIDCRegistry
	Config    config.HTTP
	Logger    *slog.Logger
	PublicURL string
	Mailer    appmail.Sender
}

type Router struct {
	core             Core
	fileMaxBodyBytes int64
	storageOrigin    string
	routes           map[string]map[string]http.HandlerFunc
	handlers         map[string]http.Handler
	operations       map[string]bool
	modules          []json.RawMessage
}

type openAPIDocument struct {
	OpenAPI           string                                `json:"openapi"`
	JSONSchemaDialect string                                `json:"jsonSchemaDialect,omitempty"`
	Info              json.RawMessage                       `json:"info"`
	Paths             map[string]map[string]json.RawMessage `json:"paths"`
	Components        map[string]map[string]json.RawMessage `json:"components"`
}

func NewRouter(core Core) *Router {
	return &Router{
		core: core, routes: make(map[string]map[string]http.HandlerFunc),
		handlers: make(map[string]http.Handler), operations: make(map[string]bool),
	}
}

func (r *Router) Core() Core {
	return r.core
}
func (r *Router) SetFileHandling(maxBodyBytes int64, storageOrigin string) {
	r.fileMaxBodyBytes = maxBodyBytes
	r.storageOrigin = storageOrigin
}

// Register adds one module's OpenAPI operations and matching handlers.
func (r *Router) Register(openapi json.RawMessage, handlers map[string]http.HandlerFunc) error {
	return r.register(openapi, handlers, nil)
}

// RegisterExcept adds one module's OpenAPI operations and handlers except the
// excluded operation IDs. Excluded operations remain in the published OpenAPI
// contract but are not mounted on the legacy router.
func (r *Router) RegisterExcept(openapi json.RawMessage, handlers map[string]http.HandlerFunc, excluded map[string]bool) error {
	return r.register(openapi, handlers, excluded)
}

func (r *Router) register(openapi json.RawMessage, handlers map[string]http.HandlerFunc, excluded map[string]bool) error {
	var document openAPIDocument
	if err := json.Unmarshal(openapi, &document); err != nil {
		return fmt.Errorf("decode module OpenAPI: %w", err)
	}
	pending := make(map[string]map[string]http.HandlerFunc)
	used := make(map[string]bool, len(handlers))
	moduleIDs := make(map[string]bool, len(handlers))
	for path, operations := range document.Paths {
		for method, raw := range operations {
			var operation struct {
				ID string `json:"operationId"`
			}
			if err := json.Unmarshal(raw, &operation); err != nil {
				return fmt.Errorf("decode OpenAPI operation %s %s: %w", method, path, err)
			}
			if operation.ID == "" {
				return fmt.Errorf("OpenAPI operation %q at %s %s has no handler", operation.ID, method, path)
			}
			if moduleIDs[operation.ID] || r.operations[operation.ID] {
				return fmt.Errorf("duplicate OpenAPI operation ID %q", operation.ID)
			}
			moduleIDs[operation.ID] = true
			if excluded[operation.ID] {
				continue
			}
			if handlers[operation.ID] == nil {
				return fmt.Errorf("OpenAPI operation %q at %s %s has no handler", operation.ID, method, path)
			}
			used[operation.ID] = true
			handler := handlers[operation.ID]
			method = strings.ToUpper(method)
			if pending[path] == nil {
				pending[path] = make(map[string]http.HandlerFunc)
			}
			if _, exists := pending[path][method]; exists {
				return fmt.Errorf("duplicate HTTP operation %s %s", method, path)
			}
			pending[path][method] = handler
		}
	}
	for id := range handlers {
		if excluded[id] {
			continue
		}
		if !used[id] {
			return fmt.Errorf("handler %q is not defined by module OpenAPI", id)
		}
	}
	for path, methods := range pending {
		if r.handlers[path] != nil {
			return fmt.Errorf("duplicate HTTP route %q", path)
		}
		if current := r.routes[path]; current != nil {
			for method := range methods {
				if _, exists := current[method]; exists {
					return fmt.Errorf("duplicate HTTP operation %s %s", method, path)
				}
			}
		}
	}
	for path, methods := range pending {
		if r.routes[path] == nil {
			r.routes[path] = make(map[string]http.HandlerFunc)
		}
		for method, handler := range methods {
			r.routes[path][method] = handler
		}
	}
	for id := range moduleIDs {
		r.operations[id] = true
	}
	r.modules = append(r.modules, bytes.Clone(openapi))
	return nil
}

// Handle adds a non-OpenAPI route, such as MCP or OAuth discovery.
func (r *Router) Handle(path string, handler http.Handler) error {
	if path == "" || handler == nil {
		return fmt.Errorf("HTTP route path and handler are required")
	}
	if r.handlers[path] != nil || r.routes[path] != nil {
		return fmt.Errorf("duplicate HTTP route %q", path)
	}
	r.handlers[path] = handler
	return nil
}

func (r *Router) Handler() http.Handler {
	mux := http.NewServeMux()
	for path, routes := range r.routes {
		handlers := routes
		shared := r.handlers[path]
		if shared != nil {
			mux.Handle(path, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if handler, ok := handlers[request.Method]; ok {
					handler(writer, request)
					return
				}
				shared.ServeHTTP(writer, request)
			}))
			continue
		}
		mux.HandleFunc(path, func(writer http.ResponseWriter, request *http.Request) {
			handler, ok := handlers[request.Method]
			if !ok {
				allowed := make([]string, 0, len(handlers))
				for method := range handlers {
					allowed = append(allowed, method)
				}
				sort.Strings(allowed)
				writer.Header().Set("Allow", strings.Join(allowed, ", "))
				methodProblem(writer, request)
				return
			}
			handler(writer, request)
		})
	}
	for path, handler := range r.handlers {
		if r.routes[path] != nil {
			continue
		}
		mux.Handle(path, handler)
	}
	if r.handlers["/"] == nil {
		mux.HandleFunc("/", notFoundProblem)
	}
	return wrapWithFiles(mux, r.core.Config, r.core.Logger, r.fileMaxBodyBytes, r.storageOrigin)
}

// HandleSharedPath mounts a non-OpenAPI handler on a path that may already
// have OpenAPI method handlers. Legacy method handlers take precedence; callers
// must reject method collisions first.
func (r *Router) HandleSharedPath(path string, handler http.Handler) error {
	if path == "" || handler == nil {
		return fmt.Errorf("HTTP route path and handler are required")
	}
	if r.handlers[path] != nil {
		return fmt.Errorf("duplicate HTTP route %q", path)
	}
	r.handlers[path] = handler
	return nil
}

func (r *Router) legacyRouteExists(path, method string) bool {
	return r.routes[path] != nil && r.routes[path][strings.ToUpper(method)] != nil
}

func (r *Router) OpenAPI() (json.RawMessage, error) {
	var combined openAPIDocument
	combined.Paths = make(map[string]map[string]json.RawMessage)
	combined.Components = make(map[string]map[string]json.RawMessage)
	for _, raw := range r.modules {
		var module openAPIDocument
		if err := json.Unmarshal(raw, &module); err != nil {
			return nil, fmt.Errorf("decode registered OpenAPI: %w", err)
		}
		if combined.OpenAPI == "" {
			combined.OpenAPI, combined.JSONSchemaDialect, combined.Info = module.OpenAPI, module.JSONSchemaDialect, module.Info
		} else if combined.OpenAPI != module.OpenAPI || combined.JSONSchemaDialect != module.JSONSchemaDialect || !sameJSON(combined.Info, module.Info) {
			return nil, fmt.Errorf("registered OpenAPI modules have incompatible document metadata")
		}
		for path, operations := range module.Paths {
			if _, exists := combined.Paths[path]; exists {
				return nil, fmt.Errorf("OpenAPI path %q appears in multiple modules", path)
			}
			combined.Paths[path] = operations
		}
		for group, components := range module.Components {
			if combined.Components[group] == nil {
				combined.Components[group] = make(map[string]json.RawMessage)
			}
			for name, component := range components {
				if current, exists := combined.Components[group][name]; exists && !sameJSON(current, component) {
					return nil, fmt.Errorf("OpenAPI component %s/%s differs between modules", group, name)
				}
				combined.Components[group][name] = component
			}
		}
	}
	return json.Marshal(combined)
}

func sameJSON(a, b json.RawMessage) bool {
	var left, right any
	if json.Unmarshal(a, &left) != nil || json.Unmarshal(b, &right) != nil {
		return bytes.Equal(a, b)
	}
	leftJSON, _ := json.Marshal(left)
	rightJSON, _ := json.Marshal(right)
	return bytes.Equal(leftJSON, rightJSON)
}
