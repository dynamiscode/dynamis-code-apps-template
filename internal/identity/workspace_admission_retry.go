package identity

import (
	"context"
	"errors"
)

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
