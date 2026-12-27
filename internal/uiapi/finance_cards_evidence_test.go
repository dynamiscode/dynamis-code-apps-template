package uiapi

import (
	"fmt"
	"net/http"
	"testing"

	"example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/finance"
)

func TestCardOpeningWithPublicEvidenceID(t *testing.T) {
	f := newCatalogFixture(t)
	f.handler = New(f.auth, "service-secret", "https://app.example", WithFinanceAccounts(finance.NewService(f.db, f.auth)))
	var id int64
	if err := f.db.QueryRowContext(t.Context(), `INSERT INTO files(workspace_id,owner_user_id,object_key,original_name,detected_mime,size,status,created_at,updated_at) VALUES($1,$2,'statement','statement.txt','text/plain',12,'ready','2020-01-01','2020-01-01') RETURNING id`, f.owner.WorkspaceID, f.owner.UserID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/workspaces/%d/finance/cards", f.owner.WorkspaceID)
	body := `{"name":"Zero","currency":"USD","amount":"0.00","locale":"en","openingOn":"2020-01-01","reference":"Statement","reason":"Opening","attested":true,"evidenceFileId":"` + files.FileID(id).String() + `","operationKey":"card-zero"}`
	response := f.request(http.MethodPost, path, body, f.secret, f.csrf)
	if response.Code != http.StatusCreated {
		t.Fatalf("create card = %d (%s)", response.Code, response.Body.String())
	}
}
