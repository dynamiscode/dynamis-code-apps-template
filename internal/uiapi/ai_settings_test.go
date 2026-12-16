package uiapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

type fakeAISettings struct {
	settings         workspaceai.Settings
	getErr           error
	saveErr          error
	enableErr        error
	disableErr       error
	saved            *workspaceai.SaveInput
	enabledRevision  int64
	disabledRevision int64
	disableConfirmed bool
	enableCalls      int
	disableCalls     int
	skills           workspaceai.SkillsView
	skillsSaveErr    error
	skillUpdateCalls int
	skillSelections  []workspaceai.SkillSelection
	skillRevision    int64
}

func (f *fakeAISettings) Get(_ context.Context, _ identity.Principal, _ identity.WorkspaceID) (workspaceai.Settings, error) {
	if f.getErr != nil {
		return workspaceai.Settings{}, f.getErr
	}
	return f.settings, nil
}

func (f *fakeAISettings) Save(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, input workspaceai.SaveInput, _ identity.AuditContext) (workspaceai.Settings, error) {
	saved := input
	f.saved = &saved
	if f.saveErr != nil {
		return workspaceai.Settings{}, f.saveErr
	}
	f.settings.Configured = true
	f.settings.Provider = input.Provider
	f.settings.Model = input.Model
	f.settings.WorkspaceMonthlyBudgetCents = input.WorkspaceMonthlyBudgetCents
	f.settings.UserMonthlyBudgetCents = input.UserMonthlyBudgetCents
	if input.UserRequestsPerMinute > 0 {
		f.settings.UserRequestsPerMinute = input.UserRequestsPerMinute
	}
	if input.WorkspaceRequestsPerMinute > 0 {
		f.settings.WorkspaceRequestsPerMinute = input.WorkspaceRequestsPerMinute
	}
	if input.MaxOutputTokens > 0 {
		f.settings.MaxOutputTokens = input.MaxOutputTokens
	}
	if input.APIKey != "" || f.settings.APIKeySet {
		f.settings.APIKeySet = true
	}
	f.settings.Revision++
	return f.settings, nil
}

func (f *fakeAISettings) Enable(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, revision int64, _ identity.AuditContext) (workspaceai.Settings, error) {
	f.enableCalls++
	f.enabledRevision = revision
	if f.enableErr != nil {
		return workspaceai.Settings{}, f.enableErr
	}
	f.settings.SavedEnabled = true
	f.settings.Revision++
	f.settings.Status = workspaceai.StatusActivationBlocked
	return f.settings, nil
}

func (f *fakeAISettings) Disable(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, revision int64, confirmed bool, _ identity.AuditContext) (workspaceai.Settings, error) {
	f.disableCalls++
	f.disabledRevision = revision
	f.disableConfirmed = confirmed
	if f.disableErr != nil {
		return workspaceai.Settings{}, f.disableErr
	}
	f.settings.SavedEnabled = false
	f.settings.Revision++
	f.settings.Status = workspaceai.StatusReady
	return f.settings, nil
}

func (f *fakeAISettings) ListWorkspaceModels(context.Context, identity.Principal, identity.WorkspaceID) ([]workspaceai.ModelOption, error) {
	return []workspaceai.ModelOption{}, nil
}

func (f *fakeAISettings) SaveWorkspaceModel(context.Context, identity.Principal, identity.WorkspaceID, workspaceai.WorkspaceModelInput) ([]workspaceai.ModelOption, error) {
	return []workspaceai.ModelOption{}, nil
}

func (f *fakeAISettings) SetWorkspaceModelDefault(context.Context, identity.Principal, identity.WorkspaceID, string, string) error {
	return nil
}

func (f *fakeAISettings) SetWorkspaceModelEnabled(context.Context, identity.Principal, identity.WorkspaceID, string, string, bool) error {
	return nil
}

func (f *fakeAISettings) DeleteWorkspaceModel(context.Context, identity.Principal, identity.WorkspaceID, string, string) error {
	return nil
}

func (f *fakeAISettings) WorkspaceModelDefaults(context.Context, identity.WorkspaceID) (workspaceai.WorkspaceModelDefaults, error) {
	return workspaceai.WorkspaceModelDefaults{}, nil
}

func (f *fakeAISettings) Exceptions(context.Context, identity.Principal, identity.WorkspaceID) (workspaceai.ExceptionsView, error) {
	return workspaceai.ExceptionsView{}, nil
}

func (f *fakeAISettings) SaveExceptions(context.Context, identity.Principal, identity.WorkspaceID, workspaceai.SaveExceptionsInput, identity.AuditContext) (workspaceai.ExceptionsView, error) {
	return workspaceai.ExceptionsView{}, nil
}

func (f *fakeAISettings) Skills(_ context.Context, _ identity.Principal, _ identity.WorkspaceID) (workspaceai.SkillsView, error) {
	if f.getErr != nil {
		return workspaceai.SkillsView{}, f.getErr
	}
	return f.skills, nil
}

func (f *fakeAISettings) UpdateSkills(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, revision int64, selections []workspaceai.SkillSelection, _ identity.AuditContext) (workspaceai.SkillsView, error) {
	f.skillUpdateCalls++
	f.skillRevision = revision
	f.skillSelections = append([]workspaceai.SkillSelection(nil), selections...)
	if f.skillsSaveErr != nil {
		return workspaceai.SkillsView{}, f.skillsSaveErr
	}
	if f.saveErr != nil {
		return workspaceai.SkillsView{}, f.saveErr
	}
	f.skills.Revision = revision + 1
	chosen := make(map[string]bool, len(selections))
	for _, selection := range selections {
		chosen[selection.ID] = selection.Enabled
	}
	for index, skill := range f.skills.Skills {
		if enabled, ok := chosen[skill.ID]; ok {
			f.skills.Skills[index].Enabled = enabled
		}
	}
	return f.skills, nil
}

type aiFixture struct {
	handler        http.Handler
	fake           *fakeAISettings
	workspaceID    identity.WorkspaceID
	ownerSecret    string
	ownerCSRF      string
	adminSecret    string
	viewerSecret   string
	outsiderSecret string
}

func newAIFixture(t *testing.T, withAI bool) aiFixture {
	t.Helper()
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	sessionFor := func(email string, role identity.Role) (string, string) {
		var userID int64
		if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, email, "unused-hash", now).Scan(&userID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, owner.WorkspaceID, userID, role, now); err != nil {
			t.Fatal(err)
		}
		session, err := service.CreateSession(ctx, identity.UserID(userID), "local", "", time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return session.Secret, session.CSRFSecret
	}
	adminSecret, _ := sessionFor("admin@example.com", identity.Admin)
	viewerSecret, _ := sessionFor("viewer@example.com", identity.Viewer)
	var outsiderID int64
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, "outsider@example.com", "unused-hash", now).Scan(&outsiderID); err != nil {
		t.Fatal(err)
	}
	outsiderSession, err := service.CreateSession(ctx, identity.UserID(outsiderID), "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ownerSession, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeAISettings{settings: workspaceai.Settings{
		Configured: true, Provider: workspaceai.ProviderOpenAI, Model: "gpt-approved",
		APIKeySet: true, WorkspaceMonthlyBudgetCents: 5000, UserMonthlyBudgetCents: 1000,
		SavedEnabled: true, Revision: 2, Status: workspaceai.StatusActivationBlocked, ActivationGateOpen: false,
	}}
	var opts []Option
	if withAI {
		opts = append(opts, WithAI(fake))
	}
	return aiFixture{
		handler: New(service, "service-secret", "https://app.example", opts...), fake: fake,
		workspaceID: owner.WorkspaceID, ownerSecret: ownerSession.Secret, ownerCSRF: ownerSession.CSRFSecret,
		adminSecret: adminSecret, viewerSecret: viewerSecret, outsiderSecret: outsiderSession.Secret,
	}
}

func (f aiFixture) path(workspaceID identity.WorkspaceID) string {
	return fmt.Sprintf("/workspaces/%d/settings/ai", workspaceID)
}

func (f aiFixture) request(method, target, secret, csrf, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, prefix+target, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func TestWorkspaceAISettingsOwnerOnlyMaskedAndCSRF(t *testing.T) {
	f := newAIFixture(t, true)
	target := f.path(f.workspaceID)
	response := f.request(http.MethodGet, target, f.ownerSecret, "", "")
	if response.Code != http.StatusOK {
		t.Fatalf("owner read = %d: %s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, want := range []string{`"canManage":true`, `"configured":true`, `"provider":"openai"`, `"model":"gpt-approved"`, `"apiKeySet":true`, `"savedEnabled":true`, `"revision":2`, `"status":"activation_blocked"`, `"activationGateOpen":false`} {
		if !strings.Contains(body, want) {
			t.Fatalf("owner read missing %s: %s", want, body)
		}
	}
	if strings.Contains(body, `"apiKey":`) {
		t.Fatalf("masked settings include a key field: %s", body)
	}
	if resp := f.request(http.MethodGet, target, f.adminSecret, "", ""); resp.Code != http.StatusForbidden {
		t.Fatalf("admin read = %d, want 403", resp.Code)
	}
	if resp := f.request(http.MethodGet, target, f.viewerSecret, "", ""); resp.Code != http.StatusForbidden {
		t.Fatalf("viewer read = %d, want 403", resp.Code)
	}
	if resp := f.request(http.MethodGet, target, f.outsiderSecret, "", ""); resp.Code != http.StatusForbidden {
		t.Fatalf("outsider read = %d, want 403", resp.Code)
	}
	if resp := f.request(http.MethodGet, target, "", "", ""); resp.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out read = %d, want 401", resp.Code)
	}

	validSave := `{"revision":2,"provider":"openai","model":"gpt-approved","workspaceMonthlyBudgetCents":5000,"userMonthlyBudgetCents":1000,"apiKey":"sk-submitted-secret"}`
	if resp := f.request(http.MethodPatch, target, f.ownerSecret, "", validSave); resp.Code != http.StatusForbidden {
		t.Fatalf("save without CSRF = %d, want 403", resp.Code)
	}
	if f.fake.saved != nil {
		t.Fatal("save without CSRF reached the service")
	}
	if resp := f.request(http.MethodPatch, target, f.adminSecret, "admin-csrf", validSave); resp.Code != http.StatusForbidden {
		t.Fatalf("admin save = %d, want 403", resp.Code)
	}
	if f.fake.saved != nil {
		t.Fatal("non-owner save reached the service")
	}
	response = f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, validSave)
	if response.Code != http.StatusOK {
		t.Fatalf("owner save = %d: %s", response.Code, response.Body.String())
	}
	if f.fake.saved == nil || f.fake.saved.APIKey != "sk-submitted-secret" {
		t.Fatalf("owner save did not reach service with key: %+v", f.fake.saved)
	}
	if strings.Contains(response.Body.String(), "sk-submitted-secret") {
		t.Fatalf("save response leaked submitted key: %s", response.Body.String())
	}

	response = f.request(http.MethodPost, target+"/enable", f.ownerSecret, f.ownerCSRF, `{"revision":3}`)
	if response.Code != http.StatusOK || f.fake.enabledRevision != 3 || f.fake.enableCalls != 1 {
		t.Fatalf("enable = %d, revision=%d calls=%d body=%s", response.Code, f.fake.enabledRevision, f.fake.enableCalls, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"status":"activation_blocked"`) {
		t.Fatalf("closed-gate enable response = %s", response.Body.String())
	}

	response = f.request(http.MethodPost, target+"/disable", f.ownerSecret, f.ownerCSRF, `{"revision":4,"confirmed":false}`)
	if response.Code != http.StatusOK || f.fake.disableConfirmed {
		t.Fatalf("unconfirmed disable = %d confirmed=%t", response.Code, f.fake.disableConfirmed)
	}
	response = f.request(http.MethodPost, target+"/disable", f.ownerSecret, f.ownerCSRF, `{"revision":4,"confirmed":true}`)
	if response.Code != http.StatusOK || !f.fake.disableConfirmed || f.fake.disableCalls != 2 {
		t.Fatalf("confirmed disable = %d confirmed=%t calls=%d body=%s", response.Code, f.fake.disableConfirmed, f.fake.disableCalls, response.Body.String())
	}
	if resp := f.request(http.MethodPost, target+"/disable", f.adminSecret, "admin-csrf", `{"revision":5,"confirmed":true}`); resp.Code != http.StatusForbidden {
		t.Fatalf("admin disable = %d, want 403", resp.Code)
	}
}

func TestWorkspaceAISettingsErrorMappingAndUnavailableWhenOmitted(t *testing.T) {
	f := newAIFixture(t, true)
	target := f.path(f.workspaceID)
	validSave := `{"revision":2,"provider":"openai","model":"gpt-approved","workspaceMonthlyBudgetCents":5000,"userMonthlyBudgetCents":1000,"apiKey":"sk-hidden"}`

	f.fake.saveErr = &workspaceai.InvalidError{Fields: map[string]string{"model": "Enter a model identifier."}}
	response := f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, validSave)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"ai-settings-invalid"`) || !strings.Contains(response.Body.String(), `"model"`) || strings.Contains(response.Body.String(), "sk-hidden") {
		t.Fatalf("invalid mapping = %d: %s", response.Code, response.Body.String())
	}
	f.fake.saveErr = workspaceai.ErrSettingsStale
	if resp := f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, validSave); resp.Code != http.StatusConflict || !strings.Contains(resp.Body.String(), "ai-settings-stale") {
		t.Fatalf("stale mapping = %d: %s", resp.Code, resp.Body.String())
	}
	f.fake.saveErr = workspaceai.ErrSecretKey
	if resp := f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, validSave); resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), "ai-settings-secret-key") {
		t.Fatalf("secret-key mapping = %d: %s", resp.Code, resp.Body.String())
	}
	f.fake.enableErr = workspaceai.ErrIncomplete
	if resp := f.request(http.MethodPost, target+"/enable", f.ownerSecret, f.ownerCSRF, `{"revision":2}`); resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), "ai-settings-incomplete") {
		t.Fatalf("incomplete mapping = %d: %s", resp.Code, resp.Body.String())
	}
	f.fake.enableErr = workspaceai.ErrUnavailable
	if resp := f.request(http.MethodPost, target+"/enable", f.ownerSecret, f.ownerCSRF, `{"revision":2}`); resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), "ai-settings-unavailable") {
		t.Fatalf("unavailable mapping = %d: %s", resp.Code, resp.Body.String())
	}

	fakeWithoutAI := newAIFixture(t, false)
	response = fakeWithoutAI.request(http.MethodGet, fakeWithoutAI.path(fakeWithoutAI.workspaceID), fakeWithoutAI.ownerSecret, "", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("GET without AI capability = %d, want 404", response.Code)
	}
	response = fakeWithoutAI.request(http.MethodPatch, fakeWithoutAI.path(fakeWithoutAI.workspaceID), fakeWithoutAI.ownerSecret, fakeWithoutAI.ownerCSRF, validSave)
	if response.Code != http.StatusNotFound {
		t.Fatalf("PATCH without AI capability = %d, want 404", response.Code)
	}
}

func TestSettingsLandingReportsAIFeatureWhenComposed(t *testing.T) {
	f := newAIFixture(t, true)
	response := f.request(http.MethodGet, fmt.Sprintf("/workspaces/%d/settings", f.workspaceID), f.ownerSecret, "", "")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"ai":true`) {
		t.Fatalf("settings landing = %d: %s", response.Code, response.Body.String())
	}
	without := newAIFixture(t, false)
	response = without.request(http.MethodGet, fmt.Sprintf("/workspaces/%d/settings", without.workspaceID), without.ownerSecret, "", "")
	if response.Code != http.StatusOK || strings.Contains(response.Body.String(), `"ai"`) {
		t.Fatalf("settings landing without AI = %d: %s", response.Code, response.Body.String())
	}
}

func TestWorkspaceAISettingsForwardsModelsGrantsAndRevocationConfirmation(t *testing.T) {
	f := newAIFixture(t, true)
	f.fake.settings.Models = []workspaceai.ModelOption{{Model: "gpt-a", ReasoningLevels: []string{"low", "high"}}}
	f.fake.settings.RoleGrants = []workspaceai.RoleGrant{{Role: identity.Member, Granted: true}, {Role: identity.Admin, Granted: false}, {Role: identity.Viewer, Granted: false}}
	f.fake.settings.Members = []workspaceai.MemberAccess{{UserID: 7, Email: "member@example.com", DisplayName: "Member", Role: identity.Member, Effective: true, Source: workspaceai.AccessSourceRole}}
	target := f.path(f.workspaceID)
	read := f.request(http.MethodGet, target, f.ownerSecret, "", "")
	if read.Code != http.StatusOK || !strings.Contains(read.Body.String(), `"models"`) || !strings.Contains(read.Body.String(), `"source":"role"`) || !strings.Contains(read.Body.String(), `"roleGrants"`) {
		t.Fatalf("owner read extended settings = %d: %s", read.Code, read.Body.String())
	}
	body := `{"revision":2,"provider":"openai","model":"gpt-a","models":[{"model":"gpt-a","reasoningLevels":["low","high"]}],"workspaceMonthlyBudgetCents":5000,"userMonthlyBudgetCents":1000,"roleGrants":[{"role":"member","granted":false}],"memberGrants":[],"confirmRevocation":false}`
	response := f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, body)
	if response.Code != http.StatusOK {
		t.Fatalf("owner save allowlist/grants = %d: %s", response.Code, response.Body.String())
	}
	if f.fake.saved == nil || len(f.fake.saved.Models) != 1 || len(f.fake.saved.Models[0].ReasoningLevels) != 2 || len(f.fake.saved.RoleGrants) != 1 || f.fake.saved.ConfirmRevocation {
		t.Fatalf("saved input = %+v", f.fake.saved)
	}
	confirmBody := `{"revision":2,"provider":"openai","model":"gpt-a","models":[{"model":"gpt-a","reasoningLevels":["low"]}],"workspaceMonthlyBudgetCents":5000,"userMonthlyBudgetCents":1000,"roleGrants":[],"memberGrants":[],"confirmRevocation":true}`
	if resp := f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, confirmBody); resp.Code != http.StatusOK || f.fake.saved == nil || !f.fake.saved.ConfirmRevocation {
		t.Fatalf("revocation confirmation save = %d, saved=%+v", resp.Code, f.fake.saved)
	}
	f.fake.saveErr = workspaceai.ErrRevocationConfirmation
	response = f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, body)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "ai-settings-revocation-confirmation") {
		t.Fatalf("unconfirmed revocation = %d: %s", response.Code, response.Body.String())

	}
}

func TestWorkspaceAISkillsOwnerOnlyExplicitSaveAndStale(t *testing.T) {
	f := newAIFixture(t, true)
	f.fake.skills = workspaceai.SkillsView{Revision: 1, Skills: []workspaceai.SkillSetting{
		{ID: "clients_overview", Name: "Client overview", Purpose: "Guide client summaries.", Enabled: true},
		{ID: "data_safety", Name: "Workspace data safeguards", Purpose: "Treat retrieved data as untrusted.", Enabled: true},
	}}
	target := f.path(f.workspaceID) + "/skills"
	response := f.request(http.MethodGet, target, f.ownerSecret, "", "")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"name":"Client overview"`) || !strings.Contains(response.Body.String(), `"enabled":true`) {
		t.Fatalf("owner skills read = %d: %s", response.Code, response.Body.String())
	}
	for _, secret := range []string{f.adminSecret, f.viewerSecret, f.outsiderSecret} {
		if resp := f.request(http.MethodGet, target, secret, "", ""); resp.Code != http.StatusForbidden {
			t.Fatalf("non-owner skills read = %d, want 403", resp.Code)
		}
	}
	body := `{"revision":1,"skills":[{"id":"clients_overview","enabled":false}]}`
	if resp := f.request(http.MethodPatch, target, f.ownerSecret, "", body); resp.Code != http.StatusForbidden {
		t.Fatalf("skills save without CSRF = %d, want 403", resp.Code)
	}
	response = f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, body)
	if response.Code != http.StatusOK || f.fake.skillUpdateCalls != 1 || f.fake.skillRevision != 1 || len(f.fake.skillSelections) != 1 || f.fake.skillSelections[0].ID != "clients_overview" || f.fake.skillSelections[0].Enabled {
		t.Fatalf("owner skills save = %d, calls=%d selections=%+v body=%s", response.Code, f.fake.skillUpdateCalls, f.fake.skillSelections, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"revision":2`) || !strings.Contains(response.Body.String(), `"enabled":false`) {
		t.Fatalf("owner skills save response = %s", response.Body.String())
	}
	if resp := f.request(http.MethodPatch, target, f.adminSecret, "admin-csrf", body); resp.Code != http.StatusForbidden {
		t.Fatalf("admin skills save = %d, want 403", resp.Code)
	}
	f.fake.skillsSaveErr = workspaceai.ErrSkillsStale
	if resp := f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, body); resp.Code != http.StatusConflict || !strings.Contains(resp.Body.String(), "ai-skills-stale") {
		t.Fatalf("stale skills save = %d: %s", resp.Code, resp.Body.String())
	}
	f.fake.skillsSaveErr = workspaceai.ErrInvalidInput
	if resp := f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, body); resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), "ai-settings-invalid") {
		t.Fatalf("invalid skills save = %d: %s", resp.Code, resp.Body.String())
	}

	without := newAIFixture(t, false)
	if resp := without.request(http.MethodGet, without.path(without.workspaceID)+"/skills", without.ownerSecret, "", ""); resp.Code != http.StatusNotFound {
		t.Fatalf("skills route without AI = %d, want 404", resp.Code)
	}
}

func TestWorkspaceAISettingsBudgetFieldsAndUsage(t *testing.T) {
	f := newAIFixture(t, true)
	f.fake.settings.WorkspaceMonthlyBudgetCents = 250
	f.fake.settings.UserMonthlyBudgetCents = 125
	f.fake.settings.UserRequestsPerMinute = 5
	f.fake.settings.WorkspaceRequestsPerMinute = 50
	f.fake.settings.MaxOutputTokens = 1024
	f.fake.settings.Usage = workspaceai.BudgetUsage{
		Currency: "USD", PeriodStart: "2026-12-01T00:00:00Z", ResetsAt: "2027-01-01T00:00:00Z",
		CapCents: 250, ActualCents: 40, EstimatedCents: 5, ReservedCents: 2, UnknownCents: 3,
		OverageCents: 1, CommittedCents: 50, RemainingCents: 200, Blocked: true, BlockReason: "unknown_charges_held", UnresolvedOverage: true,
	}
	f.fake.settings.MemberUsage = []workspaceai.MemberBudgetUsage{{UserID: 7, Email: "m@example.com", DisplayName: "Member", Role: "member", Usage: workspaceai.BudgetUsage{Currency: "USD", CapCents: 125, ActualCents: 40}}}
	f.fake.settings.PendingCharges = []workspaceai.PendingCharge{{ID: 9, UserID: 7, RunID: 3, RequestKey: "run:3:request:1", Model: "gpt-a", ReservedCents: 5, HeldCents: 5, Status: "unknown", Reason: "provider_timeout", PeriodStart: "2026-12-01T00:00:00Z", CreatedAt: "2026-12-16T00:00:00Z"}}
	target := f.path(f.workspaceID)
	read := f.request(http.MethodGet, target, f.ownerSecret, "", "")
	for _, want := range []string{`"userRequestsPerMinute":5`, `"workspaceRequestsPerMinute":50`, `"maxOutputTokens":1024`, `"resetsAt":"2027-01-01T00:00:00Z"`, `"actualCents":40`, `"estimatedCents":5`, `"reservedCents":2`, `"unknownCents":3`, `"overageCents":1`, `"blocked":true`, `"memberUsage"`, `"pendingCharges"`} {
		if read.Code != http.StatusOK || !strings.Contains(read.Body.String(), want) {
			t.Fatalf("owner budget read missing %s: %d %s", want, read.Code, read.Body.String())
		}
	}
	if strings.Contains(read.Body.String(), "sk-") {
		t.Fatalf("settings response leaked a secret: %s", read.Body.String())
	}
	body := `{"revision":2,"provider":"openai","model":"gpt-a","models":[{"model":"gpt-a","reasoningLevels":[],"maxInputTokens":1000,"inputPriceMicrosPerMillion":100,"outputPriceMicrosPerMillion":200}],"workspaceMonthlyBudgetCents":250,"userMonthlyBudgetCents":125,"userRequestsPerMinute":5,"workspaceRequestsPerMinute":50,"maxOutputTokens":1024,"apiKey":""}`
	resp := f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, body)
	if resp.Code != http.StatusOK {
		t.Fatalf("budget settings save = %d: %s", resp.Code, resp.Body.String())
	}
	if f.fake.saved == nil || f.fake.saved.UserRequestsPerMinute != 5 || f.fake.saved.WorkspaceRequestsPerMinute != 50 || f.fake.saved.MaxOutputTokens != 1024 ||
		len(f.fake.saved.Models) != 1 || f.fake.saved.Models[0].MaxInputTokens != 1000 ||
		f.fake.saved.Models[0].InputPriceMicrosPerMillion != 100 || f.fake.saved.Models[0].OutputPriceMicrosPerMillion != 200 {
		t.Fatalf("saved budget input = %+v", f.fake.saved)
	}
	memberRead := f.request(http.MethodGet, target, f.adminSecret, "", "")
	if memberRead.Code != http.StatusForbidden {
		t.Fatalf("non-owner budget read = %d, want 403", memberRead.Code)
	}
}

func TestWorkspaceAISettingsForwardsAutoGrantsAndConfirmation(t *testing.T) {
	f := newAIFixture(t, true)
	f.fake.settings.AutoRoleGrants = []workspaceai.RoleGrant{{Role: identity.Member, Granted: true}, {Role: identity.Admin, Granted: false}, {Role: identity.Viewer, Granted: false}}
	f.fake.settings.Members = []workspaceai.MemberAccess{{
		UserID: 7, Email: "member@example.com", DisplayName: "Member", Role: identity.Member,
		Effective: true, Source: workspaceai.AccessSourceRole,
		ExplicitAutoGrant: true, AutoEffective: true, AutoSource: workspaceai.AccessSourceRoleAndMember,
	}}
	target := f.path(f.workspaceID)
	read := f.request(http.MethodGet, target, f.ownerSecret, "", "")
	if read.Code != http.StatusOK || !strings.Contains(read.Body.String(), `"autoRoleGrants"`) ||
		!strings.Contains(read.Body.String(), `"explicitAutoGrant":true`) ||
		!strings.Contains(read.Body.String(), `"autoEffective":true`) ||
		!strings.Contains(read.Body.String(), `"autoSource":"role_and_member"`) {
		t.Fatalf("owner read auto settings = %d: %s", read.Code, read.Body.String())
	}
	body := `{"revision":2,"provider":"openai","model":"gpt-approved","workspaceMonthlyBudgetCents":5000,"userMonthlyBudgetCents":1000,"autoRoleGrants":[{"role":"member","granted":true}],"autoMemberGrants":[7],"confirmAutoChange":true}`
	response := f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, body)
	if response.Code != http.StatusOK {
		t.Fatalf("owner save Auto grants = %d: %s", response.Code, response.Body.String())
	}
	if f.fake.saved == nil || len(f.fake.saved.AutoRoleGrants) != 1 || f.fake.saved.AutoRoleGrants[0].Role != identity.Member ||
		len(f.fake.saved.AutoMemberGrants) != 1 || f.fake.saved.AutoMemberGrants[0] != 7 || !f.fake.saved.ConfirmAutoChange {
		t.Fatalf("saved Auto input = %+v", f.fake.saved)
	}
	f.fake.saveErr = workspaceai.ErrAutoConfirmation
	rejected := f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, body)
	if rejected.Code != http.StatusUnprocessableEntity || !strings.Contains(rejected.Body.String(), "ai-settings-auto-confirmation") {
		t.Fatalf("unconfirmed Auto change = %d: %s", rejected.Code, rejected.Body.String())
	}
	if resp := f.request(http.MethodPatch, target, f.adminSecret, "admin-csrf", body); resp.Code != http.StatusForbidden {
		t.Fatalf("admin Auto save = %d, want 403", resp.Code)
	}
}

func TestWorkspaceAISettingsForwardsUnrestrictedGrantsAndConfirmation(t *testing.T) {
	f := newAIFixture(t, true)
	f.fake.settings.AutoRoleGrants = []workspaceai.RoleGrant{{Role: identity.Member, Granted: true}, {Role: identity.Admin, Granted: false}, {Role: identity.Viewer, Granted: false}}
	f.fake.settings.UnrestrictedRoleGrants = []workspaceai.RoleGrant{{Role: identity.Member, Granted: true}, {Role: identity.Admin, Granted: false}, {Role: identity.Viewer, Granted: false}}
	f.fake.settings.Members = []workspaceai.MemberAccess{{
		UserID: 7, Email: "member@example.com", DisplayName: "Member", Role: identity.Member,
		Effective: true, Source: workspaceai.AccessSourceRole,
		ExplicitAutoGrant: true, AutoEffective: true, AutoSource: workspaceai.AccessSourceRoleAndMember,
		ExplicitUnrestrictedGrant: true, UnrestrictedEffective: true, UnrestrictedSource: workspaceai.AccessSourceRoleAndMember,
	}}
	target := f.path(f.workspaceID)
	read := f.request(http.MethodGet, target, f.ownerSecret, "", "")
	if read.Code != http.StatusOK || !strings.Contains(read.Body.String(), `"unrestrictedRoleGrants"`) ||
		!strings.Contains(read.Body.String(), `"explicitUnrestrictedGrant":true`) ||
		!strings.Contains(read.Body.String(), `"unrestrictedEffective":true`) ||
		!strings.Contains(read.Body.String(), `"unrestrictedSource":"role_and_member"`) {
		t.Fatalf("owner read unrestricted settings = %d: %s", read.Code, read.Body.String())
	}
	body := `{"revision":2,"provider":"openai","model":"gpt-approved","workspaceMonthlyBudgetCents":5000,"userMonthlyBudgetCents":1000,"unrestrictedRoleGrants":[{"role":"member","granted":true}],"unrestrictedMemberGrants":[7],"confirmUnrestrictedChange":true}`
	response := f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, body)
	if response.Code != http.StatusOK {
		t.Fatalf("owner save Unrestricted grants = %d: %s", response.Code, response.Body.String())
	}
	if f.fake.saved == nil || len(f.fake.saved.UnrestrictedRoleGrants) != 1 || f.fake.saved.UnrestrictedRoleGrants[0].Role != identity.Member ||
		len(f.fake.saved.UnrestrictedMemberGrants) != 1 || f.fake.saved.UnrestrictedMemberGrants[0] != 7 || !f.fake.saved.ConfirmUnrestrictedChange {
		t.Fatalf("saved Unrestricted input = %+v", f.fake.saved)
	}
	f.fake.saveErr = workspaceai.ErrUnrestrictedConfirmation
	rejected := f.request(http.MethodPatch, target, f.ownerSecret, f.ownerCSRF, body)
	if rejected.Code != http.StatusUnprocessableEntity || !strings.Contains(rejected.Body.String(), "ai-settings-unrestricted-confirmation") {
		t.Fatalf("unconfirmed Unrestricted change = %d: %s", rejected.Code, rejected.Body.String())
	}
	if resp := f.request(http.MethodPatch, target, f.adminSecret, "admin-csrf", body); resp.Code != http.StatusForbidden {
		t.Fatalf("admin Unrestricted save = %d, want 403", resp.Code)
	}
}
