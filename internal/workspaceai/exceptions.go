package workspaceai

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

var (
	ErrExceptionConfirmation = errors.New("review and confirm the approval exception changes before saving")
	ErrExceptionStale        = errors.New("approval exception settings changed; review and save again")
	ErrExceptionCatalogStale = errors.New("the approval exception catalog changed; reload and review again")
	ErrExceptionNotApproved  = errors.New("the selected action is not approved for activation")
	ErrExceptionNotEnabled   = errors.New("the selected action is not enabled for this workspace")
)

// ExceptionRevocation tells the assistant policy hook that one named member's
// exception grant ended, so queued automatic work for that action cannot revive.
type ExceptionRevocation struct {
	UserID int64
	Action string
	Reason string
}

// ExceptionDecision is the live server-side answer to whether one action may
// use an Unrestricted exception for one member right now.
type ExceptionDecision struct {
	Allowed        bool
	Reason         string
	CatalogVersion string
	GrantVersion   string
}

// ExceptionActionView is one modification action in the owner view. Read tools
// never appear here.
type ExceptionActionView struct {
	Action                string `json:"action"`
	Title                 string `json:"title"`
	Description           string `json:"description"`
	RiskClass             string `json:"riskClass"`
	RiskCategory          string `json:"riskCategory,omitempty"`
	ClassificationVersion string `json:"classificationVersion"`
	Candidate             bool   `json:"candidate"`
	AuditAction           string `json:"auditAction"`
	Recovery              string `json:"recovery"`
	Activation            string `json:"activation"`
	CatalogVersion        string `json:"catalogVersion"`
	SecurityReviewRef     string `json:"securityReviewRef,omitempty"`
	RecoveryEvidenceRef   string `json:"recoveryEvidenceRef,omitempty"`
	Enabled               bool   `json:"enabled"`
	Stale                 bool   `json:"stale"`
}

// ExceptionGrantView is one named member's grant of one named action.
type ExceptionGrantView struct {
	UserID         int64  `json:"userId"`
	Action         string `json:"action"`
	CatalogVersion string `json:"catalogVersion"`
	GrantedAt      string `json:"grantedAt"`
	Active         bool   `json:"active"`
	Stale          bool   `json:"stale"`
}

// ExceptionsView is the owner-only approval exception settings response.
type ExceptionsView struct {
	CatalogVersion string                `json:"catalogVersion"`
	Revision       int64                 `json:"revision"`
	Actions        []ExceptionActionView `json:"actions"`
	Grants         []ExceptionGrantView  `json:"grants"`
	Members        []MemberAccess        `json:"members"`
}

// ExceptionGrantInput names one member and one catalog action. Wildcard and
// role-only grants cannot be expressed.
type ExceptionGrantInput struct {
	UserID int64
	Action string
}

// SaveExceptionsInput is the owner's explicit exception configuration.
type SaveExceptionsInput struct {
	Revision       int64
	CatalogVersion string
	EnabledActions []string
	Grants         []ExceptionGrantInput
	Confirmed      bool
}

// UnrestrictedCatalog returns the current server-owned versioned catalog built
// from registered tools and server-only activation state.
func (s *Service) UnrestrictedCatalog() []workspacetools.CatalogEntry {
	if s.catalogTools == nil {
		return []workspacetools.CatalogEntry{}
	}
	return workspacetools.BuildUnrestrictedCatalog(s.catalogTools(), s.catalogFixture)
}

func findCatalogEntry(entries []workspacetools.CatalogEntry, action string) (workspacetools.CatalogEntry, bool) {
	for _, entry := range entries {
		if entry.Action == action {
			return entry, true
		}
	}
	return workspacetools.CatalogEntry{}, false
}

type exceptionEnablementRow struct {
	action         string
	catalogVersion string
	enabledAt      string
}

type exceptionGrantRow struct {
	userID         int64
	action         string
	catalogVersion string
	grantVersion   string
	grantedAt      string
}

func grantKey(userID int64, action string) string {
	return fmt.Sprintf("%d|%s", userID, action)
}

func (s *Service) loadExceptionEnablements(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID) (map[string]exceptionEnablementRow, error) {
	rows, err := queryer.QueryContext(ctx, s.bind(`
		SELECT action_name, catalog_version, enabled_at
		FROM ai_unrestricted_action_enablements WHERE workspace_id = ?
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]exceptionEnablementRow)
	for rows.Next() {
		var row exceptionEnablementRow
		if err := rows.Scan(&row.action, &row.catalogVersion, &row.enabledAt); err != nil {
			return nil, err
		}
		result[row.action] = row
	}
	return result, rows.Err()
}

func (s *Service) loadExceptionGrants(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID) (map[string]exceptionGrantRow, error) {
	rows, err := queryer.QueryContext(ctx, s.bind(`
		SELECT user_id, action_name, catalog_version, grant_version, granted_at
		FROM ai_unrestricted_action_grants WHERE workspace_id = ?
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]exceptionGrantRow)
	for rows.Next() {
		var row exceptionGrantRow
		if err := rows.Scan(&row.userID, &row.action, &row.catalogVersion, &row.grantVersion, &row.grantedAt); err != nil {
			return nil, err
		}
		result[grantKey(row.userID, row.action)] = row
	}
	return result, rows.Err()
}

func (s *Service) loadExceptionRevision(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID) (int64, bool, error) {
	var revision int64
	err := s.queryRow(ctx, queryer, `SELECT revision FROM ai_unrestricted_exception_settings WHERE workspace_id = ?`, workspaceID).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return 1, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return revision, true, nil
}

func exceptionActionViews(entries []workspacetools.CatalogEntry, enablements map[string]exceptionEnablementRow) []ExceptionActionView {
	views := make([]ExceptionActionView, 0, len(entries))
	for _, entry := range entries {
		enabled := false
		stale := false
		if row, ok := enablements[entry.Action]; ok {
			if row.catalogVersion == workspacetools.UnrestrictedCatalogVersion && entry.Activation.Status == workspacetools.ActivationApproved {
				enabled = true
			} else if row.catalogVersion != workspacetools.UnrestrictedCatalogVersion {
				stale = true
			}
		}
		views = append(views, ExceptionActionView{
			Action: entry.Action, Title: entry.Title, Description: entry.Description,
			RiskClass: entry.RiskClass, RiskCategory: entry.RiskCategory,
			ClassificationVersion: entry.ClassificationVersion, Candidate: entry.Candidate,
			AuditAction: entry.AuditAction, Recovery: entry.Recovery,
			Activation: entry.Activation.Status, CatalogVersion: entry.Activation.CatalogVersion,
			SecurityReviewRef: entry.Activation.SecurityReviewRef, RecoveryEvidenceRef: entry.Activation.RecoveryEvidenceRef,
			Enabled: enabled, Stale: stale,
		})
	}
	return views
}

func exceptionGrantViews(grants map[string]exceptionGrantRow, entries map[string]workspacetools.CatalogEntry, enablements map[string]exceptionEnablementRow) []ExceptionGrantView {
	views := make([]ExceptionGrantView, 0, len(grants))
	for _, row := range grants {
		entry, found := entries[row.action]
		enabled := false
		if enable, ok := enablements[row.action]; ok && enable.catalogVersion == workspacetools.UnrestrictedCatalogVersion {
			enabled = entry.Activation.Status == workspacetools.ActivationApproved
		}
		current := found && row.catalogVersion == workspacetools.UnrestrictedCatalogVersion && row.grantVersion != ""
		active := current && enabled
		stale := !current || !enabled
		views = append(views, ExceptionGrantView{
			UserID: row.userID, Action: row.action, CatalogVersion: row.catalogVersion,
			GrantedAt: row.grantedAt, Active: active, Stale: stale,
		})
	}
	// Stable order for a predictable owner screen and accessible table reading.
	for i := 1; i < len(views); i++ {
		for j := i; j > 0 && (views[j-1].Action > views[j].Action ||
			(views[j-1].Action == views[j].Action && views[j-1].UserID > views[j].UserID)); j-- {
			views[j-1], views[j] = views[j], views[j-1]
		}
	}
	return views
}

// Exceptions returns the owner-only modification-action catalog, workspace
// enablement and named member grants. Pending entries are never reported as
// approved or enabled.
func (s *Service) Exceptions(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (ExceptionsView, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return ExceptionsView{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeOwnerTx(ctx, tx, actor, workspaceID); err != nil {
		return ExceptionsView{}, err
	}
	entries := s.UnrestrictedCatalog()
	enablements, err := s.loadExceptionEnablements(ctx, tx, workspaceID)
	if err != nil {
		return ExceptionsView{}, err
	}
	grants, err := s.loadExceptionGrants(ctx, tx, workspaceID)
	if err != nil {
		return ExceptionsView{}, err
	}
	revision, _, err := s.loadExceptionRevision(ctx, tx, workspaceID)
	if err != nil {
		return ExceptionsView{}, err
	}
	state, err := s.loadState(ctx, tx, workspaceID)
	if err != nil {
		return ExceptionsView{}, err
	}
	members, err := s.memberAccess(ctx, tx, workspaceID, state)
	if err != nil {
		return ExceptionsView{}, err
	}
	entryMap := make(map[string]workspacetools.CatalogEntry, len(entries))
	for _, entry := range entries {
		entryMap[entry.Action] = entry
	}
	if err := tx.Commit(); err != nil {
		return ExceptionsView{}, err
	}
	return ExceptionsView{
		CatalogVersion: workspacetools.UnrestrictedCatalogVersion,
		Revision:       revision,
		Actions:        exceptionActionViews(entries, enablements),
		Grants:         exceptionGrantViews(grants, entryMap, enablements),
		Members:        members,
	}, nil
}

func exceptionActionFieldError(message string) error {
	return &InvalidError{Fields: map[string]string{"enabledActions": message}}
}

func validateExceptionAction(action string) bool {
	trimmed := strings.TrimSpace(action)
	return trimmed != "" && trimmed == action && !strings.Contains(action, "*") && len(action) <= 128
}

// SaveExceptions stores the workspace's enabled catalog subset and named-member
// grants after owner review and confirmation. Wildcards and role-only grants
// are rejected. Every enablement, disablement, grant and revocation is audited
// in the same transaction; audit failure rolls the mutation back.
func (s *Service) SaveExceptions(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input SaveExceptionsInput, audit identity.AuditContext) (ExceptionsView, error) {
	if input.Revision < 1 {
		return ExceptionsView{}, &InvalidError{Fields: map[string]string{"revision": "The revision is invalid."}}
	}
	if strings.TrimSpace(input.CatalogVersion) != workspacetools.UnrestrictedCatalogVersion {
		return ExceptionsView{}, ErrExceptionCatalogStale
	}
	entries := s.UnrestrictedCatalog()
	entryMap := make(map[string]workspacetools.CatalogEntry, len(entries))
	for _, entry := range entries {
		entryMap[entry.Action] = entry
	}
	enabledSet := make(map[string]bool, len(input.EnabledActions))
	for _, raw := range input.EnabledActions {
		action := strings.TrimSpace(raw)
		if !validateExceptionAction(action) || action != raw {
			return ExceptionsView{}, exceptionActionFieldError("Choose only named catalog actions; wildcards are not allowed.")
		}
		if enabledSet[action] {
			return ExceptionsView{}, exceptionActionFieldError("Each action can be enabled once.")
		}
		entry, found := entryMap[action]
		if !found {
			return ExceptionsView{}, exceptionActionFieldError("Choose only actions in the current modification-action catalog.")
		}
		if entry.Activation.Status != workspacetools.ActivationApproved {
			return ExceptionsView{}, ErrExceptionNotApproved
		}
		enabledSet[action] = true
	}
	grantSet := make(map[string]ExceptionGrantInput, len(input.Grants))
	for _, raw := range input.Grants {
		action := strings.TrimSpace(raw.Action)
		if raw.UserID <= 0 {
			return ExceptionsView{}, &InvalidError{Fields: map[string]string{"grants": "Choose one named workspace member for each grant."}}
		}
		if !validateExceptionAction(action) || action != raw.Action {
			return ExceptionsView{}, &InvalidError{Fields: map[string]string{"grants": "Choose only named enabled actions; wildcards and role-only grants are not allowed."}}
		}
		if !enabledSet[action] {
			return ExceptionsView{}, ErrExceptionNotEnabled
		}
		entry, found := entryMap[action]
		if !found || entry.Activation.Status != workspacetools.ActivationApproved {
			return ExceptionsView{}, ErrExceptionNotApproved
		}
		key := grantKey(raw.UserID, action)
		if _, duplicate := grantSet[key]; duplicate {
			return ExceptionsView{}, &InvalidError{Fields: map[string]string{"grants": "Each member and action pair can be granted once."}}
		}
		grantSet[key] = ExceptionGrantInput{UserID: raw.UserID, Action: action}
	}

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ExceptionsView{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeOwnerTx(ctx, tx, actor, workspaceID); err != nil {
		return ExceptionsView{}, err
	}
	revision, revisionFound, err := s.loadExceptionRevision(ctx, tx, workspaceID)
	if err != nil {
		return ExceptionsView{}, err
	}
	if revision != input.Revision {
		return ExceptionsView{}, ErrExceptionStale
	}
	members, err := s.listMembers(ctx, tx, workspaceID)
	if err != nil {
		return ExceptionsView{}, err
	}
	memberSet := make(map[int64]bool, len(members))
	for _, member := range members {
		memberSet[int64(member.userID)] = true
	}
	for _, grant := range grantSet {
		if !memberSet[grant.UserID] {
			return ExceptionsView{}, &InvalidError{Fields: map[string]string{"grants": "Choose only current workspace members."}}
		}
		if _, enabled := enabledSet[grant.Action]; !enabled {
			return ExceptionsView{}, ErrExceptionNotEnabled
		}
	}
	existingEnablements, err := s.loadExceptionEnablements(ctx, tx, workspaceID)
	if err != nil {
		return ExceptionsView{}, err
	}
	existingGrants, err := s.loadExceptionGrants(ctx, tx, workspaceID)
	if err != nil {
		return ExceptionsView{}, err
	}

	currentVersion := workspacetools.UnrestrictedCatalogVersion
	disableSet := make(map[string]exceptionEnablementRow)
	var enableActions []string
	for action, row := range existingEnablements {
		if !enabledSet[action] || row.catalogVersion != currentVersion {
			disableSet[action] = row
		}
		if enabledSet[action] && row.catalogVersion != currentVersion {
			enableActions = append(enableActions, action)
		}
	}
	for action := range enabledSet {
		if row, exists := existingEnablements[action]; !exists || row.catalogVersion != currentVersion {
			already := false
			for _, candidate := range enableActions {
				if candidate == action {
					already = true
					break
				}
			}
			if !already {
				enableActions = append(enableActions, action)
			}
		}
	}
	// Sort for deterministic audit ordering.
	for i := 1; i < len(enableActions); i++ {
		for j := i; j > 0 && enableActions[j-1] > enableActions[j]; j-- {
			enableActions[j-1], enableActions[j] = enableActions[j], enableActions[j-1]
		}
	}
	revokeGrants := make(map[string]exceptionGrantRow)
	grantInserts := make([]ExceptionGrantInput, 0)
	for key, row := range existingGrants {
		desired, wanted := grantSet[key]
		enablement, enabledRow := existingEnablements[row.action]
		stillEnabled := enabledSet[row.action] && enabledRow && enablement.catalogVersion == currentVersion
		if !wanted || row.catalogVersion != currentVersion || !stillEnabled || desired.Action != row.action || desired.UserID != row.userID {
			revokeGrants[key] = row
		}
	}
	for key, grant := range grantSet {
		row, exists := existingGrants[key]
		_, revoked := revokeGrants[key]
		if !exists || row.catalogVersion != currentVersion || revoked {
			grantInserts = append(grantInserts, grant)
		}
	}
	// Sort grant inserts deterministically.
	for i := 1; i < len(grantInserts); i++ {
		for j := i; j > 0 && (grantInserts[j-1].Action > grantInserts[j].Action ||
			(grantInserts[j-1].Action == grantInserts[j].Action && grantInserts[j-1].UserID > grantInserts[j].UserID)); j-- {
			grantInserts[j-1], grantInserts[j] = grantInserts[j], grantInserts[j-1]
		}
	}
	changed := len(disableSet) > 0 || len(enableActions) > 0 || len(revokeGrants) > 0 || len(grantInserts) > 0
	if changed && !input.Confirmed {
		return ExceptionsView{}, ErrExceptionConfirmation
	}
	now := s.now().UTC()
	revocations := make([]ExceptionRevocation, 0, len(revokeGrants)+len(disableSet))
	record := func(eventType, action, outcome string, extra map[string]any) error {
		return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
			EventType: eventType, ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
			WorkspaceID: workspaceID, TargetType: "workspace", TargetKey: int64(workspaceID),
			Action: action, Outcome: outcome, RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
			Metadata: metadata(extra), CreatedAt: now,
		})
	}
	// Disable workspace actions (and their grants) or drop stale versions first.
	for _, action := range sortedStringKeys(disableSet) {
		row := disableSet[action]
		if _, err := s.exec(ctx, tx, `DELETE FROM ai_unrestricted_action_enablements WHERE workspace_id = ? AND action_name = ? AND catalog_version = ?`,
			workspaceID, action, row.catalogVersion); err != nil {
			return ExceptionsView{}, err
		}
		if err := record("assistant.exception.workspace_disabled", "assistant.exception.workspace.disable", "success", map[string]any{
			"action": action, "catalogVersion": row.catalogVersion, "reason": exceptionDisableReason(row.catalogVersion, currentVersion),
		}); err != nil {
			return ExceptionsView{}, err
		}
		for key, grant := range existingGrants {
			if grant.action != action {
				continue
			}
			if _, already := revokeGrants[key]; already {
				continue
			}
			revokeGrants[key] = grant
		}
	}
	for _, key := range sortedGrantKeys(revokeGrants) {
		row := revokeGrants[key]
		result, err := s.exec(ctx, tx, `DELETE FROM ai_unrestricted_action_grants WHERE workspace_id = ? AND user_id = ? AND action_name = ? AND catalog_version = ?`,
			workspaceID, row.userID, row.action, row.catalogVersion)
		if err != nil {
			return ExceptionsView{}, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return ExceptionsView{}, err
		}
		if affected != 1 {
			continue
		}
		reason := "revoked"
		if _, disabled := disableSet[row.action]; disabled {
			reason = "workspace_disabled"
		} else if row.catalogVersion != currentVersion {
			reason = "catalog_stale"
		}
		if err := record("assistant.exception.revoked", "assistant.exception.revoke", "success", map[string]any{
			"userId": row.userID, "action": row.action, "catalogVersion": row.catalogVersion,
			"grantVersion": row.grantVersion, "reason": reason,
		}); err != nil {
			return ExceptionsView{}, err
		}
		revocations = append(revocations, ExceptionRevocation{UserID: row.userID, Action: row.action, Reason: reason})
	}
	for _, action := range enableActions {
		result, err := s.exec(ctx, tx, `INSERT INTO ai_unrestricted_action_enablements (workspace_id, action_name, catalog_version, enabled_by_user_id, enabled_at)
			VALUES (?, ?, ?, ?, ?) ON CONFLICT (workspace_id, action_name) DO UPDATE SET catalog_version = excluded.catalog_version, enabled_by_user_id = excluded.enabled_by_user_id, enabled_at = excluded.enabled_at`,
			workspaceID, action, currentVersion, actor.UserID, stamp(now))
		if err != nil {
			return ExceptionsView{}, err
		}
		_ = result
		if err := record("assistant.exception.workspace_enabled", "assistant.exception.workspace.enable", "success", map[string]any{
			"action": action, "catalogVersion": currentVersion,
		}); err != nil {
			return ExceptionsView{}, err
		}
	}
	for _, grant := range grantInserts {
		grantVersion, err := id.New()
		if err != nil {
			return ExceptionsView{}, err
		}
		if _, err := s.exec(ctx, tx, `INSERT INTO ai_unrestricted_action_grants (workspace_id, user_id, action_name, catalog_version, grant_version, granted_by_user_id, granted_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (workspace_id, user_id, action_name) DO UPDATE SET catalog_version = excluded.catalog_version, grant_version = excluded.grant_version, granted_by_user_id = excluded.granted_by_user_id, granted_at = excluded.granted_at`,
			workspaceID, grant.UserID, grant.Action, currentVersion, grantVersion, actor.UserID, stamp(now)); err != nil {
			return ExceptionsView{}, err
		}
		if err := record("assistant.exception.granted", "assistant.exception.grant", "success", map[string]any{
			"userId": grant.UserID, "action": grant.Action, "catalogVersion": currentVersion, "grantVersion": grantVersion,
		}); err != nil {
			return ExceptionsView{}, err
		}
	}
	nextRevision := revision + 1
	if revisionFound {
		result, err := s.exec(ctx, tx, `UPDATE ai_unrestricted_exception_settings SET revision = ?, updated_at = ? WHERE workspace_id = ? AND revision = ?`,
			nextRevision, stamp(now), workspaceID, revision)
		if err != nil {
			return ExceptionsView{}, err
		}
		if affected, err := result.RowsAffected(); err != nil {
			return ExceptionsView{}, err
		} else if affected != 1 {
			return ExceptionsView{}, ErrExceptionStale
		}
	} else {
		result, err := s.exec(ctx, tx, `INSERT INTO ai_unrestricted_exception_settings (workspace_id, revision, updated_at) VALUES (?, ?, ?) ON CONFLICT (workspace_id) DO NOTHING`,
			workspaceID, nextRevision, stamp(now))
		if err != nil {
			return ExceptionsView{}, err
		}
		if affected, err := result.RowsAffected(); err != nil {
			return ExceptionsView{}, err
		} else if affected != 1 {
			return ExceptionsView{}, ErrExceptionStale
		}
	}
	if err := record("workspace_ai.exceptions_updated", "workspace_ai.update_exceptions", "success", map[string]any{
		"revision": nextRevision, "changed": changed, "enabledActionCount": len(enabledSet), "grantCount": len(grantSet),
	}); err != nil {
		return ExceptionsView{}, err
	}
	var cancelRuns []int64
	if s.effects != nil && len(revocations) > 0 {
		cancelRuns, err = s.effects.ReconcileExceptionRevocationsTx(ctx, tx, workspaceID, revocations, now)
		if err != nil {
			return ExceptionsView{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return ExceptionsView{}, err
	}
	if s.effects != nil && len(cancelRuns) > 0 {
		s.effects.CancelRuns(ctx, workspaceID, cancelRuns)
	}
	return s.Exceptions(ctx, actor, workspaceID)
}

func exceptionDisableReason(stored, current string) string {
	if stored != current {
		return "catalog_stale"
	}
	return "owner_disabled"
}

func sortedStringKeys(rows map[string]exceptionEnablementRow) []string {
	keys := make([]string, 0, len(rows))
	for key := range rows {
		keys = append(keys, key)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j-1] > keys[j]; j-- {
			keys[j-1], keys[j] = keys[j], keys[j-1]
		}
	}
	return keys
}

func sortedGrantKeys(rows map[string]exceptionGrantRow) []string {
	keys := make([]string, 0, len(rows))
	for key := range rows {
		keys = append(keys, key)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0; j-- {
			left, right := rows[keys[j-1]], rows[keys[j]]
			if left.action < right.action || (left.action == right.action && left.userID <= right.userID) {
				break
			}
			keys[j-1], keys[j] = keys[j], keys[j-1]
		}
	}
	return keys
}

func (s *Service) exceptionDecision(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID, userID identity.UserID, role identity.Role, action string) (ExceptionDecision, error) {
	entries := s.UnrestrictedCatalog()
	entry, found := findCatalogEntry(entries, action)
	if !found {
		return ExceptionDecision{Reason: "not_cataloged", CatalogVersion: workspacetools.UnrestrictedCatalogVersion}, nil
	}
	if entry.Activation.Status != workspacetools.ActivationApproved {
		return ExceptionDecision{Reason: "pending_security_review", CatalogVersion: workspacetools.UnrestrictedCatalogVersion}, nil
	}
	var enablementVersion string
	err := s.queryRow(ctx, queryer, `SELECT catalog_version FROM ai_unrestricted_action_enablements WHERE workspace_id = ? AND action_name = ?`, workspaceID, action).Scan(&enablementVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return ExceptionDecision{Reason: "not_enabled", CatalogVersion: workspacetools.UnrestrictedCatalogVersion}, nil
	}
	if err != nil {
		return ExceptionDecision{}, err
	}
	if enablementVersion != workspacetools.UnrestrictedCatalogVersion {
		return ExceptionDecision{Reason: "catalog_stale", CatalogVersion: workspacetools.UnrestrictedCatalogVersion}, nil
	}
	var grantVersion, grantCatalogVersion string
	err = s.queryRow(ctx, queryer, `
		SELECT grant_version, catalog_version FROM ai_unrestricted_action_grants
		WHERE workspace_id = ? AND action_name = ? AND user_id = ?
	`, workspaceID, action, userID).Scan(&grantVersion, &grantCatalogVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return ExceptionDecision{Reason: "not_granted", CatalogVersion: workspacetools.UnrestrictedCatalogVersion}, nil
	}
	if err != nil {
		return ExceptionDecision{}, err
	}
	if grantCatalogVersion != workspacetools.UnrestrictedCatalogVersion || grantVersion == "" {
		return ExceptionDecision{Reason: "grant_stale", CatalogVersion: workspacetools.UnrestrictedCatalogVersion}, nil
	}
	unrestricted, err := s.unrestrictedFor(ctx, queryer, workspaceID, userID, role)
	if err != nil {
		return ExceptionDecision{}, err
	}
	if !unrestricted.Allowed {
		return ExceptionDecision{Reason: "mode_not_allowed", CatalogVersion: workspacetools.UnrestrictedCatalogVersion}, nil
	}
	return ExceptionDecision{
		Allowed: true, CatalogVersion: workspacetools.UnrestrictedCatalogVersion, GrantVersion: grantVersion,
	}, nil
}

// ExceptionForTx resolves the live exception decision inside a transaction.
func (s *Service) ExceptionForTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userID identity.UserID, role identity.Role, action string) (ExceptionDecision, error) {
	return s.exceptionDecision(ctx, tx, workspaceID, userID, role, action)
}

// ExceptionFor resolves the live exception decision for a read path.
func (s *Service) ExceptionFor(ctx context.Context, workspaceID identity.WorkspaceID, userID identity.UserID, role identity.Role, action string) (ExceptionDecision, error) {
	return s.exceptionDecision(ctx, s.db, workspaceID, userID, role, action)
}

// ExceptionScope returns the approved, workspace-enabled, member-granted
// catalog entries for one member. It returns nothing unless the member holds
// both live Auto and Unrestricted grants.
func (s *Service) ExceptionScope(ctx context.Context, workspaceID identity.WorkspaceID, userID identity.UserID, role identity.Role) ([]workspacetools.CatalogEntry, error) {
	entries := s.UnrestrictedCatalog()
	scope := make([]workspacetools.CatalogEntry, 0, len(entries))
	for _, entry := range entries {
		decision, err := s.exceptionDecision(ctx, s.db, workspaceID, userID, role, entry.Action)
		if err != nil {
			return nil, err
		}
		if decision.Allowed {
			scope = append(scope, entry)
		}
	}
	return scope, nil
}
