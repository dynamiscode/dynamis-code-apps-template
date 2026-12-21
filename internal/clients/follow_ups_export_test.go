package clients

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/portability"
)

func TestFollowUpExportIsBoundedAuthorizedAndRedacted(t *testing.T) {
	f := newFixture(t)
	ctx := f.ctx
	provider := newDispatchProvider()
	queue := jobs.NewQueue(f.db, f.service.driver, nil)
	configureTestDispatch(f, provider, queue)
	registerTestDispatchTemplates(t, f.service)
	if _, err := f.service.SaveFollowUpSettings(ctx, f.owner, f.workspaceID, FollowUpSettingsInput{
		Enabled: true, Subject: "Hello {client_name}", Body: "Thanks for visiting {workspace_name}.", ExpectedRevision: 0,
	}, identity.AuditContext{RequestID: "export-settings"}); err != nil {
		t.Fatal(err)
	}
	client := verifiedClient(t, f, "followup-export@example.com", "promotional")
	first, created, err := f.service.ScheduleFollowUp(ctx, f.owner, f.workspaceID, client.ID, FollowUpScheduleInput{
		EventType: FollowUpEventComplimentaryAttendance, EventID: 41, Purpose: FollowUpPurposePromotional,
		Channel: FollowUpChannelEmail, Template: FollowUpTemplateComplimentary, Confirmed: true,
		Admit: func(context.Context, *sql.Tx) (FollowUpSource, error) {
			return FollowUpSource{EventVersion: "v1", BookingID: 7, EventLabel: "Session", ScheduledAt: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)}, nil
		},
	}, identity.AuditContext{RequestID: "export-schedule"})
	if err != nil || !created {
		t.Fatalf("schedule follow-up = %+v, created %v, err %v", first, created, err)
	}
	if _, created, err := f.service.ScheduleFollowUp(ctx, f.owner, f.workspaceID, client.ID, FollowUpScheduleInput{
		EventType: FollowUpEventComplimentaryAttendance, EventID: 42, Purpose: FollowUpPurposePromotional,
		Channel: FollowUpChannelEmail, Template: FollowUpTemplateComplimentary, Confirmed: true,
		Admit: func(context.Context, *sql.Tx) (FollowUpSource, error) {
			return FollowUpSource{EventVersion: "v2", BookingID: 8, EventLabel: "Second Session", ScheduledAt: time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)}, nil
		},
	}, identity.AuditContext{}); err != nil || !created {
		t.Fatalf("second schedule = %v", err)
	}
	exporter := portability.NewService(f.db, f.service.driver, f.auth, 1000, 1<<20, f.service)
	exported, err := exporter.Export(ctx, f.owner, f.workspaceID, identity.AuditContext{RequestID: "followup-export"})
	if err != nil {
		t.Fatal(err)
	}
	var payload portability.Export
	if err := json.Unmarshal(exported, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.FollowUps) != 2 || payload.FollowUps[0].Subject != "Hello Recipient" || payload.FollowUps[0].Status != "pending" ||
		payload.FollowUps[0].BookingID == "" || payload.FollowUps[0].RecipientAddress != "followup-export@example.com" ||
		len(payload.FollowUpSettings) != 1 || !payload.FollowUpSettings[0].Enabled || payload.FollowUpSettings[0].Revision != 1 {
		t.Fatalf("export follow-ups = %+v settings=%+v", payload.FollowUps, payload.FollowUpSettings)
	}
	encodedSection, err := json.Marshal(struct {
		FollowUps        []portability.FollowUp         `json:"followUps"`
		FollowUpSettings []portability.FollowUpSettings `json:"followUpSettings"`
	}{payload.FollowUps, payload.FollowUpSettings})
	if err != nil {
		t.Fatal(err)
	}
	raw := string(encodedSection)
	for _, forbidden := range []string{"request_key", "requestKey", "idempotency", "client-followup:", "token", "secret", first.ID + ":"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("follow-up export leaked %q: %s", forbidden, raw)
		}
	}
	// A viewer without client_followups:read sees no follow-up records or settings.
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	viewerExport, err := f.service.ExportClients(ctx, tx, f.viewer, f.workspaceID, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(viewerExport.FollowUps) != 0 || len(viewerExport.FollowUpSettings) != 0 {
		t.Fatalf("unauthorized viewer export = %+v", viewerExport)
	}
	if len(viewerExport.Clients) == 0 {
		t.Fatal("viewer lost authorized client records")
	}
	// Bounded export returns only the requested number of follow-up rows.
	limited, err := f.service.exportFollowUps(ctx, tx, f.owner, f.workspaceID, 1, identity.ResourceAccessPlan{UserID: f.owner.UserID, Grants: [][]identity.RoleCondition{nil}}, identity.ResourceAccessPlan{UserID: f.owner.UserID, Grants: [][]identity.RoleCondition{nil}})
	if err != nil || len(limited) != 1 {
		t.Fatalf("limited follow-up export = %d, %v", len(limited), err)
	}
}
