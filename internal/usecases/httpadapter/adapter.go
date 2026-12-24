// Package httpadapter exposes registered use cases as HTTP JSON endpoints for
// public API or private UI surfaces. It owns only transport authentication,
// input decoding, status codes, and error framing.
package httpadapter

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

const maxRequestBodyBytes = 1 << 20

// Authentication is produced by a surface-specific authenticator. The adapter
// never derives permissions from headers; it forwards the authenticated
// principal to the kernel.
type Authentication struct {
	Actor          identity.Principal
	WorkspaceID    identity.WorkspaceID
	PrincipalKind  usecases.PrincipalKind
	RequestID      string
	IdempotencyKey string
}

// ErrorWriter overrides the default JSON error envelope so a surface can keep
// its own framing (for example RFC 7807 problem details in the private UI).
type ErrorWriter func(http.ResponseWriter, *http.Request, error)

// ResponseTransform maps a kernel response to the JSON payload written on success.
type ResponseTransform func(usecases.Response) any

// Option configures transport behavior that is specific to a surface.
type Option func(*Adapter) error

// WithErrorWriter replaces the default error response writer.
func WithErrorWriter(writer ErrorWriter) Option {
	return func(adapter *Adapter) error {
		if writer == nil {
			return fmt.Errorf("HTTP use-case error writer is required")
		}
		adapter.ErrorWriter = writer
		return nil
	}
}

// WithResponseTransform replaces the default response envelope written on success.
func WithResponseTransform(transform ResponseTransform) Option {
	return func(adapter *Adapter) error {
		if transform == nil {
			return fmt.Errorf("HTTP use-case response transform is required")
		}
		adapter.ResponseTransform = transform
		return nil
	}
}

// Adapter registers use-case routes from one surface on a net/http mux.
type Adapter struct {
	Registry          *usecases.Registry
	Kernel            *usecases.Kernel
	Surface           usecases.Surface
	Authenticate      func(*http.Request) (Authentication, error)
	Exposure          usecases.Exposure
	ErrorWriter       ErrorWriter
	ResponseTransform ResponseTransform
}

// New constructs an HTTP adapter. Pass the same exposure policy used by the
// kernel so disabled routes are not registered at all.
func New(registry *usecases.Registry, kernel *usecases.Kernel, surface usecases.Surface, exposure usecases.Exposure, authenticate func(*http.Request) (Authentication, error), options ...Option) (*Adapter, error) {
	if registry == nil || kernel == nil {
		return nil, fmt.Errorf("use-case registry and kernel are required")
	}
	if !surface.Valid() {
		return nil, fmt.Errorf("invalid HTTP use-case surface %q", surface)
	}
	if authenticate == nil {
		return nil, fmt.Errorf("HTTP use-case authenticator is required")
	}
	if err := exposure.Validate(registry); err != nil {
		return nil, err
	}
	adapter := &Adapter{Registry: registry, Kernel: kernel, Surface: surface, Authenticate: authenticate, Exposure: exposure}
	for _, option := range options {
		if option == nil {
			continue
		}
		if err := option(adapter); err != nil {
			return nil, err
		}
	}
	if adapter.ErrorWriter == nil {
		adapter.ErrorWriter = writeError
	}
	return adapter, nil
}

// Register attaches every exposed route whose binding targets this adapter's
// surface. Routes disabled by exposure are intentionally not registered.
func (a *Adapter) Register(mux *http.ServeMux) error {
	if mux == nil {
		return fmt.Errorf("HTTP mux is required")
	}
	descriptors := a.Registry.All()
	if a.Surface == usecases.SurfacePrivateUI {
		descriptors = a.Registry.LatestForSurface(a.Surface)
	}
	for _, descriptor := range descriptors {
		for _, binding := range descriptor.Routes() {
			if binding.Surface != a.Surface || !a.Exposure.Allows(a.Registry, descriptor, a.Surface) {
				continue
			}
			pattern := binding.Method + " " + binding.Path
			mux.HandleFunc(pattern, a.handler(descriptor, binding))
		}
	}
	return nil
}

func (a *Adapter) handler(descriptor *usecases.Descriptor, binding usecases.RouteBinding) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		authentication, err := a.Authenticate(request)
		if err != nil {
			a.ErrorWriter(writer, request, err)
			return
		}
		if !binding.StreamRequest {
			request.Body = http.MaxBytesReader(writer, request.Body, maxRequestBodyBytes)
		}
		raw, err := binding.DecodeRequest(request)
		if err != nil {
			var problem interface {
				HTTPProblem() (int, string, string)
			}
			if !errors.As(err, &problem) {
				err = fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
			}
			a.ErrorWriter(writer, request, err)
			return
		}
		idempotencyKey := authentication.IdempotencyKey
		if header := strings.TrimSpace(request.Header.Get("Idempotency-Key")); header != "" {
			idempotencyKey = header
		}
		response, err := a.Kernel.Execute(request.Context(), usecases.Request{
			UseCase: descriptor.ID, UseCaseVersion: descriptor.Version, Surface: a.Surface, PrincipalKind: authentication.PrincipalKind,
			Actor: authentication.Actor, WorkspaceID: authentication.WorkspaceID,
			Input: raw, RequestID: authentication.RequestID, IdempotencyKey: idempotencyKey,
		})
		if err != nil {
			a.ErrorWriter(writer, request, err)
			return
		}
		status := binding.SuccessStatus
		if status == 0 {
			status = http.StatusOK
		}
		if override, ok := response.Data.(interface{ HTTPStatusCode() int }); ok {
			if code := override.HTTPStatusCode(); code != 0 {
				status = code
			}
		}
		for name, value := range binding.ResponseHeaders {
			writer.Header().Set(name, value)
		}
		if headers, ok := response.Data.(interface{ HTTPHeaders() map[string]string }); ok {
			for name, value := range headers.HTTPHeaders() {
				writer.Header().Set(name, value)
			}
		}
		if body, ok := response.Data.(interface{ WriteHTTPBody(http.ResponseWriter) }); ok {
			if closer, ok := response.Data.(io.Closer); ok {
				defer closer.Close()
			}
			writer.WriteHeader(status)
			body.WriteHTTPBody(writer)
			return
		}
		if status == http.StatusNoContent {
			writer.WriteHeader(status)
			return
		}
		payload := any(response)
		if a.ResponseTransform != nil {
			payload = a.ResponseTransform(response)
		}
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(status)
		_ = json.NewEncoder(writer).Encode(payload)
	}
}

type errorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// ClassifyError maps a use-case error to an HTTP status, stable code, and
// surface-safe message. Adapters may format the response differently while
// keeping the same error semantics.
func ClassifyError(err error) (status int, code, message string) {
	status = http.StatusInternalServerError
	code = "internal_error"
	message = "The request could not be completed."
	var problem interface {
		HTTPProblem() (int, string, string)
	}
	if errors.As(err, &problem) {
		status, code, message = problem.HTTPProblem()
		return status, code, message
	}
	switch {
	case errors.Is(err, usecases.ErrInvalidInput):
		status, code, message = http.StatusBadRequest, "invalid_input", err.Error()
	case errors.Is(err, usecases.ErrIdempotencyKeyRequired):
		status, code, message = http.StatusBadRequest, "idempotency_key_required", err.Error()
	case errors.Is(err, usecases.ErrIdempotencyConflict):
		status, code, message = http.StatusConflict, "idempotency_conflict", "The idempotency key was already used with different input."
	case errors.Is(err, usecases.ErrUnknownUseCase), errors.Is(err, usecases.ErrNotExposed):
		status, code, message = http.StatusNotFound, "not_found", "The requested operation is not available."
	case errors.Is(err, identity.ErrForbidden), errors.Is(err, usecases.ErrForbidden), errors.Is(err, usecases.ErrPrincipalNotAllowed):
		status, code, message = http.StatusForbidden, "forbidden", "You are not allowed to perform this operation."
	case errors.Is(err, io.ErrUnexpectedEOF):
		status, code, message = http.StatusBadRequest, "invalid_input", "The request body is invalid."
	}
	return status, code, message
}

func writeError(writer http.ResponseWriter, _ *http.Request, err error) {
	status, code, message := ClassifyError(err)
	var envelope errorEnvelope
	envelope.Error.Code = code
	envelope.Error.Message = message
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(envelope)
}
