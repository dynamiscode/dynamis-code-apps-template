package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/telemetry"
	"go.opentelemetry.io/otel/trace"
)

const maxBufferedResponseBytes = 4 * 1024 * 1024

const maxMultipartOverheadBytes = 1024 * 1024

var errResponseTooLarge = errors.New("response exceeds buffer limit")

func middleware(
	next http.Handler,
	cfg config.HTTP,
	limiter *rateLimiter,
	logger *slog.Logger,
	fileMaxBodyBytes int64,
	storageOrigin string,
) http.Handler {
	next = timeoutMiddleware(next, cfg.RequestTimeout, logger)
	next = concurrencyMiddleware(next, cfg.MaxConcurrent)
	next = rateLimitMiddleware(next, limiter)
	next = bodyLimitMiddleware(next, cfg.MaxBodyBytes, fileMaxBodyBytes)
	next = securityHeadersMiddleware(next, cfg.Secure, storageOrigin)
	next = loggingMiddleware(next, logger)
	return requestIDMiddleware(next)
}

func concurrencyMiddleware(next http.Handler, maximum int) http.Handler {
	active := make(chan struct{}, maximum)
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if isChangeStreamPath(request.URL.Path) || isNotificationEventsPath(request.URL.Path) || isAssistantStreamPath(request.URL.Path) {
			next.ServeHTTP(writer, request)
			return
		}
		select {
		case active <- struct{}{}:
			defer func() { <-active }()
			next.ServeHTTP(writer, request)
		default:
			telemetry.RecordLimitRejection(request.Context(), "http_request")
			writer.Header().Set("Retry-After", "1")
			writeProblem(writer, request, http.StatusTooManyRequests,
				"concurrency-limit", "The concurrent request limit was reached.")
		}
	})
}

func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestID := request.Header.Get("X-Request-ID")
		if !validRequestID(requestID) {
			var err error
			requestID, err = newRequestID()
			if err != nil {
				writeProblem(
					writer, request, http.StatusInternalServerError,
					"request-id-failed", "The request could not be started.",
				)
				return
			}
		}
		writer.Header().Set("X-Request-ID", requestID)
		request.Header.Set("X-Request-ID", requestID)
		next.ServeHTTP(writer, request.WithContext(
			withRequestID(request.Context(), requestID),
		))
	})
}

// newRequestID mints 128 random bits as unpadded base64url, which validRequestID accepts.
func newRequestID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value[:]), nil
}

// validRequestID accepts any bounded token, so existing hex request IDs stay valid.
func validRequestID(value string) bool {
	if len(value) == 0 || len(value) > 128 {
		return false
	}
	for index := range len(value) {
		char := value[index]
		isToken := char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' ||
			char >= '0' && char <= '9' || char == '_' || char == '-'
		if !isToken {
			return false
		}
	}
	return true
}

func securityHeadersMiddleware(next http.Handler, secure bool, storageOrigin string) http.Handler {
	connectSrc := "'self'"
	if storageOrigin != "" {
		connectSrc += " " + storageOrigin
	}
	csp := "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src " + connectSrc + "; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		headers := writer.Header()
		headers.Set("Content-Security-Policy", csp)
		headers.Set("X-Content-Type-Options", "nosniff")
		headers.Set("X-Frame-Options", "DENY")
		headers.Set("Referrer-Policy", "no-referrer")
		headers.Set("Permissions-Policy", "tools=(self)")
		headers.Set("Origin-Agent-Cluster", "?1")
		if secure {
			headers.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(writer, request)
	})
}

func bodyLimitMiddleware(next http.Handler, maximum, fileMaximum int64) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		limit := maximum
		if fileMaximum > 0 && isFileBodyPath(request) {
			limit = fileMaximum
			if request.Method == http.MethodPost {
				limit += maxMultipartOverheadBytes
			}
		}
		if request.Body != nil {
			request.Body = http.MaxBytesReader(writer, request.Body, limit)
		}
		next.ServeHTTP(writer, request)
	})
}

func isFileBodyPath(request *http.Request) bool {
	path := request.URL.Path
	if request.Method == http.MethodPut && isFileContentPath(path, "/api/v1/workspaces/") {
		return true
	}
	if request.Method != http.MethodPost ||
		!strings.HasSuffix(path, "/files") ||
		(!strings.HasPrefix(path, "/api/v1/workspaces/") && !strings.HasPrefix(path, "/workspaces/")) {
		return false
	}
	mediaType, params, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	return err == nil && mediaType == "multipart/form-data" && params["boundary"] != ""
}

type bufferedResponse struct {
	header   http.Header
	body     bytes.Buffer
	status   int
	writeErr error
}

func newBufferedResponse() *bufferedResponse {
	return &bufferedResponse{header: make(http.Header)}
}

func (response *bufferedResponse) Header() http.Header {
	return response.header
}

func (response *bufferedResponse) WriteHeader(status int) {
	if response.status == 0 {
		response.status = status
	}
}

func (response *bufferedResponse) Write(value []byte) (int, error) {
	if response.status == 0 {
		response.status = http.StatusOK
	}
	if response.body.Len()+len(value) > maxBufferedResponseBytes {
		response.writeErr = errResponseTooLarge
		return 0, errResponseTooLarge
	}
	return response.body.Write(value)
}

type handlerResult struct {
	response *bufferedResponse
	panicked bool
}

func timeoutMiddleware(
	next http.Handler,
	timeout time.Duration,
	logger *slog.Logger,
) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if isFileStreamingPath(request.URL.Path) {
			ctx, cancel := context.WithTimeout(request.Context(), timeout)
			defer cancel()
			controller := http.NewResponseController(writer)
			deadline := time.Now().Add(timeout)
			_ = controller.SetReadDeadline(deadline)
			_ = controller.SetWriteDeadline(deadline)
			defer controller.SetReadDeadline(time.Time{})
			defer controller.SetWriteDeadline(time.Time{})
			next.ServeHTTP(writer, request.WithContext(ctx))
			return
		}
		if isStreamingPath(request.URL.Path) {
			next.ServeHTTP(writer, request)
			return
		}
		ctx, cancel := context.WithTimeout(request.Context(), timeout)
		defer cancel()
		result := make(chan handlerResult, 1)
		response := newBufferedResponse()
		go func() {
			outcome := handlerResult{response: response}
			defer func() {
				if recover() != nil {
					outcome.panicked = true
				}
				result <- outcome
			}()
			next.ServeHTTP(response, request.WithContext(ctx))
		}()
		select {
		case outcome := <-result:
			if ctx.Err() != nil {
				timeoutProblem(writer, request.WithContext(ctx))
				return
			}
			if outcome.panicked || outcome.response.writeErr != nil {
				logger.Error("request handler failed", "request_id", requestIDFrom(ctx))
				internalProblem(writer, request.WithContext(ctx))
				return
			}
			copyHeaders(writer.Header(), outcome.response.header)
			status := outcome.response.status
			if status == 0 {
				status = http.StatusOK
			}
			writer.WriteHeader(status)
			_, _ = writer.Write(outcome.response.body.Bytes())
		case <-ctx.Done():
			timeoutProblem(writer, request.WithContext(ctx))
		}
	})
}

func isStreamingPath(path string) bool {
	return isChangeStreamPath(path) || isNotificationEventsPath(path) || isFileStreamingPath(path) || isAssistantStreamPath(path)
}

// isAssistantStreamPath reports the private assistant conversation SSE stream.
// It is exempt from response buffering and the ordinary request concurrency
// limit so the BFF can proxy persisted progress without buffering.
func isAssistantStreamPath(path string) bool {
	const prefix = "/_internal/ui/v1/workspaces/"
	const marker = "/assistant/conversations/"
	if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, "/stream") || !strings.Contains(path, marker) {
		return false
	}
	remainder := strings.TrimSuffix(strings.TrimPrefix(path, prefix), "/stream")
	parts := strings.Split(remainder, marker)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || strings.Contains(parts[1], "/") {
		return false
	}
	return true
}

func isNotificationEventsPath(path string) bool {
	return path == "/notifications/events" || path == "/_internal/ui/v1/notifications/events"
}

// isChangeStreamPath reports a workspace realtime stream (Items or Clients). These
// streams are exempt from the request concurrency limit and the request deadline.
func isChangeStreamPath(path string) bool {
	if strings.HasPrefix(path, "/workspaces/") && strings.HasSuffix(path, "/clients/events") {
		return true
	}
	const prefix = "/_internal/ui/v1/workspaces/"
	const suffix = "/clients/events"
	if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, suffix) {
		return false
	}
	workspaceID := strings.TrimSuffix(strings.TrimPrefix(path, prefix), suffix)
	return workspaceID != "" && !strings.Contains(workspaceID, "/")
}

func isFileStreamingPath(path string) bool {
	return isFileContentPath(path, "/api/v1/workspaces/") ||
		isFileContentPath(path, "/workspaces/") ||
		isFileContentPath(path, "/_internal/ui/v1/workspaces/")
}

func isFileContentPath(path, prefix string) bool {
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	rest := strings.TrimPrefix(path, prefix)
	return strings.Contains(rest, "/files/") && strings.HasSuffix(rest, "/content")
}

func copyHeaders(destination http.Header, source http.Header) {
	for key, values := range source {
		destination.Del(key)
		for _, value := range values {
			destination.Add(key, value)
		}
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (writer *statusWriter) Flush() {
	if flusher, ok := writer.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (writer *statusWriter) WriteHeader(status int) {
	if writer.status == 0 {
		writer.status = status
	}
	writer.ResponseWriter.WriteHeader(status)
}

func (writer *statusWriter) Write(value []byte) (int, error) {
	if writer.status == 0 {
		writer.status = http.StatusOK
	}
	return writer.ResponseWriter.Write(value)
}

func loggingMiddleware(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		started := time.Now()
		response := &statusWriter{ResponseWriter: writer}
		next.ServeHTTP(response, request)
		status := response.status
		if status == 0 {
			status = http.StatusOK
		}
		attributes := []any{
			"request_id", requestIDFrom(request.Context()),
			"method", request.Method,
			"path", logPath(request.URL.Path),
			"status", status,
			"duration_ms", time.Since(started).Milliseconds(),
		}
		if traceparent := request.Header.Get("traceparent"); validTraceparent(traceparent) {
			attributes = append(attributes, "traceparent", traceparent)
		}
		if span := trace.SpanContextFromContext(request.Context()); span.IsValid() {
			attributes = append(attributes, "trace_id", span.TraceID().String())
		}
		logger.Info("http request", attributes...)
	})
}

func logPath(path string) string {
	for _, prefix := range []string{"/intake/", "/api/v1/intake/", "/webhooks/stripe/", "/webhooks/resend/", "/unsubscribe/"} {
		if strings.HasPrefix(path, prefix) {
			return prefix + "[redacted]"
		}
	}
	if strings.HasPrefix(path, "/share/") {
		return "/share/[redacted]"
	}
	if strings.HasPrefix(path, "/managed-invitations/") {
		tail := strings.TrimPrefix(path, "/managed-invitations/")
		if tail == "continue" {
			return path
		}
		if strings.HasPrefix(tail, "verify/") {
			return "/managed-invitations/verify/[redacted]"
		}
		return "/managed-invitations/[redacted]"
	}
	if strings.HasPrefix(path, "/invitations/") {
		tail := strings.TrimPrefix(path, "/invitations/")
		if tail == "continue" {
			return path
		}
		_, suffix, hasSuffix := strings.Cut(tail, "/")
		if hasSuffix && (suffix == "sign-in" || suffix == "register") {
			return "/invitations/[redacted]/" + suffix
		}
		return "/invitations/[redacted]"
	}
	return path
}

func validTraceparent(value string) bool {
	parts := strings.Split(value, "-")
	if len(parts) != 4 || len(parts[0]) != 2 || len(parts[1]) != 32 ||
		len(parts[2]) != 16 || len(parts[3]) != 2 {
		return false
	}
	for _, part := range parts {
		if strings.ToLower(part) != part {
			return false
		}
		if _, err := hex.DecodeString(part); err != nil {
			return false
		}
	}
	return parts[0] == "00" && parts[1] != strings.Repeat("0", 32) &&
		parts[2] != strings.Repeat("0", 16)
}
