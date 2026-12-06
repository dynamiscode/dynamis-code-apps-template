package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

func TestManagedConnectionProblemsDoNotExposeProviderErrors(t *testing.T) {
	h := &handler{logger: slog.Default()}
	for _, tc := range []struct {
		err    error
		status int
	}{
		{workspaceemail.ErrManagedReviewStale, http.StatusConflict},
		{identity.ErrForbidden, http.StatusForbidden},
		{&workspaceemail.LoginError{Reason: "credential secret"}, http.StatusUnprocessableEntity},
		{errors.New("credential secret"), http.StatusInternalServerError},
	} {
		w := httptest.NewRecorder()
		h.managedConnectionProblem(w, httptest.NewRequest(http.MethodPut, "/", nil), tc.err)
		if w.Code != tc.status || strings.Contains(w.Body.String(), "credential secret") {
			t.Fatalf("unsafe problem: %d %s", w.Code, w.Body.String())
		}
	}
}
