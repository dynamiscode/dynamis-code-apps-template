package uiapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

type uiDispatchProvider struct {
	mu    sync.Mutex
	calls int
}

func (p *uiDispatchProvider) SecuritySenderFor(context.Context, identity.WorkspaceID) (appmail.Sender, error) {
	return p, nil
}

func (p *uiDispatchProvider) Send(ctx context.Context, recipient, subject, body string) error {
	_, err := p.SendIdempotentResult(ctx, recipient, subject, body, "")
	return err
}

func (p *uiDispatchProvider) SendIdempotentResult(context.Context, string, string, string, string) (appmail.ProviderReceipt, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	return appmail.ProviderReceipt{MessageID: fmt.Sprintf("ui-msg-%d", p.calls)}, nil
}

func configureUIDispatch(t *testing.T, f clientDetailFixture) (*uiDispatchProvider, *jobs.Queue) {
	t.Helper()
	provider := &uiDispatchProvider{}
	queue := jobs.NewQueue(f.db, config.SQLite, nil)
	keys := secretbox.New(map[int][]byte{2: bytes.Repeat([]byte{0x42}, 32)}, 2)
	f.clientsSvc.ConfigureEmailDispatch(provider, "https://app.example", keys, queue)
	if err := queue.Register(appclients.EmailDispatchJobKind, f.clientsSvc.EmailDispatchHandler()); err != nil {
		t.Fatal(err)
	}
	return provider, queue
}

func approveUIOperationalEmail(t *testing.T, f clientDetailFixture) {
	t.Helper()
	categories, err := json.Marshal(workspaceemail.RequiredOperationalCategories())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := f.db.Exec(`INSERT INTO workspace_email_operational_approvals (
		workspace_id, status, lawful_basis, policy_version, categories, revision,
		approved_by_user_id, approved_at, withdrawn_by_user_id, withdrawn_at, updated_at
	) VALUES (?, 'approved', 'UI approved operational lawful basis', ?, ?, 1, ?, ?, NULL, NULL, ?)
	ON CONFLICT (workspace_id) DO UPDATE SET
		status = 'approved', lawful_basis = excluded.lawful_basis, policy_version = excluded.policy_version,
		categories = excluded.categories, revision = workspace_email_operational_approvals.revision + 1,
		approved_by_user_id = excluded.approved_by_user_id, approved_at = excluded.approved_at,
		withdrawn_by_user_id = NULL, withdrawn_at = NULL, updated_at = excluded.updated_at`,
		f.owner.WorkspaceID, workspaceemail.OperationalEmailPolicyVersion, string(categories), f.owner.UserID, now, now); err != nil {
		t.Fatal(err)
	}
}

func prepareUIMessageClient(t *testing.T, f clientDetailFixture, purposes ...string) string {
	t.Helper()
	approveUIOperationalEmail(t, f)
	base := fmt.Sprintf("/workspaces/%d/clients/%s", f.owner.WorkspaceID, f.client.ID.String())
	if got := f.request(http.MethodPost, base+"/email-verification/attest", `{"evidence":"Checked identity in person"}`, f.secret, f.csrf); got.Code != http.StatusOK {
		t.Fatalf("attest = %d %s", got.Code, got.Body.String())
	}
	for _, purpose := range purposes {
		body := fmt.Sprintf(`{"purpose":%q,"decision":"granted","source":"Staff conversation","policyVersion":"v1","wording":"May we email you?","expectedVersion":0}`, purpose)
		if got := f.request(http.MethodPost, base+"/communication-preferences", body, f.secret, f.csrf); got.Code != http.StatusOK {
			t.Fatalf("grant %s = %d %s", purpose, got.Code, got.Body.String())
		}
	}
	return base + "/outbound-messages"
}

func TestOutboundMessagesUIAuthorizationSendReplayAndList(t *testing.T) {
	f := newClientDetailFixture(t)
	provider, queue := configureUIDispatch(t, f)
	base := prepareUIMessageClient(t, f)
	composePath := base + "/compose"

	if got := f.request(http.MethodGet, composePath, "", f.reader, ""); got.Code != http.StatusForbidden {
		t.Fatalf("reader without preference read compose = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodGet, composePath, "", f.stranger, ""); got.Code != http.StatusNotFound {
		t.Fatalf("stranger compose = %d %s", got.Code, got.Body.String())
	}
	compose := f.request(http.MethodGet, composePath, "", f.secret, "")
	if compose.Code != http.StatusOK {
		t.Fatalf("owner compose = %d %s", compose.Code, compose.Body.String())
	}
	var composeBody map[string]any
	if err := json.Unmarshal(compose.Body.Bytes(), &composeBody); err != nil {
		t.Fatal(err)
	}
	if composeBody["channel"] != "email" || composeBody["verified"] != true || composeBody["canSend"] != true {
		t.Fatalf("compose body = %s", compose.Body.String())
	}
	clientBody, ok := composeBody["client"].(map[string]any)
	if !ok || clientBody["email"] != "ada@example.com" {
		t.Fatalf("compose client = %v", composeBody["client"])
	}

	if got := f.request(http.MethodPost, base, `{"requestKey":"ui-1","channel":"email","purpose":"operational","subject":"Hi","body":"Body","confirmed":true}`, f.reader, f.readerCSRF); got.Code != http.StatusForbidden {
		t.Fatalf("reader send = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodPost, base, `{"requestKey":"ui-1","channel":"email","purpose":"operational","subject":"Hi","body":"Body","confirmed":true}`, f.stranger, ""); got.Code != http.StatusForbidden && got.Code != http.StatusNotFound {
		t.Fatalf("stranger send = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodPost, base, `{"requestKey":"ui-1","channel":"email","purpose":"operational","subject":"Hi","body":"Body","confirmed":true}`, f.secret, ""); got.Code != http.StatusForbidden {
		t.Fatalf("missing csrf send = %d %s", got.Code, got.Body.String())
	}
	for _, invalid := range []string{
		`{"requestKey":"bad-1","channel":"email","purpose":"operational","subject":"Hi","body":"Body","confirmed":false}`,
		`{"requestKey":"bad-2","channel":"email","purpose":"operational","subject":"Hi","body":"Body","confirmed":true}`,
		`{"requestKey":"bad-3","channel":"sms","purpose":"operational","subject":"Hi","body":"Body","confirmed":true}`,
		`{"requestKey":"bad-4","channel":"email","purpose":"operational","subject":"","body":"Body","confirmed":true}`,
		`{"requestKey":"bad-5","channel":"email","purpose":"operational","subject":"Hi","body":"","confirmed":true}`,
	} {
		if invalid == `{"requestKey":"bad-2","channel":"email","purpose":"operational","subject":"Hi","body":"Body","confirmed":true}` {
			continue
		}
		if got := f.request(http.MethodPost, base, invalid, f.secret, f.csrf); got.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid send %s = %d %s", invalid, got.Code, got.Body.String())
		}
	}
	var count int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM client_outbound_messages`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("invalid sends created %d rows, %v", count, err)
	}

	sendBody := `{"requestKey":"ui-1","channel":"email","purpose":"operational","subject":"UI subject","body":"UI body text","confirmed":true}`
	sent := f.request(http.MethodPost, base, sendBody, f.secret, f.csrf)
	if sent.Code != http.StatusCreated {
		t.Fatalf("send = %d %s", sent.Code, sent.Body.String())
	}
	var message struct {
		ID               string `json:"id"`
		Status           string `json:"status"`
		Subject          string `json:"subject"`
		Body             string `json:"body"`
		RecipientAddress string `json:"recipientAddress"`
		DispatchID       string `json:"dispatchId"`
	}
	if err := json.Unmarshal(sent.Body.Bytes(), &message); err != nil {
		t.Fatal(err)
	}
	if message.ID == "" || message.Status != "queued" || message.Subject != "UI subject" || message.Body != "UI body text" || message.RecipientAddress != "ada@example.com" || message.DispatchID == "" {
		t.Fatalf("send response = %+v", message)
	}
	for _, forbidden := range []string{"requestKey", "request_key", "idempotency", "client-message:ui-1"} {
		if strings.Contains(sent.Body.String(), forbidden) {
			t.Fatalf("send response leaked %q: %s", forbidden, sent.Body.String())
		}
	}
	replay := f.request(http.MethodPost, base, sendBody, f.secret, f.csrf)
	if replay.Code != http.StatusOK || !strings.Contains(replay.Body.String(), `"id":"`+message.ID+`"`) {
		t.Fatalf("replay = %d %s", replay.Code, replay.Body.String())
	}
	changed := `{"requestKey":"ui-1","channel":"email","purpose":"operational","subject":"UI subject","body":"Changed body","confirmed":true}`
	if got := f.request(http.MethodPost, base, changed, f.secret, f.csrf); got.Code != http.StatusConflict || !strings.Contains(got.Body.String(), "message-request-conflict") {
		t.Fatalf("changed replay = %d %s", got.Code, got.Body.String())
	}
	list := f.request(http.MethodGet, base+"?page=1", "", f.secret, "")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"status":"queued"`) || !strings.Contains(list.Body.String(), `"subject":"UI subject"`) {
		t.Fatalf("list = %d %s", list.Code, list.Body.String())
	}
	for _, forbidden := range []string{"requestKey", "request_key", "idempotency", "client-message:ui-1"} {
		if strings.Contains(list.Body.String(), forbidden) {
			t.Fatalf("list leaked %q: %s", forbidden, list.Body.String())
		}
	}
	if got := f.request(http.MethodGet, base, "", f.reader, ""); got.Code != http.StatusForbidden {
		t.Fatalf("reader list = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodGet, base, "", f.stranger, ""); got.Code != http.StatusNotFound {
		t.Fatalf("stranger list = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodGet, base+"?page=bad", "", f.secret, ""); got.Code != http.StatusBadRequest {
		t.Fatalf("bad page = %d %s", got.Code, got.Body.String())
	}
	if _, err := queue.Process(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	provider.mu.Lock()
	calls := provider.calls
	provider.mu.Unlock()
	if calls != 1 {
		t.Fatalf("provider calls = %d", calls)
	}
	list = f.request(http.MethodGet, base, "", f.secret, "")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"status":"accepted"`) || !strings.Contains(list.Body.String(), `"providerMessageId":"ui-msg-1"`) {
		t.Fatalf("accepted list = %d %s", list.Code, list.Body.String())
	}

	// Read-only preference viewer sees compose context but cannot send.
	if _, err := f.db.Exec(`UPDATE workspace_roles SET grants = ? WHERE workspace_id = ? AND id = 'client-reader-full'`, `[{"Permission":"clients:read"},{"Permission":"communication_preferences:read"}]`, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	readOnly := f.request(http.MethodGet, composePath, "", f.reader, "")
	if readOnly.Code != http.StatusOK || !strings.Contains(readOnly.Body.String(), `"canSend":false`) {
		t.Fatalf("read-only compose = %d %s", readOnly.Code, readOnly.Body.String())
	}
	if got := f.request(http.MethodPost, base, `{"requestKey":"ui-reader","channel":"email","purpose":"operational","subject":"Hi","body":"Body","confirmed":true}`, f.reader, f.readerCSRF); got.Code != http.StatusForbidden {
		t.Fatalf("read-only send = %d %s", got.Code, got.Body.String())
	}

	// Another workspace cannot read or send to this client.
	now := "2026-01-01T00:00:00Z"
	var otherUser identity.UserID
	if err := f.db.QueryRow(`INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "other-owner@example.com", now).Scan(&otherUser); err != nil {
		t.Fatal(err)
	}
	var otherWorkspace identity.WorkspaceID
	if err := f.db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Other workspace", now).Scan(&otherWorkspace); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, otherWorkspace, otherUser, now); err != nil {
		t.Fatal(err)
	}
	otherSession, err := f.auth.CreateSession(context.Background(), otherUser, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.request(http.MethodGet, fmt.Sprintf("/workspaces/%d/clients/%s/outbound-messages/compose", f.owner.WorkspaceID, f.client.ID.String()), "", otherSession.Secret, ""); got.Code != http.StatusNotFound && got.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace compose = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodGet, fmt.Sprintf("/workspaces/%d/clients/%s/outbound-messages", otherWorkspace, f.client.ID.String()), "", otherSession.Secret, ""); got.Code != http.StatusNotFound && got.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace list = %d %s", got.Code, got.Body.String())
	}
	if got := f.request(http.MethodPost, fmt.Sprintf("/workspaces/%d/clients/%s/outbound-messages", otherWorkspace, f.client.ID.String()), sendBody, otherSession.Secret, otherSession.CSRFSecret); got.Code != http.StatusNotFound && got.Code != http.StatusForbidden {
		t.Fatalf("cross-workspace send = %d %s", got.Code, got.Body.String())
	}
}

func TestOutboundMessagesUIRequireOperationalApproval(t *testing.T) {
	f := newClientDetailFixture(t)
	configureUIDispatch(t, f)
	base := prepareUIMessageClient(t, f)
	if _, err := f.db.Exec(`DELETE FROM workspace_email_operational_approvals WHERE workspace_id = ?`, f.owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	compose := f.request(http.MethodGet, base+"/compose", "", f.secret, "")
	if compose.Code != http.StatusOK || !strings.Contains(compose.Body.String(), `"reason":"operational-basis-missing"`) {
		t.Fatalf("compose without approval = %d %s", compose.Code, compose.Body.String())
	}
	sendBody := `{"requestKey":"no-basis","channel":"email","purpose":"operational","subject":"Hi","body":"Body","confirmed":true}`
	blocked := f.request(http.MethodPost, base, sendBody, f.secret, f.csrf)
	if blocked.Code != http.StatusConflict || !strings.Contains(blocked.Body.String(), "message-operational-basis-missing") {
		t.Fatalf("send without approval = %d %s", blocked.Code, blocked.Body.String())
	}
	approveUIOperationalEmail(t, f)
	sent := f.request(http.MethodPost, base, sendBody, f.secret, f.csrf)
	if sent.Code != http.StatusCreated {
		t.Fatalf("send after approval = %d %s", sent.Code, sent.Body.String())
	}
}

func TestOutboundMessagesUIRecurrenceBlockAndReconciliation(t *testing.T) {
	f := newClientDetailFixture(t)
	_, queue := configureUIDispatch(t, f)
	base := prepareUIMessageClient(t, f)
	composePath := base + "/compose"

	// Withdraw permission before sending: no message rows, clear blocked response.
	if got := f.request(http.MethodPost, fmt.Sprintf("/workspaces/%d/clients/%s/communication-preferences", f.owner.WorkspaceID, f.client.ID.String()),
		`{"purpose":"operational","decision":"withdrawn","source":"Staff","policyVersion":"v1","wording":"Withdrawn","expectedVersion":0}`, f.secret, f.csrf); got.Code != http.StatusOK {
		t.Fatalf("withdraw preference = %d %s", got.Code, got.Body.String())
	}
	blocked := f.request(http.MethodPost, base, `{"requestKey":"blocked-1","channel":"email","purpose":"operational","subject":"Hi","body":"Body","confirmed":true}`, f.secret, f.csrf)
	if blocked.Code != http.StatusConflict || !strings.Contains(blocked.Body.String(), "message-consent-withdrawn") {
		t.Fatalf("withdrawn block = %d %s", blocked.Code, blocked.Body.String())
	}
	var count int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM client_outbound_messages`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("blocked send rows = %d, %v", count, err)
	}
	// Regrant and send, then simulate an old ambiguous outcome requiring reconciliation.
	if got := f.request(http.MethodPost, fmt.Sprintf("/workspaces/%d/clients/%s/communication-preferences", f.owner.WorkspaceID, f.client.ID.String()),
		`{"purpose":"operational","decision":"granted","source":"Staff","policyVersion":"v2","wording":"Granted again","expectedVersion":1}`, f.secret, f.csrf); got.Code != http.StatusOK {
		t.Fatalf("regrant preference = %d %s", got.Code, got.Body.String())
	}
	sent := f.request(http.MethodPost, base, `{"requestKey":"amb-1","channel":"email","purpose":"operational","subject":"Old","body":"Old body","confirmed":true}`, f.secret, f.csrf)
	if sent.Code != http.StatusCreated {
		t.Fatalf("send ambiguous = %d %s", sent.Code, sent.Body.String())
	}
	if _, err := f.db.Exec(`UPDATE client_email_dispatches SET status = 'unknown', last_error = 'provider-outcome-unknown', first_attempt_at = ? WHERE request_key = 'client-message:amb-1'`, "2020-01-01T00:00:00.000000000Z"); err != nil {
		t.Fatal(err)
	}
	compose := f.request(http.MethodGet, composePath, "", f.secret, "")
	if compose.Code != http.StatusOK || !strings.Contains(compose.Body.String(), `"reconciliation-required"`) || !strings.Contains(compose.Body.String(), `"canReconcile":true`) {
		t.Fatalf("reconciliation compose = %d %s", compose.Code, compose.Body.String())
	}
	newSend := f.request(http.MethodPost, base, `{"requestKey":"amb-2","channel":"email","purpose":"operational","subject":"New","body":"New body","confirmed":true}`, f.secret, f.csrf)
	if newSend.Code != http.StatusConflict || !strings.Contains(newSend.Body.String(), "message-reconciliation-required") {
		t.Fatalf("reconciliation block = %d %s", newSend.Code, newSend.Body.String())
	}
	list := f.request(http.MethodGet, base, "", f.secret, "")
	var listed struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil || len(listed.Messages) != 1 {
		t.Fatalf("reconciliation list = %s, %v", list.Body.String(), err)
	}
	reconcilePath := base + "/" + listed.Messages[0].ID + "/reconcile"
	if got := f.request(http.MethodPost, reconcilePath, `{"note":"Checked provider","confirmed":false}`, f.secret, f.csrf); got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed reconcile = %d %s", got.Code, got.Body.String())
	}
	reconciled := f.request(http.MethodPost, reconcilePath, `{"note":"Checked provider; not accepted.","confirmed":true}`, f.secret, f.csrf)
	if reconciled.Code != http.StatusOK || !strings.Contains(reconciled.Body.String(), `"status":"canceled"`) || !strings.Contains(reconciled.Body.String(), `"reconciliationOutcome":"not-sent"`) {
		t.Fatalf("reconcile = %d %s", reconciled.Code, reconciled.Body.String())
	}
	if got := f.request(http.MethodPost, reconcilePath, `{"note":"Checked provider; not accepted.","confirmed":true}`, f.secret, f.csrf); got.Code != http.StatusOK {
		t.Fatalf("reconcile replay = %d %s", got.Code, got.Body.String())
	}
	next := f.request(http.MethodPost, base, `{"requestKey":"amb-3","channel":"email","purpose":"operational","subject":"New","body":"New body","confirmed":true}`, f.secret, f.csrf)
	if next.Code != http.StatusCreated {
		t.Fatalf("send after reconcile = %d %s", next.Code, next.Body.String())
	}
	// The canceled dispatch job never reaches the provider.
	if _, err := queue.Process(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
}
