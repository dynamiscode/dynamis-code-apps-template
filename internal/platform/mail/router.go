package mail

import (
	"context"
	"errors"
	"log/slog"
)

// ErrNotConfigured means no sender exists for the workspace or the instance.
var ErrNotConfigured = errors.New("email delivery is not configured")

var (
	// ErrProviderRejected means the provider definitely refused the request.
	ErrProviderRejected = errors.New("provider rejected the message")
	// ErrProviderUnknown means the provider outcome cannot be established.
	ErrProviderUnknown = errors.New("provider outcome is unknown")
)

// ProviderReceipt is the provider's acceptance evidence for one submission.
type ProviderReceipt struct {
	MessageID string
}

// IdempotentResultSender submits with a stable idempotency key and reports the
// provider acceptance evidence and outcome class.
type IdempotentResultSender interface {
	SendIdempotentResult(ctx context.Context, recipient, subject, body, key string) (ProviderReceipt, error)
}

// WorkspaceSender routes invitation mail through a workspace's own SMTP settings
// when present, and through the instance sender otherwise.
type WorkspaceSender interface {
	Sender
	SendFor(ctx context.Context, workspaceID, recipient, subject, body string) error
	// Available reports whether instance-level (account) delivery is configured.
	Available() bool
}

// SubmissionTracker sends a message with an opaque reference and checks for
// provider acceptance. A negative lookup does not establish non-submission.
type SubmissionTracker interface {
	SendTracked(context.Context, string, string, string, string) error
	SubmissionAccepted(context.Context, string, string) (bool, error)
}

// ResolveSubmissionTracker resolves a workspace sender once and reports whether
// it supports tracking. Unsupported callers should continue to use SendFor.
func ResolveSubmissionTracker(ctx context.Context, sender Sender, workspaceID string) (SubmissionTracker, bool, error) {
	if resolver, ok := sender.(interface {
		SenderFor(context.Context, string) (Sender, error)
	}); ok {
		var err error
		sender, err = resolver.SenderFor(ctx, workspaceID)
		if err != nil {
			return nil, false, err
		}
	} else if _, ok := sender.(WorkspaceSender); ok {
		return nil, false, nil
	}
	if sender == nil {
		return nil, false, ErrNotConfigured
	}
	tracker, ok := sender.(SubmissionTracker)
	return tracker, ok, nil
}

// SendInvitationFor selects the workspace provider once, even without account mail.
func SendInvitationFor(ctx context.Context, logger *slog.Logger, sender Sender, workspaceID, recipient, subject, body, reference string) error {
	stage := "resolve"
	var err error
	if resolver, ok := sender.(interface {
		SenderFor(context.Context, string) (Sender, error)
	}); ok {
		sender, err = resolver.SenderFor(ctx, workspaceID)
	}
	if err == nil {
		stage = "submit"
		if tracker, ok := sender.(SubmissionTracker); ok {
			err = tracker.SendTracked(ctx, recipient, subject, body, reference)
		} else {
			err = SendFor(ctx, sender, workspaceID, recipient, subject, body)
		}
	}
	if err == nil || logger == nil {
		return err
	}
	// Provider errors can contain recipients, credentials or invitation links.
	reason := "failed"
	switch {
	case errors.Is(err, ErrNotConfigured):
		reason = "not_configured"
	case errors.Is(err, ErrProviderRejected):
		reason = "provider_rejected"
	case errors.Is(err, ErrProviderUnknown):
		reason = "provider_unknown"
	case errors.Is(err, context.DeadlineExceeded):
		reason = "timeout"
	}
	logger.WarnContext(ctx, "managed invitation email failed", "workspace_id", workspaceID, "stage", stage, "reason", reason)
	return err
}

// SendFor delivers through the workspace router when one is wired, else the plain sender.
func SendFor(ctx context.Context, sender Sender, workspaceID, recipient, subject, body string) error {
	if router, ok := sender.(WorkspaceSender); ok {
		return router.SendFor(ctx, workspaceID, recipient, subject, body)
	}
	if sender == nil {
		return ErrNotConfigured
	}
	return sender.Send(ctx, recipient, subject, body)
}

// SendIdempotentFor uses provider deduplication when available.
func SendIdempotentFor(ctx context.Context, sender Sender, workspaceID, recipient, subject, body, key string) error {
	if resolver, ok := sender.(interface {
		SenderFor(context.Context, string) (Sender, error)
	}); ok {
		var err error
		sender, err = resolver.SenderFor(ctx, workspaceID)
		if err != nil {
			return err
		}
	} else if router, ok := sender.(WorkspaceSender); ok {
		return router.SendFor(ctx, workspaceID, recipient, subject, body)
	}
	if sender == nil {
		return ErrNotConfigured
	}
	if keyed, ok := sender.(interface {
		SendIdempotent(context.Context, string, string, string, string) error
	}); ok {
		return keyed.SendIdempotent(ctx, recipient, subject, body, key)
	}
	return sender.Send(ctx, recipient, subject, body)
}

// Enabled reports whether account email (verification, password reset) can be sent.
func Enabled(sender Sender) bool {
	if sender == nil {
		return false
	}
	if router, ok := sender.(WorkspaceSender); ok {
		return router.Available()
	}
	return true
}
