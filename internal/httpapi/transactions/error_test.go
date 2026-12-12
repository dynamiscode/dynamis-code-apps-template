package transactions

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	domaintransactions "example.com/dynamis-code/apps-template/internal/transactions"
)

func TestTransactionsRESTConcealedTarget(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	(&handler{}).transactionsError(response, request, errors.Join(identity.ErrNotFound, domaintransactions.ErrInvalidInput))
	if response.Code != http.StatusNotFound {
		t.Fatalf("concealed target = %d %s", response.Code, response.Body.String())
	}
}
