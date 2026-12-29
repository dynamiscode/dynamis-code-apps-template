package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/telemetry"
)

func TestSecurityHeadersConnectSrcAllowsOnlyStorageOrigin(t *testing.T) {
	t.Parallel()

	const policy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src %s; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
	for origin, connectSrc := range map[string]string{
		"": "'self'",
		"https://structured-closet-bnlu44g.t3.storageapi.dev": "'self' https://structured-closet-bnlu44g.t3.storageapi.dev",
	} {
		recorder := httptest.NewRecorder()
		securityHeadersMiddleware(http.NotFoundHandler(), true, origin).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
		if got, want := recorder.Header().Get("Content-Security-Policy"), fmt.Sprintf(policy, connectSrc); got != want {
			t.Fatalf("origin %q: CSP = %q, want %q", origin, got, want)
		}
	}
}

func TestBodyLimitFileOverrideIsRequestLocal(t *testing.T) {
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, err := io.Copy(io.Discard, request.Body)
		if err != nil {
			writer.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		writer.WriteHeader(http.StatusNoContent)
	})
	handler := bodyLimitMiddleware(next, 4, 8)

	fileRequest := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/"+strings.Repeat("a", 32)+"/files/content", strings.NewReader("12345678"))
	fileResponse := httptest.NewRecorder()
	handler.ServeHTTP(fileResponse, fileRequest)
	if fileResponse.Code != http.StatusNoContent {
		t.Fatalf("file response = %d, want %d", fileResponse.Code, http.StatusNoContent)
	}
	overLimitRequest := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/"+strings.Repeat("a", 32)+"/files/content", strings.NewReader("123456789"))
	overLimitResponse := httptest.NewRecorder()
	handler.ServeHTTP(overLimitResponse, overLimitRequest)
	if overLimitResponse.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized file response = %d, want %d", overLimitResponse.Code, http.StatusRequestEntityTooLarge)
	}

	ordinaryRequest := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader("12345"))
	ordinaryResponse := httptest.NewRecorder()
	handler.ServeHTTP(ordinaryResponse, ordinaryRequest)
	if ordinaryResponse.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("ordinary response = %d, want %d", ordinaryResponse.Code, http.StatusRequestEntityTooLarge)
	}

	jsonRequest := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+strings.Repeat("a", 32)+"/files", strings.NewReader("123456789"))
	jsonRequest.Header.Set("Content-Type", "application/json")
	jsonResponse := httptest.NewRecorder()
	handler.ServeHTTP(jsonResponse, jsonRequest)
	if jsonResponse.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("file initiation response = %d, want %d", jsonResponse.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestBodyLimitAllowsMultipartEnvelopeAroundFileLimit(t *testing.T) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "small.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(strings.Repeat("x", 8))); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if _, err := io.Copy(io.Discard, request.Body); err != nil {
			t.Errorf("read request body: %v", err)
			writer.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		writer.WriteHeader(http.StatusNoContent)
	})
	handler := bodyLimitMiddleware(next, 8, 8)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+strings.Repeat("a", 32)+"/files", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("multipart response = %d, want %d", response.Code, http.StatusNoContent)
	}
}

type streamDeadlineRecorder struct {
	*httptest.ResponseRecorder
	conn          net.Conn
	writeDeadline time.Time
}

func (response *streamDeadlineRecorder) SetWriteDeadline(deadline time.Time) error {
	if err := response.conn.SetWriteDeadline(deadline); err != nil {
		return err
	}
	response.writeDeadline = deadline
	return nil
}

func TestFileStreamingPathGetsRequestDeadline(t *testing.T) {
	conn, peer := net.Pipe()
	defer conn.Close()
	defer peer.Close()
	response := &streamDeadlineRecorder{ResponseRecorder: httptest.NewRecorder(), conn: conn}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const timeout = time.Minute
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		deadline, ok := request.Context().Deadline()
		if !ok {
			t.Error("file stream request has no context deadline")
		} else if got := response.writeDeadline; got.Before(deadline) || got.After(deadline.Add(time.Second)) {
			t.Errorf("file stream socket write deadline = %v, want near request deadline %v", got, deadline)
		}
		cancel()
		if err := request.Context().Err(); err != context.Canceled {
			t.Errorf("file proxy context after client cancellation = %v, want %v", err, context.Canceled)
		}
		writer.WriteHeader(http.StatusNoContent)
	})
	handler := telemetry.HTTPHandler(loggingMiddleware(timeoutMiddleware(next, timeout, slog.Default()), slog.Default()))
	request := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/files/file/content", nil).WithContext(ctx)
	handler.ServeHTTP(response, request)
	if !response.writeDeadline.IsZero() {
		t.Errorf("file stream socket write deadline after handler = %v, want cleared", response.writeDeadline)
	}
	if response.Code != http.StatusNoContent {
		t.Fatalf("response = %d, want %d", response.Code, http.StatusNoContent)
	}
}

func TestClientEventsStreamBypassesRequestConcurrencyLimit(t *testing.T) {
	served := false
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		served = true
		writer.WriteHeader(http.StatusOK)
	})
	// A zero-slot limiter rejects every ordinary request, so only the stream can pass.
	handler := concurrencyMiddleware(next, 0)
	stream := httptest.NewRecorder()
	handler.ServeHTTP(stream, httptest.NewRequest(http.MethodGet, "/workspaces/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/clients/events", nil))
	if !served || stream.Code != http.StatusOK {
		t.Fatalf("client events stream = %d served=%v, want it to bypass the limit", stream.Code, served)
	}
	served = false
	ordinary := httptest.NewRecorder()
	handler.ServeHTTP(ordinary, httptest.NewRequest(http.MethodGet, "/workspaces/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/clients", nil))
	if served {
		t.Fatal("ordinary client list request bypassed the concurrency limit")
	}
}

func TestNotificationEventsStreamBypassesRequestDeadlineAndConcurrencyLimit(t *testing.T) {
	served := false
	next := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		served = true
		if _, ok := request.Context().Deadline(); ok {
			t.Error("notification stream has request deadline")
		}
		writer.WriteHeader(http.StatusOK)
	})
	handler := timeoutMiddleware(concurrencyMiddleware(next, 0), time.Nanosecond, slog.Default())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/notifications/events", nil))
	if !served || response.Code != http.StatusOK {
		t.Fatalf("notification stream = %d served=%v, want it to bypass deadline and concurrency limit", response.Code, served)
	}
}

func TestRequestIDTokenBounds(t *testing.T) {
	handler := requestIDMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	hexID := "0123456789abcdef0123456789abcdef"
	tests := map[string]struct {
		header string
		kept   bool
	}{
		"legacy hex":       {hexID, true},
		"token":            {"abc_DEF-123", true},
		"128 chars":        {strings.Repeat("a", 128), true},
		"129 chars":        {strings.Repeat("a", 129), false},
		"empty":            {"", false},
		"space":            {"bad id", false},
		"path traversal":   {"../etc", false},
		"newline in value": {"a\nb", false},
	}
	for name, test := range tests {
		request := httptest.NewRequest(http.MethodGet, "/health/live", nil)
		request.Header.Set("X-Request-ID", test.header)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		got := response.Header().Get("X-Request-ID")
		if test.kept && got != test.header {
			t.Fatalf("%s: request ID = %q, want the inbound value kept", name, got)
		}
		decoded, err := base64.RawURLEncoding.DecodeString(got)
		if !test.kept && (got == test.header || err != nil || len(decoded) != 16 || len(got) != 22) {
			t.Fatalf("%s: request ID = %q, want a minted 22-char token", name, got)
		}
	}
}
func TestPublicSharePathIsRedactedFromLogs(t *testing.T) {
	if got := logPath("/share/secret-token"); got != "/share/[redacted]" {
		t.Fatalf("logPath() = %q", got)
	}
	if got := logPath("/workspaces/example/items"); got != "/workspaces/example/items" {
		t.Fatalf("ordinary logPath() = %q", got)
	}
	for path, want := range map[string]string{
		"/intake/intake-secret":                    "/intake/[redacted]",
		"/api/v1/intake/intake-secret":             "/api/v1/intake/[redacted]",
		"/webhooks/stripe/endpoint-token":          "/webhooks/stripe/[redacted]",
		"/webhooks/resend/endpoint-token":          "/webhooks/resend/[redacted]",
		"/unsubscribe/legacy-secret":               "/unsubscribe/[redacted]",
		"/invitations/invite-secret":               "/invitations/[redacted]",
		"/invitations/invite-secret/sign-in":       "/invitations/[redacted]/sign-in",
		"/invitations/proof-secret/verify":         "/invitations/[redacted]",
		"/invitations/continue":                    "/invitations/continue",
		"/invitations/continue/unexpected":         "/invitations/[redacted]",
		"/invitations/another-secret/register":     "/invitations/[redacted]/register",
		"/managed-invitations/invite-secret":       "/managed-invitations/[redacted]",
		"/managed-invitations/verify/proof-secret": "/managed-invitations/verify/[redacted]",
		"/managed-invitations/continue":            "/managed-invitations/continue",
	} {
		if got := logPath(path); got != want {
			t.Errorf("logPath(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestTimeoutMiddlewareContextDoneRace(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	timed := requestIDMiddleware(timeoutMiddleware(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
	}), time.Nanosecond, logger))
	var wg sync.WaitGroup
	for worker := 0; worker < 20; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				request := httptest.NewRequest(http.MethodGet, "/slow", nil).WithContext(ctx)
				response := httptest.NewRecorder()
				timed.ServeHTTP(response, request)
				assertTimeoutProblem(t, response, http.StatusGatewayTimeout, "request-timeout")
			}
		}()
	}
	wg.Wait()
}

func assertTimeoutProblem(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if response.Code != status || response.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("problem response = %d %s, %s", response.Code, response.Header().Get("Content-Type"), response.Body.String())
	}
	var value problem
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	if value.Status != status || value.Code != code || value.RequestID == "" || value.Type == "" || value.Instance == "" {
		t.Fatalf("problem = %+v", value)
	}
}

func TestSimilarPrivatePathsKeepRequestTimeout(t *testing.T) {
	handler := requestIDMiddleware(timeoutMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}), 10*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil))))
	for _, path := range []string{
		"/_internal/ui/v1/notifications/events/extra",
		"/_internal/ui/v1/notifications/events-extra",
		"/_internal/ui/v1/workspaces/1/clients/events/extra",
		"/_internal/ui/v1/workspaces/1/nested/clients/events",
		"/_internal/ui/v1/workspaces//clients/events",
	} {
		t.Run(path, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
			defer cancel()
			request := httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusGatewayTimeout {
				t.Fatalf("status = %d, want 504: %s", response.Code, response.Body.String())
			}
			var value problem
			if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
				t.Fatal(err)
			}
			if value.Code != "request-timeout" {
				t.Fatalf("problem code = %q, want request-timeout", value.Code)
			}
		})
	}
}
