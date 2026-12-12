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
	return router.Register(spec, map[string]http.HandlerFunc{
		"getOpenAPI": h.openAPI, "loginLocal": h.login, "logoutLocal": h.logout,
		"mfaLoginPasskey": h.mfaLoginPasskey, "mfaPasskeyComplete": h.mfaPasskeyComplete,
		"mfaPasskeyOptions": h.mfaPasskeyOptions, "mfaPasskeyRemove": h.mfaPasskeyRemove,
		"mfaLoginRecovery": h.mfaLoginRecovery, "mfaStatus": h.mfaStatus,
		"mfaLoginTOTP": h.mfaLoginTOTP, "mfaTotpRemove": h.mfaTotpRemove,
		"mfaTotpComplete": h.mfaTotpComplete, "mfaTotpEnroll": h.mfaTotpEnroll,
		"listRecoverableWorkspaces": h.workspaceRecovery, "restoreWorkspace": h.workspaceRecovery,
		"listSessions": h.listSessions, "revokeSession": h.revokeSession,
		"previewWorkspaceDeletion": h.workspaceDeletion, "scheduleWorkspaceDeletion": h.workspaceDeletion,
		"deleteWorkspace": h.workspaceDeletion, "cancelWorkspaceDeletion": h.workspaceDeletion,
		"exportWorkspace": h.exportWorkspace,
		"listInvitations": h.listInvitations, "createInvitation": h.createInvitation,
		"revokeInvitation": h.revokeInvitation, "resendInvitation": h.resendInvitation,
		"reviewManagedConnection": h.managedConnection, "applyManagedConnection": h.managedConnection,
		"removeManagedConnection": h.managedConnection,
		"getManagedGrants":        h.getManagedGrants, "updateManagedGrants": h.updateManagedGrants,
		"getManagedLimits": h.getManagedLimits, "updateManagedLimits": h.updateManagedLimits,
		"getManagedLimitsRevision": h.getManagedLimitsRevision,
		"applyManagementPreset":    h.applyManagementPreset, "previewManagementPreset": h.previewManagementPreset,
		"getOwnManagementGrants": h.getOwnManagementGrants, "resolveManagedGrants": h.resolveManagedGrants,
		"getOwnManagedLimits":   h.getManagedLimits,
		"listManagementPresets": h.listManagementPresets, "createManagementPreset": h.saveManagementPreset,
		"updateManagementPreset": h.saveManagementPreset, "deleteManagementPreset": h.deleteManagementPreset,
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
	})
}
