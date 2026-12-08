//go:build browser

package browsertest

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"math"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/chromedp"
)

func TestUXNotesImageLayoutReducedMotion(t *testing.T) {
	for _, image := range []struct {
		name          string
		width, height int
	}{{"landscape", 640, 240}, {"portrait", 240, 640}, {"square", 400, 400}} {
		t.Run(image.name, func(t *testing.T) {
			testUXNotesImageLayoutReducedMotion(t, image.width, image.height)
		})
	}
}

func testUXNotesImageLayoutReducedMotion(t *testing.T, width, height int) {
	fixture := newFixture(t)
	t.Helper()
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}

	tab := fixture.newTab(t, 320, 900, "")
	openClients(t, tab)
	click(t, tab, `a[href$="/clients/new"]`)
	fillByLabel(t, tab, "Display name", fmt.Sprintf("Image layout %d", time.Now().UnixNano()))
	clickByText(t, tab, "Create client")
	eventually(t, tab, `/\/clients\/[^/?]+$/.test(location.pathname)`, "client detail did not open")
	click(t, tab, `[data-notes-editor] summary`)
	waitVisible(t, tab, `[data-notes-rich] .ProseMirror`)
	click(t, tab, `[data-notes-source-mode]`)
	waitVisible(t, tab, `[data-notes-source]`)
	fill(t, tab, `[data-notes-source]`, "![Layout fixture]("+fixture.baseURL+"/ux-image-layout.png)\n\nAfter image")

	held := make(chan struct{}, 1)
	release := make(chan struct{})
	finished := make(chan error, 1)
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	call(t, tab, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*/ux-image-layout.png", RequestStage: fetch.RequestStageRequest}}})
	if err := chromedp.Listen(tab, func(event any) {
		request, ok := event.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			select {
			case held <- struct{}{}:
			default:
			}
			select {
			case <-release:
			case <-tab.Done():
				return
			}
			_, err := chromedp.Run[cdp.Empty](tab, func(ctx context.Context, target *chromedp.Target) (cdp.Empty, error) {
				return cdp.Call(ctx, target, fetch.FulfillRequest, fetch.FulfillRequestParams{
					RequestID: request.RequestID, ResponseCode: 200,
					ResponseHeaders: []*fetch.HeaderEntry{{Name: "Content-Type", Value: "image/png"}},
					Body:            pngData.Bytes(),
				})
			})
			finished <- err
		}()
	}); err != nil {
		t.Fatal(err)
	}
	run(t, tab, chromedp.Click(`[data-notes-form] button[type="submit"]`))
	select {
	case <-held:
	case <-time.After(actionWait):
		t.Fatal("notes image request was not held")
	}
	eventually(t, tab, `(() => {
		const image = document.querySelector('[data-notes-editor] summary img[alt="Layout fixture"]');
		if (!image || image.complete || getComputedStyle(image).objectFit !== 'contain') return false;
		const rect = image.getBoundingClientRect();
		return rect.width > 0 && rect.height > 0;
	})()`, "pending notes image did not receive its reserved layout")

	type geometry struct {
		Image     [4]float64 `json:"image"`
		After     float64    `json:"after"`
		Overflow  bool       `json:"overflow"`
		Reduced   bool       `json:"reduced"`
		Animating bool       `json:"animating"`
		Fit       string     `json:"fit"`
		Position  string     `json:"position"`
	}
	measure := func() geometry {
		return eval[geometry](t, tab, `(() => {
			const root = document.querySelector('[data-notes-editor] summary');
			const image = root.querySelector('img[alt="Layout fixture"]');
			const r = image.getBoundingClientRect();
			const after = Array.from(root.querySelectorAll('p')).find(p => p.textContent.trim() === 'After image');
			return {image: [r.x, r.y, r.width, r.height], after: after.getBoundingClientRect().y,
				overflow: document.documentElement.scrollWidth > innerWidth || r.left < 0 || r.right > innerWidth,
				reduced: matchMedia('(prefers-reduced-motion: reduce)').matches,
				animating: image.getAnimations().some(animation => animation.playState === 'running'),
				fit: getComputedStyle(image).objectFit, position: getComputedStyle(image).objectPosition};
		})()`)
	}
	pending := measure()
	close(release)
	select {
	case err := <-finished:
		if err != nil {
			t.Fatalf("fulfill notes image: %v", err)
		}
	case <-time.After(actionWait):
		t.Fatal("notes image request did not finish")
	}
	eventually(t, tab, fmt.Sprintf(`(() => { const image = document.querySelector('[data-notes-editor] summary img[alt="Layout fixture"]'); return image?.complete && image.naturalWidth === %d && image.naturalHeight === %d; })()`, width, height), "notes image did not load")
	loaded := measure()
	for _, state := range []struct {
		name     string
		geometry geometry
	}{{"pending", pending}, {"loaded", loaded}} {
		if state.geometry.Overflow || !state.geometry.Reduced || state.geometry.Animating {
			t.Errorf("%s image overflow or reduced motion failure: %+v", state.name, state.geometry)
		}
	}
	if loaded.Fit != "contain" || loaded.Position != "50% 50%" {
		t.Errorf("image may be cropped or distorted: fit=%q position=%q", loaded.Fit, loaded.Position)
	}
	if pending.Image[2] <= 0 || pending.Image[3] <= 0 {
		t.Errorf("pending image did not reserve space: %+v", pending)
	}
	if math.Abs(pending.Image[2]*9-pending.Image[3]*16) > 16 {
		t.Errorf("image did not reserve a 16:9 box: %+v", pending)
	}
	for i := range pending.Image {
		if math.Abs(pending.Image[i]-loaded.Image[i]) > 0.5 {
			t.Errorf("image layout shifted after loading: pending=%+v loaded=%+v", pending, loaded)
			break
		}
	}
	if math.Abs(pending.After-loaded.After) > 0.5 {
		t.Errorf("content after image shifted: pending=%v loaded=%v", pending.After, loaded.After)
	}
}
