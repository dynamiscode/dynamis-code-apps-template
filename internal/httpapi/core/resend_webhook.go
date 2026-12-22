package core

import (
	"context"
	"errors"
	"io"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

const maxResendWebhookBodyBytes = 1 << 20

type resendWebhookIntake interface {
	IngestResendWebhook(ctx context.Context, endpointToken, svixID, svixTimestamp, svixSignature string, body []byte) error
}

func resendWebhook(service resendWebhookIntake) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxResendWebhookBodyBytes))
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				http.Error(w, "Payload too large", http.StatusRequestEntityTooLarge)
			} else {
				http.Error(w, "Invalid event", http.StatusBadRequest)
			}
			return
		}
		err = service.IngestResendWebhook(r.Context(), r.PathValue("endpointToken"), r.Header.Get("Svix-Id"), r.Header.Get("Svix-Timestamp"), r.Header.Get("Svix-Signature"), body)
		if err != nil {
			if errors.Is(err, workspaceemail.ErrResendWebhookInvalid) {
				http.Error(w, "Invalid event", http.StatusBadRequest)
			} else {
				http.Error(w, "Event temporarily unavailable", http.StatusServiceUnavailable)
			}
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	})
}
