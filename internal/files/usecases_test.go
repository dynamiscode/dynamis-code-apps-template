package files

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func TestFileUseCasesRegisterInventoryActions(t *testing.T) {
	service := &Service{}
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	byID := make(map[string]*usecases.Descriptor, len(descriptors))
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatalf("register %q: %v", descriptor.ID, err)
		}
		byID[descriptor.ID] = descriptor
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{
		"files_list_v1", "files_get_v1", "files_create_v1", "files_upload_initiate_v1",
		"files_upload_complete_v1", "files_upload_status_get_v1", "files_upload_cancel_v1",
		"files_upload_acknowledge_v1", "files_copy_v1", "files_versions_list_v1",
		"files_version_upload_v1", "files_export_get_v1",
	} {
		if byID[id] == nil {
			t.Fatalf("missing descriptor %q", id)
		}
	}
	if !byID["files_get_v1"].Supports(usecases.SurfaceMCP) || !byID["files_get_v1"].Supports(usecases.SurfaceAssistant) {
		t.Fatalf("files_get_v1 surfaces = %v", byID["files_get_v1"].SupportedSurfaces)
	}
	if !byID["files_versions_list_v1"].Supports(usecases.SurfaceMCP) || !byID["files_versions_list_v1"].Supports(usecases.SurfaceAssistant) {
		t.Fatalf("files_versions_list_v1 surfaces = %v", byID["files_versions_list_v1"].SupportedSurfaces)
	}
	if !byID["files_list_v1"].Supports(usecases.SurfaceAssistant) || !byID["files_list_v1"].Supports(usecases.SurfaceAPI) {
		t.Fatalf("files_list_v1 surfaces = %v", byID["files_list_v1"].SupportedSurfaces)
	}
	for _, id := range []string{
		"files_create_v1", "files_upload_initiate_v1", "files_upload_complete_v1",
		"files_upload_cancel_v1", "files_copy_v1", "files_version_upload_v1",
	} {
		descriptor := byID[id]
		if !descriptor.Supports(usecases.SurfaceAssistant) || descriptor.Propose() == nil {
			t.Fatalf("%s must be an approval-gated assistant tool: surfaces=%v propose=%v", id, descriptor.SupportedSurfaces, descriptor.Propose() != nil)
		}
	}
	for _, id := range []string{"files_upload_acknowledge_v1", "files_export_get_v1"} {
		if byID[id].Supports(usecases.SurfaceAssistant) {
			t.Fatalf("%s must stay user-only", id)
		}
	}
	status := byID["files_upload_status_get_v1"]
	if status.Risk != usecases.RiskRead || len(status.Permissions) != 1 || status.Permissions[0] != "files:create" {
		t.Fatalf("files_upload_status_get_v1 metadata = %+v", status.Meta)
	}
	exportGet := byID["files_export_get_v1"]
	if len(exportGet.Permissions) != 1 || exportGet.Permissions[0] != "exports:create" {
		t.Fatalf("files_export_get_v1 permissions = %v", exportGet.Permissions)
	}
}

func TestFileUseCasesReadWriteAndBoundary(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "file-usecases@example.com", Password: "long-enough-password", WorkspaceName: "File Use Cases",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, completionStore{ObjectStore: store}, 1024, 4096, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "files:create")
	if err != nil {
		t.Fatal(err)
	}
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, auth)
	if err != nil {
		t.Fatal(err)
	}
	execute := func(id string, surface usecases.Surface, kind usecases.PrincipalKind, input any) (usecases.Response, error) {
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		return kernel.Execute(ctx, usecases.Request{
			UseCase: id, Surface: surface, PrincipalKind: kind,
			Actor: actor, WorkspaceID: owner.WorkspaceID, Input: raw, RequestID: "req-" + id,
		})
	}

	created, err := execute("files_create_v1", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]any{
		"originalName": "notes.txt", "size": 5, "contentType": "text/plain", "operationId": "create-op",
	})
	if err != nil {
		t.Fatalf("files_create_v1: %v", err)
	}
	createdView := responseData[fileReadView](t, created)
	if createdView.Status != string(Pending) || created.Reference == nil || created.Reference.ID != createdView.ID {
		t.Fatalf("created = %+v, reference = %+v", createdView, created.Reference)
	}
	createdID, err := ParseFileID(createdView.ID)
	if err != nil {
		t.Fatal(err)
	}
	written, err := service.PutContent(ctx, actor, owner.WorkspaceID, createdID, strings.NewReader("hello"), identity.AuditContext{RequestID: "content"})
	if err != nil {
		t.Fatal(err)
	}
	if written.Status != Pending {
		t.Fatalf("status after content write = %s, want pending", written.Status)
	}
	completed, err := execute("files_upload_complete_v1", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]string{"fileId": createdID.String()})
	if err != nil {
		t.Fatalf("files_upload_complete_v1: %v", err)
	}
	if completedView := responseData[fileReadView](t, completed); completedView.Status != string(Ready) {
		t.Fatalf("completed = %+v", completedView)
	}
	getResponse, err := execute("files_get_v1", usecases.SurfaceMCP, usecases.PrincipalAPIToken, map[string]string{"fileId": createdID.String()})
	if err != nil {
		t.Fatalf("files_get_v1: %v", err)
	}
	if got := responseData[fileReadView](t, getResponse); got.Name != "notes.txt" || got.VersionCount != 1 || got.SHA256 == "" {
		t.Fatalf("get = %+v", got)
	}

	copiedResponse, err := execute("files_copy_v1", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]string{
		"fileId": createdID.String(), "operationId": "copy-op",
	})
	if err != nil {
		t.Fatalf("files_copy_v1: %v", err)
	}
	copiedView := responseData[fileReadView](t, copiedResponse)
	if copiedView.ID == createdID.String() || copiedView.Status != string(Ready) || copiedResponse.Reference == nil || copiedResponse.Reference.ID != copiedView.ID {
		t.Fatalf("copy = %+v, reference = %+v", copiedView, copiedResponse.Reference)
	}
	copiedID, err := ParseFileID(copiedView.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, copiedReader, err := service.Open(ctx, actor, owner.WorkspaceID, copiedID)
	if err != nil {
		t.Fatal(err)
	}
	copiedContent, readErr := io.ReadAll(copiedReader)
	copiedReader.Close()
	if readErr != nil || string(copiedContent) != "hello" {
		t.Fatalf("copied content = %q, err = %v", copiedContent, readErr)
	}

	pendingResponse, err := execute("files_upload_initiate_v1", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]any{
		"originalName": "cancel.txt", "size": 4, "contentType": "text/plain", "operationId": "cancel-op",
	})
	if err != nil {
		t.Fatalf("files_upload_initiate_v1: %v", err)
	}
	cancelID := responseData[fileReadView](t, pendingResponse).ID
	statusResponse, err := execute("files_upload_status_get_v1", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]string{"fileId": cancelID})
	if err != nil || responseData[UploadStatus](t, statusResponse).State != "pending" {
		t.Fatalf("pending upload status = %+v, err = %v", statusResponse, err)
	}
	propose := func(id string, input any) workspacetools.Proposal {
		t.Helper()
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		value, err := kernel.Propose(ctx, usecases.Request{
			UseCase: id, Surface: usecases.SurfaceAssistant, PrincipalKind: usecases.PrincipalAssistantDelegation,
			Actor: actor, WorkspaceID: owner.WorkspaceID, Input: raw,
		})
		if err != nil {
			t.Fatalf("%s proposal: %v", id, err)
		}
		proposal, ok := value.(workspacetools.Proposal)
		if !ok || proposal.PreconditionHash == "" || proposal.TargetType != "file" {
			t.Fatalf("%s proposal = %#v", id, value)
		}
		return proposal
	}
	copyProposal := propose("files_copy_v1", map[string]string{
		"fileId": createdID.String(), "operationId": "copy-propose-op",
	})
	if !strings.Contains(copyProposal.TargetSummary, "notes.txt") || !strings.Contains(string(copyProposal.Arguments), "copy-propose-op") {
		t.Fatalf("copy proposal = %+v", copyProposal)
	}
	pendingProposal := propose("files_upload_cancel_v1", map[string]string{"fileId": cancelID})
	if _, err := execute("files_upload_cancel_v1", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]string{"fileId": cancelID}); err != nil {
		t.Fatalf("files_upload_cancel_v1: %v", err)
	}
	if canceledProposal := propose("files_upload_cancel_v1", map[string]string{"fileId": cancelID}); canceledProposal.PreconditionHash == pendingProposal.PreconditionHash {
		t.Fatalf("cancel precondition did not change after upload state changed: %+v", pendingProposal)
	}
	statusResponse, err = execute("files_upload_status_get_v1", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]string{"fileId": cancelID})
	if err != nil || responseData[UploadStatus](t, statusResponse).State != "canceled" {
		t.Fatalf("canceled upload status = %+v, err = %v", statusResponse, err)
	}

	browserFile, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "browser.txt", strings.NewReader("hi"), "browser-op", 0, identity.AuditContext{RequestID: "browser"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := execute("files_upload_acknowledge_v1", usecases.SurfacePrivateUI, usecases.PrincipalUser, map[string]string{"fileId": browserFile.ID.String()}); err != nil {
		t.Fatalf("files_upload_acknowledge_v1: %v", err)
	}
	if unacknowledgedID, _, err := service.BrowserUnacknowledged(ctx, actor, owner.WorkspaceID); err != nil || unacknowledgedID != 0 {
		t.Fatalf("unacknowledged browser operation = %d, err = %v", unacknowledgedID, err)
	}

	versionResponse, err := execute("files_version_upload_v1", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]any{
		"fileId": createdID.String(), "originalName": "notes.txt", "size": 5,
		"contentType": "text/plain", "operationId": "version-op",
	})
	if err != nil {
		t.Fatalf("files_version_upload_v1: %v", err)
	}
	versionID, err := ParseFileID(responseData[fileReadView](t, versionResponse).ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PutContent(ctx, actor, owner.WorkspaceID, versionID, strings.NewReader("hello"), identity.AuditContext{RequestID: "version-content"}); err != nil {
		t.Fatal(err)
	}
	if _, err := execute("files_upload_complete_v1", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]string{"fileId": versionID.String()}); err != nil {
		t.Fatalf("complete version: %v", err)
	}
	versionsResponse, err := execute("files_versions_list_v1", usecases.SurfaceAssistant, usecases.PrincipalAssistantDelegation, map[string]string{"fileId": createdID.String()})
	if err != nil {
		t.Fatalf("files_versions_list_v1: %v", err)
	}
	versions := responseData[[]fileVersionView](t, versionsResponse)
	if len(versions) != 2 || versions[0].VersionNumber != 2 || versions[1].VersionNumber != 1 {
		t.Fatalf("versions = %+v", versions)
	}

	listResponse, err := execute("files_list_v1", usecases.SurfaceAssistant, usecases.PrincipalAssistantDelegation, map[string]string{"query": "q=browser"})
	if err != nil {
		t.Fatalf("files_list_v1: %v", err)
	}
	if listed := responseData[fileListView](t, listResponse); listed.Total != 1 || len(listed.Files) != 1 || listed.Files[0].Name != "browser.txt" {
		t.Fatalf("list = %+v", listed)
	}

	exportResponse, err := execute("files_export_get_v1", usecases.SurfacePrivateUI, usecases.PrincipalUser, map[string]int{"page": 1})
	if err != nil {
		t.Fatalf("files_export_get_v1: %v", err)
	}
	if exported := responseData[fileExportView](t, exportResponse); exported.Total < 4 || exported.Page != 1 || len(exported.Files) < 4 {
		t.Fatalf("export page = %+v", exported)
	}

	originalVersionID, err := ParseFileID(versions[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	file, reader, err := service.OpenVersion(ctx, actor, owner.WorkspaceID, createdID, originalVersionID)
	if err != nil {
		t.Fatal(err)
	}
	versionContent, readErr := io.ReadAll(reader)
	reader.Close()
	if readErr != nil || file.ID != originalVersionID || string(versionContent) != "hello" {
		t.Fatalf("version download = %+v, content = %q, err = %v", file, versionContent, readErr)
	}
	if _, _, err := service.OpenVersion(ctx, actor, owner.WorkspaceID, createdID, copiedID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign version download error = %v, want ErrNotFound", err)
	}
	if _, _, err := service.OpenVersion(ctx, actor, owner.WorkspaceID+1000, createdID, originalVersionID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-workspace version download error = %v, want forbidden", err)
	}

	raw, err := json.Marshal(map[string]string{"fileId": createdID.String()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "files_get_v1", Surface: usecases.SurfaceMCP, PrincipalKind: usecases.PrincipalAPIToken,
		Actor: actor, WorkspaceID: owner.WorkspaceID + 1000, Input: raw,
	}); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("cross-workspace files_get_v1 error = %v, want forbidden", err)
	}
}

type completionStore struct{ ObjectStore }

func (completionStore) RequiresCompletion() bool { return true }

func responseData[T any](t *testing.T, response usecases.Response) T {
	t.Helper()
	raw, err := json.Marshal(response.Data)
	if err != nil {
		t.Fatal(err)
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}
