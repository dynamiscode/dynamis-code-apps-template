package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/platform/publiclimits"
)

type publicLimitService interface {
	Consume(context.Context, []publiclimits.Bucket) (publiclimits.Result, error)
}

// WithPublicLimits enables the shared keyed-hash limiter store used by
// multi-instance frontends. Without it the route stays unavailable.
func WithPublicLimits(service publicLimitService) Option {
	return func(h *Handler) { h.publicLimits = service }
}

func (h *Handler) consumePublicLimit(w http.ResponseWriter, r *http.Request) {
	if h.publicLimits == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	var input struct {
		Buckets []publiclimits.Bucket `json:"buckets"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-rate-limit-request", "The request could not be processed.", requestID(r))
		return
	}
	result, err := h.publicLimits.Consume(r.Context(), input.Buckets)
	if errors.Is(err, publiclimits.ErrInvalidBucket) {
		writeProblem(w, http.StatusBadRequest, "invalid-rate-limit-request", "The request could not be processed.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusServiceUnavailable, "rate-limit-unavailable", "The request could not be completed.", requestID(r))
		return
	}
	if !result.Allowed {
		retry := result.RetryAfterSeconds
		if retry < 1 {
			retry = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(result)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
