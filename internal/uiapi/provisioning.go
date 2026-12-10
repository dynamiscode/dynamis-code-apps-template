package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type provisioningRoleJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type provisioningContextJSON struct {
	WorkspaceID  int64                  `json:"workspaceId"`
	Endpoint     string                 `json:"endpoint"`
	DefaultRole  string                 `json:"defaultRoleId"`
	CanViewRoles bool                   `json:"canViewRoles"`
	Roles        []provisioningRoleJSON `json:"roles"`
}

type provisioningResultJSON struct {
	Secret        string `json:"secret,omitempty"`
	Revoked       bool   `json:"revoked,omitempty"`
	DefaultRoleID string `json:"defaultRoleId,omitempty"`
}

// provisioningActor gates every provisioning operation on a live session and
// the current provisioning:manage permission; the identity service rechecks
// the same permission inside each SCIM transaction.
func (h *Handler) provisioningActor(w http.ResponseWriter, r *http.Request, mutation bool) (identity.Session, identity.Principal, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Session{}, identity.Principal{}, false
	}
	workspaceID, ok := parseProvisioningWorkspaceID(w, r)
	if !ok {
		return identity.Session{}, identity.Principal{}, false
	}
	if mutation && !h.accountCSRF(w, r, session) {
		return identity.Session{}, identity.Principal{}, false
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.SCIMManage)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "provisioning-denied", "The requested workspace is not available.", requestID(r))
		return identity.Session{}, identity.Principal{}, false
	}
	return session, principal, true
}

func parseProvisioningWorkspaceID(w http.ResponseWriter, r *http.Request) (identity.WorkspaceID, bool) {
	parsed, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return 0, false
	}
	return identity.WorkspaceID(parsed), true
}

func (h *Handler) provisioningAudit(r *http.Request) identity.AuditContext {
	return identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
}

func (h *Handler) scimEndpoint(workspaceID identity.WorkspaceID) string {
	base := strings.TrimRight(strings.TrimSpace(h.provisioningPublicURL), "/")
	if base == "" {
		base = strings.TrimRight(h.origin, "/")
	}
	return base + "/scim/v2/" + url.PathEscape(workspaceID.String())
}

func (h *Handler) canViewRoles(r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) bool {
	for _, permission := range []identity.Permission{
		identity.RolesRead, identity.RolesCreate, identity.RolesUpdate, identity.RolesDelete, identity.RolesAssign,
	} {
		if _, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permission); err == nil {
			return true
		}
	}
	return false
}

// workspaceProvisioning serves the legacy read: the SCIM endpoint URL, the
// delegable default-role choices with the configured selection, and whether
// the Roles settings are visible. The credential itself never appears here.
func (h *Handler) workspaceProvisioning(w http.ResponseWriter, r *http.Request) {
	session, principal, ok := h.provisioningActor(w, r, false)
	if !ok {
		return
	}
	ctx := r.Context()
	defaultRole, err := h.identity.GetSCIMDefaultRole(ctx, principal)
	if err != nil {
		h.provisioningProblem(w, r, err, "scim-failed", "Unable to load SCIM provisioning settings.")
		return
	}
	listed, err := h.identity.ListSCIMDefaultRoles(ctx, principal)
	if err != nil {
		h.provisioningProblem(w, r, err, "scim-failed", "Unable to load SCIM provisioning settings.")
		return
	}
	roles := make([]provisioningRoleJSON, 0, len(listed))
	for _, role := range listed {
		roles = append(roles, provisioningRoleJSON{ID: string(role.ID), Name: role.Name})
	}
	writeJSON(w, http.StatusOK, provisioningContextJSON{
		WorkspaceID:  int64(principal.WorkspaceID),
		Endpoint:     h.scimEndpoint(principal.WorkspaceID),
		DefaultRole:  string(defaultRole),
		CanViewRoles: h.canViewRoles(r, session, principal.WorkspaceID),
		Roles:        roles,
	})
}

func (h *Handler) provisioningProblem(w http.ResponseWriter, r *http.Request, err error, code, detail string) {
	if errors.Is(err, identity.ErrForbidden) {
		writeProblem(w, http.StatusForbidden, "forbidden", "The requested SCIM action is not available.", requestID(r))
		return
	}
	writeProblem(w, http.StatusUnprocessableEntity, code, detail, requestID(r))
}

func (h *Handler) decodeProvisioningBody(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return false
	}
	return true
}

// createProvisioningCredential mints a new SCIM credential, rotating and
// immediately revoking the previous one (legacy create semantics). The
// secret is returned exactly once, in this response only.
func (h *Handler) createProvisioningCredential(w http.ResponseWriter, r *http.Request) {
	_, principal, ok := h.provisioningActor(w, r, true)
	if !ok {
		return
	}
	var body struct{}
	if !h.decodeProvisioningBody(w, r, &body) {
		return
	}
	token, err := h.identity.CreateSCIMToken(r.Context(), principal, h.provisioningAudit(r))
	if err != nil {
		h.provisioningProblem(w, r, err, "scim-create-failed", "The SCIM credential could not be created.")
		return
	}
	writeJSON(w, http.StatusOK, provisioningResultJSON{Secret: token.Secret})
}

func (h *Handler) revokeProvisioningCredential(w http.ResponseWriter, r *http.Request) {
	_, principal, ok := h.provisioningActor(w, r, true)
	if !ok {
		return
	}
	var body struct {
		Confirm bool `json:"confirm"`
	}
	if !h.decodeProvisioningBody(w, r, &body) {
		return
	}
	if !body.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "confirmation-required", "Confirm credential revocation to continue.", requestID(r))
		return
	}
	if err := h.identity.RevokeSCIMToken(r.Context(), principal, h.provisioningAudit(r)); err != nil {
		h.provisioningProblem(w, r, err, "scim-revoke-failed", "The SCIM credential could not be revoked.")
		return
	}
	writeJSON(w, http.StatusOK, provisioningResultJSON{Revoked: true})
}

func (h *Handler) setProvisioningDefaultRole(w http.ResponseWriter, r *http.Request) {
	_, principal, ok := h.provisioningActor(w, r, true)
	if !ok {
		return
	}
	var body struct {
		RoleID string `json:"roleId"`
	}
	if !h.decodeProvisioningBody(w, r, &body) {
		return
	}
	roleID := identity.WorkspaceRoleID(strings.TrimSpace(body.RoleID))
	if err := h.identity.SetSCIMDefaultRole(r.Context(), principal, roleID, h.provisioningAudit(r)); err != nil {
		h.provisioningProblem(w, r, err, "scim-invalid-action", "The requested SCIM action is invalid.")
		return
	}
	writeJSON(w, http.StatusOK, provisioningResultJSON{DefaultRoleID: string(roleID)})
}
