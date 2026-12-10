package uiapi

import (
	"net/http"
	"strings"
	"testing"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
)

func TestFilesExportPageAndDownload(t *testing.T) {
	f := newFileCopyFixture(t, &fakeFileCopy{})
	base := strings.Split(f.path, "/files/")[0] + "/settings/files/export"
	page := f.request(http.MethodGet, base+"?page=2", "", f.secret, "")
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `"versionNumber":2`) || !strings.Contains(page.Body.String(), `"total":51`) {
		t.Fatalf("export page = %d: %s", page.Code, page.Body.String())
	}
	download := f.request(http.MethodGet, base+"/"+appfiles.FileID(8).String()+"/download", "", f.secret, "")
	if download.Code != http.StatusOK || download.Body.String() != "version-two" {
		t.Fatalf("download = %d: %s", download.Code, download.Body.String())
	}
	invalid := f.request(http.MethodGet, base+"?page=0", "", f.secret, "")
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid page = %d", invalid.Code)
	}
	signedOut := f.request(http.MethodGet, base, "", "", "")
	if signedOut.Code != http.StatusUnauthorized {
		t.Fatalf("signed out = %d", signedOut.Code)
	}
}
