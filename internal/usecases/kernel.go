package usecases

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

var (
	ErrUnknownUseCase           = errors.New("use case is not registered")
	ErrNotExposed               = errors.New("use case is not exposed on this surface")
	ErrPrincipalNotAllowed      = errors.New("principal kind is not allowed for this use case")
	ErrInvalidInput             = errors.New("use case input is invalid")
	ErrIdempotencyKeyRequired   = errors.New("use case requires an idempotency key")
	ErrIdempotencyConflict      = errors.New("idempotency key was already used with different input")
	ErrInvalidAuthorization     = errors.New("use case authorization is invalid")
	ErrAuthorizationUnavailable = errors.New("use case authorization unavailable")
	ErrForbidden                = fmt.Errorf("use case forbidden: %w", identity.ErrForbidden)
)

// Authorizer resolves live role, membership, token-scope, and feature access
// for a declared permission. identity.Service implements this interface.
type Authorizer interface {
	PlanResourceAccess(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.ResourceAccessPlan, error)
}

// OwnerRecoveryAuthorizer is an optional extension for authorizers that can
// preserve owner recovery access for :read and :delete permissions when a
// managed feature restriction blocks the normal plan. identity.Service
// implements it. The recovery plan still enforces current membership, owner
// role, credential scopes, and the :read/:delete boundary.
type OwnerRecoveryAuthorizer interface {
	PlanOwnerRecoveryAccess(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.ResourceAccessPlan, error)
}

// AuditEvent is emitted for every execution attempt once authorization and
// input decoding succeed. Durable audit sinks may persist it transactionally.
type AuditEvent struct {
	UseCaseID      string
	UseCaseVersion string
	Surface        Surface
	PrincipalKind  PrincipalKind
	ActorUserID    identity.UserID
	WorkspaceID    identity.WorkspaceID
	AuditAction    string
	RequestID      string
	Success        bool
	Reference      *Reference
	Error          string
	Duration       time.Duration
}

// AuditSink receives kernel execution outcomes.
type AuditSink interface {
	RecordUseCase(ctx context.Context, event AuditEvent) error
}

// StoredResponse is the JSON-safe idempotency replay record.
type StoredResponse struct {
	Response    json.RawMessage
	RequestHash string
	ExpiresAt   time.Time
}

// IdempotencyScope identifies one idempotent operation without the request
// body. PrincipalKind and PrincipalKey are the authenticating credential's
// typed identity (user for a session, otherwise the token kind and key).
type IdempotencyScope struct {
	PrincipalKind string
	PrincipalKey  int64
	WorkspaceID   identity.WorkspaceID
	Operation     string
	Key           string
}

// Hash returns the opaque storage key for the scope. It excludes input, so a
// retry with different input still finds the stored record and is rejected.
func (s IdempotencyScope) Hash() string {
	hash := sha256.New()
	fmt.Fprintf(hash, "%s\x00%d\x00%d\x00%s\x00%s", s.PrincipalKind, s.PrincipalKey, s.WorkspaceID, s.Operation, s.Key)
	return hex.EncodeToString(hash.Sum(nil))
}

// IdempotencyStore persists completed responses keyed by actor/workspace/
// usecase/idempotency-key; the stored RequestHash rejects a reused key with a
// different input. Implementations should be durable in production;
// MemoryIdempotencyStore is provided for tests and single-process deployments.
type IdempotencyStore interface {
	Get(ctx context.Context, key string) (StoredResponse, bool, error)
	Put(ctx context.Context, key string, value StoredResponse) error
}

// ScopedIdempotencyStore is an optional extension for durable stores that keep
// the typed idempotency scope in separate columns. The kernel prefers it when
// the configured store implements it.
type ScopedIdempotencyStore interface {
	GetScoped(ctx context.Context, scope IdempotencyScope) (StoredResponse, bool, error)
	PutScoped(ctx context.Context, scope IdempotencyScope, value StoredResponse) error
}

type MemoryIdempotencyStore struct {
	mu      sync.Mutex
	entries map[string]StoredResponse
	now     func() time.Time
}

func NewMemoryIdempotencyStore(now func() time.Time) *MemoryIdempotencyStore {
	if now == nil {
		now = time.Now
	}
	return &MemoryIdempotencyStore{entries: make(map[string]StoredResponse), now: now}
}

func (s *MemoryIdempotencyStore) Get(ctx context.Context, key string) (StoredResponse, bool, error) {
	if err := ctx.Err(); err != nil {
		return StoredResponse{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[key]
	if !ok {
		return StoredResponse{}, false, nil
	}
	if !entry.ExpiresAt.IsZero() && !s.now().Before(entry.ExpiresAt) {
		delete(s.entries, key)
		return StoredResponse{}, false, nil
	}
	return entry, true, nil
}

func (s *MemoryIdempotencyStore) Put(ctx context.Context, key string, value StoredResponse) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := append(json.RawMessage(nil), value.Response...)
	s.entries[key] = StoredResponse{Response: copied, RequestHash: value.RequestHash, ExpiresAt: value.ExpiresAt}
	return nil
}

// Kernel is the single execution path for all surfaces.
type Kernel struct {
	registry       *Registry
	authorizer     Authorizer
	exposure       Exposure
	audit          AuditSink
	idempotency    IdempotencyStore
	idempotencyTTL time.Duration
}

type KernelOption func(*Kernel) error

func WithExposure(exposure Exposure) KernelOption {
	return func(k *Kernel) error {
		if err := exposure.Validate(k.registry); err != nil {
			return err
		}
		k.exposure = exposure
		return nil
	}
}

func WithAuditSink(sink AuditSink) KernelOption {
	return func(k *Kernel) error { k.audit = sink; return nil }
}

func WithIdempotencyStore(store IdempotencyStore, ttl time.Duration) KernelOption {
	return func(k *Kernel) error {
		k.idempotency = store
		if ttl <= 0 {
			ttl = 24 * time.Hour
		}
		k.idempotencyTTL = ttl
		return nil
	}
}

func NewKernel(registry *Registry, authorizer Authorizer, options ...KernelOption) (*Kernel, error) {
	if registry == nil {
		return nil, fmt.Errorf("use-case registry is required")
	}
	if authorizer == nil {
		return nil, fmt.Errorf("use-case authorizer is required")
	}
	if err := registry.Validate(); err != nil {
		return nil, err
	}
	kernel := &Kernel{registry: registry, authorizer: authorizer, idempotencyTTL: 24 * time.Hour}
	for _, option := range options {
		if option == nil {
			continue
		}
		if err := option(kernel); err != nil {
			return nil, err
		}
	}
	return kernel, nil
}

func (k *Kernel) Registry() *Registry { return k.registry }

// Request carries surface-neutral invocation data. Adapters translate transport
// payloads into Actor/PrincipalKind/RawJSON; the kernel does not trust any
// permission or scope asserted by the transport beyond the principal itself.
type Request struct {
	UseCase        string
	UseCaseVersion string
	Surface        Surface
	PrincipalKind  PrincipalKind
	Actor          identity.Principal
	WorkspaceID    identity.WorkspaceID
	Input          json.RawMessage
	RequestID      string
	IdempotencyKey string
}

func (k *Kernel) prepare(ctx context.Context, request Request) (*Descriptor, Execution, json.RawMessage, any, error) {
	var descriptor *Descriptor
	var ok bool
	if request.UseCaseVersion != "" {
		descriptor, ok = k.registry.GetVersion(request.UseCase, request.UseCaseVersion)
	} else {
		descriptor, ok = k.registry.Get(request.UseCase)
	}
	if !ok {
		return nil, Execution{}, nil, nil, fmt.Errorf("%w: %q", ErrUnknownUseCase, request.UseCase)
	}
	if !request.Surface.Valid() || !k.exposure.Allows(k.registry, descriptor, request.Surface) {
		return nil, Execution{}, nil, nil, fmt.Errorf("%w: %q on %q", ErrNotExposed, descriptor.ID, request.Surface)
	}
	if !request.PrincipalKind.Valid() || !containsPrincipal(descriptor.PrincipalKinds, request.PrincipalKind) {
		return nil, Execution{}, nil, nil, fmt.Errorf("%w: %q", ErrPrincipalNotAllowed, request.PrincipalKind)
	}
	execution, err := k.authorize(ctx, descriptor, request)
	if err != nil {
		return nil, Execution{}, nil, nil, err
	}
	raw, err := normalizeInput(descriptor, request.Input)
	if err != nil {
		return nil, Execution{}, nil, nil, err
	}
	if err := descriptor.validateInput(raw); err != nil {
		return nil, Execution{}, nil, nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	input, err := descriptor.decodeInput(raw)
	if err != nil {
		return nil, Execution{}, nil, nil, err
	}
	if descriptor.scope != nil {
		if err := descriptor.scope(ctx, execution, input); err != nil {
			return nil, Execution{}, nil, nil, err
		}
	}
	return descriptor, execution, raw, input, nil
}

// Propose runs the same exposure, authorization, validation, and scope checks
// as Execute and invokes the descriptor's optional proposal handler without
// mutating state or writing execution audit.
func (k *Kernel) Propose(ctx context.Context, request Request) (any, error) {
	descriptor, execution, _, input, err := k.prepare(ctx, request)
	if err != nil {
		return nil, err
	}
	if descriptor.propose == nil {
		return nil, fmt.Errorf("use case %q has no proposal handler", descriptor.ID)
	}
	return descriptor.propose(ctx, execution, input)
}

// Execute authorizes, validates, and runs one use case.
func (k *Kernel) Execute(ctx context.Context, request Request) (Response, error) {
	start := time.Now()
	descriptor, execution, raw, input, err := k.prepare(ctx, request)
	if err != nil {
		return Response{}, err
	}
	var scope IdempotencyScope
	requestHash := ""
	useIdempotency := false
	if descriptor.Idempotent || descriptor.RequiresKey {
		if descriptor.RequiresKey && request.IdempotencyKey == "" {
			return Response{}, ErrIdempotencyKeyRequired
		}
		if k.idempotency != nil && request.IdempotencyKey != "" {
			scope = idempotencyScope(descriptor.ID, request)
			requestHash = hashInput(raw)
			stored, found, err := k.getIdempotent(ctx, scope)
			if err != nil {
				return Response{}, err
			}
			if found {
				if stored.RequestHash != "" && stored.RequestHash != requestHash {
					return Response{}, ErrIdempotencyConflict
				}
				var response Response
				if err := json.Unmarshal(stored.Response, &response); err != nil {
					return Response{}, fmt.Errorf("decode idempotent response: %w", err)
				}
				return response, nil
			}
			useIdempotency = true
		}
	}
	response, execErr := descriptor.invoke(ctx, execution, input)
	if execErr != nil {
		_ = k.recordAudit(ctx, execution, request, start, false, nil, execErr)
		return Response{}, execErr
	}
	if useIdempotency {
		encoded, err := json.Marshal(response)
		if err != nil {
			return Response{}, err
		}
		if err := k.putIdempotent(ctx, scope, StoredResponse{Response: encoded, RequestHash: requestHash, ExpiresAt: time.Now().UTC().Add(k.idempotencyTTL)}); err != nil {
			return Response{}, err
		}
	}
	if err := k.recordAudit(ctx, execution, request, start, true, response.Reference, nil); err != nil {
		return Response{}, err
	}
	return response, nil
}

func (k *Kernel) authorize(ctx context.Context, descriptor *Descriptor, request Request) (Execution, error) {
	execution := Execution{
		Descriptor: descriptor, Actor: request.Actor, WorkspaceID: request.WorkspaceID,
		Surface: request.Surface, PrincipalKind: request.PrincipalKind,
		RequestID: request.RequestID, IdempotencyKey: request.IdempotencyKey,
		Plans: make(map[identity.Permission]identity.ResourceAccessPlan),
	}
	switch descriptor.Scope {
	case ScopeWorkspace:
		if request.Actor.WorkspaceID == 0 || request.WorkspaceID == 0 || request.Actor.WorkspaceID != request.WorkspaceID || request.Actor.UserID == 0 {
			return Execution{}, ErrForbidden
		}
		for _, permission := range descriptor.Permissions {
			plan, err := k.authorizer.PlanResourceAccess(ctx, request.Actor, request.WorkspaceID, permission)
			if errors.Is(err, identity.ErrForbidden) {
				if recovery, ok := k.authorizer.(OwnerRecoveryAuthorizer); ok {
					plan, err = recovery.PlanOwnerRecoveryAccess(ctx, request.Actor, request.WorkspaceID, permission)
				}
			}
			if errors.Is(err, identity.ErrForbidden) {
				return Execution{}, fmt.Errorf("%w: %v", ErrForbidden, err)
			}
			if err != nil {
				return Execution{}, fmt.Errorf("%w: %w", ErrAuthorizationUnavailable, err)
			}
			execution.Plans[permission] = plan
		}
	case ScopeSelf:
		if request.Actor.UserID == 0 {
			return Execution{}, ErrForbidden
		}
		for _, permission := range descriptor.Permissions {
			if !request.Actor.Permissions[permission] {
				return Execution{}, ErrForbidden
			}
		}
	case ScopePlatform:
		if request.PrincipalKind != PrincipalPrivateUIService && request.PrincipalKind != PrincipalManagedService {
			return Execution{}, ErrForbidden
		}
	case ScopeToken:
		if request.PrincipalKind != PrincipalCapabilityToken {
			return Execution{}, ErrForbidden
		}
		token, err := tokenScopeContext(ctx, descriptor)
		if err != nil {
			return Execution{}, err
		}
		execution.Token = token
	default:
		return Execution{}, ErrInvalidAuthorization
	}
	return execution, nil
}

func (k *Kernel) recordAudit(ctx context.Context, execution Execution, request Request, start time.Time, success bool, reference *Reference, runErr error) error {
	if k.audit == nil {
		return nil
	}
	event := AuditEvent{
		UseCaseID: execution.Descriptor.ID, UseCaseVersion: execution.Descriptor.EffectiveVersion(),
		Surface: request.Surface, PrincipalKind: request.PrincipalKind,
		ActorUserID: request.Actor.UserID, WorkspaceID: request.WorkspaceID,
		AuditAction: auditAction(execution.Descriptor), RequestID: request.RequestID,
		Success: success, Reference: reference, Duration: time.Since(start),
	}
	if runErr != nil {
		event.Error = runErr.Error()
	}
	return k.audit.RecordUseCase(ctx, event)
}

func auditAction(descriptor *Descriptor) string {
	if descriptor.AuditAction != "" {
		return descriptor.AuditAction
	}
	return descriptor.ID
}

func containsPrincipal(values []PrincipalKind, kind PrincipalKind) bool {
	for _, value := range values {
		if value == kind {
			return true
		}
	}
	return false
}

func normalizeInput(descriptor *Descriptor, input json.RawMessage) (json.RawMessage, error) {
	if len(bytes.TrimSpace(input)) == 0 {
		input = json.RawMessage(`{}`)
	}
	if descriptor.Batch == nil {
		return append(json.RawMessage(nil), input...), nil
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(input, &envelope); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	rawItems, ok := envelope["items"]
	if !ok {
		return nil, fmt.Errorf("%w: batch items are required", ErrInvalidInput)
	}
	var items []json.RawMessage
	if err := json.Unmarshal(rawItems, &items); err != nil {
		return nil, fmt.Errorf("%w: items must be an array", ErrInvalidInput)
	}
	if len(items) == 0 || len(items) > descriptor.Batch.MaxItems {
		return nil, fmt.Errorf("%w: batch size must be between 1 and %d", ErrInvalidInput, descriptor.Batch.MaxItems)
	}
	if descriptor.Batch.Deduplicate {
		seen := make(map[string]bool, len(items))
		unique := make([]json.RawMessage, 0, len(items))
		for _, item := range items {
			var compact bytes.Buffer
			if err := json.Compact(&compact, item); err != nil {
				return nil, fmt.Errorf("%w: batch item is not valid JSON", ErrInvalidInput)
			}
			key := compact.String()
			if seen[key] {
				continue
			}
			seen[key] = true
			unique = append(unique, append(json.RawMessage(nil), item...))
		}
		items = unique
	}
	encodedItems, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	envelope["items"] = encodedItems
	return json.Marshal(envelope)
}

func (k *Kernel) getIdempotent(ctx context.Context, scope IdempotencyScope) (StoredResponse, bool, error) {
	if store, ok := k.idempotency.(ScopedIdempotencyStore); ok {
		return store.GetScoped(ctx, scope)
	}
	return k.idempotency.Get(ctx, scope.Hash())
}

func (k *Kernel) putIdempotent(ctx context.Context, scope IdempotencyScope, value StoredResponse) error {
	if store, ok := k.idempotency.(ScopedIdempotencyStore); ok {
		return store.PutScoped(ctx, scope, value)
	}
	return k.idempotency.Put(ctx, scope.Hash(), value)
}

func idempotencyScope(useCaseID string, request Request) IdempotencyScope {
	kind, key := "user", int64(request.Actor.UserID)
	if request.Actor.TokenKind != "" {
		kind, key = request.Actor.TokenKind, request.Actor.TokenKey
	}
	return IdempotencyScope{
		PrincipalKind: kind,
		PrincipalKey:  key,
		WorkspaceID:   request.WorkspaceID,
		Operation:     useCaseID,
		Key:           request.IdempotencyKey,
	}
}

func hashInput(raw json.RawMessage) string {
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		compact.Reset()
		compact.Write(raw)
	}
	sum := sha256.Sum256(compact.Bytes())
	return hex.EncodeToString(sum[:])
}
