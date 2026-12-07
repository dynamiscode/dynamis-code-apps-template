package bootstrap

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestWorkspaceLifecycleRetriesAndContinuesAfterErrors(t *testing.T) {
	deleted := make(chan struct{}, 2)
	warned := make(chan struct{}, 2)
	started := make(chan struct{}, 2)
	cleaned := make(chan struct{}, 2)
	finalized := make(chan struct{}, 2)
	attempts := 0
	stop := startWorkspaceLifecycle(context.Background(), func(context.Context) error {
		attempts++
		if attempts == 1 {
			return errors.New("temporary failure")
		}
		select {
		case deleted <- struct{}{}:
		default:
		}
		return nil
	}, func(context.Context) error {
		select {
		case warned <- struct{}{}:
		default:
		}
		return nil
	}, func(context.Context) error {
		select {
		case started <- struct{}{}:
		default:
		}
		return nil
	}, func(context.Context) error {
		select {
		case cleaned <- struct{}{}:
		default:
		}
		return nil
	}, func(context.Context) error {
		select {
		case finalized <- struct{}{}:
		default:
		}
		return nil
	}, 10*time.Millisecond)
	defer stop()

	for _, event := range []<-chan struct{}{warned, started, cleaned, finalized, deleted} {
		select {
		case <-event:
		case <-time.After(time.Second):
			t.Fatal("workspace lifecycle did not continue and retry")
		}
	}
}

func TestWorkspaceLifecycleStopCancelsInFlightWork(t *testing.T) {
	entered := make(chan struct{})
	exited := make(chan struct{})
	stop := startWorkspaceLifecycle(context.Background(), func(ctx context.Context) error {
		close(entered)
		<-ctx.Done()
		close(exited)
		return ctx.Err()
	}, func(context.Context) error { return nil }, func(context.Context) error { return nil }, func(context.Context) error { return nil }, func(context.Context) error { return nil }, time.Minute)
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("workspace lifecycle did not start")
	}
	stop()
	select {
	case <-exited:
	default:
		t.Fatal("stop returned before in-flight work exited")
	}
}
