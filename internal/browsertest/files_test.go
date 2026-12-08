//go:build browser

package browsertest

import (
	"bytes"
	"context"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// openFiles signs in, opens the first workspace and its Files page. It returns the workspace path.
func openFiles(t *testing.T, tab context.Context) string {
	t.Helper()
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	if eval[bool](t, tab, `location.pathname === "/"`) {
		click(t, tab, ".cards a")
	}
	waitVisible(t, tab, "[data-workspace-home]")
	workspacePath := regexp.MustCompile(`^(/workspaces/[^/]+)`).FindString(eval[string](t, tab, "location.pathname"))
	navigate(t, tab, workspacePath+"/files")
	waitVisible(t, tab, "#file-upload")
	eventually(t, tab, `!document.getElementById("file-upload").disabled`, "upload recovery did not finish")
	return workspacePath
}
func (fixture *browserFixture) openIsolatedFiles(t *testing.T, tab context.Context) string {
	t.Helper()
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: fixture.appDBFile, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var workspace identity.WorkspaceID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := tx.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, t.Name(), now).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	email := "native-" + workspace.String() + "@example.com"
	var user identity.UserID
	if err := tx.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at) SELECT ?, password_hash, email_verified_at, ? FROM users WHERE email = ? RETURNING id`, email, now, fixtureOwnerEmail).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, workspace, user, now); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO workspace_creator_attributions (workspace_id, creator_user_id) VALUES (?, ?)`, workspace, user); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: fixture.appDBFile, MaxOpenConns: 1, MaxIdleConns: 1})
		if err != nil {
			t.Error(err)
			return
		}
		defer cleanup.Close()
		for _, query := range []string{
			`DELETE FROM browser_file_operations WHERE file_id IN (SELECT id FROM files WHERE workspace_id = ?)`,
			`DELETE FROM file_version_lineage WHERE file_id IN (SELECT id FROM files WHERE workspace_id = ?)`,
			`DELETE FROM files WHERE workspace_id = ?`,
			`DELETE FROM audit_events WHERE workspace_id = ?`,
			`DELETE FROM workspaces WHERE id = ?`,
		} {
			if _, err := cleanup.Exec(query, workspace); err != nil {
				t.Errorf("clean isolated workspace: %v", err)
				return
			}
		}
		if _, err := cleanup.Exec(`DELETE FROM users WHERE id = ?`, user); err != nil {
			t.Errorf("clean isolated user: %v", err)
		}
	})
	signInAs(t, tab, email, fixturePassword)
	path := "/workspaces/" + workspace.String()
	navigate(t, tab, path+"/files")
	waitVisible(t, tab, "#file-upload")
	eventually(t, tab, `!document.getElementById("file-upload").disabled`, "isolated upload recovery did not finish")
	return path
}

// visibleDownloadSelector finds a visible download link for a file name.
func visibleDownloadExpr(name string) string {
	return fmt.Sprintf(`[...document.querySelectorAll("a")].some((a) => a.getClientRects().length > 0 && new RegExp(%s + "$").test(a.textContent.trim()))`, jsString(regexp.QuoteMeta(name)))
}

// tempFile writes content to a file in a temporary directory and returns its path.
func tempFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestFilesLayouts ports the Files layout, theme and list-display checks from the files
// screenshot tests. Screenshot comparisons are deferred to the baseline recapture.
func TestFilesLayouts(t *testing.T) {
	fixture := newFixture(t)
	for _, c := range []struct {
		name, theme string
		width       int64
	}{
		{"desktop-light", "light", 1280}, {"desktop-dark", "dark", 1280},
		{"mobile-light", "light", 390}, {"mobile-dark", "dark", 390},
	} {
		t.Run(c.name, func(t *testing.T) {
			tab := fixture.newTab(t, c.width, 900, c.theme)
			workspacePath := openFiles(t, tab)
			run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "layout.txt", []byte("layout fixture"))}))
			click(t, tab, `.file-upload-form button[type="submit"]`)
			waitVisible(t, tab, "[data-upload-ack]")
			click(t, tab, "[data-upload-ack]")
			eventually(t, tab, visibleDownloadExpr("layout.txt"), "uploaded layout fixture not listed")
			restore := setAccountTheme(t, tab, c.theme)
			t.Cleanup(restore)
			navigate(t, tab, workspacePath+"/files")
			waitVisible(t, tab, "#file-upload")
			expectTheme(t, tab, c.theme)
			canvas := eval[string](t, tab, `getComputedStyle(document.documentElement).getPropertyValue("--canvas").trim()`)
			want := "#f3f6fa"
			if c.theme == "dark" {
				want = "#111826"
			}
			if canvas != want {
				t.Fatalf("canvas %q, want %q", canvas, want)
			}
			table := eval[string](t, tab, `getComputedStyle(document.querySelector(".list-view-table")).display`)
			cards := eval[string](t, tab, `getComputedStyle(document.querySelector(".list-view-cards")).display`)
			wantTable, wantCards := "block", "none"
			if c.width < 608 {
				wantTable, wantCards = "none", "grid"
			}
			if table != wantTable || cards != wantCards {
				t.Fatalf("list display table=%s cards=%s, want %s and %s", table, cards, wantTable, wantCards)
			}
		})
	}
}

// TestFilesSystemThemeFollowsOSPreference ports the system-theme test.
func TestFilesSystemThemeFollowsOSPreference(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	workspacePath := openFiles(t, tab)
	restore := setAccountTheme(t, tab, "system")
	t.Cleanup(restore)
	navigate(t, tab, workspacePath+"/files")
	expectTheme(t, tab, "system")
	canvas := `getComputedStyle(document.documentElement).getPropertyValue("--canvas").trim()`
	setScheme := func(scheme string) {
		call(t, tab, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{
			{Name: "prefers-color-scheme", Value: scheme}, {Name: "prefers-reduced-motion", Value: "reduce"},
		}})
	}
	setScheme("light")
	eventually(t, tab, fmt.Sprintf("%s === %s", canvas, jsString("#f3f6fa")), "light OS preference did not give the light canvas")
	setScheme("dark")
	eventually(t, tab, fmt.Sprintf("%s === %s", canvas, jsString("#111826")), "dark OS preference did not give the dark canvas")
}

// TestFilesKeyboardAndSpanishLabels ports the keyboard and Spanish labels test. The Spanish
// list-options summary is not ported: the sort and filter disclosure was removed in #533 by design.
func TestFilesKeyboardAndSpanishLabels(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	workspacePath := openFiles(t, tab)
	press(t, tab, "\t")
	expectFocused(t, tab, ".skip-link")
	eval[any](t, tab, `document.getElementById("file-upload").focus()`)
	press(t, tab, "\t")
	expectFocused(t, tab, `.file-upload-form button[type="submit"]`)

	navigate(t, tab, "/language?locale=es&return_to="+urlQuery(workspacePath+"/files"))
	expectAttribute(t, tab, "html", "lang", "es")
	eventually(t, tab, `[...document.querySelectorAll("h1")].some((h) => h.textContent.trim() === "Archivos")`, "Spanish Files heading not shown")
	eventually(t, tab, `[...document.querySelectorAll("label")].some((l) => l.textContent.trim() === "Archivo")`, "Spanish file label not shown")
}

// TestFilesPassAxe ports the Files axe check.
func TestFilesPassAxe(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openFiles(t, tab)
	expectAxeClean(t, tab)
}

func TestFilesLiveSearchPreservesSelectedUpload(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	workspace := fixture.openIsolatedFiles(t, tab)
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "searchable-report.txt", []byte("existing file"))}))
	click(t, tab, `.file-upload-form button[type="submit"]`)
	waitVisible(t, tab, "[data-upload-ack]")
	click(t, tab, "[data-upload-ack]")
	eventuallyWithin(t, tab, visibleDownloadExpr("searchable-report.txt"), "uploaded file was not listed", 15*time.Second)

	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "pending-upload.txt", []byte("pending file"))}))
	eval[any](t, tab, `(() => {
		window.originalFileInput = document.querySelector("#file-upload");
		window.originalResults = document.querySelector("#list-results");
		window.searchFinished = 0;
		document.addEventListener("htmx:finally:request", event => {
			if (event.detail?.ctx?.sourceElement?.matches(".list-search")) window.searchFinished++;
		});
	})()`)

	var requests atomic.Int64
	call(t, tab, network.Enable, network.EnableParams{})
	_ = chromedp.Listen(tab, func(ev any) {
		request, ok := ev.(*network.EventRequestWillBeSent)
		if !ok || !strings.Contains(request.Request.URL, workspace+"/files?") {
			return
		}
		for name, value := range request.Request.Headers {
			if strings.EqualFold(name, "HX-Request") && fmt.Sprint(value) == "true" {
				requests.Add(1)
				return
			}
		}
	})
	fill(t, tab, "#list-search", "searchable")
	eventually(t, tab, `window.searchFinished >= 1 && document.querySelector("#list-results") !== window.originalResults &&
		new URLSearchParams(location.search).get("q") === "searchable" &&
		`+visibleDownloadExpr("searchable-report.txt"), "live search did not update results and URL")
	if !eval[bool](t, tab, `document.querySelector("#file-upload") === window.originalFileInput &&
		document.querySelector("#file-upload").files.length === 1 &&
		document.querySelector("#file-upload").files[0].name === "pending-upload.txt"`) {
		t.Fatal("live search lost the selected upload")
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("live search sent %d htmx requests, want 1", got)
	}
}

// TestFilesUploadProgressRecoversAndRetries verifies progress and safe retry after an unknown response.
func TestFilesUploadProgressRecoversAndRetries(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 1280, 900, "")
	openFiles(t, tab)
	uploadURL := eval[string](t, tab, `(() => {
		const form = document.querySelector("form[data-file-upload]");
		const originalXHR = window.XMLHttpRequest;
		// Capture the uploader's listener so native progress cannot race this synthetic event.
		window.XMLHttpRequest = class extends originalXHR {
			constructor() {
				super();
				const upload = this.upload;
				const addEventListener = upload.addEventListener.bind(upload);
				let reportProgress;
				upload.addEventListener = (type, listener, options) => {
					if (type === "progress") {
						reportProgress = listener;
						return;
					}
					return addEventListener(type, listener, options);
				};
				addEventListener("loadstart", () => {
					reportProgress?.call(upload, new ProgressEvent("progress", { lengthComputable: true, loaded: 512, total: 1024 }));
				});
			}
		};
		return location.origin + form.dataset.operationBase + "/*/operation";
	})()`)

	held := make(chan string, 1)
	release := make(chan struct{})
	failNext := true
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: uploadURL, RequestStage: fetch.RequestStageRequest}}})
	_ = chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		if paused.Request.Method != "PUT" {
			go func(requestID fetch.RequestID) {
				_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
					return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: requestID})
				})
			}(paused.RequestID)
			return
		}
		go func(requestID fetch.RequestID) {
			if failNext {
				failNext = false
				held <- string(requestID)
				<-release
				body := `{"error":"unknown"}`
				_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
					return cdp.Call(ctx, target, fetch.FulfillRequest, fetch.FulfillRequestParams{
						RequestID:       requestID,
						ResponseCode:    503,
						ResponseHeaders: []*fetch.HeaderEntry{{Name: "Content-Type", Value: "application/json"}},
						Body:            []byte(body),
					})
				})
				return
			}
			if _, err := chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: requestID})
			}); err != nil {
				t.Logf("continue request: %v", err)
			}
		}(paused.RequestID)
	})

	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "retry-upload.txt", []byte(strings.Repeat("x", 1024*1024)))}))
	click(t, tab, `.file-upload-form button[type="submit"]`)
	select {
	case <-held:
	case <-time.After(actionWait):
		t.Fatal("upload request was not sent")
	}
	eventually(t, tab, `document.querySelector('.file-upload-form button[type="submit"]').disabled && document.getElementById("file-upload").disabled`, "controls were not disabled while uploading")
	eventually(t, tab, `document.querySelector("[data-upload-progress]").value === 50`, "progress did not reach 50")
	eventually(t, tab, `document.querySelector("[data-upload-status]").textContent.includes("Uploading file… 50%")`, "status did not show 50%")
	close(release)
	eventually(t, tab, `document.querySelector("[data-upload-status]").textContent.includes("outcome unknown")`, "unknown outcome was not shown")
	click(t, tab, "[data-upload-check]")
	eventually(t, tab, `!document.getElementById("file-upload").disabled && !document.querySelector('.file-upload-form button[type="submit"]').disabled`, "controls did not re-enable after checking status")
	eventually(t, tab, `document.querySelector("[data-upload-progress]").hidden`, "progress stayed visible after failure")

	click(t, tab, `.file-upload-form button[type="submit"]`)
	waitVisible(t, tab, "[data-upload-ack]")
	click(t, tab, "[data-upload-ack]")
	eventuallyWithin(t, tab, visibleDownloadExpr("retry-upload.txt"), "retried upload did not list the file", 15*time.Second)
}

func TestFileCopyKeyboardJourney(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	workspace := openFiles(t, tab)
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "copy-journey.txt", []byte("copy contents"))}))
	click(t, tab, `.file-upload-form button[type="submit"]`)
	waitVisible(t, tab, "[data-upload-ack]")
	grantKeyboardActivate(t, tab, "[data-upload-ack]", kb.Enter)
	eventuallyWithin(t, tab, visibleDownloadExpr("copy-journey.txt"), "uploaded source was not listed", 15*time.Second)
	copyPath := eval[string](t, tab, `(() => { const row = [...document.querySelectorAll("tr")].find(x => x.textContent.includes("copy-journey.txt")); return row?.querySelector('a[href$="/copy"]')?.getAttribute("href") || ""; })()`)
	if copyPath == "" {
		t.Fatal("copy action was not available")
	}
	grantKeyboardActivate(t, tab, `li.list-row:has(a[href="`+copyPath+`"]) summary`, kb.Enter)
	grantKeyboardActivate(t, tab, `li.list-row a[href="`+copyPath+`"]`, kb.Enter)
	eventually(t, tab, `document.querySelector('input[name="operationId"]') !== null`, "copy review did not open")
	expectNoOverflow(t, tab, 320)
	expectNoCriticalOrSeriousAxe(t, tab)
	grantKeyboardActivate(t, tab, `button[type="submit"]`, kb.Enter)
	eventually(t, tab, `document.querySelector('[role="status"]')?.textContent.includes("File copied successfully.") && document.querySelector('a[href$="/content"]')?.textContent.includes("copy-journey.txt")`, "copy success did not show the result download")
	grantKeyboardActivate(t, tab, `a[href="`+workspace+`/files"]`, kb.Enter)
	eventually(t, tab, `location.pathname === `+jsString(workspace+`/files`), "copy did not return to the file list")
	eventually(t, tab, `[...document.querySelectorAll("li.list-row")].filter(x => x.textContent.includes("copy-journey.txt")).length === 2`, "copy was not listed separately")
}

func TestFileVersionsKeyboardJourney(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	workspace := openFiles(t, tab)
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "version-journey.txt", []byte("first"))}))
	click(t, tab, `.file-upload-form button[type="submit"]`)
	waitVisible(t, tab, "[data-upload-ack]")
	_ = eval[bool](t, tab, `(() => { sessionStorage.clear(); return true; })()`)
	navigate(t, tab, workspace+"/files")
	waitVisible(t, tab, "[data-upload-ack]")
	eventually(t, tab, `document.querySelector("[data-upload-status]").textContent.includes("Upload complete")`, "completed upload was not recovered")
	grantKeyboardActivate(t, tab, "[data-upload-ack]", kb.Enter)
	eventually(t, tab, `document.querySelector("[data-upload-ack]").hidden`, "upload acknowledgement did not finish navigation")
	eventuallyWithin(t, tab, visibleDownloadExpr("version-journey.txt"), "uploaded source was not listed", 15*time.Second)
	versionPath := eval[string](t, tab, `(() => { const row = [...document.querySelectorAll("tr")].find(x => x.textContent.includes("version-journey.txt")); return row?.querySelector('a[href$="/versions"]')?.getAttribute("href") || ""; })()`)
	if versionPath == "" {
		t.Fatal("version history action was not available")
	}
	grantKeyboardActivate(t, tab, `li.list-row:has(a[href="`+versionPath+`"]) summary`, kb.Enter)
	grantKeyboardActivate(t, tab, `li.list-row a[href="`+versionPath+`"]`, kb.Enter)
	waitVisible(t, tab, "#file-upload")
	expectNoOverflow(t, tab, 320)
	expectNoCriticalOrSeriousAxe(t, tab)
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "replacement.txt", []byte("later"))}))
	grantKeyboardActivate(t, tab, `.file-upload-form button[type="submit"]`, kb.Enter)
	waitVisible(t, tab, "[data-upload-ack]")
	grantKeyboardActivate(t, tab, "[data-upload-ack]", kb.Enter)
	eventuallyWithin(t, tab, `document.body.textContent.includes("Version 2")`, "new retained version was not listed", 15*time.Second)
	eventually(t, tab, `document.body.textContent.includes("Version 1")`, "original version was not retained")
}

func TestFileUploadUnknownOutcomeCanCheckAndCancel(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	workspace := openFiles(t, tab)
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/files/*/operation", RequestStage: fetch.RequestStageRequest}}})
	_ = chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				if paused.Request.Method == "PUT" {
					return cdp.Call(ctx, target, fetch.FailRequest, fetch.FailRequestParams{RequestID: paused.RequestID, ErrorReason: network.ErrorReasonFailed})
				}
				return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: paused.RequestID})
			})
		}()
	})
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "unknown-upload.txt", []byte("hello"))}))
	click(t, tab, `.file-upload-form button[type="submit"]`)
	eventually(t, tab, `document.querySelector("[data-upload-status]").textContent.includes("outcome unknown")`, "unknown upload outcome was not shown")
	call(t, tab, fetch.Disable, cdp.Empty{})
	_ = eval[bool](t, tab, `(() => { sessionStorage.clear(); return true; })()`)
	navigate(t, tab, workspace+"/files")
	waitVisible(t, tab, "[data-upload-check]")
	grantKeyboardActivate(t, tab, "[data-upload-check]", kb.Enter)
	eventually(t, tab, `document.querySelector("[data-upload-status]").textContent.includes("pending")`, "pending upload was not recovered")
	grantKeyboardActivate(t, tab, "[data-upload-cancel]", kb.Enter)
	eventually(t, tab, `document.querySelector("[data-upload-status]").textContent.includes("cleanup")`, "cancellation did not report retained cleanup")
	waitVisible(t, tab, "[data-upload-ack]")
	grantKeyboardActivate(t, tab, "[data-upload-ack]", kb.Enter)
}

func TestNoScriptFileVersionJourney(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	workspace := fixture.openIsolatedFiles(t, tab)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/files")
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "native-version.txt", []byte("first"))}))
	grantKeyboardActivate(t, tab, `.file-upload-form button[type="submit"]`, kb.Enter)
	waitVisible(t, tab, "#file-recovery-heading")
	expectNoOverflow(t, tab, 320)
	grantKeyboardActivate(t, tab, `form[action$="/operation/form/acknowledge"] button`, kb.Enter)
	eventually(t, tab, `document.querySelector("#file-recovery-heading") === null`, "native upload acknowledgement did not finish")
	eventually(t, tab, visibleDownloadExpr("native-version.txt"), "native upload was not listed")
	versionPath := eval[string](t, tab, `(() => { const row = [...document.querySelectorAll("tr")].find(x => x.textContent.includes("native-version.txt")); return row?.querySelector('a[href$="/versions"]')?.getAttribute("href") || ""; })()`)
	if versionPath == "" {
		t.Fatal("native version history action was not available")
	}
	grantKeyboardActivate(t, tab, `li.list-row:has(a[href="`+versionPath+`"]) summary`, kb.Enter)
	grantKeyboardActivate(t, tab, `li.list-row a[href="`+versionPath+`"]`, kb.Enter)
	waitVisible(t, tab, "#file-upload")
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "native-replacement.txt", []byte("later"))}))
	grantKeyboardActivate(t, tab, `.file-upload-form button[type="submit"]`, kb.Enter)
	waitVisible(t, tab, "#file-recovery-heading")
	grantKeyboardActivate(t, tab, `form[action$="/operation/form/acknowledge"] button`, kb.Enter)
	eventually(t, tab, `document.querySelector("#file-recovery-heading") === null`, "native version acknowledgement did not finish")
	navigate(t, tab, versionPath)
	eventually(t, tab, `document.body.textContent.includes("Version 1") && document.body.textContent.includes("Version 2")`, "native version history did not retain both versions")
}

func TestNoScriptLostUploadResponseIsRecoverable(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	workspace := fixture.openIsolatedFiles(t, tab)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/files")
	lost := make(chan struct{}, 1)
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/files", RequestStage: fetch.RequestStageResponse}}})
	_ = chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				if paused.Request.Method == "POST" {
					lost <- struct{}{}
					return cdp.Call(ctx, target, fetch.FailRequest, fetch.FailRequestParams{RequestID: paused.RequestID, ErrorReason: network.ErrorReasonFailed})
				}
				return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: paused.RequestID})
			})
		}()
	})
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "native-lost.txt", []byte("hello"))}))
	click(t, tab, `.file-upload-form button[type="submit"]`)
	select {
	case <-lost:
	case <-time.After(actionWait):
		t.Fatal("upload response was not interrupted")
	}
	call(t, tab, fetch.Disable, cdp.Empty{})
	navigate(t, tab, workspace+"/files")
	waitVisible(t, tab, "#file-recovery-heading")
	eventually(t, tab, `document.body.textContent.includes("Upload complete")`, "lost response did not recover the completed outcome")
	grantKeyboardActivate(t, tab, `form[action$="/operation/form/acknowledge"] button`, kb.Enter)
	eventually(t, tab, `document.querySelector("#file-recovery-heading") === null`, "native acknowledgement did not finish")
	eventually(t, tab, `[...document.querySelectorAll("li.list-row")].filter(x => x.textContent.includes("native-lost.txt")).length === 1`, "lost response created a duplicate")
}

func TestNoScriptOversizedRecoveryOffersSafeNextStep(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	workspace := fixture.openIsolatedFiles(t, tab)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/files")
	path := tempFile(t, "native-oversized.txt", bytes.Repeat([]byte("a"), 34<<20))
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{path}))
	grantKeyboardActivate(t, tab, `.file-upload-form button[type="submit"]`, kb.Enter)
	waitVisible(t, tab, "#file-recovery-heading")
	eventually(t, tab, `document.body.textContent.includes("Temporary data may remain charged until cleanup finishes")`, "native recovery did not explain retained cleanup")
	waitVisible(t, tab, `form[action$="/operation/form/acknowledge"] button`)
	expectNoOverflow(t, tab, 320)
	grantKeyboardActivate(t, tab, `form[action$="/operation/form/acknowledge"] button`, kb.Enter)
	eventually(t, tab, `document.querySelector("#file-recovery-heading") === null`, "native retry acknowledgement did not finish")
}

func TestNoScriptCancelInterruptedUpload(t *testing.T) {
	fixture := newFixture(t)
	tab := fixture.newTab(t, 320, 800, "")
	workspace := fixture.openIsolatedFiles(t, tab)
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/files/*/operation", RequestStage: fetch.RequestStageRequest}}})
	_ = chromedp.Listen(tab, func(ev any) {
		paused, ok := ev.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			_, _ = chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				if paused.Request.Method == "PUT" {
					return cdp.Call(ctx, target, fetch.FailRequest, fetch.FailRequestParams{RequestID: paused.RequestID, ErrorReason: network.ErrorReasonFailed})
				}
				return cdp.Call(ctx, target, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: paused.RequestID})
			})
		}()
	})
	run(t, tab, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "native-cancel.txt", []byte("hello"))}))
	click(t, tab, `.file-upload-form button[type="submit"]`)
	eventually(t, tab, `document.querySelector("[data-upload-status]").textContent.includes("outcome unknown")`, "interrupted upload did not become uncertain")
	call(t, tab, fetch.Disable, cdp.Empty{})
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, tab, workspace+"/files")
	waitVisible(t, tab, `form[action$="/operation/form/cancel"] button`)
	grantKeyboardActivate(t, tab, `form[action$="/operation/form/cancel"] button`, kb.Enter)
	waitVisible(t, tab, `form[action$="/operation/form/acknowledge"] button`)
	eventually(t, tab, `document.body.textContent.includes("cleanup")`, "native cancellation did not explain retained cleanup")
	grantKeyboardActivate(t, tab, `form[action$="/operation/form/acknowledge"] button`, kb.Enter)
	eventually(t, tab, `document.querySelector("#file-recovery-heading") === null`, "native cancellation acknowledgement did not finish")
}

// TestFilesViewerListsAndDownloadsWithoutUploadControls ports the read-only viewer test.
func TestFilesViewerListsAndDownloadsWithoutUploadControls(t *testing.T) {
	fixture := newFixture(t)
	owner := fixture.newTab(t, 1280, 900, "")
	workspacePath := openFiles(t, owner)
	run(t, owner, chromedp.SetUploadFiles("#file-upload", []string{tempFile(t, "viewer-readable.txt", []byte("private file"))}))
	click(t, owner, `.file-upload-form button[type="submit"]`)
	waitVisible(t, owner, "[data-upload-ack]")
	click(t, owner, "[data-upload-ack]")
	eventually(t, owner, visibleDownloadExpr("viewer-readable.txt"), "owner upload not listed")

	viewer := fixture.inviteMember(t, owner, workspacePath, "viewer-417@example.com", "viewer")
	eventually(t, viewer, fmt.Sprintf(`new RegExp(%s + "$").test(location.pathname)`, jsString(regexp.QuoteMeta(workspacePath))), "viewer did not reach workspace")
	navigate(t, viewer, workspacePath+"/files")
	eventually(t, viewer, `document.querySelectorAll(".list-view-table, .list-view-cards").length > 0`, "viewer list not rendered")
	eventually(t, viewer, visibleDownloadExpr("viewer-readable.txt"), "viewer does not list the file")
	expectCount(t, viewer, "form[data-file-upload]", 0)
	expectCount(t, viewer, `input[type="file"]`, 0)

	downloads := t.TempDir()
	call(t, viewer, browser.SetDownloadBehavior, browser.SetDownloadBehaviorParams{Behavior: browser.SetDownloadBehaviorBehaviorAllow, DownloadPath: downloads})
	clickByText(t, viewer, "viewer-readable.txt")
	deadline := time.Now().Add(actionWait)
	for {
		if data, err := os.ReadFile(filepath.Join(downloads, "viewer-readable.txt")); err == nil && string(data) == "private file" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("viewer download did not arrive with the file name")
		}
		time.Sleep(100 * time.Millisecond)
	}
}
