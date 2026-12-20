package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestObligationsSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testObligations(t, db, config.SQLite)
}

func TestObligationsPostgres(t *testing.T) {
	testObligations(t, testdb.Postgres(t), config.Postgres)
}

func testObligations(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "obligations@example.com", Password: "long-enough-password", WorkspaceName: "Obligations"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	ts := transactions.NewService(db, auth)
	account, err := s.Create(ctx, actor, owner.WorkspaceID, CreateInput{Name: "Bank", Currency: "USD", OpeningAmount: "10000.00", Locale: "en", OpeningOn: "2024-11-01", OpeningReference: "Statement", OperationKey: "obligations-account"})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}
	supplier, err := s.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "Source supplier"})
	if err != nil {
		t.Fatalf("create supplier: %v", err)
	}
	category, err := ts.ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Supplies", false)
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	firstBill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "100.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-11-20", DueOn: "2024-12-01", Reason: "First bill", CategoryID: category.ID.String(), OperationKey: "obligations-bill-1"})
	if err != nil {
		t.Fatalf("create bill: %v", err)
	}
	if _, err = s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "180.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-11-21", DueOn: "2024-12-03", Reason: "Second bill", CategoryID: category.ID.String(), OperationKey: "obligations-bill-2"}); err != nil {
		t.Fatalf("create second bill: %v", err)
	}
	card, err := s.CreateCard(ctx, actor, owner.WorkspaceID, CardCreateInput{Name: "Source card", Currency: "USD", Amount: "2000.00", Locale: "en", OpeningOn: "2024-11-01", Reference: "Opening", Reason: "Existing liability", Attested: true, OperationKey: "obligations-card"})
	if err != nil {
		t.Fatalf("create card: %v", err)
	}
	if _, err = s.ConfirmCardStatement(ctx, actor, owner.WorkspaceID, card.ID, CardStatementInput{StatementOn: "2024-11-25", IssuerBalance: "2000.00", AvailableCredit: "5000.00", MinimumPayment: "150.00", DueOn: "2024-12-02", Reference: "November statement", OperationKey: "obligations-statement", Locale: "en", Revision: card.Revision}); err != nil {
		t.Fatalf("confirm statement: %v", err)
	}
	debt, err := s.CreateDebt(ctx, actor, owner.WorkspaceID, DebtInput{Counterparty: "Source lender", Direction: "owe", Principal: "1650.00", Currency: "USD", Locale: "en", StartOn: "2024-11-01", Reason: "Existing loan", OperationKey: "obligations-debt"})
	if err != nil {
		t.Fatalf("create debt: %v", err)
	}
	firstInstallment, err := s.SaveDebtInstallment(ctx, actor, owner.WorkspaceID, debt.ID, 0, DebtInstallmentInput{DueOn: "2024-12-04", Principal: "50.00", Locale: "en", OperationKey: "obligations-installment-1", ExpectedRevision: debt.Revision})
	if err != nil {
		t.Fatalf("save installment: %v", err)
	}
	if _, err = s.SaveDebtInstallment(ctx, actor, owner.WorkspaceID, debt.ID, 0, DebtInstallmentInput{DueOn: "2024-12-09", Principal: "30.00", Locale: "en", OperationKey: "obligations-installment-2", ExpectedRevision: firstInstallment.Revision}); err != nil {
		t.Fatalf("save second installment: %v", err)
	}
	report := func(cutoff string) ObligationsReport {
		t.Helper()
		got, e := s.Obligations(ctx, actor, owner.WorkspaceID, cutoff)
		if e != nil {
			t.Fatalf("obligations %s: %v", cutoff, e)
		}
		if got.Cutoff != cutoff && cutoff != "" {
			t.Fatalf("cutoff = %q, want %q", got.Cutoff, cutoff)
		}
		return got
	}
	group := func(groups []ObligationBillGroup, code string) ObligationBillGroup {
		t.Helper()
		for _, item := range groups {
			if item.Currency == code {
				return item
			}
		}
		t.Fatalf("missing bill currency %s: %+v", code, groups)
		return ObligationBillGroup{}
	}
	cardGroup := func(groups []ObligationCardGroup, code string) ObligationCardGroup {
		t.Helper()
		for _, item := range groups {
			if item.Currency == code {
				return item
			}
		}
		t.Fatalf("missing card currency %s: %+v", code, groups)
		return ObligationCardGroup{}
	}
	loanGroup := func(groups []ObligationLoanGroup, code string) ObligationLoanGroup {
		t.Helper()
		for _, item := range groups {
			if item.Currency == code {
				return item
			}
		}
		t.Fatalf("missing loan currency %s: %+v", code, groups)
		return ObligationLoanGroup{}
	}
	upcomingGroup := func(groups []ObligationUpcomingGroup, code string) ObligationUpcomingGroup {
		t.Helper()
		for _, item := range groups {
			if item.Currency == code {
				return item
			}
		}
		t.Fatalf("missing upcoming currency %s: %+v", code, groups)
		return ObligationUpcomingGroup{}
	}
	november := report("2024-11-30")
	if november.Status != "available" || november.UpcomingThrough != "2024-12-07" {
		t.Fatalf("November report: %+v", november)
	}
	bills, cards, loans := group(november.SupplierBills, "USD"), cardGroup(november.CardDebt, "USD"), loanGroup(november.Loans, "USD")
	upcoming := upcomingGroup(november.Upcoming, "USD")
	if bills.AmountMinor != 28000 || len(bills.Items) != 2 || bills.Items[0].DueOn != "2024-12-01" || bills.Items[0].AmountMinor != 10000 || bills.Items[0].Status != "open" || bills.Items[0].SettledAfterCutoff || len(bills.Items[0].LaterPayments) != 0 {
		t.Fatalf("November bills: %+v", bills)
	}
	if cards.AmountMinor != 200000 || len(cards.Items) != 1 || cards.Items[0].Name != "Source card" || cards.Items[0].EffectiveOn != "2024-11-01" {
		t.Fatalf("November cards: %+v", cards)
	}
	if loans.AmountMinor != 165000 || len(loans.Items) != 1 || loans.Items[0].Counterparty != "Source lender" {
		t.Fatalf("November loans: %+v", loans)
	}
	if bills.AmountMinor+cards.AmountMinor+loans.AmountMinor != 393000 {
		t.Fatalf("November debt = %d, want 393000", bills.AmountMinor+cards.AmountMinor+loans.AmountMinor)
	}
	if upcoming.ScheduledMinor != 48000 || len(upcoming.Items) != 4 {
		t.Fatalf("November upcoming: %+v", upcoming)
	}
	for i, want := range []struct {
		kind, due       string
		scheduled, full int64
	}{
		{"supplier_bill", "2024-12-01", 10000, 10000},
		{"card_statement", "2024-12-02", 15000, 200000},
		{"supplier_bill", "2024-12-03", 18000, 18000},
		{"debt_installment", "2024-12-04", 5000, 165000},
	} {
		item := upcoming.Items[i]
		if item.Kind != want.kind || item.DueOn != want.due || item.ScheduledMinor != want.scheduled || item.PrincipalMinor != want.full {
			t.Fatalf("upcoming[%d] = %+v, want %+v", i, item, want)
		}
	}
	beforeStatement := report("2024-11-24")
	if upcomingGroup(beforeStatement.Upcoming, "USD").ScheduledMinor != 10000 || len(beforeStatement.Upcoming) != 1 {
		t.Fatalf("statement must not affect an earlier cutoff: %+v", beforeStatement.Upcoming)
	}

	bank, _, err := s.Get(ctx, actor, owner.WorkspaceID, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PayPayable(ctx, actor, owner.WorkspaceID, PayablePaymentInput{PayableID: firstBill.ID, AccountID: account.ID, Amount: "100.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-12-01", CategoryID: category.ID.String(), MethodID: "cash", Reason: "Supplier payment", OperationKey: "obligations-payment", ExpectedOutstandingMinor: "10000", ExpectedAccountBalanceMinor: fmt.Sprint(bank.BalanceMinor), ExpectedAccountRevision: fmt.Sprint(bank.Revision)}); err != nil {
		t.Fatal(err)
	}
	historical := report("2024-11-30")
	historicalBills := group(historical.SupplierBills, "USD")
	if historicalBills.AmountMinor != 28000 || historicalBills.Items[0].AmountMinor != 10000 || !historicalBills.Items[0].SettledAfterCutoff || historicalBills.Items[0].SettledOn != "2024-12-01" || len(historicalBills.Items[0].LaterPayments) != 1 || historicalBills.Items[0].LaterPayments[0].AmountMinor != 10000 || historicalBills.Items[0].LaterPayments[0].Kind != "payment" || historicalBills.Items[0].LaterPayments[0].EffectiveOn != "2024-12-01" {
		t.Fatalf("historical bill after later payment: %+v", historicalBills)
	}
	if hCards, hLoans := cardGroup(historical.CardDebt, "USD"), loanGroup(historical.Loans, "USD"); historicalBills.AmountMinor+hCards.AmountMinor+hLoans.AmountMinor != 393000 || upcomingGroup(historical.Upcoming, "USD").ScheduledMinor != 48000 {
		t.Fatalf("later payment changed November cutoff: %+v", historical)
	}
	december := report("2024-12-01")
	if group(december.SupplierBills, "USD").AmountMinor != 18000 || cardGroup(december.CardDebt, "USD").AmountMinor != 200000 || loanGroup(december.Loans, "USD").AmountMinor != 165000 {
		t.Fatalf("December debt: %+v", december)
	}
	if group(december.SupplierBills, "USD").AmountMinor+cardGroup(december.CardDebt, "USD").AmountMinor+loanGroup(december.Loans, "USD").AmountMinor != 383000 {
		t.Fatalf("December debt total: %+v", december)
	}
	decemberUpcoming := upcomingGroup(december.Upcoming, "USD")
	if decemberUpcoming.ScheduledMinor != 38000 || len(decemberUpcoming.Items) != 3 || decemberUpcoming.Items[0].Kind != "card_statement" || decemberUpcoming.Items[0].DueOn != "2024-12-02" {
		t.Fatalf("December upcoming: %+v", decemberUpcoming)
	}
	decemberSecond := report("2024-12-02")
	if got := upcomingGroup(decemberSecond.Upcoming, "USD"); got.ScheduledMinor != 41000 || len(got.Items) != 4 || got.Items[3].DueOn != "2024-12-09" || got.Items[3].ScheduledMinor != 3000 {
		t.Fatalf("inclusive seven-day boundary: %+v", got)
	}

	if err = currency.NewService(db, auth).SetCurrencies(ctx, actor, owner.WorkspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}}); err != nil {
		t.Fatalf("enable EUR: %v", err)
	}
	euroSupplier, err := s.CreateSupplier(ctx, actor, owner.WorkspaceID, SupplierInput{Name: "Euro supplier"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: euroSupplier.ID, Amount: "50.25", Currency: "EUR", Locale: "en", EffectiveOn: "2024-11-22", DueOn: "2024-12-01", Reason: "Euro bill", CategoryID: category.ID.String(), OperationKey: "obligations-euro-bill"}); err != nil {
		t.Fatal(err)
	}
	multi := report("2024-11-30")
	if len(multi.SupplierBills) != 2 || group(multi.SupplierBills, "USD").AmountMinor != 28000 || group(multi.SupplierBills, "EUR").AmountMinor != 5025 || len(multi.Upcoming) != 2 || upcomingGroup(multi.Upcoming, "USD").ScheduledMinor != 48000 || upcomingGroup(multi.Upcoming, "EUR").ScheduledMinor != 5025 {
		t.Fatalf("currency groups: %+v", multi)
	}

	extraDebt, err := s.CreateDebt(ctx, actor, owner.WorkspaceID, DebtInput{Counterparty: "Partial lender", Direction: "owe", Principal: "500.00", Currency: "USD", Locale: "en", StartOn: "2024-11-10", Reason: "Second loan", OperationKey: "obligations-partial-debt"})
	if err != nil {
		t.Fatal(err)
	}
	partialInstallment, err := s.SaveDebtInstallment(ctx, actor, owner.WorkspaceID, extraDebt.ID, 0, DebtInstallmentInput{DueOn: "2024-12-05", Principal: "100.00", Locale: "en", OperationKey: "obligations-partial-installment", ExpectedRevision: extraDebt.Revision})
	if err != nil {
		t.Fatal(err)
	}
	extraDebt, _, err = s.GetDebt(ctx, actor, owner.WorkspaceID, extraDebt.ID)
	if err != nil {
		t.Fatal(err)
	}
	movement, err := s.RecordPrincipal(ctx, actor, owner.WorkspaceID, PrincipalInput{AccountID: account.ID, Direction: "out", Amount: "30.00", Locale: "en", EffectiveOn: "2024-11-28", Reference: "Transfer", Reason: "Partial repayment", OperationKey: "obligations-partial-movement", ExpectedBalanceMinor: "990000", ExpectedRevision: "2"})
	if err != nil {
		t.Fatal(err)
	}
	extraDebt, err = s.RepayDebt(ctx, actor, owner.WorkspaceID, extraDebt.ID, DebtRepaymentInput{MovementID: movement, Amount: "30.00", Locale: "en", OperationKey: "obligations-partial-repayment", ExpectedRevision: extraDebt.Revision, Allocations: []DebtAllocationInput{{InstallmentID: partialInstallment.ID, Amount: "30.00"}}})
	if err != nil {
		t.Fatal(err)
	}
	partial := report("2024-11-30")
	partialUpcoming := upcomingGroup(partial.Upcoming, "USD")
	foundPartial := false
	for _, item := range partialUpcoming.Items {
		if item.Kind == "debt_installment" && item.SourceID == fmt.Sprint(extraDebt.ID) {
			foundPartial = true
			if item.ScheduledMinor != 7000 || item.PrincipalMinor != 47000 {
				t.Fatalf("partial installment: %+v", item)
			}
		}
	}
	if !foundPartial {
		t.Fatalf("partial installment missing: %+v", partialUpcoming)
	}

	revisedBill, err := s.CreatePayable(ctx, actor, owner.WorkspaceID, PayableInput{SupplierID: supplier.ID, Amount: "60.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-11-25", DueOn: "2024-12-01", Reason: "Revised due-date bill", CategoryID: category.ID.String(), OperationKey: "obligations-revised-due-bill"})
	if err != nil {
		t.Fatal(err)
	}
	revisedBill, err = s.CorrectPayable(ctx, actor, owner.WorkspaceID, revisedBill.ID, PayableCorrection{Amount: "60.00", Currency: "USD", Locale: "en", EffectiveOn: "2024-11-25", DueOn: "2024-12-20", CorrectionOn: "2024-12-10", Reason: "Corrected due date", OperationKey: "obligations-revised-due-correction", CategoryID: category.ID.String(), ExpectedRevision: revisedBill.Revision})
	if err != nil {
		t.Fatal(err)
	}
	findBill := func(r ObligationsReport) ObligationBill {
		t.Helper()
		for _, item := range group(r.SupplierBills, "USD").Items {
			if item.ID == fmt.Sprint(revisedBill.ID) {
				return item
			}
		}
		t.Fatalf("revised bill missing: %+v", r.SupplierBills)
		return ObligationBill{}
	}
	beforeDueCorrection := report("2024-11-30")
	billBefore := findBill(beforeDueCorrection)
	if billBefore.DueOn != "2024-12-01" || billBefore.AmountMinor != 6000 || billBefore.Status != "open" {
		t.Fatalf("earlier cutoff due date: %+v", billBefore)
	}
	foundRevisedUpcoming := false
	for _, item := range upcomingGroup(beforeDueCorrection.Upcoming, "USD").Items {
		if item.Kind == "supplier_bill" && item.SourceID == fmt.Sprint(revisedBill.ID) {
			foundRevisedUpcoming = true
			if item.DueOn != "2024-12-01" || item.ScheduledMinor != 6000 || item.PrincipalMinor != 6000 {
				t.Fatalf("earlier cutoff upcoming due date: %+v", item)
			}
		}
	}
	if !foundRevisedUpcoming {
		t.Fatalf("earlier cutoff upcoming missing revised bill: %+v", beforeDueCorrection.Upcoming)
	}
	afterDueCorrection := report("2024-12-10")
	if got := findBill(afterDueCorrection); got.DueOn != "2024-12-20" || got.AmountMinor != 6000 {
		t.Fatalf("correction effective at cutoff: %+v", got)
	}
	for _, g := range afterDueCorrection.Upcoming {
		for _, item := range g.Items {
			if item.Kind == "supplier_bill" && item.SourceID == fmt.Sprint(revisedBill.ID) {
				t.Fatalf("revised bill due outside 7-day window: %+v", item)
			}
		}
	}
	windowEnd := report("2024-12-13")
	foundRevisedWindow := false
	for _, item := range upcomingGroup(windowEnd.Upcoming, "USD").Items {
		if item.Kind == "supplier_bill" && item.SourceID == fmt.Sprint(revisedBill.ID) && item.DueOn == "2024-12-20" && item.ScheduledMinor == 6000 {
			foundRevisedWindow = true
		}
	}
	if !foundRevisedWindow {
		t.Fatalf("revised bill due at inclusive window end missing: %+v", windowEnd.Upcoming)
	}
	if _, err = s.Obligations(ctx, actor, owner.WorkspaceID, "2024-02-30"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid cutoff: %v", err)
	}

	// Default cutoff uses the workspace time zone rather than UTC.
	utcDate := time.Now().UTC().Format("2006-01-02")
	zone, expected := "", ""
	for _, candidate := range []string{"Pacific/Kiritimati", "Pacific/Midway"} {
		location, e := time.LoadLocation(candidate)
		if e != nil {
			t.Fatal(e)
		}
		if local := time.Now().In(location).Format("2006-01-02"); local != utcDate {
			zone, expected = candidate, local
			break
		}
	}
	if zone == "" {
		t.Fatal("expected a time zone with a different local date from UTC")
	}
	if _, err = db.ExecContext(ctx, `UPDATE workspaces SET time_zone=$1 WHERE id=$2`, zone, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	today := report("")
	if today.Cutoff != expected {
		t.Fatalf("default cutoff = %s, want %s in %s", today.Cutoff, expected, zone)
	}
	parsed, err := time.Parse("2006-01-02", expected)
	if err != nil || today.UpcomingThrough != parsed.AddDate(0, 0, 7).Format("2006-01-02") {
		t.Fatalf("default upcoming through = %s (%v)", today.UpcomingThrough, err)
	}

	admin, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var member identity.MemberID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('obligations-limited@example.com','2020') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020') RETURNING id`, owner.WorkspaceID, user, identity.Member).Scan(&member); err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "obligations limited", Grants: []identity.RoleGrant{{Permission: "finance_accounts:read"}, {Permission: "currencies:read"}}}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, admin, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err = auth.ApplyWorkspaceRoleChange(ctx, admin, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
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
	if err = auth.SetMemberWorkspaceRoles(ctx, admin, member, []identity.WorkspaceRoleID{role}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	scoped := identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	restricted, err := s.Obligations(ctx, scoped, owner.WorkspaceID, "2024-11-30")
	if err != nil || restricted.Status != "restricted" || len(restricted.SupplierBills) != 0 || len(restricted.CardDebt) != 0 || len(restricted.Loans) != 0 || len(restricted.Upcoming) != 0 {
		t.Fatalf("restricted: %+v %v", restricted, err)
	}
	encoded, _ := json.Marshal(restricted)
	for _, forbidden := range []string{"3930", "3830", "Source supplier", "Source card", "Source lender", "10000"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("restricted report disclosed %s: %s", forbidden, encoded)
		}
	}
	var stranger identity.UserID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('obligations-stranger@example.com','2020') RETURNING id`).Scan(&stranger); err != nil {
		t.Fatal(err)
	}
	denied, err := s.Obligations(ctx, identity.Principal{UserID: stranger, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}, owner.WorkspaceID, "2024-11-30")
	if !errors.Is(err, identity.ErrForbidden) || len(denied.SupplierBills) != 0 {
		t.Fatalf("stranger: %+v %v", denied, err)
	}
	foreign, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.Authorize(ctx, owner.UserID, foreign, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	isolated, err := s.Obligations(ctx, other, foreign, "2024-11-30")
	if err != nil || isolated.Status != "available" || len(isolated.SupplierBills) != 0 || len(isolated.Upcoming) != 0 {
		t.Fatalf("workspace isolation: %+v %v", isolated, err)
	}

	if _, err = db.ExecContext(ctx, `INSERT INTO finance_payable_revisions(workspace_id,payable_id,revision,category_id,amount_minor,currency,effective_on,due_on,canceled,reason,created_by,created_at,correction_on) SELECT workspace_id,payable_id,2,category_id,amount_minor,currency,effective_on,due_on,canceled,'Legacy correction',created_by,created_at,NULL FROM finance_payable_revisions WHERE workspace_id=$1 AND payable_id=$2 AND revision=1`, owner.WorkspaceID, firstBill.ID); err != nil {
		t.Fatal(err)
	}
	unresolved, err := s.Obligations(ctx, actor, owner.WorkspaceID, "2024-11-30")
	if err != nil || unresolved.Status != "unresolved" || len(unresolved.SupplierBills) != 0 || len(unresolved.Upcoming) != 0 {
		t.Fatalf("unresolved: %+v %v", unresolved, err)
	}
}
