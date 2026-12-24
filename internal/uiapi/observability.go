package uiapi

import (
	"context"
	"time"
)

const slowRequestPhase = 500 * time.Millisecond

type requestPhase struct {
	name    string
	elapsed time.Duration
}

// logSlowRequestPhases emits phase timings only when a phase crosses the slow
// threshold, keeping the log volume bounded and free of request data.
func (h *Handler) logSlowRequestPhases(ctx context.Context, requestID, operation string, phases []requestPhase) {
	for _, phase := range phases {
		if phase.elapsed < slowRequestPhase {
			continue
		}
		h.logger.WarnContext(ctx, "slow request phase",
			"request_id", requestID,
			"operation", operation,
			"phase", phase.name,
			"duration_ms", phase.elapsed.Milliseconds(),
		)
	}
}
