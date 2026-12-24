package httpadapter_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

type streamTestAuthorizer struct{}

func (streamTestAuthorizer) PlanResourceAccess(_ context.Context, actor identity.Principal, _ identity.WorkspaceID, _ identity.Permission) (identity.ResourceAccessPlan, error) {
	return identity.ResourceAccessPlan{UserID: actor.UserID, Grants: [][]identity.RoleCondition{nil}}, nil
}

type streamTestBody struct {
	body   string
	closed *bool
}

func (b *streamTestBody) HTTPStatusCode() int { return http.StatusCreated }

func (b *streamTestBody) HTTPHeaders() map[string]string {
	return map[string]string{"Content-Type": "application/octet-stream", "X-Stream": "yes"}
}

func (b *streamTestBody) WriteHTTPBody(writer http.ResponseWriter) {
	_, _ = io.WriteString(writer, b.body)
}

func (b *streamTestBody) Close() error {
	*b.closed = true
	return nil
}

type streamTestProblem struct{}

func (streamTestProblem) Error() string { return "stream problem" }

func (streamTestProblem) HTTPProblem() (int, string, string) {
	return http.StatusUnprocessableEntity, "stream-invalid", "The stream framing is invalid."
}

func TestHTTPAdapterStreamsBodiesAndPreservesProblems(t *testing.T) {
	registry := usecases.NewRegistry()
	meta := func(id string) usecases.Meta {
		return usecases.Meta{
			ID: id, Version: "v1", Title: "Stream test", Description: "Exercise streaming transport.",
			Permissions: []identity.Permission{"files:read"}, PrincipalKinds: usecases.UserPrincipalKinds(),
			Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
			SupportedSurfaces: []usecases.Surface{usecases.SurfaceAPI},
			DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAPI},
		}
	}
	readAll := func(r *http.Request) (json.RawMessage, error) {
		size, err := io.Copy(io.Discard, r.Body)
		if err != nil {
			return nil, err
		}
		raw, err := json.Marshal(map[string]int64{"size": size})
		return raw, err
	}
	streaming, err := usecases.Define(
		meta("stream_request"),
		func(_ context.Context, _ usecases.Execution, input struct {
			Size int64 `json:"size"`
		}) (usecases.Reply[map[string]int64], error) {
			return usecases.Reply[map[string]int64]{Data: map[string]int64{"size": input.Size}}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost, Path: "/api/v1/stream",
			StreamRequest: true, DecodeRequest: readAll,
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	capped, err := usecases.Define(
		meta("stream_request_capped"),
		func(_ context.Context, _ usecases.Execution, input struct {
			Size int64 `json:"size"`
		}) (usecases.Reply[map[string]int64], error) {
			return usecases.Reply[map[string]int64]{Data: map[string]int64{"size": input.Size}}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost, Path: "/api/v1/stream-capped",
			DecodeRequest: readAll,
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	streamingOut, err := usecases.Define(
		meta("stream_response"),
		func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[*streamTestBody], error) {
			return usecases.Reply[*streamTestBody]{Data: &streamTestBody{body: "streamed bytes", closed: &closed}}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet, Path: "/api/v1/stream-out",
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	problem, err := usecases.Define(
		meta("stream_problem"),
		func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[struct{}], error) {
			return usecases.Reply[struct{}]{}, streamTestProblem{}
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodGet, Path: "/api/v1/stream-problem",
			DecodeRequest: func(*http.Request) (json.RawMessage, error) { return nil, streamTestProblem{} },
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range []*usecases.Descriptor{streaming, capped, streamingOut, problem} {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, streamTestAuthorizer{})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := httpadapter.New(registry, kernel, usecases.SurfaceAPI, usecases.Exposure{},
		func(*http.Request) (httpadapter.Authentication, error) {
			return httpadapter.Authentication{
				Actor:       identity.Principal{UserID: 1, WorkspaceID: 1, Role: identity.Admin, Permissions: map[identity.Permission]bool{"files:read": true}},
				WorkspaceID: 1, PrincipalKind: usecases.PrincipalUser,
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
	large := bytes.Repeat([]byte("a"), 1<<20+1024)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/stream", bytes.NewReader(large)))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"size":1049600`) {
		t.Fatalf("stream request = %d, %s", response.Code, response.Body.String())
	}
	cappedResponse := httptest.NewRecorder()
	mux.ServeHTTP(cappedResponse, httptest.NewRequest(http.MethodPost, "/api/v1/stream-capped", bytes.NewReader(large)))
	if cappedResponse.Code == http.StatusOK {
		t.Fatalf("capped request accepted oversized body: %d", cappedResponse.Code)
	}

	out := httptest.NewRecorder()
	mux.ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/api/v1/stream-out", nil))
	if out.Code != http.StatusCreated || out.Body.String() != "streamed bytes" ||
		out.Header().Get("Content-Type") != "application/octet-stream" ||
		out.Header().Get("X-Stream") != "yes" || !closed {
		t.Fatalf("stream response = %d, headers %v, body %q, closed %v", out.Code, out.Header(), out.Body.String(), closed)
	}

	problemResponse := httptest.NewRecorder()
	mux.ServeHTTP(problemResponse, httptest.NewRequest(http.MethodGet, "/api/v1/stream-problem", nil))
	if problemResponse.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(problemResponse.Body.String(), "stream-invalid") {
		t.Fatalf("problem response = %d, %s", problemResponse.Code, problemResponse.Body.String())
	}
	if status, code, _ := httpadapter.ClassifyError(errors.New("plain")); status != http.StatusInternalServerError || code != "internal_error" {
		t.Fatalf("plain classify = %d %s", status, code)
	}
}
