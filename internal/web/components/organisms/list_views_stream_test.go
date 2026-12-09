package organisms

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
)

type viewStreamWriter struct {
	strings.Builder
	streamed bool
}

func (w *viewStreamWriter) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "view-0999") {
		w.streamed = strings.Contains(w.String(), "view-0000")
	}
	return w.Builder.Write(p)
}

type viewFailWriter struct{ err error }

func (w viewFailWriter) Write([]byte) (int, error) { return 0, w.err }

func TestListViewSwitcherStreamsPanel(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	data := viewmodel.PageData{Catalog: catalog, Locale: "en"}
	for i := 0; i < 1500; i++ {
		data.ListViews = append(data.ListViews, viewmodel.ListViewOption{ID: int64(i + 1), Name: fmt.Sprintf("view-%04d", i)})
	}
	var output viewStreamWriter
	if err := ListViewSwitcher(data, false).Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	if !output.streamed || !strings.Contains(output.String(), "view-1499") {
		t.Fatal("views did not stream through item 1000 and finish")
	}
	want := errors.New("write failed")
	if err := ListViewSwitcher(data, false).Render(context.Background(), viewFailWriter{want}); !errors.Is(err, want) {
		t.Fatalf("writer error: got %v, want %v", err, want)
	}
}
