package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestStripeExportPreservesHistoryWithoutSecrets(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testStripeExportPreservesHistoryWithoutSecrets(t, db, config.SQLite)
}

func TestStripeExportPreservesHistoryWithoutSecretsPostgres(t *testing.T) {
	testStripeExportPreservesHistoryWithoutSecrets(t, testdb.Postgres(t), config.Postgres)
}

func testStripeExportPreservesHistoryWithoutSecrets(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "stripe-export@example.com", Password: "long-enough-password", WorkspaceName: "Stripe"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "finance_accounts:read")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO finance_stripe_connections (workspace_id,stripe_account_id,environment,active,endpoint_token_hash,encrypted_api_key,api_key_version,encrypted_webhook_secret,webhook_secret_key_version,created_at,updated_at) VALUES ($1,'acct_example','test',TRUE,'secret-token-hash','secret-key-cipher',1,'secret-signature-cipher',1,'now','now')`, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO finance_stripe_events (workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES ($1,'acct_example','test','evt_example','payment_intent.succeeded','payment_intent','pi_example','then','now',900,'usd','succeeded')`, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews (workspace_id,stripe_account_id,environment,object_type,object_id,original_event_id,latest_event_id,created_at,updated_at) VALUES ($1,'acct_example','test','payment_intent','pi_example','evt_example','evt_example','now','now')`, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO finance_stripe_review_history (workspace_id,review_id,reconciliation_status,note,reviewed_by,reviewed_at) SELECT $1,id,'needs_review','first note',$2,'first time' FROM finance_stripe_object_reviews WHERE workspace_id = $1`, owner.WorkspaceID, owner.UserID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO finance_stripe_review_history (workspace_id,review_id,reconciliation_status,note,reviewed_by,reviewed_at) SELECT $1,id,'matched','second note',$2,'second time' FROM finance_stripe_object_reviews WHERE workspace_id = $1`, owner.WorkspaceID, owner.UserID)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('stripe-export-member@example.com','now') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'now') RETURNING id`, owner.WorkspaceID, user, identity.Member).Scan(&member); err != nil {
		t.Fatal(err)
	}
	admin, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "stripe export member", Grants: []identity.RoleGrant{
		{Permission: "finance_accounts:read"}, {Permission: "members:read"},
	}}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, admin, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, admin, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	var role identity.WorkspaceRoleID
	for _, r := range roles {
		if r.Name == change.Draft.Name {
			role = r.ID
		}
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, admin, member, []identity.WorkspaceRoleID{role}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	restricted := identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	keys := secretbox.New(nil, 0)
	service := NewStripeService(db, auth, &keys)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	section, count, err := service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 5)
	if err != nil || count != 4 {
		t.Fatalf("export count=%d err=%v", count, err)
	}
	payload, err := json.Marshal(section)
	if err != nil {
		t.Fatal(err)
	}
	var exported struct {
		History []struct {
			ID                   int64  `json:"id"`
			AccountID            string `json:"accountId"`
			Environment          string `json:"environment"`
			ObjectType           string `json:"objectType"`
			ObjectID             string `json:"objectId"`
			ReconciliationStatus string `json:"reconciliationStatus"`
			Note                 string `json:"note"`
			ReviewedBy           string `json:"reviewedBy"`
			ReviewedAt           string `json:"reviewedAt"`
		} `json:"stripeReviewHistory"`
	}
	if err := json.Unmarshal(payload, &exported); err != nil {
		t.Fatal(err)
	}
	if len(exported.History) != 2 {
		t.Fatalf("history = %+v", exported.History)
	}
	first, second := exported.History[0], exported.History[1]
	if first.ID == second.ID || first.AccountID != "acct_example" || first.Environment != "test" || first.ObjectType != "payment_intent" || first.ObjectID != "pi_example" || first.ReconciliationStatus != "needs_review" || first.Note != "first note" || first.ReviewedBy != owner.UserID.String() || first.ReviewedAt != "first time" {
		t.Fatalf("first history = %+v", first)
	}
	if second.AccountID != "acct_example" || second.Environment != "test" || second.ObjectType != "payment_intent" || second.ObjectID != "pi_example" || second.ReconciliationStatus != "matched" || second.Note != "second note" || second.ReviewedBy != owner.UserID.String() || second.ReviewedAt != "second time" {
		t.Fatalf("second history = %+v", second)
	}
	for _, value := range []string{"evt_example", "pi_example", "unknown", `"receivedAmountMinor":900`, `"receivedCurrency":"usd"`, `"receivedStatus":"succeeded"`} {
		if !strings.Contains(string(payload), value) {
			t.Fatalf("export missing %q", value)
		}
	}
	if strings.Contains(string(payload), "secret-") {
		t.Fatal("export exposed a credential or endpoint token")
	}
	section, count, err = service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 3)
	if err != nil || section != nil || count != 3 {
		t.Fatalf("bounded history export count=%d err=%v", count, err)
	}
	section, count, err = service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 1)
	if err != nil || section != nil || count != 1 {
		t.Fatalf("bounded export count=%d err=%v", count, err)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO finance_stripe_events (workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at) VALUES ($1,'acct_example','test','evt_missing','refund.updated','refund','re_missing','then','now')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	section, count, err = service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 10)
	if err != nil || count != 4 || section["stripeUnresolvedRecords"] != true {
		t.Fatalf("unresolved event export section=%v count=%d err=%v", section, count, err)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews (workspace_id,stripe_account_id,environment,object_type,object_id,original_event_id,latest_event_id,created_at,updated_at) VALUES ($1,'acct_example','test','refund','re_missing','evt_missing','evt_missing','now','now')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO finance_stripe_review_history (workspace_id,review_id,reconciliation_status,note,reviewed_by,reviewed_at) SELECT $1,id,'needs_review','hidden refund note',$2,'now' FROM finance_stripe_object_reviews WHERE workspace_id=$1 AND object_id='re_missing'`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO finance_stripe_events (workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at) VALUES ($1,'acct_example','test','evt_mismatch','refund.updated','payment_intent','pi_example','then','now'), ($1,'acct_example','test','evt_bad_reference','refund.updated','payment_intent','pi_bad_reference','then','now')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews (workspace_id,stripe_account_id,environment,object_type,object_id,original_event_id,latest_event_id,created_at,updated_at) VALUES ($1,'acct_example','test','payment_intent','pi_bad_reference','evt_bad_reference','evt_bad_reference','now','now')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO finance_stripe_review_history (workspace_id,review_id,reconciliation_status,note,reviewed_by,reviewed_at) SELECT $1,id,'needs_review','hidden mismatch note',$2,'now' FROM finance_stripe_object_reviews WHERE workspace_id=$1 AND object_id='pi_bad_reference'`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		principal identity.Principal
		indicator bool
	}{
		{"owner", actor, true},
		{"restricted member", restricted, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			section, count, err := service.ExportSection(ctx, tx, tc.principal, owner.WorkspaceID, 20)
			if err != nil || count != 4 {
				t.Fatalf("export section=%v count=%d err=%v", section, count, err)
			}
			indicator, exists := section["stripeUnresolvedRecords"]
			if exists != tc.indicator || (exists && indicator != true) {
				t.Fatalf("unresolved indicator = %v, present %v", indicator, exists)
			}
			payload, err := json.Marshal(section)
			if err != nil {
				t.Fatal(err)
			}
			for _, hidden := range []string{"evt_missing", "re_missing", "hidden refund note", "evt_mismatch", "evt_bad_reference", "pi_bad_reference", "hidden mismatch note", "secret-"} {
				if strings.Contains(string(payload), hidden) {
					t.Fatalf("export exposed %q: %s", hidden, payload)
				}
			}
			for _, visible := range []string{"evt_example", "pi_example", "first note", "second note"} {
				if !strings.Contains(string(payload), visible) {
					t.Fatalf("export omitted %q: %s", visible, payload)
				}
			}
			limited, limitedCount, err := service.ExportSection(ctx, tx, tc.principal, owner.WorkspaceID, 5)
			if err != nil || limited == nil || limitedCount != 4 {
				t.Fatalf("hidden records consumed export limit: section=%v count=%d err=%v", limited, limitedCount, err)
			}
			limitedPayload, err := json.Marshal(limited)
			if err != nil {
				t.Fatal(err)
			}
			if string(limitedPayload) != string(payload) {
				t.Fatalf("hidden records changed bounded export: %s", limitedPayload)
			}
		})
	}
}
