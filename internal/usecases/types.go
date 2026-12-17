// Package usecases defines the capability-neutral use-case registry, execution
// kernel, exposure policy, and batch conventions shared by every API surface.
package usecases

type Surface string

const (
	SurfaceAPI       Surface = "api"
	SurfacePrivateUI Surface = "private_ui"
	SurfaceMCP       Surface = "mcp"
	SurfaceAssistant Surface = "assistant"
)

func (s Surface) Valid() bool {
	switch s {
	case SurfaceAPI, SurfacePrivateUI, SurfaceMCP, SurfaceAssistant:
		return true
	default:
		return false
	}
}

func AllSurfaces() []Surface {
	return []Surface{SurfaceAPI, SurfacePrivateUI, SurfaceMCP, SurfaceAssistant}
}

type PrincipalKind string

const (
	PrincipalUser                PrincipalKind = "user"
	PrincipalAPIToken            PrincipalKind = "api_token"
	PrincipalManagedService      PrincipalKind = "managed_service"
	PrincipalAssistantDelegation PrincipalKind = "assistant_delegation"
	PrincipalPrivateUIService    PrincipalKind = "private_ui_service"
	// PrincipalCapabilityToken represents a request authorized solely by a
	// verified capability token such as an invitation proof or public intake
	// link. It carries no workspace membership or user identity.
	PrincipalCapabilityToken PrincipalKind = "capability_token"
)

func (p PrincipalKind) Valid() bool {
	switch p {
	case PrincipalUser, PrincipalAPIToken, PrincipalManagedService, PrincipalAssistantDelegation, PrincipalPrivateUIService, PrincipalCapabilityToken:
		return true
	default:
		return false
	}
}

// UserPrincipalKinds is the default set accepted by ordinary workspace use
// cases: a browser user, an API/OAuth token, or an assistant run delegation.
func UserPrincipalKinds() []PrincipalKind {
	return []PrincipalKind{PrincipalUser, PrincipalAPIToken, PrincipalAssistantDelegation}
}

type ScopeKind string

const (
	// ScopeWorkspace requires a live workspace membership and role/token
	// permission check for the actor and target workspace, and at least one
	// declared workspace permission.
	ScopeWorkspace ScopeKind = "workspace"
	// ScopeSelf covers account-scoped operations that only touch the actor. It
	// requires an authenticated actor (UserID > 0) and may declare zero
	// workspace permissions when the operation only needs that authentication.
	ScopeSelf ScopeKind = "self"
	// ScopePlatform is reserved for operator/service-only use cases.
	ScopePlatform ScopeKind = "platform"
	// ScopeToken covers capability-token operations such as invitation
	// proof/landing/continuation and public intake links. It declares zero
	// workspace permissions and a non-empty TokenKind; the kernel requires a
	// matching verified token context and no actor workspace membership.
	ScopeToken ScopeKind = "token"
)

func (s ScopeKind) Valid() bool {
	switch s {
	case ScopeWorkspace, ScopeSelf, ScopePlatform, ScopeToken:
		return true
	default:
		return false
	}
}

type Risk string

const (
	RiskRead  Risk = "read"
	RiskWrite Risk = "write"
)

func (r Risk) Valid() bool {
	return r == RiskRead || r == RiskWrite
}

// ActionCatalogVersion pins server-defined classifications. A classification
// whose version does not match this value fails closed as unclassified.
const ActionCatalogVersion = "2026-12-16"

const (
	ActionClassOrdinary     = "ordinary"
	ActionClassHighRisk     = "high_risk"
	ActionClassUnclassified = "unclassified"
)

const (
	ActionCategoryDestructive      = "destructive"
	ActionCategoryIrreversible     = "irreversible"
	ActionCategoryFinancial        = "financial"
	ActionCategoryExternalDelivery = "external_delivery"
	ActionCategoryCredentials      = "credentials"
	ActionCategoryAccessPolicy     = "access_policy"
	ActionCategorySecurityControls = "security_controls"
)

// ActionClassification is server-owned metadata about the risk of a use case.
// The model never supplies or overrides it, and unknown or stale metadata fails
// closed as unclassified.
type ActionClassification struct {
	Class    string `json:"class"`
	Category string `json:"category,omitempty"`
	Version  string `json:"version,omitempty"`
}

func OrdinaryAction() ActionClassification {
	return ActionClassification{Class: ActionClassOrdinary, Version: ActionCatalogVersion}
}

func HighRiskAction(category string) ActionClassification {
	return ActionClassification{Class: ActionClassHighRisk, Category: category, Version: ActionCatalogVersion}
}

func validHighRiskCategory(category string) bool {
	switch category {
	case ActionCategoryDestructive, ActionCategoryIrreversible, ActionCategoryFinancial,
		ActionCategoryExternalDelivery, ActionCategoryCredentials, ActionCategoryAccessPolicy,
		ActionCategorySecurityControls:
		return true
	default:
		return false
	}
}

// Effective normalizes a classification for a read/write use case. Missing,
// stale, or unexpected metadata fails closed as unclassified.
func (c ActionClassification) Effective(writable bool) ActionClassification {
	if c.Version != ActionCatalogVersion {
		return ActionClassification{Class: ActionClassUnclassified}
	}
	switch c.Class {
	case ActionClassOrdinary:
		if c.Category != "" || !writable {
			return ActionClassification{Class: ActionClassUnclassified}
		}
		return c
	case ActionClassHighRisk:
		if !validHighRiskCategory(c.Category) {
			return ActionClassification{Class: ActionClassUnclassified}
		}
		return c
	default:
		return ActionClassification{Class: ActionClassUnclassified}
	}
}
