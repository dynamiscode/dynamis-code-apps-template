package molecules

import (
	"strings"
	"testing"

	"github.com/a-h/templ"
)

func TestListMenusRenderLabelsAndContents(t *testing.T) {
	ctx := templ.WithChildren(t.Context(), templ.Raw(`<p>Filter choices</p>`))
	for _, tc := range []struct {
		name string
		menu templ.Component
		want []string
	}{
		{"add", ListAddMenu("Filters", true, true), []string{` open`, `aria-label="Filters"`, `<span>Filters</span>`}},
		{"filter", ListFilterMenu("Filters", false), []string{`>Filters `}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got strings.Builder
			if err := tc.menu.Render(ctx, &got); err != nil {
				t.Fatal(err)
			}
			for _, want := range append(tc.want, `<p>Filter choices</p>`) {
				if !strings.Contains(got.String(), want) {
					t.Errorf("missing %q in %s", want, got.String())
				}
			}
			if tc.name == "filter" && strings.Contains(got.String(), ` open`) {
				t.Errorf("filter menu unexpectedly open: %s", got.String())
			}
		})
	}
}
