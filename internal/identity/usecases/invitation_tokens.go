package identityusecases

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	ident "example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

const (
	invitationProofTokenKind   = "invitation_proof"
	invitationLinkTokenKind    = "invitation_link"
	invitationHandoffTokenKind = "invitation_handoff"
)

func invitationTokenMeta(id, title, description, tokenKind string, risk usecases.Risk, classification usecases.ActionClassification, auditAction, recovery string) usecases.Meta {
	meta := useCaseMeta(id, title, description, nil, risk, classification, usecases.ScopeToken, auditAction, recovery)
	meta.PrincipalKinds = []usecases.PrincipalKind{usecases.PrincipalCapabilityToken}
	meta.TokenKind = tokenKind
	meta.SupportedSurfaces = []usecases.Surface{usecases.SurfacePrivateUI}
	meta.DefaultSurfaces = []usecases.Surface{usecases.SurfacePrivateUI}
	return meta
}

type invitationProofCheckUseCaseResult struct {
	Valid bool   `json:"valid"`
	Email string `json:"email,omitempty"`
}

type invitationProofCompleteUseCaseInput struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

type invitationProofCompleteUseCaseResult struct {
	WorkspaceID        ident.WorkspaceID `json:"workspaceId"`
	SessionSecret      string            `json:"sessionSecret"`
	CSRFSecret         string            `json:"csrfSecret"`
	ExpiresAt          time.Time         `json:"expiresAt"`
	NotificationFailed bool              `json:"notificationFailed"`
}

type invitationLandingCheckUseCaseInput struct {
	Token         string `json:"token"`
	SessionSecret string `json:"sessionSecret,omitempty"`
}

type invitationLandingCheckUseCaseResult struct {
	Valid         bool      `json:"valid"`
	Email         string    `json:"email,omitempty"`
	WorkspaceName string    `json:"workspaceName,omitempty"`
	Role          string    `json:"role,omitempty"`
	ExpiresAt     time.Time `json:"expiresAt,omitempty"`
	Authenticated bool      `json:"authenticated"`
}

type invitationLandingRegisterUseCaseResult struct {
	Sent      bool      `json:"sent"`
	Email     string    `json:"email"`
	Secret    string    `json:"secret"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type invitationContinuationBeginUseCaseInput struct {
	Token         string `json:"token"`
	SessionSecret string `json:"sessionSecret,omitempty"`
	CSRFSecret    string `json:"csrfSecret,omitempty"`
}

type invitationContinuationBeginUseCaseResult struct {
	HandoffToken   string    `json:"handoffToken"`
	HandoffBinding string    `json:"handoffBinding"`
	ExpiresAt      time.Time `json:"expiresAt"`
}

type invitationContinuationCheckUseCaseInput struct {
	HandoffToken   string `json:"handoffToken"`
	HandoffBinding string `json:"handoffBinding"`
	SessionSecret  string `json:"sessionSecret,omitempty"`
}

type invitationContinuationCheckUseCaseResult struct {
	Email         string `json:"email"`
	WorkspaceName string `json:"workspaceName"`
	Role          string `json:"role"`
	WorkspaceID   int64  `json:"workspaceId"`
}

type invitationContinuationAcceptUseCaseInput struct {
	HandoffToken   string `json:"handoffToken"`
	HandoffBinding string `json:"handoffBinding"`
	SessionSecret  string `json:"sessionSecret,omitempty"`
	CSRFSecret     string `json:"csrfSecret,omitempty"`
}

type invitationContinuationAcceptUseCaseResult struct {
	WorkspaceID        int64 `json:"workspaceId"`
	NotificationFailed bool  `json:"notificationFailed"`
}

// InvitationTokenUseCases registers token-scoped invitation proof, landing,
// and continuation use cases. The transport verifies the capability token and
// attaches a matching usecases.VerifiedToken; these handlers own no workspace
// permission and never consult workspace membership.
func InvitationTokenUseCases(s *ident.Service) ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("invitation token use cases require the identity service")
	}
	descriptors := make([]*usecases.Descriptor, 0, 7)
	add := func(descriptor *usecases.Descriptor, err error) error {
		if err != nil {
			return err
		}
		descriptors = append(descriptors, descriptor)
		return nil
	}

	descriptor, err := usecases.Define(
		invitationTokenMeta("invitation_proof_check_v1", "Check invitation email proof",
			"Report whether an invitation email-proof token is usable without consuming it.",
			invitationProofTokenKind, usecases.RiskRead, usecases.OrdinaryAction(), "invitation.proof.check", ""),
		func(ctx context.Context, ex usecases.Execution, input struct {
			Token string `json:"token"`
		}) (usecases.Reply[invitationProofCheckUseCaseResult], error) {
			if input.Token == "" {
				return usecases.Reply[invitationProofCheckUseCaseResult]{}, invalidUseCaseInput("token is required")
			}
			invitation, err := s.InvitationForEmailVerification(ctx, input.Token)
			if errors.Is(err, ident.ErrInvalidInvitation) {
				return usecases.Reply[invitationProofCheckUseCaseResult]{
					Data: invitationProofCheckUseCaseResult{Valid: false}, Summary: "Invitation proof is unavailable.",
					Reference: &usecases.Reference{Type: "invitation", ID: ex.Token.Subject},
				}, nil
			}
			if err != nil {
				return usecases.Reply[invitationProofCheckUseCaseResult]{}, err
			}
			return usecases.Reply[invitationProofCheckUseCaseResult]{
				Data:      invitationProofCheckUseCaseResult{Valid: true, Email: invitation.Email},
				Summary:   "Invitation proof is valid.",
				Reference: &usecases.Reference{Type: "invitation", ID: invitation.ID.String(), Title: invitation.Email},
			}, nil
		},
		uiBinding(http.MethodPost, "/invitations/proof/check", http.StatusOK, decodeInvitationProofCheckUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		invitationTokenMeta("invitation_proof_complete_v1", "Complete invitation email proof",
			"Create the invited local account, accept the invitation, and open a new session. Session secrets are returned once.",
			invitationProofTokenKind, usecases.RiskWrite, usecases.OrdinaryAction(), "invitation.proof.complete", "Revoke the created session and remove the invited membership."),
		func(ctx context.Context, ex usecases.Execution, input invitationProofCompleteUseCaseInput) (usecases.Reply[invitationProofCompleteUseCaseResult], error) {
			if input.Token == "" || input.Password == "" {
				return usecases.Reply[invitationProofCompleteUseCaseResult]{}, invalidUseCaseInput("token and password are required")
			}
			if _, err := s.InvitationForEmailVerification(ctx, input.Token); errors.Is(err, ident.ErrInvalidInvitation) {
				return usecases.Reply[invitationProofCompleteUseCaseResult]{}, ident.ErrInvalidInvitation
			} else if err != nil {
				return usecases.Reply[invitationProofCompleteUseCaseResult]{}, err
			}
			audit := ident.AuditContext{RequestID: ex.RequestID}
			userID, workspaceID, err := s.CreateInvitedLocalUser(ctx, input.Token, input.Password, audit)
			notificationFailed := errors.Is(err, ident.ErrMembershipNotification) && userID != 0
			if err != nil && !notificationFailed {
				return usecases.Reply[invitationProofCompleteUseCaseResult]{}, err
			}
			session, err := s.CreateSession(ctx, userID, "local", "", 0, audit)
			if err != nil {
				return usecases.Reply[invitationProofCompleteUseCaseResult]{}, fmt.Errorf("create invited session: %w", err)
			}
			return usecases.Reply[invitationProofCompleteUseCaseResult]{
				Data: invitationProofCompleteUseCaseResult{
					WorkspaceID: workspaceID, SessionSecret: session.Secret, CSRFSecret: session.CSRFSecret,
					ExpiresAt: session.ExpiresAt, NotificationFailed: notificationFailed,
				},
				Summary:   "Completed invitation proof.",
				Reference: &usecases.Reference{Type: "workspace", ID: workspaceID.String(), WorkspaceID: int64(workspaceID)},
			}, nil
		},
		uiBinding(http.MethodPost, "/invitations/proof/complete", http.StatusOK, decodeInvitationProofCompleteUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		invitationTokenMeta("invitation_landing_check_v1", "Check invitation link",
			"Peek at an invitation link without consuming it and report the offer shown on the landing page.",
			invitationLinkTokenKind, usecases.RiskRead, usecases.OrdinaryAction(), "invitation.landing.check", ""),
		func(ctx context.Context, ex usecases.Execution, input invitationLandingCheckUseCaseInput) (usecases.Reply[invitationLandingCheckUseCaseResult], error) {
			if input.Token == "" {
				return usecases.Reply[invitationLandingCheckUseCaseResult]{}, invalidUseCaseInput("token is required")
			}
			invitation, err := s.InvitationForSecret(ctx, input.Token)
			if errors.Is(err, ident.ErrInvalidInvitation) {
				return usecases.Reply[invitationLandingCheckUseCaseResult]{
					Data: invitationLandingCheckUseCaseResult{Valid: false}, Summary: "Invitation link is unavailable.",
					Reference: &usecases.Reference{Type: "invitation", ID: ex.Token.Subject},
				}, nil
			}
			if err != nil {
				return usecases.Reply[invitationLandingCheckUseCaseResult]{}, err
			}
			authenticated := false
			if input.SessionSecret != "" {
				if _, err := s.AuthenticateSession(ctx, input.SessionSecret); err == nil {
					authenticated = true
				}
			}
			return usecases.Reply[invitationLandingCheckUseCaseResult]{
				Data: invitationLandingCheckUseCaseResult{
					Valid: true, Email: invitation.Email, WorkspaceName: invitation.WorkspaceName,
					Role: string(invitation.Role), ExpiresAt: invitation.ExpiresAt, Authenticated: authenticated,
				},
				Summary:   "Read invitation link.",
				Reference: &usecases.Reference{Type: "invitation", ID: invitation.ID.String(), Title: invitation.Email},
			}, nil
		},
		uiBinding(http.MethodPost, "/invitations/landing/check", http.StatusOK, decodeInvitationLandingCheckUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	// Registration from an invitation link remains on the legacy handler until
	// the use case owns email delivery configuration.
	descriptor, err = usecases.Define(
		invitationTokenMeta("invitation_landing_register_v1", "Register from invitation link",
			"Start email verification for an invited account and return the verification link secret once.",
			invitationLinkTokenKind, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryExternalDelivery), "invitation.landing.register", "The verification link expires without accepting the invitation."),
		func(ctx context.Context, ex usecases.Execution, input struct {
			Token string `json:"token"`
		}) (usecases.Reply[invitationLandingRegisterUseCaseResult], error) {
			if input.Token == "" {
				return usecases.Reply[invitationLandingRegisterUseCaseResult]{}, invalidUseCaseInput("token is required")
			}
			if _, err := s.InvitationForSecret(ctx, input.Token); err != nil {
				return usecases.Reply[invitationLandingRegisterUseCaseResult]{}, err
			}
			verification, err := s.BeginInvitationEmailVerification(ctx, input.Token)
			if err != nil {
				return usecases.Reply[invitationLandingRegisterUseCaseResult]{}, err
			}
			return usecases.Reply[invitationLandingRegisterUseCaseResult]{
				Data:      invitationLandingRegisterUseCaseResult{Sent: true, Email: verification.Email, Secret: verification.Secret, ExpiresAt: verification.ExpiresAt},
				Summary:   "Started invitation email verification.",
				Reference: &usecases.Reference{Type: "invitation", ID: ex.Token.Subject, Title: verification.Email},
			}, nil
		})
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		invitationTokenMeta("invitation_continue_begin_v1", "Begin invitation continuation",
			"Issue an opaque return handoff for a live invitation link.",
			invitationLinkTokenKind, usecases.RiskWrite, usecases.OrdinaryAction(), "invitation.continue.begin", "The handoff expires on its own."),
		func(ctx context.Context, ex usecases.Execution, input invitationContinuationBeginUseCaseInput) (usecases.Reply[invitationContinuationBeginUseCaseResult], error) {
			if input.Token == "" {
				return usecases.Reply[invitationContinuationBeginUseCaseResult]{}, invalidUseCaseInput("token is required")
			}
			if input.SessionSecret != "" {
				if session, err := s.AuthenticateSession(ctx, input.SessionSecret); err == nil {
					if input.CSRFSecret == "" || !s.VerifyCSRF(ctx, session.ID, input.CSRFSecret) {
						return usecases.Reply[invitationContinuationBeginUseCaseResult]{}, ident.ErrForbidden
					}
				}
			}
			handoff, err := s.BeginInvitationReturn(ctx, input.Token)
			if err != nil {
				return usecases.Reply[invitationContinuationBeginUseCaseResult]{}, err
			}
			return usecases.Reply[invitationContinuationBeginUseCaseResult]{
				Data:      invitationContinuationBeginUseCaseResult{HandoffToken: handoff.Token, HandoffBinding: handoff.Binding, ExpiresAt: handoff.ExpiresAt},
				Summary:   "Started invitation continuation.",
				Reference: &usecases.Reference{Type: "invitation", ID: ex.Token.Subject},
			}, nil
		},
		uiBinding(http.MethodPost, "/invitations/continue/begin", http.StatusOK, decodeInvitationContinueBeginUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		invitationTokenMeta("invitation_continue_check_v1", "Check invitation continuation",
			"Read the invitation offer for a valid return handoff and signed-in invitee without consuming it.",
			invitationHandoffTokenKind, usecases.RiskRead, usecases.OrdinaryAction(), "invitation.continue.check", ""),
		func(ctx context.Context, ex usecases.Execution, input invitationContinuationCheckUseCaseInput) (usecases.Reply[invitationContinuationCheckUseCaseResult], error) {
			if input.HandoffToken == "" || input.HandoffBinding == "" || input.SessionSecret == "" {
				return usecases.Reply[invitationContinuationCheckUseCaseResult]{}, invalidUseCaseInput("handoffToken, handoffBinding, and sessionSecret are required")
			}
			invitation, err := s.InvitationForReturn(ctx, input.HandoffToken, input.HandoffBinding)
			if err != nil {
				return usecases.Reply[invitationContinuationCheckUseCaseResult]{}, err
			}
			if _, err := s.AuthenticateSession(ctx, input.SessionSecret); err != nil {
				return usecases.Reply[invitationContinuationCheckUseCaseResult]{}, err
			}
			return usecases.Reply[invitationContinuationCheckUseCaseResult]{
				Data: invitationContinuationCheckUseCaseResult{
					Email: invitation.Email, WorkspaceName: invitation.WorkspaceName,
					Role: string(invitation.Role), WorkspaceID: int64(invitation.WorkspaceID),
				},
				Summary:   "Read invitation continuation offer.",
				Reference: &usecases.Reference{Type: "invitation", ID: invitation.ID.String(), Title: invitation.Email, WorkspaceID: int64(invitation.WorkspaceID)},
			}, nil
		},
		uiBinding(http.MethodPost, "/invitations/continue/check", http.StatusOK, decodeInvitationContinueCheckUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		invitationTokenMeta("invitation_continue_accept_v1", "Accept invitation continuation",
			"Join the signed-in invitee to the inviting workspace using a return handoff and CSRF token.",
			invitationHandoffTokenKind, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy), "invitation.continue.accept", "Remove the joined membership."),
		func(ctx context.Context, ex usecases.Execution, input invitationContinuationAcceptUseCaseInput) (usecases.Reply[invitationContinuationAcceptUseCaseResult], error) {
			if input.HandoffToken == "" || input.HandoffBinding == "" || input.SessionSecret == "" || input.CSRFSecret == "" {
				return usecases.Reply[invitationContinuationAcceptUseCaseResult]{}, invalidUseCaseInput("handoffToken, handoffBinding, sessionSecret, and csrfSecret are required")
			}
			if _, err := s.InvitationForReturn(ctx, input.HandoffToken, input.HandoffBinding); err != nil {
				return usecases.Reply[invitationContinuationAcceptUseCaseResult]{}, err
			}
			session, err := s.AuthenticateSession(ctx, input.SessionSecret)
			if err != nil {
				return usecases.Reply[invitationContinuationAcceptUseCaseResult]{}, err
			}
			if !s.VerifyCSRF(ctx, session.ID, input.CSRFSecret) {
				return usecases.Reply[invitationContinuationAcceptUseCaseResult]{}, ident.ErrForbidden
			}
			workspaceID, err := s.AcceptInvitationReturn(ctx, input.HandoffToken, input.HandoffBinding, session.UserID, ident.AuditContext{RequestID: ex.RequestID})
			notificationFailed := errors.Is(err, ident.ErrMembershipNotification)
			if err != nil && !notificationFailed {
				return usecases.Reply[invitationContinuationAcceptUseCaseResult]{}, err
			}
			return usecases.Reply[invitationContinuationAcceptUseCaseResult]{
				Data:      invitationContinuationAcceptUseCaseResult{WorkspaceID: int64(workspaceID), NotificationFailed: notificationFailed},
				Summary:   "Accepted invitation continuation.",
				Reference: &usecases.Reference{Type: "workspace", ID: workspaceID.String(), WorkspaceID: int64(workspaceID)},
			}, nil
		},
		uiBinding(http.MethodPost, "/invitations/continue/accept", http.StatusOK, decodeInvitationContinueAcceptUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	return descriptors, nil
}
