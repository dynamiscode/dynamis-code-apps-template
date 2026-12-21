package finance

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPositionPostgresHistoricalCorrections(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "position-pg@example.com", Password: "long-enough-password", WorkspaceName: "Position"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	if err = db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020-01-01','2020-01-01') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	r, err := s.CreateReceivable(ctx, actor, owner.WorkspaceID, ReceivableInput{ClientID: client, Amount: "90071992547409.93", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical agreement", OperationKey: "position-pg-create"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO finance_receivable_revisions(workspace_id,receivable_id,revision,amount_minor,currency,issue_on,due_on,canceled,reason,operation_key,created_by,created_at,correction_on) VALUES($1,$2,2,9007199254740994,'USD','2020-01-01','',false,'Correction','position-pg-correction',$3,'2025-01-01','2020-02-01'),($1,$2,3,9007199254740994,'USD','2020-01-01','',true,'Void','position-pg-void',$3,'2025-01-01','2020-03-01')`, owner.WorkspaceID, r.ID, owner.UserID)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		date   string
		amount int64
	}{
		{date: "2020-01-31", amount: 9007199254740993},
		{date: "2020-02-01", amount: 9007199254740994},
	}
	for _, tc := range cases {
		report, err := s.Report(ctx, actor, owner.WorkspaceID, tc.date)
		if err != nil || len(report.Currencies) != 1 || report.Currencies[0].Receivables.AmountMinor != tc.amount {
			t.Fatalf("%s: %+v %v", tc.date, report, err)
		}
		body, err := json.Marshal(report)
		if err != nil || !strings.Contains(string(body), `"amountMinor":"900719925474099`) {
			t.Fatalf("exact JSON: %s %v", body, err)
		}
	}
	voided, err := s.Report(ctx, actor, owner.WorkspaceID, "2020-03-01")
	if err != nil || len(voided.Currencies) != 0 {
		t.Fatalf("void boundary: %+v %v", voided, err)
	}
	otherWorkspace, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.Authorize(ctx, owner.UserID, otherWorkspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	isolated, err := s.Report(ctx, other, otherWorkspace, "2020-02-01")
	if err != nil || len(isolated.Currencies) != 0 {
		t.Fatalf("workspace isolation: %+v %v", isolated, err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE finance_receivable_revisions SET correction_on=NULL WHERE workspace_id=$1 AND receivable_id=$2 AND revision=2`, owner.WorkspaceID, r.ID); err != nil {
		t.Fatal(err)
	}
	unresolved, err := s.Report(ctx, actor, owner.WorkspaceID, "2020-01-01")
	if !errors.Is(err, ErrPositionUnresolved) || len(unresolved.Currencies) != 0 {
		t.Fatalf("unresolved legacy: %+v %v", unresolved, err)
	}
}
