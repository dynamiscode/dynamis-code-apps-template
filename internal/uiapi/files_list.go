package uiapi

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

// Files list contract (DCS-422): the browser returns only to
// /workspaces/$workspaceId/files. Go owns the read via
// GET /_internal/ui/v1/workspaces/{workspaceId}/files (search, type/size
// filters, sort, paging) and session+CSRF multipart POST on the same path
// streaming into UploadBrowser as a new file (versionOf zero), mirroring the
// legacy filesUpload state machine. GET .../files/{fileId}/content streams
// content with Go-set headers. Recovery cancel/acknowledge reuse the
// operation actions from DCS-401.
// Legacy gates are preserved: a reader sees the list and, with
// files:create, the upload panel; a creator without files:read sees only
// the upload panel (no file data); a member with neither is denied (403)
// and a non-member conceals as 404. The files service rechecks files:read
// while listing, so no file data reaches a non-reader. The BFF carries no
// permission rule.

type fileItemJSON struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	MIME      string `json:"mime"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type fileDetailContextJSON struct {
	WorkspaceID int64  `json:"workspaceId"`
	FileID      string `json:"fileId"`
	Name        string `json:"name"`
	Mime        string `json:"mime"`
	Size        int64  `json:"size"`
}

type filesListContextJSON struct {
	WorkspaceID int64                    `json:"workspaceId"`
	Locale      string                   `json:"locale"`
	CanRead     bool                     `json:"canRead"`
	CanUpload   bool                     `json:"canUpload"`
	Files       []fileItemJSON           `json:"files"`
	Total       int                      `json:"total"`
	Page        int                      `json:"page"`
	Limit       int                      `json:"limit"`
	Search      string                   `json:"search"`
	MIME        string                   `json:"mime"`
	MinSize     *int64                   `json:"minSize,omitempty"`
	MaxSize     *int64                   `json:"maxSize,omitempty"`
	Sort        string                   `json:"sort"`
	Match       string                   `json:"match"`
	OperationID string                   `json:"operationId,omitempty"`
	Recovery    *fileVersionRecoveryJSON `json:"recovery"`
}

var filesQueryKeys = map[string]bool{
	"q": true, "search": true, "mime": true, "min_size": true, "max_size": true,
	"sort": true, "page": true, "limit": true, "match": true,
}

func filesListFail(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, http.StatusBadRequest, "invalid-files-query", "The file list selection is invalid.", requestID(r))
}

// parseFilesListQuery mirrors the legacy parseFileListQuery rules for the
// keys this screen accepts: unknown or repeated keys, an unsupported sort,
// out-of-range paging, and invalid size bounds are invalid. The files
// service revalidates while listing.
func parseFilesListQuery(w http.ResponseWriter, r *http.Request) (appfiles.ListInput, string, bool) {
	fail := func() (appfiles.ListInput, string, bool) { filesListFail(w, r); return appfiles.ListInput{}, "", false }
	query := r.URL.Query()
	for key, entries := range query {
		if !filesQueryKeys[key] || len(entries) > 1 {
			return fail()
		}
	}
	search := strings.TrimSpace(query.Get("q"))
	if search == "" {
		search = strings.TrimSpace(query.Get("search"))
	}
	mimeType := strings.TrimSpace(query.Get("mime"))
	if len(search) > 200 || len(mimeType) > 128 {
		return fail()
	}
	sort := query.Get("sort")
	if sort == "" {
		sort = "-created_at"
	}
	field := strings.TrimPrefix(sort, "-")
	if field != "original_name" && field != "size" && field != "created_at" {
		return fail()
	}
	page := 1
	if raw := query.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 1000000 {
			return fail()
		}
		page = n
	}
	limit := 50
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			return fail()
		}
		limit = n
	}
	match := query.Get("match")
	if match == "" {
		match = "all"
	}
	if match != "all" && match != "any" {
		return fail()
	}
	input := appfiles.ListInput{
		Limit: limit, Page: page, Search: search, MIME: mimeType,
		Sort: field, Match: match, Descending: strings.HasPrefix(sort, "-"),
	}
	parseSize := func(raw string) (*int64, bool) {
		if raw == "" {
			return nil, true
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			return nil, false
		}
		return &n, true
	}
	minSize, okMin := parseSize(query.Get("min_size"))
	maxSize, okMax := parseSize(query.Get("max_size"))
	if !okMin || !okMax || minSize != nil && maxSize != nil && *minSize > *maxSize {
		return fail()
	}
	input.MinSize, input.MaxSize = minSize, maxSize
	return input, sort, true
}

func (h *Handler) filesActor(w http.ResponseWriter, r *http.Request, permission identity.Permission) (identity.Session, identity.Principal, identity.WorkspaceID, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Session{}, identity.Principal{}, 0, false
	}
	parsedWorkspace, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsedWorkspace <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return identity.Session{}, identity.Principal{}, 0, false
	}
	workspaceID := identity.WorkspaceID(parsedWorkspace)
	actor, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permission)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "files-denied", "This workspace is not available with your current permissions.", requestID(r))
		return identity.Session{}, identity.Principal{}, 0, false
	}
	return session, actor, workspaceID, true
}

func (h *Handler) filesListContext(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	parsedWorkspace, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsedWorkspace <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return
	}
	workspaceID := identity.WorkspaceID(parsedWorkspace)
	ctx := r.Context()
	actor, readErr := h.identity.Authorize(ctx, session.UserID, workspaceID, identity.Permission("files:read"))
	canRead := readErr == nil
	if !canRead {
		actor, readErr = h.identity.Authorize(ctx, session.UserID, workspaceID, identity.Permission("files:create"))
		if readErr != nil {
			status, code := http.StatusNotFound, "files-not-found"
			if h.workspaceExportIsMember(r, session.UserID, workspaceID) {
				status, code = http.StatusForbidden, "files-denied"
			}
			writeProblem(w, status, code, "The requested files are not available.", requestID(r))
			return
		}
	}
	result := filesListContextJSON{
		WorkspaceID: int64(workspaceID), Locale: txnLocale(h, r, session, workspaceID),
		CanRead: canRead, CanUpload: actor.Permissions["files:create"],
		Files: []fileItemJSON{}, Page: 1, Limit: 50, Sort: "-created_at", Match: "all",
	}
	if canRead {
		input, sort, ok := parseFilesListQuery(w, r)
		if !ok {
			return
		}
		page, err := h.files.ListPage(ctx, actor, workspaceID, input)
		if errors.Is(err, appfiles.ErrInvalidInput) {
			filesListFail(w, r)
			return
		}
		if errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusForbidden, "files-denied", "The requested files are not available.", requestID(r))
			return
		}
		if err != nil {
			writeProblem(w, http.StatusInternalServerError, "files-failed", "Unable to load the files.", requestID(r))
			return
		}
		result.Total, result.Page, result.Limit = page.Total, input.Page, input.Limit
		result.Search, result.MIME, result.Sort, result.Match = input.Search, input.MIME, sort, input.Match
		result.MinSize, result.MaxSize = input.MinSize, input.MaxSize
		for _, file := range page.Files {
			mimeType := "application/octet-stream"
			if file.DetectedMIME != nil {
				mimeType = *file.DetectedMIME
			}
			result.Files = append(result.Files, fileItemJSON{
				ID: file.ID.String(), Name: file.OriginalName, Size: file.Size, MIME: mimeType,
				CreatedAt: file.CreatedAt.Format(time.RFC3339), UpdatedAt: file.UpdatedAt.Format(time.RFC3339),
			})
		}
	}
	if result.CanUpload {
		recoveryID, status, err := h.files.BrowserUnacknowledged(ctx, actor, workspaceID)
		if err != nil {
			writeProblem(w, http.StatusServiceUnavailable, "file-unknown", "The upload outcome is unknown.", requestID(r))
			return
		}
		result.OperationID, err = id.New()
		if err != nil {
			writeProblem(w, http.StatusServiceUnavailable, "file-unknown", "The upload outcome is unknown.", requestID(r))
			return
		}
		if recoveryID != 0 {
			result.Recovery = &fileVersionRecoveryJSON{
				FileID: recoveryID.String(), State: status.State, CleanupPending: status.CleanupPending,
			}
		}
	}
	writeJSON(w, http.StatusOK, result)
}

// fileUpload streams a multipart form (operationId + file parts) into a new
// file, extending the legacy filesUpload state machine (versionOf zero)
// behind session + CSRF headers instead of a form csrf part.
func (h *Handler) fileUpload(w http.ResponseWriter, r *http.Request) {
	session, actor, workspaceID, ok := h.filesActor(w, r, identity.Permission("files:create"))
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	reader, err := r.MultipartReader()
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "file-choose", "Choose a supported file to upload.", requestID(r))
		return
	}
	if r.Header.Get("X-UI-Native-Form") == "1" {
		part, err := reader.NextPart()
		if err != nil || part.FormName() != "csrf" {
			writeProblem(w, http.StatusForbidden, "csrf-invalid", "The CSRF token is invalid.", requestID(r))
			return
		}
		token, err := io.ReadAll(io.LimitReader(part, 4097))
		_ = part.Close()
		if err != nil || len(token) > 4096 || !h.identity.VerifyCSRF(r.Context(), session.ID, string(token)) {
			writeProblem(w, http.StatusForbidden, "csrf-invalid", "The CSRF token is invalid.", requestID(r))
			return
		}
	}
	operationID := ""
	for {
		part, err := reader.NextPart()
		if err != nil {
			writeProblem(w, http.StatusUnprocessableEntity, "file-choose", "Choose a supported file to upload.", requestID(r))
			return
		}
		switch part.FormName() {
		case "operationId":
			token, err := io.ReadAll(io.LimitReader(part, 129))
			_ = part.Close()
			if err != nil || len(token) < 1 || len(token) > 128 {
				writeProblem(w, http.StatusUnprocessableEntity, "file-invalid", "The selected file is invalid.", requestID(r))
				return
			}
			operationID = string(token)
		case "file":
			if part.FileName() == "" {
				_ = part.Close()
				writeProblem(w, http.StatusUnprocessableEntity, "file-choose", "Choose a supported file to upload.", requestID(r))
				return
			}
			if operationID == "" {
				operationID, err = id.New()
				if err != nil {
					writeProblem(w, http.StatusServiceUnavailable, "file-unknown", "The upload outcome is unknown.", requestID(r))
					return
				}
			}
			audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
			file, err := h.files.UploadBrowser(r.Context(), actor, workspaceID, part.FileName(), part, operationID, 0, audit)
			_ = part.Close()
			if err == nil && file.Status != appfiles.Ready {
				err = appfiles.ErrNotReady
			}
			if err != nil {
				writeFileUploadProblem(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, fileVersionUploadResultJSON{
				Status: "ready", ID: file.ID.String(), Name: file.OriginalName,
			})
			return
		default:
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
		}
	}
}

// fileDownload streams one file's content; Go sets the content headers and
// the BFF forwards the stream without buffering. Anything unavailable
// conceals as not-found, like the legacy content route.
func (h *Handler) fileDownload(w http.ResponseWriter, r *http.Request) {
	_, actor, workspaceID, ok := h.filesActor(w, r, identity.Permission("files:read"))
	if !ok {
		return
	}
	fileID := appfiles.ParseFileIDOrZero(r.PathValue("fileId"))
	if fileID == 0 {
		writeProblem(w, http.StatusNotFound, "file-not-found", "The requested file was not found.", requestID(r))
		return
	}
	file, reader, err := h.files.Open(r.Context(), actor, workspaceID, fileID)
	if err != nil {
		writeFileVersionsProblem(w, r, err)
		return
	}
	defer reader.Close()
	mimeType := "application/octet-stream"
	if file.DetectedMIME != nil {
		mimeType = *file.DetectedMIME
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", mimeType)
	if r.URL.Query().Get("preview") == "1" && appfiles.PreviewableMIME(mimeType) {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": file.OriginalName}))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "sandbox")
	} else {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.OriginalName}))
	}
	w.Header().Set("Content-Length", strconv.FormatInt(file.Size, 10))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, reader)
}

// fileDetail returns one ready file's name, detected MIME type, and size for
// the preview page. Service.Get only returns ready files, so anything else
// conceals as not-found like fileDownload; authorization rechecks happen in
// filesActor and again inside the files service.
func (h *Handler) fileDetail(w http.ResponseWriter, r *http.Request) {
	_, actor, workspaceID, ok := h.filesActor(w, r, identity.Permission("files:read"))
	if !ok {
		return
	}
	fileID := appfiles.ParseFileIDOrZero(r.PathValue("fileId"))
	if fileID == 0 {
		writeProblem(w, http.StatusNotFound, "file-not-found", "The requested file was not found.", requestID(r))
		return
	}
	file, err := h.files.Get(r.Context(), actor, workspaceID, fileID)
	if err != nil {
		writeFileVersionsProblem(w, r, err)
		return
	}
	mimeType := "application/octet-stream"
	if file.DetectedMIME != nil {
		mimeType = *file.DetectedMIME
	}
	writeJSON(w, http.StatusOK, fileDetailContextJSON{
		WorkspaceID: int64(workspaceID), FileID: file.ID.String(), Name: file.OriginalName, Mime: mimeType, Size: file.Size,
	})
}
