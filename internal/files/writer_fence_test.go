package files

import (
	"context"
	"io"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type eofSignalReader struct {
	reader io.Reader
	done   chan struct{}
}

func (r *eofSignalReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if err == io.EOF {
		close(r.done)
	}
	return n, err
}

func TestFencedStreamCannotPublishAfterRestoration(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "writer-fence@example.com", Password: "long-enough-password", WorkspaceName: "Writer fence"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 100, 100, 0, "")
	reader := &eofSignalReader{reader: strings.NewReader("hello"), done: make(chan struct{})}
	result := make(chan error, 1)
	service.finalizationMu.Lock()
	go func() {
		_, err := service.Upload(ctx, actor, owner.WorkspaceID, "pending.txt", reader, identity.AuditContext{})
		result <- err
	}()
	<-reader.done
	var key string
	if err := db.QueryRowContext(ctx, `SELECT object_key FROM files WHERE workspace_id = ?`, owner.WorkspaceID).Scan(&key); err != nil {
		service.finalizationMu.Unlock()
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE files SET status = 'failed' WHERE workspace_id = ? AND status = 'pending'`, owner.WorkspaceID); err != nil {
		service.finalizationMu.Unlock()
		t.Fatal(err)
	}
	service.finalizationMu.Unlock()
	if err := <-result; err == nil {
		t.Fatal("fenced writer published after restoration")
	}
	if _, err := store.Head(ctx, key); err != ErrObjectNotFound {
		t.Fatalf("fenced writer left an object: %v", err)
	}
}
