package molecules

import (
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
)

func TestListPageSizeRendersMenu(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	sizes := []int{10, 20, 0}
	const limit = 20
	for _, live := range []bool{false, true} {
		data := viewmodel.PageData{Catalog: catalog, Locale: "en", CurrentPath: "/clients", ListLive: live}
		var got strings.Builder
		if err := ListPageSize(data, limit, sizes).Render(t.Context(), &got); err != nil {
			t.Fatal(err)
		}
		for _, expected := range []string{
			`aria-label="Rows per page: 20"`,
			`href="/clients?limit=10"`,
			`href="/clients?limit=20"`,
			`href="/clients?limit=0"`,
			`aria-current="true"`,
			`>All</a>`,
		} {
			if !strings.Contains(got.String(), expected) {
				t.Errorf("live=%t menu missing %q: %s", live, expected, got.String())
			}
		}
		for _, attr := range []string{`hx-get="/clients?limit=10&amp;part=results"`, `hx-target="#list-results"`, `hx-swap="outerHTML"`, `hx-push-url="true"`, `hx-sync="this:replace"`} {
			if strings.Contains(got.String(), attr) != live {
				t.Errorf("live=%t: %s in %s", live, attr, got.String())
			}
		}
	}
}
