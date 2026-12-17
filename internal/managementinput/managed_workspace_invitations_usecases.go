package managementinput

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type managedInvitationStartInput struct {
	Token string `json:"token"`
}

type managedInvitationStartView struct {
	Valid        bool      `json:"valid"`
	HandoffToken string    `json:"handoffToken,omitempty"`
	Binding      string    `json:"binding,omitempty"`
	ExpiresAt    time.Time `json:"expiresAt,omitempty"`
}

type managedInvitationProofCheckInput struct {
	Token string `json:"token"`
}

type managedInvitationProofCheckView struct {
	Valid bool   `json:"valid"`
	Email string `json:"email,omitempty"`
}

type managedInvitationProofCompleteInput struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

type managedInvitationProofCompleteView struct {
	HandoffToken     string    `json:"handoffToken"`
	Binding          string    `json:"binding"`
	HandoffExpiresAt time.Time `json:"handoffExpiresAt"`
	SessionSecret    string    `json:"sessionSecret,omitempty"`
	CSRFSecret       string    `json:"csrfSecret,omitempty"`
	SessionExpiresAt time.Time `json:"sessionExpiresAt,omitempty"`
}

type managedContinuationInput struct {
	HandoffToken   string `json:"handoffToken"`
	HandoffBinding string `json:"handoffBinding"`
	SessionSecret  string `json:"sessionSecret"`
	CSRF           string `json:"csrf,omitempty"`
	Name           string `json:"name,omitempty"`
	Locale         string `json:"locale,omitempty"`
}

type managedContinuationOfferView struct {
	Available             bool                               `json:"available"`
	Email                 string                             `json:"email,omitempty"`
	ManagingWorkspaceName string                             `json:"managingWorkspaceName,omitempty"`
	Grants                identity.ManagementGrants          `json:"grants,omitempty"`
	Controls              *identity.ManagementPresetControls `json:"controls,omitempty"`
	Connection            *identity.PresetConnectionSummary  `json:"connection,omitempty"`
	ModeEnabled           bool                               `json:"modeEnabled"`
}

type managedContinuationAcceptView struct {
	WorkspaceID int64 `json:"workspaceId"`
}

type managedContinuationDeclineView struct {
	Declined bool `json:"declined"`
}

func continuationRouteDecoder() func(*http.Request) (json.RawMessage, error) {
	return func(request *http.Request) (json.RawMessage, error) {
		raw, err := sessionInputDecoder()(request)
		if err != nil {
			return nil, err
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(raw, &body); err != nil {
			return nil, err
		}
		if body == nil {
			body = map[string]json.RawMessage{}
		}
		encoded, err := json.Marshal(request.Header.Get("X-CSRF-Token"))
		if err != nil {
			return nil, err
		}
		body["csrf"] = encoded
		return json.Marshal(body)
	}
}

func verifyContinuationCSRF(ctx context.Context, identityService *identity.Service, input managedContinuationInput) error {
	session, err := identityService.AuthenticateSession(ctx, input.SessionSecret)
	if err != nil {
		return forbidden("a valid session is required")
	}
	if strings.TrimSpace(input.CSRF) == "" || !identityService.VerifyCSRF(ctx, session.ID, input.CSRF) {
		return forbidden("a valid CSRF token is required")
	}
	return nil
}

func tokenMeta(id, title, description string, permission identity.Permission, risk usecases.Risk, auditAction, recovery string) usecases.Meta {
	meta := userMeta(id, title, description, []identity.Permission{permission}, risk, usecases.OrdinaryAction(), auditAction, recovery, usecases.SurfacePrivateUI)
	meta.Scope = usecases.ScopePlatform
	meta.PrincipalKinds = []usecases.PrincipalKind{usecases.PrincipalPrivateUIService, usecases.PrincipalUser}
	return meta
}

func managedInvitationStartUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		tokenMeta("managed_invitation_start_v1", "Start managed invitation",
			"Check a managed invitation link and open a return handoff without consuming the invitation.",
			identity.WorkspaceRead, usecases.RiskRead, "", ""),
		func(ctx context.Context, ex usecases.Execution, input managedInvitationStartInput) (usecases.Reply[managedInvitationStartView], error) {
			handoff, err := identityService.BeginManagedWorkspaceInvitationReturn(ctx, input.Token)
			if errors.Is(err, identity.ErrInvalidInvitation) {
				return usecases.Reply[managedInvitationStartView]{
					Data: managedInvitationStartView{Valid: false}, Summary: "The invitation link is unavailable.",
				}, nil
			}
			if err != nil {
				return usecases.Reply[managedInvitationStartView]{}, err
			}
			return usecases.Reply[managedInvitationStartView]{
				Data: managedInvitationStartView{
					Valid: true, HandoffToken: handoff.Token, Binding: handoff.Binding, ExpiresAt: handoff.ExpiresAt,
				},
				Summary: "Opened the managed invitation handoff.",
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/managed-invitations/start",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
}

func managedInvitationProofCheckUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		tokenMeta("managed_invitation_proof_check_v1", "Check managed invitation proof",
			"Check whether a managed invitation email-proof link is usable and return the invited email.",
			identity.WorkspaceRead, usecases.RiskRead, "", ""),
		func(ctx context.Context, ex usecases.Execution, input managedInvitationProofCheckInput) (usecases.Reply[managedInvitationProofCheckView], error) {
			email, err := identityService.ManagedInvitationForEmailVerification(ctx, input.Token)
			if errors.Is(err, identity.ErrInvalidInvitation) {
				return usecases.Reply[managedInvitationProofCheckView]{
					Data: managedInvitationProofCheckView{Valid: false}, Summary: "The invitation link is unavailable.",
				}, nil
			}
			if err != nil {
				return usecases.Reply[managedInvitationProofCheckView]{}, err
			}
			return usecases.Reply[managedInvitationProofCheckView]{
				Data:    managedInvitationProofCheckView{Valid: true, Email: email},
				Summary: "The invitation proof link is usable.",
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/managed-invitations/proof/check",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
}

func managedInvitationProofCompleteUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		tokenMeta("managed_invitation_proof_complete_v1", "Complete managed invitation proof",
			"Create the invited account, return the continuation handoff, and open a session for the BFF.",
			identity.WorkspaceUpdate, usecases.RiskWrite,
			"managed_invitation.registered", "The created account and session cannot be undone through this action."),
		func(ctx context.Context, ex usecases.Execution, input managedInvitationProofCompleteInput) (usecases.Reply[managedInvitationProofCompleteView], error) {
			if input.Token == "" {
				return usecases.Reply[managedInvitationProofCompleteView]{}, invalidInput("token is required")
			}
			if _, err := identityService.ManagedInvitationForEmailVerification(ctx, input.Token); errors.Is(err, identity.ErrInvalidInvitation) {
				return usecases.Reply[managedInvitationProofCompleteView]{}, fmt.Errorf("%w: invitation link is unavailable", usecases.ErrInvalidInput)
			} else if err != nil {
				return usecases.Reply[managedInvitationProofCompleteView]{}, err
			}
			if len(input.Password) < 12 || len(input.Password) > 1024 {
				return usecases.Reply[managedInvitationProofCompleteView]{}, invalidInput("password must be 12 to 1024 UTF-8 bytes")
			}
			userID, handoff, err := identityService.RegisterManagedWorkspaceInvitee(ctx, input.Token, input.Password)
			if errors.Is(err, identity.ErrInvalidInvitation) {
				return usecases.Reply[managedInvitationProofCompleteView]{}, fmt.Errorf("%w: the account could not be created; the link may have expired or the account may exist", usecases.ErrInvalidInput)
			}
			if err != nil {
				return usecases.Reply[managedInvitationProofCompleteView]{}, err
			}
			result := managedInvitationProofCompleteView{
				HandoffToken: handoff.Token, Binding: handoff.Binding, HandoffExpiresAt: handoff.ExpiresAt,
			}
			if session, err := identityService.CreateSession(ctx, userID, "local", "", 0, auditOf(ex)); err == nil {
				result.SessionSecret = session.Secret
				result.CSRFSecret = session.CSRFSecret
				result.SessionExpiresAt = session.ExpiresAt
			}
			return usecases.Reply[managedInvitationProofCompleteView]{
				Data: result, Summary: "Created the invited account and continuation handoff.",
				Reference: &usecases.Reference{Type: "user", ID: userID.String()},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/managed-invitations/proof/complete",
			DecodeRequest: usecases.DefaultJSONRoute,
		}),
	)
}

func managedInvitationContinuationCheckUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		tokenMeta("managed_invitation_continue_check_v1", "Check managed invitation continuation",
			"Peek at the managed workspace invitation offer for a live continuation handoff without consuming it.",
			identity.WorkspaceRead, usecases.RiskRead, "", ""),
		func(ctx context.Context, ex usecases.Execution, input managedContinuationInput) (usecases.Reply[managedContinuationOfferView], error) {
			if input.HandoffToken == "" || input.HandoffBinding == "" || input.SessionSecret == "" {
				return usecases.Reply[managedContinuationOfferView]{}, invalidInput("handoffToken, handoffBinding, and sessionSecret are required")
			}
			if !identityService.ManagedWorkspaceInvitationReturnActive(ctx, input.HandoffToken, input.HandoffBinding) {
				return usecases.Reply[managedContinuationOfferView]{}, fmt.Errorf("%w: invitation is unavailable", identity.ErrNotFound)
			}
			offer, err := identityService.ManagedWorkspaceInvitationOffer(ctx, input.SessionSecret, input.HandoffToken, input.HandoffBinding)
			if err != nil {
				return usecases.Reply[managedContinuationOfferView]{
					Data:    managedContinuationOfferView{Available: false, ModeEnabled: identityService.WorkspaceCreationEnabled()},
					Summary: "The managed invitation offer is not available for this session.",
				}, nil
			}
			return usecases.Reply[managedContinuationOfferView]{
				Data: managedContinuationOfferView{
					Available: true, Email: offer.Email,
					ManagingWorkspaceName: offer.ManagingWorkspaceName,
					Grants:                offer.Grants, Controls: offer.Controls, Connection: offer.Connection,
					ModeEnabled: identityService.WorkspaceCreationEnabled(),
				},
				Summary: "Loaded the managed workspace invitation offer.",
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/managed-invitations/continue/check",
			DecodeRequest: continuationRouteDecoder(),
		}),
	)
}

func managedInvitationContinuationAcceptUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		tokenMeta("managed_invitation_continue_accept_v1", "Accept managed invitation",
			"Create the invitee's workspace under the managing workspace exactly once using a live handoff.",
			identity.WorkspaceUpdate, usecases.RiskWrite,
			"workspace.created", "Delete the created workspace through the workspace lifecycle flow."),
		func(ctx context.Context, ex usecases.Execution, input managedContinuationInput) (usecases.Reply[managedContinuationAcceptView], error) {
			if input.HandoffToken == "" || input.HandoffBinding == "" || input.SessionSecret == "" {
				return usecases.Reply[managedContinuationAcceptView]{}, invalidInput("handoffToken, handoffBinding, and sessionSecret are required")
			}
			if !identityService.ManagedWorkspaceInvitationReturnActive(ctx, input.HandoffToken, input.HandoffBinding) {
				return usecases.Reply[managedContinuationAcceptView]{}, fmt.Errorf("%w: invitation is unavailable", identity.ErrNotFound)
			}
			if err := verifyContinuationCSRF(ctx, identityService, input); err != nil {
				return usecases.Reply[managedContinuationAcceptView]{}, err
			}
			workspaceID, err := identityService.AcceptManagedWorkspaceInvitation(ctx, input.SessionSecret, input.HandoffToken, input.HandoffBinding,
				identity.WorkspaceCreateInput{Name: input.Name, Locale: input.Locale}, auditOf(ex))
			if err != nil {
				if errors.Is(err, identity.ErrInvalidWorkspaceName) || errors.Is(err, identity.ErrInvalidLocale) {
					return usecases.Reply[managedContinuationAcceptView]{}, invalidInput("workspace details are invalid")
				}
				return usecases.Reply[managedContinuationAcceptView]{}, err
			}
			return usecases.Reply[managedContinuationAcceptView]{
				Data:      managedContinuationAcceptView{WorkspaceID: int64(workspaceID)},
				Summary:   "Created the managed workspace.",
				Reference: workspaceReference(workspaceID, input.Name),
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/managed-invitations/continue/accept",
			DecodeRequest: continuationRouteDecoder(),
		}),
	)
}

func managedInvitationContinuationDeclineUseCase(identityService *identity.Service) (*usecases.Descriptor, error) {
	return usecases.Define(
		tokenMeta("managed_invitation_continue_decline_v1", "Decline managed invitation",
			"Decline a managed workspace invitation and delete its continuation handoffs.",
			identity.WorkspaceUpdate, usecases.RiskWrite,
			"managed_workspace_invitation.declined", "Ask the managing workspace for a new invitation."),
		func(ctx context.Context, ex usecases.Execution, input managedContinuationInput) (usecases.Reply[managedContinuationDeclineView], error) {
			if input.HandoffToken == "" || input.HandoffBinding == "" || input.SessionSecret == "" {
				return usecases.Reply[managedContinuationDeclineView]{}, invalidInput("handoffToken, handoffBinding, and sessionSecret are required")
			}
			if !identityService.ManagedWorkspaceInvitationReturnActive(ctx, input.HandoffToken, input.HandoffBinding) {
				return usecases.Reply[managedContinuationDeclineView]{}, fmt.Errorf("%w: invitation is unavailable", identity.ErrNotFound)
			}
			if err := verifyContinuationCSRF(ctx, identityService, input); err != nil {
				return usecases.Reply[managedContinuationDeclineView]{}, err
			}
			if err := identityService.DeclineManagedWorkspaceInvitation(ctx, input.SessionSecret, input.HandoffToken, input.HandoffBinding, auditOf(ex)); err != nil {
				return usecases.Reply[managedContinuationDeclineView]{}, err
			}
			return usecases.Reply[managedContinuationDeclineView]{
				Data:    managedContinuationDeclineView{Declined: true},
				Summary: "Declined the managed workspace invitation.",
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
			Path:          uiPrefix + "/managed-invitations/continue/decline",
			DecodeRequest: continuationRouteDecoder(),
		}),
	)
}
