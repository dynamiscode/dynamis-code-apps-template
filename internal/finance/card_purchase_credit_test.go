package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestCardPurchaseCreditSQLite(t *testing.T) {
	db := testdb.SQLite(t)
	testCardPurchaseCredit(t, db, config.SQLite)
}

func TestCardPurchaseCreditPostgres(t *testing.T) {
	testCardPurchaseCredit(t, testdb.Postgres(t), config.Postgres)
}

func testCardPurchaseCredit(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "card-credit@example.com", Password: "long-enough-password", WorkspaceName: "Card credits"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	supplier, err := s.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "Supplier"})
	if err != nil {
		t.Fatal(err)
	}
	otherSupplier, err := s.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "Other supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	createBill := func(supplier SupplierID, key string) Payable {
		t.Helper()
		bill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier, Amount: "100.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Historical bill", CategoryID: category.ID.String(), OperationKey: key})
		if err != nil {
			t.Fatal(err)
		}
		return bill
	}
	bill := createBill(supplier.ID, "bill")
	secondBill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: otherSupplier.ID, Amount: "20.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Historical bill", CategoryID: category.ID.String(), OperationKey: "second-bill"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE finance_payables SET classification='variable' WHERE workspace_id=$1 AND id IN ($2,$3)`, owner.WorkspaceID, bill.ID, secondBill.ID); err != nil {
		t.Fatal(err)
	}
	card, err := s.CreateCard(ctx, actor, owner.WorkspaceID, CardCreateInput{Name: "Card", Currency: "USD", Amount: "10.00", Locale: "en", OpeningOn: "2020-01-01", Reference: "Opening", Reason: "Opening", Attested: true, OperationKey: "card"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PurchasePayableWithCard(ctx, actor, owner.WorkspaceID, CardPayablePurchaseInput{PayableID: bill.ID, CardID: card.ID, Amount: "60.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-02-01", Reference: "purchase-1", Reason: "Historical purchase", OperationKey: "purchase-1", ExpectedOutstandingMinor: "10000", ExpectedCardRevision: card.Revision}); err != nil {
		t.Fatal(err)
	}
	cardNow, _, err := s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || cardNow.CurrentLiabilityMinor != 7000 || cardNow.Revision != 2 {
		t.Fatalf("card after purchase: %+v %v", cardNow, err)
	}
	purchase := func(payableID int64, key, amount, expectedOutstanding string) {
		t.Helper()
		current, _, err := s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.PurchasePayableWithCard(ctx, actor, owner.WorkspaceID, CardPayablePurchaseInput{PayableID: payableID, CardID: card.ID, Amount: amount, Currency: "USD", Locale: "en", EffectiveOn: "2021-02-23", Reference: key, Reason: "Historical purchase", OperationKey: key, ExpectedOutstandingMinor: expectedOutstanding, ExpectedCardRevision: current.Revision}); err != nil {
			t.Fatalf("purchase %s: %v", key, err)
		}
	}
	partial := CardPurchaseCreditInput{Amount: "15.00", Locale: "en", EffectiveOn: "2021-02-10", Reference: "CN-1", Reason: "Historical credit", OperationKey: "credit-1", ExpectedCreditableMinor: "6000", ExpectedCardRevision: 2}
	outsider := identity.Principal{WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if _, err = s.PreviewCardPurchaseCredit(ctx, outsider, owner.WorkspaceID, bill.ID, 1, partial); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized preview: %v", err)
	}
	if _, err = s.CreditCardPurchase(ctx, outsider, owner.WorkspaceID, bill.ID, 1, partial); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized credit: %v", err)
	}
	preview, err := s.PreviewCardPurchaseCredit(ctx, actor, owner.WorkspaceID, bill.ID, 1, partial)
	if err != nil || preview.Status != "applied" || preview.AmountMinor != 1500 || preview.CreditableBeforeMinor != 6000 || preview.CreditableAfterMinor != 4500 || preview.CardBeforeMinor != 7000 || preview.CardAfterMinor != 5500 || preview.ExpenseReductionMinor != 1500 {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	var count int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_card_payable_credits WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("preview wrote credits: %d %v", count, err)
	}
	applied, err := s.CreditCardPurchase(ctx, actor, owner.WorkspaceID, bill.ID, 1, partial)
	if err != nil || applied.ID <= 0 || applied.Status != "applied" || applied.AmountMinor != 1500 || applied.CreditableAfterMinor != 4500 {
		t.Fatalf("credit: %+v %v", applied, err)
	}
	replay, err := s.CreditCardPurchase(ctx, actor, owner.WorkspaceID, bill.ID, 1, partial)
	if err != nil || replay != applied {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	mismatch := partial
	mismatch.Amount = "16.00"
	if _, err = s.CreditCardPurchase(ctx, actor, owner.WorkspaceID, bill.ID, 1, mismatch); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched replay: %v", err)
	}
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_card_payable_credits WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("credit count: %d %v", count, err)
	}
	cardNow, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || cardNow.CurrentLiabilityMinor != 5500 || cardNow.Revision != 3 {
		t.Fatalf("card after credit: %+v %v", cardNow, err)
	}
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("credit moved bank cash: %d %v", count, err)
	}
	if _, err = s.CorrectCardPayablePurchase(ctx, actor, owner.WorkspaceID, 1, CardPayablePurchaseCorrection{EffectiveOn: "2021-02-11", Reason: "Reverse purchase", OperationKey: "reverse-credited-purchase", ExpectedOutstandingMinor: "4000", ExpectedCardRevision: 3}); !errors.Is(err, ErrConflict) {
		t.Fatalf("correction after credit: %v", err)
	}
	over := partial
	over.OperationKey, over.Reference, over.Amount, over.ExpectedCreditableMinor, over.ExpectedCardRevision = "over", "CN-OVER", "46.00", "4500", 3
	if _, err = s.CreditCardPurchase(ctx, actor, owner.WorkspaceID, bill.ID, 1, over); !errors.Is(err, ErrConflict) {
		t.Fatalf("over remaining: %v", err)
	}
	stale := partial
	stale.OperationKey, stale.Reference, stale.Amount, stale.ExpectedCreditableMinor, stale.ExpectedCardRevision = "stale", "CN-STALE", "5.00", "6000", 3
	if _, err = s.CreditCardPurchase(ctx, actor, owner.WorkspaceID, bill.ID, 1, stale); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale remaining: %v", err)
	}
	duplicate := partial
	duplicate.OperationKey, duplicate.Amount, duplicate.ExpectedCreditableMinor, duplicate.ExpectedCardRevision = "duplicate", "5.00", "4500", 3
	if _, err = s.CreditCardPurchase(ctx, actor, owner.WorkspaceID, bill.ID, 1, duplicate); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate reference: %v", err)
	}
	currentBill, _, err := s.GetPayable(ctx, actor, owner.WorkspaceID, bill.ID)
	if err != nil {
		t.Fatal(err)
	}
	note := PayableCreditInput{Reference: partial.Reference, Amount: "5.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-03-01", Reason: "Historical credit", Attested: true, OperationKey: "reused-note", ExpectedOutstandingMinor: "4000", ExpectedRevision: currentBill.Revision}
	if _, err = s.CreditPayable(ctx, actor, owner.WorkspaceID, bill.ID, note); !errors.Is(err, ErrConflict) {
		t.Fatalf("reused card credit on bill: %v", err)
	}
	note.Reference, note.OperationKey = "CN-BILL", "bill-note"
	if _, err = s.CreditPayable(ctx, actor, owner.WorkspaceID, bill.ID, note); err != nil {
		t.Fatal(err)
	}
	duplicate.Reference = note.Reference
	if _, err = s.PreviewCardPurchaseCredit(ctx, actor, owner.WorkspaceID, bill.ID, 1, duplicate); !errors.Is(err, ErrConflict) {
		t.Fatalf("reused bill credit on card: %v", err)
	}
	early := partial
	early.OperationKey, early.Reference, early.Amount, early.EffectiveOn, early.ExpectedCreditableMinor, early.ExpectedCardRevision = "early", "CN-EARLY", "5.00", "2021-01-31", "4500", 3
	if _, err = s.CreditCardPurchase(ctx, actor, owner.WorkspaceID, bill.ID, 1, early); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("date before purchase: %v", err)
	}
	statement := CardStatementInput{StatementOn: "2021-02-20", IssuerBalance: "55.00", AvailableCredit: "100.00", Reference: "Statement", OperationKey: "statement", Locale: "en", Revision: 3}
	if _, err = s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, statement); err != nil {
		t.Fatalf("statement: %v", err)
	}
	beforeStatement := partial
	beforeStatement.OperationKey, beforeStatement.Reference, beforeStatement.Amount, beforeStatement.EffectiveOn, beforeStatement.ExpectedCreditableMinor, beforeStatement.ExpectedCardRevision = "old-boundary", "CN-OLD", "1.00", "2021-02-20", "4500", 4
	if _, err = s.CreditCardPurchase(ctx, actor, owner.WorkspaceID, bill.ID, 1, beforeStatement); !errors.Is(err, ErrConflict) {
		t.Fatalf("statement boundary: %v", err)
	}
	account, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Bank opening", OperationKey: "bank"})
	if err != nil {
		t.Fatal(err)
	}
	cardNow, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, CardPaymentInput{AccountID: int64(account.ID), Amount: "50.00", Locale: "en", EffectiveOn: "2021-02-21", Reference: "Card payment", Reason: "Payment", OperationKey: "card-payment", ExpectedAccountBalanceMinor: "10000", ExpectedAccountRevision: strconv.FormatInt(account.Revision, 10), Revision: cardNow.Revision}); err != nil {
		t.Fatalf("card payment: %v", err)
	}
	cardNow, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || cardNow.CurrentLiabilityMinor != 500 || cardNow.Revision != 5 {
		t.Fatalf("card after payment: %+v %v", cardNow, err)
	}
	pendingInput := partial
	pendingInput.OperationKey, pendingInput.Reference, pendingInput.Amount, pendingInput.EffectiveOn, pendingInput.ExpectedCreditableMinor, pendingInput.ExpectedCardRevision = "pending", "CN-PENDING", "10.00", "2021-02-22", "4500", 5
	pendingPreview, err := s.PreviewCardPurchaseCredit(ctx, actor, owner.WorkspaceID, bill.ID, 1, pendingInput)
	if err != nil || pendingPreview.Status != "pending_review" || pendingPreview.CardBeforeMinor != 500 || pendingPreview.CardAfterMinor != 500 || pendingPreview.ExpenseReductionMinor != 0 {
		t.Fatalf("pending preview: %+v %v", pendingPreview, err)
	}
	held, err := s.CreditCardPurchase(ctx, actor, owner.WorkspaceID, bill.ID, 1, pendingInput)
	if err != nil || held.Status != "pending_review" {
		t.Fatalf("pending credit: %+v %v", held, err)
	}
	cardNow, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || cardNow.CurrentLiabilityMinor != 500 || cardNow.Revision != 6 {
		t.Fatalf("card after pending: %+v %v", cardNow, err)
	}
	checkReport := func(date string, cardMinor, cashMinor, registered, paid int64) {
		t.Helper()
		report, err := s.Report(ctx, actor, owner.WorkspaceID, date)
		if err != nil || len(report.Currencies) != 1 {
			t.Fatalf("report %s: %+v %v", date, report, err)
		}
		currency := report.Currencies[0]
		var registeredTotal, paidTotal int64
		for _, expense := range currency.Expenses {
			registeredTotal += expense.RegisteredMinor
			paidTotal += expense.PaidMinor
		}
		if currency.Cards.AmountMinor != cardMinor || currency.Accounts.AmountMinor != cashMinor || registeredTotal != registered || paidTotal != paid {
			t.Fatalf("report %s: card=%d cash=%d registered=%d paid=%d (%+v)", date, currency.Cards.AmountMinor, currency.Accounts.AmountMinor, registeredTotal, paidTotal, currency)
		}
	}
	checkReport("2021-02-05", 7000, 10000, 12000, 6000)
	checkReport("2021-02-15", 5500, 10000, 10500, 4500)
	checkReport("2021-02-22", 500, 5000, 10500, 4500)
	purchase(secondBill.ID, "purchase-2", "20.00", "2000")
	cardNow, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || cardNow.CurrentLiabilityMinor != 2500 || cardNow.Revision != 7 {
		t.Fatalf("card after second purchase: %+v %v", cardNow, err)
	}
	secondCredit := partial
	secondCredit.OperationKey, secondCredit.Reference, secondCredit.Amount, secondCredit.EffectiveOn, secondCredit.ExpectedCreditableMinor, secondCredit.ExpectedCardRevision = "second-supplier", "CN-1", "5.00", "2021-02-24", "2000", 7
	if _, err = s.CreditCardPurchase(ctx, actor, owner.WorkspaceID, secondBill.ID, 2, secondCredit); err != nil {
		t.Fatalf("same reference other supplier: %v", err)
	}
	cardNow, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || cardNow.CurrentLiabilityMinor != 2000 || cardNow.Revision != 8 {
		t.Fatalf("card after second credit: %+v %v", cardNow, err)
	}
	checkReport("2021-02-24", 2000, 5000, 10000, 6000)
	var auditCount int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE workspace_id=$1 AND event_type='finance.card_purchase.credit_recorded'`, owner.WorkspaceID).Scan(&auditCount); err != nil || auditCount != 3 {
		t.Fatalf("credit audits: %d %v", auditCount, err)
	}
	exporter := portability.NewService(db, driver, auth, 1000, 4<<20, nil)
	exporter.AddSource(s)
	document, err := exporter.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{`"financeCardPayableCredits"`, `"reference":"CN-1"`, `"amountMinor":"1500"`, `"reference":"CN-PENDING"`, `"amountMinor":"1000"`, `"status":"pending_review"`, `"amountMinor":"500"`, `"effectiveOn":"2021-02-10"`} {
		if !strings.Contains(string(document), expected) {
			t.Fatalf("credit export missing %q", expected)
		}
	}
	for _, secret := range []string{`"operationKey"`, `"requestHash"`, `"resultJson"`} {
		if strings.Contains(string(document), secret) {
			t.Fatalf("credit export exposed %q", secret)
		}
	}
	var readerID identity.UserID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('card-credit-reader@example.com','2020-01-01T00:00:00Z') RETURNING id`).Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020-01-01T00:00:00Z')`, owner.WorkspaceID, readerID, identity.Member); err != nil {
		t.Fatal(err)
	}
	reader := identity.Principal{UserID: readerID, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, _, err := s.exportCards(ctx, tx, reader, owner.WorkspaceID, nil, 0, 1000)
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	encoded, err := json.Marshal(sections)
	if err != nil || sections != nil || strings.Contains(string(encoded), "CN-1") || strings.Contains(string(encoded), "CN-PENDING") {
		tx.Rollback()
		t.Fatalf("restricted credit export: %s %v", encoded, err)
	}
	tx.Rollback()
	limited := portability.NewService(db, driver, auth, 1, 4<<20, nil)
	limited.AddSource(s)
	if partialExport, err := limited.Export(ctx, actor, owner.WorkspaceID, identity.AuditContext{}); !errors.Is(err, portability.ErrLimit) || len(partialExport) != 0 {
		t.Fatalf("limited credit export: %v %v", partialExport, err)
	}
	raceBill := createBill(supplier.ID, "race-bill")
	cardNow, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PurchasePayableWithCard(ctx, actor, owner.WorkspaceID, CardPayablePurchaseInput{PayableID: raceBill.ID, CardID: card.ID, Amount: "50.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-02-25", Reference: "purchase-race", Reason: "Historical purchase", OperationKey: "purchase-race", ExpectedOutstandingMinor: "10000", ExpectedCardRevision: cardNow.Revision}); err != nil {
		t.Fatal(err)
	}
	cardNow, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || cardNow.Revision != 9 || cardNow.CurrentLiabilityMinor != 7000 {
		t.Fatalf("card before race: %+v %v", cardNow, err)
	}
	raceBase := CardPurchaseCreditInput{Amount: "40.00", Locale: "en", EffectiveOn: "2021-02-26", Reason: "Historical credit", ExpectedCreditableMinor: "5000", ExpectedCardRevision: 9}
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, reference := range []string{"race-1", "race-2"} {
		wg.Add(1)
		go func(reference string) {
			defer wg.Done()
			input := raceBase
			input.OperationKey, input.Reference = reference, reference
			_, err := s.CreditCardPurchase(ctx, actor, owner.WorkspaceID, raceBill.ID, 3, input)
			results <- err
		}(reference)
	}
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if !errors.Is(err, ErrConflict) {
			t.Fatalf("concurrent credit: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent successes: %d", successes)
	}
	cardNow, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || cardNow.CurrentLiabilityMinor != 3000 || cardNow.Revision != 10 {
		t.Fatalf("card after race: %+v %v", cardNow, err)
	}
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_account_movements WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&count); err != nil || count != 2 {
		t.Fatalf("bank movements: %d %v", count, err)
	}
	inventoryBill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "10.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Inventory bill", CategoryID: category.ID.String(), OperationKey: "inventory-bill"})
	if err != nil {
		t.Fatal(err)
	}
	var entry, movement int64
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Stock') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO inventory_stock(workspace_id,entry_id,unit,opening_on) VALUES($1,$2,'unit','2021-01-01')`, owner.WorkspaceID, entry); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO inventory_movements(workspace_id,entry_id,quantity,effective_on,reason,kind,created_by,created_at,operation_key,expected_revision,result_quantity,result_revision) VALUES($1,$2,1,'2021-01-02','','opening',$3,'2021-01-02','inventory-opening',0,1,1) RETURNING id`, owner.WorkspaceID, entry, owner.UserID).Scan(&movement); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO inventory_purchases(workspace_id,entry_id,supplier_id,quantity,unit_cost_minor,currency,effective_on,due_on,reference,payable_id,movement_id,created_by,created_at,operation_key,request_hash,result_json) VALUES($1,$2,$3,1,1000,'USD','2021-01-02','2021-01-31','INV-card-credit',$4,$5,$6,'2021-01-02','inventory-card-credit','fixture','{}')`, owner.WorkspaceID, entry, supplier.ID, inventoryBill.ID, movement, owner.UserID); err != nil {
		t.Fatal(err)
	}
	cardNow, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PurchasePayableWithCard(ctx, actor, owner.WorkspaceID, CardPayablePurchaseInput{PayableID: inventoryBill.ID, CardID: card.ID, Amount: "10.00", Currency: "USD", Locale: "en", EffectiveOn: "2021-02-27", Reference: "purchase-inventory", Reason: "Historical purchase", OperationKey: "purchase-inventory", ExpectedOutstandingMinor: "1000", ExpectedCardRevision: cardNow.Revision}); err != nil {
		t.Fatal(err)
	}
	cardNow, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || cardNow.CurrentLiabilityMinor != 4000 || cardNow.Revision != 11 {
		t.Fatalf("card before inventory credit: %+v %v", cardNow, err)
	}
	inventoryCredit := CardPurchaseCreditInput{Amount: "5.00", Locale: "en", EffectiveOn: "2021-02-28", Reference: "CN-INVENTORY", Reason: "Historical credit", OperationKey: "inventory-credit", ExpectedCreditableMinor: "1000", ExpectedCardRevision: 11}
	heldInventory, err := s.CreditCardPurchase(ctx, actor, owner.WorkspaceID, inventoryBill.ID, 4, inventoryCredit)
	if err != nil || heldInventory.Status != "pending_review" {
		t.Fatalf("inventory-linked credit: %+v %v", heldInventory, err)
	}
	cardNow, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || cardNow.CurrentLiabilityMinor != 4000 || cardNow.Revision != 12 {
		t.Fatalf("inventory-linked credit mutated card: %+v %v", cardNow, err)
	}
}

func TestCardPurchaseCreditCapacitySQLite(t *testing.T) {
	db := testdb.SQLite(t)
	testCardPurchaseCreditCapacity(t, db, config.SQLite)
}

func TestCardPurchaseCreditCapacityPostgres(t *testing.T) {
	testCardPurchaseCreditCapacity(t, testdb.Postgres(t), config.Postgres)
}

func testCardPurchaseCreditCapacity(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "card-credit-capacity@example.com", Password: "long-enough-password", WorkspaceName: "Card credit capacity"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	supplier, err := s.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "Capacity supplier"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := transactions.NewService(db, auth).ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Capacity supplies", false)
	if err != nil {
		t.Fatal(err)
	}
	createBill := func(amount, key string) Payable {
		t.Helper()
		bill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: amount, Currency: "USD", Locale: "en", EffectiveOn: "2021-01-01", DueOn: "2021-01-31", Reason: "Historical bill", CategoryID: category.ID.String(), OperationKey: key})
		if err != nil {
			t.Fatal(err)
		}
		return bill
	}
	card, err := s.CreateCard(ctx, actor, owner.WorkspaceID, CardCreateInput{Name: "Capacity card", Currency: "USD", Amount: "10.00", Locale: "en", OpeningOn: "2020-01-01", Reference: "Capacity opening", Reason: "Opening", Attested: true, OperationKey: "capacity-card"})
	if err != nil {
		t.Fatal(err)
	}
	bill1 := createBill("100.00", "capacity-bill-1")
	bill2 := createBill("50.00", "capacity-bill-2")
	purchase := func(payableID int64, expectedOutstanding, amount, effectiveOn, reference, operationKey string) int64 {
		t.Helper()
		current, _, err := s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.PurchasePayableWithCard(ctx, actor, owner.WorkspaceID, CardPayablePurchaseInput{PayableID: payableID, CardID: card.ID, Amount: amount, Currency: "USD", Locale: "en", EffectiveOn: effectiveOn, Reference: reference, Reason: "Historical purchase", OperationKey: operationKey, ExpectedOutstandingMinor: expectedOutstanding, ExpectedCardRevision: current.Revision}); err != nil {
			t.Fatalf("purchase %s: %v", reference, err)
		}
		var id int64
		if err = db.QueryRowContext(ctx, `SELECT id FROM finance_card_payable_purchases WHERE workspace_id=$1 AND reference=$2`, owner.WorkspaceID, reference).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	purchase1 := purchase(bill1.ID, "10000", "60.00", "2021-02-01", "capacity-purchase-1", "capacity-purchase-1")
	account, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Capacity bank", Currency: "USD", OpeningAmount: "100.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Bank opening", OperationKey: "capacity-bank"})
	if err != nil {
		t.Fatal(err)
	}
	current, _, err := s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PayCard(ctx, actor, owner.WorkspaceID, card.ID, CardPaymentInput{AccountID: int64(account.ID), Amount: "50.00", Locale: "en", EffectiveOn: "2021-02-20", Reference: "Capacity payment", Reason: "Historical payment", OperationKey: "capacity-payment", ExpectedAccountBalanceMinor: "10000", ExpectedAccountRevision: strconv.FormatInt(account.Revision, 10), Revision: current.Revision}); err != nil {
		t.Fatal(err)
	}
	purchase(bill2.ID, "5000", "20.00", "2021-03-01", "capacity-purchase-2", "capacity-purchase-2")
	current, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || current.CurrentLiabilityMinor != 4000 {
		t.Fatalf("card before capacity credits: %+v %v", current, err)
	}
	overInput := CardPurchaseCreditInput{Amount: "30.00", Locale: "en", EffectiveOn: "2021-02-25", Reference: "CN-CAPACITY-OVER", Reason: "Historical credit", OperationKey: "capacity-credit-over", ExpectedCreditableMinor: "6000", ExpectedCardRevision: current.Revision}
	overPreview, err := s.PreviewCardPurchaseCredit(ctx, actor, owner.WorkspaceID, bill1.ID, purchase1, overInput)
	if err != nil || overPreview.Status != "pending_review" || overPreview.CreditableBeforeMinor != 6000 || overPreview.CreditableAfterMinor != 3000 || overPreview.CardBeforeMinor != 4000 || overPreview.CardAfterMinor != 4000 || overPreview.ExpenseReductionMinor != 0 {
		t.Fatalf("over-capacity preview did not hold before positive event: %+v %v", overPreview, err)
	}
	overHeld, err := s.CreditCardPurchase(ctx, actor, owner.WorkspaceID, bill1.ID, purchase1, overInput)
	if err != nil || overHeld.Status != overPreview.Status || overHeld.CreditableAfterMinor != overPreview.CreditableAfterMinor {
		t.Fatalf("over-capacity commit diverged from preview: %+v %+v %v", overHeld, overPreview, err)
	}
	current, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || current.CurrentLiabilityMinor != 4000 {
		t.Fatalf("held capacity credit mutated card: %+v %v", current, err)
	}
	var recordedStatus string
	if err = db.QueryRowContext(ctx, `SELECT status FROM finance_card_payable_credits WHERE workspace_id=$1 AND reference=$2`, owner.WorkspaceID, overInput.Reference).Scan(&recordedStatus); err != nil || recordedStatus != "pending_review" {
		t.Fatalf("held capacity credit status: %q %v", recordedStatus, err)
	}
	exactInput := CardPurchaseCreditInput{Amount: "20.00", Locale: "en", EffectiveOn: "2021-02-25", Reference: "CN-CAPACITY-EXACT", Reason: "Historical credit", OperationKey: "capacity-credit-exact", ExpectedCreditableMinor: "3000", ExpectedCardRevision: current.Revision}
	exactPreview, err := s.PreviewCardPurchaseCredit(ctx, actor, owner.WorkspaceID, bill1.ID, purchase1, exactInput)
	if err != nil || exactPreview.Status != "applied" || exactPreview.CreditableBeforeMinor != 3000 || exactPreview.CreditableAfterMinor != 1000 || exactPreview.CardBeforeMinor != 4000 || exactPreview.CardAfterMinor != 2000 || exactPreview.ExpenseReductionMinor != 2000 {
		t.Fatalf("exact-capacity preview: %+v %v", exactPreview, err)
	}
	exactApplied, err := s.CreditCardPurchase(ctx, actor, owner.WorkspaceID, bill1.ID, purchase1, exactInput)
	if err != nil || exactApplied.Status != exactPreview.Status || exactApplied.CreditableAfterMinor != exactPreview.CreditableAfterMinor {
		t.Fatalf("exact-capacity commit diverged from preview: %+v %+v %v", exactApplied, exactPreview, err)
	}
	current, _, err = s.GetCard(ctx, actor, owner.WorkspaceID, card.ID)
	if err != nil || current.CurrentLiabilityMinor != 2000 {
		t.Fatalf("card after exact-capacity credit: %+v %v", current, err)
	}
}
