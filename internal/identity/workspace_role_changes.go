package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type roleQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type roleImpactMemberState struct {
	ID     MemberID
	UserID UserID
	Email  string
	Status Role
	Roles  []WorkspaceRoleID
}

type roleSnapshot struct {
	Roles   map[WorkspaceRoleID]WorkspaceRole
	Members []roleImpactMemberState
}

func (s *Service) loadWorkspaceRoleGraph(ctx context.Context, q roleQueryer, workspaceID WorkspaceID) (map[WorkspaceRoleID]WorkspaceRole, error) {
	rows, err := q.QueryContext(ctx, s.bind(`SELECT id, version, name, parents, grants FROM workspace_roles WHERE workspace_id = ? ORDER BY id`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	graph := make(map[WorkspaceRoleID]WorkspaceRole)
	for rows.Next() {
		var role WorkspaceRole
		var parents, grants string
		if err := rows.Scan(&role.ID, &role.Version, &role.Name, &parents, &grants); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(parents), &role.ParentIDs) != nil || json.Unmarshal([]byte(grants), &role.Grants) != nil {
			return nil, fmt.Errorf("%w: corrupt role", ErrInvalidRole)
		}
		graph[role.ID] = role
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return graph, nil
}

// effectiveWorkspaceRoleGrants preserves each grant's AND conditions and OR alternatives.
func effectiveWorkspaceRoleGrants(graph map[WorkspaceRoleID]WorkspaceRole, roleIDs []WorkspaceRoleID) ([]RoleGrant, error) {
	visited := make(map[WorkspaceRoleID]uint8)
	var grants []RoleGrant
	var visit func(WorkspaceRoleID) error
	visit = func(id WorkspaceRoleID) error {
		if visited[id] == 1 {
			return fmt.Errorf("%w: role inheritance cycle", ErrInvalidRole)
		}
		if visited[id] == 2 {
			return nil
		}
		role, ok := graph[id]
		if !ok {
			return fmt.Errorf("%w: missing parent role", ErrInvalidRole)
		}
		visited[id] = 1
		grants = append(grants, role.Grants...)
		for _, parent := range role.ParentIDs {
			if err := visit(parent); err != nil {
				return err
			}
		}
		visited[id] = 2
		return nil
	}
	for _, id := range roleIDs {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	return grants, nil
}

func (s *Service) roleSnapshot(ctx context.Context, tx *sql.Tx, workspaceID WorkspaceID) (roleSnapshot, error) {
	graph, err := s.loadWorkspaceRoleGraph(ctx, tx, workspaceID)
	if err != nil {
		return roleSnapshot{}, err
	}
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT m.id, m.user_id, u.email, m.role, a.role_id FROM workspace_members m JOIN users u ON u.id = m.user_id LEFT JOIN workspace_role_assignments a ON a.workspace_id = m.workspace_id AND a.member_id = m.id WHERE m.workspace_id = ? ORDER BY m.id, a.role_id`), workspaceID)
	if err != nil {
		return roleSnapshot{}, err
	}
	defer rows.Close()
	snapshot := roleSnapshot{Roles: graph, Members: []roleImpactMemberState{}}
	for rows.Next() {
		var m roleImpactMemberState
		var role sql.NullString
		if err := rows.Scan(&m.ID, &m.UserID, &m.Email, &m.Status, &role); err != nil {
			return roleSnapshot{}, err
		}
		if len(snapshot.Members) == 0 || snapshot.Members[len(snapshot.Members)-1].ID != m.ID {
			snapshot.Members = append(snapshot.Members, m)
		}
		if role.Valid {
			snapshot.Members[len(snapshot.Members)-1].Roles = append(snapshot.Members[len(snapshot.Members)-1].Roles, WorkspaceRoleID(role.String))
		}
	}
	return snapshot, rows.Err()
}

func roleHash(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return hashSecret(string(data)), nil
}

func roleReadPermission(ctx context.Context, s *Service, q rowQueryer, actor Principal) error {
	for _, permission := range []Permission{RolesRead, RolesCreate, RolesUpdate, RolesDelete, RolesAssign} {
		if _, err := s.authorizePrincipal(ctx, q, actor, actor.WorkspaceID, permission); err == nil {
			return nil
		}
	}
	return ErrForbidden
}

func (s *Service) ListWorkspaceRoles(ctx context.Context, actor Principal) ([]WorkspaceRole, error) {
	if err := roleReadPermission(ctx, s, s.db, actor); err != nil {
		return nil, err
	}
	graph, err := s.loadWorkspaceRoleGraph(ctx, s.db, actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	roles := make([]WorkspaceRole, 0, len(graph))
	for _, role := range graph {
		roles = append(roles, role)
	}
	sort.Slice(roles, func(i, j int) bool {
		if roles[i].Name == roles[j].Name {
			return roles[i].ID < roles[j].ID
		}
		return roles[i].Name < roles[j].Name
	})
	return roles, nil
}

func (s *Service) GetWorkspaceRole(ctx context.Context, actor Principal, roleID WorkspaceRoleID) (WorkspaceRole, error) {
	if err := roleReadPermission(ctx, s, s.db, actor); err != nil {
		return WorkspaceRole{}, err
	}
	graph, err := s.loadWorkspaceRoleGraph(ctx, s.db, actor.WorkspaceID)
	if err != nil {
		return WorkspaceRole{}, err
	}
	role, ok := graph[roleID]
	if !ok {
		return WorkspaceRole{}, ErrNotFound
	}
	return role, nil
}

func roleChangePermission(kind RoleChangeKind) (Permission, error) {
	switch kind {
	case RoleChangeCreate:
		return RolesCreate, nil
	case RoleChangeUpdate:
		return RolesUpdate, nil
	case RoleChangeDelete:
		return RolesDelete, nil
	default:
		return "", fmt.Errorf("%w: unknown change", ErrInvalidRole)
	}
}

func roleChangedGraph(before map[WorkspaceRoleID]WorkspaceRole, change RoleChange, catalogEntries []RoleCatalogEntry) (map[WorkspaceRoleID]WorkspaceRole, WorkspaceRoleID, error) {
	graph := make(map[WorkspaceRoleID]WorkspaceRole, len(before)+1)
	for id, role := range before {
		graph[id] = role
	}
	id := change.RoleID
	if change.Kind == RoleChangeCreate {
		if id != "" || change.ExpectedVersion != 0 {
			return nil, "", ErrInvalidRole
		}
		id = WorkspaceRoleID("\x00new")
	} else {
		old, ok := graph[id]
		if !ok {
			return nil, "", ErrNotFound
		}
		if old.Version != change.ExpectedVersion {
			return nil, "", ErrRoleConflict
		}
	}
	if change.Kind == RoleChangeDelete {
		delete(graph, id)
		for key, role := range graph {
			parents := make([]WorkspaceRoleID, 0, len(role.ParentIDs))
			for _, parent := range role.ParentIDs {
				if parent != id {
					parents = append(parents, parent)
				}
			}
			role.ParentIDs = parents
			graph[key] = role
		}
	} else {
		name := strings.TrimSpace(change.Draft.Name)
		if name == "" || len(name) > 200 || name != change.Draft.Name {
			return nil, "", fmt.Errorf("%w: invalid name", ErrInvalidRole)
		}
		for key, role := range graph {
			if key != id && strings.EqualFold(role.Name, name) {
				return nil, "", fmt.Errorf("%w: duplicate name", ErrInvalidRole)
			}
		}
		catalog := make(map[Permission]RoleCatalogEntry, len(catalogEntries))
		for _, entry := range catalogEntries {
			catalog[entry.Permission] = entry
		}
		for _, grant := range change.Draft.Grants {
			entry, ok := catalog[grant.Permission]
			if !ok {
				return nil, "", fmt.Errorf("%w: unknown permission", ErrInvalidRole)
			}
			seen := make(map[RoleCondition]bool)
			for _, condition := range grant.Conditions {
				allowed := false
				for _, supported := range entry.SupportedConditions {
					if condition == supported {
						allowed = true
						break
					}
				}
				if !allowed || seen[condition] {
					return nil, "", fmt.Errorf("%w: invalid condition", ErrInvalidRole)
				}
				seen[condition] = true
			}
		}
		seen := make(map[WorkspaceRoleID]bool)
		for _, parent := range change.Draft.ParentIDs {
			if seen[parent] {
				return nil, "", fmt.Errorf("%w: duplicate parent", ErrInvalidRole)
			}
			seen[parent] = true
		}
		version := int64(1)
		if old, ok := graph[id]; ok {
			version = old.Version + 1
		}
		graph[id] = WorkspaceRole{ID: id, Version: version, WorkspaceRoleDraft: change.Draft}
	}
	for key := range graph {
		if _, err := effectiveWorkspaceRoleGrants(graph, []WorkspaceRoleID{key}); err != nil {
			return nil, "", err
		}
	}
	return graph, id, nil
}

func roleGrantsCovered(grants, authority []RoleGrant) bool {
	unconditional := make(map[Permission]bool)
	for _, grant := range authority {
		if len(grant.Conditions) == 0 {
			unconditional[grant.Permission] = true
		}
	}
	for _, grant := range grants {
		if !unconditional[grant.Permission] {
			return false
		}
	}
	return true
}

func roleGrantDiff(before, after []RoleGrant) (gains, losses []Permission, uncertain bool) {
	type state struct {
		unconditional bool
		conditional   bool
		alternatives  map[string]bool
	}
	build := func(grants []RoleGrant) map[Permission]state {
		m := make(map[Permission]state)
		for _, grant := range grants {
			v := m[grant.Permission]
			if len(grant.Conditions) == 0 {
				v.unconditional = true
			} else {
				v.conditional = true
				if v.alternatives == nil {
					v.alternatives = make(map[string]bool)
				}
				conditions := append([]RoleCondition(nil), grant.Conditions...)
				sort.Slice(conditions, func(i, j int) bool { return conditions[i] < conditions[j] })
				b, _ := json.Marshal(conditions)
				v.alternatives[string(b)] = true
			}
			m[grant.Permission] = v
		}
		return m
	}
	a, b := build(before), build(after)
	keys := make(map[Permission]bool)
	for p := range a {
		keys[p] = true
	}
	for p := range b {
		keys[p] = true
	}
	for p := range keys {
		x, y := a[p], b[p]
		if !x.unconditional && !x.conditional && (y.unconditional || y.conditional) {
			if y.unconditional {
				gains = append(gains, p)
			} else {
				uncertain = true
			}
			continue
		}
		if !y.unconditional && !y.conditional && (x.unconditional || x.conditional) {
			if x.unconditional {
				losses = append(losses, p)
			} else {
				uncertain = true
			}
			continue
		}
		if x.unconditional != y.unconditional {
			uncertain = true
			continue
		}
		if !x.unconditional {
			if len(x.alternatives) != len(y.alternatives) {
				uncertain = true
				continue
			}
			for k := range x.alternatives {
				if !y.alternatives[k] {
					uncertain = true
					break
				}
			}
		}
	}
	sort.Slice(gains, func(i, j int) bool { return gains[i] < gains[j] })
	sort.Slice(losses, func(i, j int) bool { return losses[i] < losses[j] })
	return
}

func roleWithout(ids []WorkspaceRoleID, deleted WorkspaceRoleID) []WorkspaceRoleID {
	result := make([]WorkspaceRoleID, 0, len(ids))
	for _, id := range ids {
		if id != deleted {
			result = append(result, id)
		}
	}
	return result
}

func roleAffected(before, after map[WorkspaceRoleID]WorkspaceRole, id WorkspaceRoleID) map[WorkspaceRoleID]bool {
	affected := map[WorkspaceRoleID]bool{id: true}
	for changed := true; changed; {
		changed = false
		for key, role := range before {
			if affected[key] {
				continue
			}
			for _, parent := range role.ParentIDs {
				if affected[parent] {
					affected[key] = true
					changed = true
					break
				}
			}
		}
		for key, role := range after {
			if affected[key] {
				continue
			}
			for _, parent := range role.ParentIDs {
				if affected[parent] {
					affected[key] = true
					changed = true
					break
				}
			}
		}
	}
	return affected
}

func roleDelegation(snapshot roleSnapshot, after map[WorkspaceRoleID]WorkspaceRole, actor Principal, id WorkspaceRoleID, change RoleChange) error {
	privileged := actor.Role == Owner || actor.Role == Admin
	if privileged && actor.TokenKind == "" && actor.TokenKey == 0 {
		return nil
	}
	var actorRoles []WorkspaceRoleID
	for _, member := range snapshot.Members {
		if member.UserID == actor.UserID {
			actorRoles = member.Roles
			break
		}
	}
	var authority []RoleGrant
	if privileged {
		for permission, allowed := range actor.Permissions {
			if allowed {
				authority = append(authority, RoleGrant{Permission: permission})
			}
		}
	} else {
		grants, err := effectiveWorkspaceRoleGrants(snapshot.Roles, actorRoles)
		if err != nil {
			return err
		}
		for _, grant := range grants {
			if actor.Permissions[grant.Permission] {
				authority = append(authority, grant)
			}
		}
	}
	for roleID := range roleAffected(snapshot.Roles, after, id) {
		if _, ok := snapshot.Roles[roleID]; ok {
			grants, err := effectiveWorkspaceRoleGrants(snapshot.Roles, []WorkspaceRoleID{roleID})
			if err != nil {
				return err
			}
			if !roleGrantsCovered(grants, authority) {
				return ErrForbidden
			}
		}
		if _, ok := after[roleID]; ok {
			grants, err := effectiveWorkspaceRoleGrants(after, []WorkspaceRoleID{roleID})
			if err != nil {
				return err
			}
			if !roleGrantsCovered(grants, authority) {
				return ErrForbidden
			}
		}
	}
	if privileged {
		return nil
	}
	oldGrants, err := effectiveWorkspaceRoleGrants(snapshot.Roles, actorRoles)
	if err != nil {
		return err
	}
	newRoles := actorRoles
	if change.Kind == RoleChangeDelete {
		newRoles = roleWithout(actorRoles, id)
	}
	newGrants, err := effectiveWorkspaceRoleGrants(after, newRoles)
	if err != nil {
		return err
	}
	// A manager may not gain even conditional authority through their own role edit.
	for _, grant := range newGrants {
		covered := false
		for _, old := range oldGrants {
			if old.Permission != grant.Permission {
				continue
			}
			if len(old.Conditions) == 0 {
				covered = true
				break
			}
			oldSet := make(map[RoleCondition]bool)
			for _, c := range old.Conditions {
				oldSet[c] = true
			}
			newSet := make(map[RoleCondition]bool)
			for _, c := range grant.Conditions {
				newSet[c] = true
			}
			covered = true
			for c := range oldSet {
				if !newSet[c] {
					covered = false
					break
				}
			}
			if covered {
				break
			}
		}
		if !covered {
			return ErrForbidden
		}
	}
	return nil
}

func roleImpactFor(snapshot roleSnapshot, after map[WorkspaceRoleID]WorkspaceRole, id WorkspaceRoleID, change RoleChange, showMembers bool, query RoleImpactQuery) (RoleImpact, error) {
	impact := RoleImpact{Members: []RoleImpactMember{}, DependentRoles: []RoleImpactRole{}}
	search := strings.ToLower(strings.TrimSpace(query.Search))
	affected := roleAffected(snapshot.Roles, after, id)
	for roleID := range affected {
		if roleID == id {
			continue
		}
		role, ok := after[roleID]
		if !ok {
			continue
		}
		old, err := effectiveWorkspaceRoleGrants(snapshot.Roles, []WorkspaceRoleID{roleID})
		if err != nil {
			return impact, err
		}
		newGrants, err := effectiveWorkspaceRoleGrants(after, []WorkspaceRoleID{roleID})
		if err != nil {
			return impact, err
		}
		gains, losses, uncertain := roleGrantDiff(old, newGrants)
		if search != "" && !strings.Contains(strings.ToLower(role.Name), search) {
			continue
		}
		impact.DependentRoles = append(impact.DependentRoles, RoleImpactRole{ID: roleID, Name: role.Name, Gains: gains, Losses: losses, Uncertain: uncertain})
		impact.Uncertain = impact.Uncertain || uncertain
	}
	sort.Slice(impact.DependentRoles, func(i, j int) bool { return impact.DependentRoles[i].Name < impact.DependentRoles[j].Name })
	if showMembers {
		for _, member := range snapshot.Members {
			applies := false
			for _, assigned := range member.Roles {
				if affected[assigned] {
					applies = true
					break
				}
			}
			if !applies {
				continue
			}
			if search != "" && !strings.Contains(strings.ToLower(member.Email), search) {
				continue
			}
			old, err := effectiveWorkspaceRoleGrants(snapshot.Roles, member.Roles)
			if err != nil {
				return impact, err
			}
			ids := member.Roles
			if change.Kind == RoleChangeDelete {
				ids = roleWithout(ids, id)
			}
			newGrants, err := effectiveWorkspaceRoleGrants(after, ids)
			if err != nil {
				return impact, err
			}
			gains, losses, uncertain := roleGrantDiff(old, newGrants)
			if member.Status == Owner || member.Status == Admin {
				gains, losses, uncertain = nil, nil, false
			}
			impact.Members = append(impact.Members, RoleImpactMember{ID: member.ID, Email: member.Email, Gains: gains, Losses: losses, Uncertain: uncertain, BecomesRoleless: len(member.Roles) > 0 && len(ids) == 0, BecomesPermissionless: member.Status != Owner && member.Status != Admin && len(old) > 0 && len(newGrants) == 0})
			impact.Uncertain = impact.Uncertain || uncertain
		}
	}
	impact.MemberCount, impact.RoleCount = len(impact.Members), len(impact.DependentRoles)
	page, limit := query.Page, query.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	start := 0
	if page-1 <= int(^uint(0)>>1)/limit {
		start = (page - 1) * limit
	} else {
		start = int(^uint(0) >> 1)
	}
	if start >= len(impact.Members) {
		impact.Members = impact.Members[:0]
	} else {
		end := start + limit
		if end < start || end > len(impact.Members) {
			end = len(impact.Members)
		}
		impact.Members = impact.Members[start:end]
	}
	if start >= len(impact.DependentRoles) {
		impact.DependentRoles = impact.DependentRoles[:0]
	} else {
		end := start + limit
		if end < start || end > len(impact.DependentRoles) {
			end = len(impact.DependentRoles)
		}
		impact.DependentRoles = impact.DependentRoles[start:end]
	}
	return impact, nil
}

func (s *Service) PreviewWorkspaceRoleChange(ctx context.Context, actor Principal, change RoleChange, query RoleImpactQuery) (RoleImpact, error) {
	permission, err := roleChangePermission(change.Kind)
	if err != nil {
		return RoleImpact{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return RoleImpact{}, err
	}
	defer tx.Rollback()
	current, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, permission)
	if err != nil {
		return RoleImpact{}, ErrForbidden
	}
	if err := roleReadPermission(ctx, s, tx, actor); err != nil {
		return RoleImpact{}, err
	}
	snapshot, err := s.roleSnapshot(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return RoleImpact{}, err
	}
	after, id, err := roleChangedGraph(snapshot.Roles, change, s.roleCatalog())
	if err != nil {
		return RoleImpact{}, err
	}
	if err := roleDelegation(snapshot, after, current, id, change); err != nil {
		return RoleImpact{}, err
	}
	_, memberErr := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, MembersRead)
	impact, err := roleImpactFor(snapshot, after, id, change, memberErr == nil, query)
	if err != nil {
		return RoleImpact{}, err
	}
	impact.PreviewToken, err = s.storeRolePreview(ctx, tx, actor, change, snapshot)
	if err != nil {
		return RoleImpact{}, err
	}
	if err := tx.Commit(); err != nil {
		return RoleImpact{}, err
	}
	return impact, nil
}

func (s *Service) storeRolePreview(ctx context.Context, tx *sql.Tx, actor Principal, change any, snapshot roleSnapshot) (string, error) {
	var revision int64
	err := s.queryRow(ctx, tx, `SELECT revision FROM workspace_role_revisions WHERE workspace_id = ?`, actor.WorkspaceID).Scan(&revision)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	changeHash, err := roleHash(struct {
		Actor  Principal
		Change any
	}{actor, change})
	if err != nil {
		return "", err
	}
	stateHash, err := roleHash(snapshot)
	if err != nil {
		return "", err
	}
	token, err := newSecret()
	if err != nil {
		return "", err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM workspace_role_previews WHERE workspace_id = ? AND expires_at <= ?`, actor.WorkspaceID, timestamp(s.now().UTC())); err != nil {
		return "", err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO workspace_role_previews (token_hash, workspace_id, actor_user_id, change_hash, state_hash, revision, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, hashSecret(token), actor.WorkspaceID, actor.UserID, changeHash, stateHash, revision, timestamp(s.now().UTC().Add(15*time.Minute))); err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) consumeRolePreview(ctx context.Context, tx *sql.Tx, actor Principal, change any, previewToken string) (roleSnapshot, error) {
	var storedChange, storedState, expires string
	var revision, currentRevision int64
	err := s.queryRow(ctx, tx, `SELECT change_hash, state_hash, revision, expires_at FROM workspace_role_previews WHERE token_hash = ? AND workspace_id = ? AND actor_user_id = ?`, hashSecret(previewToken), actor.WorkspaceID, actor.UserID).Scan(&storedChange, &storedState, &revision, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return roleSnapshot{}, ErrRoleConflict
	}
	if err != nil {
		return roleSnapshot{}, err
	}
	if err := s.queryRow(ctx, tx, `SELECT revision FROM workspace_role_revisions WHERE workspace_id = ?`, actor.WorkspaceID).Scan(&currentRevision); err != nil {
		return roleSnapshot{}, err
	}
	expiry, err := parseTimestamp(expires)
	if err != nil {
		return roleSnapshot{}, err
	}
	changeHash, err := roleHash(struct {
		Actor  Principal
		Change any
	}{actor, change})
	if err != nil {
		return roleSnapshot{}, err
	}
	if revision != currentRevision-1 || storedChange != changeHash || !s.now().UTC().Before(expiry) {
		return roleSnapshot{}, ErrRoleConflict
	}
	snapshot, err := s.roleSnapshot(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return roleSnapshot{}, err
	}
	stateHash, err := roleHash(snapshot)
	if err != nil {
		return roleSnapshot{}, err
	}
	if stateHash != storedState {
		return roleSnapshot{}, ErrRoleConflict
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM workspace_role_previews WHERE token_hash = ?`, hashSecret(previewToken)); err != nil {
		return roleSnapshot{}, err
	}
	return snapshot, nil
}

func (s *Service) ApplyWorkspaceRoleChange(ctx context.Context, actor Principal, change RoleChange, previewToken string, audit AuditContext) error {
	permission, err := roleChangePermission(change.Kind)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.advanceRoleRevision(ctx, tx, actor.WorkspaceID); err != nil {
		return err
	}
	current, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, permission)
	if err != nil {
		return ErrForbidden
	}
	snapshot, err := s.consumeRolePreview(ctx, tx, actor, change, previewToken)
	if err != nil {
		return err
	}
	after, id, err := roleChangedGraph(snapshot.Roles, change, s.roleCatalog())
	if err != nil {
		return err
	}
	if err := roleDelegation(snapshot, after, current, id, change); err != nil {
		return err
	}
	var before any
	if old, ok := snapshot.Roles[id]; ok {
		before = old
	}
	switch change.Kind {
	case RoleChangeCreate:
		secret, err := newSecret()
		if err != nil {
			return err
		}
		role := after[id]
		role.ID = WorkspaceRoleID(secret)
		id = role.ID
		parents, _ := json.Marshal(role.ParentIDs)
		grants, _ := json.Marshal(role.Grants)
		if _, err := s.exec(ctx, tx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, ?, ?, ?, ?, ?)`, actor.WorkspaceID, id, role.Version, role.Name, string(parents), string(grants)); err != nil {
			return err
		}
		after[id] = role
	case RoleChangeUpdate:
		role := after[id]
		parents, _ := json.Marshal(role.ParentIDs)
		grants, _ := json.Marshal(role.Grants)
		result, err := s.exec(ctx, tx, `UPDATE workspace_roles SET version = ?, name = ?, parents = ?, grants = ? WHERE workspace_id = ? AND id = ? AND version = ?`, role.Version, role.Name, string(parents), string(grants), actor.WorkspaceID, id, change.ExpectedVersion)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return ErrRoleConflict
		}
	case RoleChangeDelete:
		for key, role := range after {
			old := snapshot.Roles[key]
			if len(old.ParentIDs) == len(role.ParentIDs) {
				continue
			}
			parents, _ := json.Marshal(role.ParentIDs)
			if _, err := s.exec(ctx, tx, `UPDATE workspace_roles SET parents = ?, version = version + 1 WHERE workspace_id = ? AND id = ?`, string(parents), actor.WorkspaceID, key); err != nil {
				return err
			}
		}
		if _, err := s.exec(ctx, tx, `DELETE FROM workspace_role_assignments WHERE workspace_id = ? AND role_id = ?`, actor.WorkspaceID, id); err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `DELETE FROM workspace_roles WHERE workspace_id = ? AND id = ?`, actor.WorkspaceID, id); err != nil {
			return err
		}
	}
	var next any
	if role, ok := after[id]; ok {
		next = role
	}
	removedMembers := []MemberID{}
	removedParents := []WorkspaceRoleID{}
	if change.Kind == RoleChangeDelete {
		for _, member := range snapshot.Members {
			for _, assigned := range member.Roles {
				if assigned == id {
					removedMembers = append(removedMembers, member.ID)
					break
				}
			}
		}
		for key, role := range snapshot.Roles {
			for _, parent := range role.ParentIDs {
				if parent == id {
					removedParents = append(removedParents, key)
					break
				}
			}
		}
		sort.Slice(removedParents, func(i, j int) bool { return removedParents[i] < removedParents[j] })
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "workspace.role." + string(change.Kind), ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "workspace_role", Action: "role." + string(change.Kind), Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: metadata(map[string]any{"role_id": id, "before": before, "after": next, "removed_members": removedMembers, "removed_parent_links": removedParents, "token_kind": actor.TokenKind, "token_key": actor.TokenKey}), CreatedAt: s.now().UTC()}); err != nil {
		return err
	}
	return tx.Commit()
}
