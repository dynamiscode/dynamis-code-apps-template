package clients

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type onboardingExportEvent struct {
	ClientID       string `json:"clientId"`
	SourceRevision *int64 `json:"sourceRevision,omitempty"`
	SourceCurrent  *bool  `json:"sourceCurrent,omitempty"`
	OnboardingEvent
}

type OnboardingExportSource struct{ *Service }

// ExportSection contributes only onboarding history visible under both client and onboarding grants.
func (s OnboardingExportSource) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, limit int) (map[string]any, int, error) {
	clientPlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, clientRead)
	if err != nil {
		return nil, 0, nil
	}
	onboardingPlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "onboarding:read")
	if err != nil {
		return nil, 0, nil
	}
	clientWhere, clientArgs := clientPredicate(clientPlan)
	onboardingWhere, onboardingArgs := clientPredicate(onboardingPlan)
	args := append([]any{workspaceID}, clientArgs...)
	args = append(args, onboardingArgs...)
	args = append(args, limit)
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT e.client_id, e.event_type, e.actor_id, e.evidence_type, e.evidence_reference, COALESCE(e.engagement_id, 0), COALESCE(e.agreement_revision, 0), e.created_at FROM client_onboarding_events e JOIN clients c ON c.workspace_id = e.workspace_id AND c.id = e.client_id WHERE e.workspace_id = ? AND `+clientWhere+` AND `+onboardingWhere+` ORDER BY e.id LIMIT ?`), args...)
	if err != nil {
		return nil, 0, err
	}
	events := []onboardingExportEvent{}
	for rows.Next() {
		var row onboardingExportEvent
		var clientID ClientID
		var actorID sql.NullInt64
		var engagementID int64
		var created string
		if err = rows.Scan(&clientID, &row.Type, &actorID, &row.EvidenceType, &row.EvidenceReference, &engagementID, &row.AgreementRevision, &created); err != nil {
			rows.Close()
			return nil, 0, err
		}
		row.ClientID = clientID.String()
		if actorID.Valid {
			v := identity.UserID(actorID.Int64)
			row.ActorID = &v
		}
		if engagementID != 0 {
			row.EngagementID = id.EncodeKey(id.TypeEngagement, engagementID)
		}
		if row.CreatedAt, err = parseTime(created); err != nil {
			rows.Close()
			return nil, 0, err
		}
		events = append(events, row)
	}
	if err = rows.Close(); err != nil {
		return nil, 0, err
	}
	if err = rows.Err(); err != nil {
		return nil, 0, err
	}
	members, memberErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "members:read")
	files, fileErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "files:read")
	for i := range events {
		row := &events[i]
		if row.ActorID != nil && *row.ActorID != actor.UserID && (memberErr != nil || !members.Allows(identity.ResourceAttributes{})) {
			row.ActorID = nil
		}
		if row.EvidenceType == "engagement" {
			clientID := ParseClientIDOrZero(row.ClientID)
			visible, err := s.onboardingAgreementVisible(ctx, tx, actor, workspaceID, clientID, row.EngagementID)
			if err != nil {
				return nil, 0, err
			}
			if !visible {
				row.EngagementID = ""
				row.EvidenceType = ""
			} else if fileErr == nil && files.Allows(identity.ResourceAttributes{}) {
				valid, err := s.onboardingAgreementValid(ctx, tx, actor, workspaceID, clientID, row.EngagementID, row.AgreementRevision)
				if err != nil {
					return nil, 0, err
				}
				row.SourceRevision, row.SourceCurrent = &row.AgreementRevision, &valid
			}
		}
		if row.EvidenceType == "transaction" {
			visible := false
			if s.onboardingPayments != nil {
				source, err := s.onboardingPayments.OnboardingPaymentEvidence(ctx, tx, actor, workspaceID, ParseClientIDOrZero(row.ClientID), row.EvidenceReference, row.AgreementRevision)
				if err != nil {
					return nil, 0, err
				}
				visible = source.Visible
				if visible {
					row.SourceRevision, row.SourceCurrent = &row.AgreementRevision, &source.Valid
				}
			}
			if !visible {
				row.EvidenceReference = ""
				row.EvidenceType = ""
			}
		}
	}
	return map[string]any{"clientOnboardingEvents": events}, len(events), nil
}
