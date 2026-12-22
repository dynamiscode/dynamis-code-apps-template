// Package filestest provides an in-process S3-compatible endpoint for tests of
// the files package and the REST handlers that depend on it.
package filestest

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const amzDateLayout = "20060102T150405Z"

// S3Endpoint starts a path-style S3-compatible endpoint and points the AWS SDK
// credential chain at fixed test credentials. It returns the endpoint URL, which
// the caller passes as the storage endpoint. The endpoint does not verify SigV4
// signatures. It refuses unsigned requests, enforces presigned expiry, honors
// If-None-Match: *, and decodes aws-chunked uploads.
func S3Endpoint(t testing.TB) string {
	t.Helper()
	return S3EndpointWithClock(t, nil)
}

// S3Clock is a controllable clock for the in-process S3 endpoint. Advancing it
// expires presigned requests without waiting for the wall clock.
type S3Clock struct {
	nanos atomic.Int64
}

// NewS3Clock starts a clock at the current wall time.
func NewS3Clock() *S3Clock {
	clock := &S3Clock{}
	clock.nanos.Store(time.Now().UnixNano())
	return clock
}

// Now returns the current clock time.
func (c *S3Clock) Now() time.Time {
	return time.Unix(0, c.nanos.Load()).UTC()
}

// Advance moves the clock forward by d.
func (c *S3Clock) Advance(d time.Duration) {
	c.nanos.Add(int64(d))
}

// S3EndpointWithClock is S3Endpoint with presigned expiry evaluated against
// clock. A nil clock uses the wall clock.
func S3EndpointWithClock(t testing.TB, clock *S3Clock) string {
	t.Helper()
	t.Setenv("AWS_ACCESS_KEY_ID", "conformance-access")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "conformance-secret")
	t.Setenv("AWS_SESSION_TOKEN", "")
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(t.TempDir(), "config"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "credentials"))
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")

	server := httptest.NewServer(&fakeS3{objects: map[string][]fakeS3Version{}, clock: clock})
	t.Cleanup(server.Close)
	return server.URL
}

// fakeS3 is a minimal path-style S3 endpoint.
type fakeS3 struct {
	mu      sync.Mutex
	objects map[string][]fakeS3Version
	nextID  uint64
	clock   *S3Clock
}

type fakeS3Version struct {
	id          string
	body        []byte
	contentType string
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !isFakeS3Signed(r) {
		writeFakeS3Error(w, http.StatusForbidden, "AccessDenied", "request is not signed")
		return
	}
	now := time.Now()
	if f.clock != nil {
		now = f.clock.Now()
	}
	if fakeS3PresignExpired(r, now) {
		writeFakeS3Error(w, http.StatusForbidden, "AccessDenied", "Request has expired")
		return
	}
	switch r.Method {
	case http.MethodPut:
		f.put(w, r)
	case http.MethodGet, http.MethodHead:
		f.get(w, r)
	case http.MethodDelete:
		f.delete(w, r)
	default:
		writeFakeS3Error(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "method not allowed")
	}
}

func (f *fakeS3) put(w http.ResponseWriter, r *http.Request) {
	if fakeS3RejectsUnsolicitedChecksum(r) {
		writeFakeS3Error(w, http.StatusBadRequest, "InvalidRequest", "unsolicited checksum upload exceeds 16 MiB")
		return
	}
	var body []byte
	var err error
	if strings.Contains(r.Header.Get("Content-Encoding"), "aws-chunked") {
		body, err = readFakeS3ChunkedBody(r.Body)
	} else {
		body, err = io.ReadAll(r.Body)
	}
	if err != nil {
		writeFakeS3Error(w, http.StatusBadRequest, "IncompleteBody", "body could not be decoded")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.objects[r.URL.Path]; exists && r.Header.Get("If-None-Match") == "*" {
		writeFakeS3Error(w, http.StatusPreconditionFailed, "PreconditionFailed", "object exists")
		return
	}
	f.nextID++
	version := fakeS3Version{id: strconv.FormatUint(f.nextID, 10), body: body, contentType: r.Header.Get("Content-Type")}
	f.objects[r.URL.Path] = append(f.objects[r.URL.Path], version)
	w.Header().Set("x-amz-version-id", version.id)
	w.WriteHeader(http.StatusOK)
}

func (f *fakeS3) delete(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.objects, r.URL.Path)
	w.WriteHeader(http.StatusNoContent)
}

func (f *fakeS3) get(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	versions := f.objects[r.URL.Path]
	if len(versions) == 0 {
		writeFakeS3Error(w, http.StatusNotFound, "NoSuchKey", "The specified key does not exist.")
		return
	}
	version := versions[len(versions)-1]
	if id := r.URL.Query().Get("versionId"); id != "" {
		found := false
		for _, candidate := range versions {
			if candidate.id == id {
				version, found = candidate, true
				break
			}
		}
		if !found {
			writeFakeS3Error(w, http.StatusNotFound, "NoSuchVersion", "The specified version does not exist.")
			return
		}
	}
	w.Header().Set("Content-Type", version.contentType)
	w.Header().Set("x-amz-version-id", version.id)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(version.body))
}

func isFakeS3Signed(r *http.Request) bool {
	return r.URL.Query().Get("X-Amz-Signature") != "" || strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ")
}

func fakeS3PresignExpired(r *http.Request, now time.Time) bool {
	query := r.URL.Query()
	if query.Get("X-Amz-Signature") == "" {
		return false
	}
	issued, err := time.Parse(amzDateLayout, query.Get("X-Amz-Date"))
	if err != nil {
		return true
	}
	expires, err := strconv.Atoi(query.Get("X-Amz-Expires"))
	if err != nil {
		return true
	}
	return now.After(issued.Add(time.Duration(expires) * time.Second))
}

// maxFakeS3ChunkSize bounds the size a request may declare for one aws-chunked
// chunk, so a hostile size header cannot force a huge allocation. It matches
// the default per-object limit.
const maxFakeS3ChunkSize = 16 << 20

// maxFakeS3UnsolicitedChecksumSize models MinIO-style endpoints that reject
// unsolicited aws-chunked or checksum uploads above 16 MiB.
const maxFakeS3UnsolicitedChecksumSize = 16 << 20

// fakeS3RejectsUnsolicitedChecksum reports whether an upload larger than
// 16 MiB carries flexible checksum headers or aws-chunked trailers that the
// production S3 client must not emit without an explicit input checksum.
func fakeS3RejectsUnsolicitedChecksum(r *http.Request) bool {
	checksummed := strings.Contains(r.Header.Get("Content-Encoding"), "aws-chunked") ||
		r.Header.Get("X-Amz-Trailer") != "" ||
		r.Header.Get("X-Amz-Sdk-Checksum-Algorithm") != ""
	if !checksummed {
		for name := range r.Header {
			if strings.HasPrefix(strings.ToLower(name), "x-amz-checksum-") {
				checksummed = true
				break
			}
		}
	}
	if !checksummed {
		return false
	}
	size := r.ContentLength
	if decoded := r.Header.Get("X-Amz-Decoded-Content-Length"); decoded != "" {
		parsed, err := strconv.ParseInt(decoded, 10, 64)
		if err != nil {
			return true
		}
		size = parsed
	}
	return size > maxFakeS3UnsolicitedChecksumSize
}

// readFakeS3ChunkedBody decodes an aws-chunked payload and ignores trailers.
func readFakeS3ChunkedBody(source io.Reader) ([]byte, error) {
	reader := bufio.NewReader(source)
	var out bytes.Buffer
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		sizeText, _, _ := strings.Cut(strings.TrimSpace(line), ";")
		size, err := strconv.ParseInt(sizeText, 16, 64)
		if err != nil {
			return nil, err
		}
		if size == 0 {
			return out.Bytes(), nil
		}
		if size < 0 || size > maxFakeS3ChunkSize {
			return nil, fmt.Errorf("aws-chunked chunk size %d exceeds %d", size, maxFakeS3ChunkSize)
		}
		chunk := make([]byte, size)
		if _, err := io.ReadFull(reader, chunk); err != nil {
			return nil, err
		}
		out.Write(chunk)
		if _, err := reader.Discard(2); err != nil {
			return nil, err
		}
	}
}

func writeFakeS3Error(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>%s</Code><Message>%s</Message></Error>`, code, message)
}
