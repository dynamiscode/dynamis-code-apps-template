package identity

import (
	"context"
	"errors"
	"testing"
)

type admissionSerializationError struct{}

func (admissionSerializationError) Error() string    { return "serialization failure" }
func (admissionSerializationError) SQLState() string { return "40001" }

func TestMembershipAdmissionRetriesAndDoesNotRepeatCommittedNotification(t *testing.T) {
	attempts := 0
	_, err := retryMembershipAdmission(context.Background(), func() (WorkspaceID, error) {
		attempts++
		return 0, admissionSerializationError{}
	})
	if attempts != 3 || !errors.Is(err, ErrManagedWorkspaceAdmissionRetry) {
		t.Fatalf("exhausted admission: attempts=%d error=%v", attempts, err)
	}
	attempts = 0
	workspace, err := retryMembershipAdmission(context.Background(), func() (WorkspaceID, error) {
		attempts++
		return 42, errors.Join(ErrMembershipNotification, admissionSerializationError{})
	})
	if attempts != 1 || workspace != 42 || !errors.Is(err, ErrMembershipNotification) {
		t.Fatalf("committed notification: attempts=%d workspace=%v error=%v", attempts, workspace, err)
	}
}
