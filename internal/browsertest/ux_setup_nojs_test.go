//go:build browser

package browsertest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

func TestSetupNoJavaScriptRecoversAndCloses(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	dir := t.TempDir()
	binary := filepath.Join(dir, "server")
	build := exec.Command("go", "build", "-o", binary, "./cmd/server")
	build.Dir = repoRoot
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build server: %v\n%s", err, out)
	}
	port, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	server := exec.Command(binary)
	server.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + dir,
		"DATABASE_DRIVER=sqlite", "SQLITE_PATH=" + filepath.Join(dir, "app.db"),
		"STORAGE_DRIVER=local", "STORAGE_LOCAL_PATH=" + filepath.Join(dir, "files"),
		fmt.Sprintf("HTTP_ADDRESS=127.0.0.1:%d", port), "HTTP_SECURE=false",
	}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Process.Kill(); _ = server.Wait() })
	if err := waitReady(base + "/health/ready"); err != nil {
		t.Fatal(err)
	}

	tab := fixture.newTab(t, 1280, 900, "")
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	run(t, tab, chromedp.Navigate(base+"/setup"))
	waitVisible(t, tab, `form[action="/setup"]`)
	waitVisible(t, tab, "#workspace")
	waitVisible(t, tab, `form[action="/setup"] button[type="submit"]`)
	fill(t, tab, "#email", "nojs-owner@example.com")
	fill(t, tab, "#workspace", "No JavaScript workspace")
	fill(t, tab, "#password", "nojs-password-1234")
	fill(t, tab, "#password-confirmation", "different-password-1234")
	click(t, tab, `form[action="/setup"] button[type="submit"]`)
	eventually(t, tab, `document.querySelector('[role="alert"]')?.textContent.includes('The passwords do not match.')`, "setup did not show validation error")
	if !eval[bool](t, tab, `document.querySelector('#email').value === 'nojs-owner@example.com' && document.querySelector('#workspace').value === 'No JavaScript workspace' && document.querySelector('#password').value === '' && document.querySelector('#password-confirmation').value === ''`) {
		t.Fatal("validation error did not retain non-secret fields and clear passwords")
	}
	fill(t, tab, "#password", "nojs-password-1234")
	fill(t, tab, "#password-confirmation", "nojs-password-1234")
	click(t, tab, `form[action="/setup"] button[type="submit"]`)
	eventually(t, tab, `location.pathname === '/login'`, "setup retry did not reach login")
	waitVisible(t, tab, `form[action="/login"]`)
	if status := responseStatus(t, tab, base+"/setup"); status != 404 {
		t.Fatalf("setup after completion status %d, want 404", status)
	}
}
