package identity

import (
	"context"
	"database/sql"
	"errors"
	"slices"
)

func (s *Service) memberWorkspaceRoleIDs(ctx context.Context, queryer rowQueryer, workspaceID WorkspaceID, memberID MemberID) ([]WorkspaceRoleID, error) {
	rows, err := queryer.QueryContext(ctx, s.bind(`
		SELECT role_id FROM workspace_role_assignments
		WHERE workspace_id = ? AND member_id = ? ORDER BY role_id
	`), workspaceID, memberID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	roles := []WorkspaceRoleID{}
	for rows.Next() {
		var roleID WorkspaceRoleID
		if err := rows.Scan(&roleID); err != nil {
			return nil, err
		}
		roles = append(roles, roleID)
	}
	return roles, rows.Err()
}

func (s *Service) workspaceMemberPermissions(ctx context.Context, queryer rowQueryer, workspaceID WorkspaceID, memberID MemberID, role Role) (map[Permission]bool, error) {
	if role == Owner || role == Admin {
		permissions := permissionsForRole(role)
		for _, entry := range s.roleCatalog() {
			permissions[entry.Permission] = true
		}
		return permissions, nil
	}
	if !validRole(role) {
		return nil, ErrForbidden
	}
	roleIDs, err := s.memberWorkspaceRoleIDs(ctx, queryer, workspaceID, memberID)
	if err != nil {
		return nil, err
	}
	permissions := make(map[Permission]bool)
	if len(roleIDs) == 0 {
		return permissions, nil
	}
	graph, err := s.loadWorkspaceRoleGraph(ctx, queryer, workspaceID)
	if err != nil {
		return nil, err
	}
	grants, err := effectiveWorkspaceRoleGrants(graph, roleIDs)
	if err != nil {
		return nil, err
	}
	for _, grant := range grants {
		if len(grant.Conditions) == 0 {
			permissions[grant.Permission] = true
		}
	}
	return permissions, nil
}

func (s *Service) ListMemberWorkspaceRoles(ctx context.Context, actor Principal, memberID MemberID) ([]WorkspaceRoleID, error) {
	if err := roleReadPermission(ctx, s, s.db, actor); err != nil {
		return nil, err
	}
	if _, err := s.AuthorizePrincipal(ctx, actor, actor.WorkspaceID, MembersRead); err != nil {
		return nil, err
	}
	var found MemberID
	if err := s.queryRow(ctx, s.db, `SELECT id FROM workspace_members WHERE workspace_id = ? AND id = ?`, actor.WorkspaceID, memberID).Scan(&found); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return s.memberWorkspaceRoleIDs(ctx, s.db, actor.WorkspaceID, memberID)
}

func (s *Service) SetMemberWorkspaceRoles(ctx context.Context, actor Principal, memberID MemberID, roles []WorkspaceRoleID, audit AuditContext) (resultErr error) {
	concealedDenial := false
	defer func() {
		if concealedDenial || errors.Is(resultErr, ErrForbidden) {
			s.auditMembershipDenial(ctx, actor, "workspace_member", int64(memberID), "member.roles.change", audit)
		}
	}()
	seen := make(map[WorkspaceRoleID]bool, len(roles))
	for _, roleID := range roles {
		if roleID == "" || seen[roleID] {
			return ErrInvalidRole
		}
		seen[roleID] = true
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.advanceRoleRevision(ctx, tx, actor.WorkspaceID); err != nil {
		return err
	}
	current, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, RolesAssign)
	if err != nil {
		return err
	}
	graph, err := s.loadWorkspaceRoleGraph(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return err
	}
	for _, roleID := range roles {
		if _, ok := graph[roleID]; !ok {
			return ErrInvalidRole
		}
	}
	admin := current.Role == Owner || current.Role == Admin
	restricted := !admin || current.TokenKind != "" || current.AuthMethod == "api_token" || current.AuthMethod == "scim_token"
	if restricted {
		grants, err := effectiveWorkspaceRoleGrants(graph, roles)
		if err != nil {
			return err
		}
		if !coversRoleGrants(current, grants) {
			return ErrForbidden
		}
	}
	denyTarget := func(err error) error {
		concealedDenial = true
		if !current.Permissions[MembersRead] {
			return nil
		}
		return err
	}
	var targetUserID UserID
	var targetRole Role
	if err := s.queryRow(ctx, tx, `SELECT user_id, role FROM workspace_members WHERE workspace_id = ? AND id = ?`, actor.WorkspaceID, memberID).Scan(&targetUserID, &targetRole); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return denyTarget(ErrNotFound)
		}
		return err
	}
	oldRoles, err := s.memberWorkspaceRoleIDs(ctx, tx, actor.WorkspaceID, memberID)
	if err != nil {
		return err
	}
	if !admin && (targetRole == Owner || targetRole == Admin || targetUserID == current.UserID) {
		return denyTarget(ErrForbidden)
	}
	if restricted {
		grants, err := effectiveWorkspaceRoleGrants(graph, oldRoles)
		if err != nil {
			return err
		}
		if !coversRoleGrants(current, grants) {
			return denyTarget(ErrForbidden)
		}
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM workspace_role_assignments WHERE workspace_id = ? AND member_id = ?`, actor.WorkspaceID, memberID); err != nil {
		return err
	}
	for _, roleID := range roles {
		if _, err := s.exec(ctx, tx, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, ?)`, actor.WorkspaceID, memberID, roleID); err != nil {
			return err
		}
	}
	if err := s.auditMemberRoles(ctx, tx, actor, targetUserID, oldRoles, roles, audit); err != nil {
		return err
	}
	return tx.Commit()
}

func coversRoleGrants(actor Principal, grants []RoleGrant) bool {
	for _, grant := range grants {
		if !actor.Permissions[grant.Permission] {
			return false
		}
	}
	return true
}

func (s *Service) advanceRoleRevision(ctx context.Context, tx *sql.Tx, workspaceID WorkspaceID) error {
	if _, err := s.exec(ctx, tx, `INSERT INTO workspace_role_revisions (workspace_id, revision) VALUES (?, 0) ON CONFLICT(workspace_id) DO NOTHING`, workspaceID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `UPDATE workspace_role_revisions SET revision = revision + 1 WHERE workspace_id = ?`, workspaceID); err != nil {
		return err
	}
	return nil
}

func (s *Service) auditMemberRoles(ctx context.Context, tx *sql.Tx, actor Principal, targetUserID UserID, oldRoles, roles []WorkspaceRoleID, audit AuditContext) error {
	return s.audit(ctx, tx, AuditEvent{
		EventType: "workspace.member.roles_changed", ActorUserID: actor.UserID,
		AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID,
		TargetType: "user", TargetKey: int64(targetUserID), Action: "member.roles.change",
		Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata: metadata(map[string]any{"from": oldRoles, "to": roles}), CreatedAt: s.now().UTC(),
	})
}

type WorkspaceRoleInspection struct {
	Role            WorkspaceRole
	EffectiveGrants []RoleGrant
	DirectMembers   []RoleHolder
}

type RoleHolder struct {
	ID     MemberID
	Email  string
	Status Role
	Self   bool
}

func (s *Service) assignmentPrincipal(ctx context.Context, tx *sql.Tx, actor Principal) (Principal, error) {
	if _, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, MembersRead); err != nil {
		return Principal{}, err
	}
	return s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, RolesAssign)
}

// InspectWorkspaceRole resolves a direct assignment and its inherited grants in one snapshot.
func (s *Service) InspectWorkspaceRole(ctx context.Context, actor Principal, roleID WorkspaceRoleID) (WorkspaceRoleInspection, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return WorkspaceRoleInspection{}, err
	}
	defer tx.Rollback()
	if _, err := s.assignmentPrincipal(ctx, tx, actor); err != nil {
		return WorkspaceRoleInspection{}, err
	}
	snapshot, err := s.roleSnapshot(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return WorkspaceRoleInspection{}, err
	}
	role, ok := snapshot.Roles[roleID]
	if !ok {
		return WorkspaceRoleInspection{}, ErrNotFound
	}
	grants, err := effectiveWorkspaceRoleGrants(snapshot.Roles, []WorkspaceRoleID{roleID})
	if err != nil {
		return WorkspaceRoleInspection{}, err
	}
	result := WorkspaceRoleInspection{Role: role, EffectiveGrants: grants}
	for _, member := range snapshot.Members {
		if slices.Contains(member.Roles, roleID) {
			result.DirectMembers = append(result.DirectMembers, RoleHolder{
				ID: member.ID, Email: member.Email, Status: member.Status, Self: member.UserID == actor.UserID,
			})
		}
	}
	return result, nil
}

// MemberRoleChange names one direct assignment. The caller never supplies the retained set.
type MemberRoleChange struct {
	MemberID MemberID
	RoleID   WorkspaceRoleID
	Action   string
}

type MemberRoleReview struct {
	Member       RoleImpactMember
	RoleName     string
	Retained     []string
	Before       []RoleGrant
	After        []RoleGrant
	PreviewToken string
}

func (s *Service) PreviewMemberRoleChange(ctx context.Context, actor Principal, change MemberRoleChange) (MemberRoleReview, error) {
	return s.reviewMemberRoleChange(ctx, actor, change, nil, AuditContext{})
}

func (s *Service) ApplyMemberRoleChange(ctx context.Context, actor Principal, change MemberRoleChange, previewToken string, audit AuditContext) error {
	_, err := s.reviewMemberRoleChange(ctx, actor, change, &previewToken, audit)
	if isAdmissionSerializationFailure(err) {
		return ErrRoleConflict
	}
	if errors.Is(err, ErrForbidden) {
		s.auditMembershipDenial(ctx, actor, "workspace_member", int64(change.MemberID), "member.roles.change", audit)
	}
	return err
}

func (s *Service) reviewMemberRoleChange(ctx context.Context, actor Principal, change MemberRoleChange, token *string, audit AuditContext) (MemberRoleReview, error) {
	if change.MemberID <= 0 || change.RoleID == "" || (change.Action != "add" && change.Action != "remove") {
		return MemberRoleReview{}, ErrInvalidRole
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return MemberRoleReview{}, err
	}
	defer tx.Rollback()
	if token != nil {
		if err := s.advanceRoleRevision(ctx, tx, actor.WorkspaceID); err != nil {
			return MemberRoleReview{}, err
		}
	}
	current, err := s.assignmentPrincipal(ctx, tx, actor)
	if err != nil {
		return MemberRoleReview{}, err
	}
	var snapshot roleSnapshot
	if token == nil {
		snapshot, err = s.roleSnapshot(ctx, tx, actor.WorkspaceID)
	} else {
		snapshot, err = s.consumeRolePreview(ctx, tx, actor, change, *token)
	}
	if err != nil {
		return MemberRoleReview{}, err
	}
	index := slices.IndexFunc(snapshot.Members, func(m roleImpactMemberState) bool { return m.ID == change.MemberID })
	if index < 0 {
		return MemberRoleReview{}, ErrNotFound
	}
	member := snapshot.Members[index]
	if member.Status != Member || member.UserID == current.UserID {
		return MemberRoleReview{}, ErrForbidden
	}
	role, ok := snapshot.Roles[change.RoleID]
	if !ok {
		return MemberRoleReview{}, ErrInvalidRole
	}
	adding := change.Action == "add"
	if slices.Contains(member.Roles, role.ID) == adding {
		return MemberRoleReview{}, ErrRoleConflict
	}
	retained := roleWithout(member.Roles, role.ID)
	next := retained
	if adding {
		next = append(next, role.ID)
	}
	before, err := effectiveWorkspaceRoleGrants(snapshot.Roles, member.Roles)
	if err != nil {
		return MemberRoleReview{}, err
	}
	after, err := effectiveWorkspaceRoleGrants(snapshot.Roles, next)
	if err != nil {
		return MemberRoleReview{}, err
	}
	if !coversRoleGrants(current, before) || !coversRoleGrants(current, after) {
		return MemberRoleReview{}, ErrForbidden
	}
	if token == nil {
		impact := RoleImpactMember{ID: member.ID, Email: member.Email, BecomesRoleless: len(next) == 0, BecomesPermissionless: len(before) > 0 && len(after) == 0}
		impact.Gains, impact.Losses, impact.Uncertain = roleGrantDiff(before, after)
		review := MemberRoleReview{Member: impact, RoleName: role.Name}
		if impact.Uncertain {
			review.Before, review.After = before, after
		}
		for _, id := range retained {
			review.Retained = append(review.Retained, snapshot.Roles[id].Name)
		}
		review.PreviewToken, err = s.storeRolePreview(ctx, tx, actor, change, snapshot)
		if err != nil {
			return MemberRoleReview{}, err
		}
		if err := tx.Commit(); err != nil {
			return MemberRoleReview{}, err
		}
		return review, nil
	}
	query := `DELETE FROM workspace_role_assignments WHERE workspace_id = ? AND member_id = ? AND role_id = ?`
	if adding {
		query = `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, ?)`
	}
	if _, err := s.exec(ctx, tx, query, actor.WorkspaceID, member.ID, role.ID); err != nil {
		return MemberRoleReview{}, err
	}
	if err := s.auditMemberRoles(ctx, tx, actor, member.UserID, member.Roles, next, audit); err != nil {
		return MemberRoleReview{}, err
	}
	return MemberRoleReview{}, tx.Commit()
}
