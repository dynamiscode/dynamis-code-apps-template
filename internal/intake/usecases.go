package intake

import (
	"context"
	"crypto/aes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

const uiPrefix = "/_internal/ui/v1"

// PublicIntakeTokenKind identifies the verified capability-token context for
// public intake links.
const PublicIntakeTokenKind = "public_intake"

const (
	intakeLinkNone           = "none"
	intakeLinkAvailable      = "available"
	intakeLinkUnavailable    = "unavailable"
	intakeLinkKeyUnavailable = "key-unavailable"
)

type intakeConsentInput struct {
	ConsentText string `json:"consentText"`
}

type intakeConfirmedConsentInput struct {
	ConsentText string `json:"consentText"`
	Confirmed   bool   `json:"confirmed"`
}

type intakeConfirmedInput struct {
	Confirmed bool `json:"confirmed"`
}

type intakeEmailAuthorityInput struct {
	TokenID string `json:"tokenId"`
}

type publicIntakeCheckInput struct {
	Token string `json:"token"`
}

type publicIntakeSubmitInput struct {
	Token          string `json:"token"`
	DisplayName    string `json:"name"`
	Phone          string `json:"phone,omitempty"`
	Email          string `json:"email,omitempty"`
	Notes          string `json:"notes,omitempty"`
	Consent        bool   `json:"consent"`
	ConsentVersion string `json:"consentVersion,omitempty"`
	Website        string `json:"website,omitempty"`
	EntryID        int64  `json:"entryId,omitempty"`
	PriceID        int64  `json:"priceId,omitempty"`
	EntryRevision  int64  `json:"entryRevision,omitempty"`
	PriceRevision  int64  `json:"priceRevision,omitempty"`
	RequestKey     string `json:"requestKey,omitempty"`
}

type intakeSettingsView struct {
	WorkspaceID            int64            `json:"workspaceId"`
	Active                 bool             `json:"active"`
	HasOpenStage           bool             `json:"hasOpenStage"`
	StageAvailabilityKnown bool             `json:"stageAvailabilityKnown"`
	ConsentText            string           `json:"consentText"`
	PublicLink             string           `json:"publicLink"`
	LinkState              string           `json:"linkState"`
	Offerings              []OfferingChoice `json:"offerings,omitempty"`
}

type intakeEmailTokenView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type intakeEmailAuthorityView struct {
	WorkspaceID      int64                  `json:"workspaceId"`
	CurrentTokenID   string                 `json:"currentTokenId"`
	Tokens           []intakeEmailTokenView `json:"tokens"`
	FailedDeliveries bool                   `json:"failedDeliveries"`
}

type publicIntakeStatusView struct {
	Available      bool       `json:"available"`
	ConsentText    string     `json:"consentText,omitempty"`
	ConsentVersion string     `json:"consentVersion,omitempty"`
	Offerings      []Offering `json:"offerings,omitempty"`
}

type publicIntakeSubmittedView struct {
	Submitted bool `json:"submitted"`
}

type publicIntakeDiscoveryView struct {
	ConsentText    string     `json:"consentText"`
	ConsentVersion string     `json:"consentVersion"`
	Offerings      []Offering `json:"offerings"`
}

type consentChangedProblem struct{}

func (consentChangedProblem) Error() string { return ErrConsentChanged.Error() }
func (consentChangedProblem) Unwrap() error { return ErrConsentChanged }
func (consentChangedProblem) HTTPProblem() (int, string, string) {
	return http.StatusConflict, "intake-consent-changed", "The consent statement changed. Review it and agree again."
}

func intakeUseCaseError(err error) error {
	switch {
	case errors.Is(err, ErrConsentChanged):
		return consentChangedProblem{}
	case errors.Is(err, identity.ErrForbidden):
		return fmt.Errorf("%w: %w", identity.ErrForbidden, err)
	case errors.Is(err, ErrInvalidInput):
		return fmt.Errorf("%w: %w", usecases.ErrInvalidInput, err)
	default:
		return err
	}
}

func intakeMeta(id, title, description, auditAction, recovery string, risk usecases.Risk, classification usecases.ActionClassification, permission identity.Permission) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: []identity.Permission{permission}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: risk, Classification: classification, AuditAction: auditAction, Recovery: recovery,
		SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfacePrivateUI},
	}
}

// intakeEmailMeta marks the secret-free intake email delivery authority
// actions as assistant-visible. Link and consent actions stay private UI only
// because their output can include the shareable public intake token.
func intakeEmailMeta(id, title, description, auditAction, recovery string, risk usecases.Risk, classification usecases.ActionClassification, permission identity.Permission) usecases.Meta {
	meta := intakeMeta(id, title, description, auditAction, recovery, risk, classification, permission)
	meta.SupportedSurfaces = append(meta.SupportedSurfaces, usecases.SurfaceAssistant)
	meta.DefaultSurfaces = append(meta.DefaultSurfaces, usecases.SurfaceAssistant)
	return meta
}

func publicIntakeMeta(id, title, description string, writable bool, surfaces []usecases.Surface) usecases.Meta {
	risk := usecases.RiskRead
	classification := usecases.OrdinaryAction()
	kinds := []usecases.PrincipalKind{usecases.PrincipalPrivateUIService, usecases.PrincipalManagedService, usecases.PrincipalUser}
	if writable {
		risk = usecases.RiskWrite
		kinds = append(kinds, usecases.PrincipalAPIToken)
	}
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		// Public intake is authorized by the unguessable link token, not a
		// workspace permission; the declared permission keeps the registry
		// metadata valid while platform scope bypasses workspace checks.
		Scope: usecases.ScopePlatform, Permissions: []identity.Permission{"public_intake:manage"},
		PrincipalKinds: kinds, Risk: risk, Classification: classification,
		SupportedSurfaces: surfaces, DefaultSurfaces: surfaces,
	}
}

func publicIntakeTokenMeta(id, title, description string, risk usecases.Risk, classification usecases.ActionClassification, surfaces []usecases.Surface) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		// Public intake submit is authorized solely by the verified link token;
		// the transport verifies it and attaches the matching token context.
		Scope: usecases.ScopeToken, TokenKind: PublicIntakeTokenKind,
		PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalCapabilityToken},
		Risk:           risk, Classification: classification,
		SupportedSurfaces: surfaces, DefaultSurfaces: surfaces,
	}
}

// decodePublicIntakeSubmitAPIRequest decodes the public API body while keeping
// the link token in the path. Missing name/consent defaults remain in the
// registry input so the honeypot path stays valid; the use-case handler owns
// the per-field validation rules.
type publicIntakeBodyTooLargeError struct{}

func (publicIntakeBodyTooLargeError) Error() string { return "public intake request body is too large" }

func (publicIntakeBodyTooLargeError) HTTPProblem() (int, string, string) {
	return http.StatusRequestEntityTooLarge, "body-too-large", "The request body exceeds the configured limit."
}

func decodePublicIntakeSubmitAPIRequest(r *http.Request) (json.RawMessage, error) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return nil, errors.New("Content-Type must be application/json")
	}
	var body struct {
		DisplayName    string `json:"name"`
		Phone          string `json:"phone"`
		Email          string `json:"email"`
		Notes          string `json:"notes"`
		Consent        bool   `json:"consent"`
		ConsentVersion string `json:"consentVersion"`
		Website        string `json:"website"`
		EntryID        int64  `json:"entryId"`
		PriceID        int64  `json:"priceId"`
		EntryRevision  int64  `json:"entryRevision"`
		PriceRevision  int64  `json:"priceRevision"`
		RequestKey     string `json:"requestKey"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			return nil, publicIntakeBodyTooLargeError{}
		}
		return nil, err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if errors.As(err, new(*http.MaxBytesError)) {
			return nil, publicIntakeBodyTooLargeError{}
		}
		return nil, errors.New("request body must contain one JSON value")
	}
	return json.Marshal(publicIntakeSubmitInput{
		Token: r.PathValue("token"), DisplayName: body.DisplayName, Phone: body.Phone,
		Email: body.Email, Notes: body.Notes, Consent: body.Consent, ConsentVersion: body.ConsentVersion, Website: body.Website,
		EntryID: body.EntryID, PriceID: body.PriceID, EntryRevision: body.EntryRevision, PriceRevision: body.PriceRevision, RequestKey: body.RequestKey,
	})
}

func (s *Service) intakeSettingsView(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (intakeSettingsView, error) {
	settings, err := s.GetSettings(ctx, actor, workspaceID)
	if err != nil {
		return intakeSettingsView{}, intakeUseCaseError(err)
	}
	view := intakeSettingsView{
		WorkspaceID: int64(workspaceID), Active: settings.Active,
		HasOpenStage: settings.HasOpenStage, StageAvailabilityKnown: settings.StageAvailabilityKnown,
		ConsentText: settings.ConsentText, LinkState: intakeLinkNone,
	}
	choices, choicesErr := s.OfferingChoices(ctx, actor, workspaceID)
	if choicesErr != nil && !errors.Is(choicesErr, identity.ErrForbidden) {
		return intakeSettingsView{}, choicesErr
	}
	view.Offerings = choices
	if !settings.Active {
		return view, nil
	}
	token, err := s.GetToken(ctx, actor, workspaceID)
	if err != nil {
		var keySizeError aes.KeySizeError
		switch {
		case errors.Is(err, ErrNotFound):
			view.LinkState = intakeLinkUnavailable
		case errors.Is(err, secretbox.ErrUnknownKey), errors.Is(err, secretbox.ErrInvalidValue),
			errors.Is(err, secretbox.ErrNoPrimaryKey), errors.As(err, &keySizeError):
			view.LinkState = intakeLinkKeyUnavailable
		default:
			return intakeSettingsView{}, intakeUseCaseError(err)
		}
		return view, nil
	}
	view.LinkState = intakeLinkAvailable
	base := strings.TrimRight(s.publicURL, "/")
	if base == "" {
		base = ""
	}
	view.PublicLink = base + "/intake#" + token
	return view, nil
}

func (s *Service) intakeEmailAuthorityView(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (intakeEmailAuthorityView, error) {
	current, err := s.IntakeEmailAuthority(ctx, actor, workspaceID)
	if err != nil {
		return intakeEmailAuthorityView{}, intakeUseCaseError(err)
	}
	failed, err := s.FailedEmailDeliveries(ctx, actor, workspaceID)
	if err != nil {
		return intakeEmailAuthorityView{}, intakeUseCaseError(err)
	}
	all, err := s.auth.ListAPITokens(ctx, actor)
	if err != nil {
		return intakeEmailAuthorityView{}, intakeUseCaseError(err)
	}
	now := time.Now()
	tokens := make([]intakeEmailTokenView, 0, len(all))
	for _, token := range all {
		if token.RevokedAt == nil && (token.ExpiresAt == nil || token.ExpiresAt.After(now)) {
			tokens = append(tokens, intakeEmailTokenView{ID: token.ID.String(), Name: token.Name})
		}
	}
	currentID := ""
	if current != 0 {
		currentID = current.String()
	}
	return intakeEmailAuthorityView{
		WorkspaceID: int64(workspaceID), CurrentTokenID: currentID,
		Tokens: tokens, FailedDeliveries: failed,
	}, nil
}

func intakeArguments(value any) json.RawMessage {
	raw, err := json.Marshal(value)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return raw
}

func (s *Service) intakeLinkProposal(ctx context.Context, ex usecases.Execution, title, consequences string, arguments map[string]any) (workspacetools.Proposal, error) {
	settings, err := s.GetSettings(ctx, ex.Actor, ex.WorkspaceID)
	if err != nil {
		return workspacetools.Proposal{}, intakeUseCaseError(err)
	}
	precondition := fmt.Sprintf("%t|%t|%s", settings.Active, settings.HasOpenStage, settings.ConsentText)
	sum := sha256.Sum256([]byte(precondition))
	return workspacetools.Proposal{
		TargetType: "intake_link", TargetKey: int64(ex.WorkspaceID),
		TargetSummary:       title,
		Consequences:        consequences,
		PreconditionHash:    hex.EncodeToString(sum[:]),
		PreconditionSummary: "The current intake link state, open-stage availability, and consent text were reviewed.",
		Arguments:           intakeArguments(arguments),
	}, nil
}

func (s *Service) intakeEmailProposal(ctx context.Context, ex usecases.Execution, title, consequences string, arguments map[string]any) (workspacetools.Proposal, error) {
	current, err := s.IntakeEmailAuthority(ctx, ex.Actor, ex.WorkspaceID)
	if err != nil {
		return workspacetools.Proposal{}, intakeUseCaseError(err)
	}
	sum := sha256.Sum256([]byte("intake-email-authority:" + current.String()))
	return workspacetools.Proposal{
		TargetType: "intake_email_authority", TargetKey: int64(ex.WorkspaceID),
		TargetSummary:       title,
		Consequences:        consequences,
		PreconditionHash:    hex.EncodeToString(sum[:]),
		PreconditionSummary: "The current intake email delivery token designation was reviewed.",
		Arguments:           intakeArguments(arguments),
	}, nil
}

// UseCases registers workspace intake settings, designated delivery
// authorities, and token-scoped public intake use cases.
func (s *Service) UseCases() ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("intake use cases require the intake service")
	}
	getSettings, err := usecases.Define(
		intakeMeta(
			"workspace_intake_get_v1", "Read intake settings",
			"Read the workspace public intake link state, open-stage readiness, consent text, and shareable public link when available.",
			"", "", usecases.RiskRead, usecases.OrdinaryAction(), "public_intake:manage",
		),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[intakeSettingsView], error) {
			view, err := s.intakeSettingsView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[intakeSettingsView]{}, err
			}
			return usecases.Reply[intakeSettingsView]{
				Data:      view,
				Summary:   "Read intake settings.",
				Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/intake", DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	create, err := usecases.Define(
		intakeMeta(
			"workspace_intake_link_create_v1", "Create public intake link",
			"Create the workspace public intake link with consent text and return the shareable public link.",
			"public_intake.created", "Disable the public intake link; the issued token cannot be shown again after disabling.",
			usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryCredentials), "public_intake:manage",
		),
		func(ctx context.Context, ex usecases.Execution, input intakeConsentInput) (usecases.Reply[intakeSettingsView], error) {
			if _, err := s.Create(ctx, ex.Actor, ex.WorkspaceID, input.ConsentText, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[intakeSettingsView]{}, intakeUseCaseError(err)
			}
			view, err := s.intakeSettingsView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[intakeSettingsView]{}, err
			}
			return usecases.Reply[intakeSettingsView]{
				Data:      view,
				Summary:   "Created the public intake link.",
				Reference: &usecases.Reference{Type: "intake_link", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/intake/create", DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(intakeConsentInput)
			return s.intakeLinkProposal(ctx, ex, "Create public intake link",
				"Creates a public intake link that accepts submissions from anyone holding the returned token.",
				map[string]any{"consentText": input.ConsentText})
		}),
	)
	if err != nil {
		return nil, err
	}
	rotate, err := usecases.Define(
		intakeMeta(
			"workspace_intake_link_rotate_v1", "Rotate public intake link",
			"Rotate the workspace public intake link token and replace its consent text after explicit confirmation.",
			"public_intake.rotated", "Rotate the link again to issue another token; previously shared links stay invalid.",
			usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryCredentials), "public_intake:manage",
		),
		func(ctx context.Context, ex usecases.Execution, input intakeConfirmedConsentInput) (usecases.Reply[intakeSettingsView], error) {
			if !input.Confirmed {
				return usecases.Reply[intakeSettingsView]{}, fmt.Errorf("%w: confirmation is required to rotate the intake link", usecases.ErrInvalidInput)
			}
			if _, err := s.Rotate(ctx, ex.Actor, ex.WorkspaceID, input.ConsentText, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[intakeSettingsView]{}, intakeUseCaseError(err)
			}
			view, err := s.intakeSettingsView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[intakeSettingsView]{}, err
			}
			return usecases.Reply[intakeSettingsView]{
				Data:      view,
				Summary:   "Rotated the public intake link.",
				Reference: &usecases.Reference{Type: "intake_link", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/intake/rotate", DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(intakeConfirmedConsentInput)
			return s.intakeLinkProposal(ctx, ex, "Rotate public intake link",
				"Replaces the public intake token and consent text; previously shared links stop working immediately.",
				map[string]any{"consentText": input.ConsentText, "confirmed": input.Confirmed})
		}),
	)
	if err != nil {
		return nil, err
	}
	disable, err := usecases.Define(
		intakeMeta(
			"workspace_intake_link_disable_v1", "Disable public intake link",
			"Disable the workspace public intake link after explicit confirmation.",
			"public_intake.disabled", "Create a new public intake link with consent text to accept submissions again.",
			usecases.RiskWrite, usecases.OrdinaryAction(), "public_intake:manage",
		),
		func(ctx context.Context, ex usecases.Execution, input intakeConfirmedInput) (usecases.Reply[intakeSettingsView], error) {
			if !input.Confirmed {
				return usecases.Reply[intakeSettingsView]{}, fmt.Errorf("%w: confirmation is required to disable the intake link", usecases.ErrInvalidInput)
			}
			if err := s.Disable(ctx, ex.Actor, ex.WorkspaceID, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[intakeSettingsView]{}, intakeUseCaseError(err)
			}
			view, err := s.intakeSettingsView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[intakeSettingsView]{}, err
			}
			return usecases.Reply[intakeSettingsView]{
				Data:      view,
				Summary:   "Disabled the public intake link.",
				Reference: &usecases.Reference{Type: "intake_link", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/intake/disable", DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(intakeConfirmedInput)
			return s.intakeLinkProposal(ctx, ex, "Disable public intake link",
				"Disables the public intake link and invalidates any shared link token.",
				map[string]any{"confirmed": input.Confirmed})
		}),
	)
	if err != nil {
		return nil, err
	}
	saveConsent, err := usecases.Define(
		intakeMeta(
			"workspace_intake_consent_save_v1", "Save public intake consent text",
			"Save the consent text shown on the public intake form without changing the link token.",
			"public_intake.consent_updated", "Save the previous consent text again.",
			usecases.RiskWrite, usecases.OrdinaryAction(), "public_intake:manage",
		),
		func(ctx context.Context, ex usecases.Execution, input intakeConsentInput) (usecases.Reply[intakeSettingsView], error) {
			if err := s.SetConsent(ctx, ex.Actor, ex.WorkspaceID, input.ConsentText, identity.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[intakeSettingsView]{}, intakeUseCaseError(err)
			}
			view, err := s.intakeSettingsView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[intakeSettingsView]{}, err
			}
			return usecases.Reply[intakeSettingsView]{
				Data:      view,
				Summary:   "Saved the public intake consent text.",
				Reference: &usecases.Reference{Type: "intake_link", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/intake/consent", DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(intakeConsentInput)
			return s.intakeLinkProposal(ctx, ex, "Save public intake consent text",
				"Replaces the consent text shown on the public intake form; the link token is unchanged.",
				map[string]any{"consentText": input.ConsentText})
		}),
	)
	if err != nil {
		return nil, err
	}
	getEmail, err := usecases.Define(
		intakeEmailMeta(
			"intake_email_authority_get_v1", "Read intake email delivery authority",
			"Read the designated intake email delivery token, active member tokens by id and name only, and whether failed deliveries await retry.",
			"", "", usecases.RiskRead, usecases.OrdinaryAction(), "workspace_email:update",
		),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[intakeEmailAuthorityView], error) {
			view, err := s.intakeEmailAuthorityView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[intakeEmailAuthorityView]{}, err
			}
			return usecases.Reply[intakeEmailAuthorityView]{
				Data:      view,
				Summary:   "Read intake email delivery authority.",
				Reference: &usecases.Reference{Type: "intake_email_authority", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/authorities/intake-email", DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	saveEmail, err := usecases.Define(
		intakeEmailMeta(
			"intake_email_authority_save_v1", "Save intake email delivery authority",
			"Designate one active member API token with clients:read for sending intake notification email.",
			"intake_email_authority.save", "Clear the designation or select a different active token with clients:read.",
			usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryCredentials), "workspace_email:update",
		),
		func(ctx context.Context, ex usecases.Execution, input intakeEmailAuthorityInput) (usecases.Reply[intakeEmailAuthorityView], error) {
			tokenID, err := identity.ParseAPITokenID(strings.TrimSpace(input.TokenID))
			if err != nil || tokenID == 0 {
				return usecases.Reply[intakeEmailAuthorityView]{}, fmt.Errorf("%w: tokenId is invalid", usecases.ErrInvalidInput)
			}
			if err := s.SetIntakeEmailAuthority(ctx, ex.Actor, ex.WorkspaceID, tokenID); err != nil {
				return usecases.Reply[intakeEmailAuthorityView]{}, intakeUseCaseError(err)
			}
			view, err := s.intakeEmailAuthorityView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[intakeEmailAuthorityView]{}, err
			}
			return usecases.Reply[intakeEmailAuthorityView]{
				Data:      view,
				Summary:   "Saved the intake email delivery token.",
				Reference: &usecases.Reference{Type: "intake_email_authority", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/authorities/intake-email/save", DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, value any) (any, error) {
			input := value.(intakeEmailAuthorityInput)
			return s.intakeEmailProposal(ctx, ex, "Save intake email delivery authority",
				"Designates one active member API token with clients:read for intake notification email delivery.",
				map[string]any{"tokenId": input.TokenID})
		}),
	)
	if err != nil {
		return nil, err
	}
	clearEmail, err := usecases.Define(
		intakeEmailMeta(
			"intake_email_authority_clear_v1", "Clear intake email delivery authority",
			"Clear the designated intake email delivery token so intake notification email stops using it.",
			"intake_email_authority.clear", "Designate an active member token with clients:read again.",
			usecases.RiskWrite, usecases.OrdinaryAction(), "workspace_email:update",
		),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[intakeEmailAuthorityView], error) {
			if err := s.SetIntakeEmailAuthority(ctx, ex.Actor, ex.WorkspaceID, 0); err != nil {
				return usecases.Reply[intakeEmailAuthorityView]{}, intakeUseCaseError(err)
			}
			view, err := s.intakeEmailAuthorityView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[intakeEmailAuthorityView]{}, err
			}
			return usecases.Reply[intakeEmailAuthorityView]{
				Data:      view,
				Summary:   "Cleared the intake email delivery token.",
				Reference: &usecases.Reference{Type: "intake_email_authority", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/authorities/intake-email/clear", DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, _ any) (any, error) {
			return s.intakeEmailProposal(ctx, ex, "Clear intake email delivery authority",
				"Removes the designated intake email delivery token; intake notifications stop emailing until another token is saved.",
				map[string]any{})
		}),
	)
	if err != nil {
		return nil, err
	}
	retryEmail, err := usecases.Define(
		intakeEmailMeta(
			"intake_email_authority_retry_v1", "Retry failed intake email deliveries",
			"Retry eligible failed intake notification emails using the designated delivery authority.",
			"intake_email_authority.retry", "Failed deliveries remain recorded if the retry is unsuccessful; check the authority token and try again.",
			usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryExternalDelivery), "workspace_email:update",
		),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[intakeEmailAuthorityView], error) {
			if err := s.RetryFailedEmailDeliveries(ctx, ex.Actor, ex.WorkspaceID); err != nil {
				return usecases.Reply[intakeEmailAuthorityView]{}, intakeUseCaseError(err)
			}
			view, err := s.intakeEmailAuthorityView(ctx, ex.Actor, ex.WorkspaceID)
			if err != nil {
				return usecases.Reply[intakeEmailAuthorityView]{}, err
			}
			return usecases.Reply[intakeEmailAuthorityView]{
				Data:      view,
				Summary:   "Retried failed intake email deliveries.",
				Reference: &usecases.Reference{Type: "intake_email_authority", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/workspaces/{workspaceId}/settings/authorities/intake-email/retry", DecodeRequest: usecases.DefaultJSONRoute,
		}),
		usecases.WithPropose(func(ctx context.Context, ex usecases.Execution, _ any) (any, error) {
			return s.intakeEmailProposal(ctx, ex, "Retry failed intake email deliveries",
				"Requeues eligible failed intake notification email deliveries; no recipient details are exposed.",
				map[string]any{})
		}),
	)
	if err != nil {
		return nil, err
	}
	check, err := usecases.Define(
		publicIntakeMeta(
			"public_intake_check_v1", "Check public intake link",
			"Resolve a public intake token without consuming it and return whether the form is open plus its workspace consent text. Token-scoped: no workspace session or permission applies.",
			false, []usecases.Surface{usecases.SurfacePrivateUI},
		),
		func(ctx context.Context, _ usecases.Execution, input publicIntakeCheckInput) (usecases.Reply[publicIntakeStatusView], error) {
			consent, err := s.PublicForm(ctx, input.Token)
			switch {
			case errors.Is(err, ErrNotFound):
				return usecases.Reply[publicIntakeStatusView]{Data: publicIntakeStatusView{Available: false}, Summary: "The public intake form is unavailable."}, nil
			case err != nil:
				return usecases.Reply[publicIntakeStatusView]{}, err
			default:
				offerings, err := s.PublicOfferings(ctx, input.Token)
				if errors.Is(err, ErrNotFound) {
					return usecases.Reply[publicIntakeStatusView]{Data: publicIntakeStatusView{Available: false}}, nil
				}
				if err != nil {
					return usecases.Reply[publicIntakeStatusView]{}, err
				}
				return usecases.Reply[publicIntakeStatusView]{
					Data:    publicIntakeStatusView{Available: true, ConsentText: consent, ConsentVersion: ConsentVersion(consent), Offerings: offerings},
					Summary: "The public intake form is available.",
				}, nil
			}
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path: uiPrefix + "/intake/check", DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
	if err != nil {
		return nil, err
	}
	discovery, err := usecases.Define(
		publicIntakeTokenMeta("public_intake_discover_v1", "Discover public intake form",
			"Return the current consent and published offerings for a valid public intake token.",
			usecases.RiskRead, usecases.OrdinaryAction(), []usecases.Surface{usecases.SurfaceAPI}),
		func(ctx context.Context, ex usecases.Execution, input publicIntakeCheckInput) (usecases.Reply[publicIntakeDiscoveryView], error) {
			if ex.Token.Kind != PublicIntakeTokenKind || strings.TrimSpace(ex.Token.Subject) == "" {
				return usecases.Reply[publicIntakeDiscoveryView]{}, usecases.ErrForbidden
			}
			consent, err := s.PublicForm(ctx, input.Token)
			if errors.Is(err, ErrNotFound) {
				return usecases.Reply[publicIntakeDiscoveryView]{}, fmt.Errorf("%w: %w", usecases.ErrUnknownUseCase, err)
			}
			if err != nil {
				return usecases.Reply[publicIntakeDiscoveryView]{}, err
			}
			offerings, err := s.PublicOfferings(ctx, input.Token)
			if errors.Is(err, ErrNotFound) {
				return usecases.Reply[publicIntakeDiscoveryView]{}, fmt.Errorf("%w: %w", usecases.ErrUnknownUseCase, err)
			}
			if err != nil {
				return usecases.Reply[publicIntakeDiscoveryView]{}, err
			}
			return usecases.Reply[publicIntakeDiscoveryView]{Data: publicIntakeDiscoveryView{
				ConsentText: consent, ConsentVersion: ConsentVersion(consent), Offerings: offerings,
			}}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet, Path: "/api/v1/intake/{token}",
			ResponseHeaders: map[string]string{"Cache-Control": "no-store", "Referrer-Policy": "no-referrer"},
			DecodeRequest: func(r *http.Request) (json.RawMessage, error) {
				return json.Marshal(publicIntakeCheckInput{Token: r.PathValue("token")})
			},
		}),
	)
	if err != nil {
		return nil, err
	}
	submit, err := usecases.Define(
		publicIntakeTokenMeta(
			"public_intake_submit_v1", "Submit public intake form",
			"Submit a public intake form using its unguessable token. Token-scoped: no workspace session or permission applies; a filled honeypot website field succeeds without creating a record.",
			usecases.RiskWrite, usecases.OrdinaryAction(),
			[]usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAPI},
		),
		func(ctx context.Context, ex usecases.Execution, input publicIntakeSubmitInput) (usecases.Reply[publicIntakeSubmittedView], error) {
			if ex.Token.Kind != PublicIntakeTokenKind || strings.TrimSpace(ex.Token.Subject) == "" {
				return usecases.Reply[publicIntakeSubmittedView]{}, fmt.Errorf("%w: verified %s token is required", usecases.ErrForbidden, PublicIntakeTokenKind)
			}
			if input.Website != "" {
				return usecases.Reply[publicIntakeSubmittedView]{
					Data: publicIntakeSubmittedView{Submitted: true}, Summary: "Accepted the intake submission.",
				}, nil
			}
			if fields := publicIntakeFieldErrors(input); len(fields) > 0 {
				return usecases.Reply[publicIntakeSubmittedView]{}, fmt.Errorf("%w: check the highlighted fields", usecases.ErrInvalidInput)
			}
			err := s.Submit(ctx, input.Token, Submission{
				DisplayName: input.DisplayName, Phone: input.Phone, Email: input.Email,
				Notes: input.Notes, Consent: input.Consent, ConsentVersion: input.ConsentVersion, EntryID: input.EntryID,
				PriceID: input.PriceID, EntryRevision: input.EntryRevision, PriceRevision: input.PriceRevision, RequestKey: input.RequestKey,
			}, identity.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				if errors.Is(err, ErrNotFound) {
					return usecases.Reply[publicIntakeSubmittedView]{}, fmt.Errorf("%w: %w", usecases.ErrUnknownUseCase, err)
				}
				return usecases.Reply[publicIntakeSubmittedView]{}, intakeUseCaseError(err)
			}
			return usecases.Reply[publicIntakeSubmittedView]{
				Data:    publicIntakeSubmittedView{Submitted: true},
				Summary: "Submitted the public intake form.",
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path: "/api/v1/intake/{token}", SuccessStatus: http.StatusNoContent,
			ResponseHeaders: map[string]string{"Cache-Control": "no-store", "Referrer-Policy": "no-referrer"},
			DecodeRequest:   decodePublicIntakeSubmitAPIRequest,
		}),
		usecases.WithPropose(func(_ context.Context, _ usecases.Execution, value any) (any, error) {
			input := value.(publicIntakeSubmitInput)
			sum := sha256.Sum256([]byte("public-intake-submit-v1"))
			return workspacetools.Proposal{
				TargetType: "intake_submission", TargetSummary: "Submit public intake form",
				Consequences:        "Creates one lead client and engagement in the token's workspace and notifies workspace owners and admins.",
				PreconditionHash:    hex.EncodeToString(sum[:]),
				PreconditionSummary: "The intake token must still be active with an open stage; token value is omitted from proposal arguments.",
				Arguments: intakeArguments(map[string]any{
					"name": input.DisplayName, "phone": input.Phone, "email": input.Email, "notes": input.Notes,
					"consent": input.Consent, "tokenProvided": input.Token != "",
				}),
			}, nil
		}),
	)
	if err != nil {
		return nil, err
	}
	return []*usecases.Descriptor{getSettings, create, rotate, disable, saveConsent, getEmail, saveEmail, clearEmail, retryEmail, check, discovery, submit}, nil
}

// publicIntakeFieldErrors mirrors the public web form's per-field validation
// so direct use-case callers get the same constraints as the HTTP handler.
func publicIntakeFieldErrors(input publicIntakeSubmitInput) map[string]string {
	fields := make(map[string]string)
	name := strings.TrimSpace(input.DisplayName)
	phone := strings.TrimSpace(input.Phone)
	email := strings.TrimSpace(input.Email)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 200 {
		fields["name"] = "Enter a name of 200 characters or fewer."
	}
	if !utf8.ValidString(phone) || utf8.RuneCountInString(phone) > 50 {
		fields["phone"] = "Enter a phone number of 50 characters or fewer."
	}
	if email != "" {
		address, err := mail.ParseAddress(email)
		if len(email) > 254 || !utf8.ValidString(email) || err != nil || address.Address != email {
			fields["email"] = "Enter a valid email address of 254 bytes or fewer."
		}
	}
	if email == "" && phone == "" {
		fields["phone"] = "Enter a phone number or email address to continue."
		fields["email"] = "Enter a phone number or email address to continue."
	}
	if !utf8.ValidString(input.Notes) || utf8.RuneCountInString(input.Notes) > 2000 {
		fields["notes"] = "Enter notes of 2000 characters or fewer."
	}
	if !input.Consent {
		fields["consent"] = "You must agree before submitting."
	}
	return fields
}
