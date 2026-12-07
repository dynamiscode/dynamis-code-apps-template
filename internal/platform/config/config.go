package config

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

type DatabaseDriver string

const (
	SQLite   DatabaseDriver = "sqlite"
	Postgres DatabaseDriver = "postgres"
)

type Database struct {
	Driver       DatabaseDriver
	SQLitePath   string
	URL          string
	MaxOpenConns int
	MaxIdleConns int
}

// WorkspaceMode selects single-workspace or multi-workspace operation. The
// default is single; MULTI_WORKSPACE_ENABLED=true selects multi.
type WorkspaceMode string

const (
	WorkspaceModeSingle WorkspaceMode = "single"
	WorkspaceModeMulti  WorkspaceMode = "multi"
)

type Config struct {
	Database      Database
	WorkspaceMode WorkspaceMode
	Bootstrap     Bootstrap
	OIDC          OIDC
	MFA           MFA
	Mail          Mail
	Cloudflare    CloudflareEmail
	PublicURL     string
	HTTP          HTTP
	MCP           MCP
	Data          Data
	Telemetry     Telemetry
	Encryption    Encryption
	Storage       Storage
}

type Bootstrap struct {
	AdminEmail           string
	AdminPassword        string
	AdminWorkspace       string
	AdminWorkspaceLocale string
	SetupToken           string
}

// Match HTML maxlength, which counts UTF-16 code units.
const maxBootstrapSetupTokenLength = 1024

type MCP struct {
	AllowedOrigins []string
	// OAuthAuthorizationServer is the RFC 9728 authorization server advertised
	// by protected-resource metadata. Empty keeps OAuth discovery disabled.
	OAuthAuthorizationServer string
	// OAuthResourceURL is the MCP resource identifier derived from APP_PUBLIC_URL
	// when OAuth discovery is enabled.
	OAuthResourceURL string
	// OAuthBuiltIn is true when this server is the authorization server
	// (MCP_OAUTH_ENABLED), so /oauth/* endpoints are mounted.
	OAuthBuiltIn bool
}

type Data struct {
	ClientFieldsMaxPerWorkspace int
	ExportMaxRecords            int
	ExportMaxBytes              int
	AuditRetention              time.Duration
}

type Telemetry struct {
	ServiceName    string
	Endpoint       string
	ExportInterval time.Duration
	ExportTimeout  time.Duration
}

// Key versions recorded on encrypted rows. Version 1 is the legacy
// WEBHOOK_ENCRYPTION_KEY, so existing webhook secrets are version 1.
const (
	WebhookKeyVersion = 1
	GeneralKeyVersion = 2
)

// Encryption holds the general encryption keys by version. Primary is the
// version used for new values.
type Encryption struct {
	Keys    map[int][]byte
	Primary int
}

func (e Encryption) Configured() bool {
	return len(e.Keys[e.Primary]) == 32
}

type StorageDriver string

const (
	StorageLocal StorageDriver = "local"
	StorageS3    StorageDriver = "s3"
)

type Storage struct {
	Driver                  StorageDriver
	LocalPath               string
	S3Endpoint              string
	S3Region                string
	S3Bucket                string
	S3Prefix                string
	S3ForcePathStyle        bool
	S3ConfirmedPutSemantics bool
	S3VersionedSnapshots    bool
	MaxObjectBytes          int64
	MaxWorkspaceBytes       int64
	SignedURLTTL            time.Duration
}

type OIDC struct {
	Enabled      bool
	ProviderID   string
	ProviderName string
	IssuerURL    string
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

type MFA struct {
	Enabled          bool
	EncryptionKey    []byte
	RelyingPartyID   string
	Origins          []string
	DisplayName      string
	RequireForAdmins bool
}

type Mail struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

type CloudflareEmail struct {
	AccountID string
	APIToken  string
	From      string
}

type HTTP struct {
	Address            string
	Secure             bool
	ReadHeaderTimeout  time.Duration
	RequestTimeout     time.Duration
	ShutdownTimeout    time.Duration
	ReadinessTimeout   time.Duration
	MaxHeaderBytes     int
	MaxBodyBytes       int64
	FileMaxBodyBytes   int64
	StorageOrigin      string
	DefaultPageSize    int
	MaxPageSize        int
	RequestsPerMinute  int
	AuthRequestsPerMin int
	SSEPollInterval    time.Duration
	SSEHeartbeat       time.Duration
	SSEMaxLifetime     time.Duration
	SSEMaxConnections  int
	SSEMaxPerUser      int
	MaxConcurrent      int
}

var providerIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

type LookupEnv func(string) (string, bool)

func Load() (Config, error) {
	return LoadFrom(os.LookupEnv)
}

func LoadFrom(lookup LookupEnv) (Config, error) {
	driver := DatabaseDriver(valueOrDefault(lookup, "DATABASE_DRIVER", string(SQLite)))
	if driver != SQLite && driver != Postgres {
		return Config{}, fmt.Errorf(
			"DATABASE_DRIVER must be %q or %q",
			SQLite,
			Postgres,
		)
	}

	maxOpen, err := positiveInt(lookup, "DATABASE_MAX_OPEN_CONNS", 4)
	if err != nil {
		return Config{}, err
	}
	maxIdle, err := positiveInt(lookup, "DATABASE_MAX_IDLE_CONNS", 2)
	if err != nil {
		return Config{}, err
	}
	if maxIdle > maxOpen {
		return Config{}, fmt.Errorf(
			"DATABASE_MAX_IDLE_CONNS must not exceed DATABASE_MAX_OPEN_CONNS",
		)
	}

	database := Database{
		Driver:       driver,
		MaxOpenConns: maxOpen,
		MaxIdleConns: maxIdle,
	}

	if driver == SQLite {
		database.SQLitePath = valueOrDefault(lookup, "SQLITE_PATH", "data/app.db")
		if strings.TrimSpace(database.SQLitePath) == "" {
			return Config{}, fmt.Errorf("SQLITE_PATH must not be empty")
		}
	} else {
		database.URL = valueOrDefault(lookup, "DATABASE_URL", "")
		if strings.TrimSpace(database.URL) == "" {
			return Config{}, fmt.Errorf(
				"DATABASE_URL is required when DATABASE_DRIVER is %q",
				Postgres,
			)
		}
	}

	bootstrap, err := loadBootstrap(lookup)
	if err != nil {
		return Config{}, err
	}
	oidc, err := loadOIDC(lookup)
	if err != nil {
		return Config{}, err
	}
	mfa, err := loadMFA(lookup)
	if err != nil {
		return Config{}, err
	}
	publicURL, err := loadPublicURL(lookup)
	if err != nil {
		return Config{}, err
	}
	mailConfig, err := loadMail(lookup, publicURL)
	if err != nil {
		return Config{}, err
	}
	cloudflareConfig, err := loadCloudflareEmail(lookup, publicURL)
	if err != nil {
		return Config{}, err
	}
	if mailConfig.Host != "" && cloudflareConfig.AccountID != "" {
		return Config{}, fmt.Errorf("configure either SMTP or Cloudflare Email Sending, not both")
	}
	httpConfig, err := loadHTTP(lookup)
	if err != nil {
		return Config{}, err
	}
	if !httpConfig.Secure && strings.HasPrefix(publicURL, "https://") {
		return Config{}, fmt.Errorf("HTTP_SECURE=false cannot be used with an HTTPS APP_PUBLIC_URL")
	}
	mcpConfig, err := loadMCP(lookup, publicURL)
	if err != nil {
		return Config{}, err
	}
	dataConfig, err := loadData(lookup)
	if err != nil {
		return Config{}, err
	}
	telemetryConfig, err := loadTelemetry(lookup)
	if err != nil {
		return Config{}, err
	}
	encryptionConfig, err := loadEncryption(lookup)
	if err != nil {
		return Config{}, err
	}
	storageConfig, err := loadStorage(lookup)
	if err != nil {
		return Config{}, err
	}
	httpConfig.FileMaxBodyBytes = storageConfig.MaxObjectBytes
	httpConfig.StorageOrigin = storageConfig.BrowserOrigin()
	workspaceMode, err := loadWorkspaceMode(lookup)
	if err != nil {
		return Config{}, err
	}
	return Config{
		Database: database, WorkspaceMode: workspaceMode,
		Bootstrap: bootstrap, OIDC: oidc, MFA: mfa, Mail: mailConfig,
		Cloudflare: cloudflareConfig, PublicURL: publicURL, HTTP: httpConfig, MCP: mcpConfig,
		Data: dataConfig, Telemetry: telemetryConfig, Encryption: encryptionConfig,
		Storage: storageConfig,
	}, nil
}

func loadWorkspaceMode(lookup LookupEnv) (WorkspaceMode, error) {
	multi, err := boolValue(lookup, "MULTI_WORKSPACE_ENABLED", false)
	if err != nil {
		return "", err
	}
	if multi {
		return WorkspaceModeMulti, nil
	}
	return WorkspaceModeSingle, nil
}

// dnsBucketPattern matches bucket names the SDK addresses in the host. Dotted
// names are excluded because they fail TLS wildcard certificates over HTTPS.
var dnsBucketPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)

// BrowserOrigin returns the origin a browser contacts for presigned S3 transfers,
// or "" for the local driver. It mirrors the SDK addressing: the bucket goes in
// the host unless path style is forced or the name is not DNS-compatible.
// ponytail: unset endpoint assumes the regional AWS host; other partitions need a custom endpoint.
func (s Storage) BrowserOrigin() string {
	if s.Driver != StorageS3 {
		return ""
	}
	scheme, host := "https", "s3."+s.S3Region+".amazonaws.com"
	if strings.HasPrefix(s.S3Region, "cn-") {
		host = "s3." + s.S3Region + ".amazonaws.com.cn"
	}
	if s.S3Endpoint != "" {
		endpoint, err := url.Parse(s.S3Endpoint)
		if err != nil {
			return ""
		}
		scheme, host = endpoint.Scheme, endpoint.Host
	}
	if !s.S3ForcePathStyle && dnsBucketPattern.MatchString(s.S3Bucket) {
		host = s.S3Bucket + "." + host
	}
	return scheme + "://" + host
}

func loadStorage(lookup LookupEnv) (Storage, error) {
	driver := StorageDriver(valueOrDefault(lookup, "STORAGE_DRIVER", string(StorageLocal)))
	if driver != StorageLocal && driver != StorageS3 {
		return Storage{}, fmt.Errorf("STORAGE_DRIVER must be %q or %q", StorageLocal, StorageS3)
	}
	maxObject, err := rangedInt(lookup, "STORAGE_MAX_OBJECT_BYTES", 16*1024*1024, 1, 1024*1024*1024)
	if err != nil {
		return Storage{}, err
	}
	maxWorkspace, err := rangedInt(lookup, "STORAGE_MAX_WORKSPACE_BYTES", 1024*1024*1024, maxObject, 1024*1024*1024*1024)
	if err != nil {
		return Storage{}, err
	}
	ttl, err := durationValue(lookup, "STORAGE_SIGNED_URL_TTL", 5*time.Minute, time.Minute, 15*time.Minute)
	if err != nil {
		return Storage{}, err
	}
	storage := Storage{
		Driver: driver, LocalPath: strings.TrimSpace(valueOrDefault(lookup, "STORAGE_LOCAL_PATH", "data/files")),
		S3Endpoint:     strings.TrimRight(strings.TrimSpace(valueOrDefault(lookup, "STORAGE_S3_ENDPOINT", "")), "/"),
		S3Region:       strings.TrimSpace(valueOrDefault(lookup, "STORAGE_S3_REGION", "us-east-1")),
		S3Bucket:       strings.TrimSpace(valueOrDefault(lookup, "STORAGE_S3_BUCKET", "")),
		S3Prefix:       strings.Trim(strings.TrimSpace(valueOrDefault(lookup, "STORAGE_S3_PREFIX", "")), "/"),
		MaxObjectBytes: int64(maxObject), MaxWorkspaceBytes: int64(maxWorkspace), SignedURLTTL: ttl,
	}
	if storage.LocalPath == "" {
		return Storage{}, fmt.Errorf("STORAGE_LOCAL_PATH must not be empty")
	}
	if storage.S3Region == "" {
		return Storage{}, fmt.Errorf("STORAGE_S3_REGION must not be empty")
	}
	storage.S3ForcePathStyle, err = boolValue(lookup, "STORAGE_S3_FORCE_PATH_STYLE", false)
	if err != nil {
		return Storage{}, err
	}
	storage.S3ConfirmedPutSemantics, err = boolValue(lookup, "STORAGE_S3_CONFIRMED_PUT_SEMANTICS", false)
	if err != nil {
		return Storage{}, err
	}
	storage.S3VersionedSnapshots, err = boolValue(lookup, "STORAGE_S3_VERSIONED_SNAPSHOTS", false)
	if err != nil {
		return Storage{}, err
	}
	if storage.S3Prefix != "" && (strings.ContainsAny(storage.S3Prefix, "\\\x00") || strings.Contains(storage.S3Prefix, "..")) {
		return Storage{}, fmt.Errorf("STORAGE_S3_PREFIX must be a safe object prefix")
	}
	if storage.S3Endpoint != "" {
		endpoint, parseErr := url.Parse(storage.S3Endpoint)
		if parseErr != nil || endpoint.Host == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" ||
			(endpoint.Scheme != "https" && !(endpoint.Scheme == "http" && isLoopbackHost(endpoint.Hostname()))) {
			return Storage{}, fmt.Errorf("STORAGE_S3_ENDPOINT must use HTTPS or loopback HTTP")
		}
	}
	if driver == StorageS3 && storage.S3Bucket == "" {
		return Storage{}, fmt.Errorf("STORAGE_S3_BUCKET is required when STORAGE_DRIVER is %q", StorageS3)
	}
	if driver == StorageS3 && storage.S3ConfirmedPutSemantics && storage.S3Endpoint == "" {
		return Storage{}, fmt.Errorf("STORAGE_S3_ENDPOINT is required when STORAGE_S3_CONFIRMED_PUT_SEMANTICS is true")
	}
	return storage, nil
}

// loadEncryption reads ENCRYPTION_KEY as the primary key. WEBHOOK_ENCRYPTION_KEY
// is kept as the version 1 key: it is the primary only when ENCRYPTION_KEY is
// unset, and otherwise it still opens rows sealed before ENCRYPTION_KEY.
func loadEncryption(lookup LookupEnv) (Encryption, error) {
	keys := map[int][]byte{}
	primary := 0
	if key, err := loadKey(lookup, "ENCRYPTION_KEY"); err != nil {
		return Encryption{}, err
	} else if key != nil {
		keys[GeneralKeyVersion] = key
		primary = GeneralKeyVersion
	}
	if key, err := loadKey(lookup, "WEBHOOK_ENCRYPTION_KEY"); err != nil {
		return Encryption{}, err
	} else if key != nil {
		keys[WebhookKeyVersion] = key
		if primary == 0 {
			primary = WebhookKeyVersion
		}
	}
	return Encryption{Keys: keys, Primary: primary}, nil
}

func loadKey(lookup LookupEnv, name string) ([]byte, error) {
	raw := strings.TrimSpace(valueOrDefault(lookup, name, ""))
	if raw == "" {
		return nil, nil
	}
	key, err := hex.DecodeString(raw)
	if err != nil || len(key) != 32 {
		key, err = base64.StdEncoding.DecodeString(raw)
	}
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("%s must encode exactly 32 bytes", name)
	}
	return key, nil
}

func loadPublicURL(lookup LookupEnv) (string, error) {
	value := strings.TrimRight(strings.TrimSpace(valueOrDefault(lookup, "APP_PUBLIC_URL", "")), "/")
	if value == "" {
		return "", nil
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" ||
		(parsed.Scheme != "https" && !(parsed.Scheme == "http" && isLoopbackHost(parsed.Hostname()))) {
		return "", fmt.Errorf("APP_PUBLIC_URL must use HTTPS or loopback HTTP")
	}
	return value, nil
}

func loadCloudflareEmail(lookup LookupEnv, publicURL string) (CloudflareEmail, error) {
	accountID, accountSet := lookup("CLOUDFLARE_EMAIL_ACCOUNT_ID")
	token, tokenSet := lookup("CLOUDFLARE_EMAIL_API_TOKEN")
	from, fromSet := lookup("CLOUDFLARE_EMAIL_FROM")
	if !accountSet && !tokenSet && !fromSet {
		return CloudflareEmail{}, nil
	}
	accountID = strings.TrimSpace(accountID)
	token = strings.TrimSpace(token)
	from = strings.TrimSpace(from)
	if accountID == "" || token == "" || publicURL == "" {
		return CloudflareEmail{}, fmt.Errorf("Cloudflare Email configuration requires CLOUDFLARE_EMAIL_ACCOUNT_ID, CLOUDFLARE_EMAIL_API_TOKEN, APP_PUBLIC_URL, and CLOUDFLARE_EMAIL_FROM")
	}
	if from == "" || strings.ContainsAny(from, "\r\n") {
		return CloudflareEmail{}, fmt.Errorf("CLOUDFLARE_EMAIL_FROM must be a valid address")
	}
	return CloudflareEmail{AccountID: accountID, APIToken: token, From: from}, nil
}

func loadMail(lookup LookupEnv, publicURL string) (Mail, error) {
	host, hostSet := lookup("SMTP_HOST")
	portRaw, portSet := lookup("SMTP_PORT")
	username, usernameSet := lookup("SMTP_USERNAME")
	password, passwordSet := lookup("SMTP_PASSWORD")
	from, fromSet := lookup("SMTP_FROM")
	configured := hostSet || portSet || usernameSet || passwordSet || fromSet
	if !configured {
		return Mail{}, nil
	}
	host = strings.TrimSpace(host)
	if host == "" || publicURL == "" || (usernameSet != passwordSet) {
		return Mail{}, fmt.Errorf("SMTP configuration requires SMTP_HOST, APP_PUBLIC_URL, and matching username/password")
	}
	port := 587
	if portSet {
		value, err := strconv.Atoi(strings.TrimSpace(portRaw))
		if err != nil || value < 1 || value > 65535 {
			return Mail{}, fmt.Errorf("SMTP_PORT must be an integer from 1 to 65535")
		}
		port = value
	}
	from = strings.TrimSpace(from)
	if _, err := mail.ParseAddress(from); err != nil || strings.ContainsAny(from, "\r\n") {
		return Mail{}, fmt.Errorf("SMTP_FROM must be a valid address")
	}
	if usernameSet && strings.TrimSpace(username) == "" {
		return Mail{}, fmt.Errorf("SMTP_USERNAME must not be empty when SMTP is configured")
	}
	return Mail{Host: host, Port: port, Username: username, Password: password, From: from}, nil
}

func loadBootstrap(lookup LookupEnv) (Bootstrap, error) {
	email, _ := lookup("BOOTSTRAP_ADMIN_EMAIL")
	workspace, _ := lookup("BOOTSTRAP_ADMIN_WORKSPACE")
	password, _ := lookup("BOOTSTRAP_ADMIN_PASSWORD")
	setupToken := valueOrDefault(lookup, "BOOTSTRAP_SETUP_TOKEN", "")
	workspaceLocale := strings.TrimSpace(valueOrDefault(lookup, "BOOTSTRAP_ADMIN_WORKSPACE_LOCALE", "en"))
	if workspaceLocale != "en" && workspaceLocale != "es" {
		return Bootstrap{}, fmt.Errorf("BOOTSTRAP_ADMIN_WORKSPACE_LOCALE must be %q or %q", "en", "es")
	}
	if strings.TrimSpace(setupToken) == "" {
		setupToken = ""
	} else if len(utf16.Encode([]rune(setupToken))) > maxBootstrapSetupTokenLength {
		return Bootstrap{}, fmt.Errorf("BOOTSTRAP_SETUP_TOKEN must be at most %d characters", maxBootstrapSetupTokenLength)
	}
	return Bootstrap{
		AdminEmail: strings.TrimSpace(email), AdminPassword: password,
		AdminWorkspace: strings.TrimSpace(workspace), AdminWorkspaceLocale: workspaceLocale,
		SetupToken: setupToken,
	}, nil
}

func loadHTTP(lookup LookupEnv) (HTTP, error) {
	secure, err := boolValue(lookup, "HTTP_SECURE", true)
	if err != nil {
		return HTTP{}, err
	}
	readHeaderTimeout, err := durationValue(
		lookup, "HTTP_READ_HEADER_TIMEOUT", 10*time.Second, time.Second, time.Minute,
	)
	if err != nil {
		return HTTP{}, err
	}
	requestTimeout, err := durationValue(
		lookup, "HTTP_REQUEST_TIMEOUT", 30*time.Second, time.Second, 5*time.Minute,
	)
	if err != nil {
		return HTTP{}, err
	}
	shutdownTimeout, err := durationValue(
		lookup, "HTTP_SHUTDOWN_TIMEOUT", 10*time.Second, time.Second, 2*time.Minute,
	)
	if err != nil {
		return HTTP{}, err
	}
	readinessTimeout, err := durationValue(
		lookup, "HTTP_READINESS_TIMEOUT", 2*time.Second, 100*time.Millisecond, 30*time.Second,
	)
	if err != nil {
		return HTTP{}, err
	}
	maxHeaderBytes, err := rangedInt(
		lookup, "HTTP_MAX_HEADER_BYTES", 32*1024, 8*1024, 1024*1024,
	)
	if err != nil {
		return HTTP{}, err
	}
	maxBodyBytes, err := rangedInt(
		lookup, "HTTP_MAX_BODY_BYTES", 1024*1024, 1024, 16*1024*1024,
	)
	if err != nil {
		return HTTP{}, err
	}
	maxPageSize, err := rangedInt(lookup, "HTTP_MAX_PAGE_SIZE", 100, 1, 100)
	if err != nil {
		return HTTP{}, err
	}
	defaultPageSize, err := rangedInt(
		lookup, "HTTP_DEFAULT_PAGE_SIZE", 50, 1, maxPageSize,
	)
	if err != nil {
		return HTTP{}, err
	}
	requestsPerMinute, err := rangedInt(
		lookup, "HTTP_REQUESTS_PER_MINUTE", 300, 1, 10000,
	)
	if err != nil {
		return HTTP{}, err
	}
	authRequestsPerMin, err := rangedInt(
		lookup, "HTTP_AUTH_REQUESTS_PER_MINUTE", 30, 1, requestsPerMinute,
	)
	if err != nil {
		return HTTP{}, err
	}
	ssePollInterval, err := durationValue(
		lookup, "HTTP_SSE_POLL_INTERVAL", time.Second, 100*time.Millisecond, 30*time.Second,
	)
	if err != nil {
		return HTTP{}, err
	}
	sseHeartbeat, err := durationValue(
		lookup, "HTTP_SSE_HEARTBEAT_INTERVAL", 15*time.Second, time.Second, time.Minute,
	)
	if err != nil {
		return HTTP{}, err
	}
	sseMaxLifetime, err := durationValue(
		lookup, "HTTP_SSE_MAX_LIFETIME", 5*time.Minute, time.Minute, time.Hour,
	)
	if err != nil {
		return HTTP{}, err
	}
	if sseHeartbeat >= sseMaxLifetime {
		return HTTP{}, fmt.Errorf("HTTP_SSE_HEARTBEAT_INTERVAL must be below HTTP_SSE_MAX_LIFETIME")
	}
	sseMaxConnections, err := rangedInt(
		lookup, "HTTP_SSE_MAX_CONNECTIONS", 100, 1, 10000,
	)
	if err != nil {
		return HTTP{}, err
	}
	sseMaxPerUser, err := rangedInt(
		lookup, "HTTP_SSE_MAX_CONNECTIONS_PER_USER", 5, 1, sseMaxConnections,
	)
	if err != nil {
		return HTTP{}, err
	}
	maxConcurrent, err := rangedInt(
		lookup, "HTTP_MAX_CONCURRENT_REQUESTS", 100, 1, 10000,
	)
	if err != nil {
		return HTTP{}, err
	}
	address := strings.TrimSpace(valueOrDefault(lookup, "HTTP_ADDRESS", "127.0.0.1:8080"))
	if address == "" {
		return HTTP{}, fmt.Errorf("HTTP_ADDRESS must not be empty")
	}
	if !secure {
		host, _, err := net.SplitHostPort(address)
		ip := net.ParseIP(host)
		if err != nil || ip == nil || !ip.IsLoopback() {
			return HTTP{}, fmt.Errorf("HTTP_SECURE=false requires HTTP_ADDRESS to bind a loopback IP address")
		}
	}
	return HTTP{
		Address: address, Secure: secure,
		ReadHeaderTimeout: readHeaderTimeout, RequestTimeout: requestTimeout,
		ShutdownTimeout: shutdownTimeout, ReadinessTimeout: readinessTimeout,
		MaxHeaderBytes: maxHeaderBytes, MaxBodyBytes: int64(maxBodyBytes),
		DefaultPageSize: defaultPageSize, MaxPageSize: maxPageSize,
		RequestsPerMinute:  requestsPerMinute,
		AuthRequestsPerMin: authRequestsPerMin,
		SSEPollInterval:    ssePollInterval, SSEHeartbeat: sseHeartbeat,
		SSEMaxLifetime: sseMaxLifetime, SSEMaxConnections: sseMaxConnections,
		SSEMaxPerUser: sseMaxPerUser, MaxConcurrent: maxConcurrent,
	}, nil
}

func loadData(lookup LookupEnv) (Data, error) {
	clientFieldsLimit, err := rangedInt(lookup, "CLIENT_FIELDS_MAX_PER_WORKSPACE", 50, 1, 50)
	if err != nil {
		return Data{}, err
	}
	exportRecords, err := rangedInt(lookup, "EXPORT_MAX_RECORDS", 1000, 1, 10000)
	if err != nil {
		return Data{}, err
	}
	exportBytes, err := rangedInt(lookup, "EXPORT_MAX_BYTES", 4*1024*1024, 64*1024, 4*1024*1024)
	if err != nil {
		return Data{}, err
	}
	auditRetention, err := durationValue(
		lookup, "AUDIT_RETENTION", 8760*time.Hour, 720*time.Hour, 87600*time.Hour,
	)
	if err != nil {
		return Data{}, err
	}
	return Data{
		ClientFieldsMaxPerWorkspace: clientFieldsLimit,
		ExportMaxRecords:            exportRecords,
		ExportMaxBytes:              exportBytes, AuditRetention: auditRetention,
	}, nil
}

func loadTelemetry(lookup LookupEnv) (Telemetry, error) {
	value := Telemetry{
		ServiceName: strings.TrimSpace(valueOrDefault(lookup, "OTEL_SERVICE_NAME", "dynamis-code-apps-template")),
		Endpoint:    strings.TrimSpace(valueOrDefault(lookup, "OTEL_EXPORTER_OTLP_ENDPOINT", "")),
	}
	if value.ServiceName == "" || len(value.ServiceName) > 255 {
		return Telemetry{}, fmt.Errorf("OTEL_SERVICE_NAME must be 1 to 255 characters")
	}
	if value.Endpoint != "" {
		endpoint, err := url.Parse(value.Endpoint)
		if err != nil || endpoint.Host == "" || endpoint.User != nil ||
			endpoint.RawQuery != "" || endpoint.Fragment != "" ||
			(endpoint.Scheme != "https" &&
				!(endpoint.Scheme == "http" && isLoopbackHost(endpoint.Hostname()))) {
			return Telemetry{}, fmt.Errorf("OTEL_EXPORTER_OTLP_ENDPOINT must use HTTPS or loopback HTTP")
		}
		value.Endpoint = strings.TrimRight(value.Endpoint, "/")
	}
	var err error
	value.ExportInterval, err = durationValue(
		lookup, "OTEL_METRIC_EXPORT_INTERVAL", 30*time.Second, 5*time.Second, 5*time.Minute,
	)
	if err != nil {
		return Telemetry{}, err
	}
	value.ExportTimeout, err = durationValue(
		lookup, "OTEL_EXPORTER_OTLP_TIMEOUT", 10*time.Second, time.Second, time.Minute,
	)
	if err != nil {
		return Telemetry{}, err
	}
	return value, nil
}

func loadMCP(lookup LookupEnv, publicURL string) (MCP, error) {
	authorizationServer, resourceURL, builtIn, err := loadMCPOAuth(lookup, publicURL)
	if err != nil {
		return MCP{}, err
	}
	raw := strings.TrimSpace(valueOrDefault(lookup, "MCP_ALLOWED_ORIGINS", ""))
	if raw == "" {
		return MCP{
			OAuthAuthorizationServer: authorizationServer, OAuthResourceURL: resourceURL, OAuthBuiltIn: builtIn,
		}, nil
	}
	origins := make([]string, 0)
	seen := make(map[string]bool)
	for _, value := range strings.Split(raw, ",") {
		value = strings.TrimSpace(value)
		origin, err := url.Parse(value)
		if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") ||
			origin.Host == "" || origin.User != nil || origin.Path != "" ||
			origin.RawQuery != "" || origin.Fragment != "" {
			return MCP{}, fmt.Errorf("MCP_ALLOWED_ORIGINS must contain exact HTTP origins")
		}
		if !seen[value] {
			origins = append(origins, value)
			seen[value] = true
		}
	}
	return MCP{
		AllowedOrigins: origins, OAuthAuthorizationServer: authorizationServer, OAuthResourceURL: resourceURL,
		OAuthBuiltIn: builtIn,
	}, nil
}

// loadMCPOAuth returns the authorization server and MCP resource identifier
// for RFC 9728 discovery. The resource is derived only from APP_PUBLIC_URL, never
// from request headers, so metadata cannot be redirected by Host manipulation.
func loadMCPOAuth(lookup LookupEnv, publicURL string) (string, string, bool, error) {
	builtIn, err := boolValue(lookup, "MCP_OAUTH_ENABLED", false)
	if err != nil {
		return "", "", false, err
	}
	authorizationServer := strings.TrimSpace(valueOrDefault(lookup, "MCP_OAUTH_AUTHORIZATION_SERVER", ""))
	if builtIn && authorizationServer != "" {
		return "", "", false, fmt.Errorf("MCP_OAUTH_ENABLED conflicts with MCP_OAUTH_AUTHORIZATION_SERVER")
	}
	if builtIn {
		if publicURL == "" {
			return "", "", false, fmt.Errorf("MCP_OAUTH_ENABLED requires APP_PUBLIC_URL")
		}
		if parsed, err := url.Parse(publicURL); err != nil || parsed.Path != "" {
			return "", "", false, fmt.Errorf("APP_PUBLIC_URL must be an origin when MCP_OAUTH_ENABLED is set")
		}
		return publicURL, publicURL + "/mcp", true, nil
	}
	if authorizationServer == "" {
		return "", "", false, nil
	}
	if publicURL == "" {
		return "", "", false, fmt.Errorf("MCP_OAUTH_AUTHORIZATION_SERVER requires APP_PUBLIC_URL")
	}
	public, err := url.Parse(publicURL)
	if err != nil || public.Path != "" {
		return "", "", false, fmt.Errorf("APP_PUBLIC_URL must be an origin when MCP_OAUTH_AUTHORIZATION_SERVER is set")
	}
	issuer, err := url.Parse(authorizationServer)
	if err != nil || issuer.Host == "" || issuer.User != nil || issuer.RawQuery != "" || issuer.Fragment != "" ||
		(issuer.Scheme != "https" && !(issuer.Scheme == "http" && isLoopbackHost(issuer.Hostname()))) ||
		strings.ContainsFunc(authorizationServer, func(r rune) bool {
			return r <= ' ' || r > '~' || r == '"' || r == '\\'
		}) {
		return "", "", false, fmt.Errorf("MCP_OAUTH_AUTHORIZATION_SERVER must use HTTPS or loopback HTTP without credentials, query, or fragment")
	}
	return authorizationServer, publicURL + "/mcp", false, nil
}

func loadOIDC(lookup LookupEnv) (OIDC, error) {
	enabled, err := boolValue(lookup, "OIDC_ENABLED", false)
	if err != nil {
		return OIDC{}, err
	}
	if !enabled {
		return OIDC{}, nil
	}
	oidc := OIDC{
		Enabled:      true,
		ProviderID:   strings.TrimSpace(valueOrDefault(lookup, "OIDC_PROVIDER_ID", "")),
		ProviderName: strings.TrimSpace(valueOrDefault(lookup, "OIDC_PROVIDER_NAME", "")),
		IssuerURL:    strings.TrimSpace(valueOrDefault(lookup, "OIDC_ISSUER_URL", "")),
		ClientID:     strings.TrimSpace(valueOrDefault(lookup, "OIDC_CLIENT_ID", "")),
		ClientSecret: valueOrDefault(lookup, "OIDC_CLIENT_SECRET", ""),
		RedirectURL:  strings.TrimSpace(valueOrDefault(lookup, "OIDC_REDIRECT_URL", "")),
	}
	if !providerIDPattern.MatchString(oidc.ProviderID) {
		return OIDC{}, fmt.Errorf("OIDC_PROVIDER_ID must be a lowercase stable identifier")
	}
	if oidc.ProviderName == "" || len(oidc.ProviderName) > 80 {
		return OIDC{}, fmt.Errorf("OIDC_PROVIDER_NAME must be 1 to 80 characters")
	}
	if oidc.ClientID == "" {
		return OIDC{}, fmt.Errorf("OIDC_CLIENT_ID is required when OIDC is enabled")
	}
	if oidc.ClientSecret == "" {
		return OIDC{}, fmt.Errorf("OIDC_CLIENT_SECRET is required when OIDC is enabled")
	}
	issuer, err := url.Parse(oidc.IssuerURL)
	if err != nil || issuer.Scheme != "https" || issuer.Host == "" ||
		issuer.User != nil || issuer.RawQuery != "" || issuer.Fragment != "" {
		return OIDC{}, fmt.Errorf("OIDC_ISSUER_URL must be an HTTPS issuer URL")
	}
	redirect, err := url.Parse(oidc.RedirectURL)
	if err != nil || redirect.Host == "" || redirect.User != nil ||
		redirect.RawQuery != "" || redirect.Fragment != "" ||
		(redirect.Scheme != "https" &&
			!(redirect.Scheme == "http" && isLoopbackHost(redirect.Hostname()))) {
		return OIDC{}, fmt.Errorf("OIDC_REDIRECT_URL must use HTTPS or loopback HTTP")
	}
	return oidc, nil
}

func loadMFA(lookup LookupEnv) (MFA, error) {
	enabled, err := boolValue(lookup, "MFA_ENABLED", false)
	if err != nil {
		return MFA{}, err
	}
	requireForAdmins, err := boolValue(lookup, "MFA_REQUIRE_FOR_ADMINS", false)
	if err != nil {
		return MFA{}, err
	}
	if !enabled {
		return MFA{RequireForAdmins: requireForAdmins}, nil
	}
	rawKey := strings.TrimSpace(valueOrDefault(lookup, "MFA_ENCRYPTION_KEY", ""))
	key, err := decode32ByteKey(rawKey)
	if err != nil {
		return MFA{}, fmt.Errorf("MFA_ENCRYPTION_KEY must encode exactly 32 bytes")
	}
	rpID := strings.TrimSpace(valueOrDefault(lookup, "WEBAUTHN_RP_ID", "localhost"))
	origin := strings.TrimRight(strings.TrimSpace(valueOrDefault(lookup, "WEBAUTHN_RP_ORIGIN", "http://localhost:8080")), "/")
	displayName := strings.TrimSpace(valueOrDefault(lookup, "WEBAUTHN_RP_DISPLAY_NAME", "Dynamis Code"))
	if !validRelyingPartyID(rpID) {
		return MFA{}, fmt.Errorf("WEBAUTHN_RP_ID must be a valid relying-party domain")
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Path != "" ||
		parsed.RawQuery != "" || parsed.Fragment != "" ||
		(parsed.Scheme != "https" && !(parsed.Scheme == "http" && isLoopbackHost(parsed.Hostname()))) {
		return MFA{}, fmt.Errorf("WEBAUTHN_RP_ORIGIN must use HTTPS or loopback HTTP")
	}
	originHost := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	rpID = strings.TrimSuffix(strings.ToLower(rpID), ".")
	if originHost != rpID && !strings.HasSuffix(originHost, "."+rpID) {
		return MFA{}, fmt.Errorf("WEBAUTHN_RP_ID must match or be a suffix of the origin host")
	}
	if displayName == "" || len(displayName) > 80 {
		return MFA{}, fmt.Errorf("WEBAUTHN_RP_DISPLAY_NAME must be 1 to 80 characters")
	}
	return MFA{Enabled: true, EncryptionKey: key, RelyingPartyID: rpID,
		Origins: []string{origin}, DisplayName: displayName,
		RequireForAdmins: requireForAdmins}, nil
}

func decode32ByteKey(raw string) ([]byte, error) {
	key, err := hex.DecodeString(raw)
	if err != nil || len(key) != 32 {
		key, err = base64.StdEncoding.DecodeString(raw)
	}
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("invalid key")
	}
	return key, nil
}

func validRelyingPartyID(value string) bool {
	if value == "" || strings.ContainsAny(value, "/:?#[]@ ") || net.ParseIP(value) != nil {
		return false
	}
	return strings.Contains(value, ".") || strings.EqualFold(value, "localhost")
}

func boolValue(lookup LookupEnv, key string, fallback bool) (bool, error) {
	raw, ok := lookup(key)
	if !ok {
		return fallback, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false", key)
	}
	return value, nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func valueOrDefault(lookup LookupEnv, key, fallback string) string {
	value, ok := lookup(key)
	if !ok {
		return fallback
	}
	return value
}

func positiveInt(lookup LookupEnv, key string, fallback int) (int, error) {
	return rangedInt(lookup, key, fallback, 1, 64)
}

func rangedInt(
	lookup LookupEnv,
	key string,
	fallback int,
	minimum int,
	maximum int,
) (int, error) {
	raw, ok := lookup(key)
	if !ok {
		return fallback, nil
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value < minimum || value > maximum {
		return 0, fmt.Errorf(
			"%s must be an integer from %d to %d", key, minimum, maximum,
		)
	}
	return value, nil
}

func durationValue(
	lookup LookupEnv,
	key string,
	fallback time.Duration,
	minimum time.Duration,
	maximum time.Duration,
) (time.Duration, error) {
	raw, ok := lookup(key)
	if !ok {
		return fallback, nil
	}
	value, err := time.ParseDuration(raw)
	if err != nil || value < minimum || value > maximum {
		return 0, fmt.Errorf(
			"%s must be a duration from %s to %s", key, minimum, maximum,
		)
	}
	return value, nil
}
