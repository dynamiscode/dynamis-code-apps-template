package web

import (
	"fmt"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
)

func assertListStreamsRows(t *testing.T, render func(viewmodel.PageData) templ.Component) {
	t.Helper()
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	data := viewmodel.PageData{Catalog: catalog, Locale: "en", ListTotal: 1500, HasVisibleClientColumns: true, ListColumns: []viewmodel.ListColumn{{Key: "id", Visible: true}}}
	for i := 0; i < 1500; i++ {
		data.ListRows = append(data.ListRows, viewmodel.ListRow{ID: fmt.Sprintf("member-%04d", i)})
	}
	var output memberStreamWriter
	if err := render(data).Render(t.Context(), &output); err != nil {
		t.Fatal(err)
	}
	if !output.seenThousand || !strings.Contains(output.String(), "member-1499") {
		t.Fatal("rows did not stream through row 1000 and finish")
	}
}
