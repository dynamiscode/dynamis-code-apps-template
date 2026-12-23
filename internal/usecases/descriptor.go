package usecases

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"example.com/dynamis-code/apps-template/internal/identity"
	"github.com/google/jsonschema-go/jsonschema"
)

// Reference is the standard navigation/result envelope returned by mutation
// use cases so every surface can present the affected record consistently.
type Reference struct {
	Type        string `json:"type"`
	ID          string `json:"id"`
	Title       string `json:"title,omitempty"`
	Route       string `json:"route,omitempty"`
	WorkspaceID int64  `json:"workspaceId,omitempty"`
}

// Response is the surface-neutral result envelope. Data carries the typed
// output; Summary is a short member-readable description; Reference identifies
// the primary record created or changed.
type Response struct {
	Data      any        `json:"data,omitempty"`
	Summary   string     `json:"summary,omitempty"`
	Reference *Reference `json:"reference,omitempty"`
}

// Reply is what a typed use-case handler returns.
type Reply[T any] struct {
	Data      T          `json:"data,omitempty"`
	Summary   string     `json:"summary,omitempty"`
	Reference *Reference `json:"reference,omitempty"`
}

// Execution is the kernel-supplied authorization context for one invocation.
type Execution struct {
	Descriptor     *Descriptor
	Actor          identity.Principal
	WorkspaceID    identity.WorkspaceID
	Surface        Surface
	PrincipalKind  PrincipalKind
	RequestID      string
	IdempotencyKey string
	// Plans contains the live resource-access plans computed for each declared
	// permission. Handlers and scope resolvers use them for record containment.
	Plans map[identity.Permission]identity.ResourceAccessPlan
	// Token is the verified capability-token context for ScopeToken use cases.
	Token VerifiedToken
}

// Handler is one typed workspace use case. The kernel validates input and
// authorizes declared permissions before calling it; handlers still own domain
// transactions and row-level application of plans.
type Handler[TIn, TOut any] func(ctx context.Context, ex Execution, input TIn) (Reply[TOut], error)

// ScopeResolver optionally narrows authorization to a specific resource by
// inspecting the decoded input. Returning an error rejects before execution.
type ScopeResolver func(ctx context.Context, ex Execution, input any) error

// ProposeHandler and proposal metadata are supplied by filtering adapters that
// need an exact pre-change preview, such as assistant approvals.
type ProposeHandler func(ctx context.Context, ex Execution, input any) (any, error)

// RouteBinding maps one transport surface to an HTTP method/path and input
// decoder. DecodeRequest owns only transport framing (path/query/body); the
// kernel still validates and authorizes the decoded JSON against the schema.
type RouteBinding struct {
	Surface         Surface
	Method          string
	Path            string
	SuccessStatus   int
	ResponseHeaders map[string]string
	// StreamRequest marks binary or multipart routes. The HTTP adapter leaves
	// the body uncapped; DecodeRequest owns framing and may attach the live
	// reader to the request context for the use-case handler.
	StreamRequest bool
	DecodeRequest func(*http.Request) (json.RawMessage, error)
}

// DefaultJSONRoute decodes the request body as JSON; empty bodies become an
// empty object. Use a custom decoder when path/query parameters contribute.
func DefaultJSONRoute(r *http.Request) (json.RawMessage, error) {
	if r.Body == nil || r.ContentLength == 0 {
		return json.RawMessage(`{}`), nil
	}
	var raw json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return json.RawMessage(`{}`), nil
	}
	return raw, nil
}

type BatchMode string

const (
	BatchModeAtomic  BatchMode = "atomic"
	BatchModePartial BatchMode = "partial"
)

func (m BatchMode) Valid() bool { return m == BatchModeAtomic || m == BatchModePartial }

// BatchSpec declares the bounded semantics of a first-class batch use case.
type BatchSpec struct {
	Action      string    `json:"action"`
	MaxItems    int       `json:"maxItems"`
	Mode        BatchMode `json:"mode"`
	Deduplicate bool      `json:"deduplicate"`
}

// BatchItem reports the outcome for one normalized item.
type BatchItem[T any] struct {
	Index  int       `json:"index"`
	Status string    `json:"status"`
	Result *Reply[T] `json:"result,omitempty"`
	Error  string    `json:"error,omitempty"`
	Code   string    `json:"code,omitempty"`
}

// BatchReply is the output of a first-class batch use case.
type BatchReply[T any] struct {
	Mode  BatchMode      `json:"mode"`
	Items []BatchItem[T] `json:"items"`
}

// Meta is the serializable descriptor metadata used for validation, exposure,
// role permission catalogs, generated schemas, and surface adapters.
type Meta struct {
	ID                 string                `json:"id"`
	Version            string                `json:"version"`
	Title              string                `json:"title"`
	Description        string                `json:"description"`
	Permissions        []identity.Permission `json:"permissions"`
	PrincipalKinds     []PrincipalKind       `json:"principalKinds"`
	Risk               Risk                  `json:"risk"`
	Classification     ActionClassification  `json:"classification"`
	AuditAction        string                `json:"auditAction,omitempty"`
	Recovery           string                `json:"recovery,omitempty"`
	Idempotent         bool                  `json:"idempotent,omitempty"`
	RequiresKey        bool                  `json:"requiresIdempotencyKey,omitempty"`
	ExceptionCandidate bool                  `json:"exceptionCandidate,omitempty"`
	NonDelegable       bool                  `json:"nonDelegable,omitempty"`
	Scope              ScopeKind             `json:"scope,omitempty"`
	TokenKind          string                `json:"tokenKind,omitempty"`
	SupportedSurfaces  []Surface             `json:"supportedSurfaces,omitempty"`
	DefaultSurfaces    []Surface             `json:"defaultSurfaces,omitempty"`
	Batch              *BatchSpec            `json:"batch,omitempty"`
}

// Descriptor is a registered use case: metadata plus the typed execution path.
type Descriptor struct {
	Meta

	inputSchema             json.RawMessage
	outputSchema            json.RawMessage
	decodeInput             func(json.RawMessage) (any, error)
	invoke                  func(context.Context, Execution, any) (Response, error)
	propose                 ProposeHandler
	scope                   ScopeResolver
	routes                  []RouteBinding
	recordScopedPermissions bool
	ownerRecoveryPermission identity.Permission

	inputSchemaOnce sync.Once
	inputResolved   *jsonschema.Resolved
	inputSchemaErr  error
}

func (d *Descriptor) InputSchema() json.RawMessage {
	return append(json.RawMessage(nil), d.inputSchema...)
}
func (d *Descriptor) OutputSchema() json.RawMessage {
	return append(json.RawMessage(nil), d.outputSchema...)
}
func (d *Descriptor) Routes() []RouteBinding        { return append([]RouteBinding(nil), d.routes...) }
func (d *Descriptor) ScopeResolver() ScopeResolver  { return d.scope }
func (d *Descriptor) RecordScopedPermissions() bool { return d.recordScopedPermissions }
func (d *Descriptor) AllowsOwnerRecovery(permission identity.Permission) bool {
	return permission != "" && d.ownerRecoveryPermission == permission
}
func (d *Descriptor) Propose() ProposeHandler { return d.propose }
func (d *Descriptor) Supports(surface Surface) bool {
	return containsSurface(normalizedSurfaces(d.SupportedSurfaces, AllSurfaces()), surface)
}
func (d *Descriptor) DefaultsTo(surface Surface) bool {
	return containsSurface(normalizedSurfaces(firstNonEmptySurfaces(d.DefaultSurfaces, d.SupportedSurfaces), AllSurfaces()), surface)
}
func (d *Descriptor) EffectiveVersion() string { return d.Version }

// VersionedPath applies the use-case version to a surface route path. Existing
// route literals use v1; a descriptor with another version mounts under that
// version prefix while leaving unrelated paths unchanged.
func VersionedPath(version, path string) string {
	if version == "" {
		return path
	}
	for _, prefix := range []string{"/api/v1", "/_internal/ui/v1"} {
		base := strings.TrimSuffix(prefix, "v1")
		if path == prefix {
			return base + version
		}
		if strings.HasPrefix(path, prefix+"/") {
			return base + version + path[len(prefix):]
		}
	}
	return path
}
func (d *Descriptor) Writable() bool { return d.Risk == RiskWrite }
func (d *Descriptor) EffectiveClassification() ActionClassification {
	return d.Classification.Effective(d.Writable())
}

// Option attaches transport metadata or behavior to a descriptor.
type Option func(*Descriptor)

func WithRoute(binding RouteBinding) Option {
	return func(d *Descriptor) {
		if binding.SuccessStatus == 0 {
			binding.SuccessStatus = http.StatusOK
		}
		if binding.DecodeRequest == nil {
			binding.DecodeRequest = DefaultJSONRoute
		}
		binding.Method = normalizeMethod(binding.Method)
		binding.Path = VersionedPath(d.Version, binding.Path)
		d.routes = append(d.routes, binding)
	}
}

// WithRecordScopedPermissions declares that the handler enforces every declared
// permission against each affected record, including list filtering and writes.
func WithRecordScopedPermissions() Option {
	return func(d *Descriptor) { d.recordScopedPermissions = true }
}

// WithOwnerRecoveryAccess permits the private adapter to admit an owner only
// for this permission. The handler must recheck recovery in its transaction.
func WithOwnerRecoveryAccess(permission identity.Permission) Option {
	return func(d *Descriptor) { d.ownerRecoveryPermission = permission }
}

func WithScopeResolver(resolver ScopeResolver) Option {
	return func(d *Descriptor) { d.scope = resolver }
}

func WithPropose(handler ProposeHandler) Option {
	return func(d *Descriptor) { d.propose = handler }
}
