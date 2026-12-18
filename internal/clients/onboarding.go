package clients

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

var ErrOnboardingBlocked = errors.New("onboarding action is blocked by its prerequisites")

type OnboardingPaymentEvidence struct {
	Revision int64
	Visible  bool
	Valid    bool
}

type OnboardingPaymentSource interface {
	OnboardingPaymentEvidence(context.Context, *sql.Tx, identity.Principal, identity.WorkspaceID, ClientID, string, int64) (OnboardingPaymentEvidence, error)
}

func (s *Service) SetOnboardingPaymentSource(source OnboardingPaymentSource) {
	s.onboardingPayments = source
}

func (s *Service) OnboardingTransactionsAvailable() bool {
	return s.onboardingPayments != nil
}

// OnboardingEvent is an attestation or action, not proof of signature or settlement.
type OnboardingEvent struct {
	Type              string           `json:"type"`
	ActorID           *identity.UserID `json:"actorId"`
	ActorName         string           `json:"actorName,omitempty"`
	CreatedAt         time.Time        `json:"createdAt"`
	EvidenceType      string           `json:"evidenceType,omitempty"`
	EvidenceReference string           `json:"evidenceReference,omitempty"`
	EngagementID      string           `json:"engagementId,omitempty"`
	AgreementRevision int64            `json:"-"`
}

type OnboardingState struct {
	Status      string            `json:"status"`
	Agreement   bool              `json:"agreement"`
	Payment     bool              `json:"payment"`
	Activated   bool              `json:"activated"`
	Orientation bool              `json:"orientation"`
	Welcome     bool              `json:"welcome"`
	History     []OnboardingEvent `json:"history"`
}

type OnboardingInput struct {
	Action            string
	EvidenceType      string
	EvidenceReference string
	EngagementID      string
}

// Onboarding reads the checklist only for an authorized client and reader.
func (s *Service) Onboarding(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID) (OnboardingState, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return OnboardingState{}, err
	}
	defer tx.Rollback()
	if _, err = s.authorizedClient(ctx, tx, actor, workspaceID, clientID, clientRead); err != nil {
		return OnboardingState{}, err
	}
	if _, err = s.authorizedClient(ctx, tx, actor, workspaceID, clientID, "onboarding:read"); err != nil {
		return OnboardingState{}, err
	}
	state, err := s.onboardingInTx(ctx, tx, actor, workspaceID, clientID)
	if err != nil {
		return OnboardingState{}, err
	}
	members, memberErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "members:read")
	for i := range state.History {
		event := &state.History[i]
		if event.ActorID != nil && *event.ActorID != actor.UserID && (memberErr != nil || !members.Allows(identity.ResourceAttributes{})) {
			event.ActorID = nil
		}
		if event.EvidenceType == "engagement" {
			visible, lookupErr := s.onboardingAgreementVisible(ctx, tx, actor, workspaceID, clientID, event.EngagementID)
			if lookupErr != nil {
				return OnboardingState{}, lookupErr
			}
			if !visible {
				event.EngagementID = ""
				event.EvidenceType = ""
			}
		}
		if event.EvidenceType == "transaction" {
			visible := false
			if s.onboardingPayments != nil {
				source, lookupErr := s.onboardingPayments.OnboardingPaymentEvidence(ctx, tx, actor, workspaceID, clientID, event.EvidenceReference, event.AgreementRevision)
				if lookupErr != nil {
					return OnboardingState{}, lookupErr
				}
				visible = source.Visible
			}
			if !visible {
				event.EvidenceReference = ""
				event.EvidenceType = ""
			}
		}
	}
	if err = tx.Commit(); err != nil {
		return OnboardingState{}, err
	}
	return state, nil
}

func (s *Service) onboardingInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID) (OnboardingState, error) {
	state := OnboardingState{Status: "not_started", History: []OnboardingEvent{}}
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT event_type, actor_id, evidence_type, evidence_reference, COALESCE(engagement_id, 0), COALESCE(agreement_revision, 0), created_at FROM client_onboarding_events WHERE workspace_id = ? AND client_id = ? ORDER BY id`), workspaceID, clientID)
	if err != nil {
		return state, err
	}
	for rows.Next() {
		var event OnboardingEvent
		var author sql.NullInt64
		var engagementID int64
		var created string
		if err = rows.Scan(&event.Type, &author, &event.EvidenceType, &event.EvidenceReference, &engagementID, &event.AgreementRevision, &created); err != nil {
			rows.Close()
			return state, err
		}
		if author.Valid {
			authorID := identity.UserID(author.Int64)
			event.ActorID = &authorID
		}
		if engagementID != 0 {
			event.EngagementID = id.EncodeKey(id.TypeEngagement, engagementID)
		}
		if event.CreatedAt, err = parseTime(created); err != nil {
			rows.Close()
			return state, err
		}
		state.History = append(state.History, event)
	}
	if err = rows.Close(); err != nil {
		return state, err
	}
	if err = rows.Err(); err != nil {
		return state, err
	}
	var agreement, payment *OnboardingEvent
	for i := range state.History {
		event := &state.History[i]
		switch event.Type {
		case "agreement":
			agreement = event
			state.Agreement = true
		case "revoke_agreement":
			agreement = nil
			state.Agreement = false
		case "payment":
			payment = event
			state.Payment = true
		case "revoke_payment":
			payment = nil
			state.Payment = false
		case "activate":
			state.Activated = true
		case "orientation":
			state.Orientation = true
		case "welcome":
			state.Welcome = true
		}
	}
	if agreement != nil && agreement.EvidenceType == "engagement" {
		valid, err := s.onboardingAgreementValid(ctx, tx, actor, workspaceID, clientID, agreement.EngagementID, agreement.AgreementRevision)
		if err != nil {
			return state, err
		}
		state.Agreement = valid
	}
	if payment != nil && payment.EvidenceType == "transaction" {
		if s.onboardingPayments == nil {
			state.Payment = false
		} else {
			source, err := s.onboardingPayments.OnboardingPaymentEvidence(ctx, tx, actor, workspaceID, clientID, payment.EvidenceReference, payment.AgreementRevision)
			if err != nil {
				return state, err
			}
			state.Payment = source.Visible && source.Valid
		}
	}
	if state.Activated {
		switch {
		case !state.Agreement || !state.Payment:
			state.Status = "needs_review"
		case state.Orientation && state.Welcome:
			state.Status = "completed"
		default:
			state.Status = "active"
		}
	} else if state.Agreement && state.Payment {
		state.Status = "ready"
	} else if len(state.History) > 0 {
		state.Status = "pending"
	}
	return state, nil
}

func (s *Service) onboardingAgreementVisible(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, encoded string) (bool, error) {
	key, err := id.DecodeKey(id.TypeEngagement, encoded)
	if err != nil || key <= 0 {
		return false, nil
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "engagements:read")
	if err != nil {
		return false, nil
	}
	var assignee identity.UserID
	err = s.queryRow(ctx, tx, `SELECT COALESCE(assignee_id, 0) FROM engagements WHERE workspace_id = ? AND client_id = ? AND id = ?`, workspaceID, clientID, key).Scan(&assignee)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return plan.Allows(identity.ResourceAttributes{AssignedTo: assignee}), nil
}

func (s *Service) onboardingAgreementValid(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, encoded string, revision int64) (bool, error) {
	key, err := id.DecodeKey(id.TypeEngagement, encoded)
	if err != nil || key <= 0 {
		return false, nil
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "engagements:read")
	if err != nil {
		return false, nil
	}
	var recorded bool
	var current, fileID int64
	var assignee identity.UserID
	err = s.queryRow(ctx, tx, `SELECT agreement_recorded, agreement_revision, COALESCE(assignee_id, 0), COALESCE(agreement_file_id, 0) FROM engagements WHERE workspace_id = ? AND client_id = ? AND id = ?`, workspaceID, clientID, key).Scan(&recorded, &current, &assignee, &fileID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !plan.Allows(identity.ResourceAttributes{AssignedTo: assignee}) || !recorded || current != revision {
		return false, nil
	}
	if fileID != 0 {
		files, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "files:read")
		if err != nil || !files.Allows(identity.ResourceAttributes{}) {
			return false, nil
		}
		var status string
		err = s.queryRow(ctx, tx, `SELECT status FROM files WHERE workspace_id = ? AND id = ?`, workspaceID, fileID).Scan(&status)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if status != "ready" {
			return false, nil
		}
	}
	return true, nil
}

func onboardingAttested(state OnboardingState, kind string) bool {
	for i := len(state.History) - 1; i >= 0; i-- {
		if state.History[i].Type == kind {
			return true
		}
		if state.History[i].Type == "revoke_"+kind {
			return false
		}
	}
	return false
}

// ChangeOnboarding records one authorized action and retains earlier attestations.
func (s *Service) ChangeOnboarding(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, input OnboardingInput, audit identity.AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.admitMutation(ctx, tx, workspaceID); err != nil {
		return err
	}
	if _, err = s.authorizedClient(ctx, tx, actor, workspaceID, clientID, clientRead); err != nil {
		return err
	}
	if _, err = s.authorizedClient(ctx, tx, actor, workspaceID, clientID, "onboarding:update"); err != nil {
		return err
	}
	if _, err = s.authorizedClient(ctx, tx, actor, workspaceID, clientID, "onboarding:read"); err != nil {
		return err
	}
	if _, err = s.exec(ctx, tx, `INSERT INTO client_onboarding_records (workspace_id, client_id) VALUES (?, ?) ON CONFLICT (workspace_id, client_id) DO NOTHING`, workspaceID, clientID); err != nil {
		return err
	}
	if _, err = s.exec(ctx, tx, `UPDATE client_onboarding_records SET revision = revision + 1 WHERE workspace_id = ? AND client_id = ?`, workspaceID, clientID); err != nil {
		return err
	}
	state, err := s.onboardingInTx(ctx, tx, actor, workspaceID, clientID)
	if err != nil {
		return err
	}
	var engagement any
	var revision any
	switch input.Action {
	case "agreement", "payment":
		input.EvidenceReference = strings.TrimSpace(input.EvidenceReference)
		if input.EvidenceType == "external" {
			if input.EvidenceReference == "" || !utf8.ValidString(input.EvidenceReference) || utf8.RuneCountInString(input.EvidenceReference) > 500 || input.EngagementID != "" {
				return ErrInvalidInput
			}
		} else if input.Action == "agreement" && input.EvidenceType == "engagement" {
			key, decodeErr := id.DecodeKey(id.TypeEngagement, input.EngagementID)
			if decodeErr != nil || key <= 0 || input.EvidenceReference != "" {
				return ErrInvalidInput
			}
			var current int64
			if err = s.queryRow(ctx, tx, `SELECT agreement_revision FROM engagements WHERE workspace_id = ? AND client_id = ? AND id = ?`, workspaceID, clientID, key).Scan(&current); errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			} else if err != nil {
				return err
			}
			valid, err := s.onboardingAgreementValid(ctx, tx, actor, workspaceID, clientID, input.EngagementID, current)
			if err != nil {
				return err
			}
			if !valid {
				return ErrOnboardingBlocked
			}
			engagement, revision = key, current
		} else if input.Action == "payment" && input.EvidenceType == "transaction" {
			if input.EngagementID != "" || s.onboardingPayments == nil {
				return ErrInvalidInput
			}
			source, err := s.onboardingPayments.OnboardingPaymentEvidence(ctx, tx, actor, workspaceID, clientID, input.EvidenceReference, 0)
			if err != nil {
				return err
			}
			if !source.Visible || !source.Valid {
				return ErrOnboardingBlocked
			}
			revision = source.Revision
		} else {
			return ErrInvalidInput
		}
		if (input.Action == "agreement" && state.Agreement) || (input.Action == "payment" && state.Payment) {
			return tx.Commit()
		}
	case "revoke_agreement":
		if !onboardingAttested(state, "agreement") {
			return tx.Commit()
		}
	case "revoke_payment":
		if !onboardingAttested(state, "payment") {
			return tx.Commit()
		}
	case "activate":
		if state.Activated {
			return tx.Commit()
		}
		if !state.Agreement || !state.Payment {
			return ErrOnboardingBlocked
		}
	case "orientation":
		if state.Orientation {
			return tx.Commit()
		}
		if !state.Activated || state.Status == "needs_review" {
			return ErrOnboardingBlocked
		}
	case "welcome":
		if state.Welcome {
			return tx.Commit()
		}
		if !state.Activated || state.Status == "needs_review" {
			return ErrOnboardingBlocked
		}
	default:
		return ErrInvalidInput
	}
	if input.Action != "agreement" && input.Action != "payment" && (input.EvidenceType != "" || input.EvidenceReference != "" || input.EngagementID != "") {
		return ErrInvalidInput
	}
	now := s.now().UTC()
	if _, err = s.exec(ctx, tx, `INSERT INTO client_onboarding_events (workspace_id, client_id, actor_id, event_type, evidence_type, evidence_reference, engagement_id, agreement_revision, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, workspaceID, clientID, actor.UserID, input.Action, input.EvidenceType, input.EvidenceReference, engagement, revision, formatTime(now)); err != nil {
		return err
	}
	if err = s.recordAudit(ctx, tx, actor, workspaceID, audit, auditRecord{eventType: "client.onboarding_changed", action: "client.onboarding.change", targetType: "client", targetKey: int64(clientID), metadata: "{}", at: now}); err != nil {
		return err
	}
	return tx.Commit()
}
