package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadFromDefaultsToSQLite(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFrom(env(nil))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}

	if cfg.Database.Driver != SQLite {
		t.Fatalf("Driver = %q, want %q", cfg.Database.Driver, SQLite)
	}
	if cfg.Database.SQLitePath != "data/app.db" {
		t.Fatalf("SQLitePath = %q, want data/app.db", cfg.Database.SQLitePath)
	}
	if cfg.Database.MaxOpenConns != 4 || cfg.Database.MaxIdleConns != 2 {
		t.Fatalf(
			"pool = %d/%d, want 4/2",
			cfg.Database.MaxOpenConns,
			cfg.Database.MaxIdleConns,
		)
	}
	if cfg.HTTP.Address != "127.0.0.1:8080" || cfg.HTTP.RequestTimeout != 30*time.Second ||
		cfg.HTTP.MaxBodyBytes != 1024*1024 || cfg.HTTP.DefaultPageSize != 50 ||
		cfg.HTTP.MaxPageSize != 100 || cfg.HTTP.AuthRequestsPerMin >= cfg.HTTP.RequestsPerMinute ||
		cfg.HTTP.SSEHeartbeat != 15*time.Second || cfg.HTTP.SSEMaxConnections != 100 ||
		cfg.HTTP.SSEMaxPerUser != 5 || cfg.HTTP.MaxConcurrent != 100 {
		t.Fatalf("HTTP defaults = %+v", cfg.HTTP)
	}
	if cfg.Data.ExportMaxRecords != 1000 ||
		cfg.Data.ExportMaxBytes != 4*1024*1024 || cfg.Data.AuditRetention != 8760*time.Hour {
		t.Fatalf("Data defaults = %+v", cfg.Data)
	}
	if cfg.Storage.Driver != StorageLocal || cfg.Storage.LocalPath != "data/files" ||
		cfg.Storage.MaxObjectBytes != 16*1024*1024 || cfg.Storage.MaxWorkspaceBytes != 1024*1024*1024 ||
		cfg.Storage.SignedURLTTL != 5*time.Minute {
		t.Fatalf("Storage defaults = %+v", cfg.Storage)
	}
	if cfg.Telemetry.ServiceName != "dynamis-code-apps-template" || cfg.Telemetry.Endpoint != "" ||
		cfg.Telemetry.ExportInterval != 30*time.Second || cfg.Telemetry.ExportTimeout != 10*time.Second {
		t.Fatalf("Telemetry defaults = %+v", cfg.Telemetry)
	}
	_, err = LoadFrom(env(map[string]string{
		"HTTP_SSE_HEARTBEAT_INTERVAL": "1m",
		"HTTP_SSE_MAX_LIFETIME":       "1m",
	}))
	if err == nil {
		t.Fatal("equal SSE heartbeat and lifetime accepted")
	}
}

func TestCookieSecurityConfiguration(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		values map[string]string
		secure bool
		fail   bool
	}{
		{"missing URL defaults secure", nil, true, false},
		{"public listener defaults secure", map[string]string{"HTTP_ADDRESS": "0.0.0.0:8080"}, true, false},
		{"misleading local URL defaults secure", map[string]string{"APP_PUBLIC_URL": "http://localhost:8080"}, true, false},
		{"public HTTPS defaults secure", map[string]string{"APP_PUBLIC_URL": "https://app.example.com"}, true, false},
		{"explicit local HTTP", map[string]string{"HTTP_SECURE": "false", "APP_PUBLIC_URL": "http://127.0.0.1:8080"}, false, false},
		{"explicit local HTTP without URL", map[string]string{"HTTP_SECURE": "false"}, false, false},
		{"explicit IPv6 loopback", map[string]string{"HTTP_SECURE": "false", "HTTP_ADDRESS": "[::1]:8080"}, false, false},
		{"insecure wildcard rejected", map[string]string{"HTTP_SECURE": "false", "HTTP_ADDRESS": "0.0.0.0:8080"}, false, true},
		{"insecure wildcard with misleading URL rejected", map[string]string{"HTTP_SECURE": "false", "HTTP_ADDRESS": ":8080", "APP_PUBLIC_URL": "http://localhost:8080"}, false, true},
		{"insecure public address rejected", map[string]string{"HTTP_SECURE": "false", "HTTP_ADDRESS": "192.0.2.1:8080"}, false, true},
		{"insecure hostname rejected", map[string]string{"HTTP_SECURE": "false", "HTTP_ADDRESS": "localhost:8080"}, false, true},
		{"insecure malformed address rejected", map[string]string{"HTTP_SECURE": "false", "HTTP_ADDRESS": "127.0.0.1"}, false, true},
		{"HTTPS with insecure cookies rejected", map[string]string{"HTTP_SECURE": "false", "APP_PUBLIC_URL": "https://app.example.com"}, false, true},
		{"public HTTP rejected", map[string]string{"HTTP_SECURE": "false", "APP_PUBLIC_URL": "http://app.example.com"}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := LoadFrom(env(tc.values))
			if (err != nil) != tc.fail {
				t.Fatalf("LoadFrom() error = %v, want failure %t", err, tc.fail)
			}
			if err == nil && cfg.HTTP.Secure != tc.secure {
				t.Fatalf("HTTP.Secure = %t, want %t", cfg.HTTP.Secure, tc.secure)
			}
		})
	}
}

func TestLoadFromValidatesStorage(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFrom(env(map[string]string{
		"STORAGE_DRIVER": "s3", "STORAGE_S3_BUCKET": "files",
		"STORAGE_S3_ENDPOINT": "http://127.0.0.1:9000", "STORAGE_S3_FORCE_PATH_STYLE": "true",
		"STORAGE_MAX_OBJECT_BYTES": "1024", "STORAGE_MAX_WORKSPACE_BYTES": "2048",
		"STORAGE_SIGNED_URL_TTL": "1m",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Storage.Driver != StorageS3 || !cfg.Storage.S3ForcePathStyle || cfg.Storage.MaxObjectBytes != 1024 {
		t.Fatalf("Storage = %+v", cfg.Storage)
	}
	if cfg.Storage.S3ConfirmedPutSemantics {
		t.Fatal("S3 proof must not be enabled without operator confirmation")
	}
	if cfg.Storage.S3VersionedSnapshots {
		t.Fatal("S3 versioned snapshots must not be enabled without operator confirmation")
	}
	confirmed, err := LoadFrom(env(map[string]string{"STORAGE_DRIVER": "s3", "STORAGE_S3_BUCKET": "files", "STORAGE_S3_ENDPOINT": "http://127.0.0.1:9000", "STORAGE_S3_CONFIRMED_PUT_SEMANTICS": "true"}))
	if err != nil || !confirmed.Storage.S3ConfirmedPutSemantics {
		t.Fatalf("confirmed S3 semantics = %+v, %v", confirmed.Storage, err)
	}
	if _, err := LoadFrom(env(map[string]string{"STORAGE_DRIVER": "s3", "STORAGE_S3_BUCKET": "files", "STORAGE_S3_CONFIRMED_PUT_SEMANTICS": "true"})); err == nil {
		t.Fatal("S3 proof accepted without an explicit endpoint")
	}
	snapshots, err := LoadFrom(env(map[string]string{"STORAGE_S3_VERSIONED_SNAPSHOTS": "true"}))
	if err != nil || !snapshots.Storage.S3VersionedSnapshots || snapshots.Storage.S3ConfirmedPutSemantics {
		t.Fatalf("S3 snapshot assertion = %+v, %v", snapshots.Storage, err)
	}
	if _, err := LoadFrom(env(map[string]string{"STORAGE_S3_VERSIONED_SNAPSHOTS": "invalid"})); err == nil {
		t.Fatal("invalid S3 snapshot assertion accepted")
	}
	if _, err := LoadFrom(env(map[string]string{"STORAGE_MAX_OBJECT_BYTES": "33554432"})); err != nil {
		t.Fatalf("larger configurable object limit rejected: %v", err)
	}
	for key, value := range map[string]string{
		"STORAGE_DRIVER": "r2", "STORAGE_S3_ENDPOINT": "http://169.254.169.254",
		"STORAGE_S3_BUCKET": "", "STORAGE_SIGNED_URL_TTL": "16m",
		"STORAGE_MAX_OBJECT_BYTES": "1073741825", "STORAGE_MAX_WORKSPACE_BYTES": "1023",
	} {
		values := map[string]string{key: value}
		if key == "STORAGE_S3_BUCKET" {
			values["STORAGE_DRIVER"] = "s3"
		}
		if _, err := LoadFrom(env(values)); err == nil {
			t.Fatalf("%s=%q accepted", key, value)
		}
	}
}

func TestLoadFromS3ProviderNeutralCredentials(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFrom(env(map[string]string{
		"STORAGE_DRIVER": "s3", "STORAGE_S3_BUCKET": "files", "STORAGE_S3_ENDPOINT": "https://storage.example.test",
		"STORAGE_S3_ACCESS_KEY_ID": " neutral-id ", "STORAGE_S3_SECRET_ACCESS_KEY": " neutral-secret ",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Storage.S3AccessKeyID != "neutral-id" || cfg.Storage.S3SecretAccessKey != "neutral-secret" {
		t.Fatalf("Storage credentials = %q/%q", cfg.Storage.S3AccessKeyID, cfg.Storage.S3SecretAccessKey)
	}

	fallback, err := LoadFrom(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if fallback.Storage.S3AccessKeyID != "" || fallback.Storage.S3SecretAccessKey != "" {
		t.Fatalf("unset credentials must leave the SDK chain active: %+v", fallback.Storage)
	}

	const secret = "do-not-leak-this-secret"
	for name, tc := range map[string]struct {
		values  map[string]string
		missing string
	}{
		"access key without secret": {
			values:  map[string]string{"STORAGE_S3_ACCESS_KEY_ID": "neutral-id"},
			missing: "STORAGE_S3_SECRET_ACCESS_KEY",
		},
		"secret without access key": {
			values:  map[string]string{"STORAGE_S3_SECRET_ACCESS_KEY": secret},
			missing: "STORAGE_S3_ACCESS_KEY_ID",
		},
	} {
		_, err := LoadFrom(env(tc.values))
		if err == nil {
			t.Fatalf("%s: partial credentials accepted", name)
		}
		if !strings.Contains(err.Error(), tc.missing) {
			t.Fatalf("%s: error = %q, want %s named", name, err, tc.missing)
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("%s: error leaked the secret: %q", name, err)
		}
	}
}

func TestLoadFromS3EndpointPolicy(t *testing.T) {
	t.Parallel()

	const allowKey = "STORAGE_S3_ALLOW_INSECURE_HTTP"
	for name, tc := range map[string]struct {
		endpoint string
		allow    string
		wantErr  bool
	}{
		"https remote":                  {endpoint: "https://storage.example.test"},
		"loopback localhost http":       {endpoint: "http://localhost:9000"},
		"loopback ipv4 http":            {endpoint: "http://127.0.0.1:9000"},
		"loopback ipv6 http":            {endpoint: "http://[::1]:9000"},
		"non-loopback http rejected":    {endpoint: "http://storage.example.test", wantErr: true},
		"private address http rejected": {endpoint: "http://192.168.1.10:9000", wantErr: true},
		"non-loopback http opt-in":      {endpoint: "http://storage.example.test", allow: "true"},
		"https accepted with opt-in":    {endpoint: "https://storage.example.test", allow: "true"},
		"invalid opt-in boolean":        {endpoint: "https://storage.example.test", allow: "yes", wantErr: true},
		"userinfo rejected":             {endpoint: "https://user:pass@storage.example.test", allow: "true", wantErr: true},
		"query rejected":                {endpoint: "https://storage.example.test/?x=1", allow: "true", wantErr: true},
		"fragment rejected":             {endpoint: "https://storage.example.test/#x", allow: "true", wantErr: true},
		"empty host rejected":           {endpoint: "https:///bucket", allow: "true", wantErr: true},
		"unsupported scheme rejected":   {endpoint: "ftp://storage.example.test", allow: "true", wantErr: true},
	} {
		values := map[string]string{
			"STORAGE_DRIVER": "s3", "STORAGE_S3_BUCKET": "files", "STORAGE_S3_ENDPOINT": tc.endpoint,
		}
		if tc.allow != "" {
			values[allowKey] = tc.allow
		}
		cfg, err := LoadFrom(env(values))
		if tc.wantErr {
			if err == nil {
				t.Fatalf("%s: endpoint %q accepted", name, tc.endpoint)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if tc.allow == "true" && !cfg.Storage.S3AllowInsecureHTTP {
			t.Fatalf("%s: S3AllowInsecureHTTP = false", name)
		}
	}

	defaults, err := LoadFrom(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if defaults.Storage.S3AllowInsecureHTTP {
		t.Fatal("insecure HTTP must be opt-in by default")
	}
}

func TestStorageBrowserOriginMatchesSDKAddressing(t *testing.T) {
	t.Parallel()

	const bucket = "structured-closet-bnlu44g"
	for name, tc := range map[string]struct {
		storage Storage
		want    string
	}{
		"local driver adds no origin": {Storage{Driver: StorageLocal, S3Endpoint: "https://t3.storageapi.dev", S3Bucket: bucket}, ""},
		"virtual host":                {Storage{Driver: StorageS3, S3Endpoint: "https://t3.storageapi.dev", S3Bucket: bucket}, "https://" + bucket + ".t3.storageapi.dev"},
		"path style":                  {Storage{Driver: StorageS3, S3Endpoint: "https://t3.storageapi.dev", S3Bucket: bucket, S3ForcePathStyle: true}, "https://t3.storageapi.dev"},
		"endpoint port kept":          {Storage{Driver: StorageS3, S3Endpoint: "https://storage.example.test:8443", S3Bucket: "files"}, "https://files.storage.example.test:8443"},
		"dotted bucket uses path":     {Storage{Driver: StorageS3, S3Endpoint: "https://t3.storageapi.dev", S3Bucket: "my.files"}, "https://t3.storageapi.dev"},
		"uppercase bucket uses path":  {Storage{Driver: StorageS3, S3Endpoint: "https://t3.storageapi.dev", S3Bucket: "Files"}, "https://t3.storageapi.dev"},
		"default AWS host":            {Storage{Driver: StorageS3, S3Region: "us-east-1", S3Bucket: "files"}, "https://files.s3.us-east-1.amazonaws.com"},
		"default AWS China host":      {Storage{Driver: StorageS3, S3Region: "cn-north-1", S3Bucket: "files"}, "https://files.s3.cn-north-1.amazonaws.com.cn"},
	} {
		if got := tc.storage.BrowserOrigin(); got != tc.want {
			t.Fatalf("%s: BrowserOrigin() = %q, want %q", name, got, tc.want)
		}
	}

	cfg, err := LoadFrom(env(map[string]string{
		"STORAGE_DRIVER": "s3", "STORAGE_S3_BUCKET": bucket, "STORAGE_S3_ENDPOINT": "https://t3.storageapi.dev",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Storage.BrowserOrigin(); got != "https://"+bucket+".t3.storageapi.dev" {
		t.Fatalf("Storage.BrowserOrigin() = %q", got)
	}
}

func TestLoadFromValidatesTelemetryAndOperationalLimits(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFrom(env(map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://127.0.0.1:4318/",
		"OTEL_SERVICE_NAME":           "example",
		"EXPORT_MAX_RECORDS":          "10", "EXPORT_MAX_BYTES": "65536",
		"AUDIT_RETENTION": "720h", "HTTP_MAX_CONCURRENT_REQUESTS": "2",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Telemetry.Endpoint != "http://127.0.0.1:4318" ||
		cfg.HTTP.MaxConcurrent != 2 {
		t.Fatalf("operational config = %+v %+v %+v", cfg.Telemetry, cfg.Data, cfg.HTTP)
	}
	for key, value := range map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://169.254.169.254:4318",
		"OTEL_SERVICE_NAME":           "",
		"EXPORT_MAX_BYTES":            "65535", "AUDIT_RETENTION": "719h",
		"HTTP_MAX_CONCURRENT_REQUESTS": "0",
	} {
		if _, err := LoadFrom(env(map[string]string{key: value})); err == nil {
			t.Fatalf("%s=%q accepted", key, value)
		}
	}
}

func TestLoadFromValidatesMCPOrigins(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFrom(env(map[string]string{
		"MCP_ALLOWED_ORIGINS": "https://app.example.com, http://127.0.0.1:3000,https://app.example.com",
	}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if len(cfg.MCP.AllowedOrigins) != 2 || cfg.MCP.AllowedOrigins[0] != "https://app.example.com" {
		t.Fatalf("AllowedOrigins = %#v", cfg.MCP.AllowedOrigins)
	}

	for _, value := range []string{
		"https://app.example.com/path", "ftp://app.example.com", "https://user@app.example.com",
	} {
		if _, err := LoadFrom(env(map[string]string{"MCP_ALLOWED_ORIGINS": value})); err == nil {
			t.Fatalf("MCP_ALLOWED_ORIGINS=%q accepted", value)
		}
	}
}

func TestLoadFromMCPOAuthMetadataIsOffByDefault(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFrom(env(map[string]string{}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if cfg.MCP.OAuthAuthorizationServer != "" || cfg.MCP.OAuthResourceURL != "" {
		t.Fatalf("MCP OAuth metadata enabled by default: %#v", cfg.MCP)
	}
}

func TestLoadFromValidatesMCPOAuthAuthorizationServer(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFrom(env(map[string]string{
		"APP_PUBLIC_URL":                 "https://app.example.com",
		"MCP_OAUTH_AUTHORIZATION_SERVER": "https://idp.example.com/tenant",
	}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if cfg.MCP.OAuthAuthorizationServer != "https://idp.example.com/tenant" ||
		cfg.MCP.OAuthResourceURL != "https://app.example.com/mcp" {
		t.Fatalf("MCP OAuth metadata = %#v", cfg.MCP)
	}
	if _, err := LoadFrom(env(map[string]string{
		"APP_PUBLIC_URL":                 "http://127.0.0.1:8080",
		"MCP_OAUTH_AUTHORIZATION_SERVER": "http://127.0.0.1:9000",
	})); err != nil {
		t.Fatalf("loopback HTTP authorization server rejected: %v", err)
	}

	cases := map[string]map[string]string{
		"missing public URL": {
			"MCP_OAUTH_AUTHORIZATION_SERVER": "https://idp.example.com",
		},
		"public URL with path": {
			"APP_PUBLIC_URL": "https://app.example.com/base", "MCP_OAUTH_AUTHORIZATION_SERVER": "https://idp.example.com",
		},
		"remote plain HTTP": {
			"APP_PUBLIC_URL": "https://app.example.com", "MCP_OAUTH_AUTHORIZATION_SERVER": "http://idp.example.com",
		},
		"query": {
			"APP_PUBLIC_URL": "https://app.example.com", "MCP_OAUTH_AUTHORIZATION_SERVER": "https://idp.example.com?x=1",
		},
		"fragment": {
			"APP_PUBLIC_URL": "https://app.example.com", "MCP_OAUTH_AUTHORIZATION_SERVER": "https://idp.example.com#x",
		},
		"user info": {
			"APP_PUBLIC_URL": "https://app.example.com", "MCP_OAUTH_AUTHORIZATION_SERVER": "https://user@idp.example.com",
		},
		"header-breaking quote": {
			"APP_PUBLIC_URL": "https://app.example.com", "MCP_OAUTH_AUTHORIZATION_SERVER": `https://idp.example.com/"x`,
		},
		"whitespace": {
			"APP_PUBLIC_URL": "https://app.example.com", "MCP_OAUTH_AUTHORIZATION_SERVER": "https://idp.example.com/a b",
		},
		"non-ASCII": {
			"APP_PUBLIC_URL": "https://app.example.com", "MCP_OAUTH_AUTHORIZATION_SERVER": "https://idp.example.com/tenã",
		},
		"missing host": {
			"APP_PUBLIC_URL": "https://app.example.com", "MCP_OAUTH_AUTHORIZATION_SERVER": "https:///tenant",
		},
	}
	for name, values := range cases {
		if _, err := LoadFrom(env(values)); err == nil {
			t.Fatalf("%s accepted: %#v", name, values)
		}
	}
}

func TestLoadFromMCPBuiltInAuthorizationServer(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFrom(env(map[string]string{
		"APP_PUBLIC_URL": "https://app.example.com", "MCP_OAUTH_ENABLED": "true",
	}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if !cfg.MCP.OAuthBuiltIn || cfg.MCP.OAuthAuthorizationServer != "https://app.example.com" ||
		cfg.MCP.OAuthResourceURL != "https://app.example.com/mcp" {
		t.Fatalf("built-in MCP OAuth = %#v", cfg.MCP)
	}
	for name, values := range map[string]map[string]string{
		"requires public URL": {"MCP_OAUTH_ENABLED": "true"},
		"public URL with path": {
			"APP_PUBLIC_URL": "https://app.example.com/base", "MCP_OAUTH_ENABLED": "true",
		},
		"conflicts with external server": {
			"APP_PUBLIC_URL": "https://app.example.com", "MCP_OAUTH_ENABLED": "true",
			"MCP_OAUTH_AUTHORIZATION_SERVER": "https://idp.example.com",
		},
	} {
		if _, err := LoadFrom(env(values)); err == nil {
			t.Fatalf("%s accepted: %#v", name, values)
		}
	}
}

func TestLoadFromValidatesBootstrapEnvironment(t *testing.T) {
	t.Parallel()

	password := "owner-password"
	cfg, err := LoadFrom(env(map[string]string{
		"BOOTSTRAP_ADMIN_EMAIL": "owner@example.com", "BOOTSTRAP_ADMIN_WORKSPACE": "Example",
		"BOOTSTRAP_ADMIN_PASSWORD": password, "BOOTSTRAP_SETUP_TOKEN": "setup-token",
	}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if cfg.Bootstrap.AdminEmail != "owner@example.com" || cfg.Bootstrap.AdminWorkspace != "Example" ||
		cfg.Bootstrap.AdminPassword != password || cfg.Bootstrap.SetupToken != "setup-token" ||
		cfg.Bootstrap.AdminWorkspaceLocale != "en" {
		t.Fatalf("Bootstrap = %+v", cfg.Bootstrap)
	}
	if _, err := LoadFrom(env(map[string]string{"BOOTSTRAP_ADMIN_WORKSPACE_LOCALE": "fr"})); err == nil {
		t.Fatal("invalid bootstrap workspace locale accepted")
	}
	for _, values := range []map[string]string{
		{"BOOTSTRAP_ADMIN_EMAIL": "owner@example.com"},
		{"BOOTSTRAP_ADMIN_WORKSPACE": "Example"},
		{"BOOTSTRAP_ADMIN_PASSWORD": password},
	} {
		if _, err := LoadFrom(env(values)); err != nil {
			t.Fatalf("partial bootstrap configuration rejected before database state: %v", err)
		}
	}
	if _, err := LoadFrom(env(map[string]string{
		"BOOTSTRAP_ADMIN_EMAIL": "", "BOOTSTRAP_ADMIN_WORKSPACE": "", "BOOTSTRAP_ADMIN_PASSWORD": "",
	})); err != nil {
		t.Fatalf("empty bootstrap configuration rejected: %v", err)
	}
}

func TestLoadFromSetupTokenLengthAndBlankValues(t *testing.T) {
	tests := []struct {
		name    string
		values  map[string]string
		secret  string
		want    string
		wantErr bool
	}{
		{name: "unset"},
		{name: "empty", values: map[string]string{"BOOTSTRAP_SETUP_TOKEN": ""}},
		{name: "whitespace-only", values: map[string]string{"BOOTSTRAP_SETUP_TOKEN": " \t "}},
		{
			name: "arbitrary exact token", values: map[string]string{"BOOTSTRAP_SETUP_TOKEN": "  setup / token!  "},
			want: "  setup / token!  ",
		},
		{
			name: "1024 code units", values: map[string]string{"BOOTSTRAP_SETUP_TOKEN": strings.Repeat("x", 1024)},
			want: strings.Repeat("x", 1024),
		},
		{
			name: "1024 UTF-16 code units", values: map[string]string{"BOOTSTRAP_SETUP_TOKEN": strings.Repeat("🔐", 512)},
			want: strings.Repeat("🔐", 512),
		},
		{
			name: "over 1024 code units", values: map[string]string{"BOOTSTRAP_SETUP_TOKEN": strings.Repeat("x", 1025)},
			secret: strings.Repeat("x", 1025), wantErr: true,
		},
		{
			name: "over 1024 UTF-16 code units", values: map[string]string{"BOOTSTRAP_SETUP_TOKEN": strings.Repeat("🔐", 513)},
			secret: strings.Repeat("🔐", 513), wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg, err := LoadFrom(env(test.values))
			if test.wantErr {
				if err == nil {
					t.Fatal("overlong setup token accepted")
				}
				if strings.Contains(err.Error(), test.secret) {
					t.Fatal("setup token leaked in configuration error")
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadFrom() error = %v", err)
			}
			if cfg.Bootstrap.SetupToken != test.want {
				t.Fatalf("SetupToken = %q, want %q", cfg.Bootstrap.SetupToken, test.want)
			}
		})
	}
}

func TestLoadFromRequiresPostgresURLWithoutLeakingValue(t *testing.T) {
	t.Parallel()

	secret := "postgres://user:secret@example.invalid/app"
	_, err := LoadFrom(env(map[string]string{
		"DATABASE_DRIVER": "postgres",
		"DATABASE_URL":    secret,
		"SQLITE_PATH":     "ignored.db",
	}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}

	_, err = LoadFrom(env(map[string]string{
		"DATABASE_DRIVER": "postgres",
		"DATABASE_URL":    "",
	}))
	if err == nil {
		t.Fatal("LoadFrom() error = nil, want validation error")
	}
	_, err = LoadFrom(env(map[string]string{
		"DATABASE_DRIVER": "postgres", "DATABASE_URL": secret,
		"DATABASE_MAX_OPEN_CONNS": "1", "DATABASE_MAX_IDLE_CONNS": "2",
	}))
	if err == nil {
		t.Fatal("invalid PostgreSQL pool accepted")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaked DATABASE_URL: %v", err)
	}
}

func TestLoadFromRejectsInvalidPool(t *testing.T) {
	t.Parallel()

	_, err := LoadFrom(env(map[string]string{
		"DATABASE_MAX_OPEN_CONNS": "1",
		"DATABASE_MAX_IDLE_CONNS": "2",
	}))
	if err == nil {
		t.Fatal("LoadFrom() error = nil, want validation error")
	}
}

func TestLoadFromLeavesOIDCDisabledWithoutConfiguration(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFrom(env(map[string]string{"OIDC_ENABLED": "false"}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if cfg.OIDC.Enabled {
		t.Fatal("OIDC.Enabled = true, want false")
	}
}

func TestLoadFromValidatesMFAConfiguration(t *testing.T) {
	t.Parallel()
	key := "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	cfg, err := LoadFrom(env(map[string]string{
		"MFA_ENABLED": "true", "MFA_ENCRYPTION_KEY": key,
		"MFA_REQUIRE_FOR_ADMINS": "true", "WEBAUTHN_RP_ID": "app.example.com",
		"WEBAUTHN_RP_ORIGIN": "https://app.example.com", "WEBAUTHN_RP_DISPLAY_NAME": "Example",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.MFA.Enabled || !cfg.MFA.RequireForAdmins || cfg.MFA.RelyingPartyID != "app.example.com" || cfg.MFA.Origins[0] != "https://app.example.com" || len(cfg.MFA.EncryptionKey) != 32 {
		t.Fatalf("MFA config = %+v", cfg.MFA)
	}
	for _, values := range []map[string]string{
		{"MFA_ENABLED": "true"},
		{"MFA_ENABLED": "true", "MFA_ENCRYPTION_KEY": "short"},
		{"MFA_ENABLED": "true", "MFA_ENCRYPTION_KEY": key, "WEBAUTHN_RP_ID": "https://bad"},
		{"MFA_ENABLED": "true", "MFA_ENCRYPTION_KEY": key, "WEBAUTHN_RP_ID": "other.example.com", "WEBAUTHN_RP_ORIGIN": "https://app.example.com"},
		{"MFA_ENABLED": "true", "MFA_ENCRYPTION_KEY": key, "WEBAUTHN_RP_ORIGIN": "http://169.254.169.254"},
	} {
		if _, err := LoadFrom(env(values)); err == nil {
			t.Fatalf("invalid MFA config accepted: %#v", values)
		}
	}
}

func TestLoadFromValidatesEnabledOIDCWithoutLeakingSecret(t *testing.T) {
	t.Parallel()

	secret := "oidc-client-secret"
	cfg, err := LoadFrom(env(map[string]string{
		"OIDC_ENABLED":       "true",
		"OIDC_PROVIDER_ID":   "company",
		"OIDC_PROVIDER_NAME": "Company login",
		"OIDC_ISSUER_URL":    "https://id.example.com",
		"OIDC_CLIENT_ID":     "apps-template",
		"OIDC_CLIENT_SECRET": secret,
		"OIDC_REDIRECT_URL":  "https://app.example.com/auth/oidc/company/callback",
	}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if !cfg.OIDC.Enabled || cfg.OIDC.ProviderID != "company" {
		t.Fatalf("OIDC = %+v, want enabled company provider", cfg.OIDC)
	}

	_, err = LoadFrom(env(map[string]string{
		"OIDC_ENABLED":       "true",
		"OIDC_PROVIDER_ID":   "company",
		"OIDC_PROVIDER_NAME": "Company login",
		"OIDC_ISSUER_URL":    "http://169.254.169.254",
		"OIDC_CLIENT_ID":     "apps-template",
		"OIDC_CLIENT_SECRET": secret,
		"OIDC_REDIRECT_URL":  "https://app.example.com/callback",
	}))
	if err == nil {
		t.Fatal("LoadFrom() error = nil, want unsafe issuer error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("OIDC validation leaked secret: %v", err)
	}
}

func TestLoadFromRejectsInvalidHTTPLimits(t *testing.T) {
	t.Parallel()

	for key, value := range map[string]string{
		"HTTP_REQUEST_TIMEOUT":          "0s",
		"HTTP_MAX_BODY_BYTES":           "100",
		"HTTP_MAX_PAGE_SIZE":            "101",
		"HTTP_DEFAULT_PAGE_SIZE":        "101",
		"HTTP_AUTH_REQUESTS_PER_MINUTE": "301",
	} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			_, err := LoadFrom(env(map[string]string{key: value}))
			if err == nil {
				t.Fatalf("LoadFrom(%s=%s) error = nil", key, value)
			}
		})
	}
}

func TestLoadFromValidatesOptionalSMTP(t *testing.T) {
	t.Parallel()

	secret := "smtp-secret"
	cfg, err := LoadFrom(env(map[string]string{
		"APP_PUBLIC_URL": "https://app.example.com/",
		"SMTP_HOST":      "smtp.example.com", "SMTP_FROM": "no-reply@example.com",
		"SMTP_USERNAME": "mailer", "SMTP_PASSWORD": secret,
	}))
	if err != nil {
		t.Fatalf("valid SMTP configuration rejected: %v", err)
	}
	if cfg.PublicURL != "https://app.example.com" || cfg.Mail.Port != 587 || cfg.Mail.Host != "smtp.example.com" {
		t.Fatalf("SMTP config = %+v, public URL = %q", cfg.Mail, cfg.PublicURL)
	}
	for _, values := range []map[string]string{
		{"SMTP_HOST": "smtp.example.com"},
		{"SMTP_HOST": "smtp.example.com", "SMTP_FROM": "no-reply@example.com"},
		{"SMTP_HOST": "smtp.example.com", "APP_PUBLIC_URL": "https://app.example.com", "SMTP_FROM": "no-reply@example.com", "SMTP_USERNAME": "mailer"},
		{"SMTP_HOST": "smtp.example.com", "APP_PUBLIC_URL": "https://app.example.com", "SMTP_FROM": "invalid", "SMTP_USERNAME": "mailer", "SMTP_PASSWORD": secret},
		{"APP_PUBLIC_URL": "http://169.254.169.254"},
	} {
		if _, err := LoadFrom(env(values)); err == nil {
			t.Fatalf("invalid SMTP configuration accepted: %#v", values)
		} else if strings.Contains(err.Error(), secret) {
			t.Fatalf("SMTP validation leaked secret: %v", err)
		}
	}
}

func TestLoadFromValidatesOptionalCloudflareEmail(t *testing.T) {
	t.Parallel()

	secret := "cf-token-secret"
	cfg, err := LoadFrom(env(map[string]string{
		"APP_PUBLIC_URL":              "https://app.example.com/",
		"CLOUDFLARE_EMAIL_ACCOUNT_ID": "account-123",
		"CLOUDFLARE_EMAIL_API_TOKEN":  secret,
		"CLOUDFLARE_EMAIL_FROM":       "no-reply@example.com",
	}))
	if err != nil {
		t.Fatalf("valid Cloudflare Email configuration rejected: %v", err)
	}
	if cfg.Cloudflare.AccountID != "account-123" || cfg.Cloudflare.APIToken != secret || cfg.Cloudflare.From != "no-reply@example.com" {
		t.Fatalf("Cloudflare config = %+v", cfg.Cloudflare)
	}
	for _, values := range []map[string]string{
		{"CLOUDFLARE_EMAIL_ACCOUNT_ID": "account-123"},
		{"CLOUDFLARE_EMAIL_API_TOKEN": secret, "APP_PUBLIC_URL": "https://app.example.com", "CLOUDFLARE_EMAIL_FROM": "no-reply@example.com"},
		{"CLOUDFLARE_EMAIL_ACCOUNT_ID": "account-123", "CLOUDFLARE_EMAIL_API_TOKEN": secret, "CLOUDFLARE_EMAIL_FROM": "no-reply@example.com"},
		{"CLOUDFLARE_EMAIL_ACCOUNT_ID": "account-123", "CLOUDFLARE_EMAIL_API_TOKEN": secret, "APP_PUBLIC_URL": "https://app.example.com", "CLOUDFLARE_EMAIL_FROM": "bad\r\nBcc: x@example.com"},
		{
			"CLOUDFLARE_EMAIL_ACCOUNT_ID": "account-123", "CLOUDFLARE_EMAIL_API_TOKEN": secret,
			"APP_PUBLIC_URL": "https://app.example.com", "CLOUDFLARE_EMAIL_FROM": "no-reply@example.com",
			"SMTP_HOST": "smtp.example.com", "SMTP_FROM": "no-reply@example.com",
		},
	} {
		if _, err := LoadFrom(env(values)); err == nil {
			t.Fatalf("invalid Cloudflare Email configuration accepted: %#v", values)
		} else if strings.Contains(err.Error(), secret) {
			t.Fatalf("Cloudflare Email validation leaked secret: %v", err)
		}
	}
}

func env(values map[string]string) LookupEnv {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

func TestLoadFromWorkspaceModeDefaultsToSingle(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		value *string
		want  WorkspaceMode
	}{
		{name: "unset", want: WorkspaceModeSingle},
		{name: "false", value: strPtr("false"), want: WorkspaceModeSingle},
		{name: "true", value: strPtr("true"), want: WorkspaceModeMulti},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			values := map[string]string{}
			if tc.value != nil {
				values["MULTI_WORKSPACE_ENABLED"] = *tc.value
			}
			cfg, err := LoadFrom(env(values))
			if err != nil {
				t.Fatalf("LoadFrom() error = %v", err)
			}
			if cfg.WorkspaceMode != tc.want {
				t.Fatalf("WorkspaceMode = %q, want %q", cfg.WorkspaceMode, tc.want)
			}
		})
	}
}

func TestLoadFromRejectsInvalidWorkspaceMode(t *testing.T) {
	t.Parallel()

	_, err := LoadFrom(env(map[string]string{"MULTI_WORKSPACE_ENABLED": "yes"}))
	if err == nil {
		t.Fatal("invalid MULTI_WORKSPACE_ENABLED accepted")
	}
	if !strings.Contains(err.Error(), "MULTI_WORKSPACE_ENABLED must be true or false") {
		t.Fatalf("error = %v, want boolean rejection naming the variable", err)
	}
}

func strPtr(value string) *string { return &value }

func TestLoadFromBoundsClientFieldLimit(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFrom(env(map[string]string{}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ClientFieldsMaxPerWorkspace != 50 {
		t.Fatalf("CLIENT_FIELDS_MAX_PER_WORKSPACE default = %d, want 50", cfg.ClientFieldsMaxPerWorkspace)
	}
	cfg, err = LoadFrom(env(map[string]string{"CLIENT_FIELDS_MAX_PER_WORKSPACE": "12"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ClientFieldsMaxPerWorkspace != 12 {
		t.Fatalf("CLIENT_FIELDS_MAX_PER_WORKSPACE = %d, want 12", cfg.ClientFieldsMaxPerWorkspace)
	}
	for _, value := range []string{"0", "51"} {
		if _, err := LoadFrom(env(map[string]string{"CLIENT_FIELDS_MAX_PER_WORKSPACE": value})); err == nil {
			t.Fatalf("CLIENT_FIELDS_MAX_PER_WORKSPACE=%q accepted", value)
		}
	}
}
func TestLoadSharedFromIgnoresUnselectedModuleSettings(t *testing.T) {
	t.Parallel()

	if _, err := LoadSharedFrom(env(map[string]string{
		"MCP_ALLOWED_ORIGINS":             "not an origin",
		"STORAGE_DRIVER":                  "invalid",
		"CLIENT_FIELDS_MAX_PER_WORKSPACE": "invalid",
	})); err != nil {
		t.Fatalf("LoadSharedFrom() error = %v", err)
	}
}

func TestModuleConfigLoadersValidateSelectedSettings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		load func(LookupEnv) error
		env  map[string]string
	}{
		{
			name: "agent",
			load: func(lookup LookupEnv) error {
				_, err := LoadAgentFrom(lookup, "")
				return err
			},
			env: map[string]string{"MCP_ALLOWED_ORIGINS": "not an origin"},
		},
		{
			name: "files",
			load: func(lookup LookupEnv) error {
				_, err := LoadFilesFrom(lookup)
				return err
			},
			env: map[string]string{"STORAGE_DRIVER": "invalid"},
		},
		{
			name: "clients",
			load: func(lookup LookupEnv) error {
				_, err := LoadClientsFrom(lookup)
				return err
			},
			env: map[string]string{"CLIENT_FIELDS_MAX_PER_WORKSPACE": "invalid"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.load(env(tt.env)); err == nil {
				t.Fatal("selected loader accepted invalid module setting")
			}
		})
	}
}
