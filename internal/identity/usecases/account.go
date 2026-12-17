package identityusecases

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	ident "example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func accountUseCaseMeta(id, title, description string, risk usecases.Risk, classification usecases.ActionClassification, auditAction, recovery string) usecases.Meta {
	meta := useCaseMeta(id, title, description, nil, risk, classification, usecases.ScopeSelf, auditAction, recovery)
	meta.PrincipalKinds = []usecases.PrincipalKind{usecases.PrincipalUser}
	return meta
}

type accountProfileView struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Locale      string `json:"locale"`
	Timezone    string `json:"timezone"`
	Theme       string `json:"theme"`
}

func accountProfileViewOf(userID ident.UserID, profile ident.UserProfile) accountProfileView {
	return accountProfileView{
		ID: int64(userID), Email: profile.Email, DisplayName: profile.DisplayName,
		Locale: profile.Locale, Timezone: profile.Timezone, Theme: profile.Theme,
	}
}

type notificationPreferenceView struct {
	Scope            string `json:"scope"`
	NotificationType string `json:"notificationType"`
	Enabled          bool   `json:"enabled"`
}

type accountProfileUseCaseResult struct {
	User                    accountProfileView           `json:"user"`
	NotificationPreferences []notificationPreferenceView `json:"notificationPreferences"`
}

type accountLocaleUseCaseResult struct {
	Locale string `json:"locale"`
}

type accountSecurityUseCaseResult struct {
	Status   ident.MFAStatus `json:"status"`
	Passkeys []ident.Passkey `json:"passkeys"`
}

type accountRecoveryCodesUseCaseResult struct {
	RecoveryCodes []string `json:"recoveryCodes"`
}

type accountSessionView struct {
	ID             string    `json:"id"`
	AuthMethod     string    `json:"authMethod"`
	OIDCProviderID *string   `json:"oidcProviderId"`
	CreatedAt      time.Time `json:"createdAt"`
	ExpiresAt      time.Time `json:"expiresAt"`
}

type accountSessionsUseCaseResult struct {
	CurrentSessionID string               `json:"currentSessionId"`
	Sessions         []accountSessionView `json:"sessions"`
}

type accountSessionRevokeUseCaseInput struct {
	SessionID        string `json:"sessionId"`
	CurrentSessionID string `json:"currentSessionId,omitempty"`
}

type accountSessionRevokeUseCaseResult struct {
	RevokedSessionID      string `json:"revokedSessionId"`
	CurrentSessionRevoked bool   `json:"currentSessionRevoked"`
}

type accountSessionUseCaseInput struct {
	SessionID string `json:"sessionId,omitempty"`
}

type accountProfileUseCaseInput struct {
	DisplayName string `json:"displayName"`
	Locale      string `json:"locale"`
	Timezone    string `json:"timezone"`
	Theme       string `json:"theme"`
}

type accountNotificationUseCaseInput struct {
	NotificationType string `json:"notificationType"`
	Enabled          *bool  `json:"enabled"`
}

type accountPasswordUseCaseInput struct {
	SessionID string `json:"sessionId"`
	Password  string `json:"password"`
}

type accountTOTPCompleteUseCaseInput struct {
	SessionID string `json:"sessionId"`
	Challenge string `json:"challenge"`
	Code      string `json:"code"`
}

type accountPasskeyCompleteUseCaseInput struct {
	SessionID   string          `json:"sessionId"`
	Challenge   string          `json:"challenge"`
	Name        string          `json:"name,omitempty"`
	Attestation json.RawMessage `json:"attestation"`
}

type accountPasskeyRemoveUseCaseInput struct {
	SessionID string `json:"sessionId"`
	PasskeyID string `json:"passkeyId"`
	Password  string `json:"password"`
}

// AccountUseCases registers self-scoped account profile, preference, and
// security use cases. These actions only touch the authenticated actor and
// declare no workspace permission.
func AccountUseCases(s *ident.Service) ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("account use cases require the identity service")
	}
	codec := newRouteCodec(s)
	descriptors := make([]*usecases.Descriptor, 0, 13)
	add := func(descriptor *usecases.Descriptor, err error) error {
		if err != nil {
			return err
		}
		descriptors = append(descriptors, descriptor)
		return nil
	}

	descriptor, err := usecases.Define(
		accountUseCaseMeta("account_profile_get_v1", "Read account profile",
			"Read the authenticated user's profile and stored user-scoped notification preferences.",
			usecases.RiskRead, usecases.OrdinaryAction(), "account.profile.get", ""),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[accountProfileUseCaseResult], error) {
			profile, err := s.GetUserProfile(ctx, ex.Actor.UserID)
			if err != nil {
				return usecases.Reply[accountProfileUseCaseResult]{}, err
			}
			preferences, err := s.GetNotificationPreferences(ctx, ex.Actor.UserID, 0)
			if err != nil {
				return usecases.Reply[accountProfileUseCaseResult]{}, err
			}
			result := accountProfileUseCaseResult{
				User:                    accountProfileViewOf(ex.Actor.UserID, profile),
				NotificationPreferences: make([]notificationPreferenceView, 0, len(preferences)),
			}
			for _, preference := range preferences {
				result.NotificationPreferences = append(result.NotificationPreferences, notificationPreferenceView{
					Scope: preference.Scope, NotificationType: preference.NotificationType, Enabled: preference.Enabled,
				})
			}
			return usecases.Reply[accountProfileUseCaseResult]{
				Data: result, Summary: "Read account profile.",
				Reference: &usecases.Reference{Type: "account", ID: profile.ID},
			}, nil
		},
		uiBinding(http.MethodGet, "/account", http.StatusOK, decodeAccountProfileGetUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		accountUseCaseMeta("account_profile_update_v1", "Update account profile",
			"Update the authenticated user's display name, locale, timezone, and theme.",
			usecases.RiskWrite, usecases.OrdinaryAction(), "account.profile.update", "Restore the previous profile values."),
		func(ctx context.Context, ex usecases.Execution, input accountProfileUseCaseInput) (usecases.Reply[accountProfileView], error) {
			if err := s.UpdateUserProfile(ctx, ex.Actor.UserID, ident.ProfileUpdateInput{
				DisplayName: input.DisplayName, Locale: input.Locale, Timezone: input.Timezone, Theme: input.Theme,
			}, ident.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[accountProfileView]{}, err
			}
			profile, err := s.GetUserProfile(ctx, ex.Actor.UserID)
			if err != nil {
				return usecases.Reply[accountProfileView]{}, err
			}
			return usecases.Reply[accountProfileView]{
				Data:      accountProfileViewOf(ex.Actor.UserID, profile),
				Summary:   "Updated account profile.",
				Reference: &usecases.Reference{Type: "account", ID: profile.ID, Title: profile.Email},
			}, nil
		},
		uiBinding(http.MethodPatch, "/account", http.StatusOK, decodeAccountProfileUpdateUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		accountUseCaseMeta("account_locale_set_v1", "Set account locale",
			"Set or clear the authenticated user's preferred locale.",
			usecases.RiskWrite, usecases.OrdinaryAction(), "account.locale.set", "Restore the previous locale."),
		func(ctx context.Context, ex usecases.Execution, input struct {
			Locale string `json:"locale"`
		}) (usecases.Reply[accountLocaleUseCaseResult], error) {
			if err := s.SetUserLocale(ctx, ex.Actor.UserID, input.Locale, ident.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[accountLocaleUseCaseResult]{}, err
			}
			return usecases.Reply[accountLocaleUseCaseResult]{
				Data: accountLocaleUseCaseResult{Locale: input.Locale}, Summary: "Updated account locale.",
				Reference: &usecases.Reference{Type: "account", ID: ident.UserID(ex.Actor.UserID).String()},
			}, nil
		},
		uiBinding(http.MethodPatch, "/account/locale", http.StatusNoContent, decodeAccountLocaleUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		accountUseCaseMeta("account_notification_preferences_update_v1", "Update account notification preference",
			"Enable or disable one user-scoped notification type for the authenticated user.",
			usecases.RiskWrite, usecases.OrdinaryAction(), "account.notification_preference.update", "Restore the previous preference value."),
		func(ctx context.Context, ex usecases.Execution, input accountNotificationUseCaseInput) (usecases.Reply[map[string]any], error) {
			if input.Enabled == nil || input.NotificationType == "" {
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("notificationType and enabled are required")
			}
			if err := s.SetNotificationPreference(ctx, ex.Actor.UserID, input.NotificationType, *input.Enabled, ident.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{}, Summary: "Updated notification preference.",
				Reference: &usecases.Reference{Type: "account", ID: "notification-preferences"},
			}, nil
		},
		uiBinding(http.MethodPatch, "/account/notification-preferences", http.StatusNoContent, decodeAccountNotificationUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		accountUseCaseMeta("account_security_get_v1", "Read account security",
			"Read the authenticated user's MFA status and active passkeys.",
			usecases.RiskRead, usecases.OrdinaryAction(), "account.security.get", ""),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[accountSecurityUseCaseResult], error) {
			status, err := s.MFAStatus(ctx, ex.Actor.UserID)
			if err != nil {
				return usecases.Reply[accountSecurityUseCaseResult]{}, err
			}
			passkeys, err := s.ListPasskeys(ctx, ex.Actor.UserID)
			if err != nil {
				return usecases.Reply[accountSecurityUseCaseResult]{}, err
			}
			active := make([]ident.Passkey, 0, len(passkeys))
			for _, passkey := range passkeys {
				if passkey.RevokedAt == nil {
					active = append(active, passkey)
				}
			}
			return usecases.Reply[accountSecurityUseCaseResult]{
				Data:      accountSecurityUseCaseResult{Status: status, Passkeys: active},
				Summary:   "Read account security settings.",
				Reference: &usecases.Reference{Type: "account", ID: "security"},
			}, nil
		},
		uiBinding(http.MethodGet, "/account/security", http.StatusOK, decodeAccountSecurityGetUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	mfaWrite := func(id, title, description, auditAction, recovery string) usecases.Meta {
		return accountUseCaseMeta(id, title, description, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategorySecurityControls), auditAction, recovery)
	}
	descriptor, err = usecases.Define(
		mfaWrite("account_totp_start_v1", "Start TOTP enrollment",
			"Begin authenticator-app enrollment for the authenticated user after fresh password verification.",
			"account.mfa.totp.start", "Cancel the enrollment challenge."),
		func(ctx context.Context, ex usecases.Execution, input accountPasswordUseCaseInput) (usecases.Reply[ident.TOTPEnrollment], error) {
			if input.SessionID == "" || input.Password == "" {
				return usecases.Reply[ident.TOTPEnrollment]{}, invalidUseCaseInput("sessionId and password are required")
			}
			enrollment, err := s.BeginTOTPEnrollment(ctx, ex.Actor.UserID, input.SessionID, input.Password, ident.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[ident.TOTPEnrollment]{}, err
			}
			return usecases.Reply[ident.TOTPEnrollment]{
				Data: enrollment, Summary: "Started TOTP enrollment.",
				Reference: &usecases.Reference{Type: "account", ID: "mfa-totp"},
			}, nil
		},
		uiBinding(http.MethodPost, "/account/security/totp/start", http.StatusOK, codec.decodeAccountPasswordUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		mfaWrite("account_totp_complete_v1", "Complete TOTP enrollment",
			"Verify one authenticator code to finish TOTP enrollment and return recovery codes once.",
			"account.mfa.totp.complete", "Remove TOTP from the account."),
		func(ctx context.Context, ex usecases.Execution, input accountTOTPCompleteUseCaseInput) (usecases.Reply[accountRecoveryCodesUseCaseResult], error) {
			if input.SessionID == "" || input.Challenge == "" || input.Code == "" {
				return usecases.Reply[accountRecoveryCodesUseCaseResult]{}, invalidUseCaseInput("sessionId, challenge, and code are required")
			}
			codes, err := s.CompleteTOTPEnrollment(ctx, input.SessionID, input.Challenge, input.Code, ident.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[accountRecoveryCodesUseCaseResult]{}, err
			}
			if codes == nil {
				codes = []string{}
			}
			return usecases.Reply[accountRecoveryCodesUseCaseResult]{
				Data: accountRecoveryCodesUseCaseResult{RecoveryCodes: codes}, Summary: "Completed TOTP enrollment.",
				Reference: &usecases.Reference{Type: "account", ID: "mfa-totp"},
			}, nil
		},
		uiBinding(http.MethodPost, "/account/security/totp/complete", http.StatusOK, codec.decodeAccountTOTPCompleteUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		mfaWrite("account_totp_remove_v1", "Remove TOTP",
			"Remove the authenticator factor after fresh password verification. Revokes the user's sessions.",
			"account.mfa.totp.remove", "Re-enroll an authenticator."),
		func(ctx context.Context, ex usecases.Execution, input accountPasswordUseCaseInput) (usecases.Reply[map[string]any], error) {
			if input.SessionID == "" || input.Password == "" {
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("sessionId and password are required")
			}
			if err := s.RemoveTOTP(ctx, ex.Actor.UserID, input.SessionID, input.Password, ident.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{}, Summary: "Removed TOTP.",
				Reference: &usecases.Reference{Type: "account", ID: "mfa-totp"},
			}, nil
		},
		uiBinding(http.MethodPost, "/account/security/totp/remove", http.StatusNoContent, codec.decodeAccountTOTPRemoveUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		mfaWrite("account_passkey_start_v1", "Start passkey enrollment",
			"Begin WebAuthn passkey enrollment for the authenticated user after fresh password verification.",
			"account.mfa.passkey.start", "Cancel the enrollment challenge."),
		func(ctx context.Context, ex usecases.Execution, input accountPasswordUseCaseInput) (usecases.Reply[ident.PasskeyEnrollment], error) {
			if input.SessionID == "" || input.Password == "" {
				return usecases.Reply[ident.PasskeyEnrollment]{}, invalidUseCaseInput("sessionId and password are required")
			}
			enrollment, err := s.BeginPasskeyEnrollment(ctx, ex.Actor.UserID, input.SessionID, input.Password, ident.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[ident.PasskeyEnrollment]{}, err
			}
			return usecases.Reply[ident.PasskeyEnrollment]{
				Data: enrollment, Summary: "Started passkey enrollment.",
				Reference: &usecases.Reference{Type: "account", ID: "mfa-passkey"},
			}, nil
		},
		uiBinding(http.MethodPost, "/account/security/passkey/start", http.StatusOK, codec.decodeAccountPasswordUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		mfaWrite("account_passkey_complete_v1", "Complete passkey enrollment",
			"Verify a WebAuthn registration attestation to finish passkey enrollment and return recovery codes once.",
			"account.mfa.passkey.complete", "Remove the passkey from the account."),
		func(ctx context.Context, ex usecases.Execution, input accountPasskeyCompleteUseCaseInput) (usecases.Reply[accountRecoveryCodesUseCaseResult], error) {
			if input.SessionID == "" || input.Challenge == "" || len(input.Attestation) == 0 {
				return usecases.Reply[accountRecoveryCodesUseCaseResult]{}, invalidUseCaseInput("sessionId, challenge, and attestation are required")
			}
			request, err := http.NewRequestWithContext(ctx, http.MethodPost, "/", bytes.NewReader(input.Attestation))
			if err != nil {
				return usecases.Reply[accountRecoveryCodesUseCaseResult]{}, invalidUseCaseInput("attestation is invalid")
			}
			request.Header.Set("Content-Type", "application/json")
			codes, err := s.CompletePasskeyEnrollment(ctx, ex.Actor.UserID, input.SessionID, input.Challenge, input.Name, request, ident.AuditContext{RequestID: ex.RequestID})
			if err != nil {
				return usecases.Reply[accountRecoveryCodesUseCaseResult]{}, err
			}
			if codes == nil {
				codes = []string{}
			}
			return usecases.Reply[accountRecoveryCodesUseCaseResult]{
				Data: accountRecoveryCodesUseCaseResult{RecoveryCodes: codes}, Summary: "Completed passkey enrollment.",
				Reference: &usecases.Reference{Type: "account", ID: "mfa-passkey"},
			}, nil
		},
		uiBinding(http.MethodPost, "/account/security/passkey/complete", http.StatusOK, codec.decodeAccountPasskeyCompleteUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		mfaWrite("account_passkey_remove_v1", "Remove passkey",
			"Remove one passkey after fresh password verification. Revokes the user's sessions.",
			"account.mfa.passkey.remove", "Re-enroll a passkey."),
		func(ctx context.Context, ex usecases.Execution, input accountPasskeyRemoveUseCaseInput) (usecases.Reply[map[string]any], error) {
			if input.SessionID == "" || input.PasskeyID == "" || input.Password == "" {
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("sessionId, passkeyId, and password are required")
			}
			if err := s.RemovePasskey(ctx, ex.Actor.UserID, input.SessionID, input.PasskeyID, input.Password, ident.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{}, Summary: "Removed passkey.",
				Reference: &usecases.Reference{Type: "account", ID: "mfa-passkey"},
			}, nil
		},
		uiBinding(http.MethodPost, "/account/security/passkey/remove", http.StatusNoContent, codec.decodeAccountPasskeyRemoveUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		accountUseCaseMeta("account_sessions_list_v1", "List account sessions",
			"List the authenticated user's non-revoked sessions, newest first, with the current session marked.",
			usecases.RiskRead, usecases.OrdinaryAction(), "account.session.list", ""),
		func(ctx context.Context, ex usecases.Execution, input accountSessionUseCaseInput) (usecases.Reply[accountSessionsUseCaseResult], error) {
			sessions, err := s.ListSessions(ctx, ex.Actor.UserID)
			if err != nil {
				return usecases.Reply[accountSessionsUseCaseResult]{}, err
			}
			result := accountSessionsUseCaseResult{CurrentSessionID: input.SessionID, Sessions: make([]accountSessionView, 0, len(sessions))}
			for _, session := range sessions {
				if session.RevokedAt != nil {
					continue
				}
				entry := accountSessionView{
					ID: session.ID, AuthMethod: session.AuthMethod,
					CreatedAt: session.CreatedAt, ExpiresAt: session.ExpiresAt,
				}
				if session.OIDCProviderID != "" {
					provider := session.OIDCProviderID
					entry.OIDCProviderID = &provider
				}
				result.Sessions = append(result.Sessions, entry)
			}
			return usecases.Reply[accountSessionsUseCaseResult]{
				Data: result, Summary: "Listed account sessions.",
				Reference: &usecases.Reference{Type: "account", ID: "sessions"},
			}, nil
		},
		uiBinding(http.MethodGet, "/account/sessions", http.StatusOK, codec.decodeAccountSessionsListUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		mfaWrite("account_session_revoke_v1", "Revoke account session",
			"Revoke one of the authenticated user's own sessions.",
			"account.session.revoke", "Sign in again to create a new session."),
		func(ctx context.Context, ex usecases.Execution, input accountSessionRevokeUseCaseInput) (usecases.Reply[accountSessionRevokeUseCaseResult], error) {
			if input.SessionID == "" {
				return usecases.Reply[accountSessionRevokeUseCaseResult]{}, invalidUseCaseInput("sessionId is required")
			}
			if _, err := s.RevokeSession(ctx, ex.Actor.UserID, input.SessionID, ident.AuditContext{RequestID: ex.RequestID}); err != nil {
				return usecases.Reply[accountSessionRevokeUseCaseResult]{}, err
			}
			return usecases.Reply[accountSessionRevokeUseCaseResult]{
				Data: accountSessionRevokeUseCaseResult{
					RevokedSessionID: input.SessionID, CurrentSessionRevoked: input.CurrentSessionID != "" && input.CurrentSessionID == input.SessionID,
				},
				Summary:   "Revoked account session.",
				Reference: &usecases.Reference{Type: "account", ID: "sessions"},
			}, nil
		},
		uiBinding(http.MethodPost, "/account/sessions/{sessionId}/revoke", http.StatusOK, codec.decodeAccountSessionRevokeUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	return descriptors, nil
}
