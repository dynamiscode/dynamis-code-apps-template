package workspaceemail

import (
	"context"
	"fmt"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

// managedSender records only the latest delivery outcome, never message details.
type managedSender struct {
	service         *Service
	sender          appmail.Sender
	target, manager identity.WorkspaceID
	version         string
}

func (s *Service) wrapManagedSender(sender appmail.Sender, target, manager identity.WorkspaceID, version time.Time) appmail.Sender {
	if manager == 0 {
		return sender
	}
	managed := &managedSender{service: s, sender: sender, target: target, manager: manager, version: stamp(version)}
	if tracker, ok := sender.(appmail.SubmissionTracker); ok {
		return &managedTrackedSender{managedSender: managed, tracker: tracker}
	}
	return managed
}

func (s *Service) managedResolutionError(ctx context.Context, target, manager identity.WorkspaceID, version time.Time, err error) error {
	if manager == 0 {
		return err
	}
	return (&managedSender{service: s, target: target, manager: manager, version: stamp(version)}).record(ctx, err)
}

func (s *managedSender) record(ctx context.Context, err error) error {
	failed := 0
	if err != nil {
		failed = 1
	}
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if _, updateErr := s.service.exec(recordCtx, s.service.db, `UPDATE managed_email_connections SET delivery_failed = ? WHERE workspace_id = ? AND managing_workspace_id = ? AND updated_at = ?`, failed, s.target, s.manager, s.version); updateErr != nil {
		s.service.logger.ErrorContext(recordCtx, "could not record managed email delivery status")
	}
	return err
}

func (s *managedSender) Send(ctx context.Context, recipient, subject, body string) error {
	return s.record(ctx, s.sender.Send(ctx, recipient, subject, body))
}

func (s *managedSender) SendIdempotent(ctx context.Context, recipient, subject, body, key string) error {
	if sender, ok := s.sender.(interface {
		SendIdempotent(context.Context, string, string, string, string) error
	}); ok {
		return s.record(ctx, sender.SendIdempotent(ctx, recipient, subject, body, key))
	}
	return s.Send(ctx, recipient, subject, body)
}

func (s *managedSender) SendIdempotentResult(ctx context.Context, recipient, subject, body, key string) (appmail.ProviderReceipt, error) {
	if sender, ok := s.sender.(interface {
		SendIdempotentResult(context.Context, string, string, string, string) (appmail.ProviderReceipt, error)
	}); ok {
		receipt, err := sender.SendIdempotentResult(ctx, recipient, subject, body, key)
		return receipt, s.record(ctx, err)
	}
	err := fmt.Errorf("%w: sender has no idempotent result", appmail.ErrProviderRejected)
	return appmail.ProviderReceipt{}, s.record(ctx, err)
}

type managedTrackedSender struct {
	*managedSender
	tracker appmail.SubmissionTracker
}

func (s *managedTrackedSender) SendTracked(ctx context.Context, recipient, subject, body, reference string) error {
	return s.record(ctx, s.tracker.SendTracked(ctx, recipient, subject, body, reference))
}

func (s *managedTrackedSender) SubmissionAccepted(ctx context.Context, recipient, reference string) (bool, error) {
	return s.tracker.SubmissionAccepted(ctx, recipient, reference)
}
