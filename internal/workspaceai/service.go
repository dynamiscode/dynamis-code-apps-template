// Package workspaceai stores each workspace's optional AI configuration,
// owner-managed access grants and model allowlist, encrypted OpenAI credential,
// and member model preferences. It never calls a provider or exposes secrets.
package workspaceai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"

	"example.com/dynamis-code/apps-template/internal/aiproviders"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

const (
	ProviderOpenAI = "openai"

	StatusDisabled                Status = "disabled"
	StatusConfigurationIncomplete Status = "configuration_incomplete"
	StatusReady                   Status = "ready"
	StatusUnavailable             Status = "unavailable"
	StatusActivationBlocked       Status = "activation_blocked"
	StatusEnabled                 Status = "enabled"

	ReasoningLow    = "low"
	ReasoningMedium = "medium"
	ReasoningHigh   = "high"

	AccessSourceOwner         = "owner"
	AccessSourceRole          = "role"
	AccessSourceMember        = "member"
	AccessSourceRoleAndMember = "role_and_member"
	AccessSourceNone          = "none"

	DefaultWorkspaceMonthlyBudgetCents int64 = 5000
	DefaultUserMonthlyBudgetCents      int64 = 1000
	DefaultUserRequestsPerMinute       int64 = 20
	DefaultWorkspaceRequestsPerMinute  int64 = 100
	DefaultMaxOutputTokens             int64 = 4096
	maxBudgetCents                           = 100_000_000
	maxModelLength                           = 100
	maxModels                                = 50
	maxAPIKeyLength                          = 1024
	maxInputTokens                           = 10_000_000
	maxPriceMicrosPerMillion                 = 100_000_000_000
)

type Status string

var (
	ErrInvalidInput             = errors.New("workspace AI settings are invalid")
	ErrSettingsStale            = errors.New("workspace AI settings changed; review and save again")
	ErrSecretKey                = errors.New("workspace AI encryption key is unavailable")
	ErrNotConfigured            = errors.New("workspace AI settings are not configured")
	ErrIncomplete               = errors.New("workspace AI configuration is incomplete")
	ErrUnavailable              = errors.New("workspace AI credential is unavailable")
	ErrConfirmationRequired     = errors.New("disabling workspace AI requires confirmation")
	ErrRevocationConfirmation   = errors.New("revoking AI access requires confirmation")
	ErrAutoConfirmation         = errors.New("changing Auto mode access requires confirmation")
	ErrUnrestrictedConfirmation = errors.New("changing Unrestricted mode access requires confirmation")
	ErrDisabled                 = errors.New("workspace AI is disabled")
	ErrActivationBlocked        = errors.New("workspace AI activation is blocked pending verification")
	ErrAccessNotGranted         = errors.New("workspace AI access is not granted")
	ErrModelUnavailable         = errors.New("the selected model is not approved or is unavailable")
	ErrModelSelectionRequired   = errors.New("select an approved model and supported reasoning level")
)

// InvalidError names the fields that failed validation without echoing values.
type InvalidError struct {
	Fields map[string]string
}

func (e *InvalidError) Error() string { return ErrInvalidInput.Error() }
func (e *InvalidError) Unwrap() error { return ErrInvalidInput }

// ModelOption is one owner-approved model and the reasoning levels configured
// for it. An empty ReasoningLevels list means the model exposes no separate
// reasoning choice.
type ModelOption struct {
	Provider                    string   `json:"provider,omitempty"`
	Model                       string   `json:"model"`
	DisplayName                 string   `json:"displayName,omitempty"`
	ReasoningLevels             []string `json:"reasoningLevels"`
	MaxInputTokens              int64    `json:"maxInputTokens"`
	InputPriceMicrosPerMillion  int64    `json:"inputPriceMicrosPerMillion"`
	OutputPriceMicrosPerMillion int64    `json:"outputPriceMicrosPerMillion"`
	Tools                       bool     `json:"tools"`
	Vision                      bool     `json:"vision"`
	Streaming                   bool     `json:"streaming"`
	StructuredOutput            bool     `json:"structuredOutput"`
	Source                      string   `json:"source,omitempty"`
	Verified                    bool     `json:"verified"`
	Enabled                     bool     `json:"enabled"`
	PrivacyStatus               string   `json:"privacyStatus,omitempty"`
}

// BillingConfigured reports whether the approved model catalog has a bounded
// input limit and both prices required before any model request may be sent.
// Unknown values fail closed.
func (o ModelOption) BillingConfigured() bool {
	return o.MaxInputTokens > 0 && o.InputPriceMicrosPerMillion > 0 && o.OutputPriceMicrosPerMillion > 0
}

type ModelInput struct {
	Provider                    string   `json:"provider"`
	Model                       string   `json:"model"`
	DisplayName                 string   `json:"displayName"`
	ReasoningLevels             []string `json:"reasoningLevels"`
	MaxInputTokens              int64    `json:"maxInputTokens"`
	InputPriceMicrosPerMillion  int64    `json:"inputPriceMicrosPerMillion"`
	OutputPriceMicrosPerMillion int64    `json:"outputPriceMicrosPerMillion"`
	Tools                       bool     `json:"tools"`
	Vision                      bool     `json:"vision"`
	Streaming                   bool     `json:"streaming"`
	StructuredOutput            bool     `json:"structuredOutput"`
	Source                      string   `json:"source"`
	Verified                    bool     `json:"verified"`
}

type RoleGrant struct {
	Role    identity.Role `json:"role"`
	Granted bool          `json:"granted"`
}

type RoleGrantInput struct {
	Role    identity.Role `json:"role"`
	Granted bool          `json:"granted"`
}

// MemberAccess reports one workspace member's saved or effective AI access and
// where it comes from. It is only returned to the workspace owner.
type MemberAccess struct {
	UserID                    int64         `json:"userId"`
	Email                     string        `json:"email"`
	DisplayName               string        `json:"displayName"`
	Role                      identity.Role `json:"role"`
	ExplicitGrant             bool          `json:"explicitGrant"`
	Effective                 bool          `json:"effective"`
	Source                    string        `json:"source"`
	ExplicitAutoGrant         bool          `json:"explicitAutoGrant"`
	AutoEffective             bool          `json:"autoEffective"`
	AutoSource                string        `json:"autoSource"`
	ExplicitUnrestrictedGrant bool          `json:"explicitUnrestrictedGrant"`
	UnrestrictedEffective     bool          `json:"unrestrictedEffective"`
	UnrestrictedSource        string        `json:"unrestrictedSource"`
}

// AccessDecision is the live effective access for one workspace member.
type AccessDecision struct {
	Allowed bool   `json:"allowed"`
	Source  string `json:"source"`
}

// AutoDecision is the live effective Auto mode grant for one workspace member.
// Auto also requires current AI access.
type AutoDecision struct {
	Allowed bool   `json:"allowed"`
	Source  string `json:"source"`
}

// UnrestrictedDecision is the live effective Unrestricted mode grant for one
// workspace member. Unrestricted also requires current AI access and a live
// Auto grant.
type UnrestrictedDecision struct {
	Allowed bool   `json:"allowed"`
	Source  string `json:"source"`
}

// Policy is the current workspace AI configuration and allowlist used to
// authorize protected operations and choose a model without silent fallback.
type Policy struct {
	Configured                  bool
	Provider                    string
	DefaultModel                string
	Models                      []ModelOption
	SavedEnabled                bool
	Enabled                     bool
	Status                      Status
	ActivationGateOpen          bool
	WorkspaceMonthlyBudgetCents int64
	UserMonthlyBudgetCents      int64
	UserRequestsPerMinute       int64
	WorkspaceRequestsPerMinute  int64
	MaxOutputTokens             int64
}

func (p Policy) ModelOption(model string) (ModelOption, bool) {
	for _, option := range p.Models {
		if option.Model == model {
			return option, true
		}
	}
	return ModelOption{}, false
}

// ModelOptionFor resolves one allowlisted model without ignoring its provider
// identity, so a same-named model on another provider never silently wins.
func (p Policy) ModelOptionFor(provider, model string) (ModelOption, bool) {
	for _, option := range p.Models {
		if option.Model != model {
			continue
		}
		optionProvider := option.Provider
		if optionProvider == "" {
			optionProvider = p.Provider
		}
		if optionProvider == "" {
			optionProvider = ProviderOpenAI
		}
		if optionProvider == provider {
			return option, true
		}
	}
	return ModelOption{}, false
}

// AllowsFor reports whether the exact provider, model and reasoning pair is
// allowlisted and configured.
func (p Policy) AllowsFor(provider, model, reasoning string) bool {
	option, ok := p.ModelOptionFor(provider, model)
	if !ok {
		return false
	}
	if len(option.ReasoningLevels) == 0 {
		return reasoning == ""
	}
	for _, level := range option.ReasoningLevels {
		if level == reasoning {
			return true
		}
	}
	return false
}

// Allows reports whether model is on the allowlist and reasoning is a supported
// configured choice for that model. Empty reasoning is valid only for a model
// with no configured reasoning levels.
func (p Policy) Allows(model, reasoning string) bool {
	option, ok := p.ModelOption(model)
	if !ok {
		return false
	}
	if len(option.ReasoningLevels) == 0 {
		return reasoning == ""
	}
	for _, level := range option.ReasoningLevels {
		if level == reasoning {
			return true
		}
	}
	return false
}

// DefaultReasoning returns the first configured reasoning choice for a model,
// or empty when the model has none.
func (p Policy) DefaultReasoning(model string) string {
	option, ok := p.ModelOption(model)
	if !ok || len(option.ReasoningLevels) == 0 {
		return ""
	}
	return option.ReasoningLevels[0]
}

// Settings is the masked view shown to a workspace owner. The provider key is
// write-only and only its presence is reported.
type Settings struct {
	Configured                  bool                `json:"configured"`
	Provider                    string              `json:"provider"`
	Model                       string              `json:"model"`
	Models                      []ModelOption       `json:"models"`
	APIKeySet                   bool                `json:"apiKeySet"`
	WorkspaceMonthlyBudgetCents int64               `json:"workspaceMonthlyBudgetCents"`
	UserMonthlyBudgetCents      int64               `json:"userMonthlyBudgetCents"`
	UserRequestsPerMinute       int64               `json:"userRequestsPerMinute"`
	WorkspaceRequestsPerMinute  int64               `json:"workspaceRequestsPerMinute"`
	MaxOutputTokens             int64               `json:"maxOutputTokens"`
	SavedEnabled                bool                `json:"savedEnabled"`
	Revision                    int64               `json:"revision"`
	Status                      Status              `json:"status"`
	ActivationGateOpen          bool                `json:"activationGateOpen"`
	RoleGrants                  []RoleGrant         `json:"roleGrants"`
	AutoRoleGrants              []RoleGrant         `json:"autoRoleGrants"`
	UnrestrictedRoleGrants      []RoleGrant         `json:"unrestrictedRoleGrants"`
	Members                     []MemberAccess      `json:"members"`
	Usage                       BudgetUsage         `json:"usage"`
	MemberUsage                 []MemberBudgetUsage `json:"memberUsage"`
	PendingCharges              []PendingCharge     `json:"pendingCharges"`
}

// SaveInput is the owner's configuration form. A blank APIKey keeps the stored
// key; the key never returns to the browser. Nil Models, RoleGrants, and
// MemberGrants preserve the existing value for backwards-compatible callers.
type SaveInput struct {
	Revision                    int64
	Provider                    string
	Model                       string
	ReasoningLevels             []string
	Models                      []ModelInput
	WorkspaceMonthlyBudgetCents int64
	UserMonthlyBudgetCents      int64
	UserRequestsPerMinute       int64
	WorkspaceRequestsPerMinute  int64
	MaxOutputTokens             int64
	APIKey                      string
	RoleGrants                  []RoleGrantInput
	MemberGrants                []int64
	ConfirmRevocation           bool
	AutoRoleGrants              []RoleGrantInput
	AutoMemberGrants            []int64
	ConfirmAutoChange           bool
	UnrestrictedRoleGrants      []RoleGrantInput
	UnrestrictedMemberGrants    []int64
	ConfirmUnrestrictedChange   bool
}

type stored struct {
	provider                    string
	model                       string
	ciphertext                  string
	keyVersion                  int
	connected                   map[string]bool
	connectionUnreadable        bool
	workspaceMonthlyBudgetCents int64
	userMonthlyBudgetCents      int64
	userRequestsPerMinute       int64
	workspaceRequestsPerMinute  int64
	maxOutputTokens             int64
	enabled                     bool
	revision                    int64
	updatedAt                   time.Time
}

type policyState struct {
	row                      stored
	found                    bool
	models                   []ModelOption
	roleGrants               map[identity.Role]bool
	memberGrants             map[identity.UserID]bool
	autoRoleGrants           map[identity.Role]bool
	autoMemberGrants         map[identity.UserID]bool
	unrestrictedRoleGrants   map[identity.Role]bool
	unrestrictedMemberGrants map[identity.UserID]bool
}

// PolicyEffects receives policy changes in the same transaction as the owner
// mutation so active work and pending approvals cannot outlive revoked access.
// CancelRuns runs after commit to cancel remote dispatch for stopped runs.
type PolicyEffects interface {
	ReconcilePolicyTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, now time.Time) ([]int64, error)
	ReconcileExceptionRevocationsTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, revocations []ExceptionRevocation, now time.Time) ([]int64, error)
	ReconcileProviderPrivacyTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, provider, model string, now time.Time) ([]int64, error)
	CancelRuns(ctx context.Context, workspaceID identity.WorkspaceID, runIDs []int64)
}

type Service struct {
	db                 *sql.DB
	driver             config.DatabaseDriver
	auth               *identity.Service
	secrets            secretbox.Keyring
	activationVerified bool
	now                func() time.Time
	onDisable          func(context.Context, *sql.Tx, identity.WorkspaceID, time.Time) error
	effects            PolicyEffects
	catalogTools       func() []workspacetools.Tool
	catalogFixture     bool
}

func NewService(db *sql.DB, driver config.DatabaseDriver, auth *identity.Service, secrets secretbox.Keyring, activationVerified bool) *Service {
	return &Service{
		db: db, driver: driver, auth: auth, secrets: secrets,
		activationVerified: activationVerified, now: time.Now,
	}
}

func (s *Service) SetPolicyEffects(effects PolicyEffects) { s.effects = effects }

// SetUnrestrictedCatalog supplies the registered assistant tools whose write
// actions form the server-owned exception catalog. It is set at composition.
func (s *Service) SetUnrestrictedCatalog(tools func() []workspacetools.Tool) {
	s.catalogTools = tools
}

// SetUnrestrictedCatalogFixture enables the deterministic fixture activation
// seam for tests and disposable synthetic evidence stacks only. Real-user
// acceptance is recorded in workspacetools server code instead.
func (s *Service) SetUnrestrictedCatalogFixture(approved bool) { s.catalogFixture = approved }

// SetClock overrides the UTC clock used for budget periods and audit stamps.
func (s *Service) SetClock(now func() time.Time) {
	if now != nil {
		s.now = now
	}
}

func (s *Service) ActivationGateOpen() bool { return s.activationVerified }

// SealOpaque encrypts provider-native assistant state with the configured
// keyring. It is used only for continuation state, never workspace credentials.
func (s *Service) SealOpaque(plain string) (string, int, error) {
	return s.secrets.Seal(plain)
}

// OpenOpaque decrypts provider-native assistant state sealed by SealOpaque.
func (s *Service) OpenOpaque(version int, encrypted string) (string, error) {
	return s.secrets.Open(version, encrypted)
}

// SetDisableHook registers the in-transaction callback that cancels dependent
// pending work when an owner disables AI. It must be set at composition time.
func (s *Service) SetDisableHook(hook func(context.Context, *sql.Tx, identity.WorkspaceID, time.Time) error) {
	s.onDisable = hook
}

// RuntimeStatus reports non-secret runtime availability for a workspace. It is
// called only after the assistant service has authorized the member.
type RuntimeStatus struct {
	Configured         bool
	Provider           string
	Model              string
	Models             []ModelOption
	Enabled            bool
	ActivationGateOpen bool
	Status             Status
}

// Runtime is the server-side provider configuration for one authorized run.
// APIKey must never be returned to the browser, logged, or placed in workflow
// history.
type Runtime struct {
	Provider                    string
	Model                       string
	ReasoningLevel              string
	APIKey                      string
	BaseURL                     string
	Endpoint                    string
	Region                      string
	Deployment                  string
	AccessKeyID                 string
	SecretAccessKey             string
	TraitsKnown                 bool
	Tools                       bool
	Vision                      bool
	Streaming                   bool
	StructuredOutput            bool
	WorkspaceMonthlyBudgetCents int64
	UserMonthlyBudgetCents      int64
	UserRequestsPerMinute       int64
	WorkspaceRequestsPerMinute  int64
	MaxOutputTokens             int64
}

// PolicyFor returns the current stored policy without decrypting the provider
// credential. It is safe to use inside authorization decisions.
func (s *Service) PolicyFor(ctx context.Context, workspaceID identity.WorkspaceID) (Policy, error) {
	return s.policyFor(ctx, s.db, workspaceID)
}

// PolicyForTx loads the current policy inside an existing transaction.
func (s *Service) PolicyForTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID) (Policy, error) {
	return s.policyFor(ctx, tx, workspaceID)
}

func (s *Service) policyFor(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID) (Policy, error) {
	state, err := s.loadState(ctx, queryer, workspaceID)
	if err != nil {
		return Policy{}, err
	}
	status := s.statusFor(state)
	policy := Policy{
		Configured: state.found, Provider: state.row.provider, DefaultModel: state.row.model,
		Models: append([]ModelOption(nil), state.models...), SavedEnabled: state.row.enabled,
		Enabled: state.row.enabled && status == StatusEnabled, Status: status,
		ActivationGateOpen:          s.activationVerified,
		WorkspaceMonthlyBudgetCents: state.row.workspaceMonthlyBudgetCents,
		UserMonthlyBudgetCents:      state.row.userMonthlyBudgetCents,
		UserRequestsPerMinute:       state.row.userRequestsPerMinute,
		WorkspaceRequestsPerMinute:  state.row.workspaceRequestsPerMinute,
		MaxOutputTokens:             state.row.maxOutputTokens,
	}
	if !state.found {
		policy.Provider = ""
		policy.Models = []ModelOption{}
	}
	return policy, nil
}

// AccessFor computes live effective access from current role and individual
// grants. Workspace membership itself is established by the caller's
// authorization check. The workspace owner always has access.
func (s *Service) AccessFor(ctx context.Context, workspaceID identity.WorkspaceID, userID identity.UserID, role identity.Role) (AccessDecision, error) {
	return s.accessFor(ctx, s.db, workspaceID, userID, role)
}

// AccessForTx computes live effective access inside a transaction.
func (s *Service) AccessForTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userID identity.UserID, role identity.Role) (AccessDecision, error) {
	return s.accessFor(ctx, tx, workspaceID, userID, role)
}

// UnrestrictedFor computes the live effective Unrestricted mode grant. It
// requires current AI access, a live Auto grant and a separate role or
// individual Unrestricted grant.
func (s *Service) UnrestrictedFor(ctx context.Context, workspaceID identity.WorkspaceID, userID identity.UserID, role identity.Role) (UnrestrictedDecision, error) {
	return s.unrestrictedFor(ctx, s.db, workspaceID, userID, role)
}

// UnrestrictedForTx computes the live effective Unrestricted mode grant inside
// a transaction.
func (s *Service) UnrestrictedForTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userID identity.UserID, role identity.Role) (UnrestrictedDecision, error) {
	return s.unrestrictedFor(ctx, tx, workspaceID, userID, role)
}

func (s *Service) unrestrictedFor(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID, userID identity.UserID, role identity.Role) (UnrestrictedDecision, error) {
	auto, err := s.autoFor(ctx, queryer, workspaceID, userID, role)
	if err != nil {
		return UnrestrictedDecision{}, err
	}
	if !auto.Allowed {
		return UnrestrictedDecision{Allowed: false, Source: AccessSourceNone}, nil
	}
	var granted int
	err = s.queryRow(ctx, queryer, `SELECT granted FROM ai_unrestricted_role_grants WHERE workspace_id = ? AND role = ?`, workspaceID, string(role)).Scan(&granted)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return UnrestrictedDecision{}, err
	}
	roleGranted := err == nil && granted != 0
	var member int
	err = s.queryRow(ctx, queryer, `SELECT 1 FROM ai_unrestricted_member_grants WHERE workspace_id = ? AND user_id = ?`, workspaceID, userID).Scan(&member)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return UnrestrictedDecision{}, err
	}
	memberGranted := err == nil
	return unrestrictedDecision(roleGranted, memberGranted), nil
}

func unrestrictedDecision(roleGranted, memberGranted bool) UnrestrictedDecision {
	switch {
	case roleGranted && memberGranted:
		return UnrestrictedDecision{Allowed: true, Source: AccessSourceRoleAndMember}
	case roleGranted:
		return UnrestrictedDecision{Allowed: true, Source: AccessSourceRole}
	case memberGranted:
		return UnrestrictedDecision{Allowed: true, Source: AccessSourceMember}
	default:
		return UnrestrictedDecision{Allowed: false, Source: AccessSourceNone}
	}
}

// AutoFor computes the live effective Auto mode grant from current AI access,
// role, individual Auto grants and the current role's Auto grant.
func (s *Service) AutoFor(ctx context.Context, workspaceID identity.WorkspaceID, userID identity.UserID, role identity.Role) (AutoDecision, error) {
	return s.autoFor(ctx, s.db, workspaceID, userID, role)
}

// AutoForTx computes the live effective Auto mode grant inside a transaction.
func (s *Service) AutoForTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userID identity.UserID, role identity.Role) (AutoDecision, error) {
	return s.autoFor(ctx, tx, workspaceID, userID, role)
}

func (s *Service) autoFor(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID, userID identity.UserID, role identity.Role) (AutoDecision, error) {
	access, err := s.accessFor(ctx, queryer, workspaceID, userID, role)
	if err != nil {
		return AutoDecision{}, err
	}
	if !access.Allowed {
		return AutoDecision{Allowed: false, Source: AccessSourceNone}, nil
	}
	var granted int
	err = s.queryRow(ctx, queryer, `SELECT granted FROM ai_auto_role_grants WHERE workspace_id = ? AND role = ?`, workspaceID, string(role)).Scan(&granted)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return AutoDecision{}, err
	}
	roleGranted := err == nil && granted != 0
	var member int
	err = s.queryRow(ctx, queryer, `SELECT 1 FROM ai_auto_member_grants WHERE workspace_id = ? AND user_id = ?`, workspaceID, userID).Scan(&member)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return AutoDecision{}, err
	}
	memberGranted := err == nil
	return autoDecision(role, access, roleGranted, memberGranted), nil
}

func autoDecision(role identity.Role, access AccessDecision, roleGranted, memberGranted bool) AutoDecision {
	if !access.Allowed {
		return AutoDecision{Allowed: false, Source: AccessSourceNone}
	}
	switch {
	case roleGranted && memberGranted:
		return AutoDecision{Allowed: true, Source: AccessSourceRoleAndMember}
	case roleGranted:
		return AutoDecision{Allowed: true, Source: AccessSourceRole}
	case memberGranted:
		return AutoDecision{Allowed: true, Source: AccessSourceMember}
	default:
		return AutoDecision{Allowed: false, Source: AccessSourceNone}
	}
}

func (s *Service) accessFor(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID, userID identity.UserID, role identity.Role) (AccessDecision, error) {
	if role == identity.Owner {
		return AccessDecision{Allowed: true, Source: AccessSourceOwner}, nil
	}
	var granted int
	err := s.queryRow(ctx, queryer, `SELECT granted FROM ai_role_grants WHERE workspace_id = ? AND role = ?`, workspaceID, string(role)).Scan(&granted)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return AccessDecision{}, err
	}
	roleGranted := err == nil && granted != 0
	var member int
	err = s.queryRow(ctx, queryer, `SELECT 1 FROM ai_member_grants WHERE workspace_id = ? AND user_id = ?`, workspaceID, userID).Scan(&member)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return AccessDecision{}, err
	}
	memberGranted := err == nil
	return decision(role, roleGranted, memberGranted), nil
}

func decision(role identity.Role, roleGranted, memberGranted bool) AccessDecision {
	if role == identity.Owner {
		return AccessDecision{Allowed: true, Source: AccessSourceOwner}
	}
	switch {
	case roleGranted && memberGranted:
		return AccessDecision{Allowed: true, Source: AccessSourceRoleAndMember}
	case roleGranted:
		return AccessDecision{Allowed: true, Source: AccessSourceRole}
	case memberGranted:
		return AccessDecision{Allowed: true, Source: AccessSourceMember}
	default:
		return AccessDecision{Allowed: false, Source: AccessSourceNone}
	}
}

// RuntimeStatus returns the current availability without decrypting or
// exposing the credential.
func (s *Service) RuntimeStatus(ctx context.Context, workspaceID identity.WorkspaceID) (RuntimeStatus, error) {
	state, err := s.loadState(ctx, s.db, workspaceID)
	if err != nil {
		return RuntimeStatus{}, err
	}
	return s.runtimeStatus(state), nil
}

// RuntimeStatusTx reports runtime availability inside a transaction.
func (s *Service) RuntimeStatusTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID) (RuntimeStatus, error) {
	state, err := s.loadState(ctx, tx, workspaceID)
	if err != nil {
		return RuntimeStatus{}, err
	}
	return s.runtimeStatus(state), nil
}

func (s *Service) runtimeStatus(state policyState) RuntimeStatus {
	if !state.found {
		return RuntimeStatus{Status: StatusDisabled, Models: []ModelOption{}, ActivationGateOpen: s.activationVerified}
	}
	status := s.settings(state, true).Status
	return RuntimeStatus{
		Configured: true, Provider: state.row.provider, Model: state.row.model,
		Models:  append([]ModelOption(nil), state.models...),
		Enabled: state.row.enabled, ActivationGateOpen: s.activationVerified, Status: status,
	}
}

// Runtime returns the decrypted provider configuration for the workspace
// default model. Model-specific runs use RuntimeFor.
func (s *Service) Runtime(ctx context.Context, workspaceID identity.WorkspaceID) (Runtime, error) {
	policy, err := s.PolicyFor(ctx, workspaceID)
	if err != nil {
		return Runtime{}, err
	}
	return s.runtimeFromPolicy(ctx, workspaceID, policy, policy.DefaultModel, policy.DefaultReasoning(policy.DefaultModel))
}

// RuntimeFor returns the decrypted provider configuration only when AI is
// enabled, complete, readable, the installation activation gate is open, and
// the exact model/reasoning pair remains on the workspace allowlist.
func (s *Service) RuntimeFor(ctx context.Context, workspaceID identity.WorkspaceID, model, reasoning string) (Runtime, error) {
	policy, err := s.PolicyFor(ctx, workspaceID)
	if err != nil {
		return Runtime{}, err
	}
	return s.runtimeFromPolicy(ctx, workspaceID, policy, model, reasoning)
}

func (s *Service) runtimeFromPolicy(ctx context.Context, workspaceID identity.WorkspaceID, policy Policy, model, reasoning string) (Runtime, error) {
	option, ok := policy.ModelOption(model)
	if !ok {
		return Runtime{}, ErrModelUnavailable
	}
	provider := option.Provider
	if provider == "" {
		provider = policy.Provider
	}
	if provider == "" {
		provider = ProviderOpenAI
	}
	return s.runtimeForPolicyTx(ctx, s.db, workspaceID, policy, provider, model, reasoning)
}

// RuntimeForProvider returns the decrypted provider configuration only for the
// exact provider/model/reasoning already pinned to a run.
func (s *Service) RuntimeForProvider(ctx context.Context, workspaceID identity.WorkspaceID, provider, model, reasoning string) (Runtime, error) {
	policy, err := s.PolicyFor(ctx, workspaceID)
	if err != nil {
		return Runtime{}, err
	}
	return s.runtimeForPolicyTx(ctx, s.db, workspaceID, policy, provider, model, reasoning)
}

func (s *Service) runtimeForPolicyTx(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID, policy Policy, provider, model, reasoning string) (Runtime, error) {
	row, found, err := s.loadFrom(ctx, queryer, workspaceID)
	if err != nil {
		return Runtime{}, err
	}
	if !found {
		return Runtime{}, ErrNotConfigured
	}
	if !row.enabled {
		return Runtime{}, ErrDisabled
	}
	if !s.activationVerified {
		return Runtime{}, ErrActivationBlocked
	}
	if !s.complete(row, policy.Models) {
		return Runtime{}, ErrIncomplete
	}
	if !policy.AllowsFor(provider, model, reasoning) {
		return Runtime{}, ErrModelUnavailable
	}
	option, _ := policy.ModelOptionFor(provider, model)
	if cfg, connected, err := s.providerConfig(ctx, queryer, workspaceID, provider); err != nil {
		return Runtime{}, ErrUnavailable
	} else if connected {
		return Runtime{
			Provider: provider, Model: model, ReasoningLevel: reasoning,
			APIKey: cfg.APIKey, BaseURL: cfg.BaseURL, Endpoint: cfg.Endpoint, Region: cfg.Region,
			Deployment: cfg.Deployment, AccessKeyID: cfg.AccessKeyID, SecretAccessKey: cfg.SecretAccessKey,
			TraitsKnown: true, Tools: option.Tools, Vision: option.Vision, Streaming: option.Streaming, StructuredOutput: option.StructuredOutput,
			WorkspaceMonthlyBudgetCents: row.workspaceMonthlyBudgetCents,
			UserMonthlyBudgetCents:      row.userMonthlyBudgetCents,
			UserRequestsPerMinute:       row.userRequestsPerMinute,
			WorkspaceRequestsPerMinute:  row.workspaceRequestsPerMinute,
			MaxOutputTokens:             row.maxOutputTokens,
		}, nil
	}
	key, err := s.secrets.Open(row.keyVersion, row.ciphertext)
	if err != nil {
		return Runtime{}, ErrUnavailable
	}
	return Runtime{
		Provider: provider, Model: model, ReasoningLevel: reasoning, APIKey: key,
		TraitsKnown: true, Tools: option.Tools, Vision: option.Vision, Streaming: option.Streaming, StructuredOutput: option.StructuredOutput,
		WorkspaceMonthlyBudgetCents: row.workspaceMonthlyBudgetCents,
		UserMonthlyBudgetCents:      row.userMonthlyBudgetCents,
		UserRequestsPerMinute:       row.userRequestsPerMinute,
		WorkspaceRequestsPerMinute:  row.workspaceRequestsPerMinute,
		MaxOutputTokens:             row.maxOutputTokens,
	}, nil
}

// Get returns masked settings and truthful status to a workspace owner.
func (s *Service) Get(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (Settings, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return Settings{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeOwnerTx(ctx, tx, actor, workspaceID); err != nil {
		return Settings{}, err
	}
	state, err := s.loadState(ctx, tx, workspaceID)
	if err != nil {
		return Settings{}, err
	}
	members, err := s.memberAccess(ctx, tx, workspaceID, state)
	if err != nil {
		return Settings{}, err
	}
	settings := s.settings(state, state.found)
	settings.Members = members
	if err := s.decorateUsageTx(ctx, tx, workspaceID, &settings, s.now().UTC(), state); err != nil {
		return Settings{}, err
	}
	if err := tx.Commit(); err != nil {
		return Settings{}, err
	}
	return settings, nil
}

// Save stores validated configuration and its encrypted credential in the same
// serializable transaction as the owner authorization and audit event. Access
// grants that revoke a member require ConfirmRevocation.
func (s *Service) Save(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input SaveInput, audit identity.AuditContext) (Settings, error) {
	var out Settings
	err := retrySerializable(ctx, func() error {
		var err error
		out, err = s.save(ctx, actor, workspaceID, input, audit)
		return err
	})
	return out, err
}

func (s *Service) save(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input SaveInput, audit identity.AuditContext) (Settings, error) {
	normalized, err := normalizeSave(input)
	if err != nil {
		return Settings{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Settings{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeOwnerTx(ctx, tx, actor, workspaceID); err != nil {
		return Settings{}, err
	}
	before, err := s.loadState(ctx, tx, workspaceID)
	if err != nil {
		return Settings{}, err
	}
	if !before.found {
		if normalized.Revision != 0 {
			return Settings{}, ErrSettingsStale
		}
	} else if before.row.revision != normalized.Revision {
		return Settings{}, ErrSettingsStale
	}

	after := s.nextState(before, normalized)
	if err := s.validateMemberGrants(ctx, tx, workspaceID, normalized.MemberGrants); err != nil {
		return Settings{}, err
	}
	if err := s.validateAutoMemberGrants(ctx, tx, workspaceID, normalized.AutoMemberGrants); err != nil {
		return Settings{}, err
	}
	if err := s.validateUnrestrictedMemberGrants(ctx, tx, workspaceID, normalized.UnrestrictedMemberGrants); err != nil {
		return Settings{}, err
	}
	if err := s.confirmAccessRevocation(ctx, tx, workspaceID, before, after, normalized.ConfirmRevocation); err != nil {
		return Settings{}, err
	}
	members, err := s.listMembers(ctx, tx, workspaceID)
	if err != nil {
		return Settings{}, err
	}
	autoChanged := autoAccessChanged(before, after, members)
	if autoChanged && !normalized.ConfirmAutoChange {
		return Settings{}, ErrAutoConfirmation
	}
	if err := s.validateUnrestrictedGrants(before, after, members); err != nil {
		return Settings{}, err
	}
	unrestrictedChanged := unrestrictedAccessChanged(before, after, members)
	if unrestrictedChanged && !normalized.ConfirmUnrestrictedChange {
		return Settings{}, ErrUnrestrictedConfirmation
	}

	ciphertext, keyVersion := before.row.ciphertext, before.row.keyVersion
	keyChanged := false
	if normalized.APIKey != "" {
		if !s.secrets.Configured() {
			return Settings{}, ErrSecretKey
		}
		sealed, version, sealErr := s.secrets.Seal(normalized.APIKey)
		if sealErr != nil {
			return Settings{}, ErrSecretKey
		}
		ciphertext, keyVersion = sealed, version
		keyChanged = true
	}

	enabled := before.row.enabled
	if !before.found {
		enabled = false
	}
	now := s.now().UTC()
	nextRevision := int64(1)
	if before.found {
		nextRevision = before.row.revision + 1
		result, err := s.exec(ctx, tx, `
			UPDATE workspace_ai_settings SET
				provider = ?, model = ?, encrypted_api_key = ?, secret_key_version = ?,
				workspace_monthly_budget_cents = ?, user_monthly_budget_cents = ?,
				user_requests_per_minute = ?, workspace_requests_per_minute = ?, max_output_tokens = ?,
				updated_at = ?, revision = ?
			WHERE workspace_id = ? AND revision = ?
		`, normalized.Provider, normalized.Model, ciphertext, keyVersion,
			normalized.WorkspaceMonthlyBudgetCents, normalized.UserMonthlyBudgetCents,
			normalized.UserRequestsPerMinute, normalized.WorkspaceRequestsPerMinute, normalized.MaxOutputTokens,
			stamp(now), nextRevision, workspaceID, before.row.revision)
		if err != nil {
			return Settings{}, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return Settings{}, err
		}
		if affected != 1 {
			return Settings{}, ErrSettingsStale
		}
	} else {
		result, err := s.exec(ctx, tx, `
			INSERT INTO workspace_ai_settings (
				workspace_id, provider, model, encrypted_api_key, secret_key_version,
				workspace_monthly_budget_cents, user_monthly_budget_cents,
				user_requests_per_minute, workspace_requests_per_minute, max_output_tokens,
				enabled, revision, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (workspace_id) DO NOTHING
		`, workspaceID, normalized.Provider, normalized.Model, ciphertext, keyVersion,
			normalized.WorkspaceMonthlyBudgetCents, normalized.UserMonthlyBudgetCents,
			normalized.UserRequestsPerMinute, normalized.WorkspaceRequestsPerMinute, normalized.MaxOutputTokens,
			boolInt(enabled), nextRevision, stamp(now), stamp(now))
		if err != nil {
			return Settings{}, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return Settings{}, err
		}
		if affected != 1 {
			return Settings{}, ErrSettingsStale
		}
	}
	if err := s.storePolicyTx(ctx, tx, workspaceID, before, normalized, now); err != nil {
		return Settings{}, err
	}
	privacyPolicyChanged := normalized.Provider != before.row.provider || normalized.Model != before.row.model ||
		keyChanged || !sameModelPolicy(before.models, after.models)
	if before.found && (normalized.WorkspaceMonthlyBudgetCents > before.row.workspaceMonthlyBudgetCents ||
		normalized.UserMonthlyBudgetCents > before.row.userMonthlyBudgetCents) {
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_budget_reservations SET overage_resolved_at = ?
			WHERE workspace_id = ? AND overage_cents > 0 AND overage_resolved_at IS NULL
		`, stamp(now), workspaceID); err != nil {
			return Settings{}, err
		}
	}

	after.row = stored{
		provider: normalized.Provider, model: normalized.Model,
		ciphertext: ciphertext, keyVersion: keyVersion,
		workspaceMonthlyBudgetCents: normalized.WorkspaceMonthlyBudgetCents,
		userMonthlyBudgetCents:      normalized.UserMonthlyBudgetCents,
		userRequestsPerMinute:       normalized.UserRequestsPerMinute,
		workspaceRequestsPerMinute:  normalized.WorkspaceRequestsPerMinute,
		maxOutputTokens:             normalized.MaxOutputTokens,
		enabled:                     enabled, revision: nextRevision, updatedAt: now,
	}
	after.found = true
	cancelRuns := make([]int64, 0)
	if s.effects != nil {
		policyCancelRuns, reconcileErr := s.effects.ReconcilePolicyTx(ctx, tx, workspaceID, now)
		if reconcileErr != nil {
			return Settings{}, reconcileErr
		}
		cancelRuns = append(cancelRuns, policyCancelRuns...)
	}
	if privacyPolicyChanged && before.found {
		if err := s.invalidateWorkspaceProviderPrivacyTx(ctx, tx, workspaceID); err != nil {
			return Settings{}, err
		}
		privacyCancelRuns, reconcileErr := s.reconcileProviderPrivacyTx(ctx, tx, workspaceID, "", "", now)
		if reconcileErr != nil {
			return Settings{}, reconcileErr
		}
		cancelRuns = append(cancelRuns, privacyCancelRuns...)
	}
	autoMemberIDs := make([]int64, 0, len(after.autoMemberGrants))
	unrestrictedMemberIDs := make([]int64, 0, len(after.unrestrictedMemberGrants))
	for _, member := range members {
		if after.autoMemberGrants[member.userID] {
			autoMemberIDs = append(autoMemberIDs, int64(member.userID))
		}
		if after.unrestrictedMemberGrants[member.userID] {
			unrestrictedMemberIDs = append(unrestrictedMemberIDs, int64(member.userID))
		}
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "workspace_ai.updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "workspace", TargetKey: int64(workspaceID),
		Action: "workspace_ai.update", Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress,
		Metadata: metadata(map[string]any{
			"provider": normalized.Provider, "model": normalized.Model,
			"models":                      modelNames(after.models),
			"workspaceMonthlyBudgetCents": normalized.WorkspaceMonthlyBudgetCents,
			"userMonthlyBudgetCents":      normalized.UserMonthlyBudgetCents,
			"userRequestsPerMinute":       normalized.UserRequestsPerMinute,
			"workspaceRequestsPerMinute":  normalized.WorkspaceRequestsPerMinute,
			"maxOutputTokens":             normalized.MaxOutputTokens,
			"keyChanged":                  keyChanged, "replaced": before.found,
			"savedEnabled": enabled, "revision": nextRevision,
			"autoChanged": autoChanged, "autoRoleGrants": roleGrantList(after.autoRoleGrants),
			"autoMemberGrants":    autoMemberIDs,
			"unrestrictedChanged": unrestrictedChanged, "unrestrictedRoleGrants": roleGrantList(after.unrestrictedRoleGrants),
			"unrestrictedMemberGrants": unrestrictedMemberIDs,
		}),
		CreatedAt: now,
	}); err != nil {
		return Settings{}, err
	}
	if err := tx.Commit(); err != nil {
		return Settings{}, err
	}
	if s.effects != nil {
		s.effects.CancelRuns(ctx, workspaceID, cancelRuns)
	}
	accessMembers, err := s.memberAccess(ctx, s.db, workspaceID, after)
	if err != nil {
		return Settings{}, err
	}
	settings := s.settings(after, true)
	settings.Members = accessMembers
	return settings, nil
}

// Enable records the owner's saved preference only when the required
// configuration is present and readable. It never calls a provider and does not
// bypass the installation activation gate.
func (s *Service) Enable(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, revision int64, audit identity.AuditContext) (Settings, error) {
	if revision < 0 {
		return Settings{}, &InvalidError{Fields: map[string]string{"revision": "The revision is invalid."}}
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Settings{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeOwnerTx(ctx, tx, actor, workspaceID); err != nil {
		return Settings{}, err
	}
	state, err := s.loadState(ctx, tx, workspaceID)
	if err != nil {
		return Settings{}, err
	}
	if !state.found {
		return Settings{}, ErrIncomplete
	}
	if state.row.revision != revision {
		return Settings{}, ErrSettingsStale
	}
	if !s.complete(state.row, state.models) {
		return Settings{}, ErrIncomplete
	}
	if state.row.ciphertext == "" && len(state.row.connected) == 0 {
		return Settings{}, ErrUnavailable
	}
	if state.row.ciphertext != "" {
		if _, err := s.secrets.Open(state.row.keyVersion, state.row.ciphertext); err != nil {
			return Settings{}, ErrUnavailable
		}
	}
	if state.row.enabled {
		if err := tx.Commit(); err != nil {
			return Settings{}, err
		}
		members, err := s.memberAccess(ctx, s.db, workspaceID, state)
		if err != nil {
			return Settings{}, err
		}
		settings := s.settings(state, true)
		settings.Members = members
		return settings, nil
	}
	now := s.now().UTC()
	nextRevision := state.row.revision + 1
	result, err := s.exec(ctx, tx, `
		UPDATE workspace_ai_settings SET enabled = 1, revision = ?, updated_at = ?
		WHERE workspace_id = ? AND revision = ?
	`, nextRevision, stamp(now), workspaceID, state.row.revision)
	if err != nil {
		return Settings{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Settings{}, err
	}
	if affected != 1 {
		return Settings{}, ErrSettingsStale
	}
	state.row.enabled, state.row.revision, state.row.updatedAt = true, nextRevision, now
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "workspace_ai.preference_updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "workspace", TargetKey: int64(workspaceID),
		Action: "workspace_ai.enable", Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress,
		Metadata: metadata(map[string]any{
			"savedEnabled": true, "activationBlocked": !s.activationVerified, "revision": nextRevision,
		}),
		CreatedAt: now,
	}); err != nil {
		return Settings{}, err
	}
	if err := tx.Commit(); err != nil {
		return Settings{}, err
	}
	members, err := s.memberAccess(ctx, s.db, workspaceID, state)
	if err != nil {
		return Settings{}, err
	}
	settings := s.settings(state, true)
	settings.Members = members
	return settings, nil
}

// Disable clears the owner's saved preference without a deployment. It requires
// explicit confirmation from the caller and cancels active work and pending
// approvals in the same transaction.
func (s *Service) Disable(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, revision int64, confirmed bool, audit identity.AuditContext) (Settings, error) {
	if !confirmed {
		return Settings{}, ErrConfirmationRequired
	}
	if revision < 0 {
		return Settings{}, &InvalidError{Fields: map[string]string{"revision": "The revision is invalid."}}
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Settings{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeOwnerTx(ctx, tx, actor, workspaceID); err != nil {
		return Settings{}, err
	}
	state, err := s.loadState(ctx, tx, workspaceID)
	if err != nil {
		return Settings{}, err
	}
	if !state.found {
		if revision != 0 {
			return Settings{}, ErrSettingsStale
		}
		if err := tx.Commit(); err != nil {
			return Settings{}, err
		}
		settings := s.settings(state, false)
		settings.Members = []MemberAccess{}
		return settings, nil
	}
	if state.row.revision != revision {
		return Settings{}, ErrSettingsStale
	}
	if !state.row.enabled {
		if err := tx.Commit(); err != nil {
			return Settings{}, err
		}
		members, err := s.memberAccess(ctx, s.db, workspaceID, state)
		if err != nil {
			return Settings{}, err
		}
		settings := s.settings(state, true)
		settings.Members = members
		return settings, nil
	}
	now := s.now().UTC()
	nextRevision := state.row.revision + 1
	result, err := s.exec(ctx, tx, `
		UPDATE workspace_ai_settings SET enabled = 0, revision = ?, updated_at = ?
		WHERE workspace_id = ? AND revision = ?
	`, nextRevision, stamp(now), workspaceID, state.row.revision)
	if err != nil {
		return Settings{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Settings{}, err
	}
	if affected != 1 {
		return Settings{}, ErrSettingsStale
	}
	state.row.enabled, state.row.revision, state.row.updatedAt = false, nextRevision, now
	if s.onDisable != nil {
		if err := s.onDisable(ctx, tx, workspaceID, now); err != nil {
			return Settings{}, err
		}
	}
	var cancelRuns []int64
	if s.effects != nil {
		cancelRuns, err = s.effects.ReconcilePolicyTx(ctx, tx, workspaceID, now)
		if err != nil {
			return Settings{}, err
		}
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "workspace_ai.preference_updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "workspace", TargetKey: int64(workspaceID),
		Action: "workspace_ai.disable", Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress,
		Metadata: metadata(map[string]any{
			"confirmed": true, "savedEnabled": false, "revision": nextRevision,
		}),
		CreatedAt: now,
	}); err != nil {
		return Settings{}, err
	}
	if err := tx.Commit(); err != nil {
		return Settings{}, err
	}
	if s.effects != nil {
		s.effects.CancelRuns(ctx, workspaceID, cancelRuns)
	}
	members, err := s.memberAccess(ctx, s.db, workspaceID, state)
	if err != nil {
		return Settings{}, err
	}
	settings := s.settings(state, true)
	settings.Members = members
	return settings, nil
}

func (s *Service) authorizeOwnerTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID) error {
	current, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, identity.WorkspaceRead)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			return identity.ErrForbidden
		}
		return err
	}
	if current.Role != identity.Owner {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Service) nextState(before policyState, input SaveInput) policyState {
	after := policyState{
		row: before.row, found: before.found,
		models:                   append([]ModelOption(nil), before.models...),
		roleGrants:               cloneRoleGrants(before.roleGrants),
		memberGrants:             cloneMemberGrants(before.memberGrants),
		autoRoleGrants:           cloneRoleGrants(before.autoRoleGrants),
		autoMemberGrants:         cloneMemberGrants(before.autoMemberGrants),
		unrestrictedRoleGrants:   cloneRoleGrants(before.unrestrictedRoleGrants),
		unrestrictedMemberGrants: cloneMemberGrants(before.unrestrictedMemberGrants),
	}
	after.row.provider = input.Provider
	after.row.model = input.Model
	after.row.workspaceMonthlyBudgetCents = input.WorkspaceMonthlyBudgetCents
	after.row.userMonthlyBudgetCents = input.UserMonthlyBudgetCents
	after.row.userRequestsPerMinute = input.UserRequestsPerMinute
	after.row.workspaceRequestsPerMinute = input.WorkspaceRequestsPerMinute
	after.row.maxOutputTokens = input.MaxOutputTokens
	if input.Models != nil {
		after.models = modelOptionsFromInput(input.Models, input.Provider)
	} else if len(before.models) > 0 && input.Model == before.row.model && input.Provider == before.row.provider {
		// Settings-only saves preserve catalog-managed models when the default is unchanged.
	} else if len(before.models) > 0 || input.Model != "" {
		after.models = normalizedModels(input)
	}
	if input.RoleGrants != nil {
		after.roleGrants = make(map[identity.Role]bool)
		for _, grant := range input.RoleGrants {
			after.roleGrants[grant.Role] = grant.Granted
		}
	}
	if input.MemberGrants != nil {
		after.memberGrants = make(map[identity.UserID]bool, len(input.MemberGrants))
		for _, id := range input.MemberGrants {
			after.memberGrants[identity.UserID(id)] = true
		}
	}
	if input.AutoRoleGrants != nil {
		after.autoRoleGrants = make(map[identity.Role]bool)
		for _, grant := range input.AutoRoleGrants {
			after.autoRoleGrants[grant.Role] = grant.Granted
		}
	}
	if input.AutoMemberGrants != nil {
		after.autoMemberGrants = make(map[identity.UserID]bool, len(input.AutoMemberGrants))
		for _, id := range input.AutoMemberGrants {
			after.autoMemberGrants[identity.UserID(id)] = true
		}
	}
	if input.UnrestrictedRoleGrants != nil {
		after.unrestrictedRoleGrants = make(map[identity.Role]bool)
		for _, grant := range input.UnrestrictedRoleGrants {
			after.unrestrictedRoleGrants[grant.Role] = grant.Granted
		}
	}
	if input.UnrestrictedMemberGrants != nil {
		after.unrestrictedMemberGrants = make(map[identity.UserID]bool, len(input.UnrestrictedMemberGrants))
		for _, id := range input.UnrestrictedMemberGrants {
			after.unrestrictedMemberGrants[identity.UserID(id)] = true
		}
	}
	return after
}

func providerFor(option ModelOption, fallback string) string {
	if option.Provider != "" {
		return option.Provider
	}
	if fallback != "" {
		return fallback
	}
	return ProviderOpenAI
}

func (s *Service) ensureCatalogModelsTx(ctx context.Context, tx *sql.Tx, models []ModelOption, now time.Time) error {
	if len(models) == 0 {
		return nil
	}
	var snapshotID sql.NullInt64
	_ = s.queryRow(ctx, tx, `SELECT COALESCE(pinned_snapshot_id, current_snapshot_id) FROM ai_catalog_state WHERE id = 1`).Scan(&snapshotID)
	if !snapshotID.Valid {
		if _, err := s.exec(ctx, tx, `INSERT INTO ai_catalog_state (id, updated_at) VALUES (1, ?) ON CONFLICT (id) DO NOTHING`, stamp(now)); err != nil {
			return err
		}
		var newID int64
		if err := s.queryRow(ctx, tx, `INSERT INTO ai_catalog_snapshots (version, sources, status, error, model_count, fetched_at, created_at) VALUES (?, '{}', 'ready', '', ?, ?, ?) RETURNING id`, "workspace-settings-"+stamp(now), len(models), stamp(now), stamp(now)).Scan(&newID); err != nil {
			return err
		}
		snapshotID = sql.NullInt64{Int64: newID, Valid: true}
		if _, err := s.exec(ctx, tx, `UPDATE ai_catalog_state SET current_snapshot_id = ?, last_synced_at = ?, updated_at = ? WHERE id = 1`, newID, stamp(now), stamp(now)); err != nil {
			return err
		}
	}
	for _, option := range models {
		levels, err := json.Marshal(option.ReasoningLevels)
		if err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `
			INSERT INTO ai_catalog_models (
				snapshot_id, provider, model, display_name, lifecycle, context_limit, max_output_tokens,
				tools, vision, streaming, structured_output, reasoning_levels,
				input_price_micros_per_million, cached_input_price_micros_per_million,
				cache_write_price_micros_per_million, output_price_micros_per_million,
				price_tiers, benchmarks, metadata, provenance, checked_at
			) VALUES (?, ?, ?, ?, 'active', ?, 0, ?, ?, ?, ?, ?, ?, 0, 0, ?, '[]', '{}', '{}', '{}', ?)
			ON CONFLICT (snapshot_id, provider, model) DO NOTHING
		`, snapshotID.Int64, providerFor(option, ProviderOpenAI), option.Model, option.DisplayName,
			option.MaxInputTokens, boolInt(option.Tools), boolInt(option.Vision), boolInt(option.Streaming), boolInt(option.StructuredOutput),
			string(levels), option.InputPriceMicrosPerMillion, option.OutputPriceMicrosPerMillion, stamp(now)); err != nil {
			return err
		}
	}
	return nil
}

func normalizedModels(input SaveInput) []ModelOption {
	if input.Models != nil {
		models := make([]ModelOption, 0, len(input.Models))
		for _, option := range input.Models {
			models = append(models, modelOptionFromInput(option, input.Provider))
		}
		return models
	}
	if input.Model == "" {
		return []ModelOption{}
	}
	option := ModelOption{Provider: input.Provider, Model: input.Model, DisplayName: input.Model, ReasoningLevels: normalizeReasoning(input.ReasoningLevels), Enabled: true, Verified: true, Source: "manual"}
	return []ModelOption{option}
}

func modelOptionsFromInput(models []ModelInput, defaultProvider string) []ModelOption {
	result := make([]ModelOption, 0, len(models))
	for _, option := range models {
		result = append(result, modelOptionFromInput(option, defaultProvider))
	}
	return result
}

func modelOptionFromInput(option ModelInput, defaultProvider string) ModelOption {
	provider := strings.TrimSpace(option.Provider)
	if provider == "" {
		provider = defaultProvider
	}
	if provider == "" {
		provider = ProviderOpenAI
	}
	displayName := strings.TrimSpace(option.DisplayName)
	if displayName == "" {
		displayName = option.Model
	}
	source := strings.TrimSpace(option.Source)
	if source == "" {
		source = "manual"
	}
	return ModelOption{
		Provider: provider, Model: option.Model, DisplayName: displayName,
		ReasoningLevels:             append([]string(nil), option.ReasoningLevels...),
		MaxInputTokens:              option.MaxInputTokens,
		InputPriceMicrosPerMillion:  option.InputPriceMicrosPerMillion,
		OutputPriceMicrosPerMillion: option.OutputPriceMicrosPerMillion,
		Tools:                       option.Tools, Vision: option.Vision, Streaming: option.Streaming, StructuredOutput: option.StructuredOutput,
		Source: source, Verified: option.Verified, Enabled: true,
	}
}

func (s *Service) storePolicyTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, before policyState, input SaveInput, now time.Time) error {
	// Model membership references catalog rows only; no traits are copied into
	// the workspace table. Legacy settings model payloads still update the
	// thin allowlist while direct model UI operations use the service methods.
	if input.Models != nil || (input.Model != "" && len(before.models) == 0) {
		models := normalizedModels(input)
		if err := s.ensureCatalogModelsTx(ctx, tx, models, now); err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `DELETE FROM ai_workspace_models WHERE workspace_id = ?`, workspaceID); err != nil {
			return err
		}
		for _, option := range models {
			isDefault := providerFor(option, input.Provider) == input.Provider && option.Model == input.Model
			if _, err := s.exec(ctx, tx, `
				INSERT INTO ai_workspace_models (workspace_id, provider, model, enabled, is_default, created_at, updated_at)
				VALUES (?, ?, ?, 1, ?, ?, ?)
			`, workspaceID, providerFor(option, input.Provider), option.Model, boolInt(isDefault), stamp(now), stamp(now)); err != nil {
				return err
			}
		}
	}
	if input.RoleGrants != nil {
		if _, err := s.exec(ctx, tx, `DELETE FROM ai_role_grants WHERE workspace_id = ?`, workspaceID); err != nil {
			return err
		}
		for _, grant := range input.RoleGrants {
			if !grant.Granted {
				continue
			}
			if _, err := s.exec(ctx, tx, `
				INSERT INTO ai_role_grants (workspace_id, role, granted) VALUES (?, ?, 1)
			`, workspaceID, string(grant.Role)); err != nil {
				return err
			}
		}
	}
	if input.MemberGrants != nil {
		if _, err := s.exec(ctx, tx, `DELETE FROM ai_member_grants WHERE workspace_id = ?`, workspaceID); err != nil {
			return err
		}
		for _, userID := range input.MemberGrants {
			if _, err := s.exec(ctx, tx, `
				INSERT INTO ai_member_grants (workspace_id, user_id, created_at) VALUES (?, ?, ?)
			`, workspaceID, userID, stamp(now)); err != nil {
				return err
			}
		}
	}
	if input.AutoRoleGrants != nil {
		if _, err := s.exec(ctx, tx, `DELETE FROM ai_auto_role_grants WHERE workspace_id = ?`, workspaceID); err != nil {
			return err
		}
		for _, grant := range input.AutoRoleGrants {
			if !grant.Granted {
				continue
			}
			if _, err := s.exec(ctx, tx, `
				INSERT INTO ai_auto_role_grants (workspace_id, role, granted) VALUES (?, ?, 1)
			`, workspaceID, string(grant.Role)); err != nil {
				return err
			}
		}
	}
	if input.AutoMemberGrants != nil {
		if _, err := s.exec(ctx, tx, `DELETE FROM ai_auto_member_grants WHERE workspace_id = ?`, workspaceID); err != nil {
			return err
		}
		for _, userID := range input.AutoMemberGrants {
			if _, err := s.exec(ctx, tx, `
				INSERT INTO ai_auto_member_grants (workspace_id, user_id, created_at) VALUES (?, ?, ?)
			`, workspaceID, userID, stamp(now)); err != nil {
				return err
			}
		}
	}
	if input.UnrestrictedRoleGrants != nil {
		if _, err := s.exec(ctx, tx, `DELETE FROM ai_unrestricted_role_grants WHERE workspace_id = ?`, workspaceID); err != nil {
			return err
		}
		for _, grant := range input.UnrestrictedRoleGrants {
			if !grant.Granted {
				continue
			}
			if _, err := s.exec(ctx, tx, `
				INSERT INTO ai_unrestricted_role_grants (workspace_id, role, granted) VALUES (?, ?, 1)
			`, workspaceID, string(grant.Role)); err != nil {
				return err
			}
		}
	}
	if input.UnrestrictedMemberGrants != nil {
		if _, err := s.exec(ctx, tx, `DELETE FROM ai_unrestricted_member_grants WHERE workspace_id = ?`, workspaceID); err != nil {
			return err
		}
		for _, userID := range input.UnrestrictedMemberGrants {
			if _, err := s.exec(ctx, tx, `
				INSERT INTO ai_unrestricted_member_grants (workspace_id, user_id, created_at) VALUES (?, ?, ?)
			`, workspaceID, userID, stamp(now)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) validateMemberGrants(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userIDs []int64) error {
	return s.validateMemberIDs(ctx, tx, workspaceID, userIDs, "memberGrants", "Only current workspace members can receive AI access.")
}

func (s *Service) validateAutoMemberGrants(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userIDs []int64) error {
	return s.validateMemberIDs(ctx, tx, workspaceID, userIDs, "autoMemberGrants", "Only current workspace members can receive Auto mode.")
}

func (s *Service) validateUnrestrictedMemberGrants(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userIDs []int64) error {
	return s.validateMemberIDs(ctx, tx, workspaceID, userIDs, "unrestrictedMemberGrants", "Only current workspace members can receive Unrestricted mode.")
}

// validateUnrestrictedGrants rejects a newly granted Unrestricted entry unless
// the same member or role already has an effective Auto grant. Existing grants
// may remain stored when Auto is later revoked; they are simply ineffective.
func (s *Service) validateUnrestrictedGrants(before, after policyState, members []memberRow) error {
	for role, granted := range after.unrestrictedRoleGrants {
		if granted && !before.unrestrictedRoleGrants[role] && !after.autoRoleGrants[role] {
			return &InvalidError{Fields: map[string]string{"unrestrictedRoleGrants": "Grant Auto mode before Unrestricted mode."}}
		}
	}
	for _, member := range members {
		access := decision(member.role, after.roleGrants[member.role], after.memberGrants[member.userID])
		auto := autoDecision(member.role, access, after.autoRoleGrants[member.role], after.autoMemberGrants[member.userID])
		roleGranted := after.unrestrictedRoleGrants[member.role]
		memberGranted := after.unrestrictedMemberGrants[member.userID]
		newRole := roleGranted && !before.unrestrictedRoleGrants[member.role]
		newMember := memberGranted && !before.unrestrictedMemberGrants[member.userID]
		if !auto.Allowed && (newRole || newMember) {
			field := "unrestrictedMemberGrants"
			if newRole && !newMember {
				field = "unrestrictedRoleGrants"
			}
			return &InvalidError{Fields: map[string]string{field: "Grant Auto mode before Unrestricted mode."}}
		}
	}
	return nil
}

func (s *Service) validateMemberIDs(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userIDs []int64, field, message string) error {
	if userIDs == nil {
		return nil
	}
	seen := make(map[int64]bool, len(userIDs))
	for _, userID := range userIDs {
		if userID <= 0 || seen[userID] {
			return &InvalidError{Fields: map[string]string{field: "Select current workspace members without duplicates."}}
		}
		seen[userID] = true
		var found int64
		err := s.queryRow(ctx, tx, `SELECT user_id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspaceID, userID).Scan(&found)
		if errors.Is(err, sql.ErrNoRows) {
			return &InvalidError{Fields: map[string]string{field: message}}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

type memberRow struct {
	userID      identity.UserID
	email       string
	displayName string
	role        identity.Role
}

func (s *Service) listMembers(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID) ([]memberRow, error) {
	rows, err := queryer.QueryContext(ctx, s.bind(`
		SELECT m.user_id, u.email, u.display_name, m.role
		FROM workspace_members m
		JOIN users u ON u.id = m.user_id
		WHERE m.workspace_id = ?
		ORDER BY u.email, m.user_id
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := make([]memberRow, 0)
	for rows.Next() {
		var member memberRow
		if err := rows.Scan(&member.userID, &member.email, &member.displayName, &member.role); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}

func (s *Service) confirmAccessRevocation(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, before, after policyState, confirmed bool) error {
	if !before.found {
		return nil
	}
	if confirmed {
		return nil
	}
	members, err := s.listMembers(ctx, tx, workspaceID)
	if err != nil {
		return err
	}
	for _, member := range members {
		if member.role == identity.Owner {
			continue
		}
		was := decision(member.role, before.roleGrants[member.role], before.memberGrants[member.userID]).Allowed
		now := decision(member.role, after.roleGrants[member.role], after.memberGrants[member.userID]).Allowed
		if was && !now {
			return ErrRevocationConfirmation
		}
	}
	return nil
}

func (s *Service) memberAccess(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID, state policyState) ([]MemberAccess, error) {
	members, err := s.listMembers(ctx, queryer, workspaceID)
	if err != nil {
		return nil, err
	}
	result := make([]MemberAccess, 0, len(members))
	for _, member := range members {
		access := decision(member.role, state.roleGrants[member.role], state.memberGrants[member.userID])
		explicit := state.memberGrants[member.userID]
		auto := autoDecision(member.role, access, state.autoRoleGrants[member.role], state.autoMemberGrants[member.userID])
		unrestricted := UnrestrictedDecision{Allowed: false, Source: AccessSourceNone}
		if auto.Allowed {
			unrestricted = unrestrictedDecision(state.unrestrictedRoleGrants[member.role], state.unrestrictedMemberGrants[member.userID])
		}
		result = append(result, MemberAccess{
			UserID: int64(member.userID), Email: member.email, DisplayName: member.displayName,
			Role: member.role, ExplicitGrant: explicit, Effective: access.Allowed, Source: access.Source,
			ExplicitAutoGrant: state.autoMemberGrants[member.userID], AutoEffective: auto.Allowed, AutoSource: auto.Source,
			ExplicitUnrestrictedGrant: state.unrestrictedMemberGrants[member.userID], UnrestrictedEffective: unrestricted.Allowed, UnrestrictedSource: unrestricted.Source,
		})
	}
	return result, nil
}

func (s *Service) settings(state policyState, found bool) Settings {
	settings := Settings{ActivationGateOpen: s.activationVerified}
	settings.RoleGrants = roleGrantList(state.roleGrants)
	settings.AutoRoleGrants = roleGrantList(state.autoRoleGrants)
	settings.UnrestrictedRoleGrants = roleGrantList(state.unrestrictedRoleGrants)
	if !found {
		settings.Status = StatusDisabled
		settings.Models = []ModelOption{}
		settings.Members = []MemberAccess{}
		settings.WorkspaceMonthlyBudgetCents = DefaultWorkspaceMonthlyBudgetCents
		settings.UserMonthlyBudgetCents = DefaultUserMonthlyBudgetCents
		settings.UserRequestsPerMinute = DefaultUserRequestsPerMinute
		settings.WorkspaceRequestsPerMinute = DefaultWorkspaceRequestsPerMinute
		settings.MaxOutputTokens = DefaultMaxOutputTokens
		return settings
	}
	settings.Configured = true
	settings.Provider = state.row.provider
	settings.Model = state.row.model
	settings.Models = append([]ModelOption(nil), state.models...)
	if settings.Models == nil {
		settings.Models = []ModelOption{}
	}
	settings.APIKeySet = state.row.ciphertext != "" || len(state.row.connected) > 0
	settings.WorkspaceMonthlyBudgetCents = state.row.workspaceMonthlyBudgetCents
	settings.UserMonthlyBudgetCents = state.row.userMonthlyBudgetCents
	settings.UserRequestsPerMinute = state.row.userRequestsPerMinute
	settings.WorkspaceRequestsPerMinute = state.row.workspaceRequestsPerMinute
	settings.MaxOutputTokens = state.row.maxOutputTokens
	settings.SavedEnabled = state.row.enabled
	settings.Revision = state.row.revision
	settings.Status = s.statusFor(state)
	return settings
}

func (s *Service) statusFor(state policyState) Status {
	if !state.found {
		return StatusDisabled
	}
	readable := true
	if state.row.ciphertext != "" {
		if _, err := s.secrets.Open(state.row.keyVersion, state.row.ciphertext); err != nil {
			readable = false
		}
	}
	if state.row.connectionUnreadable {
		readable = false
	}
	switch {
	case (state.row.ciphertext != "" || state.row.connectionUnreadable) && !readable:
		return StatusUnavailable
	case !s.complete(state.row, state.models):
		return StatusConfigurationIncomplete
	case !state.row.enabled:
		return StatusReady
	case !s.activationVerified:
		return StatusActivationBlocked
	default:
		return StatusEnabled
	}
}

func (s *Service) complete(row stored, models []ModelOption) bool {
	if strings.TrimSpace(row.model) == "" || row.workspaceMonthlyBudgetCents <= 0 || row.userMonthlyBudgetCents <= 0 {
		return false
	}
	for _, option := range models {
		if option.Model != row.model {
			continue
		}
		if row.ciphertext != "" {
			return true
		}
		provider := option.Provider
		if provider == "" {
			provider = row.provider
		}
		return row.connected[provider]
	}
	return false
}

func (s *Service) providerConfig(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID, provider string) (aiproviders.Config, bool, error) {
	var encrypted string
	var version int
	err := s.queryRow(ctx, queryer, `
		SELECT config_encrypted, secret_key_version FROM ai_provider_connections
		WHERE workspace_id = ? AND provider = ? ORDER BY id LIMIT 1
	`, workspaceID, provider).Scan(&encrypted, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return aiproviders.Config{}, false, nil
	}
	if err != nil {
		return aiproviders.Config{}, false, err
	}
	plain, err := s.secrets.Open(version, encrypted)
	if err != nil {
		return aiproviders.Config{}, false, ErrUnavailable
	}
	var cfg aiproviders.Config
	if err := json.Unmarshal([]byte(plain), &cfg); err != nil {
		return aiproviders.Config{}, false, ErrUnavailable
	}
	return cfg, true, nil
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *Service) loadState(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID) (policyState, error) {
	row, found, err := s.loadFrom(ctx, queryer, workspaceID)
	if err != nil {
		return policyState{}, err
	}
	state := policyState{
		row: row, found: found,
		models:                   []ModelOption{},
		roleGrants:               map[identity.Role]bool{},
		memberGrants:             map[identity.UserID]bool{},
		autoRoleGrants:           map[identity.Role]bool{},
		autoMemberGrants:         map[identity.UserID]bool{},
		unrestrictedRoleGrants:   map[identity.Role]bool{},
		unrestrictedMemberGrants: map[identity.UserID]bool{},
	}
	if !found {
		return state, nil
	}
	models, err := s.loadModels(ctx, queryer, workspaceID)
	if err != nil {
		return policyState{}, err
	}
	state.models = models
	roleGrants, err := s.loadRoleGrants(ctx, queryer, workspaceID)
	if err != nil {
		return policyState{}, err
	}
	state.roleGrants = roleGrants
	memberGrants, err := s.loadMemberGrants(ctx, queryer, workspaceID)
	if err != nil {
		return policyState{}, err
	}
	state.memberGrants = memberGrants
	autoRoleGrants, err := s.loadAutoRoleGrants(ctx, queryer, workspaceID)
	if err != nil {
		return policyState{}, err
	}
	state.autoRoleGrants = autoRoleGrants
	autoMemberGrants, err := s.loadAutoMemberGrants(ctx, queryer, workspaceID)
	if err != nil {
		return policyState{}, err
	}
	state.autoMemberGrants = autoMemberGrants
	unrestrictedRoleGrants, err := s.loadUnrestrictedRoleGrants(ctx, queryer, workspaceID)
	if err != nil {
		return policyState{}, err
	}
	state.unrestrictedRoleGrants = unrestrictedRoleGrants
	unrestrictedMemberGrants, err := s.loadUnrestrictedMemberGrants(ctx, queryer, workspaceID)
	if err != nil {
		return policyState{}, err
	}
	state.unrestrictedMemberGrants = unrestrictedMemberGrants
	return state, nil
}

func (s *Service) loadModels(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID) ([]ModelOption, error) {
	rows, err := queryer.QueryContext(ctx, s.bind(`
		SELECT wm.provider, wm.model, cm.display_name, cm.reasoning_levels, cm.context_limit,
			cm.input_price_micros_per_million, cm.output_price_micros_per_million,
			cm.tools, cm.vision, cm.streaming, cm.structured_output, 'catalog', 1, wm.enabled
		FROM ai_workspace_models wm
		JOIN ai_catalog_state st ON st.id = 1
		JOIN ai_catalog_models cm ON cm.snapshot_id = COALESCE(st.pinned_snapshot_id, st.current_snapshot_id)
			AND cm.provider = wm.provider AND cm.model = wm.model
		WHERE wm.workspace_id = ? AND wm.enabled = 1
			AND (NOT EXISTS (SELECT 1 FROM ai_provider_connections any_pc WHERE any_pc.workspace_id = wm.workspace_id)
				OR EXISTS (SELECT 1 FROM ai_provider_connections pc WHERE pc.workspace_id = wm.workspace_id AND pc.provider = wm.provider AND pc.status IN ('valid', 'limited', 'configured')))
		ORDER BY wm.created_at, wm.provider, wm.model
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	models := make([]ModelOption, 0)
	for rows.Next() {
		var model ModelOption
		var levelsJSON string
		var tools, vision, streaming, structured, verified, enabled int
		if err := rows.Scan(&model.Provider, &model.Model, &model.DisplayName, &levelsJSON, &model.MaxInputTokens,
			&model.InputPriceMicrosPerMillion, &model.OutputPriceMicrosPerMillion,
			&tools, &vision, &streaming, &structured, &model.Source, &verified, &enabled); err != nil {
			return nil, err
		}
		if model.Provider == "" {
			model.Provider = ProviderOpenAI
		}
		if model.DisplayName == "" {
			model.DisplayName = model.Model
		}
		model.Tools, model.Vision, model.Streaming, model.StructuredOutput = tools != 0, vision != 0, streaming != 0, structured != 0
		model.Verified, model.Enabled = verified != 0, enabled != 0
		var levels []string
		if err := json.Unmarshal([]byte(levelsJSON), &levels); err != nil {
			levels = []string{}
		}
		if levels == nil {
			levels = []string{}
		}
		model.ReasoningLevels = levels
		models = append(models, model)
	}
	return models, rows.Err()
}

func (s *Service) loadRoleGrants(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID) (map[identity.Role]bool, error) {
	rows, err := queryer.QueryContext(ctx, s.bind(`SELECT role, granted FROM ai_role_grants WHERE workspace_id = ?`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := map[identity.Role]bool{}
	for rows.Next() {
		var role string
		var granted int
		if err := rows.Scan(&role, &granted); err != nil {
			return nil, err
		}
		grants[identity.Role(role)] = granted != 0
	}
	return grants, rows.Err()
}

func (s *Service) loadMemberGrants(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID) (map[identity.UserID]bool, error) {
	rows, err := queryer.QueryContext(ctx, s.bind(`SELECT user_id FROM ai_member_grants WHERE workspace_id = ?`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := map[identity.UserID]bool{}
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			return nil, err
		}
		grants[identity.UserID(userID)] = true
	}
	return grants, rows.Err()
}

func (s *Service) loadAutoRoleGrants(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID) (map[identity.Role]bool, error) {
	rows, err := queryer.QueryContext(ctx, s.bind(`SELECT role, granted FROM ai_auto_role_grants WHERE workspace_id = ?`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := map[identity.Role]bool{}
	for rows.Next() {
		var role string
		var granted int
		if err := rows.Scan(&role, &granted); err != nil {
			return nil, err
		}
		grants[identity.Role(role)] = granted != 0
	}
	return grants, rows.Err()
}

func (s *Service) loadAutoMemberGrants(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID) (map[identity.UserID]bool, error) {
	rows, err := queryer.QueryContext(ctx, s.bind(`SELECT user_id FROM ai_auto_member_grants WHERE workspace_id = ?`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := map[identity.UserID]bool{}
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			return nil, err
		}
		grants[identity.UserID(userID)] = true
	}
	return grants, rows.Err()
}

func (s *Service) loadUnrestrictedRoleGrants(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID) (map[identity.Role]bool, error) {
	rows, err := queryer.QueryContext(ctx, s.bind(`SELECT role, granted FROM ai_unrestricted_role_grants WHERE workspace_id = ?`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := map[identity.Role]bool{}
	for rows.Next() {
		var role string
		var granted int
		if err := rows.Scan(&role, &granted); err != nil {
			return nil, err
		}
		grants[identity.Role(role)] = granted != 0
	}
	return grants, rows.Err()
}

func (s *Service) loadUnrestrictedMemberGrants(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID) (map[identity.UserID]bool, error) {
	rows, err := queryer.QueryContext(ctx, s.bind(`SELECT user_id FROM ai_unrestricted_member_grants WHERE workspace_id = ?`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := map[identity.UserID]bool{}
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			return nil, err
		}
		grants[identity.UserID(userID)] = true
	}
	return grants, rows.Err()
}

func (s *Service) loadFrom(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID) (stored, bool, error) {
	var row stored
	var enabled int
	var updated string
	err := s.queryRow(ctx, queryer, `
		SELECT provider, model, encrypted_api_key, secret_key_version,
			workspace_monthly_budget_cents, user_monthly_budget_cents,
			user_requests_per_minute, workspace_requests_per_minute, max_output_tokens,
			enabled, revision, updated_at
		FROM workspace_ai_settings WHERE workspace_id = ?
	`, workspaceID).Scan(&row.provider, &row.model, &row.ciphertext, &row.keyVersion,
		&row.workspaceMonthlyBudgetCents, &row.userMonthlyBudgetCents,
		&row.userRequestsPerMinute, &row.workspaceRequestsPerMinute, &row.maxOutputTokens,
		&enabled, &row.revision, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return stored{}, false, nil
	}
	if err != nil {
		return stored{}, false, err
	}
	row.enabled = enabled != 0
	row.updatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	row.connected = map[string]bool{}
	rows, err := queryer.QueryContext(ctx, s.bind(`SELECT provider, config_encrypted, secret_key_version FROM ai_provider_connections WHERE workspace_id = ?`), workspaceID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var provider, encrypted string
			var version int
			if scanErr := rows.Scan(&provider, &encrypted, &version); scanErr != nil {
				continue
			}
			if _, openErr := s.secrets.Open(version, encrypted); openErr != nil {
				row.connectionUnreadable = true
				continue
			}
			row.connected[provider] = true
		}
	}
	return row, true, nil
}

func normalizeSave(input SaveInput) (SaveInput, error) {
	fields := make(map[string]string)
	input.Provider = strings.TrimSpace(input.Provider)
	if input.Provider == "" {
		input.Provider = ProviderOpenAI
	}
	if !validProvider(input.Provider) {
		fields["provider"] = "Choose a supported AI provider."
	}
	input.Model = strings.TrimSpace(input.Model)
	if !validModel(input.Model, input.Model != "") {
		fields["model"] = "Enter a model identifier with 100 characters or fewer and no spaces."
	}
	if input.Models != nil {
		if len(input.Models) > maxModels {
			fields["models"] = "Add at most 50 approved models."
		}
		seen := make(map[string]bool, len(input.Models))
		normalized := make([]ModelInput, 0, len(input.Models))
		for _, option := range input.Models {
			option.Model = strings.TrimSpace(option.Model)
			if option.Provider == "" {
				option.Provider = input.Provider
			}
			if !validProvider(option.Provider) || !validModel(option.Model, true) || seen[option.Provider+"\x00"+option.Model] {
				fields["models"] = "Add unique model identifiers with 100 characters or fewer and no spaces."
				continue
			}
			seen[option.Provider+"\x00"+option.Model] = true
			if option.DisplayName == "" {
				option.DisplayName = option.Model
			}
			levels, ok := normalizeReasoningStrict(option.ReasoningLevels)
			if !ok {
				fields["models"] = "Choose only supported reasoning levels: low, medium, or high."
				continue
			}
			option.ReasoningLevels = levels
			if !validModelBilling(option) {
				fields["models"] = "Enter a positive input token limit and positive input and output prices per million tokens, or leave all three at 0 until the model is verified."
				continue
			}
			normalized = append(normalized, option)
		}
		input.Models = normalized
		if input.Model == "" && len(normalized) > 0 {
			fields["model"] = "Choose a workspace default model from the allowlist."
		}
		if input.Model != "" && !seen[input.Provider+"\x00"+input.Model] {
			fields["model"] = "The workspace default model must be on the allowlist."
		}
	}
	if input.WorkspaceMonthlyBudgetCents == 0 {
		input.WorkspaceMonthlyBudgetCents = DefaultWorkspaceMonthlyBudgetCents
	}
	if input.UserMonthlyBudgetCents == 0 {
		input.UserMonthlyBudgetCents = DefaultUserMonthlyBudgetCents
	}
	if input.WorkspaceMonthlyBudgetCents < 0 || input.WorkspaceMonthlyBudgetCents > maxBudgetCents {
		fields["workspaceMonthlyBudgetCents"] = "Enter a workspace budget between 0 and 1000000 USD."
	}
	if input.UserMonthlyBudgetCents < 0 || input.UserMonthlyBudgetCents > maxBudgetCents {
		fields["userMonthlyBudgetCents"] = "Enter a user budget between 0 and 1000000 USD."
	}
	if input.UserRequestsPerMinute == 0 {
		input.UserRequestsPerMinute = DefaultUserRequestsPerMinute
	}
	if input.WorkspaceRequestsPerMinute == 0 {
		input.WorkspaceRequestsPerMinute = DefaultWorkspaceRequestsPerMinute
	}
	if input.MaxOutputTokens == 0 {
		input.MaxOutputTokens = DefaultMaxOutputTokens
	}
	if input.UserRequestsPerMinute < 1 || input.UserRequestsPerMinute > DefaultUserRequestsPerMinute {
		fields["userRequestsPerMinute"] = "Enter a per-user request limit between 1 and 20 per minute."
	}
	if input.WorkspaceRequestsPerMinute < 1 || input.WorkspaceRequestsPerMinute > DefaultWorkspaceRequestsPerMinute {
		fields["workspaceRequestsPerMinute"] = "Enter a workspace request limit between 1 and 100 per minute."
	}
	if input.MaxOutputTokens < 1 || input.MaxOutputTokens > DefaultMaxOutputTokens {
		fields["maxOutputTokens"] = "Enter a maximum output between 1 and 4096 tokens per request."
	}
	if input.Revision < 0 {
		fields["revision"] = "The revision is invalid."
	}
	if strings.TrimSpace(input.APIKey) == "" {
		input.APIKey = ""
	} else if len(input.APIKey) > maxAPIKeyLength || strings.ContainsFunc(input.APIKey, func(r rune) bool {
		return r < 0x20 || r == 0x7f
	}) {
		fields["apiKey"] = "Enter a valid provider API key of 1024 characters or fewer."
	}
	if input.RoleGrants != nil {
		seen := make(map[identity.Role]bool, len(input.RoleGrants))
		normalized := make([]RoleGrantInput, 0, len(input.RoleGrants))
		for _, grant := range input.RoleGrants {
			if grant.Role != identity.Admin && grant.Role != identity.Member && grant.Role != identity.Viewer || seen[grant.Role] {
				fields["roleGrants"] = "Choose Admin, Member, or Viewer once each."
				continue
			}
			seen[grant.Role] = true
			normalized = append(normalized, grant)
		}
		input.RoleGrants = normalized
	}
	if input.MemberGrants != nil {
		seen := make(map[int64]bool, len(input.MemberGrants))
		normalized := make([]int64, 0, len(input.MemberGrants))
		for _, id := range input.MemberGrants {
			if id <= 0 || seen[id] {
				fields["memberGrants"] = "Select current workspace members without duplicates."
				continue
			}
			seen[id] = true
			normalized = append(normalized, id)
		}
		input.MemberGrants = normalized
	}
	if input.AutoRoleGrants != nil {
		seen := make(map[identity.Role]bool, len(input.AutoRoleGrants))
		normalized := make([]RoleGrantInput, 0, len(input.AutoRoleGrants))
		for _, grant := range input.AutoRoleGrants {
			if grant.Role != identity.Admin && grant.Role != identity.Member && grant.Role != identity.Viewer || seen[grant.Role] {
				fields["autoRoleGrants"] = "Choose Admin, Member, or Viewer once each."
				continue
			}
			seen[grant.Role] = true
			normalized = append(normalized, grant)
		}
		input.AutoRoleGrants = normalized
	}
	if input.AutoMemberGrants != nil {
		seen := make(map[int64]bool, len(input.AutoMemberGrants))
		normalized := make([]int64, 0, len(input.AutoMemberGrants))
		for _, id := range input.AutoMemberGrants {
			if id <= 0 || seen[id] {
				fields["autoMemberGrants"] = "Select current workspace members without duplicates."
				continue
			}
			seen[id] = true
			normalized = append(normalized, id)
		}
		input.AutoMemberGrants = normalized
	}
	if input.UnrestrictedRoleGrants != nil {
		seen := make(map[identity.Role]bool, len(input.UnrestrictedRoleGrants))
		normalized := make([]RoleGrantInput, 0, len(input.UnrestrictedRoleGrants))
		for _, grant := range input.UnrestrictedRoleGrants {
			if grant.Role != identity.Admin && grant.Role != identity.Member && grant.Role != identity.Viewer || seen[grant.Role] {
				fields["unrestrictedRoleGrants"] = "Choose Admin, Member, or Viewer once each."
				continue
			}
			seen[grant.Role] = true
			normalized = append(normalized, grant)
		}
		input.UnrestrictedRoleGrants = normalized
	}
	if input.UnrestrictedMemberGrants != nil {
		seen := make(map[int64]bool, len(input.UnrestrictedMemberGrants))
		normalized := make([]int64, 0, len(input.UnrestrictedMemberGrants))
		for _, id := range input.UnrestrictedMemberGrants {
			if id <= 0 || seen[id] {
				fields["unrestrictedMemberGrants"] = "Select current workspace members without duplicates."
				continue
			}
			seen[id] = true
			normalized = append(normalized, id)
		}
		input.UnrestrictedMemberGrants = normalized
	}
	if len(fields) > 0 {
		return SaveInput{}, &InvalidError{Fields: fields}
	}
	return input, nil
}

func validModelBilling(option ModelInput) bool {
	if option.MaxInputTokens == 0 && option.InputPriceMicrosPerMillion == 0 && option.OutputPriceMicrosPerMillion == 0 {
		return true
	}
	if option.MaxInputTokens < 1 || option.MaxInputTokens > maxInputTokens {
		return false
	}
	if option.InputPriceMicrosPerMillion < 1 || option.InputPriceMicrosPerMillion > maxPriceMicrosPerMillion {
		return false
	}
	if option.OutputPriceMicrosPerMillion < 1 || option.OutputPriceMicrosPerMillion > maxPriceMicrosPerMillion {
		return false
	}
	return true
}

func validProvider(provider string) bool {
	for _, definition := range aiproviders.Definitions() {
		if definition.Provider == provider {
			return true
		}
	}
	return false
}

func validModel(model string, required bool) bool {
	if model == "" {
		return !required
	}
	if len(model) > maxModelLength {
		return false
	}
	return !strings.ContainsFunc(model, func(r rune) bool {
		return r < 0x20 || r == 0x7f || unicode.IsSpace(r)
	})
}

func normalizeReasoning(input []string) []string {
	levels, _ := normalizeReasoningStrict(input)
	return levels
}

func normalizeReasoningStrict(input []string) ([]string, bool) {
	seen := make(map[string]bool, len(input))
	for _, level := range input {
		if level != ReasoningLow && level != ReasoningMedium && level != ReasoningHigh {
			return nil, false
		}
		seen[level] = true
	}
	result := make([]string, 0, len(seen))
	for _, level := range []string{ReasoningLow, ReasoningMedium, ReasoningHigh} {
		if seen[level] {
			result = append(result, level)
		}
	}
	return result, true
}

func roleGrantList(grants map[identity.Role]bool) []RoleGrant {
	result := make([]RoleGrant, 0, 3)
	for _, role := range []identity.Role{identity.Admin, identity.Member, identity.Viewer} {
		result = append(result, RoleGrant{Role: role, Granted: grants[role]})
	}
	return result
}

func cloneRoleGrants(input map[identity.Role]bool) map[identity.Role]bool {
	result := make(map[identity.Role]bool, len(input))
	for key, value := range input {
		result[key] = value
	}
	return result
}

func cloneMemberGrants(input map[identity.UserID]bool) map[identity.UserID]bool {
	result := make(map[identity.UserID]bool, len(input))
	for key, value := range input {
		result[key] = value
	}
	return result
}

func autoAccessChanged(before, after policyState, members []memberRow) bool {
	for _, member := range members {
		beforeAccess := decision(member.role, before.roleGrants[member.role], before.memberGrants[member.userID])
		afterAccess := decision(member.role, after.roleGrants[member.role], after.memberGrants[member.userID])
		beforeAuto := autoDecision(member.role, beforeAccess, before.autoRoleGrants[member.role], before.autoMemberGrants[member.userID]).Allowed
		afterAuto := autoDecision(member.role, afterAccess, after.autoRoleGrants[member.role], after.autoMemberGrants[member.userID]).Allowed
		if beforeAuto != afterAuto {
			return true
		}
	}
	return false
}

func unrestrictedAccessChanged(before, after policyState, members []memberRow) bool {
	for _, member := range members {
		beforeAccess := decision(member.role, before.roleGrants[member.role], before.memberGrants[member.userID])
		afterAccess := decision(member.role, after.roleGrants[member.role], after.memberGrants[member.userID])
		beforeAuto := autoDecision(member.role, beforeAccess, before.autoRoleGrants[member.role], before.autoMemberGrants[member.userID])
		afterAuto := autoDecision(member.role, afterAccess, after.autoRoleGrants[member.role], after.autoMemberGrants[member.userID])
		beforeUnrestricted := beforeAuto.Allowed && unrestrictedDecision(before.unrestrictedRoleGrants[member.role], before.unrestrictedMemberGrants[member.userID]).Allowed
		afterUnrestricted := afterAuto.Allowed && unrestrictedDecision(after.unrestrictedRoleGrants[member.role], after.unrestrictedMemberGrants[member.userID]).Allowed
		if beforeUnrestricted != afterUnrestricted {
			return true
		}
	}
	return false
}

func sameModelPolicy(before, after []ModelOption) bool {
	if len(before) != len(after) {
		return false
	}
	for i := range before {
		left, right := before[i], after[i]
		if left.Provider != right.Provider || left.Model != right.Model ||
			left.Tools != right.Tools || left.Vision != right.Vision ||
			left.Streaming != right.Streaming || left.StructuredOutput != right.StructuredOutput ||
			left.MaxInputTokens != right.MaxInputTokens ||
			left.InputPriceMicrosPerMillion != right.InputPriceMicrosPerMillion ||
			left.OutputPriceMicrosPerMillion != right.OutputPriceMicrosPerMillion ||
			!stringSlicesEqual(left.ReasoningLevels, right.ReasoningLevels) {
			return false
		}
	}
	return true
}

func stringSlicesEqual(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func modelNames(models []ModelOption) []string {
	result := make([]string, 0, len(models))
	for _, option := range models {
		result = append(result, option.Model)
	}
	return result
}

func (s *Service) exec(ctx context.Context, executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, query string, args ...any) (sql.Result, error) {
	return executor.ExecContext(ctx, s.bind(query), args...)
}

func (s *Service) queryRow(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, query string, args ...any) *sql.Row {
	return queryer.QueryRowContext(ctx, s.bind(query), args...)
}

func (s *Service) bind(query string) string { return database.Rebind(s.driver, query) }

func stamp(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func metadata(value map[string]any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

type sqlStateError interface {
	SQLState() string
}

func retrySerializable(ctx context.Context, operation func() error) error {
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		err = operation()
		var state sqlStateError
		if !errors.As(err, &state) || (state.SQLState() != "40001" && state.SQLState() != "40P01") {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		time.Sleep(time.Duration(attempt+1) * 20 * time.Millisecond)
	}
	return err
}
