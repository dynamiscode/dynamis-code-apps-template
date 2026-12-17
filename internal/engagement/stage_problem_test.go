package engagement

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestEngagementStageReorderErrorStalePrivateUI(t *testing.T) {
	err := engagementStageReorderError(usecases.SurfacePrivateUI, fmt.Errorf("%w: stage snapshot is stale", ErrStaleStages))
	if !errors.Is(err, ErrStaleStages) {
		t.Fatalf("stale error lost sentinel: %v", err)
	}
	problem, ok := err.(interface{ HTTPProblem() (int, string, string) })
	if !ok {
		t.Fatalf("stale error = %T, want HTTPProblem", err)
	}
	status, code, _ := problem.HTTPProblem()
	if status != http.StatusConflict || code != "engagement-stages-stale" {
		t.Fatalf("stale problem = %d %q, want 409 engagement-stages-stale", status, code)
	}
	if apiErr := engagementStageReorderError(usecases.SurfaceAPI, ErrStaleStages); !errors.Is(apiErr, ErrStaleStages) {
		t.Fatalf("api stale error = %v, want ErrStaleStages", apiErr)
	}
}
