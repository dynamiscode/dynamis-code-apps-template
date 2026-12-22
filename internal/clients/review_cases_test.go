package clients

import (
	"bytes"
	"errors"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/portability"
)

func TestReviewCasesSQLite(t *testing.T)   { exerciseReviewCases(t, newFixture(t)) }
func TestReviewCasesPostgres(t *testing.T) { exerciseReviewCases(t, newPostgresFixture(t)) }

func TestReviewQueueRequiresCaseAndClientAccess(t *testing.T) {
	f := newFixture(t)
	ctx, workspace := f.ctx, f.workspaceID
	var readerID identity.UserID
	if err := f.db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ('review-queue@example.com', '2030-01-01T00:00:00Z') RETURNING id`).Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	grants := `[{"Permission":"resources:read"},{"Permission":"clients:read","Conditions":["created_by_current_member"]},{"Permission":"review_cases:read","Conditions":["assigned_to_current_member"]}]`
	if _, err := f.db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'review-queue', 1, 'Review queue', '[]', ?)`, workspace, grants); err != nil {
		t.Fatal(err)
	}
	if err := f.auth.AddMember(ctx, f.owner, readerID, identity.Member, identity.AuditContext{}, "review-queue"); err != nil {
		t.Fatal(err)
	}
	reader := principalFor(t, f.auth, readerID, workspace, identity.ResourcesRead)
	visibleClient, err := f.service.Create(ctx, f.owner, workspace, Input{DisplayName: "Visible"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	hiddenClient, err := f.service.Create(ctx, f.owner, workspace, Input{DisplayName: "Hidden"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(ctx, `UPDATE clients SET created_by_user_id = ? WHERE workspace_id = ? AND id = ?`, readerID, workspace, visibleClient.ID); err != nil {
		t.Fatal(err)
	}
	create := func(client ClientID, assignee identity.UserID, key string) ReviewCase {
		t.Helper()
		item, err := f.service.CreateReviewCase(ctx, f.owner, workspace, ReviewCaseInput{ClientID: client, AssigneeID: assignee, Reason: key, NextAction: "Review", RequestKey: key}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return item
	}
	visible := create(visibleClient.ID, readerID, "visible")
	hidden := create(hiddenClient.ID, f.owner.UserID, "hidden client")
	if _, err := f.db.ExecContext(ctx, `UPDATE review_cases SET assignee_id = ? WHERE workspace_id = ? AND id = ?`, readerID, workspace, hidden.ID); err != nil {
		t.Fatal(err)
	}
	create(visibleClient.ID, f.owner.UserID, "hidden case")
	items, err := f.service.ListReviewCases(ctx, reader, workspace, 0, 0, false, 1, 1)
	if err != nil || len(items) != 1 || items[0].ID != visible.ID {
		t.Fatalf("authorized queue: %+v, %v", items, err)
	}
	items, err = f.service.ListReviewCases(ctx, reader, workspace, 0, 0, false, 1, 2)
	if err != nil || len(items) != 0 {
		t.Fatalf("hidden cases affect pagination: %+v, %v", items, err)
	}
}

func exerciseReviewCases(t *testing.T, f fixture) {
	t.Helper()
	ctx, workspace, audit := f.ctx, f.workspaceID, identity.AuditContext{}
	client, err := f.service.Create(ctx, f.owner, workspace, Input{DisplayName: "Case client"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	source, err := f.service.AddTimelineEntry(ctx, f.owner, workspace, client.ID, TimelineInput{Type: "note", Text: "Question"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	input := ReviewCaseInput{ClientID: client.ID, AssigneeID: f.owner.UserID, SourceID: &source.ID, Reason: "Question needs review", NextAction: "Call client", RequestKey: "first"}
	first, err := f.service.CreateReviewCase(ctx, f.owner, workspace, input, audit)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := f.service.CreateReviewCase(ctx, f.owner, workspace, input, audit)
	if err != nil || retry.ID != first.ID {
		t.Fatalf("create retry = %+v, %v", retry, err)
	}
	input.Reason = "Other question"
	if _, err = f.service.CreateReviewCase(ctx, f.owner, workspace, input, audit); !errors.Is(err, ErrReviewCaseConflict) {
		t.Fatalf("mismatched retry: %v", err)
	}
	input.RequestKey = "second"
	second, err := f.service.CreateReviewCase(ctx, f.owner, workspace, input, audit)
	if err != nil || second.ID == first.ID {
		t.Fatalf("distinct case = %+v, %v", second, err)
	}
	if _, err = f.service.ResolveReviewCase(ctx, f.owner, workspace, first.ID, "close", " ", audit); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty resolution: %v", err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = f.service.ResolveReviewCase(ctx, f.owner, workspace, first.ID, "close", "Answered", audit)
		}(i)
	}
	wg.Wait()
	if errs[0] != nil && errs[1] != nil {
		t.Fatalf("both concurrent closes failed: %v", errs)
	}
	value, err := f.service.GetReviewCase(ctx, f.owner, workspace, first.ID)
	if err != nil || value.Resolution != "Answered" || value.ResolvedAt == "" {
		t.Fatalf("resolved case = %+v, %v", value, err)
	}
	if _, err = f.service.ResolveReviewCase(ctx, f.owner, workspace, first.ID, "close", "Different", audit); !errors.Is(err, ErrReviewCaseConflict) {
		t.Fatalf("changed resolution retry: %v", err)
	}
	open, err := f.service.ListReviewCases(ctx, f.owner, workspace, client.ID, 0, false, 20, 1)
	if err != nil || len(open) != 1 || open[0].ID != second.ID {
		t.Fatalf("open cases = %+v, %v", open, err)
	}
	closed, err := f.service.ListReviewCases(ctx, f.owner, workspace, client.ID, 0, true, 20, 1)
	if err != nil || len(closed) != 1 || closed[0].ID != first.ID {
		t.Fatalf("resolved cases = %+v, %v", closed, err)
	}
	var count int
	if err := f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM review_case_resolutions WHERE case_id = $1`, first.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("resolution count = %d, %v", count, err)
	}
	if _, err := f.db.ExecContext(ctx, `INSERT INTO client_email_verification_history (workspace_id, client_id, email, method, created_at) VALUES ($1, $2, 'verified@example.com', 'attestation', '2026-01-01T00:00:00.000000000Z')`, workspace, client.ID); err != nil {
		t.Fatal(err)
	}
	exporter := portability.NewService(f.db, f.service.driver, f.auth, 1000, 4<<20, f.service)
	exporter.AddSource(f.service)
	exporter.AddSource(ReviewCasesExportSource{f.service})
	exported, err := exporter.Export(ctx, f.owner, workspace, audit)
	if err != nil || !bytes.Contains(exported, []byte(first.ID.String())) || !bytes.Contains(exported, []byte(source.ID.String())) || !bytes.Contains(exported, []byte("Answered")) || !bytes.Contains(exported, []byte("verified@example.com")) || bytes.Contains(exported, []byte(`"requestKey"`)) {
		t.Fatalf("case export missing records or exposed request identity: %v", err)
	}
	var stages int
	if err := f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM engagement_stages WHERE workspace_id = $1`, workspace).Scan(&stages); err != nil {
		t.Fatal(err)
	}
	bound := exportRecordCount(t, f.db, f.service.driver, workspace) + stages + 6
	exact := portability.NewService(f.db, f.service.driver, f.auth, bound, 4<<20, f.service)
	exact.AddSource(f.service)
	exact.AddSource(ReviewCasesExportSource{f.service})
	if _, err := exact.Export(ctx, f.owner, workspace, audit); err != nil {
		t.Fatalf("exact record limit: %v", err)
	}
	bound = exportRecordCount(t, f.db, f.service.driver, workspace) + stages + 6
	limited := portability.NewService(f.db, f.service.driver, f.auth, bound-1, 4<<20, f.service)
	limited.AddSource(f.service)
	limited.AddSource(ReviewCasesExportSource{f.service})
	if result, err := limited.Export(ctx, f.owner, workspace, audit); !errors.Is(err, portability.ErrLimit) || len(result) != 0 {
		t.Fatalf("bounded export returned %d bytes: %v", len(result), err)
	}
	byteLimited := portability.NewService(f.db, f.service.driver, f.auth, 1000, 1, f.service)
	byteLimited.AddSource(f.service)
	byteLimited.AddSource(ReviewCasesExportSource{f.service})
	if result, err := byteLimited.Export(ctx, f.owner, workspace, audit); !errors.Is(err, portability.ErrLimit) || len(result) != 0 {
		t.Fatalf("byte-limited export returned %d bytes: %v", len(result), err)
	}
	if _, err := f.service.ResolveReviewCase(ctx, forgedPrincipal(f.viewer), workspace, second.ID, "forbidden", "No", audit); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("viewer resolve = %v", err)
	}
	other, err := f.auth.CreateWorkspace(ctx, f.owner, identity.WorkspaceCreateInput{Name: "Other"}, audit)
	if err != nil {
		t.Fatal(err)
	}
	otherOwner := principalFor(t, f.auth, f.owner.UserID, other, identity.ResourcesRead)
	if _, err := f.service.GetReviewCase(ctx, otherOwner, other, first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-workspace case = %v", err)
	}

	var competing sync.WaitGroup
	outcomes := make([]error, 2)
	for i := range outcomes {
		competing.Add(1)
		go func(i int) {
			defer competing.Done()
			key, note := "compete-a", "First outcome"
			if i == 1 {
				key, note = "compete-b", "Second outcome"
			}
			_, outcomes[i] = f.service.ResolveReviewCase(ctx, f.owner, workspace, second.ID, key, note, audit)
		}(i)
	}
	competing.Wait()
	if (outcomes[0] == nil) == (outcomes[1] == nil) {
		t.Fatalf("competing close outcomes = %v", outcomes)
	}
	for _, err := range outcomes {
		if err != nil && !errors.Is(err, ErrReviewCaseConflict) {
			t.Fatalf("competing close error = %v", err)
		}
	}
	if err := f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM review_case_resolutions WHERE case_id = $1`, second.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("competing resolution count = %d, %v", count, err)
	}
}
