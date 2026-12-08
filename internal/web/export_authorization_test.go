package web

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type deniedExport func(context.Context, identity.Principal, identity.WorkspaceID, identity.AuditContext) ([]byte, error)

func (f deniedExport) Export(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, audit identity.AuditContext) ([]byte, error) {
	return f(ctx, actor, workspaceID, audit)
}

func TestExportDenialUsesCurrentWorkspaceRead(t *testing.T) {
	for _, tc := range []struct {
		name     string
		err      error
		loseRead bool
		status   int
	}{
		{"forbidden with read", identity.ErrForbidden, false, http.StatusForbidden},
		{"forbidden without read", identity.ErrForbidden, true, http.StatusNotFound},
		{"invalid credential", identity.ErrInvalidToken, false, http.StatusForbidden},
		{"internal error", errors.New("failure"), false, http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 10, false)
			cookies, _ := noJSSession(t, auth, owner.UserID)
			handler.exporter = deniedExport(func(ctx context.Context, _ identity.Principal, workspaceID identity.WorkspaceID, _ identity.AuditContext) ([]byte, error) {
				if tc.loseRead {
					if _, err := db.ExecContext(ctx, `UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, identity.Viewer, workspaceID, owner.UserID); err != nil {
						t.Fatal(err)
					}
				}
				return nil, tc.err
			})
			response := request(handler.Routes(), http.MethodGet, "/workspaces/"+workspaceID.String()+"/settings/export/download", nil, cookies, nil)
			if response.Code != tc.status {
				t.Fatalf("status = %d, want %d", response.Code, tc.status)
			}
		})
	}
}

func TestExportDeniedBeforeExporterRuns(t *testing.T) {
	handler, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 10, false)
	cookies, _ := noJSSession(t, auth, owner.UserID)
	if _, err := db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, identity.Viewer, workspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	called := false
	handler.exporter = deniedExport(func(context.Context, identity.Principal, identity.WorkspaceID, identity.AuditContext) ([]byte, error) {
		called = true
		return nil, nil
	})
	base := "/workspaces/" + workspaceID.String() + "/settings/export"
	for _, path := range []string{base, base + "/download"} {
		response := request(handler.Routes(), http.MethodGet, path, nil, cookies, nil)
		if response.Code != http.StatusForbidden {
			t.Fatalf("%s status = %d, want forbidden", path, response.Code)
		}
	}
	if called {
		t.Fatal("exporter called for unauthorized user")
	}
}

type interruptedExportWriter struct {
	header http.Header
	status int
	err    error
}

func (w *interruptedExportWriter) Header() http.Header         { return w.header }
func (w *interruptedExportWriter) WriteHeader(status int)      { w.status = status }
func (w *interruptedExportWriter) Write(p []byte) (int, error) { return len(p) / 2, w.err }

func TestExportInterruptedDownloadIsDetectableAndRedacted(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"write error", errors.New("private transport failure")},
		{"short write", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, auth, workspaceID, owner, _ := testWebWithMFARawDB(t, 10, false)
			cookies, _ := noJSSession(t, auth, owner.UserID)
			const secret = "private export contents"
			handler.exporter = deniedExport(func(context.Context, identity.Principal, identity.WorkspaceID, identity.AuditContext) ([]byte, error) {
				return []byte(secret), nil
			})
			var logs bytes.Buffer
			handler.logger = slog.New(slog.NewTextHandler(&logs, nil))
			req := httptest.NewRequest(http.MethodGet, "/workspaces/"+workspaceID.String()+"/settings/export/download", nil)
			req.SetPathValue("workspaceId", workspaceID.String())
			for _, cookie := range cookies {
				req.AddCookie(cookie)
			}
			writer := &interruptedExportWriter{header: make(http.Header), err: tc.err}
			handler.exportWorkspace(writer, req)
			if writer.status != http.StatusOK || writer.header.Get("Content-Length") != strconv.Itoa(len(secret)) {
				t.Fatalf("status = %d, content length = %q", writer.status, writer.header.Get("Content-Length"))
			}
			if !strings.Contains(logs.String(), "workspace export download interrupted") || strings.Contains(logs.String(), secret) || strings.Contains(logs.String(), "private transport failure") {
				t.Fatal("missing or unsafe download failure log")
			}
		})
	}
}

func TestExportPageExplainsSlowDownloads(t *testing.T) {
	handler, auth, workspaceID, owner, _ := testWebWithMFARawDB(t, 10, false)
	cookies, _ := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspaceID.String() + "/settings/export"
	for _, tc := range []struct{ locale, message string }{
		{"en", "Large exports may take a while."},
		{"es", "Las exportaciones grandes pueden tardar."},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			localeCookies := append(append([]*http.Cookie(nil), cookies...), &http.Cookie{Name: "locale", Value: tc.locale})
			response := request(handler.Routes(), http.MethodGet, path, nil, localeCookies, nil)
			if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), tc.message) || !strings.Contains(response.Body.String(), path+"/download") {
				t.Fatalf("export page status = %d or missing download guidance", response.Code)
			}
		})
	}
}
