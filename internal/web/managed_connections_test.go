package web

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

func TestManagedConnectionReviewShowsEffectiveAndFallback(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	data := managedConnectionsPageData{
		Page: viewmodel.PageData{Catalog: catalog, Locale: "en", CSRF: "csrf"},
		View: workspaceemail.ManagedView{
			TargetName:   "Child",
			Effective:    workspaceemail.ConnectionSummary{Configured: true, Provider: "smtp", SenderAddress: "effective@example.com", ManagerName: "Parent", Locked: true},
			AfterRemoval: workspaceemail.ConnectionSummary{Configured: true, Provider: "resend", SenderAddress: "fallback@example.com"},
			ReviewToken:  "review-token",
		},
		Review: "review_remove", Path: "/connections",
	}
	var body bytes.Buffer
	if err := managedConnectionsPage(data).Render(context.Background(), &body); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Child", "effective@example.com", "Parent", "Locked", "fallback@example.com", `value="review-token"`, `value="remove"`} {
		if !strings.Contains(body.String(), text) {
			t.Errorf("review missing %q", text)
		}
	}
	data.View.AfterRemoval = workspaceemail.ConnectionSummary{}
	body.Reset()
	if err := managedConnectionsPage(data).Render(context.Background(), &body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), "No valid source or fallback connection") || !strings.Contains(body.String(), `value="remove" disabled`) {
		t.Fatalf("missing fallback must block removal: %s", body.String())
	}
}
