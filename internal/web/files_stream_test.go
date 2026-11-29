package web

import (
	"strings"
	"testing"

	"github.com/a-h/templ"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
)

func TestFileListStreamsRows(t *testing.T) {
	assertListStreamsRows(t, func(data viewmodel.PageData) templ.Component { return fileListView(data, false) })
}

func TestFileListRendersResultsAndFragmentControls(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []bool{false, true} {
		for _, rows := range []bool{false, true} {
			data := viewmodel.PageData{Catalog: catalog, Locale: "en", ListFragment: fragment, HasVisibleClientColumns: true, ListColumns: []viewmodel.ListColumn{{Key: "id", Visible: true}}}
			if rows {
				data.ListRows = []viewmodel.ListRow{{ID: "row-1"}}
				data.ListTotal = 1
			}
			var out strings.Builder
			if err := fileListView(data, true).Render(t.Context(), &out); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), `id="list-results"`) || strings.Contains(out.String(), "/row-1/content") != rows {
				t.Errorf("fragment=%v rows=%v: incorrect results: %s", fragment, rows, out.String())
			}
			if strings.Contains(out.String(), `id="list-filter-add" hx-swap-oob="true"`) != fragment {
				t.Errorf("fragment=%v rows=%v: incorrect filter refresh: %s", fragment, rows, out.String())
			}
		}
	}
}
