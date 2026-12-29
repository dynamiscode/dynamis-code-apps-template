// Package verify builds the non-secret evidence report for the deployed AI
// verification harness. It never accepts release evidence, never opens the
// real-user AI activation gate, and never prints or persists credentials,
// tokens, connection strings, signed URLs, or provider secrets.
package verify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const ReportSchemaVersion = "dynamis-code.ai-verification-report/v1"

type Status string

const (
	StatusPass        Status = "pass"
	StatusFail        Status = "fail"
	StatusUnavailable Status = "unavailable"
	StatusLimited     Status = "limited"
)

type LookupEnv func(string) (string, bool)

type Check struct {
	ID          string   `json:"id"`
	Category    string   `json:"category"`
	Title       string   `json:"title"`
	Status      Status   `json:"status"`
	Observed    string   `json:"observed,omitempty"`
	NextSteps   []string `json:"nextSteps,omitempty"`
	Limitations []string `json:"limitations,omitempty"`
}

type Summary struct {
	Pass        int `json:"pass"`
	Fail        int `json:"fail"`
	Unavailable int `json:"unavailable"`
	Limited     int `json:"limited"`
}

type Classification struct {
	Configured bool `json:"configured"`
	Verified   bool `json:"verified"`
	Enabled    bool `json:"enabled"`
}

type ConfigSnapshot struct {
	AppDatabaseDriver                   string `json:"appDatabaseDriver"`
	AppDatabaseURLConfigured            bool   `json:"appDatabaseUrlConfigured"`
	AppDatabaseName                     string `json:"appDatabaseName,omitempty"`
	SQLitePathConfigured                bool   `json:"sqlitePathConfigured"`
	AppEncryptionKeyConfigured          bool   `json:"appEncryptionKeyConfigured"`
	ActivationGateOpen                  bool   `json:"activationGateOpen"`
	ActivationGateInvalid               bool   `json:"activationGateInvalid,omitempty"`
	RestoreReplayRequired               bool   `json:"restoreReplayRequired"`
	RestoreReplayTokenConfigured        bool   `json:"restoreReplayTokenConfigured"`
	AssistantWorkerURLConfigured        bool   `json:"assistantWorkerUrlConfigured"`
	AssistantWorkerCredentialConfigured bool   `json:"assistantWorkerCredentialConfigured"`
	TemporalAddressConfigured           bool   `json:"temporalAddressConfigured"`
	TemporalNamespace                   string `json:"temporalNamespace"`
	TemporalTaskQueue                   string `json:"temporalTaskQueue"`
	TemporalDatabaseNameDeclared        string `json:"temporalDatabaseNameDeclared,omitempty"`
}

type VersionObservation struct {
	Value  string `json:"value,omitempty"`
	Source string `json:"source"`
	Error  string `json:"error,omitempty"`
}

type Versions struct {
	App                VersionObservation `json:"app"`
	AssistantWorker    VersionObservation `json:"assistantWorker"`
	TemporalServer     VersionObservation `json:"temporalServer"`
	TemporalSchemaTool VersionObservation `json:"temporalSchemaTool"`
	TemporalGoSDK      VersionObservation `json:"temporalGoSdk"`
	AppDatabase        VersionObservation `json:"appDatabase"`
}

type AppHealthObservation struct {
	LiveStatus  int    `json:"liveStatus,omitempty"`
	ReadyStatus int    `json:"readyStatus,omitempty"`
	Failure     string `json:"failure,omitempty"`
}

type HTTPHealthObservation struct {
	StatusCode int    `json:"statusCode,omitempty"`
	Failure    string `json:"failure,omitempty"`
}

type TemporalObservation struct {
	ServerVersion      string `json:"serverVersion,omitempty"`
	NamespaceFound     bool   `json:"namespaceFound"`
	NamespaceState     string `json:"namespaceState,omitempty"`
	NamespaceRetention string `json:"namespaceRetention,omitempty"`
	Failure            string `json:"failure,omitempty"`
}

type DatabaseObservation struct {
	Driver           string `json:"driver,omitempty"`
	EngineVersion    string `json:"engineVersion,omitempty"`
	SchemaMigrations int    `json:"schemaMigrations,omitempty"`
	SchemaHead       string `json:"schemaHead,omitempty"`
	Failure          string `json:"failure,omitempty"`
}

type RecoveryObservation struct {
	RestoreReplayRequired bool   `json:"restoreReplayRequired"`
	RestoreReplayProven   bool   `json:"restoreReplayProven"`
	Unresolved            bool   `json:"unresolved"`
	PendingDeletions      int    `json:"pendingDeletions"`
	Tombstones            int    `json:"tombstones"`
	LastReplayedAt        string `json:"lastReplayedAt,omitempty"`
	Failure               string `json:"failure,omitempty"`
}

type ProviderSmokeObservation struct {
	Executed   bool   `json:"executed"`
	Succeeded  bool   `json:"succeeded"`
	Model      string `json:"model,omitempty"`
	StopReason string `json:"stopReason,omitempty"`
	Failure    string `json:"failure,omitempty"`
}

type Observations struct {
	LiveProbesEnabled      bool                      `json:"liveProbesEnabled"`
	ProviderSmokeRequested bool                      `json:"providerSmokeRequested"`
	AppHealth              *AppHealthObservation     `json:"appHealth,omitempty"`
	WorkerHealth           *HTTPHealthObservation    `json:"workerHealth,omitempty"`
	Temporal               *TemporalObservation      `json:"temporal,omitempty"`
	Database               *DatabaseObservation      `json:"database,omitempty"`
	Recovery               *RecoveryObservation      `json:"recovery,omitempty"`
	SchemaTool             *VersionObservation       `json:"schemaTool,omitempty"`
	ProviderSmoke          *ProviderSmokeObservation `json:"providerSmoke,omitempty"`
}

type Report struct {
	SchemaVersion           string         `json:"schemaVersion"`
	GeneratedAt             string         `json:"generatedAt"`
	ReleaseEvidenceAccepted bool           `json:"releaseEvidenceAccepted"`
	ActivationGateAction    string         `json:"activationGateAction"`
	Classification          Classification `json:"classification"`
	Configuration           ConfigSnapshot `json:"configuration"`
	Versions                Versions       `json:"versions"`
	Observations            Observations   `json:"observations"`
	Checks                  []Check        `json:"checks"`
	Summary                 Summary        `json:"summary"`
	Limitations             []string       `json:"limitations"`
}

func (r Report) HasFailures() bool { return r.Summary.Fail > 0 }

// Input is the parsed non-secret configuration plus probe-only values. The
// secret fields are never serialized into Report.
type Input struct {
	AppURL                        string
	DatabaseDriver                string
	DatabaseURL                   string
	SQLitePath                    string
	AppDatabaseName               string
	DatabaseConfigured            bool
	EncryptionKeyConfigured       bool
	ActivationGateOpen            bool
	ActivationGateInvalid         bool
	RestoreReplayRequired         bool
	RestoreReplayToken            string
	RestoreReplayTokenConfigured  bool
	WorkerURL                     string
	WorkerCredential              string
	WorkerURLConfigured           bool
	WorkerCredentialConfigured    bool
	TemporalAddress               string
	TemporalAddressConfigured     bool
	TemporalNamespace             string
	TemporalTaskQueue             string
	TemporalDatabaseNameDeclared  string
	AppVersionDeclared            string
	WorkerVersionDeclared         string
	TemporalVersionDeclared       string
	TemporalSchemaVersionDeclared string
	AppDatabaseVersionDeclared    string
	ProviderAPIKey                string
	ProviderModel                 string
	ProviderDisposableProject     bool
	secrets                       []string
}

func (i Input) AIConfigured() bool {
	return i.WorkerURLConfigured && i.WorkerCredentialConfigured && i.TemporalAddressConfigured
}

func (i Input) Snapshot() ConfigSnapshot {
	return ConfigSnapshot{
		AppDatabaseDriver:                   i.DatabaseDriver,
		AppDatabaseURLConfigured:            i.DatabaseURL != "",
		AppDatabaseName:                     i.AppDatabaseName,
		SQLitePathConfigured:                i.SQLitePath != "",
		AppEncryptionKeyConfigured:          i.EncryptionKeyConfigured,
		ActivationGateOpen:                  i.ActivationGateOpen,
		ActivationGateInvalid:               i.ActivationGateInvalid,
		RestoreReplayRequired:               i.RestoreReplayRequired,
		RestoreReplayTokenConfigured:        i.RestoreReplayTokenConfigured,
		AssistantWorkerURLConfigured:        i.WorkerURLConfigured,
		AssistantWorkerCredentialConfigured: i.WorkerCredentialConfigured,
		TemporalAddressConfigured:           i.TemporalAddressConfigured,
		TemporalNamespace:                   i.TemporalNamespace,
		TemporalTaskQueue:                   i.TemporalTaskQueue,
		TemporalDatabaseNameDeclared:        i.TemporalDatabaseNameDeclared,
	}
}

func ReadInput(lookup LookupEnv) Input {
	if lookup == nil {
		lookup = func(string) (string, bool) { return "", false }
	}
	get := func(key string) string {
		value, _ := lookup(key)
		return strings.TrimSpace(value)
	}
	boolField := func(key string) (bool, bool) {
		raw, ok := lookup(key)
		if !ok || strings.TrimSpace(raw) == "" {
			return false, false
		}
		value, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			return false, true
		}
		return value, false
	}
	driver := get("DATABASE_DRIVER")
	if driver == "" {
		driver = "sqlite"
	}
	databaseURL := get("DATABASE_URL")
	sqlitePath := get("SQLITE_PATH")
	if driver == "sqlite" && sqlitePath == "" {
		sqlitePath = "data/app.db"
	}
	activation, activationInvalid := boolField("AI_ACTIVATION_VERIFIED")
	restoreRequired, _ := boolField("AI_RESTORE_REPLAY_REQUIRED")
	disposableProject, _ := boolField("AI_VERIFY_PROVIDER_DISPOSABLE_PROJECT")

	namespace := get("TEMPORAL_NAMESPACE")
	if namespace == "" {
		namespace = "default"
	}
	taskQueue := get("TEMPORAL_TASK_QUEUE")
	if taskQueue == "" {
		taskQueue = "assistant-runs"
	}
	input := Input{
		AppURL:                        strings.TrimRight(get("AI_VERIFY_APP_URL"), "/"),
		DatabaseDriver:                driver,
		DatabaseURL:                   databaseURL,
		SQLitePath:                    sqlitePath,
		AppDatabaseName:               databaseName(databaseURL),
		DatabaseConfigured:            (driver == "sqlite" && sqlitePath != "") || (driver == "postgres" && databaseURL != ""),
		EncryptionKeyConfigured:       get("ENCRYPTION_KEY") != "" || get("WEBHOOK_ENCRYPTION_KEY") != "",
		ActivationGateOpen:            activation,
		ActivationGateInvalid:         activationInvalid,
		RestoreReplayRequired:         restoreRequired,
		RestoreReplayToken:            get("AI_RESTORE_REPLAY_TOKEN"),
		RestoreReplayTokenConfigured:  get("AI_RESTORE_REPLAY_TOKEN") != "",
		WorkerURL:                     strings.TrimRight(get("ASSISTANT_WORKER_URL"), "/"),
		WorkerCredential:              get("ASSISTANT_WORKER_SERVICE_CREDENTIAL"),
		TemporalAddress:               get("TEMPORAL_ADDRESS"),
		TemporalNamespace:             namespace,
		TemporalTaskQueue:             taskQueue,
		TemporalDatabaseNameDeclared:  get("AI_VERIFY_TEMPORAL_DATABASE_NAME"),
		AppVersionDeclared:            get("AI_VERIFY_APP_VERSION"),
		WorkerVersionDeclared:         get("AI_VERIFY_WORKER_VERSION"),
		TemporalVersionDeclared:       get("AI_VERIFY_TEMPORAL_VERSION"),
		TemporalSchemaVersionDeclared: get("AI_VERIFY_TEMPORAL_SCHEMA_VERSION"),
		AppDatabaseVersionDeclared:    get("AI_VERIFY_APP_DATABASE_VERSION"),
		ProviderAPIKey:                get("AI_VERIFY_PROVIDER_API_KEY"),
		ProviderModel:                 get("AI_VERIFY_PROVIDER_MODEL"),
		ProviderDisposableProject:     disposableProject,
	}
	input.WorkerURLConfigured = input.WorkerURL != ""
	input.WorkerCredentialConfigured = input.WorkerCredential != ""
	input.TemporalAddressConfigured = input.TemporalAddress != ""
	input.secrets = sensitiveValues(lookup)
	return input
}

func databaseName(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	// Keep only the database path segment; never keep credentials or query values.
	withoutQuery := raw
	if index := strings.IndexAny(withoutQuery, "?"); index >= 0 {
		withoutQuery = withoutQuery[:index]
	}
	if index := strings.LastIndex(withoutQuery, "/"); index >= 0 && index+1 < len(withoutQuery) {
		return withoutQuery[index+1:]
	}
	return ""
}

var sensitiveEnvNames = []string{
	"DATABASE_URL", "BOOTSTRAP_ADMIN_PASSWORD", "BOOTSTRAP_SETUP_TOKEN",
	"OIDC_CLIENT_SECRET", "MFA_ENCRYPTION_KEY", "SMTP_PASSWORD",
	"CLOUDFLARE_EMAIL_API_TOKEN", "ENCRYPTION_KEY", "WEBHOOK_ENCRYPTION_KEY",
	"OTEL_EXPORTER_OTLP_HEADERS", "AI_RESTORE_REPLAY_TOKEN",
	"ASSISTANT_WORKER_SERVICE_CREDENTIAL", "GO_UI_SERVICE_TOKEN",
	"PRIVATE_UI_SERVICE_CREDENTIAL", "AI_VERIFY_PROVIDER_API_KEY",
}

func sensitiveEnvName(name string) bool {
	upper := strings.ToUpper(name)
	for _, key := range sensitiveEnvNames {
		if upper == key {
			return true
		}
	}
	for _, marker := range []string{"PASSWORD", "SECRET", "TOKEN", "CREDENTIAL", "API_KEY"} {
		if strings.Contains(upper, marker) {
			return true
		}
	}
	return false
}

func sensitiveValues(lookup LookupEnv) []string {
	var values []string
	for _, name := range sensitiveEnvNames {
		if value, ok := lookup(name); ok {
			values = appendRedactedValue(values, value)
		}
	}
	return values
}

func secretsFromEnviron(environ []string) []string {
	var values []string
	for _, entry := range environ {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || !sensitiveEnvName(name) {
			continue
		}
		values = appendRedactedValue(values, value)
	}
	return values
}

func appendRedactedValue(values []string, value string) []string {
	value = strings.TrimSpace(value)
	values = appendUniqueSecret(values, value)
	if strings.Contains(value, "://") {
		if parsed, err := url.Parse(value); err == nil {
			if parsed.User != nil {
				if password, ok := parsed.User.Password(); ok {
					values = appendUniqueSecret(values, password)
				}
			}
			for key, entries := range parsed.Query() {
				if !queryKeySensitive(key) {
					continue
				}
				for _, entry := range entries {
					values = appendUniqueSecret(values, entry)
				}
			}
		}
	}
	return values
}

func appendUniqueSecret(values []string, value string) []string {
	value = strings.TrimSpace(value)
	if len(value) < 4 {
		return values
	}
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func queryKeySensitive(key string) bool {
	upper := strings.ToUpper(key)
	for _, marker := range []string{"TOKEN", "SECRET", "KEY", "SIGNATURE", "PASSWORD", "CREDENTIAL", "AUTH"} {
		if strings.Contains(upper, marker) {
			return true
		}
	}
	return false
}

type Redactor struct {
	secrets []string
}

func NewRedactor(values []string) *Redactor {
	unique := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if len(value) < 4 {
			continue
		}
		found := false
		for _, existing := range unique {
			if existing == value {
				found = true
				break
			}
		}
		if !found {
			unique = append(unique, value)
		}
	}
	sort.Slice(unique, func(i, j int) bool {
		if len(unique[i]) != len(unique[j]) {
			return len(unique[i]) > len(unique[j])
		}
		return unique[i] < unique[j]
	})
	return &Redactor{secrets: unique}
}

func (r *Redactor) Sanitize(value string) string {
	if value == "" {
		return value
	}
	for _, secret := range r.secrets {
		value = strings.ReplaceAll(value, secret, "[REDACTED]")
	}
	value = redactURLUserInfo(value)
	value = redactQuerySecrets(value)
	value = redactBearer(value)
	value = redactAssignments(value)
	value = redactOpenAIKeys(value)
	value = strings.Map(func(ch rune) rune {
		if ch == '\r' || ch == '\n' || ch == '\t' {
			return ' '
		}
		if unicode.IsControl(ch) {
			return -1
		}
		return ch
	}, value)
	return strings.Join(strings.Fields(value), " ")
}

var urlUserInfoPattern = regexp.MustCompile(`(?i)(postgres(?:ql)?|mysql|redis|https?)://([^/\s@]+)@`)

func redactURLUserInfo(value string) string {
	return urlUserInfoPattern.ReplaceAllString(value, "$1://[REDACTED]@")
}

var querySecretPattern = regexp.MustCompile(`(?i)([?&][^=&\s"']*(?:token|secret|key|signature|password|credential|auth)[^=&\s"']*=)([^&#\s"']*)`)

func redactQuerySecrets(value string) string {
	return querySecretPattern.ReplaceAllString(value, "$1[REDACTED]")
}

func redactBearer(value string) string {
	parts := strings.Fields(value)
	for index := 0; index+1 < len(parts); index++ {
		if strings.EqualFold(parts[index], "Bearer") {
			parts[index+1] = "[REDACTED]"
		}
	}
	return strings.Join(parts, " ")
}

func redactAssignments(value string) string {
	fields := strings.Fields(value)
	for index, field := range fields {
		key, _, found := strings.Cut(field, "=")
		if !found {
			key, _, found = strings.Cut(field, ":")
		}
		if !found {
			continue
		}
		upper := strings.ToUpper(strings.Trim(key, "\"'"))
		if strings.Contains(upper, "PASSWORD") || strings.Contains(upper, "SECRET") ||
			strings.Contains(upper, "TOKEN") || strings.Contains(upper, "API_KEY") ||
			strings.Contains(upper, "APIKEY") || strings.Contains(upper, "CREDENTIAL") {
			fields[index] = key + "=[REDACTED]"
		}
	}
	return strings.Join(fields, " ")
}

func redactOpenAIKeys(value string) string {
	var out strings.Builder
	for index := 0; index < len(value); {
		start := strings.Index(value[index:], "sk-")
		if start < 0 {
			out.WriteString(value[index:])
			break
		}
		start += index
		out.WriteString(value[index:start])
		end := start + 3
		for end < len(value) {
			ch := value[end]
			if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-' {
				end++
				continue
			}
			break
		}
		if end-start >= 8 {
			out.WriteString("[REDACTED]")
		} else {
			out.WriteString(value[start:end])
		}
		index = end
	}
	return out.String()
}

func sanitizeReport(report Report, redactor *Redactor) Report {
	sanitize := redactor.Sanitize
	report.ActivationGateAction = sanitize(report.ActivationGateAction)
	report.Configuration.AppDatabaseDriver = sanitize(report.Configuration.AppDatabaseDriver)
	report.Configuration.AppDatabaseName = sanitize(report.Configuration.AppDatabaseName)
	report.Configuration.TemporalNamespace = sanitize(report.Configuration.TemporalNamespace)
	report.Configuration.TemporalTaskQueue = sanitize(report.Configuration.TemporalTaskQueue)
	report.Configuration.TemporalDatabaseNameDeclared = sanitize(report.Configuration.TemporalDatabaseNameDeclared)
	report.Versions.App = sanitizeVersion(report.Versions.App, sanitize)
	report.Versions.AssistantWorker = sanitizeVersion(report.Versions.AssistantWorker, sanitize)
	report.Versions.TemporalServer = sanitizeVersion(report.Versions.TemporalServer, sanitize)
	report.Versions.TemporalSchemaTool = sanitizeVersion(report.Versions.TemporalSchemaTool, sanitize)
	report.Versions.TemporalGoSDK = sanitizeVersion(report.Versions.TemporalGoSDK, sanitize)
	report.Versions.AppDatabase = sanitizeVersion(report.Versions.AppDatabase, sanitize)
	if report.Observations.AppHealth != nil {
		report.Observations.AppHealth.Failure = sanitize(report.Observations.AppHealth.Failure)
	}
	if report.Observations.WorkerHealth != nil {
		report.Observations.WorkerHealth.Failure = sanitize(report.Observations.WorkerHealth.Failure)
	}
	if report.Observations.Temporal != nil {
		report.Observations.Temporal.ServerVersion = sanitize(report.Observations.Temporal.ServerVersion)
		report.Observations.Temporal.NamespaceState = sanitize(report.Observations.Temporal.NamespaceState)
		report.Observations.Temporal.NamespaceRetention = sanitize(report.Observations.Temporal.NamespaceRetention)
		report.Observations.Temporal.Failure = sanitize(report.Observations.Temporal.Failure)
	}
	if report.Observations.Database != nil {
		report.Observations.Database.Driver = sanitize(report.Observations.Database.Driver)
		report.Observations.Database.EngineVersion = sanitize(report.Observations.Database.EngineVersion)
		report.Observations.Database.SchemaHead = sanitize(report.Observations.Database.SchemaHead)
		report.Observations.Database.Failure = sanitize(report.Observations.Database.Failure)
	}
	if report.Observations.Recovery != nil {
		report.Observations.Recovery.LastReplayedAt = sanitize(report.Observations.Recovery.LastReplayedAt)
		report.Observations.Recovery.Failure = sanitize(report.Observations.Recovery.Failure)
	}
	if report.Observations.SchemaTool != nil {
		value := sanitizeVersion(*report.Observations.SchemaTool, sanitize)
		report.Observations.SchemaTool = &value
	}
	if report.Observations.ProviderSmoke != nil {
		report.Observations.ProviderSmoke.Model = sanitize(report.Observations.ProviderSmoke.Model)
		report.Observations.ProviderSmoke.StopReason = sanitize(report.Observations.ProviderSmoke.StopReason)
		report.Observations.ProviderSmoke.Failure = sanitize(report.Observations.ProviderSmoke.Failure)
	}
	for index := range report.Checks {
		check := &report.Checks[index]
		check.Observed = sanitize(check.Observed)
		for next := range check.NextSteps {
			check.NextSteps[next] = sanitize(check.NextSteps[next])
		}
		for limitation := range check.Limitations {
			check.Limitations[limitation] = sanitize(check.Limitations[limitation])
		}
	}
	for index := range report.Limitations {
		report.Limitations[index] = sanitize(report.Limitations[index])
	}
	report.GeneratedAt = sanitize(report.GeneratedAt)
	return report
}

func sanitizeVersion(version VersionObservation, sanitize func(string) string) VersionObservation {
	version.Value = sanitize(version.Value)
	version.Error = sanitize(version.Error)
	version.Source = sanitize(version.Source)
	return version
}

type Options struct {
	LookupEnv          LookupEnv
	Environ            []string
	Now                func() time.Time
	Timeout            time.Duration
	Live               bool
	ProviderSmoke      bool
	HTTPClient         *http.Client
	ProbeTemporal      func(context.Context, string, string) TemporalObservation
	ProbeDatabase      func(context.Context, Input) DatabaseProbeResult
	ProbeSchemaTool    func(context.Context) VersionObservation
	RunProviderSmoke   func(context.Context, Input, *http.Client) ProviderSmokeObservation
	TemporalSDKVersion string
}

type DatabaseProbeResult struct {
	Database DatabaseObservation
	Recovery RecoveryObservation
}

func Collect(ctx context.Context, opts Options) (Report, error) {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 10 * time.Second
	}
	input := ReadInput(opts.LookupEnv)
	observations := Observations{
		LiveProbesEnabled:      opts.Live,
		ProviderSmokeRequested: opts.ProviderSmoke,
	}
	if opts.Live {
		runLiveProbes(ctx, opts, input, &observations)
	}
	if opts.ProviderSmoke {
		runProviderSmoke(ctx, opts, input, &observations)
	}
	versions := buildVersions(opts, input, observations)
	report := Report{
		SchemaVersion:           ReportSchemaVersion,
		GeneratedAt:             opts.Now().UTC().Format(time.RFC3339),
		ReleaseEvidenceAccepted: false,
		ActivationGateAction:    "unchanged; this harness never opens the real-user AI activation gate",
		Classification:          classify(input),
		Configuration:           input.Snapshot(),
		Versions:                versions,
		Observations:            observations,
		Limitations:             harnessLimitations(),
	}
	report.Checks = buildChecks(opts, input, &observations, versions)
	report.Summary = summarize(report.Checks)
	secrets := append([]string(nil), input.secrets...)
	secrets = append(secrets, secretsFromEnviron(opts.Environ)...)
	redactor := NewRedactor(secrets)
	report = sanitizeReport(report, redactor)
	return report, nil
}

func classify(input Input) Classification {
	return Classification{
		Configured: input.AIConfigured(),
		Verified:   false,
		Enabled:    input.ActivationGateOpen,
	}
}

func harnessLimitations() []string {
	return []string{
		"This harness never accepts release evidence, never changes AI_ACTIVATION_VERIFIED, and never enables AI for real users.",
		"Passing checks only describe observations made by this command; they do not approve DCS-504 or prove provider, storage, or security guarantees beyond what was observed.",
		"Provider agreement, account, region, retention, pricing, spending-control, and user-notice checks require operator review and must be recorded outside this repository without secrets.",
		"Live probes are explicit operator opt-in, read-only, and never run by default or in CI. Provider smoke checks require a separate disposable OpenAI project and an explicit confirmation flag.",
		"Reports contain non-secret fields only and are redacted before rendering; never paste credentials, tokens, connection strings, signed URLs, or provider secrets into evidence.",
	}
}

func runLiveProbes(ctx context.Context, opts Options, input Input, observations *Observations) {
	client := opts.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	if input.AppURL != "" {
		probeCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
		observation := probeApp(probeCtx, client, input.AppURL)
		cancel()
		observations.AppHealth = &observation
	}
	if input.WorkerURL != "" {
		probeCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
		observation := probeWorker(probeCtx, client, input.WorkerURL)
		cancel()
		observations.WorkerHealth = &observation
	}
	if input.TemporalAddress != "" && opts.ProbeTemporal != nil {
		probeCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
		observation := opts.ProbeTemporal(probeCtx, input.TemporalAddress, input.TemporalNamespace)
		cancel()
		observations.Temporal = &observation
	}
	if input.DatabaseConfigured && opts.ProbeDatabase != nil {
		probeCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
		result := opts.ProbeDatabase(probeCtx, input)
		cancel()
		observations.Database = &result.Database
		observations.Recovery = &result.Recovery
	}
	if opts.ProbeSchemaTool != nil {
		probeCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
		observation := opts.ProbeSchemaTool(probeCtx)
		cancel()
		observations.SchemaTool = &observation
	}
}

func runProviderSmoke(ctx context.Context, opts Options, input Input, observations *Observations) {
	if !input.ProviderDisposableProject {
		observations.ProviderSmoke = &ProviderSmokeObservation{
			Failure: "explicit disposable project confirmation is required (AI_VERIFY_PROVIDER_DISPOSABLE_PROJECT=true)",
		}
		return
	}
	if input.ProviderAPIKey == "" || input.ProviderModel == "" {
		observations.ProviderSmoke = &ProviderSmokeObservation{
			Failure: "AI_VERIFY_PROVIDER_API_KEY and AI_VERIFY_PROVIDER_MODEL are required for explicit provider smoke",
		}
		return
	}
	if opts.RunProviderSmoke == nil {
		observations.ProviderSmoke = &ProviderSmokeObservation{Failure: "provider smoke probe is unavailable in this build"}
		return
	}
	probeCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	observation := opts.RunProviderSmoke(probeCtx, input, opts.HTTPClient)
	cancel()
	observations.ProviderSmoke = &observation
}

func probeApp(ctx context.Context, client *http.Client, baseURL string) AppHealthObservation {
	base := strings.TrimRight(baseURL, "/")
	live, err := probeStatus(ctx, client, base+"/health/live")
	if err != nil {
		return AppHealthObservation{Failure: "GET /health/live failed: " + err.Error()}
	}
	ready, err := probeStatus(ctx, client, base+"/health/ready")
	if err != nil {
		return AppHealthObservation{LiveStatus: live, Failure: "GET /health/ready failed: " + err.Error()}
	}
	return AppHealthObservation{LiveStatus: live, ReadyStatus: ready}
}

func probeWorker(ctx context.Context, client *http.Client, baseURL string) HTTPHealthObservation {
	status, err := probeStatus(ctx, client, strings.TrimRight(baseURL, "/")+"/healthz")
	if err != nil {
		return HTTPHealthObservation{Failure: "GET /healthz failed: " + err.Error()}
	}
	return HTTPHealthObservation{StatusCode: status}
}

func probeStatus(ctx context.Context, client *http.Client, target string) (int, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, err
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	return response.StatusCode, nil
}

func buildVersions(opts Options, input Input, observations Observations) Versions {
	versions := Versions{
		App:             declaredVersion(input.AppVersionDeclared),
		AssistantWorker: declaredVersion(input.WorkerVersionDeclared),
	}
	if observations.Temporal != nil && observations.Temporal.ServerVersion != "" {
		versions.TemporalServer = VersionObservation{Value: observations.Temporal.ServerVersion, Source: "observed"}
	} else {
		versions.TemporalServer = declaredVersion(input.TemporalVersionDeclared)
	}
	if observations.SchemaTool != nil && observations.SchemaTool.Value != "" {
		versions.TemporalSchemaTool = VersionObservation{Value: observations.SchemaTool.Value, Source: "observed"}
	} else {
		versions.TemporalSchemaTool = declaredVersion(input.TemporalSchemaVersionDeclared)
	}
	if observations.Database != nil && observations.Database.EngineVersion != "" {
		versions.AppDatabase = VersionObservation{Value: observations.Database.EngineVersion, Source: "observed"}
	} else {
		versions.AppDatabase = declaredVersion(input.AppDatabaseVersionDeclared)
	}
	sdk := strings.TrimSpace(opts.TemporalSDKVersion)
	if sdk == "" {
		sdk = linkedTemporalSDKVersion()
	}
	if sdk != "" {
		versions.TemporalGoSDK = VersionObservation{Value: sdk, Source: "observed"}
	} else {
		versions.TemporalGoSDK = VersionObservation{Source: "unavailable"}
	}
	return versions
}

func declaredVersion(value string) VersionObservation {
	value = strings.TrimSpace(value)
	if value == "" {
		return VersionObservation{Source: "unavailable"}
	}
	return VersionObservation{Value: value, Source: "declared"}
}

func linkedTemporalSDKVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, dependency := range info.Deps {
		if dependency.Path == "go.temporal.io/sdk" {
			return dependency.Version
		}
	}
	return ""
}

func summarize(checks []Check) Summary {
	var summary Summary
	for _, check := range checks {
		switch check.Status {
		case StatusPass:
			summary.Pass++
		case StatusFail:
			summary.Fail++
		case StatusUnavailable:
			summary.Unavailable++
		case StatusLimited:
			summary.Limited++
		}
	}
	return summary
}

func newCheck(id, category, title string, status Status, observed string, nextSteps ...string) Check {
	return Check{ID: id, Category: category, Title: title, Status: status, Observed: observed, NextSteps: nextSteps}
}

func withLimitations(check Check, limitations ...string) Check {
	check.Limitations = append(check.Limitations, limitations...)
	return check
}

func buildChecks(opts Options, input Input, observations *Observations, versions Versions) []Check {
	checks := []Check{
		activationGateCheck(input),
		disabledDeploymentCheck(input, observations),
		appVersionCheck(input),
		workerVersionCheck(input, observations),
		temporalVersionCheck(input, observations),
		schemaToolVersionCheck(input, observations),
		sdkVersionCheck(versions),
		appDatabaseVersionCheck(input, observations),
		namespaceSeparationCheck(input, observations),
		databaseSeparationCheck(input),
		workerSeparationCheck(input),
		restoreReplayCheck(input, observations),
		appBackupCheck(),
		temporalBackupCheck(),
		retentionDeletionCheck(),
		restartAmbiguousCheck(),
		workerServiceAuthCheck(input),
		liveAuthorizationCheck(),
		isolationCheck(),
		approvalGrantRevocationCheck(),
		budgetControlsCheck(),
		openAIAgreementCheck(),
		openAIAccountCheck(),
		openAIRegionCheck(),
		openAIDataHandlingCheck(),
		openAIRetentionCheck(),
		openAIModelAccessCheck(observations),
		openAIPricingCheck(),
		openAISpendingControlsCheck(),
		openAIUserNoticeCheck(),
		providerSmokeCheck(observations),
		browserSmokeCheck(),
	}
	return checks
}

func activationGateCheck(input Input) Check {
	if input.ActivationGateInvalid {
		return newCheck("ai.activation-gate-closed", "activation", "Real-user AI activation gate defaults closed",
			StatusFail, "AI_ACTIVATION_VERIFIED is not a boolean; application configuration validation would reject it",
			"Set AI_ACTIVATION_VERIFIED=false (or unset it) until DCS-504 evidence is accepted.")
	}
	if input.ActivationGateOpen {
		return newCheck("ai.activation-gate-closed", "activation", "Real-user AI activation gate defaults closed",
			StatusFail, "AI_ACTIVATION_VERIFIED=true; the installation activation gate is open for real users",
			"Set AI_ACTIVATION_VERIFIED=false until the owner has run and accepted DCS-504 verification.",
			"This harness does not accept release evidence or open the activation gate.")
	}
	return newCheck("ai.activation-gate-closed", "activation", "Real-user AI activation gate defaults closed",
		StatusPass, "AI_ACTIVATION_VERIFIED is unset or false; the installation activation gate is closed for real users")
}

func disabledDeploymentCheck(input Input, observations *Observations) Check {
	const id = "ai.disabled-deployment-usable"
	const title = "AI-disabled deployment remains usable"
	if observations.AppHealth == nil {
		if !observations.LiveProbesEnabled {
			return newCheck(id, "deployment", title, StatusUnavailable,
				"live probes were not requested; no running app was observed",
				"Set AI_VERIFY_APP_URL to the deployed app origin and run: go run ./cmd/assistant-verify -live -format markdown",
				"With AI worker/Temporal variables unset, check /health/live and /health/ready and complete an ordinary browser journey using disposable data.")
		}
		return newCheck(id, "deployment", title, StatusUnavailable,
			"AI_VERIFY_APP_URL is not set; no running app was observed",
			"Set AI_VERIFY_APP_URL to the deployed app origin and rerun with -live.")
	}
	if observations.AppHealth.Failure != "" {
		return newCheck(id, "deployment", title, StatusFail,
			"app health probe failed: "+observations.AppHealth.Failure,
			"Check the deployed app URL, readiness database connectivity, and service logs, then rerun -live.")
	}
	if observations.AppHealth.LiveStatus != http.StatusOK || observations.AppHealth.ReadyStatus != http.StatusOK {
		return newCheck(id, "deployment", title, StatusFail,
			fmt.Sprintf("GET /health/live returned %d and GET /health/ready returned %d", observations.AppHealth.LiveStatus, observations.AppHealth.ReadyStatus),
			"Resolve liveness or database readiness before recording deployment evidence.")
	}
	if input.WorkerURLConfigured || input.WorkerCredentialConfigured || input.TemporalAddressConfigured {
		return withLimitations(newCheck(id, "deployment", title, StatusLimited,
			"app /health/live=200 and /health/ready=200 while at least one AI worker or Temporal setting is present",
			"Repeat this check on an AI-disabled deployment (worker URL, worker credential, and Temporal address unset) to prove ordinary use does not require AI services."),
			"Health probes do not exercise every browser journey; complete the browser smoke and manual journey steps in the runbook.")
	}
	return withLimitations(newCheck(id, "deployment", title, StatusPass,
		"app /health/live=200 and /health/ready=200 with AI worker and Temporal configuration absent",
	),
		"HTTP health probes do not replace the ordinary browser smoke journey with disposable data.")
}

func appVersionCheck(input Input) Check {
	const id = "versions.app"
	const title = "Application version recorded"
	if input.AppVersionDeclared == "" {
		return newCheck(id, "versions", title, StatusUnavailable,
			"no application version was declared or observed",
			"Record the deployed app image/release version in AI_VERIFY_APP_VERSION (from the OCI version/revision labels) and rerun.")
	}
	return newCheck(id, "versions", title, StatusLimited,
		"declared application version "+input.AppVersionDeclared+" (operator-supplied; not independently observed)",
		"Confirm the deployed app image label or release commit matches this declared version before recording it in DCS-504.")
}

func workerVersionCheck(input Input, observations *Observations) Check {
	const id = "versions.assistant-worker"
	const title = "Assistant worker version and reachability recorded"
	if !input.WorkerURLConfigured && !input.TemporalAddressConfigured {
		return newCheck(id, "versions", title, StatusUnavailable,
			"assistant worker and Temporal are not configured in this deployment",
			"Deploy the optional assistant worker and Temporal for DCS-504 verification, then rerun with worker/Temporal configuration.")
	}
	if observations.WorkerHealth != nil && observations.WorkerHealth.Failure != "" {
		return newCheck(id, "versions", title, StatusFail,
			"assistant worker health probe failed: "+observations.WorkerHealth.Failure,
			"Verify ASSISTANT_WORKER_URL points to the deployed private worker and its /healthz endpoint is reachable, then rerun -live.")
	}
	if observations.WorkerHealth == nil {
		if input.WorkerVersionDeclared != "" {
			return newCheck(id, "versions", title, StatusLimited,
				"declared worker version "+input.WorkerVersionDeclared+" (operator-supplied; not observed)",
				"Run with -live and ASSISTANT_WORKER_URL to observe /healthz, and confirm the deployed worker revision from deployment metadata.")
		}
		return newCheck(id, "versions", title, StatusUnavailable,
			"assistant worker reachability and version were not observed",
			"Set ASSISTANT_WORKER_URL and AI_VERIFY_WORKER_VERSION, then run with -live.")
	}
	if observations.WorkerHealth.StatusCode != http.StatusOK {
		return newCheck(id, "versions", title, StatusFail,
			fmt.Sprintf("GET /healthz returned %d", observations.WorkerHealth.StatusCode),
			"Inspect the deployed assistant worker health and logs, then rerun -live.")
	}
	observed := "assistant worker /healthz returned 200"
	next := "Confirm and record the deployed worker image/revision from deployment metadata."
	if input.WorkerVersionDeclared != "" {
		observed += "; declared version " + input.WorkerVersionDeclared + " (operator-supplied)"
	} else {
		next = "Set AI_VERIFY_WORKER_VERSION from the deployed worker image/revision, then rerun."
	}
	return newCheck(id, "versions", title, StatusLimited, observed, next)
}

func temporalVersionCheck(input Input, observations *Observations) Check {
	const id = "versions.temporal-server"
	const title = "Temporal server version recorded"
	if observations.Temporal != nil && observations.Temporal.Failure != "" {
		return newCheck(id, "versions", title, StatusFail,
			"Temporal probe failed: "+observations.Temporal.Failure,
			"Verify TEMPORAL_ADDRESS and network access to the deployed Temporal frontend, then rerun -live.")
	}
	if observations.Temporal != nil && observations.Temporal.ServerVersion != "" {
		return withLimitations(newCheck(id, "versions", title, StatusPass,
			"Temporal server version "+observations.Temporal.ServerVersion+" observed via GetSystemInfo",
		), "Compatibility with the schema tool, Go SDK, and PostgreSQL version still requires documented review.")
	}
	if input.TemporalVersionDeclared != "" {
		return newCheck(id, "versions", title, StatusLimited,
			"declared Temporal server version "+input.TemporalVersionDeclared+" (operator-supplied; not observed)",
			"Run with -live and TEMPORAL_ADDRESS to observe GetSystemInfo, or confirm the deployed server version from deployment metadata.")
	}
	return newCheck(id, "versions", title, StatusUnavailable,
		"Temporal server version was not observed or declared",
		"Set TEMPORAL_ADDRESS and run with -live, or provide the deployed version in AI_VERIFY_TEMPORAL_VERSION.")
}

func schemaToolVersionCheck(input Input, observations *Observations) Check {
	const id = "versions.temporal-schema-tool"
	const title = "Temporal schema tool version recorded"
	if observations.SchemaTool != nil {
		if observations.SchemaTool.Value != "" {
			return withLimitations(newCheck(id, "versions", title, StatusPass,
				"Temporal schema tool version "+observations.SchemaTool.Value+" observed via --version",
			), "Confirm the schema tool matches the selected Temporal server compatibility review.")
		}
		if input.TemporalSchemaVersionDeclared == "" && observations.SchemaTool.Error != "" {
			return newCheck(id, "versions", title, StatusUnavailable,
				"schema tool version not observed: "+observations.SchemaTool.Error,
				"Install the matching temporal-schema or temporal CLI in PATH, or record AI_VERIFY_TEMPORAL_SCHEMA_VERSION from the deployment metadata.")
		}
	}
	if input.TemporalSchemaVersionDeclared != "" {
		return newCheck(id, "versions", title, StatusLimited,
			"declared Temporal schema tool version "+input.TemporalSchemaVersionDeclared+" (operator-supplied; not observed)",
			"Run with -live on a host containing the schema tool, or confirm the deployed schema tool version from deployment metadata.")
	}
	return newCheck(id, "versions", title, StatusUnavailable,
		"Temporal schema tool version was not observed or declared",
		"Run with -live where the temporal-schema or temporal CLI is in PATH, or set AI_VERIFY_TEMPORAL_SCHEMA_VERSION.")
}

func sdkVersionCheck(versions Versions) Check {
	const id = "versions.temporal-go-sdk"
	const title = "Temporal Go SDK version recorded"
	if versions.TemporalGoSDK.Value == "" {
		return newCheck(id, "versions", title, StatusUnavailable,
			"Temporal Go SDK version was not found in build metadata",
			"Build with module metadata and record the go.temporal.io/sdk version linked into the deployed worker.")
	}
	return withLimitations(newCheck(id, "versions", title, StatusPass,
		"go.temporal.io/sdk "+versions.TemporalGoSDK.Value+" linked into this verification binary",
	), "This observes the verification binary, not the deployed worker; confirm the worker build uses the same pinned SDK version.")
}

func appDatabaseVersionCheck(input Input, observations *Observations) Check {
	const id = "versions.app-database"
	const title = "Application database version and schema recorded"
	if observations.Database != nil {
		if observations.Database.Failure != "" {
			return newCheck(id, "versions", title, StatusFail,
				"database probe failed: "+observations.Database.Failure,
				"Verify DATABASE_DRIVER/SQLITE_PATH or DATABASE_URL read access and rerun -live without exposing connection strings.")
		}
		if observations.Database.EngineVersion != "" {
			observed := fmt.Sprintf("database driver %s, engine version %s", input.DatabaseDriver, observations.Database.EngineVersion)
			if observations.Database.SchemaHead != "" {
				observed += fmt.Sprintf(", schema migrations %d, head %s", observations.Database.SchemaMigrations, observations.Database.SchemaHead)
			}
			return withLimitations(newCheck(id, "versions", title, StatusPass, observed), "Version and migration history are recorded; encrypted backup/restore and deletion evidence are checked separately.")
		}
	}
	if input.AppDatabaseVersionDeclared != "" {
		return newCheck(id, "versions", title, StatusLimited,
			"declared application database version "+input.AppDatabaseVersionDeclared+" (operator-supplied; not observed)",
			"Run with -live to query the deployed database engine version and schema migration head.")
	}
	return newCheck(id, "versions", title, StatusUnavailable,
		"application database version was not observed or declared",
		"Run with -live and the deployment database configuration to observe the engine version and migration head.")
}

func namespaceSeparationCheck(input Input, observations *Observations) Check {
	const id = "topology.temporal-namespace-separated"
	const title = "Temporal verification namespace is dedicated"
	if !input.TemporalAddressConfigured {
		return newCheck(id, "topology", title, StatusUnavailable,
			"TEMPORAL_ADDRESS is not configured; an AI-disabled deployment needs no Temporal service",
			"Deploy Temporal separately for DCS-504 and set TEMPORAL_ADDRESS plus a dedicated non-default TEMPORAL_NAMESPACE.")
	}
	if observations.Temporal != nil && observations.Temporal.Failure != "" {
		return newCheck(id, "topology", title, StatusFail,
			"Temporal probe failed: "+observations.Temporal.Failure,
			"Verify Temporal connectivity and namespace configuration, then rerun -live.")
	}
	if input.TemporalNamespace == "" || input.TemporalNamespace == "default" {
		return newCheck(id, "topology", title, StatusFail,
			fmt.Sprintf("TEMPORAL_NAMESPACE is %q", input.TemporalNamespace),
			"Create and use a dedicated verification Temporal namespace instead of default.")
	}
	if observations.Temporal != nil && observations.Temporal.NamespaceFound {
		return withLimitations(newCheck(id, "topology", title, StatusLimited,
			fmt.Sprintf("namespace %q exists via DescribeNamespace; state=%s retention=%s", input.TemporalNamespace, observations.Temporal.NamespaceState, observations.Temporal.NamespaceRetention),
			"Confirm the namespace is reserved for verification and record temporal retention/backup evidence separately."),
			"Namespace presence is observed; Temporal database encryption, backup, and delete/restore guarantees are not established by this check.")
	}
	return newCheck(id, "topology", title, StatusLimited,
		"non-default namespace "+input.TemporalNamespace+" is configured (operator-declared; not observed)",
		"Run with -live and TEMPORAL_ADDRESS to observe the namespace via DescribeNamespace.")
}

func databaseSeparationCheck(input Input) Check {
	const id = "topology.temporal-database-separated"
	const title = "Temporal persistence is separate from the application database"
	if !input.TemporalAddressConfigured {
		return newCheck(id, "topology", title, StatusUnavailable,
			"TEMPORAL_ADDRESS is not configured; an AI-disabled deployment needs no Temporal persistence",
			"Deploy Temporal with its own PostgreSQL database and credentials separate from the application database.")
	}
	if input.DatabaseDriver == "sqlite" {
		return withLimitations(newCheck(id, "topology", title, StatusLimited,
			"application uses SQLite; Temporal requires a separate PostgreSQL persistence deployment",
			"Record the Temporal PostgreSQL instance, database, and credential separation in deployment configuration and evidence."),
			"Separate SQLite/PostgreSQL engines do not prove Temporal persistence durability, encryption, or backup/restore.")
	}
	if input.DatabaseDriver != "postgres" {
		return newCheck(id, "topology", title, StatusUnavailable,
			"unsupported or unknown DATABASE_DRIVER "+input.DatabaseDriver,
			"Set DATABASE_DRIVER to sqlite or postgres and rerun.")
	}
	if input.TemporalDatabaseNameDeclared == "" {
		return newCheck(id, "topology", title, StatusUnavailable,
			"application uses PostgreSQL; Temporal database name was not declared",
			"Record the Temporal PostgreSQL database name (not credentials) in AI_VERIFY_TEMPORAL_DATABASE_NAME and confirm separate schema/credentials.")
	}
	if input.AppDatabaseName != "" && input.TemporalDatabaseNameDeclared == input.AppDatabaseName {
		return newCheck(id, "topology", title, StatusFail,
			"application and Temporal declare the same PostgreSQL database name "+input.AppDatabaseName,
			"Create separate PostgreSQL databases and credentials for the application and Temporal persistence.")
	}
	return newCheck(id, "topology", title, StatusLimited,
		"application database and declared Temporal database name differ (operator-declared; not observed)",
		"Confirm separate database schemas and credentials in the Temporal deployment configuration, then record non-secret topology evidence.")
}

func workerSeparationCheck(input Input) Check {
	const id = "topology.assistant-worker-separated"
	const title = "Assistant worker is configured as a separate service"
	if !input.WorkerURLConfigured && !input.TemporalAddressConfigured && !input.WorkerCredentialConfigured {
		return newCheck(id, "topology", title, StatusUnavailable,
			"AI assistant worker is not configured (expected for an AI-disabled deployment)",
			"Deploy the separately deployed assistant worker with a dedicated service credential for DCS-504 verification.")
	}
	if !input.AIConfigured() {
		return newCheck(id, "topology", title, StatusFail,
			"AI deployment is partially configured; worker URL, worker service credential, or Temporal address is missing",
			"Set ASSISTANT_WORKER_URL, ASSISTANT_WORKER_SERVICE_CREDENTIAL, and TEMPORAL_ADDRESS for the separate worker deployment.")
	}
	return newCheck(id, "topology", title, StatusLimited,
		"assistant worker URL, dedicated service credential, and Temporal address are configured (values omitted)",
		"Confirm the worker and Temporal are deployed as separate services on private networking, then exercise actor-bound auth in the deployed environment.")
}

func restoreReplayCheck(input Input, observations *Observations) Check {
	const id = "recovery.restore-replay-gate"
	const title = "Restore-time deletion replay gate and recovery state"
	if observations.Recovery != nil {
		if observations.Recovery.Failure != "" {
			return newCheck(id, "recovery", title, StatusFail,
				"recovery-state probe failed: "+observations.Recovery.Failure,
				"Verify database read access and rerun -live without exposing connection strings.")
		}
		observed := fmt.Sprintf("restoreReplayRequired=%t replayProven=%t unresolved=%t pendingDeletions=%d tombstones=%d",
			observations.Recovery.RestoreReplayRequired, observations.Recovery.RestoreReplayProven,
			observations.Recovery.Unresolved, observations.Recovery.PendingDeletions, observations.Recovery.Tombstones)
		if observations.Recovery.RestoreReplayRequired && !observations.Recovery.RestoreReplayProven {
			return newCheck(id, "recovery", title, StatusFail, observed,
				"Run cmd/assistant-maintenance replay-tombstones with the operator tombstone journal and the configured replay token before enabling AI.")
		}
		if observations.Recovery.Unresolved {
			return newCheck(id, "recovery", title, StatusFail, observed,
				"Do not start workers or enable AI; resolve restore replay proof first.")
		}
		if observations.Recovery.PendingDeletions > 0 {
			return newCheck(id, "recovery", title, StatusLimited, observed,
				"Run go run ./cmd/assistant-maintenance reconcile until pending deletions resolve, then rerun -live.")
		}
		return withLimitations(newCheck(id, "recovery", title, StatusPass, observed), "Current recovery state is observed; restore-time deletion replay and no-revival behavior still require the operator restore test.")
	}
	if !observations.LiveProbesEnabled {
		return newCheck(id, "recovery", title, StatusUnavailable,
			"live database recovery state was not observed",
			"Run with -live and database configuration to observe recovery-state, then perform the backup/restore replay procedure in docs/operations/operations.md.")
	}
	return newCheck(id, "recovery", title, StatusUnavailable,
		"no database recovery state was observed (database not configured or probe unavailable)",
		"Configure the deployment database and rerun -live, or run go run ./cmd/assistant-maintenance recovery-state in the deployment.")
}

func appBackupCheck() Check {
	const id = "recovery.app-backup-encrypted"
	const title = "Application database encrypted backup and isolated restore verified"
	return newCheck(id, "backup", title, StatusUnavailable,
		"not observed by this harness; no backup or restore was executed",
		"Run the documented backup verification with cmd/dbtool backup against a disposable copy and restore into an isolated empty database; verify SHA-256 manifest, max-age, migration history, encryption at rest, and restore-time deletion replay.",
		"Record the backup timestamp, encrypted storage location (non-secret), manifest verification result, restore target, and any failures; never record connection strings or keys.")
}

func temporalBackupCheck() Check {
	const id = "recovery.temporal-backup-encrypted"
	const title = "Temporal persistence encrypted backup and restore verified"
	return newCheck(id, "backup", title, StatusUnavailable,
		"not observed by this harness; no Temporal database backup or restore was executed",
		"Back up the Temporal PostgreSQL persistence database with its matching schema tool version, verify encryption and retention, restore into an isolated database, and confirm namespace/workflow history recovery.",
		"Record actual Temporal server, schema tool, and PostgreSQL versions plus failed or unavailable restore checks; never record credentials.")
}

func retentionDeletionCheck() Check {
	const id = "recovery.retention-deletion-tombstones"
	const title = "Retention, deletion, tombstone replay, and no-revival behavior verified"
	return newCheck(id, "recovery", title, StatusUnavailable,
		"not exercised by this harness",
		"Use disposable workspace data to test 90-day inactivity expiry, user deletion, membership removal, and workspace deletion; confirm pending deletions reconcile and content is removed only after known terminal outcomes.",
		"Run go run ./cmd/assistant-maintenance export-tombstones -file <journal>, restore an old backup into isolation with AI_RESTORE_REPLAY_REQUIRED=true and a fresh replay token, replay the journal, and confirm deleted conversations do not revive.",
		"Record observed outcomes and limitations; never claim immediate backup or provider deletion.")
}

func restartAmbiguousCheck() Check {
	const id = "recovery.restart-ambiguous-outcome"
	const title = "Restart and ambiguous-outcome reconciliation verified"
	return newCheck(id, "recovery", title, StatusUnavailable,
		"not exercised by this harness",
		"Run focused deterministic tests: go test ./internal/assistant/... ./internal/workspaceai/... ./internal/uiapi/...",
		"In the deployed environment with a disposable workspace, restart the assistant worker and Temporal during an in-flight run and confirm persisted state reconnects, unknown external outcomes stay held without blind retry, and budget reservations reconcile or remain held.",
		"Keep AI disabled for real users until all recovery checks are recorded and accepted.")
}

func workerServiceAuthCheck(input Input) Check {
	const id = "security.worker-service-auth"
	const title = "Actor-bound worker service authentication and delegation verified"
	if !input.AIConfigured() {
		return newCheck(id, "security", title, StatusUnavailable,
			"AI worker/Temporal configuration is absent (AI-disabled deployment)",
			"Deploy the assistant worker with a dedicated service credential for verification, then run the actor/workspace/run delegation checks in the runbook.",
			"Run focused tests: go test ./internal/assistant/... ./internal/uiapi/...")
	}
	if !input.WorkerCredentialConfigured {
		return newCheck(id, "security", title, StatusFail,
			"ASSISTANT_WORKER_URL is configured without ASSISTANT_WORKER_SERVICE_CREDENTIAL",
			"Configure the dedicated service credential through the deployment secret store; never print or commit it.")
	}
	return newCheck(id, "security", title, StatusLimited,
		"worker URL and dedicated service credential are configured (secret omitted); authentication and delegation were not exercised",
		"Verify backend-issued actor/workspace/run delegation expiry, same-session renewal, revocation, replay protection, and audit using disposable workspace data and the runbook.",
		"Run focused tests: go test ./internal/assistant/... ./internal/uiapi/...")
}

func liveAuthorizationCheck() Check {
	return newCheck("security.live-authorization", "security", "Live user authorization and current permission rechecks verified",
		StatusUnavailable, "not observed by this harness",
		"With disposable workspaces and two users, verify current membership, role permission, revoked membership, disabled AI, and model/tool policy checks on every protected operation and tool dispatch.",
		"Run focused tests: go test ./internal/assistant/... ./internal/workspaceai/...",
		"Record actual observed outcomes; do not enable real-user AI to run this check.")
}

func isolationCheck() Check {
	return newCheck("security.workspace-isolation", "security", "Cross-workspace conversation and tool isolation verified",
		StatusUnavailable, "not observed by this harness",
		"Using disposable workspaces with separate users and records, verify cross-workspace reads/writes and reference resolution are denied and cannot disclose another workspace's data.",
		"Run focused tests: go test ./internal/assistant/... ./internal/uiapi/...")
}

func approvalGrantRevocationCheck() Check {
	return newCheck("security.approval-grant-revocation", "security", "Approval binding and grant revocation verified",
		StatusUnavailable, "not observed by this harness",
		"Using disposable data, verify Require approval default, exact argument/state binding, changed-action reapproval, and that revoking AI access, membership, role, Auto/Unrestricted grants, or stopping a run cancels pending approvals without revival.",
		"Run focused tests: go test ./internal/assistant/... ./internal/workspaceai/... ./internal/uiapi/...",
		"Confirm no ADR 0030 exception is enabled; destructive approvals remain mandatory.")
}

func budgetControlsCheck() Check {
	return newCheck("security.budget-controls", "security", "Workspace and per-user budget controls verified",
		StatusUnavailable, "not observed by this harness",
		"Use deterministic tests and a disposable workspace to verify the documented defaults (USD 50/workspace and USD 10/user per UTC month, 20/100 requests per minute, 4,096 output tokens), fail-closed pricing, atomic reservations, held unknown overages, and owner-lowerable caps.",
		"Run focused tests without real provider calls: go test ./internal/workspaceai/... ./internal/assistant/...",
		"Never run real-money tests by default; provider billing stays a second boundary with delayed/unknown overage risk.")
}

func openAIAgreementCheck() Check {
	return newCheck("provider.openai.agreement", "provider", "OpenAI agreement and data-processing terms reviewed",
		StatusUnavailable, "not observed by this harness",
		"Review the actual signed agreement/data-processing terms for the account and record non-secret account/organization identifiers and review date in DCS-504 evidence.",
		"Never paste API keys, contract secrets, or credentials into tickets, reports, or the repository.")
}

func openAIAccountCheck() Check {
	return newCheck("provider.openai.account", "provider", "OpenAI account and separate project configuration reviewed",
		StatusUnavailable, "not observed by this harness",
		"Confirm the organization/account, billing owner, project separation (verification uses a disposable project), and project access/spend controls.",
		"Record non-secret account/project names and review date; never record credentials.")
}

func openAIRegionCheck() Check {
	return newCheck("provider.openai.region", "provider", "OpenAI processing region and data residency reviewed",
		StatusUnavailable, "not observed by this harness",
		"Confirm the actual processing region/data residency setting for the workspace account and record the approved region in DCS-504 evidence.")
}

func openAIDataHandlingCheck() Check {
	return newCheck("provider.openai.data-handling", "provider", "OpenAI data handling and allowed data classes reviewed",
		StatusUnavailable, "not observed by this harness",
		"Confirm the provider adapter uses Responses API foreground streaming with store=false and no hosted shell, remote MCP, file uploads, web search, or background mode.",
		"Review allowed data classes (user prompts and minimum necessary authorized text fields only), confirm no credentials/secrets/raw files/hidden fields, and record the customer notice.")
}

func openAIRetentionCheck() Check {
	return newCheck("provider.openai.retention", "provider", "OpenAI provider retention and deletion disclosed",
		StatusUnavailable, "not observed by this harness",
		"Confirm the actual account retention settings and contract; OpenAI default abuse-monitoring retention may be up to 30 days. Do not claim zero retention unless Zero Data Retention or Modified Abuse Monitoring entitlement is separately approved and evidenced.",
		"Record retention findings, provider-log deletion limits, and backup-retention limits in DCS-504 evidence.")
}

func openAIModelAccessCheck(observations *Observations) Check {
	const id = "provider.openai.model-access"
	const title = "OpenAI approved model access verified"
	if observations.ProviderSmoke != nil && observations.ProviderSmoke.Failure != "" {
		return newCheck(id, "provider", title, StatusFail,
			"provider smoke did not verify model access: "+observations.ProviderSmoke.Failure,
			"Check the separate disposable project credential, model identifier, and account model access, then rerun -provider-smoke.")
	}
	if observations.ProviderSmoke != nil && observations.ProviderSmoke.Succeeded {
		return withLimitations(newCheck(id, "provider", title, StatusPass,
			"synthetic provider request succeeded with model "+observations.ProviderSmoke.Model+" (stopReason="+observations.ProviderSmoke.StopReason+")",
		), "Model access is observed at one time; this does not establish pricing, limits, reasoning features, or ongoing availability.")
	}
	return newCheck(id, "provider", title, StatusUnavailable,
		"model access was not observed; no provider request was sent",
		"Run explicitly with -provider-smoke against a separate disposable OpenAI project, or verify the approved model and reasoning capabilities in the OpenAI account and record the evidence without secrets.",
		"Configure the verified workspace model allowlist and pricing before activation.")
}

func openAIPricingCheck() Check {
	return newCheck("provider.openai.pricing", "provider", "Approved model pricing and limits recorded",
		StatusUnavailable, "not observed by this harness",
		"Record current approved input/output prices, context/output limits, and enabled billed features from the provider catalog for each workspace-allowed model; fail closed when any bound or price is unknown.")
}

func openAISpendingControlsCheck() Check {
	return newCheck("provider.openai.spending-controls", "provider", "OpenAI project spending controls configured",
		StatusUnavailable, "not observed by this harness",
		"Configure OpenAI project budget/rate limits as a second boundary and confirm invoice/billing settings; providers may bill beyond local caps when outcomes or prices are uncertain.",
		"Verify workspace USD 50 and user USD 10 monthly caps, 20/100 requests per minute, and 4,096 output tokens, with UTC month reset and unknown/overage holds.")
}

func openAIUserNoticeCheck() Check {
	return newCheck("provider.openai.user-notice", "provider", "User notice and privacy disclosure reviewed",
		StatusUnavailable, "not observed by this harness",
		"Draft/review the user-facing notice covering OpenAI processing, data classes sent, retention, region, workspace budget limits, and that private conversations stay private to their author.")
}

func providerSmokeCheck(observations *Observations) Check {
	const id = "smoke.provider-openai"
	const title = "Disposable synthetic OpenAI provider smoke"
	if !observations.ProviderSmokeRequested {
		return newCheck(id, "smoke", title, StatusUnavailable,
			"provider smoke was not requested; default runs make no provider calls and spend no money",
			"Only when ready with a separate disposable OpenAI project: AI_VERIFY_PROVIDER_DISPOSABLE_PROJECT=true AI_VERIFY_PROVIDER_API_KEY=... AI_VERIFY_PROVIDER_MODEL=... go run ./cmd/assistant-verify -provider-smoke -format markdown",
			"Never put the provider key in the repository, report, shell history, or CI; delete/rotate the disposable project key after verification.")
	}
	if observations.ProviderSmoke == nil {
		return newCheck(id, "smoke", title, StatusFail,
			"provider smoke was requested but no observation was collected",
			"Retry with a build containing the provider smoke probe and verify the disposable project settings.")
	}
	if observations.ProviderSmoke.Failure != "" {
		return newCheck(id, "smoke", title, StatusFail,
			"provider smoke failed: "+observations.ProviderSmoke.Failure,
			"Confirm the explicit disposable project confirmation, provider key, and model; check redacted errors without printing credentials.")
	}
	if !observations.ProviderSmoke.Succeeded {
		return newCheck(id, "smoke", title, StatusFail,
			"provider smoke did not complete successfully",
			"Inspect the provider account status and model access in the separate disposable project, then retry explicitly.")
	}
	return withLimitations(newCheck(id, "smoke", title, StatusPass,
		"synthetic provider request completed with model "+observations.ProviderSmoke.Model+" (stopReason="+observations.ProviderSmoke.StopReason+")",
	), "Uses one short synthetic prompt in the separately confirmed disposable project; it does not verify agreement, retention, pricing, or workspace budgets. Spend money only with explicit operator opt-in.")
}

func browserSmokeCheck() Check {
	return newCheck("smoke.browser-synthetic", "smoke", "Disposable synthetic browser smoke",
		StatusUnavailable, "no browser smoke was executed by this command",
		"From frontend, run npm ci and npx playwright install chromium. Set A11Y_BASE_URL to the deployed HTTPS origin and A11Y_EMAIL and A11Y_PASSWORD to disposable credentials belonging to exactly one disposable workspace, then run node accessibility-smoke.mjs. The smoke scans the login and workspace pages and checks 320px reflow; it does not cover assistant journeys.",
		"Independently drive assistant journeys in the deployed browser with a disposable workspace: open/close panel, navigate and keep conversation/draft, references, approval, reconnect, history, deletion, owner settings, and keyboard/focus. Record screenshots/outcomes and never use production data.",
		"Confirm ordinary app journeys still work with AI disabled and the activation gate closed.")
}

// RenderJSON renders the report as indented JSON.
func RenderJSON(report Report) ([]byte, error) {
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(encoded, '\n'), nil
}

// RenderMarkdown renders the report as a plain operator checklist.
func RenderMarkdown(report Report) []byte {
	var out strings.Builder
	fmt.Fprintf(&out, "# AI deployment verification report\n\n")
	fmt.Fprintf(&out, "- Schema: `%s`\n", report.SchemaVersion)
	fmt.Fprintf(&out, "- Generated: `%s`\n", report.GeneratedAt)
	fmt.Fprintf(&out, "- Release evidence accepted: `%t`\n", report.ReleaseEvidenceAccepted)
	fmt.Fprintf(&out, "- Activation gate action: %s\n", report.ActivationGateAction)
	fmt.Fprintf(&out, "- Classification: configured=`%t`, verified=`%t`, enabled=`%t`\n", report.Classification.Configured, report.Classification.Verified, report.Classification.Enabled)
	fmt.Fprintf(&out, "- Summary: pass=%d, fail=%d, unavailable=%d, limited=%d\n\n", report.Summary.Pass, report.Summary.Fail, report.Summary.Unavailable, report.Summary.Limited)
	fmt.Fprintf(&out, "This report contains non-secret observations only. It is not release approval and does not open the real-user AI activation gate.\n\n")

	out.WriteString("## Configuration\n\n")
	fmt.Fprintf(&out, "- App database driver: `%s`\n", orUnset(report.Configuration.AppDatabaseDriver))
	fmt.Fprintf(&out, "- App database URL configured: `%t`\n", report.Configuration.AppDatabaseURLConfigured)
	if report.Configuration.AppDatabaseName != "" {
		fmt.Fprintf(&out, "- App database name: `%s`\n", report.Configuration.AppDatabaseName)
	}
	fmt.Fprintf(&out, "- App encryption key configured: `%t`\n", report.Configuration.AppEncryptionKeyConfigured)
	fmt.Fprintf(&out, "- Activation gate open: `%t`\n", report.Configuration.ActivationGateOpen)
	if report.Configuration.ActivationGateInvalid {
		fmt.Fprintf(&out, "- Activation gate value invalid: `true`\n")
	}
	fmt.Fprintf(&out, "- Restore replay required: `%t` (token configured: `%t`)\n", report.Configuration.RestoreReplayRequired, report.Configuration.RestoreReplayTokenConfigured)
	fmt.Fprintf(&out, "- Assistant worker URL configured: `%t`\n", report.Configuration.AssistantWorkerURLConfigured)
	fmt.Fprintf(&out, "- Assistant worker credential configured: `%t`\n", report.Configuration.AssistantWorkerCredentialConfigured)
	fmt.Fprintf(&out, "- Temporal address configured: `%t`\n", report.Configuration.TemporalAddressConfigured)
	fmt.Fprintf(&out, "- Temporal namespace: `%s`\n", orUnset(report.Configuration.TemporalNamespace))
	fmt.Fprintf(&out, "- Temporal task queue: `%s`\n", orUnset(report.Configuration.TemporalTaskQueue))
	if report.Configuration.TemporalDatabaseNameDeclared != "" {
		fmt.Fprintf(&out, "- Temporal database name declared: `%s`\n", report.Configuration.TemporalDatabaseNameDeclared)
	}
	out.WriteString("\n## Versions and topology\n\n")
	writeVersion(&out, "App", report.Versions.App)
	writeVersion(&out, "Assistant worker", report.Versions.AssistantWorker)
	writeVersion(&out, "Temporal server", report.Versions.TemporalServer)
	writeVersion(&out, "Temporal schema tool", report.Versions.TemporalSchemaTool)
	writeVersion(&out, "Temporal Go SDK", report.Versions.TemporalGoSDK)
	writeVersion(&out, "Application database", report.Versions.AppDatabase)

	out.WriteString("\n## Checks\n\n")
	for _, check := range report.Checks {
		fmt.Fprintf(&out, "### `%s` — %s\n\n", check.ID, check.Title)
		fmt.Fprintf(&out, "- Category: `%s`\n", check.Category)
		fmt.Fprintf(&out, "- Status: `%s`\n", check.Status)
		if check.Observed != "" {
			fmt.Fprintf(&out, "- Observed: %s\n", check.Observed)
		}
		if len(check.NextSteps) == 0 {
			fmt.Fprintf(&out, "- Next steps: none\n")
		} else {
			out.WriteString("- Next steps:\n")
			for _, step := range check.NextSteps {
				fmt.Fprintf(&out, "  - %s\n", step)
			}
		}
		for _, limitation := range check.Limitations {
			fmt.Fprintf(&out, "- Limitation: %s\n", limitation)
		}
		out.WriteString("\n")
	}
	out.WriteString("## Harness limitations\n\n")
	for _, limitation := range report.Limitations {
		fmt.Fprintf(&out, "- %s\n", limitation)
	}
	return []byte(out.String())
}

func writeVersion(out *strings.Builder, name string, version VersionObservation) {
	value := version.Value
	if value == "" {
		value = "unavailable"
	}
	fmt.Fprintf(out, "- %s: `%s` (source: `%s`)", name, value, version.Source)
	if version.Error != "" {
		fmt.Fprintf(out, " — %s", version.Error)
	}
	out.WriteString("\n")
}

func orUnset(value string) string {
	if value == "" {
		return "unset"
	}
	return value
}

// BuildInfoSDKVersion exposes the linked Temporal SDK version for callers
// that want to display or test it.
func BuildInfoSDKVersion() string { return linkedTemporalSDKVersion() }
