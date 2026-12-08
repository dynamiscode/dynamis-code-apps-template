package molecules

import (
	"strings"
	"testing"

	"github.com/a-h/templ"
	"golang.org/x/net/html"
)

func pendingRender(t *testing.T, component templ.Component) *html.Node {
	t.Helper()
	var out strings.Builder
	if err := component.Render(t.Context(), &out); err != nil {
		t.Fatal(err)
	}
	doc, err := html.Parse(strings.NewReader(out.String()))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func pendingFind(root *html.Node, tag, key, value string) *html.Node {
	if root == nil {
		return nil
	}
	if root.Type == html.ElementNode && root.Data == tag {
		for _, attr := range root.Attr {
			if attr.Key == key && attr.Val == value {
				return root
			}
		}
	}
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if found := pendingFind(child, tag, key, value); found != nil {
			return found
		}
	}
	return nil
}

func pendingAttr(node *html.Node, key string) (string, bool) {
	if node != nil {
		for _, attr := range node.Attr {
			if attr.Key == key {
				return attr.Val, true
			}
		}
	}
	return "", false
}

func pendingRequireAttr(t *testing.T, node *html.Node, key, want string) {
	t.Helper()
	if got, ok := pendingAttr(node, key); !ok || got != want {
		t.Errorf("attribute %s = %q (present %t), want %q", key, got, ok, want)
	}
}

func TestUXPendingCurrencyPickerNativeSearch(t *testing.T) {
	props := CurrencyPickerProps{
		ID: "currency", Label: "Currency", SearchLabel: "Search currencies", Search: " euR ",
		SearchButton: "Search", ActionName: "action", ActionValue: "search", Name: "currency",
		Selected: "USD", EmptyLabel: "Choose", UnavailableLabel: "Unavailable", DisabledLabel: "Disabled",
		Required: true, Options: []CurrencyPickerOption{{Code: "USD", Label: "US dollar"}, {Code: "EUR", Label: "Euro"}, {Code: "BHD", Label: "Dinar", Disabled: true}},
	}
	doc := pendingRender(t, CurrencyPicker(props))
	pendingRequireAttr(t, pendingFind(doc, "label", "for", "currency"), "for", "currency")
	selectNode := pendingFind(doc, "select", "id", "currency")
	pendingRequireAttr(t, selectNode, "name", "currency")
	pendingRequireAttr(t, selectNode, "required", "")
	pendingRequireAttr(t, pendingFind(doc, "input", "id", "currency-search"), "value", " euR ")
	pendingRequireAttr(t, pendingFind(doc, "button", "name", "action"), "formnovalidate", "")
	usd := pendingFind(selectNode, "option", "value", "USD")
	pendingRequireAttr(t, usd, "selected", "")
	if _, hidden := pendingAttr(usd, "hidden"); hidden {
		t.Error("selected currency was hidden by search")
	}
	if _, hidden := pendingAttr(pendingFind(selectNode, "option", "value", "EUR"), "hidden"); hidden {
		t.Error("matching currency was hidden")
	}
	bhd := pendingFind(selectNode, "option", "value", "BHD")
	pendingRequireAttr(t, bhd, "disabled", "")
	pendingRequireAttr(t, bhd, "hidden", "")
}

func TestUXPendingCurrencyPickerUnavailableAndError(t *testing.T) {
	doc := pendingRender(t, CurrencyPicker(CurrencyPickerProps{ID: "currency", Name: "currency", Label: "Currency", Selected: "OLD", Error: "Currency is unavailable", UnavailableLabel: "Unavailable"}))
	selectNode := pendingFind(doc, "select", "id", "currency")
	pendingRequireAttr(t, selectNode, "aria-invalid", "true")
	pendingRequireAttr(t, selectNode, "aria-describedby", "currency-error")
	option := pendingFind(selectNode, "option", "value", "")
	pendingRequireAttr(t, option, "selected", "")
	pendingRequireAttr(t, option, "disabled", "")
	if option == nil || option.FirstChild == nil || !strings.Contains(option.FirstChild.Data, "OLD") {
		t.Error("unavailable selection is not explained")
	}
	if pendingFind(doc, "p", "id", "currency-error") == nil {
		t.Error("error description is missing")
	}
}

func TestUXPendingEditorConflictPreservesNativeDraft(t *testing.T) {
	for _, tc := range []struct {
		name      string
		component templ.Component
		id        string
	}{
		{"inline", InlineEditor(InlineEditorProps{ID: "title", Name: "title", InputLabel: "Title", InputType: "text", Value: "unsaved title", Action: "/save", CancelURL: "/cancel", CSRF: "csrf-value", Version: "3", Field: "title", Error: "Changed elsewhere", RetryLabel: "Retry", Draft: true, FormDraft: true, Conflict: true}), "title"},
		{"notes", NotesEditor(NotesEditorProps{ID: "notes", Name: "notes", Label: "Notes", Value: "unsaved notes", Action: "/save", CancelURL: "/cancel", CSRF: "csrf-value", Version: "3", Field: "notes", Error: "Changed elsewhere", RetryLabel: "Retry", Draft: true, FormDraft: true, Conflict: true}), "notes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := pendingRender(t, tc.component)
			form := pendingFind(doc, "form", "action", "/save")
			pendingRequireAttr(t, form, "method", "post")
			pendingRequireAttr(t, pendingFind(form, "input", "name", "csrf"), "value", "csrf-value")
			pendingRequireAttr(t, pendingFind(form, "input", "name", "version"), "value", "3")
			pendingRequireAttr(t, pendingFind(doc, "label", "for", tc.id), "for", tc.id)
			control := pendingFind(doc, "input", "id", tc.id)
			if control == nil {
				control = pendingFind(doc, "textarea", "id", tc.id)
			}
			pendingRequireAttr(t, control, "aria-invalid", "true")
			pendingRequireAttr(t, control, "aria-describedby", tc.id+"-error")
			pendingRequireAttr(t, pendingFind(doc, "div", "id", tc.id+"-error"), "role", "alert")
			if tc.name == "inline" {
				pendingRequireAttr(t, control, "value", "unsaved title")
			} else if control == nil || control.FirstChild == nil || control.FirstChild.Data != "unsaved notes" {
				t.Error("notes draft was not retained")
			}
			if pendingFind(doc, "a", "href", "/cancel") == nil {
				t.Error("native cancellation link missing")
			}
		})
	}
}

func TestUXPendingAlertsAnnounceOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name, role, message string
		component           templ.Component
	}{
		{"error", "alert", "Could not save", ErrorAlert("Could not save")},
		{"success", "status", "Saved", SuccessAlert("Saved")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := pendingRender(t, tc.component)
			alert := pendingFind(doc, "div", "role", tc.role)
			if alert == nil || alert.FirstChild == nil || !strings.Contains(alert.FirstChild.Data, tc.message) {
				t.Fatalf("%s announcement missing message", tc.role)
			}
			if tc.name == "error" {
				pendingRequireAttr(t, alert, "tabindex", "-1")
			}
		})
	}
}
