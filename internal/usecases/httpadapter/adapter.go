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

// Adapter registers use-case routes from one surface on a net/http mux.
type Adapter struct {
	Registry     *usecases.Registry
	Kernel       *usecases.Kernel
	Surface      usecases.Surface
	Authenticate func(*http.Request) (Authentication, error)
	Exposure     usecases.Exposure
}

// New constructs an HTTP adapter. Pass the same exposure policy used by the
// kernel so disabled routes are not registered at all.
func New(registry *usecases.Registry, kernel *usecases.Kernel, surface usecases.Surface, exposure usecases.Exposure, authenticate func(*http.Request) (Authentication, error)) (*Adapter, error) {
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
	return &Adapter{Registry: registry, Kernel: kernel, Surface: surface, Authenticate: authenticate, Exposure: exposure}, nil
}

// Register attaches every exposed route whose binding targets this adapter's
// surface. Routes disabled by exposure are intentionally not registered.
func (a *Adapter) Register(mux *http.ServeMux) error {
	if mux == nil {
		return fmt.Errorf("HTTP mux is required")
	}
	for _, descriptor := range a.Registry.All() {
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
			writeError(writer, err)
			return
		}
		request.Body = http.MaxBytesReader(writer, request.Body, maxRequestBodyBytes)
		raw, err := binding.DecodeRequest(request)
		if err != nil {
			writeError(writer, fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err))
			return
		}
		idempotencyKey := authentication.IdempotencyKey
		if header := strings.TrimSpace(request.Header.Get("Idempotency-Key")); header != "" {
			idempotencyKey = header
		}
		response, err := a.Kernel.Execute(request.Context(), usecases.Request{
			UseCase: descriptor.ID, Surface: a.Surface, PrincipalKind: authentication.PrincipalKind,
			Actor: authentication.Actor, WorkspaceID: authentication.WorkspaceID,
			Input: raw, RequestID: authentication.RequestID, IdempotencyKey: idempotencyKey,
		})
		if err != nil {
			writeError(writer, err)
			return
		}
		status := binding.SuccessStatus
		if status == 0 {
			status = http.StatusOK
		}
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(status)
		if status != http.StatusNoContent {
			_ = json.NewEncoder(writer).Encode(response)
		}
	}
}

type errorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeError(writer http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	message := "The request could not be completed."
	switch {
	case errors.Is(err, usecases.ErrInvalidInput):
		status, code, message = http.StatusBadRequest, "invalid_input", err.Error()
	case errors.Is(err, usecases.ErrIdempotencyKeyRequired):
		status, code, message = http.StatusBadRequest, "idempotency_key_required", err.Error()
	case errors.Is(err, usecases.ErrUnknownUseCase), errors.Is(err, usecases.ErrNotExposed):
		status, code, message = http.StatusNotFound, "not_found", "The requested operation is not available."
	case errors.Is(err, identity.ErrForbidden), errors.Is(err, usecases.ErrForbidden), errors.Is(err, usecases.ErrPrincipalNotAllowed):
		status, code, message = http.StatusForbidden, "forbidden", "You are not allowed to perform this operation."
	case errors.Is(err, io.ErrUnexpectedEOF):
		status, code, message = http.StatusBadRequest, "invalid_input", "The request body is invalid."
	}
	var envelope errorEnvelope
	envelope.Error.Code = code
	envelope.Error.Message = message
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(envelope)
}
