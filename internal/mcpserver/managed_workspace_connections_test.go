package mcpserver

import (
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

func TestManagedConnectionErrorsAreSanitized(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{workspaceemail.ErrManagedReviewStale, "the connection or authority changed; review again"},
		{identity.ErrForbidden, "access is denied"},
		{&workspaceemail.LoginError{Reason: "credential secret"}, "the connection could not be validated or is not configured"},
		{errors.New("credential secret"), "internal failure"},
	} {
		got := managedConnectionError(tc.err)
		if got == nil || got.Error() != tc.want || strings.Contains(got.Error(), "credential secret") {
			t.Fatalf("unsafe error: %v", got)
		}
	}
}
