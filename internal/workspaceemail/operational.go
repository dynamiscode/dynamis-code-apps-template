package workspaceemail

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

const (
	OperationalApprovalStatusNotConfigured = "not_configured"
	OperationalApprovalStatusApproved      = "approved"
	OperationalApprovalStatusWithdrawn     = "withdrawn"

	OperationalApprovalActionApprove  = "approve"
	OperationalApprovalActionWithdraw = "withdraw"

	// OperationalEmailPolicyVersion identifies the policy and template
	// categories an owner/admin approval covers. A stored approval for another
	// version suppresses operational dispatch as changed until it is approved again.
	OperationalEmailPolicyVersion = "dcs-427-operational-email-v1"

	OperationalBasisReasonMissing   = "operational-basis-missing"
	OperationalBasisReasonWithdrawn = "operational-basis-withdrawn"
	OperationalBasisReasonChanged   = "operational-basis-changed"

	maxOperationalLawfulBasisRunes = 2000
)

var (
	ErrOperationalApprovalInvalid  = errors.New("operational email approval is invalid")
	ErrOperationalApprovalConflict = errors.New("operational email approval changed")
)

var requiredOperationalCategories = []string{
	"booking-reminder",
	"group-reservation-reminder",
	"client-outbound-message-operational",
}

// RequiredOperationalCategories lists the operational email purposes covered
// by the workspace approval. Receivable reminders use their own owner-approved
// finance settings and lawful basis instead.
func RequiredOperationalCategories() []string {
	return append([]string(nil), requiredOperationalCategories...)
}

// OperationalApproval is the effective workspace approval for operational
// email, with the stored actor/time/basis/policy evidence and a fail-closed
// dispatch reason when the approval is missing, withdrawn or changed.
type OperationalApproval struct {
	Status                string           `json:"status"`
	Effective             bool             `json:"effective"`
	Reason                string           `json:"reason"`
	LawfulBasis           string           `json:"lawfulBasis"`
	PolicyVersion         string           `json:"policyVersion"`
	RequiredPolicyVersion string           `json:"requiredPolicyVersion"`
	Categories            []string         `json:"categories"`
	RequiredCategories    []string         `json:"requiredCategories"`
	Revision              int64            `json:"revision"`
	ApprovedByUserID      *identity.UserID `json:"approvedByUserId"`
	ApprovedAt            *time.Time       `json:"approvedAt"`
	WithdrawnByUserID     *identity.UserID `json:"withdrawnByUserId"`
	WithdrawnAt           *time.Time       `json:"withdrawnAt"`
	UpdatedAt             *time.Time       `json:"updatedAt"`
	CanManage             bool             `json:"canManage"`
}

type OperationalApprovalInput struct {
	Action           string
	LawfulBasis      string
	ExpectedRevision int64
}

func initialOperationalApproval() OperationalApproval {
	return OperationalApproval{
		Status:                OperationalApprovalStatusNotConfigured,
		Reason:                OperationalBasisReasonMissing,
		RequiredPolicyVersion: OperationalEmailPolicyVersion,
		Categories:            []string{},
		RequiredCategories:    RequiredOperationalCategories(),
	}
}

// DefaultOperationalApproval is the fail-closed view when no approval record exists.
func DefaultOperationalApproval() OperationalApproval { return initialOperationalApproval() }

// LoadOperationalApprovalTx reads and evaluates the workspace operational
// email approval inside the caller's transaction. It never returns secrets.
func LoadOperationalApprovalTx(ctx context.Context, tx *sql.Tx, driver config.DatabaseDriver, workspaceID identity.WorkspaceID) (OperationalApproval, error) {
	view := initialOperationalApproval()
	var status, basis, policyVersion, categoriesJSON, updatedAt string
	var revision int64
	var approvedBy, withdrawnBy sql.NullInt64
	var approvedAt, withdrawnAt sql.NullString
	err := tx.QueryRowContext(ctx, database.Rebind(driver, `SELECT status, lawful_basis, policy_version, categories, revision, approved_by_user_id, approved_at, withdrawn_by_user_id, withdrawn_at, updated_at FROM workspace_email_operational_approvals WHERE workspace_id = ?`), workspaceID).Scan(
		&status, &basis, &policyVersion, &categoriesJSON, &revision, &approvedBy, &approvedAt, &withdrawnBy, &withdrawnAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return view, nil
	}
	if err != nil {
		return OperationalApproval{}, err
	}
	view.Status = status
	view.LawfulBasis = basis
	view.PolicyVersion = policyVersion
	view.Revision = revision
	var categories []string
	if json.Unmarshal([]byte(categoriesJSON), &categories) == nil && categories != nil {
		view.Categories = categories
	}
	if approvedBy.Valid {
		id := identity.UserID(approvedBy.Int64)
		view.ApprovedByUserID = &id
	}
	if approvedAt.Valid {
		if parsed, parseErr := time.Parse(time.RFC3339Nano, approvedAt.String); parseErr == nil {
			view.ApprovedAt = &parsed
		}
	}
	if withdrawnBy.Valid {
		id := identity.UserID(withdrawnBy.Int64)
		view.WithdrawnByUserID = &id
	}
	if withdrawnAt.Valid {
		if parsed, parseErr := time.Parse(time.RFC3339Nano, withdrawnAt.String); parseErr == nil {
			view.WithdrawnAt = &parsed
		}
	}
	if parsed, parseErr := time.Parse(time.RFC3339Nano, updatedAt); parseErr == nil {
		view.UpdatedAt = &parsed
	}
	switch {
	case status == OperationalApprovalStatusWithdrawn:
		view.Reason = OperationalBasisReasonWithdrawn
	case status != OperationalApprovalStatusApproved || revision <= 0 || strings.TrimSpace(basis) == "" ||
		view.ApprovedByUserID == nil || *view.ApprovedByUserID == 0 || view.ApprovedAt == nil:
		view.Reason = OperationalBasisReasonMissing
	case policyVersion != OperationalEmailPolicyVersion || !operationalCategoriesCovered(view.Categories):
		view.Reason = OperationalBasisReasonChanged
	default:
		view.Effective = true
		view.Reason = ""
	}
	return view, nil
}

func operationalCategoriesCovered(categories []string) bool {
	seen := make(map[string]bool, len(categories))
	for _, category := range categories {
		seen[category] = true
	}
	for _, required := range requiredOperationalCategories {
		if !seen[required] {
			return false
		}
	}
	return true
}

func validOperationalApprovalInput(input OperationalApprovalInput) (OperationalApprovalInput, error) {
	input.Action = strings.TrimSpace(input.Action)
	input.LawfulBasis = strings.TrimSpace(input.LawfulBasis)
	if input.ExpectedRevision < 0 {
		return OperationalApprovalInput{}, ErrOperationalApprovalInvalid
	}
	switch input.Action {
	case OperationalApprovalActionApprove:
		if input.LawfulBasis == "" || !utf8.ValidString(input.LawfulBasis) ||
			utf8.RuneCountInString(input.LawfulBasis) > maxOperationalLawfulBasisRunes {
			return OperationalApprovalInput{}, ErrOperationalApprovalInvalid
		}
	case OperationalApprovalActionWithdraw:
		input.LawfulBasis = ""
	default:
		return OperationalApprovalInput{}, ErrOperationalApprovalInvalid
	}
	return input, nil
}

// SaveOperationalApproval records or withdraws the owner/admin approval for
// operational email. The approving actor and time, approved lawful basis and
// current policy/category version are stored; only owners and administrators
// may change it.
func (s *Service) SaveOperationalApproval(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input OperationalApprovalInput, audit identity.AuditContext) (OperationalApproval, error) {
	input, err := validOperationalApprovalInput(input)
	if err != nil {
		return OperationalApproval{}, err
	}
	var lastErr error
	for range 5 {
		view, err := s.saveOperationalApproval(ctx, actor, workspaceID, input, audit)
		if err == nil || !operationalSerializationFailure(err) {
			return view, err
		}
		lastErr = err
	}
	return OperationalApproval{}, lastErr
}

func operationalSerializationFailure(err error) bool {
	var state interface{ SQLState() string }
	if !errors.As(err, &state) {
		return false
	}
	code := state.SQLState()
	return code == "40001" || code == "40P01"
}

func (s *Service) saveOperationalApproval(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input OperationalApprovalInput, audit identity.AuditContext) (OperationalApproval, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return OperationalApproval{}, err
	}
	defer tx.Rollback()
	current, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "workspace_email:update")
	if err != nil {
		return OperationalApproval{}, identity.ErrForbidden
	}
	if current.Role != identity.Owner && current.Role != identity.Admin {
		return OperationalApproval{}, identity.ErrForbidden
	}
	existing, err := LoadOperationalApprovalTx(ctx, tx, s.driver, workspaceID)
	if err != nil {
		return OperationalApproval{}, err
	}
	existingRevision := int64(0)
	if existing.Status != OperationalApprovalStatusNotConfigured {
		existingRevision = existing.Revision
	}
	if input.ExpectedRevision != existingRevision {
		return OperationalApproval{}, ErrOperationalApprovalConflict
	}
	now := time.Now().UTC()
	if input.Action == OperationalApprovalActionWithdraw {
		if existing.Status == OperationalApprovalStatusNotConfigured {
			return existing, nil
		}
		if _, err := s.exec(ctx, tx, `UPDATE workspace_email_operational_approvals SET status = 'withdrawn', withdrawn_by_user_id = ?, withdrawn_at = ?, revision = revision + 1, updated_at = ? WHERE workspace_id = ?`, actor.UserID, formatStamp(now), formatStamp(now), workspaceID); err != nil {
			return OperationalApproval{}, err
		}
		if err := s.recordOperationalApprovalAuditTx(ctx, tx, actor, workspaceID, audit, "workspace_email.operational_approval_withdrawn", "workspace_email.operational_approval.withdraw", now, existingRevision+1, OperationalApprovalStatusWithdrawn); err != nil {
			return OperationalApproval{}, err
		}
		updated, err := LoadOperationalApprovalTx(ctx, tx, s.driver, workspaceID)
		if err != nil {
			return OperationalApproval{}, err
		}
		updated.CanManage = true
		if err := tx.Commit(); err != nil {
			return OperationalApproval{}, err
		}
		return updated, nil
	}
	categories, err := json.Marshal(RequiredOperationalCategories())
	if err != nil {
		return OperationalApproval{}, err
	}
	if existing.Status == OperationalApprovalStatusNotConfigured {
		if _, err := s.exec(ctx, tx, `INSERT INTO workspace_email_operational_approvals (
			workspace_id, status, lawful_basis, policy_version, categories, revision,
			approved_by_user_id, approved_at, withdrawn_by_user_id, withdrawn_at, updated_at
		) VALUES (?, 'approved', ?, ?, ?, 1, ?, ?, NULL, NULL, ?)`,
			workspaceID, input.LawfulBasis, OperationalEmailPolicyVersion, string(categories), actor.UserID, formatStamp(now), formatStamp(now)); err != nil {
			return OperationalApproval{}, err
		}
	} else {
		if _, err := s.exec(ctx, tx, `UPDATE workspace_email_operational_approvals SET
			status = 'approved', lawful_basis = ?, policy_version = ?, categories = ?,
			revision = revision + 1, approved_by_user_id = ?, approved_at = ?,
			withdrawn_by_user_id = NULL, withdrawn_at = NULL, updated_at = ?
			WHERE workspace_id = ?`,
			input.LawfulBasis, OperationalEmailPolicyVersion, string(categories), actor.UserID, formatStamp(now), formatStamp(now), workspaceID); err != nil {
			return OperationalApproval{}, err
		}
	}
	if err := s.recordOperationalApprovalAuditTx(ctx, tx, actor, workspaceID, audit, "workspace_email.operational_approval_approved", "workspace_email.operational_approval.approve", now, existingRevision+1, OperationalApprovalStatusApproved); err != nil {
		return OperationalApproval{}, err
	}
	updated, err := LoadOperationalApprovalTx(ctx, tx, s.driver, workspaceID)
	if err != nil {
		return OperationalApproval{}, err
	}
	updated.CanManage = true
	if err := tx.Commit(); err != nil {
		return OperationalApproval{}, err
	}
	return updated, nil
}

func formatStamp(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }

func (s *Service) recordOperationalApprovalAuditTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, audit identity.AuditContext, eventType, action string, at time.Time, revision int64, status string) error {
	authMethod := actor.AuthMethod
	if authMethod == "" {
		authMethod = "session"
	}
	metadata, err := json.Marshal(map[string]any{
		"status": status, "policyVersion": OperationalEmailPolicyVersion,
		"categories": RequiredOperationalCategories(), "revision": revision,
	})
	if err != nil {
		return err
	}
	return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: eventType, ActorUserID: actor.UserID, AuthMethod: authMethod,
		WorkspaceID: workspaceID, TargetType: "workspace_email_operational_approval", TargetKey: int64(workspaceID),
		Action: action, Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress, Metadata: string(metadata), CreatedAt: at,
	})
}
