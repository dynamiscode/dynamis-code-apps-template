package usecases

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"example.com/dynamis-code/apps-template/internal/identity"
)

var identifierPattern = regexp.MustCompile(`^[a-z][a-z0-9_.-]*$`)
var useCaseVersionPattern = regexp.MustCompile(`^v[1-9][0-9]*$`)
var identifierVersionSuffix = regexp.MustCompile(`_v[0-9]+$`)

var (
	ErrInvalidPermissionDeclaration     = errors.New("permission declaration is invalid")
	ErrDuplicatePermissionDeclaration   = errors.New("duplicate permission declaration")
	ErrConflictingPermissionDeclaration = errors.New("conflicting permission declaration")
	ErrUnknownPermission                = errors.New("unknown permission")
)

// PermissionError is a typed permission rejection. Code identifies the specific
// rule; Unwrap yields the category sentinel for errors.Is.
type PermissionError struct {
	Code     string
	message  string
	category error
}

func (e *PermissionError) Error() string { return e.message }
func (e *PermissionError) Unwrap() error { return e.category }

func newPermissionError(category error, code, message string) error {
	return &PermissionError{Code: code, message: message, category: category}
}

const (
	PermissionCodePermissionRequired   = "permission-required"
	PermissionCodeGroupRequired        = "group-required"
	PermissionCodeActionRequired       = "action-required"
	PermissionCodeIdentityMismatch     = "identity-mismatch"
	PermissionCodeConditionUnsupported = "condition-unsupported"
	PermissionCodeConditionEmpty       = "condition-empty"
	PermissionCodeConditionDuplicate   = "condition-duplicate"
	PermissionCodeDuplicateDeclaration = "duplicate-declaration"
	PermissionCodeConflictDeclared     = "conflict-declared"
	PermissionCodeConflictIdentity     = "conflict-identity"
	PermissionCodeUnknownPermission    = "unknown-permission"
)

// Registry owns every registered use case and its derived permission/route
// catalogs. Registration is intended to happen once during composition before
// the kernel serves requests; lookups are concurrency-safe afterwards.
type descriptorKey struct {
	id      string
	version string
}

type Registry struct {
	mu          sync.RWMutex
	descriptors map[descriptorKey]*Descriptor
	latest      map[string]*Descriptor
	order       []descriptorKey
	routes      map[string]routeKey
	// declared holds declarations made through DeclarePermission, kept
	// separate from identity.PermissionDeclarations(). Permissions() seeds
	// its catalog from the identity declarations and overlays these explicit
	// registrations, so a registry with no explicit declarations still
	// catalogs every identity permission; root composition pre-declares
	// every identity permission explicitly. Descriptor usage never creates
	// a declaration: undeclared permissions fail closed at
	// Register/Validate and never enter Permissions()/RoleCatalog().
	declared      map[identity.Permission]identity.PermissionDeclaration
	declaredOrder []identity.Permission
}

type routeKey struct {
	useCase string
	surface Surface
	method  string
	path    string
}

func NewRegistry() *Registry {
	return &Registry{
		descriptors: make(map[descriptorKey]*Descriptor),
		latest:      make(map[string]*Descriptor),
		routes:      make(map[string]routeKey),
		declared:    make(map[identity.Permission]identity.PermissionDeclaration),
	}
}

func unknownPermissionError(descriptorID string, permission identity.Permission) error {
	return newPermissionError(ErrUnknownPermission, PermissionCodeUnknownPermission,
		fmt.Sprintf("use case %q declares unknown permission %q", descriptorID, permission))
}

// Register adds one descriptor. All structural validation happens here; cross
// references such as batch actions are checked by Validate.
func (r *Registry) Register(descriptor *Descriptor) error {
	if descriptor == nil {
		return fmt.Errorf("use case descriptor is required")
	}
	if err := r.validateDescriptor(descriptor); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	key := descriptorKey{id: descriptor.ID, version: descriptor.Version}
	if _, exists := r.descriptors[key]; exists {
		return fmt.Errorf("duplicate use case id %q version %q", descriptor.ID, descriptor.Version)
	}
	for _, route := range descriptor.routes {
		key := routeKeyString(route.Surface, route.Method, route.Path)
		if existing, exists := r.routes[key]; exists {
			return fmt.Errorf("duplicate %s route %s %s for use cases %q and %q", route.Surface, route.Method, route.Path, existing.useCase, descriptor.ID)
		}
	}
	for _, route := range descriptor.routes {
		r.routes[routeKeyString(route.Surface, route.Method, route.Path)] = routeKey{useCase: descriptor.ID, surface: route.Surface, method: route.Method, path: route.Path}
	}
	r.descriptors[key] = descriptor
	if current, ok := r.latest[descriptor.ID]; !ok || compareVersions(descriptor.Version, current.Version) > 0 {
		r.latest[descriptor.ID] = descriptor
	}
	r.order = append(r.order, key)
	return nil
}

// Get returns the latest version of a use case by stable id.
func (r *Registry) Get(id string) (*Descriptor, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	descriptor, ok := r.latest[id]
	return descriptor, ok
}

// GetVersion returns one exact registered use-case version.
func (r *Registry) GetVersion(id, version string) (*Descriptor, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	descriptor, ok := r.descriptors[descriptorKey{id: id, version: version}]
	return descriptor, ok
}

// All returns descriptors in registration order.
func (r *Registry) All() []*Descriptor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]*Descriptor, 0, len(r.order))
	for _, key := range r.order {
		result = append(result, r.descriptors[key])
	}
	return result
}

// ForSurface returns every registered descriptor whose metadata supports
// surface, regardless of deployment exposure configuration.
func (r *Registry) ForSurface(surface Surface) []*Descriptor {
	all := r.All()
	result := make([]*Descriptor, 0, len(all))
	for _, descriptor := range all {
		if descriptor.Supports(surface) {
			result = append(result, descriptor)
		}
	}
	return result
}

// LatestForSurface returns the highest registered version per stable id whose
// metadata supports surface. Surfaces that serve latest only (MCP, assistant,
// private UI) use this; public API keeps every registered version.
func (r *Registry) LatestForSurface(surface Surface) []*Descriptor {
	all := r.All()
	latest := make(map[string]*Descriptor, len(all))
	order := make([]string, 0, len(all))
	for _, descriptor := range all {
		if !descriptor.Supports(surface) {
			continue
		}
		current, ok := latest[descriptor.ID]
		if !ok {
			latest[descriptor.ID] = descriptor
			order = append(order, descriptor.ID)
			continue
		}
		if compareVersions(descriptor.Version, current.Version) > 0 {
			latest[descriptor.ID] = descriptor
		}
	}
	result := make([]*Descriptor, 0, len(order))
	for _, id := range order {
		result = append(result, latest[id])
	}
	return result
}

func compareVersions(a, b string) int {
	aNumber, aErr := strconv.Atoi(strings.TrimPrefix(a, "v"))
	bNumber, bErr := strconv.Atoi(strings.TrimPrefix(b, "v"))
	switch {
	case aErr != nil && bErr != nil:
		return strings.Compare(a, b)
	case aErr != nil:
		return -1
	case bErr != nil:
		return 1
	case aNumber < bNumber:
		return -1
	case aNumber > bNumber:
		return 1
	default:
		return 0
	}
}

// Validate checks cross-descriptor invariants after all capabilities register.
func (r *Registry) Validate() error {
	all := r.All()
	for _, descriptor := range all {
		for _, permission := range descriptor.Permissions {
			if !r.knownPermission(permission) {
				return unknownPermissionError(descriptor.ID, permission)
			}
		}
		if descriptor.Batch == nil {
			continue
		}
		parent, exists := r.Get(descriptor.Batch.Action)
		if !exists {
			return fmt.Errorf("batch use case %q references unknown action %q", descriptor.ID, descriptor.Batch.Action)
		}
		if parent.ID == descriptor.ID {
			return fmt.Errorf("batch use case %q cannot reference itself", descriptor.ID)
		}
		if parent.Version != descriptor.Version {
			return fmt.Errorf("batch use case %q must inherit version %q from action %q", descriptor.ID, parent.Version, parent.ID)
		}
		if parent.Scope != descriptor.Scope || parent.Risk != descriptor.Risk {
			return fmt.Errorf("batch use case %q must inherit scope and risk from action %q", descriptor.ID, parent.ID)
		}
		if !samePermissionSet(parent.Permissions, descriptor.Permissions) {
			return fmt.Errorf("batch use case %q permissions must match action %q", descriptor.ID, parent.ID)
		}
	}
	return nil
}

func (r *Registry) validateDescriptor(descriptor *Descriptor) error {
	if !identifierPattern.MatchString(descriptor.ID) {
		return fmt.Errorf("use case id %q must match %s", descriptor.ID, identifierPattern.String())
	}
	if identifierVersionSuffix.MatchString(descriptor.ID) {
		return fmt.Errorf("use case id %q must not include a version suffix; set Version instead", descriptor.ID)
	}
	if !useCaseVersionPattern.MatchString(descriptor.Version) {
		return fmt.Errorf("use case %q version %q must match %s", descriptor.ID, descriptor.Version, useCaseVersionPattern.String())
	}
	if strings.TrimSpace(descriptor.Title) == "" || strings.TrimSpace(descriptor.Description) == "" {
		return fmt.Errorf("use case %q requires title and description", descriptor.ID)
	}
	if !descriptor.Risk.Valid() {
		return fmt.Errorf("use case %q has invalid risk %q", descriptor.ID, descriptor.Risk)
	}
	if descriptor.Scope == "" {
		descriptor.Scope = ScopeWorkspace
	}
	if !descriptor.Scope.Valid() {
		return fmt.Errorf("use case %q has invalid scope %q", descriptor.ID, descriptor.Scope)
	}
	if descriptor.Scope == ScopeToken {
		if len(descriptor.Permissions) != 0 {
			return fmt.Errorf("use case %q with token scope must not declare workspace permissions", descriptor.ID)
		}
		if strings.TrimSpace(descriptor.TokenKind) == "" {
			return fmt.Errorf("use case %q with token scope must declare a token kind", descriptor.ID)
		}
	} else if descriptor.Scope != ScopeSelf && len(descriptor.Permissions) == 0 {
		return fmt.Errorf("use case %q must declare at least one permission for scope %q", descriptor.ID, descriptor.Scope)
	}
	seenPermissions := make(map[identity.Permission]bool, len(descriptor.Permissions))
	for _, permission := range descriptor.Permissions {
		if strings.TrimSpace(string(permission)) == "" {
			return fmt.Errorf("use case %q declares an empty permission", descriptor.ID)
		}
		if seenPermissions[permission] {
			return fmt.Errorf("use case %q declares duplicate permission %q", descriptor.ID, permission)
		}
		if !r.knownPermission(permission) {
			return unknownPermissionError(descriptor.ID, permission)
		}
		seenPermissions[permission] = true
	}
	if len(descriptor.PrincipalKinds) == 0 {
		return fmt.Errorf("use case %q must declare at least one principal kind", descriptor.ID)
	}
	seenKinds := make(map[PrincipalKind]bool, len(descriptor.PrincipalKinds))
	for _, kind := range descriptor.PrincipalKinds {
		if !kind.Valid() {
			return fmt.Errorf("use case %q has invalid principal kind %q", descriptor.ID, kind)
		}
		if seenKinds[kind] {
			return fmt.Errorf("use case %q declares duplicate principal kind %q", descriptor.ID, kind)
		}
		if descriptor.Scope == ScopeToken && kind != PrincipalCapabilityToken {
			return fmt.Errorf("use case %q with token scope requires capability_token principal kind", descriptor.ID)
		}
		seenKinds[kind] = true
	}
	supported := normalizedSurfaces(descriptor.SupportedSurfaces, AllSurfaces())
	for _, surface := range supported {
		if !surface.Valid() {
			return fmt.Errorf("use case %q has invalid supported surface %q", descriptor.ID, surface)
		}
	}
	defaults := normalizedSurfaces(firstNonEmptySurfaces(descriptor.DefaultSurfaces, descriptor.SupportedSurfaces), AllSurfaces())
	for _, surface := range defaults {
		if !surface.Valid() {
			return fmt.Errorf("use case %q has invalid default surface %q", descriptor.ID, surface)
		}
		if !containsSurface(supported, surface) {
			return fmt.Errorf("use case %q default surface %q is not supported", descriptor.ID, surface)
		}
	}
	if descriptor.Writable() && descriptor.EffectiveClassification().Class == ActionClassUnclassified {
		return fmt.Errorf("use case %q is writable but has no valid classification", descriptor.ID)
	}
	if descriptor.RequiresKey && !descriptor.Idempotent {
		return fmt.Errorf("use case %q requires an idempotency key but is not idempotent", descriptor.ID)
	}
	if len(descriptor.inputSchema) == 0 {
		return fmt.Errorf("use case %q requires an input schema", descriptor.ID)
	}
	if descriptor.Batch != nil {
		if descriptor.Batch.Action == "" {
			return fmt.Errorf("batch use case %q requires an action", descriptor.ID)
		}
		if descriptor.Batch.MaxItems < 1 || descriptor.Batch.MaxItems > 1000 {
			return fmt.Errorf("batch use case %q maxItems must be between 1 and 1000", descriptor.ID)
		}
		if !descriptor.Batch.Mode.Valid() {
			return fmt.Errorf("batch use case %q has invalid mode %q", descriptor.ID, descriptor.Batch.Mode)
		}
	}
	for _, route := range descriptor.routes {
		if !route.Surface.Valid() || !descriptor.Supports(route.Surface) {
			return fmt.Errorf("use case %q route surface %q is invalid or unsupported", descriptor.ID, route.Surface)
		}
		if route.Method == "" || !strings.HasPrefix(route.Path, "/") {
			return fmt.Errorf("use case %q route requires an uppercase method and absolute path", descriptor.ID)
		}
		if route.SuccessStatus < 200 || route.SuccessStatus > 299 {
			return fmt.Errorf("use case %q route success status must be 2xx", descriptor.ID)
		}
		if route.DecodeRequest == nil {
			return fmt.Errorf("use case %q route requires an input decoder", descriptor.ID)
		}
	}
	return nil
}

func normalizedSurfaces(values, fallback []Surface) []Surface {
	if len(values) == 0 {
		return append([]Surface(nil), fallback...)
	}
	return append([]Surface(nil), values...)
}

func firstNonEmptySurfaces(values, fallback []Surface) []Surface {
	if len(values) > 0 {
		return values
	}
	return fallback
}

func containsSurface(values []Surface, surface Surface) bool {
	for _, value := range values {
		if value == surface {
			return true
		}
	}
	return false
}

func normalizeMethod(method string) string {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		return http.MethodPost
	}
	return method
}

func routeKeyString(surface Surface, method, path string) string {
	return string(surface) + "\x00" + method + "\x00" + path
}

func samePermissionSet(a, b []identity.Permission) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[identity.Permission]int, len(a))
	for _, p := range a {
		seen[p]++
	}
	for _, p := range b {
		seen[p]--
		if seen[p] < 0 {
			return false
		}
	}
	return true
}
