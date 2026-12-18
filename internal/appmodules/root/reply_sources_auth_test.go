package root

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestReplySourcePrivateAPIAuthorization(t *testing.T) {
	for _, role := range []identity.Role{identity.Owner, identity.Admin, identity.Member, identity.Viewer} {
		t.Run(string(role), func(t *testing.T) {
			f := newClientAuthorizationFixture(t, role, false)
			path := webBase(f.a) + "/settings/reply-sources"
			request := matrixRequest{method: http.MethodPost, path: path, body: `{"action":"save","kind":"answer","question":"Hours?","answer":"Nine."}`}
			response := serveMatrixWeb(f.app.Handler, f.actor, request)
			want := http.StatusForbidden
			if role == identity.Owner || role == identity.Admin {
				want = http.StatusOK
			}
			if response.Code != want {
				t.Fatalf("create: %d %s", response.Code, response.Body.String())
			}
			response = serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: path})
			if response.Code != want {
				t.Fatalf("list: %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestReplySourcePrivateAPIIsolationAndForgery(t *testing.T) {
	f := newClientAuthorizationFixture(t, identity.Owner, true)
	var owner identity.UserID
	if err := f.app.DB.QueryRow(`SELECT user_id FROM workspace_members WHERE workspace_id=$1 AND role='owner'`, f.a.id).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	actor := matrixSignIn(t, f.app.Identity, owner, f.a.id)
	path := webBase(f.a) + "/settings/reply-sources"
	created := serveMatrixWeb(f.app.Handler, actor, matrixRequest{method: http.MethodPost, path: path, body: `{"action":"save","kind":"answer","question":"Private?","answer":"Private answer"}`})
	if created.Code != http.StatusOK {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	var source struct {
		ID       string `json:"id"`
		Revision int64  `json:"revision"`
		Content  string `json:"content"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &source); err != nil || source.ID == "" {
		t.Fatalf("created: %s %v", created.Body.String(), err)
	}
	foreignPath := webBase(f.b) + "/settings/reply-sources"
	foreign := serveMatrixWeb(f.app.Handler, f.bAdmin, matrixRequest{method: http.MethodPost, path: foreignPath, body: fmt.Sprintf(`{"action":"archive","id":%q,"revision":%d}`, source.ID, source.Revision)})
	if foreign.Code != http.StatusForbidden {
		t.Fatalf("foreign archive: %d %s", foreign.Code, foreign.Body.String())
	}
	crossWorkspace := serveMatrixWeb(f.app.Handler, f.bAdmin, matrixRequest{method: http.MethodGet, path: path})
	if crossWorkspace.Code != http.StatusForbidden {
		t.Fatalf("foreign workspace: %d %s", crossWorkspace.Code, crossWorkspace.Body.String())
	}
	for _, tc := range []struct{ name, origin, csrf string }{{"origin", "https://attacker.example", actor.csrf}, {"csrf", "https://matrix.example", "invalid"}} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(fmt.Sprintf(`{"action":"approve","id":%q,"revision":%d,"content":%q}`, source.ID, source.Revision, source.Content)))
			request.Header.Set("Authorization", "Bearer matrix-service-secret")
			request.Header.Set("Origin", tc.origin)
			request.Header.Set("X-CSRF-Token", tc.csrf)
			request.Header.Set("Content-Type", "application/json")
			for _, cookie := range actor.cookies {
				if cookie.Name == "session" {
					request.AddCookie(cookie)
				}
			}
			response := httptest.NewRecorder()
			f.app.Handler.ServeHTTP(response, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("forged request: %d %s", response.Code, response.Body.String())
			}
		})
	}
	current := serveMatrixWeb(f.app.Handler, actor, matrixRequest{method: http.MethodGet, path: path})
	if current.Code != http.StatusOK || !bytes.Contains(current.Body.Bytes(), []byte(`"status":"Draft"`)) {
		t.Fatalf("source changed: %d %s", current.Code, current.Body.String())
	}
	approval := fmt.Sprintf(`{"action":"approve","id":%q,"revision":%d,"content":%q}`, source.ID, source.Revision, source.Content)
	approved := serveMatrixWeb(f.app.Handler, actor, matrixRequest{method: http.MethodPost, path: path, body: approval})
	if approved.Code != http.StatusOK || !bytes.Contains(approved.Body.Bytes(), []byte(`"status":"Approved"`)) {
		t.Fatalf("approve: %d %s", approved.Code, approved.Body.String())
	}
	edited := serveMatrixWeb(f.app.Handler, actor, matrixRequest{method: http.MethodPost, path: path, body: fmt.Sprintf(`{"action":"save","id":%q,"revision":%d,"kind":"answer","question":"Private?","answer":"Changed"}`, source.ID, source.Revision)})
	if edited.Code != http.StatusOK || !bytes.Contains(edited.Body.Bytes(), []byte(`"status":"Stale"`)) {
		t.Fatalf("edit: %d %s", edited.Code, edited.Body.String())
	}
	obsolete := serveMatrixWeb(f.app.Handler, actor, matrixRequest{method: http.MethodPost, path: path, body: approval})
	if obsolete.Code != http.StatusConflict {
		t.Fatalf("obsolete approval: %d %s", obsolete.Code, obsolete.Body.String())
	}
	current = serveMatrixWeb(f.app.Handler, actor, matrixRequest{method: http.MethodGet, path: path})
	if current.Code != http.StatusOK || !bytes.Contains(current.Body.Bytes(), []byte(`"status":"Stale"`)) {
		t.Fatalf("obsolete approval changed state: %d %s", current.Code, current.Body.String())
	}
}
