package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type workspaceMemberJSON struct {
	ID      int64    `json:"id"`
	ShortID string   `json:"shortId"`
	UserID  int64    `json:"userId"`
	Email   string   `json:"email"`
	Role    string   `json:"role"`
	Created string   `json:"createdAt"`
	Roles   []string `json:"workspaceRoles"`
}

type workspaceMembersContextJSON struct {
	WorkspaceID             int64                 `json:"workspaceId"`
	CurrentUserID           int64                 `json:"currentUserId"`
	CurrentRole             string                `json:"currentRole"`
	Blind                   bool                  `json:"blind"`
	Members                 []workspaceMemberJSON `json:"members"`
	Total                   int                   `json:"total"`
	Page                    int                   `json:"page"`
	Limit                   int                   `json:"limit"`
	CanDelete               bool                  `json:"canDelete"`
	CanTransfer             bool                  `json:"canTransfer"`
	CanAssignWorkspaceRoles bool                  `json:"canAssignWorkspaceRoles"`
	PendingOwnership        string                `json:"pendingOwnership"`
}

type memberActionResultJSON struct {
	OK                  bool `json:"ok"`
	NotificationWarning bool `json:"notificationWarning"`
	RemovedSelf         bool `json:"removedSelf"`
}

func membersWorkspaceID(w http.ResponseWriter, r *http.Request) (identity.WorkspaceID, bool) {
	parsed, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return 0, false
	}
	return identity.WorkspaceID(parsed), true
}

var memberQueryKeys = map[string]bool{
	"q": true, "email": true, "role": true, "sort": true, "page": true, "limit": true,
}

func parseMembersQuery(w http.ResponseWriter, r *http.Request) (search, email, role, sort string, page, limit int, ok bool) {
	fail := func() (string, string, string, string, int, int, bool) {
		writeProblem(w, http.StatusBadRequest, "invalid-members-query", "The member list selection is invalid.", requestID(r))
		return "", "", "", "", 0, 0, false
	}
	query := r.URL.Query()
	for key, entries := range query {
		if !memberQueryKeys[key] || len(entries) != 1 {
			return fail()
		}
	}
	search = strings.TrimSpace(query.Get("q"))
	email = strings.TrimSpace(query.Get("email"))
	if len(email) > 320 || len(search) > 320 {
		return fail()
	}
	role = query.Get("role")
	if role != "" && role != "owner" && role != "admin" && role != "member" {
		return fail()
	}
	sort = query.Get("sort")
	if sort == "" {
		sort = "email"
	}
	switch sort {
	case "email", "-email", "role", "-role", "created_at", "-created_at":
	default:
		return fail()
	}
	page = 1
	if raw := query.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return fail()
		}
		page = n
	}
	limit = 0
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 100 {
			return fail()
		}
		limit = n
	} else if query.Has("page") {
		limit = 25
	}
	return search, email, role, sort, page, limit, true
}

// workspaceMembers serves the members list read, mirroring the legacy page:
// members:read sees the list; members:delete without read is the blind
// removal-only view; neither is denied.
func (h *Handler) workspaceMembers(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := membersWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.MembersRead)
	blind := false
	if err != nil {
		principal, err = h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.MembersDelete)
		if err != nil {
			writeProblem(w, http.StatusForbidden, "members-denied", "The requested workspace is not available.", requestID(r))
			return
		}
		blind = true
	}
	result := workspaceMembersContextJSON{
		WorkspaceID: int64(workspaceID), CurrentUserID: int64(session.UserID),
		CurrentRole: string(principal.Role), Blind: blind,
		Members:                 []workspaceMemberJSON{},
		CanDelete:               principal.Permissions[identity.MembersDelete],
		CanTransfer:             principal.Permissions[identity.OwnershipTransfer],
		CanAssignWorkspaceRoles: principal.Permissions[identity.RolesAssign],
	}
	if blind {
		writeJSON(w, http.StatusOK, result)
		return
	}
	search, email, role, sort, page, limit, ok := parseMembersQuery(w, r)
	if !ok {
		return
	}
	members, err := h.identity.ListMembers(r.Context(), principal)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "members-failed", "Workspace settings could not be loaded.", requestID(r))
		return
	}
	filtered := make([]identity.MemberSummary, 0, len(members))
	for _, member := range members {
		if search != "" && !identity.MemberSearchMatches(member, search) {
			continue
		}
		if email != "" && !strings.Contains(strings.ToLower(member.Email), strings.ToLower(email)) {
			continue
		}
		if role != "" && string(member.Role) != role {
			continue
		}
		filtered = append(filtered, member)
	}
	filtered = identity.SortMembers(filtered, sort)
	total := len(filtered)
	result.Total = total
	result.Page, result.Limit = page, limit
	if limit > 0 {
		from := total
		if page-1 <= total/limit {
			from = (page - 1) * limit
		}
		filtered = filtered[from : from+min(limit, total-from)]
	}
	var roleNames map[identity.WorkspaceRoleID]string
	if principal.Permissions[identity.RolesAssign] {
		roles, err := h.identity.ListWorkspaceRoles(r.Context(), principal)
		if err != nil {
			writeProblem(w, http.StatusInternalServerError, "members-failed", "Workspace settings could not be loaded.", requestID(r))
			return
		}
		roleNames = make(map[identity.WorkspaceRoleID]string, len(roles))
		for _, role := range roles {
			roleNames[role.ID] = role.Name
		}
	}
	for _, member := range filtered {
		entry := workspaceMemberJSON{
			ID: int64(member.ID), ShortID: member.ID.String(), UserID: int64(member.UserID), Email: member.Email,
			Role: string(member.Role), Created: member.CreatedAt.Format(time.RFC3339),
			Roles: []string{},
		}
		if roleNames != nil {
			assigned, err := h.identity.ListMemberWorkspaceRoles(r.Context(), principal, member.ID)
			if err != nil {
				writeProblem(w, http.StatusInternalServerError, "members-failed", "Workspace settings could not be loaded.", requestID(r))
				return
			}
			for _, id := range assigned {
				if name, ok := roleNames[id]; ok {
					entry.Roles = append(entry.Roles, name)
				}
			}
		}
		result.Members = append(result.Members, entry)
	}
	if pending, err := h.identity.PendingOwnershipTransfer(r.Context(), session.UserID, workspaceID); err == nil {
		switch {
		case pending.OwnerUserID == session.UserID:
			result.PendingOwnership = "outgoing"
		case pending.TargetUserID == session.UserID:
			result.PendingOwnership = "incoming"
		}
	} else if !errors.Is(err, identity.ErrNotFound) {
		writeProblem(w, http.StatusInternalServerError, "members-failed", "Workspace settings could not be loaded.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) memberActionActor(w http.ResponseWriter, r *http.Request, permission identity.Permission) (identity.Session, identity.Principal, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Session{}, identity.Principal{}, false
	}
	workspaceID, ok := membersWorkspaceID(w, r)
	if !ok {
		return identity.Session{}, identity.Principal{}, false
	}
	if !h.accountCSRF(w, r, session) {
		return identity.Session{}, identity.Principal{}, false
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permission)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "members-denied", "The requested workspace is not available.", requestID(r))
		return identity.Session{}, identity.Principal{}, false
	}
	return session, principal, true
}

func writeMemberActionResult(w http.ResponseWriter, r *http.Request, err error, removedSelf bool) {
	if err != nil && errors.Is(err, identity.ErrMembershipNotification) {
		writeJSON(w, http.StatusOK, memberActionResultJSON{OK: true, NotificationWarning: true, RemovedSelf: removedSelf})
		return
	}
	if err == nil {
		writeJSON(w, http.StatusOK, memberActionResultJSON{OK: true, RemovedSelf: removedSelf})
		return
	}
	switch {
	case errors.Is(err, identity.ErrLastOwner):
		writeProblem(w, http.StatusConflict, "last-owner", "The final owner cannot be changed.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "members-denied", "The requested workspace is not available.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "member-not-found", "The requested member was not found.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "member-action-failed", "The member action could not be completed.", requestID(r))
	}
}

type memberRoleRequestJSON struct {
	MemberID int64  `json:"memberId"`
	Role     string `json:"role"`
	Confirm  bool   `json:"confirm"`
}

func (h *Handler) changeMemberRole(w http.ResponseWriter, r *http.Request) {
	_, principal, ok := h.memberActionActor(w, r, identity.MembersManage)
	if !ok {
		return
	}
	var body memberRoleRequestJSON
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	if err := decoder.Decode(&body); err != nil || body.MemberID <= 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "member-invalid", "The requested member action is invalid.", requestID(r))
		return
	}
	role := identity.Role(body.Role)
	if role != identity.Admin && role != identity.Member {
		writeProblem(w, http.StatusUnprocessableEntity, "member-role-invalid", "The member role is invalid.", requestID(r))
		return
	}
	if !body.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "member-confirmation-required", "Confirm the member status change to continue.", requestID(r))
		return
	}
	err := h.identity.ChangeMemberRole(r.Context(), principal, identity.MemberID(body.MemberID), role, identity.AuditContext{RequestID: requestID(r)})
	writeMemberActionResult(w, r, err, false)
}

type memberRemoveRequestJSON struct {
	MemberID int64 `json:"memberId"`
	Confirm  bool  `json:"confirm"`
}

func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request) {
	session, principal, ok := h.memberActionActor(w, r, identity.MembersDelete)
	if !ok {
		return
	}
	var body memberRemoveRequestJSON
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	if err := decoder.Decode(&body); err != nil || body.MemberID <= 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "member-invalid", "The requested member action is invalid.", requestID(r))
		return
	}
	if !body.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "member-confirmation-required", "Confirm member removal to continue.", requestID(r))
		return
	}
	removedSelf := false
	if reader, err := h.identity.Authorize(r.Context(), session.UserID, principal.WorkspaceID, identity.MembersRead); err == nil {
		if members, err := h.identity.ListMembers(r.Context(), reader); err == nil {
			for _, member := range members {
				if int64(member.ID) == body.MemberID && member.UserID == session.UserID {
					removedSelf = true
				}
			}
		}
	}
	err := h.identity.RemoveMember(r.Context(), principal, identity.MemberID(body.MemberID), identity.AuditContext{RequestID: requestID(r)})
	writeMemberActionResult(w, r, err, removedSelf)
}
