package config

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type FilesConfig struct{ Storage Storage }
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
	S3AccessKeyID           string
	S3SecretAccessKey       string
	S3AllowInsecureHTTP     bool
	S3ForcePathStyle        bool
	S3ConfirmedPutSemantics bool
	S3VersionedSnapshots    bool
	MaxObjectBytes          int64
	MaxWorkspaceBytes       int64
	SignedURLTTL            time.Duration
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
	storage.S3AccessKeyID = strings.TrimSpace(valueOrDefault(lookup, "STORAGE_S3_ACCESS_KEY_ID", ""))
	storage.S3SecretAccessKey = strings.TrimSpace(valueOrDefault(lookup, "STORAGE_S3_SECRET_ACCESS_KEY", ""))
	if err := ValidateS3Credentials(storage.S3AccessKeyID, storage.S3SecretAccessKey); err != nil {
		return Storage{}, err
	}
	storage.S3AllowInsecureHTTP, err = boolValue(lookup, "STORAGE_S3_ALLOW_INSECURE_HTTP", false)
	if err != nil {
		return Storage{}, err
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
		if parseErr != nil || endpoint.Host == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
			return Storage{}, fmt.Errorf("STORAGE_S3_ENDPOINT must be a URL without userinfo, query, or fragment")
		}
		if endpoint.Scheme != "https" && !(endpoint.Scheme == "http" && (isLoopbackHost(endpoint.Hostname()) || storage.S3AllowInsecureHTTP)) {
			if endpoint.Scheme == "http" {
				return Storage{}, fmt.Errorf("STORAGE_S3_ENDPOINT must use HTTPS unless STORAGE_S3_ALLOW_INSECURE_HTTP=true")
			}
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

// ValidateS3Credentials rejects a partial provider-neutral S3 credential pair,
// naming the missing variable without echoing either value.
func ValidateS3Credentials(accessKeyID, secretAccessKey string) error {
	if (accessKeyID == "") == (secretAccessKey == "") {
		return nil
	}
	missing := "STORAGE_S3_SECRET_ACCESS_KEY"
	if accessKeyID == "" {
		missing = "STORAGE_S3_ACCESS_KEY_ID"
	}
	return fmt.Errorf("%s is required when the other S3 credential is set", missing)
}

func LoadFilesFrom(lookup LookupEnv) (FilesConfig, error) {
	storage, err := loadStorage(lookup)
	if err != nil {
		return FilesConfig{}, err
	}
	return FilesConfig{Storage: storage}, nil
}
