package identity

import (
	"context"
	"errors"
	"fmt"
)

func isAdmissionSerializationFailure(err error) bool {
	var state interface{ SQLState() string }
	return errors.As(err, &state) && state.SQLState() == "40001"
}

func retryMembershipAdmission(ctx context.Context, operation func() (WorkspaceID, error)) (WorkspaceID, error) {
	var notificationErr error
	workspace, err := retryWorkspaceAdmission(ctx, func() (WorkspaceID, error) {
		workspace, err := operation()
		if errors.Is(err, ErrMembershipNotification) {
			notificationErr = err
			return workspace, nil
		}
		return workspace, err
	})
	if isAdmissionSerializationFailure(err) {
		return 0, fmt.Errorf("%w: %v", ErrManagedWorkspaceAdmissionRetry, err)
	}
	if err != nil {
		return workspace, err
	}
	return workspace, notificationErr
}

func invitationDatabaseError(err, fallback error) error {
	if isAdmissionSerializationFailure(err) {
		return err
	}
	return fallback
}

func retryWorkspaceAdmission(ctx context.Context, operation func() (WorkspaceID, error)) (WorkspaceID, error) {
	for attempt := 0; ; attempt++ {
		workspaceID, err := operation()
		var state interface{ SQLState() string }
		if !errors.As(err, &state) || state.SQLState() != "40001" || attempt == 2 {
			return workspaceID, err
		}
		if err := ctx.Err(); err != nil {
			return 0, err
		}
	}
}
