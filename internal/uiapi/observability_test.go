package uiapi

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestLogSlowRequestPhasesOnlyLogsSlowPhases(t *testing.T) {
	var logs strings.Builder
	h := &Handler{logger: slog.New(slog.NewTextHandler(&logs, nil))}

	h.logSlowRequestPhases(context.Background(), "req-phase-test", "workspace-home", []requestPhase{
		{"fast", 10 * time.Millisecond},
		{"home", 750 * time.Millisecond},
	})
	output := logs.String()
	if strings.Contains(output, "phase=fast") {
		t.Fatalf("fast phase was logged: %s", output)
	}
	for _, want := range []string{
		"slow request phase", "request_id=req-phase-test", "operation=workspace-home", "phase=home", "duration_ms=750",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("slow phase log missing %q: %s", want, output)
		}
	}
}
