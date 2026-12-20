package finance

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/portability"
)

func TestProviderRefundExportSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testProviderRefundExport(t, newReceiptFixture(t, db, config.SQLite), config.SQLite)
}

func TestProviderRefundExportPostgres(t *testing.T) {
	testProviderRefundExport(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres), config.Postgres)
}

func TestProviderRefundExportTransitiveHoldSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testProviderRefundExportTransitiveHold(t, newReceiptFixture(t, db, config.SQLite), config.SQLite)
}

func TestProviderRefundExportTransitiveHoldPostgres(t *testing.T) {
	testProviderRefundExportTransitiveHold(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres), config.Postgres)
}

func testProviderRefundExportTransitiveHold(t *testing.T, f receiptFixture, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	collection, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: f.receivable.ID, Amount: "40.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "manual", ProviderReference: "export-transitive-refund-collection", Reason: "Historical", OperationKey: "export-transitive-refund-collection"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.SettleProviderCollections(ctx, f.actor, f.workspace, ProviderSettlementInput{AccountID: f.account.ID, ExpectedRevision: f.account.Revision, CollectionIDs: []int64{collection.ID}, SettledOn: "2021-01-02", Amount: "40.00", Currency: "USD", Locale: "en", Reference: "export-transitive-settlement", Reason: "Historical", OperationKey: "export-transitive-settlement"})
	if err != nil {
		t.Fatal(err)
	}
	refund, err := f.service.RecordProviderRefund(ctx, f.actor, f.workspace, ProviderRefundInput{CollectionID: collection.ID, AccountID: f.account.ID, ExpectedRevision: f.account.Revision + 1, Amount: "5.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-03", Reference: "export-transitive-refund", Reason: "Historical", OperationKey: "export-transitive-refund"})
	if err != nil || refund.MovementID == nil {
		t.Fatalf("record settled refund: %+v %v", refund, err)
	}
	other, err := f.service.Create(ctx, f.actor, f.workspace, CreateInput{Name: "Held source bank", Currency: "USD", OpeningAmount: "0", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Opening", OperationKey: "export-transitive-bank"})
	if err != nil {
		t.Fatal(err)
	}
	receivable, err := f.service.CreateReceivable(ctx, f.actor, f.workspace, ReceivableInput{ClientID: f.client, Amount: "10.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "export-transitive-receivable"})
	if err != nil {
		t.Fatal(err)
	}
	stripe, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: receivable.ID, Amount: "10.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "manual", ProviderReference: "export-transitive-stripe", Reason: "Historical", OperationKey: "export-transitive-stripe"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.SettleProviderCollections(ctx, f.actor, f.workspace, ProviderSettlementInput{AccountID: other.ID, ExpectedRevision: other.Revision, CollectionIDs: []int64{stripe.ID}, SettledOn: "2021-01-02", Amount: "10.00", Currency: "USD", Locale: "en", Reference: "export-transitive-other-settlement", Reason: "Historical", OperationKey: "export-transitive-other-settlement"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.service.Transfer(ctx, f.actor, f.workspace, TransferInput{AccountID: f.account.ID, DestinationAccountID: other.ID, Amount: "1.00", Locale: "en", EffectiveOn: "2021-01-04", Reason: "Historical", OperationKey: "export-transitive-transfer", ExpectedBalanceMinor: "13500", ExpectedRevision: "3", ExpectedDestinationBalanceMinor: "1000", ExpectedDestinationRevision: "2"})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	baseline, _, err := f.service.exportAccounts(ctx, tx, f.actor, f.workspace, 1000)
	if err != nil {
		t.Fatalf("account export before hold: %v", err)
	}
	encoded, err := json.Marshal(baseline["financeAccountMovements"])
	if err != nil || !strings.Contains(string(encoded), `"amountMinor":"-500"`) {
		t.Fatalf("settled refund missing before hold: %s %v", encoded, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `UPDATE finance_provider_collections SET provider='stripe',provider_account='acct_export_hold',provider_environment='test',provider_object_type='payment_intent' WHERE workspace_id=$1 AND id=$2`, f.workspace, stripe.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Aggregating this held account's movements would overflow int64.
	_, err = f.db.ExecContext(ctx, `UPDATE finance_accounts SET opening_amount_minor=9223372036854775807 WHERE workspace_id=$1 AND id=$2`, f.workspace, f.account.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `UPDATE finance_account_movements SET amount_minor=9223372036854775807 WHERE workspace_id=$1 AND account_id=$2 AND source_type='opening'`, f.workspace, f.account.ID)
	if err != nil {
		t.Fatal(err)
	}
	tx, err = f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	sections, _, err := f.service.exportProviderSettlements(ctx, tx, f.actor, f.workspace, 1000)
	if err != nil {
		t.Fatalf("export transitively held refund: %v", err)
	}
	assertHeldRefundExport(t, sections, "export-transitive-refund", "500")
	sections, _, err = f.service.exportAccounts(ctx, tx, f.actor, f.workspace, 1000)
	if err != nil {
		t.Fatalf("held account export must not aggregate held balances: %v", err)
	}
	data, err := json.Marshal(sections)
	if err != nil {
		t.Fatal(err)
	}
	var exported struct {
		Accounts  []map[string]any `json:"financeAccounts"`
		Movements []map[string]any `json:"financeAccountMovements"`
	}
	if err := json.Unmarshal(data, &exported); err != nil {
		t.Fatal(err)
	}
	heldAccounts := map[string]bool{f.account.ID.String(): false, other.ID.String(): false}
	for _, account := range exported.Accounts {
		id, _ := account["id"].(string)
		if _, ok := heldAccounts[id]; !ok {
			continue
		}
		heldAccounts[id] = true
		if account["reconciliationRequired"] != true {
			t.Fatalf("account not marked held: %v", account)
		}
		if _, ok := account["balanceMinor"]; ok {
			t.Fatalf("held account disclosed balance: %v", account)
		}
	}
	for id, found := range heldAccounts {
		if !found {
			t.Fatalf("held account %s missing from export", id)
		}
	}
	found := false
	for _, movement := range exported.Movements {
		if movement["id"] != refund.MovementID.String() {
			continue
		}
		found = true
		if movement["reconciliationRequired"] != true {
			t.Fatalf("refund movement not marked held: %v", movement)
		}
		if _, ok := movement["amountMinor"]; ok {
			t.Fatalf("held refund movement disclosed amount: %v", movement)
		}
	}
	if !found {
		t.Fatal("settled refund movement missing from export")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	assertPortableHeldRefund(t, f, driver, "export-transitive-refund", "500")
}

func testProviderRefundExport(t *testing.T, f receiptFixture, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	collection, err := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, ProviderCollectionInput{ReceivableID: f.receivable.ID, Amount: "40.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "manual", ProviderReference: "export-collection", Reason: "Historical", OperationKey: "export-collection"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `INSERT INTO finance_provider_refunds(workspace_id,collection_id,amount_minor,currency,effective_on,reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1250,'USD','2021-01-02','export-refund','Returned','private-key','private-hash',$3,'2021')`, f.workspace, collection.ID, f.actor.UserID)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, count, err := f.service.exportProviderSettlements(ctx, tx, f.actor, f.workspace, 100)
	if err != nil || count != 2 {
		t.Fatalf("export: count %d, %v", count, err)
	}
	refunds := sections["financeProviderRefunds"].([]providerRefundExport)
	if len(refunds) != 1 || refunds[0].CollectionID != collection.ID || refunds[0].AmountMinor != 1250 || refunds[0].Reference != "export-refund" || refunds[0].AccountID != nil || refunds[0].MovementID != nil {
		t.Fatalf("refund export: %+v", refunds)
	}
	encoded, err := json.Marshal(refunds)
	if err != nil || !strings.Contains(string(encoded), `"amountMinor":"1250"`) || strings.Contains(string(encoded), "private-key") || strings.Contains(string(encoded), "private-hash") {
		t.Fatalf("refund JSON: %s %v", encoded, err)
	}
	limited, count, err := f.service.exportProviderSettlements(ctx, tx, f.actor, f.workspace, 2)
	if err != nil || limited != nil || count != 2 {
		t.Fatalf("bounded export: %#v count %d, %v", limited, count, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var member identity.MemberID
	if err := f.db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('refund-export-scoped@example.com','2020-01-01T00:00:00Z') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020-01-01T00:00:00Z') RETURNING id`, f.workspace, user, identity.Member).Scan(&member); err != nil {
		t.Fatal(err)
	}
	admin, err := f.auth.Authorize(ctx, f.actor.UserID, f.workspace, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "refund export scoped", Grants: []identity.RoleGrant{
		{Permission: "exports:create"}, {Permission: "finance_accounts:read"}, {Permission: "currencies:read"}, {Permission: "payment_methods:read"}, {Permission: "members:read"}, {Permission: "transactions:read"},
		{Permission: "clients:read", Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
	}}}
	preview, err := f.auth.PreviewWorkspaceRoleChange(ctx, admin, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.auth.ApplyWorkspaceRoleChange(ctx, admin, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := f.auth.ListWorkspaceRoles(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	var role identity.WorkspaceRoleID
	for _, item := range roles {
		if item.Name == change.Draft.Name {
			role = item.ID
		}
	}
	if err := f.auth.SetMemberWorkspaceRoles(ctx, admin, member, []identity.WorkspaceRoleID{role}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	scoped := identity.Principal{UserID: user, WorkspaceID: f.workspace, AuthMethod: "test"}
	if _, err := f.auth.Authorize(ctx, user, f.workspace, "exports:create"); err != nil {
		t.Fatalf("scoped member must be allowed to request export: %v", err)
	}
	tx, err = f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, count, err = f.service.exportProviderSettlements(ctx, tx, scoped, f.workspace, 100)
	if err != nil || count != 0 || len(sections["financeProviderRefunds"].([]providerRefundExport)) != 0 {
		t.Fatalf("restricted client export: %#v count %d, %v", sections, count, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	other, err := f.auth.CreateWorkspace(ctx, f.actor, identity.WorkspaceCreateInput{Name: "Other export"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := f.auth.Authorize(ctx, f.actor.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	tx, err = f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, count, err = f.service.exportProviderSettlements(ctx, tx, otherActor, other, 100)
	if err != nil || count != 0 || len(sections["financeProviderRefunds"].([]providerRefundExport)) != 0 {
		t.Fatalf("cross-workspace export: %#v count %d, %v", sections, count, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	settlement, err := f.service.SettleProviderCollections(ctx, f.actor, f.workspace, ProviderSettlementInput{AccountID: f.account.ID, ExpectedRevision: f.account.Revision, CollectionIDs: []int64{collection.ID}, SettledOn: "2021-01-03", Amount: "27.50", Currency: "USD", Locale: "en", Reference: "export-deposit", Reason: "Historical", OperationKey: "export-deposit"})
	if err != nil {
		t.Fatal(err)
	}
	settledRefund, err := f.service.RecordProviderRefund(ctx, f.actor, f.workspace, ProviderRefundInput{CollectionID: collection.ID, AccountID: f.account.ID, ExpectedRevision: f.account.Revision + 1, Amount: "5.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-04", Reference: "export-settled-refund", Reason: "Historical", OperationKey: "export-settled-refund"})
	if err != nil || settledRefund.MovementID == nil || settlement.ID == 0 {
		t.Fatalf("settled refund: %+v %v", settledRefund, err)
	}
	tx, err = f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, _, err = f.service.exportAccounts(ctx, tx, f.actor, f.workspace, 1000)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err = json.Marshal(sections["financeAccountMovements"])
	if err != nil {
		t.Fatal(err)
	}
	var movements []map[string]any
	if err := json.Unmarshal(encoded, &movements); err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, movement := range movements {
		if movement["sourceType"] == "provider_refund" {
			found = movement["amountMinor"] == "-500" && movement["reconciliationRequired"] == false
		}
	}
	if !found {
		t.Fatalf("settled refund movement export: %s", encoded)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	_, err = f.db.ExecContext(ctx, `UPDATE finance_provider_collections SET provider='stripe',provider_account='acct_test',provider_environment='test',provider_object_type='payment_intent' WHERE workspace_id=$1 AND id=$2`, f.workspace, collection.ID)
	if err != nil {
		t.Fatal(err)
	}
	tx, err = f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	sections, _, err = f.service.exportProviderSettlements(ctx, tx, f.actor, f.workspace, 100)
	if err != nil {
		t.Fatalf("export held refund: %v", err)
	}
	assertHeldRefundExport(t, sections, "export-refund", "1250")
	assertHeldRefundExport(t, sections, "export-settled-refund", "500")
	restricted, _, restrictedErr := f.service.exportProviderSettlements(ctx, tx, scoped, f.workspace, 100)
	if restrictedErr != nil && restricted != nil {
		t.Fatalf("denied held export returned partial data: %#v %v", restricted, restrictedErr)
	}
	if restrictedErr == nil {
		encoded, err := json.Marshal(restricted)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), "export-refund") || strings.Contains(string(encoded), "export-settled-refund") {
			t.Fatalf("denied held refund disclosed: %s", encoded)
		}
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at,received_amount_minor,received_currency,received_status) VALUES($1,'acct_test','test','evt_unproven_hidden','refund.created','refund','re_unproven_hidden','2020','2020',98765,'usd','succeeded')`, f.workspace); err != nil {
		t.Fatal(err)
	}
	assertPortableHeldRefund(t, f, driver, "export-refund", "1250")
	assertPortableHeldRefund(t, f, driver, "export-settled-refund", "500")
	exporter := portability.NewService(f.db, driver, f.auth, 1000, 4<<20, nil)
	exporter.AddSource(f.service)
	keys := secretbox.New(nil, 0)
	exporter.AddSource(NewStripeService(f.db, f.auth, &keys))
	if document, err := exporter.Export(ctx, otherActor, other, identity.AuditContext{}); err != nil {
		t.Fatalf("cross-workspace portability export: %v", err)
	} else if strings.Contains(string(document), "export-refund") || strings.Contains(string(document), "export-settled-refund") {
		t.Fatalf("cross-workspace portability export disclosed refund: %s", document)
	}
	if document, err := exporter.Export(ctx, scoped, f.workspace, identity.AuditContext{}); err != nil && len(document) != 0 {
		t.Fatalf("denied portability export returned partial data: %s %v", document, err)
	} else if strings.Contains(string(document), "export-refund") || strings.Contains(string(document), "export-settled-refund") {
		t.Fatalf("restricted portability export disclosed refund: %s", document)
	}
	if _, err := f.db.ExecContext(ctx, `UPDATE finance_provider_refunds SET movement_id=NULL WHERE workspace_id=$1 AND id=$2`, f.workspace, settledRefund.ID); err != nil {
		t.Fatal(err)
	}
	tx, err = f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	sections, _, err = f.service.exportProviderSettlements(ctx, tx, f.actor, f.workspace, 100)
	if err == nil || sections != nil {
		t.Fatalf("refund with unproven movement returned export data: %#v %v", sections, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if document, err := exporter.Export(ctx, f.actor, f.workspace, identity.AuditContext{}); err == nil || len(document) != 0 {
		t.Fatalf("unproven refund portability export returned data: %s %v", document, err)
	}
}

func assertPortableHeldRefund(t *testing.T, f receiptFixture, driver config.DatabaseDriver, reference, amount string) {
	t.Helper()
	ctx := context.Background()
	exporter := portability.NewService(f.db, driver, f.auth, 1000, 4<<20, nil)
	exporter.AddSource(f.service)
	keys := secretbox.New(nil, 0)
	exporter.AddSource(NewStripeService(f.db, f.auth, &keys))
	document, err := exporter.Export(ctx, f.actor, f.workspace, identity.AuditContext{})
	if err != nil {
		t.Fatalf("held refund workspace export: %v", err)
	}
	if strings.Contains(string(document), "evt_unproven_hidden") || strings.Contains(string(document), "re_unproven_hidden") || strings.Contains(string(document), "98765") {
		t.Fatalf("workspace export disclosed unproven provider evidence: %s", document)
	}
	var sections map[string]any
	if err := json.Unmarshal(document, &sections); err != nil {
		t.Fatal(err)
	}
	assertHeldRefundExport(t, sections, reference, amount)
	limited := portability.NewService(f.db, driver, f.auth, 1, 4<<20, nil)
	limited.AddSource(f.service)
	if partial, err := limited.Export(ctx, f.actor, f.workspace, identity.AuditContext{}); !errors.Is(err, portability.ErrLimit) || len(partial) != 0 {
		t.Fatalf("limited held refund export returned partial data: %s %v", partial, err)
	}
}

func assertHeldRefundExport(t *testing.T, sections map[string]any, reference, amount string) {
	t.Helper()
	encoded, err := json.Marshal(sections["financeProviderRefunds"])
	if err != nil {
		t.Fatal(err)
	}
	var refunds []map[string]any
	if err := json.Unmarshal(encoded, &refunds); err != nil {
		t.Fatal(err)
	}
	for _, refund := range refunds {
		if refund["reference"] != reference {
			continue
		}
		if refund["reconciliationRequired"] != true || refund["amountMinor"] != amount || refund["currency"] != "USD" {
			t.Fatalf("held refund history missing or incorrect: %v", refund)
		}
		for _, field := range []string{"id", "collectionId", "effectiveOn", "reason", "createdBy", "createdAt"} {
			value, ok := refund[field].(string)
			if !ok || value == "" {
				t.Fatalf("held refund missing %s: %v", field, refund)
			}
		}
		if _, ok := refund["accountId"]; ok {
			t.Fatalf("held refund exposed uncertain account: %v", refund)
		}
		if _, ok := refund["movementId"]; ok {
			t.Fatalf("held refund exposed uncertain movement: %v", refund)
		}
		return
	}
	t.Fatalf("held refund %q missing: %s", reference, encoded)
}
