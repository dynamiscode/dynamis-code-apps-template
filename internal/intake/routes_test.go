package intake

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

func intakeRouteMux(t *testing.T, f intakeUseCaseFixture) *http.ServeMux {
	t.Helper()
	adapter, err := httpadapter.New(f.registry, f.kernel, usecases.SurfacePrivateUI, usecases.Exposure{},
		func(request *http.Request) (httpadapter.Authentication, error) {
			if strings.HasSuffix(request.URL.Path, "/intake/check") {
				return httpadapter.Authentication{
					PrincipalKind: usecases.PrincipalPrivateUIService, RequestID: "intake-public-route",
				}, nil
			}
			return httpadapter.Authentication{
				Actor: f.principal, WorkspaceID: f.workspace,
				PrincipalKind: usecases.PrincipalUser, RequestID: "intake-route",
			}, nil
		},
		httpadapter.WithResponseTransform(func(response usecases.Response) any { return response.Data }),
	)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := adapter.Register(mux); err != nil {
		t.Fatal(err)
	}
	return mux
}

func TestIntakeRoutesMatchLegacyRawShapeAndKeepTokenScope(t *testing.T) {
	ctx := context.Background()
	f := newIntakeUseCaseFixture(t)
	mux := intakeRouteMux(t, f)
	base := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings", f.workspace)

	post := func(path, body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
		request.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(recorder, request)
		return recorder
	}

	initial := httptest.NewRecorder()
	mux.ServeHTTP(initial, httptest.NewRequest(http.MethodGet, base+"/intake", nil))
	if initial.Code != http.StatusOK {
		t.Fatalf("GET settings/intake = %d: %s", initial.Code, initial.Body.String())
	}
	if !strings.Contains(initial.Body.String(), `"publicLink":""`) {
		t.Fatalf("GET settings/intake missing required empty publicLink: %s", initial.Body.String())
	}
	if _, wrapped := decodeMap(t, initial.Body.Bytes())["data"]; wrapped {
		t.Fatalf("GET settings/intake returned registry envelope: %s", initial.Body.String())
	}

	created := post(base+"/intake/create", `{"consentText":"Please agree."}`)
	if created.Code != http.StatusOK {
		t.Fatalf("POST intake/create = %d: %s", created.Code, created.Body.String())
	}
	createdView := decodeMap(t, created.Body.Bytes())
	if createdView["active"] != true || createdView["linkState"] != "available" || !strings.HasPrefix(fmt.Sprint(createdView["publicLink"]), "https://app.example/intake#") {
		t.Fatalf("created intake = %#v", createdView)
	}

	token, err := f.service.GetToken(ctx, f.principal, f.workspace)
	if err != nil {
		t.Fatal(err)
	}
	check := post("/_internal/ui/v1/intake/check", fmt.Sprintf(`{"token":%q}`, token))
	if check.Code != http.StatusOK || decodeMap(t, check.Body.Bytes())["available"] != true || !strings.Contains(check.Body.String(), `"consentText":"Please agree."`) {
		t.Fatalf("POST intake/check = %d: %s", check.Code, check.Body.String())
	}
	unknown := post("/_internal/ui/v1/intake/check", `{"token":"missing"}`)
	if unknown.Code != http.StatusOK || decodeMap(t, unknown.Body.Bytes())["available"] != false {
		t.Fatalf("POST intake/check unknown = %d: %s", unknown.Code, unknown.Body.String())
	}

	if response := post(base+"/intake/rotate", `{"consentText":"Updated","confirmed":true}`); response.Code != http.StatusOK {
		t.Fatalf("POST intake/rotate = %d: %s", response.Code, response.Body.String())
	}
	if response := post(base+"/intake/consent", `{"consentText":"Updated consent."}`); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"consentText":"Updated consent."`) {
		t.Fatalf("POST intake/consent = %d: %s", response.Code, response.Body.String())
	}
	if response := post(base+"/intake/disable", `{"confirmed":true}`); response.Code != http.StatusOK || decodeMap(t, response.Body.Bytes())["active"] != false {
		t.Fatalf("POST intake/disable = %d: %s", response.Code, response.Body.String())
	}

	tokenA, err := f.auth.CreateAPIToken(ctx, f.principal, "intake delivery", []identity.Permission{"clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	saved := post(base+"/authorities/intake-email/save", fmt.Sprintf(`{"tokenId":%q}`, tokenA.ID.String()))
	if saved.Code != http.StatusOK || strings.Contains(saved.Body.String(), tokenA.Secret) || !strings.Contains(saved.Body.String(), fmt.Sprintf(`"currentTokenId":%q`, tokenA.ID.String())) {
		t.Fatalf("POST intake-email/save = %d: %s", saved.Code, saved.Body.String())
	}
	for _, path := range []string{base + "/authorities/intake-email", base + "/authorities/intake-email/clear", base + "/authorities/intake-email/retry"} {
		var response *httptest.ResponseRecorder
		if path == base+"/authorities/intake-email" {
			response = httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		} else {
			response = post(path, `{}`)
		}
		if response.Code != http.StatusOK {
			t.Fatalf("intake email authority %s = %d: %s", path, response.Code, response.Body.String())
		}
		if strings.Contains(response.Body.String(), tokenA.Secret) {
			t.Fatalf("intake email authority leaked token secret: %s", response.Body.String())
		}
		if _, wrapped := decodeMap(t, response.Body.Bytes())["data"]; wrapped {
			t.Fatalf("intake email authority returned registry envelope: %s", response.Body.String())
		}
	}
}

func decodeMap(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
	return value
}
