package identity

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/platform/database"
)

var managedFeatureMigrationIDs = map[string]string{
	"clients":      database.MigrationClientsID,
	"catalog":      database.MigrationCatalogID,
	"transactions": database.MigrationTransactionsID,
	"finance":      database.MigrationFinanceID,
	"inventory":    database.MigrationInventoryID,
	"files":        database.MigrationFilesID,
}

// FeatureRestriction identifies an ancestor's restriction without exposing workspace data.
type FeatureRestriction struct {
	Feature               string
	ManagingWorkspaceID   WorkspaceID
	ManagingWorkspaceName string
	Direct                bool
}

var ErrManagedFeatureStale = errors.New("managed feature restriction changed")

// ManagedFeatureSnapshot returns restrictions and their direct-control revisions from one snapshot.
func (s *Service) ManagedFeatureSnapshot(ctx context.Context, actor Principal, target WorkspaceID) ([]FeatureRestriction, map[string]int64, error) {
	revisions := make(map[string]int64)
	restrictions, err := s.managedFeatureRestrictions(ctx, actor, target, revisions)
	return restrictions, revisions, err
}

// ManagedFeatureRestrictions returns restrictions visible to a manager or workspace member.
func (s *Service) ManagedFeatureRestrictions(ctx context.Context, actor Principal, target WorkspaceID) ([]FeatureRestriction, error) {
	return s.managedFeatureRestrictions(ctx, actor, target, nil)
}

func (s *Service) managedFeatureRestrictions(ctx context.Context, actor Principal, target WorkspaceID, revisions map[string]int64) ([]FeatureRestriction, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if actor.WorkspaceID == target {
		if _, err := s.authorizePrincipal(ctx, tx, actor, target, WorkspaceRead); err != nil {
			return nil, err
		}
	} else if err := s.authorizeManagedWorkspace(ctx, tx, actor, target, ManagementFeatures); err != nil {
		return nil, err
	}
	if revisions != nil {
		rows, err := tx.QueryContext(ctx, s.bind(`SELECT feature, revision FROM managed_feature_revisions WHERE workspace_id = ?`), target)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var feature string
			var revision int64
			if err := rows.Scan(&feature, &revision); err != nil {
				rows.Close()
				return nil, err
			}
			revisions[feature] = revision
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	var result []FeatureRestriction
	seen := map[WorkspaceID]bool{}
	for workspace := target; ; {
		if seen[workspace] {
			return nil, ErrForbidden
		}
		seen[workspace] = true
		var parent WorkspaceID
		var name string
		err := s.queryRow(ctx, tx, `SELECT r.managing_workspace_id, w.name FROM managed_workspace_relationships r JOIN workspaces w ON w.id = r.managing_workspace_id WHERE r.workspace_id = ?`, workspace).Scan(&parent, &name)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return nil, err
		}
		rows, err := tx.QueryContext(ctx, s.bind(`SELECT feature FROM managed_feature_restrictions WHERE workspace_id = ? ORDER BY feature`), workspace)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var feature string
			if err := rows.Scan(&feature); err != nil {
				rows.Close()
				return nil, err
			}
			result = append(result, FeatureRestriction{Feature: feature, ManagingWorkspaceID: parent, ManagingWorkspaceName: name, Direct: workspace == target})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		workspace = parent
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

// FeatureAvailable checks every ancestor's retained restriction.
func (s *Service) FeatureAvailable(ctx context.Context, workspace WorkspaceID, feature string) (bool, error) {
	return s.featureAvailable(ctx, s.db, workspace, feature)
}

// FeaturesAvailable reports availability for several features in one walk of
// the workspace's manager chain. Every requested feature starts available and
// is cleared by the first ancestor restriction, matching FeatureAvailable.
func (s *Service) FeaturesAvailable(ctx context.Context, workspace WorkspaceID, features []string) (map[string]bool, error) {
	available := make(map[string]bool, len(features))
	remaining := make(map[string]bool, len(features))
	for _, feature := range features {
		available[feature] = true
		remaining[feature] = true
	}
	if len(remaining) == 0 {
		return available, nil
	}
	seen := map[WorkspaceID]bool{}
	for {
		if seen[workspace] {
			return nil, ErrForbidden
		}
		seen[workspace] = true
		var parent WorkspaceID
		err := s.queryRow(ctx, s.db, `SELECT managing_workspace_id FROM managed_workspace_relationships WHERE workspace_id = ?`, workspace).Scan(&parent)
		if errors.Is(err, sql.ErrNoRows) {
			return available, nil
		}
		if err != nil {
			return nil, err
		}
		rows, err := s.db.QueryContext(ctx, s.bind(`SELECT feature FROM managed_feature_restrictions WHERE workspace_id = ?`), workspace)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var feature string
			if err := rows.Scan(&feature); err != nil {
				rows.Close()
				return nil, err
			}
			if remaining[feature] {
				available[feature] = false
				delete(remaining, feature)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if len(remaining) == 0 {
			return available, nil
		}
		workspace = parent
	}
}

// FeatureAvailableInTx serializes admission against changes to restrictions and grants.
func (s *Service) FeatureAvailableInTx(ctx context.Context, tx *sql.Tx, workspace WorkspaceID, feature string) (bool, error) {
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return false, err
	}
	return s.featureAvailable(ctx, tx, workspace, feature)
}

// FeatureAvailableReadTx checks restrictions inside an existing read-only
// transaction without the write admission lock.
func (s *Service) FeatureAvailableReadTx(ctx context.Context, tx *sql.Tx, workspace WorkspaceID, feature string) (bool, error) {
	return s.featureAvailable(ctx, tx, workspace, feature)
}

func (s *Service) featureAvailable(ctx context.Context, q rowQueryer, workspace WorkspaceID, feature string) (bool, error) {
	seen := map[WorkspaceID]bool{}
	for {
		if seen[workspace] {
			return false, ErrForbidden
		}
		seen[workspace] = true
		var parent WorkspaceID
		var restricted bool
		err := s.queryRow(ctx, q, `SELECT r.managing_workspace_id, EXISTS (SELECT 1 FROM managed_feature_restrictions f WHERE f.workspace_id = r.workspace_id AND f.feature = ?) FROM managed_workspace_relationships r WHERE r.workspace_id = ?`, feature, workspace).Scan(&parent, &restricted)
		if errors.Is(err, sql.ErrNoRows) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		if restricted {
			return false, nil
		}
		workspace = parent
	}
}

// SetManagedFeatureRestriction changes only the direct manager's control.
func (s *Service) SetManagedFeatureRestriction(ctx context.Context, actor Principal, target WorkspaceID, feature string, restricted bool, audit AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.setManagedFeatureRestrictionInTx(ctx, tx, actor, target, feature, restricted, audit); err != nil {
		return err
	}
	return tx.Commit()
}

// SetManagedFeatureRestrictionIfRevision rejects edits based on an obsolete snapshot.
func (s *Service) SetManagedFeatureRestrictionIfRevision(ctx context.Context, actor Principal, target WorkspaceID, feature string, restricted bool, revision int64, audit AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.AuthorizeManagedWorkspaceInTx(ctx, tx, actor, target, ManagementFeatures); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO managed_feature_revisions (workspace_id, feature, revision) VALUES (?, ?, 0) ON CONFLICT (workspace_id, feature) DO NOTHING`, target, feature); err != nil {
		return err
	}
	// Lock the matching revision without incrementing it; the writer advances it.
	result, err := s.exec(ctx, tx, `UPDATE managed_feature_revisions SET revision = revision WHERE workspace_id = ? AND feature = ? AND revision = ?`, target, feature, revision)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrManagedFeatureStale
	}
	if err := s.setManagedFeatureRestrictionAuthorizedInTx(ctx, tx, actor, target, feature, restricted, audit); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) setManagedFeatureRestrictionInTx(ctx context.Context, tx *sql.Tx, actor Principal, target WorkspaceID, feature string, restricted bool, audit AuditContext) error {
	if err := s.AuthorizeManagedWorkspaceInTx(ctx, tx, actor, target, ManagementFeatures); err != nil {
		return err
	}
	return s.setManagedFeatureRestrictionAuthorizedInTx(ctx, tx, actor, target, feature, restricted, audit)
}

func (s *Service) setManagedFeatureRestrictionAuthorizedInTx(ctx context.Context, tx *sql.Tx, actor Principal, target WorkspaceID, feature string, restricted bool, audit AuditContext) error {
	id, ok := managedFeatureMigrationIDs[feature]
	if !ok {
		return ErrForbidden
	}
	var installed int
	if err := s.queryRow(ctx, tx, `SELECT COUNT(*) FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id = ?`, id).Scan(&installed); err != nil {
		return err
	}
	if installed == 0 {
		return ErrForbidden
	}
	var parent WorkspaceID
	if err := s.queryRow(ctx, tx, `SELECT managing_workspace_id FROM managed_workspace_relationships WHERE workspace_id = ?`, target).Scan(&parent); err != nil {
		return err
	}
	if parent != actor.WorkspaceID {
		return ErrForbidden
	}
	var result sql.Result
	var err error
	if restricted {
		result, err = s.exec(ctx, tx, `INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, ?) ON CONFLICT (workspace_id, feature) DO NOTHING`, target, feature)
	} else {
		result, err = s.exec(ctx, tx, `DELETE FROM managed_feature_restrictions WHERE workspace_id = ? AND feature = ?`, target, feature)
	}
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	// Database triggers advance revisions on row changes. Advance no-op writes here.
	if changed == 0 {
		if _, err := s.exec(ctx, tx, `INSERT INTO managed_feature_revisions (workspace_id, feature, revision) VALUES (?, ?, 1) ON CONFLICT (workspace_id, feature) DO UPDATE SET revision = managed_feature_revisions.revision + 1`, target, feature); err != nil {
			return err
		}
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "managed_workspace.feature_restriction", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "workspace", TargetKey: int64(target), Action: "managed_workspace.feature_restriction", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: metadata(map[string]any{"feature": feature, "restricted": restricted}), CreatedAt: s.now().UTC()}); err != nil {
		return err
	}
	return nil
}

func featureForPermission(permission Permission) string {
	switch permission {
	case "clients:read", "clients:create", "clients:update", "clients:archive", "clients:restore", "clients:delete",
		"communication_preferences:read", "communication_preferences:create",
		"client_followups:read", "client_followups:create", "client_followups:cancel",
		"client_fields:read", "client_fields:create", "client_fields:archive", "client_fields:restore", "client_fields:delete", "client_email_verification:manage", "customer_grants:manage",
		"review_cases:read", "review_cases:create", "review_cases:resolve",
		"engagements:read", "engagements:create", "engagements:update", "engagements:delete",
		"engagement_stages:read", "engagement_stages:create", "engagement_stages:update", "engagement_stages:archive",
		"public_intake:manage":
		return "clients"
	case "bookings:read", "bookings:create", "bookings:update",
		"catalog_entries:read", "catalog_entries:create", "catalog_entries:update", "catalog_entries:archive", "catalog_entries:restore", "catalog_entries:delete",
		"prices:read", "prices:create", "prices:update", "prices:delete":
		return "catalog"
	case "transactions:read", "transactions:create", "transactions:update", "transactions:void", "transaction_totals:read",
		"payment_methods:read", "payment_methods:create", "payment_methods:update",
		"expense_categories:read", "expense_categories:create", "expense_categories:update", "expense_categories:archive":
		return "transactions"
	case "finance_accounts:read", "finance_accounts:create", "finance_accounts:update", "payables:read", "payables:create", "payables:update":
		return "finance"
	case "inventory:read", "inventory:create", "inventory:update":
		return "inventory"
	case "files:read", "files:create":
		return "files"
	default:
		return ""
	}
}

// InstalledManagedFeatures reports profiles whose migrations are present.
func (s *Service) InstalledManagedFeatures(ctx context.Context) ([]string, error) {
	order := []string{"clients", "catalog", "transactions", "finance", "inventory", "files"}
	ids := make([]string, 0, len(order))
	for _, feature := range order {
		ids = append(ids, managedFeatureMigrationIDs[feature])
	}
	rows, err := s.db.QueryContext(ctx, s.bind(`SELECT migration_id FROM schema_migrations_streamed WHERE stream = 'template' AND migration_id IN (?, ?, ?, ?, ?, ?)`), ids[0], ids[1], ids[2], ids[3], ids[4], ids[5])
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	installed := make(map[string]bool, len(ids))
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		installed[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	features := make([]string, 0, len(order))
	for _, feature := range order {
		if installed[managedFeatureMigrationIDs[feature]] {
			features = append(features, feature)
		}
	}
	return features, nil
}
