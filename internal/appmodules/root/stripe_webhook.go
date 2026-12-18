package root

import (
	"context"
	"errors"
	"io"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/finance"
)

type stripeIntake interface {
	Ingest(context.Context, string, string, []byte) error
}

func stripeWebhook(service stripeIntake) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, "Invalid event", http.StatusBadRequest)
			return
		}
		if err := service.Ingest(r.Context(), r.PathValue("endpointToken"), r.Header.Get("Stripe-Signature"), body); err != nil {
			if errors.Is(err, finance.ErrStripeInvalid) {
				http.Error(w, "Invalid event", http.StatusBadRequest)
			} else {
				http.Error(w, "Event temporarily unavailable", http.StatusServiceUnavailable)
			}
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
