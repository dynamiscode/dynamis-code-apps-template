package finance

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

func TestStripeExportPreservesEvidenceWithoutSecrets(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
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
	_, err = db.ExecContext(ctx, `INSERT INTO finance_stripe_events (workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at) VALUES ($1,'acct_example','test','evt_example','refund.updated','refund','re_example','then','now')`, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews (workspace_id,stripe_account_id,environment,object_type,object_id,original_event_id,latest_event_id,created_at,updated_at) VALUES ($1,'acct_example','test','refund','re_example','evt_example','evt_example','now','now')`, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	keys := secretbox.New(nil, 0)
	service := NewStripeService(db, auth, &keys)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	section, count, err := service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 3)
	if err != nil || count != 2 {
		t.Fatalf("export count=%d err=%v", count, err)
	}
	payload, err := json.Marshal(section)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"evt_example", "re_example", "unknown"} {
		if !strings.Contains(string(payload), value) {
			t.Fatalf("export missing %q", value)
		}
	}
	if strings.Contains(string(payload), "secret-") {
		t.Fatal("export exposed a credential or endpoint token")
	}
	section, count, err = service.ExportSection(ctx, tx, actor, owner.WorkspaceID, 1)
	if err != nil || section != nil || count != 1 {
		t.Fatalf("bounded export count=%d err=%v", count, err)
	}
}
