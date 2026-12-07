package database

import (
	"context"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestSQLiteConnectionReplacementPreservesConfiguration(t *testing.T) {
	t.Parallel()

	db, err := Open(context.Background(), config.Database{
		Driver:     config.SQLite,
		SQLitePath: filepath.Join(t.TempDir(), "app.db"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	for _, statement := range []string{
		"CREATE TABLE parents (id INTEGER PRIMARY KEY)",
		"CREATE TABLE children (id INTEGER PRIMARY KEY, parent_id INTEGER REFERENCES parents(id) ON DELETE CASCADE)",
		"INSERT INTO parents (id) VALUES (1)",
		"INSERT INTO children (id, parent_id) VALUES (1, 1)",
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	closed := db.Stats().MaxIdleClosed
	db.SetMaxIdleConns(0)
	if db.Stats().MaxIdleClosed <= closed {
		t.Fatal("expected the idle connection to be closed")
	}
	db.SetMaxIdleConns(1)

	var timeout int
	if err := db.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil {
		t.Fatal(err)
	}
	if timeout != 5000 {
		t.Fatalf("busy_timeout = %d, want 5000", timeout)
	}
	if _, err := db.Exec("DELETE FROM parents WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	var children int
	if err := db.QueryRow("SELECT COUNT(*) FROM children").Scan(&children); err != nil {
		t.Fatal(err)
	}
	if children != 0 {
		t.Fatalf("children after parent deletion = %d, want 0", children)
	}
}
