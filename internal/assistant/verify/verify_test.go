package verify

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type envLookup map[string]string

func (e envLookup) lookup(key string) (string, bool) {
	value, ok := e[key]
	return value, ok
}

func (e envLookup) options() Options {
	return Options{
		LookupEnv: e.lookup,
		Now:       func() time.Time { return time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC) },
		Timeout:   time.Second,
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func fakeHTTP(statuses map[string]int, failOn string, failure error) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if failOn != "" && strings.HasSuffix(request.URL.Path, failOn) {
			return nil, failure
		}
		status := statuses[request.URL.Path]
		if status == 0 {
			status = http.StatusNotFound
		}
		return &http.Response{
			StatusCode: status,
			Body:       io.NopCloser(strings.NewReader("")),
			Header:     make(http.Header),
			Request:    request,
		}, nil
	})}
}

func checkByID(t *testing.T, report Report, id string) Check {
	t.Helper()
	for _, check := range report.Checks {
		if check.ID == id {
			return check
		}
	}
	t.Fatalf("check %q not found", id)
	return Check{}
}

func TestDefaultReportIsNonSecretChecklistWithClosedActivationGate(t *testing.T) {
	env := envLookup{
		"DATABASE_DRIVER":                     "postgres",
		"DATABASE_URL":                        "postgres://appuser:supersecretpassword@db.internal:5432/appdb?sslmode=require",
		"ASSISTANT_WORKER_URL":                "http://worker.internal:8090",
		"ASSISTANT_WORKER_SERVICE_CREDENTIAL": "worker-service-secret-value",
		"ENCRYPTION_KEY":                      "0123456789abcdef0123456789abcdef",
		"AI_RESTORE_REPLAY_TOKEN":             "restore-replay-secret-value",
		"AI_VERIFY_PROVIDER_API_KEY":          "sk-testkey1234567890",
	}
	report, err := Collect(context.Background(), env.options())
	if err != nil {
		t.Fatal(err)
	}
	if report.ReleaseEvidenceAccepted {
		t.Fatal("harness must never accept release evidence")
	}
	if report.Classification.Verified {
		t.Fatal("harness must never mark AI verified")
	}
	if report.Classification.Enabled || report.Classification.Configured {
		t.Fatalf("classification = %+v, want configured=false enabled=false", report.Classification)
	}
	if report.Configuration.ActivationGateOpen {
		t.Fatal("activation gate must default closed")
	}
	if report.Configuration.AppDatabaseName != "appdb" {
		t.Fatalf("app database name = %q, want appdb", report.Configuration.AppDatabaseName)
	}
	activation := checkByID(t, report, "ai.activation-gate-closed")
	if activation.Status != StatusPass {
		t.Fatalf("activation status = %s, want pass", activation.Status)
	}
	if report.Summary.Pass+report.Summary.Fail+report.Summary.Unavailable+report.Summary.Limited != len(report.Checks) {
		t.Fatalf("summary %+v does not count %d checks", report.Summary, len(report.Checks))
	}
	if len(report.Checks) < 30 {
		t.Fatalf("checklist has %d checks, want a complete DCS-504 checklist", len(report.Checks))
	}
	for _, check := range report.Checks {
		switch check.Status {
		case StatusPass, StatusFail, StatusUnavailable, StatusLimited:
		default:
			t.Fatalf("check %s has invalid status %q", check.ID, check.Status)
		}
		if check.Status != StatusPass && len(check.NextSteps) == 0 {
			t.Errorf("check %s (%s) has no next steps", check.ID, check.Status)
		}
	}
	provider := checkByID(t, report, "smoke.provider-openai")
	if provider.Status != StatusUnavailable {
		t.Fatalf("default provider smoke status = %s, want unavailable", provider.Status)
	}
	browser := checkByID(t, report, "smoke.browser-synthetic")
	if !strings.Contains(strings.Join(browser.NextSteps, "\n"), "A11Y_BASE_URL=... A11Y_EMAIL=... A11Y_PASSWORD=[REDACTED] A11Y_LOCALE=en node frontend/accessibility-smoke.mjs") {
		t.Error("browser smoke next steps do not include the accessibility smoke command")
	}

	jsonReport, err := RenderJSON(report)
	if err != nil {
		t.Fatal(err)
	}
	markdown := RenderMarkdown(report)
	for _, secret := range []string{
		"supersecretpassword", "worker-service-secret-value", "0123456789abcdef0123456789abcdef",
		"restore-replay-secret-value", "fixture-provider-credential", "appuser", "db.internal",
	} {
		if strings.Contains(string(jsonReport), secret) || strings.Contains(string(markdown), secret) {
			t.Errorf("rendered report leaked %q", secret)
		}
	}
	if !strings.Contains(string(markdown), "Release evidence accepted: `false`") {
		t.Error("markdown report does not state release evidence is not accepted")
	}
	if !strings.Contains(string(jsonReport), `"releaseEvidenceAccepted": false`) {
		t.Error("json report does not state release evidence is not accepted")
	}
}

func TestActivationGateOpenOrInvalidFails(t *testing.T) {
	for _, test := range []struct {
		name string
		env  envLookup
	}{
		{"open", envLookup{"AI_ACTIVATION_VERIFIED": "true"}},
		{"invalid", envLookup{"AI_ACTIVATION_VERIFIED": "sometimes"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			report, err := Collect(context.Background(), test.env.options())
			if err != nil {
				t.Fatal(err)
			}
			check := checkByID(t, report, "ai.activation-gate-closed")
			if check.Status != StatusFail {
				t.Fatalf("status = %s, want fail", check.Status)
			}
			if len(check.NextSteps) == 0 {
				t.Fatal("failure must include next steps")
			}
			if !report.HasFailures() {
				t.Fatal("report must report failures")
			}
		})
	}
}

func TestLiveProbesObserveVersionsTopologyAndRecovery(t *testing.T) {
	env := envLookup{
		"DATABASE_DRIVER":                     "postgres",
		"DATABASE_URL":                        "postgres://user:pass@db.internal:5432/appdb?sslmode=require",
		"AI_VERIFY_APP_URL":                   "https://app.example.test",
		"AI_VERIFY_APP_VERSION":               "1.2.3",
		"ASSISTANT_WORKER_URL":                "http://worker.internal:8090",
		"ASSISTANT_WORKER_SERVICE_CREDENTIAL": "worker-secret",
		"AI_VERIFY_WORKER_VERSION":            "1.2.3",
		"TEMPORAL_ADDRESS":                    "temporal.internal:7233",
		"TEMPORAL_NAMESPACE":                  "ai-verify",
		"AI_VERIFY_TEMPORAL_DATABASE_NAME":    "temporal_ai",
		"AI_VERIFY_TEMPORAL_SCHEMA_VERSION":   "v1.32.3",
		"AI_VERIFY_APP_DATABASE_VERSION":      "16.4",
		"AI_VERIFY_PROVIDER_API_KEY":          "sk-secretvalue1234567890",
	}
	options := env.options()
	options.Live = true
	options.TemporalSDKVersion = "v1.53.0"
	options.HTTPClient = fakeHTTP(map[string]int{
		"/health/live":  http.StatusOK,
		"/health/ready": http.StatusOK,
		"/healthz":      http.StatusOK,
	}, "", nil)
	options.ProbeTemporal = func(context.Context, string, string) TemporalObservation {
		return TemporalObservation{
			ServerVersion:      "v1.32.3",
			NamespaceFound:     true,
			NamespaceState:     "NAMESPACE_STATE_REGISTERED",
			NamespaceRetention: "72h0m0s",
		}
	}
	options.ProbeDatabase = func(context.Context, Input) DatabaseProbeResult {
		return DatabaseProbeResult{
			Database: DatabaseObservation{
				Driver:           "postgres",
				EngineVersion:    "16.4",
				SchemaMigrations: 155,
				SchemaHead:       "template:155:abcdef",
			},
			Recovery: RecoveryObservation{
				RestoreReplayRequired: false,
				RestoreReplayProven:   true,
				PendingDeletions:      0,
				Tombstones:            2,
			},
		}
	}
	options.ProbeSchemaTool = func(context.Context) VersionObservation {
		return VersionObservation{Value: "v1.32.3", Source: "observed"}
	}
	report, err := Collect(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Classification.Configured || report.Classification.Verified || report.Classification.Enabled {
		t.Fatalf("classification = %+v, want configured true, verified false, enabled false", report.Classification)
	}
	if report.Versions.TemporalServer.Value != "v1.32.3" || report.Versions.TemporalServer.Source != "observed" {
		t.Fatalf("temporal version = %+v", report.Versions.TemporalServer)
	}
	if report.Versions.AppDatabase.Value != "16.4" || report.Versions.AppDatabase.Source != "observed" {
		t.Fatalf("database version = %+v", report.Versions.AppDatabase)
	}
	if report.Versions.TemporalGoSDK.Value != "v1.53.0" {
		t.Fatalf("sdk version = %+v", report.Versions.TemporalGoSDK)
	}
	if got := checkByID(t, report, "versions.temporal-server"); got.Status != StatusPass {
		t.Fatalf("temporal version status = %s (%s)", got.Status, got.Observed)
	}
	if got := checkByID(t, report, "versions.app-database"); got.Status != StatusPass {
		t.Fatalf("database version status = %s (%s)", got.Status, got.Observed)
	}
	if got := checkByID(t, report, "topology.temporal-namespace-separated"); got.Status != StatusLimited {
		t.Fatalf("namespace status = %s (%s)", got.Status, got.Observed)
	}
	if got := checkByID(t, report, "topology.temporal-database-separated"); got.Status != StatusLimited {
		t.Fatalf("database separation status = %s (%s)", got.Status, got.Observed)
	}
	if got := checkByID(t, report, "recovery.restore-replay-gate"); got.Status != StatusPass {
		t.Fatalf("restore replay status = %s (%s)", got.Status, got.Observed)
	}
	if got := checkByID(t, report, "ai.disabled-deployment-usable"); got.Status != StatusLimited {
		t.Fatalf("disabled deployment status = %s (%s), want limited while AI is configured", got.Status, got.Observed)
	}
	if got := checkByID(t, report, "versions.assistant-worker"); got.Status != StatusLimited {
		t.Fatalf("worker version status = %s (%s)", got.Status, got.Observed)
	}
	if report.Observations.Database == nil || report.Observations.Database.SchemaMigrations != 155 {
		t.Fatalf("database observation = %+v", report.Observations.Database)
	}
	if report.Observations.Recovery == nil || report.Observations.Recovery.Tombstones != 2 {
		t.Fatalf("recovery observation = %+v", report.Observations.Recovery)
	}
}

func TestHealthyAIDisabledDeploymentPassesHealthCheck(t *testing.T) {
	env := envLookup{"AI_VERIFY_APP_URL": "https://app.example.test"}
	options := env.options()
	options.Live = true
	options.HTTPClient = fakeHTTP(map[string]int{
		"/health/live":  http.StatusOK,
		"/health/ready": http.StatusOK,
	}, "", nil)
	report, err := Collect(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	if got := checkByID(t, report, "ai.disabled-deployment-usable"); got.Status != StatusPass {
		t.Fatalf("status = %s (%s)", got.Status, got.Observed)
	}
}

func TestWorkerHealthFailureAndPartialAIConfigurationAreReported(t *testing.T) {
	env := envLookup{
		"AI_VERIFY_APP_URL":        "https://app.example.test",
		"ASSISTANT_WORKER_URL":     "http://worker.internal:8090",
		"AI_VERIFY_WORKER_VERSION": "declared-version",
	}
	options := env.options()
	options.Live = true
	options.HTTPClient = fakeHTTP(map[string]int{
		"/health/live":  http.StatusOK,
		"/health/ready": http.StatusOK,
		"/healthz":      http.StatusServiceUnavailable,
	}, "", nil)
	report, err := Collect(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	if got := checkByID(t, report, "versions.assistant-worker"); got.Status != StatusFail || !strings.Contains(got.Observed, "503") {
		t.Errorf("worker check = %s (%s), want observed 503 failure", got.Status, got.Observed)
	}
	if got := checkByID(t, report, "ai.disabled-deployment-usable"); got.Status != StatusLimited {
		t.Errorf("disabled deployment check = %s (%s), want limited", got.Status, got.Observed)
	}
}

func TestLiveProbeFailuresAreReportedAndRedacted(t *testing.T) {
	secret := "fixture-live-provider-credential"
	env := envLookup{
		"DATABASE_DRIVER":            "postgres",
		"DATABASE_URL":               "postgres://user:dbpassword123@db.internal:5432/appdb",
		"AI_VERIFY_APP_URL":          "https://app.example.test",
		"ASSISTANT_WORKER_URL":       "http://worker.internal:8090",
		"TEMPORAL_ADDRESS":           "temporal.internal:7233",
		"TEMPORAL_NAMESPACE":         "ai-verify",
		"AI_VERIFY_PROVIDER_API_KEY": secret,
	}
	options := env.options()
	options.Live = true
	options.HTTPClient = fakeHTTP(nil, "/health/ready", errors.New("connect https://app.example.test?token=leaktoken123 failed"))
	options.ProbeTemporal = func(context.Context, string, string) TemporalObservation {
		return TemporalObservation{Failure: "dial https://temporal.example.test?password=leakpassword failed"}
	}
	options.ProbeDatabase = func(context.Context, Input) DatabaseProbeResult {
		return DatabaseProbeResult{
			Database: DatabaseObservation{Driver: "postgres", Failure: "connect postgres://user:dbpassword123@db.internal/appdb failed " + secret},
			Recovery: RecoveryObservation{Failure: "recovery query failed " + secret},
		}
	}
	options.ProbeSchemaTool = func(context.Context) VersionObservation {
		return VersionObservation{Source: "unavailable", Error: "failed to run temporal with " + secret}
	}
	report, err := Collect(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{
		"ai.disabled-deployment-usable",
		"versions.temporal-server",
		"versions.app-database",
		"topology.temporal-namespace-separated",
		"recovery.restore-replay-gate",
	} {
		if got := checkByID(t, report, id); got.Status != StatusFail {
			t.Errorf("%s status = %s (%s), want fail", id, got.Status, got.Observed)
		}
	}
	jsonReport, err := RenderJSON(report)
	if err != nil {
		t.Fatal(err)
	}
	markdown := RenderMarkdown(report)
	for _, leaked := range []string{"dbpassword123", "leaktoken123", "leakpassword", secret, "user:"} {
		if strings.Contains(string(jsonReport), leaked) || strings.Contains(string(markdown), leaked) {
			t.Errorf("report leaked %q", leaked)
		}
	}
	if !strings.Contains(string(jsonReport), "[REDACTED]") {
		t.Error("report should show redacted markers in failure observations")
	}
}

func TestDefaultNamespaceAndSameDatabaseFail(t *testing.T) {
	env := envLookup{
		"DATABASE_DRIVER":                     "postgres",
		"DATABASE_URL":                        "postgres://user:pass@db.internal:5432/shareddb",
		"ASSISTANT_WORKER_URL":                "http://worker.internal:8090",
		"ASSISTANT_WORKER_SERVICE_CREDENTIAL": "worker-secret",
		"TEMPORAL_ADDRESS":                    "temporal.internal:7233",
		"TEMPORAL_NAMESPACE":                  "default",
		"AI_VERIFY_TEMPORAL_DATABASE_NAME":    "shareddb",
	}
	report, err := Collect(context.Background(), env.options())
	if err != nil {
		t.Fatal(err)
	}
	if got := checkByID(t, report, "topology.temporal-namespace-separated"); got.Status != StatusFail {
		t.Fatalf("namespace status = %s (%s), want fail", got.Status, got.Observed)
	}
	if got := checkByID(t, report, "topology.temporal-database-separated"); got.Status != StatusFail {
		t.Fatalf("database separation status = %s (%s), want fail", got.Status, got.Observed)
	}
}

func TestProviderSmokeRequiresExplicitOptInAndDisposableProject(t *testing.T) {
	calls := 0
	fake := func(context.Context, Input, *http.Client) ProviderSmokeObservation {
		calls++
		return ProviderSmokeObservation{Executed: true, Succeeded: true, Model: "test-model", StopReason: "completed"}
	}
	baseEnv := envLookup{
		"AI_VERIFY_PROVIDER_API_KEY": "sk-provider-smoke-secret-123",
		"AI_VERIFY_PROVIDER_MODEL":   "test-model",
	}

	defaultReport, err := Collect(context.Background(), func() Options {
		options := baseEnv.options()
		options.RunProviderSmoke = fake
		return options
	}())
	if err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("provider smoke ran by default (%d calls)", calls)
	}
	if got := checkByID(t, defaultReport, "smoke.provider-openai"); got.Status != StatusUnavailable {
		t.Fatalf("default provider check = %s", got.Status)
	}

	guardReport, err := Collect(context.Background(), func() Options {
		options := baseEnv.options()
		options.RunProviderSmoke = fake
		options.ProviderSmoke = true
		return options
	}())
	if err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("provider smoke ran without disposable confirmation (%d calls)", calls)
	}
	got := checkByID(t, guardReport, "smoke.provider-openai")
	if got.Status != StatusFail {
		t.Fatalf("guard provider check = %s, want fail", got.Status)
	}
	if !strings.Contains(got.Observed, "disposable") {
		t.Fatalf("guard observation = %q", got.Observed)
	}

	env := envLookup{
		"AI_VERIFY_PROVIDER_API_KEY":            "sk-provider-smoke-secret-123",
		"AI_VERIFY_PROVIDER_MODEL":              "test-model",
		"AI_VERIFY_PROVIDER_DISPOSABLE_PROJECT": "true",
	}
	successReport, err := Collect(context.Background(), func() Options {
		options := env.options()
		options.RunProviderSmoke = fake
		options.ProviderSmoke = true
		return options
	}())
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("provider smoke calls = %d, want 1", calls)
	}
	if got := checkByID(t, successReport, "smoke.provider-openai"); got.Status != StatusPass {
		t.Fatalf("provider smoke status = %s (%s)", got.Status, got.Observed)
	}
	if got := checkByID(t, successReport, "provider.openai.model-access"); got.Status != StatusPass {
		t.Fatalf("model access status = %s (%s)", got.Status, got.Observed)
	}
	jsonReport, err := RenderJSON(successReport)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(jsonReport), "fixture-smoke-provider-credential") {
		t.Fatal("report leaked provider key")
	}
}

func TestProviderSmokeFailureRedactsKey(t *testing.T) {
	secret := "fixture-smoke-provider-credential"
	env := envLookup{
		"AI_VERIFY_PROVIDER_API_KEY":            secret,
		"AI_VERIFY_PROVIDER_MODEL":              "test-model",
		"AI_VERIFY_PROVIDER_DISPOSABLE_PROJECT": "true",
	}
	options := env.options()
	options.ProviderSmoke = true
	options.RunProviderSmoke = func(context.Context, Input, *http.Client) ProviderSmokeObservation {
		return ProviderSmokeObservation{Executed: true, Model: "test-model", Failure: "request rejected using " + secret}
	}
	report, err := Collect(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	check := checkByID(t, report, "smoke.provider-openai")
	if check.Status != StatusFail {
		t.Fatalf("status = %s, want fail", check.Status)
	}
	jsonReport, _ := RenderJSON(report)
	if strings.Contains(string(jsonReport), secret) {
		t.Fatal("failure report leaked provider key")
	}
}

func TestRedactorRemovesSecretsURLsAndQueryValues(t *testing.T) {
	redactor := NewRedactor([]string{"exact-secret-token", "dbpassword"})
	input := strings.Join([]string{
		"connect postgres://user:dbpassword@db.internal:5432/appdb?sslmode=require&access_token=querysecret",
		"Authorization: Bearer bearer-secret-value",
		"key sk-abcdefgh12345678 password=plainpassword",
		"GET https://bucket.example.test/object?X-Amz-Signature=signedsecret&X-Amz-Credential=credentialsecret",
		"exact-secret-token",
		"line1\nline2\tline3",
	}, " | ")
	output := redactor.Sanitize(input)
	for _, leaked := range []string{
		"dbpassword", "user:", "querysecret", "bearer-secret-value", "sk-abcdefgh12345678",
		"plainpassword", "signedsecret", "credentialsecret", "exact-secret-token", "\n", "\t",
	} {
		if strings.Contains(output, leaked) {
			t.Errorf("sanitized text still contains %q: %s", leaked, output)
		}
	}
	if !strings.Contains(output, "[REDACTED]") {
		t.Errorf("sanitized text lacks redaction marker: %s", output)
	}
}

func TestExtractVersion(t *testing.T) {
	for _, test := range []struct {
		input string
		want  string
	}{
		{"temporal-schema version 1.32.3", "1.32.3"},
		{"temporal version v1.32.3 (server)", "v1.32.3"},
		{"build abc123 no version", ""},
		{"version 1.2.3-rc.1", "1.2.3-rc.1"},
	} {
		if got := ExtractVersion(test.input); got != test.want {
			t.Errorf("ExtractVersion(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestReadInputKeepsOnlyNonSecretConfigurationInSnapshot(t *testing.T) {
	env := envLookup{
		"DATABASE_DRIVER":                     "postgres",
		"DATABASE_URL":                        "postgres://user:secretpass@host.example:5432/proddb?sslmode=require",
		"ASSISTANT_WORKER_URL":                "http://worker.internal:8090",
		"ASSISTANT_WORKER_SERVICE_CREDENTIAL": "credential-secret",
		"AI_ACTIVATION_VERIFIED":              "false",
		"AI_RESTORE_REPLAY_REQUIRED":          "false",
		"TEMPORAL_ADDRESS":                    "temporal.internal:7233",
		"TEMPORAL_NAMESPACE":                  "ai-verify",
		"AI_VERIFY_PROVIDER_API_KEY":          "sk-inputsecret12345",
	}
	input := ReadInput(env.lookup)
	snapshot := input.Snapshot()
	if snapshot.AppDatabaseName != "proddb" || !snapshot.AppDatabaseURLConfigured || !snapshot.AssistantWorkerCredentialConfigured {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	encoded := strings.Join([]string{
		snapshot.AppDatabaseDriver, snapshot.AppDatabaseName, snapshot.TemporalNamespace,
		snapshot.TemporalTaskQueue, snapshot.TemporalDatabaseNameDeclared,
	}, " ")
	for _, leaked := range []string{"secretpass", "user", "host.example", "credential-secret", "sk-inputsecret12345"} {
		if strings.Contains(encoded, leaked) {
			t.Errorf("snapshot leaked %q: %s", leaked, encoded)
		}
	}
	redactor := NewRedactor(input.secrets)
	if sanitized := redactor.Sanitize("failed with secretpass and credential-secret and sk-inputsecret12345"); strings.Contains(sanitized, "secretpass") || strings.Contains(sanitized, "credential-secret") || strings.Contains(sanitized, "sk-inputsecret12345") {
		t.Errorf("redactor missed env secrets: %s", sanitized)
	}
}
