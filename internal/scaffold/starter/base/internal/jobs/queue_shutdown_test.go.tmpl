package jobs

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCloseStopsWaitingAtShutdownDeadline(t *testing.T) {
	queue := &Queue{cancel: func() {}, done: make(chan struct{})}
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()

	if err := queue.Close(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Close error = %v, want shutdown deadline", err)
	}
}
