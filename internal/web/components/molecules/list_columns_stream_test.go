package molecules

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
)

type columnStreamWriter struct {
	strings.Builder
	streamed bool
}

func (w *columnStreamWriter) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "column-0099") {
		w.streamed = strings.Contains(w.String(), "column-0000")
	}
	return w.Builder.Write(p)
}

type columnFailWriter struct{ err error }

func (w columnFailWriter) Write([]byte) (int, error) { return 0, w.err }

func TestListColumnsMenuStreamsPanel(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	data := viewmodel.PageData{Catalog: catalog, Locale: "en"}
	for i := 0; i < 200; i++ {
		name := fmt.Sprintf("column-%04d", i)
		data.ListColumns = append(data.ListColumns, viewmodel.ListColumn{Key: name, Label: name, Visible: true})
	}
	var output columnStreamWriter
	if err := ListColumnsMenu(data, "").Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	if !output.streamed || !strings.Contains(output.String(), "column-0199") {
		t.Fatal("columns did not stream through item 100 and finish")
	}
	if !strings.Contains(output.String(), `<noscript><button`) {
		t.Fatal("column visibility has no submit button without JavaScript")
	}
	want := errors.New("write failed")
	if err := ListColumnsMenu(data, "").Render(context.Background(), columnFailWriter{want}); !errors.Is(err, want) {
		t.Fatalf("writer error: got %v, want %v", err, want)
	}
}
