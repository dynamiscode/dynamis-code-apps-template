package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
)

type roleSettingsData struct {
	Page                            viewmodel.PageData
	Roles                           []identity.WorkspaceRole
	Catalog                         []identity.RoleCatalogEntry
	Change                          identity.RoleChange
	Impact                          *identity.RoleImpact
	Search                          string
	PageNumber                      int
	Message                         string
	CanCreate, CanUpdate, CanDelete bool
}

type roleCatalogGroup struct {
	Name    string
	Entries []identity.RoleCatalogEntry
}

func (d roleSettingsData) catalogGroups() []roleCatalogGroup {
	groups := make([]roleCatalogGroup, 0)
	indexes := make(map[string]int)
	for _, entry := range d.Catalog {
		index, ok := indexes[entry.Group]
		if !ok {
			index = len(groups)
			indexes[entry.Group] = index
			groups = append(groups, roleCatalogGroup{Name: entry.Group})
		}
		groups[index].Entries = append(groups[index].Entries, entry)
	}
	return groups
}

func (d roleSettingsData) groupSelected(group roleCatalogGroup) bool {
	for _, entry := range group.Entries {
		if d.hasPermission(entry.Permission) {
			return true
		}
	}
	return false
}

func (d roleSettingsData) catalogLabel(kind, value string) string {
	key := "roles." + kind + "." + value
	label := d.Page.T(key)
	if label == key {
		return strings.ReplaceAll(value, "_", " ")
	}
	return label
}

func (d roleSettingsData) selectedParent(id identity.WorkspaceRoleID) bool {
	for _, parent := range d.Change.Draft.ParentIDs {
		if parent == id {
			return true
		}
	}
	return false
}
func grantValue(grant identity.RoleGrant) string {
	parts := []string{string(grant.Permission)}
	for _, condition := range grant.Conditions {
		parts = append(parts, string(condition))
	}
	return strings.Join(parts, "|")
}
func (d roleSettingsData) selectedGrant(value string) bool {
	for _, grant := range d.Change.Draft.Grants {
		if grantValue(grant) == value {
			return true
		}
	}
	return false
}
func grantOptions(entry identity.RoleCatalogEntry) []identity.RoleGrant {
	options := []identity.RoleGrant{{Permission: entry.Permission}}
	for _, condition := range entry.SupportedConditions {
		count := len(options)
		for i := range count {
			conditions := append([]identity.RoleCondition(nil), options[i].Conditions...)
			conditions = append(conditions, condition)
			options = append(options, identity.RoleGrant{Permission: entry.Permission, Conditions: conditions})
		}
	}
	return options
}
func (d roleSettingsData) lacksRead() bool {
	reads := map[string]bool{}
	for _, entry := range d.Catalog {
		if entry.Action == "read" && d.hasPermission(entry.Permission) {
			reads[entry.Group] = true
		}
	}
	for _, entry := range d.Catalog {
		if entry.Action != "read" && d.hasPermission(entry.Permission) && !reads[entry.Group] {
			return true
		}
	}
	return false
}
func (d roleSettingsData) hasPermission(permission identity.Permission) bool {
	for _, grant := range d.Change.Draft.Grants {
		if grant.Permission == permission {
			return true
		}
	}
	return false
}

func permissionList(permissions []identity.Permission) string {
	values := make([]string, len(permissions))
	for i, permission := range permissions {
		values[i] = string(permission)
	}
	return strings.Join(values, ", ")
}

func (h *Handler) roleSession(writer http.ResponseWriter, request *http.Request, workspaceID identity.WorkspaceID) (identity.Principal, identity.Session, string, bool) {
	session, csrf, ok := h.session(writer, request)
	if !ok {
		return identity.Principal{}, identity.Session{}, "", false
	}
	for _, permission := range []identity.Permission{identity.RolesRead, identity.RolesCreate, identity.RolesUpdate, identity.RolesDelete, identity.RolesAssign} {
		principal, err := h.identity.AuthenticateSessionForWorkspace(request.Context(), cookieValue(request, "session"), workspaceID, permission)
		if err == nil {
			principal.AuthMethod, principal.AuthLevel = session.AuthMethod, session.AuthLevel
			if state, ok := writer.(*localeWriter); ok {
				state.principal = principal
			}
			return principal, session, csrf, true
		}
		if errors.Is(err, identity.ErrMFARequired) {
			if request.Method != http.MethodPost {
				h.beginMFALogin(writer, request, session, request.URL.RequestURI())
				return identity.Principal{}, identity.Session{}, "", false
			}
			break
		}
	}
	if request.Method == http.MethodPost {
		h.renderRoleDraftDenied(writer, request, session)
	} else {
		h.renderError(writer, h.workspaceDenialStatus(request, session.UserID, workspaceID))
	}
	return identity.Principal{}, identity.Session{}, "", false
}

func (h *Handler) renderRoleDraftDenied(writer http.ResponseWriter, request *http.Request, session identity.Session) {
	if err := request.ParseForm(); err != nil {
		h.renderError(writer, http.StatusBadRequest)
		return
	}
	if !h.identity.VerifyCSRF(request.Context(), session.ID, request.FormValue("csrf")) {
		h.renderError(writer, http.StatusForbidden)
		return
	}
	draft, err := json.MarshalIndent(roleChangeFromForm(request), "", "  ")
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	data := viewmodel.PageData{}
	h.localizePage(writer, &data)
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(http.StatusForbidden)
	_ = roleDraftDeniedPage(data, request.PostForm, string(draft)).Render(request.Context(), writer)
}

func roleChangeFromForm(request *http.Request) identity.RoleChange {
	version, _ := strconv.ParseInt(request.FormValue("version"), 10, 64)
	change := identity.RoleChange{Kind: identity.RoleChangeKind(request.FormValue("kind")), RoleID: identity.WorkspaceRoleID(request.FormValue("role_id")), ExpectedVersion: version, Draft: identity.WorkspaceRoleDraft{Name: request.FormValue("name")}}
	for _, parent := range request.Form["parent"] {
		change.Draft.ParentIDs = append(change.Draft.ParentIDs, identity.WorkspaceRoleID(parent))
	}
	for _, value := range request.Form["grant"] {
		parts := strings.Split(value, "|")
		grant := identity.RoleGrant{Permission: identity.Permission(parts[0])}
		for _, condition := range parts[1:] {
			grant.Conditions = append(grant.Conditions, identity.RoleCondition(condition))
		}
		change.Draft.Grants = append(change.Draft.Grants, grant)
	}
	return change
}
func (h *Handler) roleSettings(writer http.ResponseWriter, request *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, session, csrf, ok := h.roleSession(writer, request, workspaceID)
	if !ok {
		return
	}
	data := roleSettingsData{PageNumber: 1, CanCreate: principal.Permissions[identity.RolesCreate], CanUpdate: principal.Permissions[identity.RolesUpdate], CanDelete: principal.Permissions[identity.RolesDelete]}
	var err error
	data.Roles, err = h.identity.ListWorkspaceRoles(request.Context(), principal)
	if err != nil {
		if request.Method == http.MethodPost && errors.Is(err, identity.ErrForbidden) {
			h.renderRoleDraftDenied(writer, request, session)
		} else if errors.Is(err, identity.ErrForbidden) {
			h.renderError(writer, http.StatusForbidden)
		} else {
			h.renderError(writer, http.StatusInternalServerError)
		}
		return
	}
	data.Catalog, err = h.identity.ListWorkspaceRoleCatalog(request.Context(), principal)
	if err != nil {
		if request.Method == http.MethodPost && errors.Is(err, identity.ErrForbidden) {
			h.renderRoleDraftDenied(writer, request, session)
		} else if errors.Is(err, identity.ErrForbidden) {
			h.renderError(writer, http.StatusForbidden)
		} else {
			h.renderError(writer, http.StatusInternalServerError)
		}
		return
	}
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	data.Page = viewmodel.PageData{Title: "Roles", NavSection: "settings", NavPage: "roles", CSRF: csrf, Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces}
	roleID := identity.WorkspaceRoleID(request.PathValue("roleId"))
	if roleID != "" && roleID != "new" {
		role, getErr := h.identity.GetWorkspaceRole(request.Context(), principal, roleID)
		if getErr != nil {
			if request.Method == http.MethodPost && (errors.Is(getErr, identity.ErrForbidden) || errors.Is(getErr, identity.ErrNotFound)) {
				h.renderRoleDraftDenied(writer, request, session)
			} else if errors.Is(getErr, identity.ErrForbidden) || errors.Is(getErr, identity.ErrNotFound) {
				h.renderError(writer, http.StatusNotFound)
			} else {
				h.renderError(writer, http.StatusInternalServerError)
			}
			return
		}
		data.Change = identity.RoleChange{Kind: identity.RoleChangeUpdate, RoleID: role.ID, ExpectedVersion: role.Version, Draft: role.WorkspaceRoleDraft}
	} else if roleID == "new" {
		data.Change.Kind = identity.RoleChangeCreate
	}
	if request.Method == http.MethodPost {
		if err = request.ParseForm(); err != nil {
			h.renderError(writer, http.StatusBadRequest)
			return
		}
		if !h.identity.VerifyCSRF(request.Context(), session.ID, request.FormValue("csrf")) {
			h.renderError(writer, http.StatusForbidden)
			return
		}
		data.Change = roleChangeFromForm(request)
		if data.Change.RoleID != roleID && !(data.Change.Kind == identity.RoleChangeCreate && roleID == "new" && data.Change.RoleID == "") {
			h.renderError(writer, http.StatusBadRequest)
			return
		}
		if (data.Change.Kind == identity.RoleChangeCreate && !data.CanCreate) || (data.Change.Kind == identity.RoleChangeUpdate && !data.CanUpdate) || (data.Change.Kind == identity.RoleChangeDelete && !data.CanDelete) {
			h.renderRoleDraftDenied(writer, request, session)
			return
		}
		data.Search = request.FormValue("search")
		data.PageNumber, _ = strconv.Atoi(request.FormValue("page"))
		if data.PageNumber < 1 {
			data.PageNumber = 1
		}
		if request.FormValue("action") == "apply" {
			if request.FormValue("confirm") != "yes" {
				data.Message = "roles.confirm_required"
			} else {
				err = h.identity.ApplyWorkspaceRoleChange(request.Context(), principal, data.Change, request.FormValue("preview_token"), auditContext(request))
				if err == nil {
					h.redirect(writer, request, "/workspaces/"+workspaceID.String()+"/settings/roles")
					return
				}
				if errors.Is(err, identity.ErrRoleConflict) {
					data.Message = "roles.stale"
				} else if errors.Is(err, identity.ErrForbidden) {
					data.Message = "roles.forbidden"
				} else {
					data.Message = "roles.invalid"
				}
			}
		} else {
			impact, previewErr := h.identity.PreviewWorkspaceRoleChange(request.Context(), principal, data.Change, identity.RoleImpactQuery{Search: data.Search, Page: data.PageNumber, Limit: 20})
			if previewErr == nil {
				data.Impact = &impact
			} else if errors.Is(previewErr, identity.ErrRoleConflict) {
				data.Message = "roles.stale"
			} else if errors.Is(previewErr, identity.ErrForbidden) {
				data.Message = "roles.forbidden"
			} else {
				data.Message = "roles.invalid"
			}
		}
	}
	data.Page.FilesEnabled = h.filesEnabled
	data.Page.ClientsEnabled = h.clientsEnabled
	h.localizePage(writer, &data.Page)
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	_ = roleSettingsPage(data).Render(request.Context(), writer)
}
