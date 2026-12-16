package worker

import (
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

type RunWorkflowInput struct {
	WorkspaceID    int64  `json:"workspaceId"`
	ConversationID int64  `json:"conversationId"`
	RunID          int64  `json:"runId"`
	StartIntentID  string `json:"startIntentId"`
}

type RunWorkflowResult struct {
	Status    string `json:"status"`
	ErrorCode string `json:"errorCode,omitempty"`
}

// ActivityOutcome contains only status and a sanitized code. Prompt text,
// completion text, credentials, and delegation secrets never appear here or in
// workflow history.
type ActivityOutcome struct {
	Status    string `json:"status"`
	ErrorCode string `json:"errorCode,omitempty"`
	Ambiguous bool   `json:"ambiguous,omitempty"`
}

const ExecuteRunActivityName = "ExecuteRun"

// ConversationRunWorkflow accepts only opaque references. It starts one
// provider activity with a single attempt: ambiguous provider outcomes are
// recorded as unknown rather than blindly retried.
func ConversationRunWorkflow(ctx workflow.Context, input RunWorkflowInput) (RunWorkflowResult, error) {
	options := workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Minute,
		HeartbeatTimeout:    60 * time.Second,
		WaitForCancellation: true,
		RetryPolicy: &temporal.RetryPolicy{
			MaximumAttempts: 1,
		},
	}
	activityCtx := workflow.WithActivityOptions(ctx, options)
	var outcome ActivityOutcome
	err := workflow.ExecuteActivity(activityCtx, ExecuteRunActivityName, RunRef{
		WorkspaceID: input.WorkspaceID, ConversationID: input.ConversationID, RunID: input.RunID,
	}).Get(activityCtx, &outcome)
	if err != nil {
		if temporal.IsCanceledError(err) || ctx.Err() != nil {
			return RunWorkflowResult{Status: "stopped", ErrorCode: "canceled"}, nil
		}
		return RunWorkflowResult{}, err
	}
	return RunWorkflowResult{Status: outcome.Status, ErrorCode: outcome.ErrorCode}, nil
}
