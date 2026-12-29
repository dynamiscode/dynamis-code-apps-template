package clients

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

type dispatchCall struct {
	recipient string
	subject   string
	body      string
	key       string
}

type dispatchProvider struct {
	mu       sync.Mutex
	calls    []dispatchCall
	seen     map[string]dispatchCall
	accepted map[string]bool
	send     func(dispatchCall) (appmail.ProviderReceipt, error)
	sequence int
}

func newDispatchProvider() *dispatchProvider {
	return &dispatchProvider{seen: map[string]dispatchCall{}, accepted: map[string]bool{}}
}

func (p *dispatchProvider) SecuritySenderFor(context.Context, identity.WorkspaceID) (appmail.Sender, error) {
	return p, nil
}

func (p *dispatchProvider) Send(ctx context.Context, recipient, subject, body string) error {
	_, err := p.SendIdempotentResult(ctx, recipient, subject, body, "")
	return err
}

func (p *dispatchProvider) SendIdempotentResult(_ context.Context, recipient, subject, body, key string) (appmail.ProviderReceipt, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	call := dispatchCall{recipient: recipient, subject: subject, body: body, key: key}
	p.calls = append(p.calls, call)
	if p.send != nil {
		if receipt, err := p.send(call); err != nil {
			return appmail.ProviderReceipt{}, err
		} else {
			if p.seen[key].key == "" {
				p.accepted[key] = true
			}
			p.seen[key] = call
			return receipt, nil
		}
	}
	if prior, ok := p.seen[key]; ok {
		if prior.recipient != recipient || prior.subject != subject || prior.body != body {
			return appmail.ProviderReceipt{}, appmail.ErrProviderRejected
		}
		return appmail.ProviderReceipt{MessageID: "msg-" + strconv.Itoa(p.sequence)}, nil
	}
	p.sequence++
	p.seen[key] = call
	p.accepted[key] = true
	return appmail.ProviderReceipt{MessageID: "msg-" + strconv.Itoa(p.sequence)}, nil
}

func (p *dispatchProvider) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.calls)
}

func (p *dispatchProvider) callSnapshot() []dispatchCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]dispatchCall(nil), p.calls...)
}

func (p *dispatchProvider) acceptedCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.accepted)
}

func (p *dispatchProvider) setSend(fn func(dispatchCall) (appmail.ProviderReceipt, error)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.send = fn
}

func testDispatchKeyring() secretbox.Keyring {
	return secretbox.New(map[int][]byte{2: bytes.Repeat([]byte{0x42}, 32)}, 2)
}

func configureTestDispatch(f fixture, provider *dispatchProvider, queue *jobs.Queue) {
	f.service.ConfigureEmailDispatch(provider, "https://app.example", testDispatchKeyring(), queue)
}

func approveOperationalEmailTest(t *testing.T, f fixture) {
	t.Helper()
	categories, err := json.Marshal(workspaceemail.RequiredOperationalCategories())
	if err != nil {
		t.Fatal(err)
	}
	now := formatTime(time.Now().UTC())
	_, err = f.db.ExecContext(f.ctx, database.Rebind(f.service.driver, `INSERT INTO workspace_email_operational_approvals (
		workspace_id, status, lawful_basis, policy_version, categories, revision,
		approved_by_user_id, approved_at, withdrawn_by_user_id, withdrawn_at, updated_at
	) VALUES (?, 'approved', 'Workspace approved operational lawful basis', ?, ?, 1, ?, ?, NULL, NULL, ?)
	ON CONFLICT (workspace_id) DO UPDATE SET
		status = 'approved', lawful_basis = excluded.lawful_basis, policy_version = excluded.policy_version,
		categories = excluded.categories, revision = workspace_email_operational_approvals.revision + 1,
		approved_by_user_id = excluded.approved_by_user_id, approved_at = excluded.approved_at,
		withdrawn_by_user_id = NULL, withdrawn_at = NULL, updated_at = excluded.updated_at`),
		f.workspaceID, workspaceemail.OperationalEmailPolicyVersion, string(categories), f.owner.UserID, now, now)
	if err != nil {
		t.Fatal(err)
	}
}

func registerTestDispatchTemplates(t *testing.T, service *Service) {
	t.Helper()
	render := func(_ context.Context, _ *sql.Tx, snapshot EmailDispatchSnapshot, _ EmailDispatch) (EmailDispatchContent, error) {
		return EmailDispatchContent{Subject: "Client message", Body: "Hello from the workspace."}, nil
	}
	if err := service.RegisterEmailDispatchTemplate("client-message", EmailDispatchTemplate{Purpose: EmailDispatchPurposeOperational, Render: render}); err != nil {
		t.Fatal(err)
	}
	if err := service.RegisterEmailDispatchTemplate("promotional-follow-up", EmailDispatchTemplate{Purpose: EmailDispatchPurposePromotional, Render: func(ctx context.Context, tx *sql.Tx, snapshot EmailDispatchSnapshot, dispatch EmailDispatch) (EmailDispatchContent, error) {
		return EmailDispatchContent{Subject: "A follow-up", Body: "Thank you for visiting."}, nil
	}}); err != nil {
		t.Fatal(err)
	}
}

func verifiedClient(t *testing.T, f fixture, email string, purposes ...string) Client {
	t.Helper()
	client, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Recipient", Email: email}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.AttestEmail(f.ctx, f.owner, f.workspaceID, client.ID, "checked identity"); err != nil {
		t.Fatal(err)
	}
	approveOperationalEmailTest(t, f)
	for _, purpose := range purposes {
		current, _, err := f.service.CurrentCommunicationPreferences(f.ctx, f.owner, f.workspaceID, client.ID)
		if err != nil {
			t.Fatal(err)
		}
		var version int64
		if event, ok := current[purpose]; ok {
			version = event.Version
		}
		if _, err := f.service.RecordCommunicationPreference(f.ctx, f.owner, f.workspaceID, client.ID, CommunicationPreferenceInput{
			Purpose: purpose, Channel: "email", Decision: "granted", Source: "Test", PolicyVersion: "v1",
			Wording: "Test consent", ExpectedVersion: version,
		}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	return client
}

func directDispatchRequest(f fixture, clientID ClientID, purpose, template, requestKey string, body string) EmailDispatchRequest {
	return EmailDispatchRequest{
		WorkspaceID: f.workspaceID, ClientID: clientID, Purpose: purpose, Template: template,
		SourceType: "test", SourceID: 1, SourceVersion: "v1", RequestKey: requestKey,
		Admit: func(context.Context, *sql.Tx, EmailDispatchSnapshot) (EmailDispatchContent, error) {
			return EmailDispatchContent{Subject: "Subject", Body: body}, nil
		},
	}
}

func TestEmailDispatchVerifiedConsentAndAuthoritySQLite(t *testing.T) {
	exerciseEmailDispatchEligibility(t, newFixture(t), config.SQLite)
}

func TestEmailDispatchVerifiedConsentAndAuthorityPostgres(t *testing.T) {
	exerciseEmailDispatchEligibility(t, newPostgresFixture(t), config.Postgres)
}

func exerciseEmailDispatchEligibility(t *testing.T, f fixture, _ config.DatabaseDriver) {
	t.Helper()
	provider := newDispatchProvider()
	configureTestDispatch(f, provider, nil)
	registerTestDispatchTemplates(t, f.service)
	ctx := f.ctx
	client, err := f.service.Create(ctx, f.owner, f.workspaceID, Input{DisplayName: "Recipient", Email: "recipient@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	record, err := f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "eligibility-1", "hello"))
	if err != nil || record.Status != EmailDispatchStatusSuppressed || record.LastError != "email-unverified" || provider.count() != 0 {
		t.Fatalf("unverified dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	if err := f.service.AttestEmail(ctx, f.owner, f.workspaceID, client.ID, "checked"); err != nil {
		t.Fatal(err)
	}
	approveOperationalEmailTest(t, f)
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "eligibility-2", "hello"))
	if err != nil || record.Status != EmailDispatchStatusAccepted || provider.count() != 1 || record.RecipientAddress != "recipient@example.com" {
		t.Fatalf("operational dispatch without client grant = %+v, %v, calls %d", record, err, provider.count())
	}
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposePromotional, "promotional-follow-up", "eligibility-3", "hello"))
	if err != nil || record.Status != EmailDispatchStatusSuppressed || record.LastError != "consent-missing" || provider.count() != 1 {
		t.Fatalf("unconsented promotional dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	if _, err := f.service.RecordCommunicationPreference(ctx, f.owner, f.workspaceID, client.ID, CommunicationPreferenceInput{Purpose: "promotional", Channel: "email", Decision: "granted", Source: "Test", PolicyVersion: "v1", Wording: "Promotional consent"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposePromotional, "promotional-follow-up", "eligibility-4", "hello"))
	if err != nil || record.Status != EmailDispatchStatusAccepted || provider.count() != 2 || record.RecipientAddress != "recipient@example.com" {
		t.Fatalf("eligible promotional dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	withdrawn := verifiedClient(t, f, "withdrawn@example.com")
	if _, err := f.service.RecordCommunicationPreference(ctx, f.owner, f.workspaceID, withdrawn.ID, CommunicationPreferenceInput{Purpose: "operational", Channel: "email", Decision: "withdrawn", Source: "Test", PolicyVersion: "v1", Wording: "Operational withdrawal", ExpectedVersion: 0}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, withdrawn.ID, EmailDispatchPurposeOperational, "client-message", "eligibility-5", "hello"))
	if err != nil || record.Status != EmailDispatchStatusSuppressed || record.LastError != "consent-withdrawn" || provider.count() != 2 {
		t.Fatalf("operational withdrawal dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	changed := "new@example.com"
	client, err = f.service.Update(ctx, f.owner, f.workspaceID, client.ID, client.Version, UpdateInput{Email: &changed}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "eligibility-6", "hello"))
	if err != nil || record.Status != EmailDispatchStatusSuppressed || record.LastError != "email-unverified" || provider.count() != 2 {
		t.Fatalf("changed address dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	deniedClient := verifiedClient(t, f, "denied@example.com")
	denied := directDispatchRequest(f, deniedClient.ID, EmailDispatchPurposeOperational, "client-message", "eligibility-7", "hello")
	denied.Admit = func(context.Context, *sql.Tx, EmailDispatchSnapshot) (EmailDispatchContent, error) {
		return EmailDispatchContent{}, identity.ErrForbidden
	}
	if _, err := f.service.DeliverClientEmail(ctx, denied); !errors.Is(err, identity.ErrForbidden) || provider.count() != 2 {
		t.Fatalf("unauthorized dispatch = %v, calls %d", err, provider.count())
	}
	other := newPostgresWorkspace(t, f)
	if _, err := f.service.ListEmailDispatches(ctx, other.owner, other.workspaceID, client.ID, 20, 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-workspace history = %v", err)
	}
	if _, err := f.service.DeliverClientEmail(ctx, EmailDispatchRequest{WorkspaceID: f.workspaceID, ClientID: client.ID, Purpose: EmailDispatchPurposeOperational, Template: "unknown", SourceType: "test", SourceID: 1, RequestKey: "unknown-template", Admit: denied.Admit}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown template = %v", err)
	}
}

func TestEmailDispatchOperationalBasisSQLite(t *testing.T) {
	exerciseEmailDispatchOperationalBasis(t, newFixture(t))
}

func TestEmailDispatchOperationalBasisPostgres(t *testing.T) {
	exerciseEmailDispatchOperationalBasis(t, newPostgresFixture(t))
}

func exerciseEmailDispatchOperationalBasis(t *testing.T, f fixture) {
	t.Helper()
	provider := newDispatchProvider()
	configureTestDispatch(f, provider, nil)
	registerTestDispatchTemplates(t, f.service)
	ctx := f.ctx
	client, err := f.service.Create(ctx, f.owner, f.workspaceID, Input{DisplayName: "Basis", Email: "basis@example.com"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.AttestEmail(ctx, f.owner, f.workspaceID, client.ID, "checked identity"); err != nil {
		t.Fatal(err)
	}
	compose, err := f.service.OutboundMessageComposeContext(ctx, f.owner, f.workspaceID, client.ID)
	if err != nil || len(compose.Purposes) != 2 || compose.Purposes[0].Eligible || compose.Purposes[0].Reason != workspaceemail.OperationalBasisReasonMissing ||
		compose.Purposes[1].Eligible || compose.Purposes[1].Reason != "consent-missing" {
		t.Fatalf("missing approval compose = %+v, %v", compose, err)
	}
	record, err := f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "basis-missing", "hello"))
	if err != nil || record.Status != EmailDispatchStatusSuppressed || record.LastError != workspaceemail.OperationalBasisReasonMissing || provider.count() != 0 {
		t.Fatalf("missing approval dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	// Receivable reminders use their own approved finance template and lawful basis.
	receivable, err := f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, EmailDispatchTemplateReceivableReminder, "receivable-basis", "hello"))
	if err != nil || receivable.Status != EmailDispatchStatusAccepted || provider.count() != 1 {
		t.Fatalf("receivable dispatch without workspace approval = %+v, %v, calls %d", receivable, err, provider.count())
	}
	approveOperationalEmailTest(t, f)
	compose, err = f.service.OutboundMessageComposeContext(ctx, f.owner, f.workspaceID, client.ID)
	if err != nil || len(compose.Purposes) != 2 || !compose.Purposes[0].Eligible || compose.Purposes[1].Eligible || compose.Purposes[1].Reason != "consent-missing" {
		t.Fatalf("approved compose = %+v, %v", compose, err)
	}
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "basis-approved", "hello"))
	if err != nil || record.Status != EmailDispatchStatusAccepted || provider.count() != 2 {
		t.Fatalf("approved dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.service.driver, `UPDATE workspace_email_operational_approvals SET status = 'withdrawn', withdrawn_by_user_id = ?, withdrawn_at = ?, updated_at = ? WHERE workspace_id = ?`), f.owner.UserID, formatTime(time.Now().UTC()), formatTime(time.Now().UTC()), f.workspaceID); err != nil {
		t.Fatal(err)
	}
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "basis-withdrawn", "hello"))
	if err != nil || record.Status != EmailDispatchStatusSuppressed || record.LastError != workspaceemail.OperationalBasisReasonWithdrawn || provider.count() != 2 {
		t.Fatalf("withdrawn approval dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	approveOperationalEmailTest(t, f)
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.service.driver, `UPDATE workspace_email_operational_approvals SET policy_version = 'changed-policy', updated_at = ? WHERE workspace_id = ?`), formatTime(time.Now().UTC()), f.workspaceID); err != nil {
		t.Fatal(err)
	}
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "basis-policy-changed", "hello"))
	if err != nil || record.Status != EmailDispatchStatusSuppressed || record.LastError != workspaceemail.OperationalBasisReasonChanged || provider.count() != 2 {
		t.Fatalf("changed policy dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	approveOperationalEmailTest(t, f)
	categories, err := json.Marshal([]string{"booking-reminder"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.service.driver, `UPDATE workspace_email_operational_approvals SET categories = ?, updated_at = ? WHERE workspace_id = ?`), string(categories), formatTime(time.Now().UTC()), f.workspaceID); err != nil {
		t.Fatal(err)
	}
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "basis-category-changed", "hello"))
	if err != nil || record.Status != EmailDispatchStatusSuppressed || record.LastError != workspaceemail.OperationalBasisReasonChanged || provider.count() != 2 {
		t.Fatalf("changed categories dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	approveOperationalEmailTest(t, f)
	if _, err := f.service.RecordCommunicationPreference(ctx, f.owner, f.workspaceID, client.ID, CommunicationPreferenceInput{
		Purpose: "operational", Channel: "email", Decision: "withdrawn", Source: "Test", PolicyVersion: "v1", Wording: "Operational withdrawal",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "basis-client-withdrawn", "hello"))
	if err != nil || record.Status != EmailDispatchStatusSuppressed || record.LastError != "consent-withdrawn" || provider.count() != 2 {
		t.Fatalf("client operational withdrawal dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
}

func TestEmailDispatchPromotionalWithdrawalAndReplaySQLite(t *testing.T) {
	exerciseEmailDispatchWithdrawal(t, newFixture(t))
}

func TestEmailDispatchPromotionalWithdrawalAndReplayPostgres(t *testing.T) {
	exerciseEmailDispatchWithdrawal(t, newPostgresFixture(t))
}

var withdrawalTokenPattern = regexp.MustCompile(`https://app\.example/unsubscribe#([A-Za-z0-9_-]{43})`)

func exerciseEmailDispatchWithdrawal(t *testing.T, f fixture) {
	t.Helper()
	provider := newDispatchProvider()
	queue := jobs.NewQueue(f.db, f.service.driver, nil)
	configureTestDispatch(f, provider, queue)
	registerTestDispatchTemplates(t, f.service)
	ctx := f.ctx
	client := verifiedClient(t, f, "promo@example.com", "promotional")
	record, err := f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposePromotional, "promotional-follow-up", "promo-1", "Thank you."))
	if err != nil || record.Status != EmailDispatchStatusAccepted || provider.count() != 1 {
		t.Fatalf("promotional dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	match := withdrawalTokenPattern.FindStringSubmatch(provider.callSnapshot()[0].body)
	if len(match) != 2 {
		t.Fatalf("promotional body has no fragment withdrawal link: %q", provider.callSnapshot()[0].body)
	}
	token := match[1]
	if err := f.service.WithdrawPromotionalPermission(ctx, token); err != nil {
		t.Fatal(err)
	}
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposePromotional, "promotional-follow-up", "promo-2", "Thank you."))
	if err != nil || record.Status != EmailDispatchStatusSuppressed || record.LastError != "consent-withdrawn" || provider.count() != 1 {
		t.Fatalf("post-withdrawal dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	if err := f.service.WithdrawPromotionalPermission(ctx, token); !errors.Is(err, ErrPromotionalWithdrawal) {
		t.Fatalf("withdrawal replay = %v", err)
	}
	// A queued promotional dispatch is suppressed by the committed withdrawal and
	// cannot be revived by a later grant.
	fresh := verifiedClient(t, f, "queued-promo@example.com", "promotional")
	queued, err := f.service.EnqueueEmailDispatch(ctx, f.owner, f.workspaceID, EmailDispatchInput{
		ClientID: fresh.ID, Purpose: EmailDispatchPurposePromotional, Template: "promotional-follow-up",
		SourceType: "test", SourceID: 1, SourceVersion: "v1", RequestKey: "queued-promo-1",
	})
	if err != nil || queued.Status != EmailDispatchStatusQueued {
		t.Fatalf("queued dispatch = %+v, %v", queued, err)
	}
	token2, err := f.service.IssuePromotionalWithdrawal(ctx, f.owner, f.workspaceID, fresh.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.WithdrawPromotionalPermission(ctx, token2); err != nil {
		t.Fatal(err)
	}
	rows, err := f.service.ListEmailDispatches(ctx, f.owner, f.workspaceID, fresh.ID, 20, 1)
	if err != nil || len(rows) != 1 || rows[0].Status != EmailDispatchStatusSuppressed || rows[0].LastError != "withdrawn" {
		t.Fatalf("suppressed queued dispatch = %+v, %v", rows, err)
	}
	if err := queue.Register(EmailDispatchJobKind, f.service.EmailDispatchHandler()); err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Process(ctx, 1); err != nil || provider.count() != 1 {
		t.Fatalf("suppressed queued job provider calls = %d, err %v", provider.count(), err)
	}
	current, _, err := f.service.CurrentCommunicationPreferences(ctx, f.owner, f.workspaceID, fresh.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.RecordCommunicationPreference(ctx, f.owner, f.workspaceID, fresh.ID, CommunicationPreferenceInput{
		Purpose: "promotional", Channel: "email", Decision: "granted", Source: "Test", PolicyVersion: "v1", Wording: "New consent", ExpectedVersion: current["promotional"].Version,
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	rows, err = f.service.ListEmailDispatches(ctx, f.owner, f.workspaceID, fresh.ID, 20, 1)
	if err != nil || len(rows) != 1 || rows[0].Status != EmailDispatchStatusSuppressed {
		t.Fatalf("regrant revived canceled dispatch: %+v, %v", rows, err)
	}
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, fresh.ID, EmailDispatchPurposePromotional, "promotional-follow-up", "queued-promo-2", "Future event."))
	if err != nil || record.Status != EmailDispatchStatusAccepted || provider.count() != 2 {
		t.Fatalf("new event after regrant = %+v, %v, calls %d", record, err, provider.count())
	}
}

func TestEmailDispatchWithdrawalDispatchRaceSQLite(t *testing.T) {
	exerciseDispatchWithdrawalRace(t, newFixture(t))
}

func TestEmailDispatchWithdrawalDispatchRacePostgres(t *testing.T) {
	exerciseDispatchWithdrawalRace(t, newPostgresFixture(t))
}

func exerciseDispatchWithdrawalRace(t *testing.T, f fixture) {
	t.Helper()
	provider := newDispatchProvider()
	configureTestDispatch(f, provider, nil)
	registerTestDispatchTemplates(t, f.service)
	ctx := f.ctx
	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	var clockMu sync.Mutex
	tick := 0
	f.service.now = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		tick++
		return base.Add(time.Duration(tick) * time.Millisecond)
	}
	for i := range 6 {
		client := verifiedClient(t, f, "race-"+time.Duration(i).String()+"@example.com", "promotional")
		token, err := f.service.IssuePromotionalWithdrawal(ctx, f.owner, f.workspaceID, client.ID)
		if err != nil {
			t.Fatal(err)
		}
		requestKey := "race-promo-" + time.Duration(i).String()
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		var withdrawalErr, dispatchErr error
		var dispatch EmailDispatch
		go func() {
			defer wg.Done()
			<-start
			withdrawalErr = f.service.WithdrawPromotionalPermission(ctx, token)
		}()
		go func() {
			defer wg.Done()
			<-start
			dispatch, dispatchErr = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposePromotional, "promotional-follow-up", requestKey, "Race body."))
		}()
		close(start)
		wg.Wait()
		if withdrawalErr != nil && !errors.Is(withdrawalErr, ErrPromotionalWithdrawal) {
			// A serialization conflict is retried by the boundary; do not hide it.
			t.Fatalf("withdrawal race %d = %v", i, withdrawalErr)
		}
		if dispatchErr != nil {
			t.Fatalf("dispatch race %d = %v", i, dispatchErr)
		}
		if dispatch.Status != EmailDispatchStatusAccepted && dispatch.Status != EmailDispatchStatusSuppressed {
			t.Fatalf("dispatch race %d status = %+v", i, dispatch)
		}
		if dispatch.Status == EmailDispatchStatusAccepted {
			if withdrawalErr == nil {
				var created string
				if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `SELECT created_at FROM client_communication_preference_events WHERE workspace_id = ? AND client_id = ? AND purpose = 'promotional' AND decision = 'withdrawn' ORDER BY id DESC LIMIT 1`), f.workspaceID, client.ID).Scan(&created); err != nil {
					t.Fatal(err)
				}
				var first string
				if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `SELECT first_attempt_at FROM client_email_dispatches WHERE workspace_id = ? AND request_key = ?`), f.workspaceID, requestKey).Scan(&first); err != nil {
					t.Fatal(err)
				}
				if first > created {
					t.Fatalf("dispatch started after withdrawal committed: first=%s withdrawn=%s", first, created)
				}
			}
		} else if dispatch.LastError != "consent-withdrawn" && dispatch.LastError != "withdrawn" {
			t.Fatalf("suppressed race %d reason = %q", i, dispatch.LastError)
		}
	}
	if provider.count() != provider.acceptedCount() {
		t.Fatal("provider accepted an inconsistent number of race requests")
	}
}

func TestEmailDispatchOutcomesRetriesAndReconciliationSQLite(t *testing.T) {
	exerciseEmailDispatchOutcomes(t, newFixture(t))
}

func TestEmailDispatchOutcomesRetriesAndReconciliationPostgres(t *testing.T) {
	exerciseEmailDispatchOutcomes(t, newPostgresFixture(t))
}

func exerciseEmailDispatchOutcomes(t *testing.T, f fixture) {
	t.Helper()
	provider := newDispatchProvider()
	configureTestDispatch(f, provider, nil)
	registerTestDispatchTemplates(t, f.service)
	ctx := f.ctx
	client := verifiedClient(t, f, "outcome@example.com")
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	f.service.now = func() time.Time { return now }

	rejected := true
	provider.setSend(func(call dispatchCall) (appmail.ProviderReceipt, error) {
		if rejected {
			return appmail.ProviderReceipt{}, appmail.ErrProviderRejected
		}
		if call.key == "" {
			return appmail.ProviderReceipt{}, appmail.ErrProviderRejected
		}
		return appmail.ProviderReceipt{MessageID: "accepted-1"}, nil
	})
	record, err := f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "outcome-1", "Hello."))
	if err == nil || !errors.Is(err, ErrEmailDispatchDelivery) || record.Status != EmailDispatchStatusFailed || provider.count() != 1 {
		t.Fatalf("rejected dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	rejected = false
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "outcome-1", "Hello."))
	if err != nil || record.Status != EmailDispatchStatusAccepted || record.ProviderMessageID != "accepted-1" || provider.count() != 2 {
		t.Fatalf("retry accepted dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	calls := provider.callSnapshot()
	if calls[0].key == "" || calls[0].key != calls[1].key {
		t.Fatalf("idempotency keys changed across retry: %q %q", calls[0].key, calls[1].key)
	}
	again, err := f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "outcome-1", "Hello."))
	if err != nil || again.Status != EmailDispatchStatusAccepted || provider.count() != 2 {
		t.Fatalf("duplicate accepted dispatch = %+v, %v, calls %d", again, err, provider.count())
	}
	var dispatchID int64
	err = f.service.queryRow(ctx, f.db, `SELECT id FROM client_email_dispatches WHERE workspace_id = ? AND request_key = ?`, f.workspaceID, "outcome-1").Scan(&dispatchID)
	if err != nil {
		t.Fatal(err)
	}
	stale := emailDispatchRecord{IDInt: dispatchID, WorkspaceID: f.workspaceID}
	stale.Status = EmailDispatchStatusDispatching
	updated, err := f.service.recordEmailDispatchOutcome(ctx, stale, EmailDispatchStatusFailed, "stale-receipt", "stale-rejection", "")
	if err != nil || updated.Status != EmailDispatchStatusAccepted || updated.ProviderMessageID != "accepted-1" || updated.LastError != "" {
		t.Fatalf("stale outcome = %+v, %v", updated, err)
	}
	var outcomes int
	err = f.service.queryRow(ctx, f.db, `SELECT COUNT(*) FROM client_email_dispatch_events WHERE dispatch_id = ? AND kind = 'outcome'`, dispatchID).Scan(&outcomes)
	if err != nil || outcomes != 2 {
		t.Fatalf("outcome events = %d, want 2; err = %v", outcomes, err)
	}

	provider.setSend(func(dispatchCall) (appmail.ProviderReceipt, error) {
		return appmail.ProviderReceipt{}, appmail.ErrProviderUnknown
	})
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "outcome-2", "Hello two."))
	if err == nil || !errors.Is(err, ErrEmailDispatchDelivery) || record.Status != EmailDispatchStatusUnknown || provider.count() != 3 {
		t.Fatalf("unknown dispatch = %+v, %v, calls %d", record, err, provider.count())
	}
	provider.setSend(nil)
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "outcome-2", "Hello two."))
	if err != nil || record.Status != EmailDispatchStatusAccepted || provider.count() != 4 || provider.acceptedCount() != 2 {
		t.Fatalf("unknown retry = %+v, %v, calls %d", record, err, provider.count())
	}
	unknownCalls := provider.callSnapshot()[2:4]
	if unknownCalls[0].key == "" || unknownCalls[0].key != unknownCalls[1].key {
		t.Fatalf("unknown retry changed idempotency key: %q %q", unknownCalls[0].key, unknownCalls[1].key)
	}

	provider.setSend(func(dispatchCall) (appmail.ProviderReceipt, error) {
		return appmail.ProviderReceipt{}, appmail.ErrProviderUnknown
	})
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "outcome-3", "Hello three."))
	if err == nil || record.Status != EmailDispatchStatusUnknown {
		t.Fatalf("ambiguous dispatch = %+v, %v", record, err)
	}
	provider.setSend(nil)
	now = now.Add(24*time.Hour + time.Second)
	before := provider.count()
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "outcome-3", "Hello three."))
	if err != nil || record.Status != EmailDispatchStatusReconciliation || record.LastError != "retry-window-expired" || provider.count() != before {
		t.Fatalf("expired ambiguous retry = %+v, %v, calls %d", record, err, before)
	}

	now = now.Add(time.Hour)
	provider.setSend(func(dispatchCall) (appmail.ProviderReceipt, error) {
		return appmail.ProviderReceipt{}, appmail.ErrProviderRejected
	})
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "outcome-4", "Hello four."))
	if err == nil || record.Status != EmailDispatchStatusFailed {
		t.Fatalf("changed-request seed = %+v, %v", record, err)
	}
	provider.setSend(nil)
	before = provider.count()
	changed := directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "outcome-4", "Different body.")
	record, err = f.service.DeliverClientEmail(ctx, changed)
	if err != nil || record.Status != EmailDispatchStatusReconciliation || record.LastError != "request-changed" || provider.count() != before {
		t.Fatalf("changed request retry = %+v, %v, calls %d", record, err, before)
	}

	// Provider acceptance followed by an outcome-storage failure leaves the
	// request dispatching; a retry reuses the same key and is deduplicated.
	provider.setSend(nil)
	before = provider.count()
	acceptedBefore := provider.acceptedCount()
	trigger := `CREATE TRIGGER fail_dispatch_outcome BEFORE UPDATE ON client_email_dispatches FOR EACH ROW WHEN NEW.status = 'accepted' BEGIN SELECT RAISE(ABORT, 'outcome write failed'); END`
	if f.service.driver == config.SQLite {
		if _, err := f.db.ExecContext(ctx, trigger); err != nil {
			t.Fatal(err)
		}
	} else {
		if _, err := f.db.ExecContext(ctx, `CREATE OR REPLACE FUNCTION fail_dispatch_outcome() RETURNS trigger AS $$ BEGIN IF NEW.status = 'accepted' THEN RAISE EXCEPTION 'outcome write failed'; END IF; RETURN NEW; END; $$ LANGUAGE plpgsql`); err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.ExecContext(ctx, `CREATE TRIGGER fail_dispatch_outcome BEFORE UPDATE ON client_email_dispatches FOR EACH ROW EXECUTE FUNCTION fail_dispatch_outcome()`); err != nil {
			t.Fatal(err)
		}
	}
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "outcome-5", "Hello five."))
	if err == nil || !errors.Is(err, ErrEmailDispatchDelivery) || record.Status != EmailDispatchStatusDispatching || provider.count() != before+1 {
		t.Fatalf("outcome storage failure = %+v, %v, calls %d", record, err, provider.count())
	}
	dropTrigger := `DROP TRIGGER fail_dispatch_outcome`
	if f.service.driver == config.Postgres {
		dropTrigger = `DROP TRIGGER fail_dispatch_outcome ON client_email_dispatches`
	}
	if _, err := f.db.ExecContext(ctx, dropTrigger); err != nil {
		t.Fatal(err)
	}
	record, err = f.service.DeliverClientEmail(ctx, directDispatchRequest(f, client.ID, EmailDispatchPurposeOperational, "client-message", "outcome-5", "Hello five."))
	if err != nil || record.Status != EmailDispatchStatusAccepted || provider.count() != before+2 || provider.acceptedCount() != acceptedBefore+1 {
		t.Fatalf("outcome recovery = %+v, %v, calls %d accepted %d", record, err, provider.count(), provider.acceptedCount())
	}
	keys := provider.callSnapshot()
	if keys[before].key != keys[before+1].key {
		t.Fatalf("recovery changed idempotency key: %q %q", keys[before].key, keys[before+1].key)
	}
}

func TestEmailDispatchQueuedDuplicateExportAndDeliveryEvidenceSQLite(t *testing.T) {
	f := newFixture(t)
	provider := newDispatchProvider()
	queue := jobs.NewQueue(f.db, config.SQLite, nil)
	configureTestDispatch(f, provider, queue)
	registerTestDispatchTemplates(t, f.service)
	ctx := f.ctx
	client := verifiedClient(t, f, "queued@example.com")
	input := EmailDispatchInput{ClientID: client.ID, Purpose: EmailDispatchPurposeOperational, Template: "client-message", SourceType: "test", SourceID: 1, SourceVersion: "v1", RequestKey: "queue-1"}
	first, err := f.service.EnqueueEmailDispatch(ctx, f.owner, f.workspaceID, input)
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.service.EnqueueEmailDispatch(ctx, f.owner, f.workspaceID, input)
	if err != nil || second.ID != first.ID {
		t.Fatalf("duplicate enqueue = %+v, %+v, %v", first, second, err)
	}
	conflict := input
	conflict.SourceID = 2
	if _, err := f.service.EnqueueEmailDispatch(ctx, f.owner, f.workspaceID, conflict); !errors.Is(err, ErrEmailDispatchConflict) {
		t.Fatalf("conflicting duplicate = %v", err)
	}
	if _, err := f.service.EnqueueEmailDispatch(ctx, f.viewer, f.workspaceID, input); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("viewer enqueue = %v", err)
	}
	var jobsCount int
	if err := f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM background_jobs WHERE workspace_id = ? AND kind = ?`, f.workspaceID, EmailDispatchJobKind).Scan(&jobsCount); err != nil || jobsCount != 1 {
		t.Fatalf("dispatch jobs = %d, %v", jobsCount, err)
	}
	if err := queue.Register(EmailDispatchJobKind, f.service.EmailDispatchHandler()); err != nil {
		t.Fatal(err)
	}
	if n, err := queue.Process(ctx, 1); err != nil || n != 1 || provider.count() != 1 {
		t.Fatalf("queued process = %d, %v, calls %d", n, err, provider.count())
	}
	rows, err := f.service.ListEmailDispatches(ctx, f.owner, f.workspaceID, client.ID, 20, 1)
	if err != nil || len(rows) != 1 || rows[0].Status != EmailDispatchStatusAccepted || rows[0].ProviderMessageID == "" {
		t.Fatalf("dispatch history = %+v, %v", rows, err)
	}
	if err := f.service.RecordEmailDispatchDelivery(ctx, f.workspaceID, rows[0].ProviderMessageID, "evt-1", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := f.service.RecordEmailDispatchDelivery(ctx, f.workspaceID, rows[0].ProviderMessageID, "evt-1", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	rows, err = f.service.ListEmailDispatches(ctx, f.owner, f.workspaceID, client.ID, 20, 1)
	if err != nil || rows[0].Status != EmailDispatchStatusDelivered {
		t.Fatalf("delivered evidence = %+v, %v", rows, err)
	}
	var events int
	if err := f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM client_email_dispatch_events WHERE workspace_id = ? AND provider_event_id = 'evt-1'`, f.workspaceID).Scan(&events); err != nil || events != 1 {
		t.Fatalf("provider event dedupe = %d, %v", events, err)
	}
	exporter := portability.NewService(f.db, config.SQLite, f.auth, 1000, 4<<20, f.service)
	exported, err := exporter.Export(ctx, f.owner, f.workspaceID, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var payload portability.Export
	if err := json.Unmarshal(exported, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.EmailDispatches) != 1 || payload.EmailDispatches[0].Status != EmailDispatchStatusDelivered {
		t.Fatalf("export dispatches = %+v", payload.EmailDispatches)
	}
	if strings.Contains(string(exported), "client-email/") || strings.Contains(string(exported), "requesterToken") || strings.Contains(string(exported), "request_hash") {
		t.Fatal("export leaked internal dispatch credentials or hashes")
	}
}

func newPostgresWorkspace(t *testing.T, f fixture) fixture {
	t.Helper()
	ctx := context.Background()
	now := formatTime(time.Now().UTC())
	suffix := time.Now().UTC().Format("20060102150405.000000000")
	var ownerID identity.UserID
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`), "dispatch-owner-"+suffix+"@example.com", now).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	var workspaceID identity.WorkspaceID
	if err := f.db.QueryRowContext(ctx, database.Rebind(f.service.driver, `INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`), "Dispatch isolated", now).Scan(&workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, database.Rebind(f.service.driver, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`), workspaceID, ownerID, now); err != nil {
		t.Fatal(err)
	}
	owner, err := f.auth.Authorize(ctx, ownerID, workspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{ctx: ctx, db: f.db, auth: f.auth, service: NewService(f.db, f.service.driver, f.auth, 50), owner: owner, workspaceID: workspaceID}
}
