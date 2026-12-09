package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/i18n"
)

func TestErrorResponsesAreLocalizedAndSafe(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	handler := &Handler{catalog: catalog}
	statuses := []struct {
		status int
		en, es string
	}{
		{http.StatusBadRequest, "Bad Request", "Solicitud incorrecta"},
		{http.StatusForbidden, "Forbidden", "Prohibido"},
		{http.StatusNotFound, "Not Found", "No encontrado"},
		{http.StatusConflict, "Conflict", "Conflicto"},
		{http.StatusUnprocessableEntity, "Unprocessable Entity", "No se pudo procesar la solicitud"},
		{http.StatusInternalServerError, "Internal Server Error", "Error interno del servidor"},
		{http.StatusServiceUnavailable, "Service Unavailable", "Servicio no disponible"},
	}
	for _, tc := range statuses {
		for _, locale := range []struct {
			name, title, message, home string
		}{
			{"en", tc.en, "The request could not be completed.", "Home"},
			{"es", tc.es, "No se pudo completar la solicitud.", "Inicio"},
		} {
			t.Run(http.StatusText(tc.status)+"/"+locale.name, func(t *testing.T) {
				response := httptest.NewRecorder()
				ctx := context.WithValue(context.Background(), localeContextKey{}, localeState{
					acceptLanguage: locale.name,
					returnPath:     "/private-secret-token",
					userEmail:      "private@example.com",
				})
				handler.renderError(&localeWriter{ResponseWriter: response, context: ctx}, tc.status)
				if response.Code != tc.status || response.Header().Get("Content-Language") != locale.name {
					t.Fatalf("status = %d, language = %q", response.Code, response.Header().Get("Content-Language"))
				}
				body := response.Body.String()
				for _, want := range []string{
					`<html lang="` + locale.name + `"`,
					`<h1 tabindex="-1" autofocus>` + locale.title + `</h1>`,
					locale.message,
					`href="/">` + locale.home + `</a>`,
				} {
					if !strings.Contains(body, want) {
						t.Errorf("response missing %q", want)
					}
				}
				for _, secret := range []string{"private-secret-token", "private@example.com"} {
					if strings.Contains(body, secret) {
						t.Errorf("response exposed %q", secret)
					}
				}
			})
		}
	}
}
