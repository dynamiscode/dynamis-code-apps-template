package assistant

import (
	"context"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// Deleting a finished conversation removes its run row; SQLite rowid reuse
// must not make the next run collide with the retained budget reservation.
func TestDeletedMaxRunIDIsNotReusedByNextRun(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	convKey, oldRunKey, req := createRunConversation(t, f, "First synthetic message", "run-id-reuse-1")
	completeRun(t, f, req)
	if _, err := f.service.DeleteConversation(ctx, f.owner, f.boot.WorkspaceID, convKey, identity.AuditContext{}); err != nil {
		t.Fatalf("delete conversation: %v", err)
	}
	var storedRuns int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM ai_runs WHERE conversation_id = ?`, convKey).Scan(&storedRuns); err != nil {
		t.Fatal(err)
	}
	if storedRuns != 0 {
		t.Fatalf("runs after deletion = %d, want 0", storedRuns)
	}
	view, err := f.service.SendMessage(ctx, f.owner, f.session, f.boot.WorkspaceID, 0, SendInput{Content: "Second synthetic message", ClientRequestID: "run-id-reuse-2"}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("send after deleting max run: %v", err)
	}
	newRunKey, err := ParseRunID(view.Run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if newRunKey <= oldRunKey {
		t.Fatalf("new run id %d reused deleted run id %d", newRunKey, oldRunKey)
	}
}
