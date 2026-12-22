package core

import (
	"fmt"
	"net/http"

	"example.com/dynamis-code/apps-template/api"
	httpapi "example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	"example.com/dynamis-code/apps-template/internal/webhooks"
)

// useCasePublicAPIOperations are registered by the use-case registry adapter.
// Core keeps their OpenAPI documentation but no longer mounts legacy handlers.
var useCasePublicAPIOperations = map[string]bool{
	"listRecoverableWorkspaces": true,
	"restoreWorkspace":          true,
	"previewWorkspaceDeletion":  true,
	"scheduleWorkspaceDeletion": true,
	"deleteWorkspace":           true,
	"cancelWorkspaceDeletion":   true,
	"exportWorkspace":           true,
	"reviewManagedConnection":   true,
	"applyManagedConnection":    true,
	"removeManagedConnection":   true,
	"getManagedGrants":          true,
	"updateManagedGrants":       true,
	"getManagedLimits":          true,
	"updateManagedLimits":       true,
	"getManagedLimitsRevision":  true,
	"applyManagementPreset":     true,
	"previewManagementPreset":   true,
	"getOwnManagementGrants":    true,
	"resolveManagedGrants":      true,
	"getOwnManagedLimits":       true,
	"listManagementPresets":     true,
	"createManagementPreset":    true,
	"updateManagementPreset":    true,
	"deleteManagementPreset":    true,
	// Identity, scheduling, and webhook descriptors own these public API paths.
	"listInvitations": true, "revokeInvitation": true,
	"listMembers": true, "changeMemberRole": true, "removeMember": true,
	"listMemberWorkspaceRoles": true, "setMemberWorkspaceRoles": true,
	"listMemberTokens": true, "createMemberToken": true, "updateMemberToken": true, "revokeMemberToken": true,
	"transferOwnership": true, "applyWorkspaceRoleChange": true, "previewWorkspaceRoleChange": true,
	"listWorkspaceRoleCatalog": true, "listWorkspaceRoles": true, "getWorkspaceRole": true,
	"createSCIMToken": true, "revokeSCIMToken": true,
	"listTokens": true, "createToken": true, "updateToken": true, "revokeToken": true,
	"listSchedulingResources": true, "createSchedulingResource": true, "updateSchedulingResource": true,
	"setSchedulingWorkingHours": true, "setSchedulingTimeZone": true,
	"listWebhooks": true, "createWebhook": true, "deleteWebhook": true,
	"listWebhookDeliveries": true, "rotateWebhookSecret": true,
}

func Register(router *httpapi.Router, identityService *identity.Service, webhookService *webhooks.Service, schedulingService *scheduling.Service, portabilityService *portability.Service, managedEmailService ManagedEmailService) error {
	if router == nil {
		return fmt.Errorf("register Core HTTP: router is required")
	}
	spec, err := api.Compose("core")
	if err != nil {
		return err
	}
	base := router.Core()
	h := &handler{
		db: base.DB, identity: identityService, oidc: base.OIDC, cfg: base.Config,
		logger: base.Logger, portability: portabilityService, publicURL: base.PublicURL,
		mailer: base.Mailer, managedEmail: managedEmailService, webhooks: webhookService,
		scheduling: schedulingService, router: router,
	}
	if intake, ok := managedEmailService.(resendWebhookIntake); ok {
		if err := router.Handle("POST /webhooks/resend/{endpointToken}", resendWebhook(intake)); err != nil {
			return err
		}
	}
	return router.RegisterExcept(spec, map[string]http.HandlerFunc{
		"getOpenAPI": h.openAPI, "loginLocal": h.login, "logoutLocal": h.logout,
		"mfaLoginPasskey": h.mfaLoginPasskey, "mfaPasskeyComplete": h.mfaPasskeyComplete,
		"mfaPasskeyOptions": h.mfaPasskeyOptions, "mfaPasskeyRemove": h.mfaPasskeyRemove,
		"mfaLoginRecovery": h.mfaLoginRecovery, "mfaStatus": h.mfaStatus,
		"mfaLoginTOTP": h.mfaLoginTOTP, "mfaTotpRemove": h.mfaTotpRemove,
		"mfaTotpComplete": h.mfaTotpComplete, "mfaTotpEnroll": h.mfaTotpEnroll,
		"listSessions": h.listSessions, "revokeSession": h.revokeSession,
		"listInvitations": h.listInvitations, "createInvitation": h.createInvitation,
		"revokeInvitation": h.revokeInvitation, "resendInvitation": h.resendInvitation,
		"listMembers": h.listMembers, "changeMemberRole": h.changeMemberRole, "removeMember": h.removeMember,
		"listMemberWorkspaceRoles": h.listMemberWorkspaceRoles, "setMemberWorkspaceRoles": h.setMemberWorkspaceRoles,
		"listMemberTokens": h.listMemberTokens, "createMemberToken": h.createMemberToken,
		"updateMemberToken": h.updateMemberToken, "revokeMemberToken": h.revokeMemberToken,
		"transferOwnership": h.transferOwnership, "applyWorkspaceRoleChange": h.applyWorkspaceRoleChange,
		"previewWorkspaceRoleChange": h.previewWorkspaceRoleChange,
		"listWorkspaceRoleCatalog":   h.listWorkspaceRoleCatalog,
		"listWorkspaceRoles":         h.listWorkspaceRoles, "getWorkspaceRole": h.getWorkspaceRole,
		"listSchedulingResources": h.listSchedulingResources, "createSchedulingResource": h.createSchedulingResource,
		"updateSchedulingResource": h.updateSchedulingResource, "setSchedulingWorkingHours": h.setSchedulingWorkingHours,
		"setSchedulingTimeZone": h.setSchedulingTimeZone,
		"createSCIMToken":       h.createSCIMToken, "revokeSCIMToken": h.revokeSCIMToken,
		"listTokens": h.listTokens, "createToken": h.createToken, "updateToken": h.updateToken, "revokeToken": h.revokeToken,
		"listWebhooks": h.listWebhooks, "createWebhook": h.createWebhook, "deleteWebhook": h.deleteWebhook,
		"listWebhookDeliveries": h.listWebhookDeliveries, "rotateWebhookSecret": h.rotateWebhookSecret,
		"getLiveness": h.liveness, "getReadiness": h.readiness,
		"listSCIMGroups": h.listSCIMGroups, "getSCIMGroup": h.getSCIMGroup,
		"patchSCIMGroup": h.patchSCIMGroup, "listSCIMUsers": h.listSCIMUsers,
		"createSCIMUser": h.createSCIMUser, "getSCIMUser": h.getSCIMUser,
		"patchSCIMUser": h.patchSCIMUser, "deleteSCIMUser": h.deleteSCIMUser,
	}, useCasePublicAPIOperations)
}
