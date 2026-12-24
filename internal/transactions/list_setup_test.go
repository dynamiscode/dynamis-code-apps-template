package transactions

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"modernc.org/sqlite"
)

var countingDriverSeq atomic.Int64

type queryCountingDriver struct {
	inner   *sqlite.Driver
	queries atomic.Int64
}

func (d *queryCountingDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.inner.Open(name)
	if err != nil {
		return nil, err
	}
	return &queryCountingConn{Conn: conn, driver: d}, nil
}

type queryCountingConn struct {
	driver.Conn
	driver *queryCountingDriver
}

func (c *queryCountingConn) Prepare(query string) (driver.Stmt, error) {
	c.driver.queries.Add(1)
	return c.Conn.Prepare(query)
}

func (c *queryCountingConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	c.driver.queries.Add(1)
	if preparer, ok := c.Conn.(driver.ConnPrepareContext); ok {
		return preparer.PrepareContext(ctx, query)
	}
	return c.Conn.Prepare(query)
}

func (c *queryCountingConn) Begin() (driver.Tx, error) {
	return c.Conn.Begin()
}

func (c *queryCountingConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if beginner, ok := c.Conn.(driver.ConnBeginTx); ok {
		return beginner.BeginTx(ctx, opts)
	}
	return nil, driver.ErrSkip
}

func (c *queryCountingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.driver.queries.Add(1)
	if querier, ok := c.Conn.(driver.QueryerContext); ok {
		return querier.QueryContext(ctx, query, args)
	}
	stmt, err := c.Conn.Prepare(query)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	return stmt.(driver.StmtQueryContext).QueryContext(ctx, args)
}

func (c *queryCountingConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.driver.queries.Add(1)
	if execer, ok := c.Conn.(driver.ExecerContext); ok {
		return execer.ExecContext(ctx, query, args)
	}
	stmt, err := c.Conn.Prepare(query)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	return stmt.(driver.StmtExecContext).ExecContext(ctx, args)
}

func countingSQLite(t *testing.T) (*sql.DB, *queryCountingDriver) {
	t.Helper()
	inner := &sqlite.Driver{}
	inner.RegisterConnectionHook(func(conn sqlite.ExecQuerierContext, _ string) error {
		for _, statement := range []string{"PRAGMA foreign_keys = ON", "PRAGMA busy_timeout = 5000"} {
			if _, err := conn.ExecContext(context.Background(), statement, nil); err != nil {
				return fmt.Errorf("configure SQLite connection: %w", err)
			}
		}
		return nil
	})
	counted := &queryCountingDriver{inner: inner}
	name := fmt.Sprintf("counting-sqlite-%d", countingDriverSeq.Add(1))
	sql.Register(name, counted)
	db, err := sql.Open(name, t.TempDir()+"/test.db")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(context.Background(), db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	return db, counted
}

func TestListSetupBatchesContextReads(t *testing.T) {
	ctx := context.Background()
	db, counted := countingSQLite(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "transactions-setup@example.com", Password: "long-enough-password", WorkspaceName: "Transactions",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	category, err := service.ChangeCategory(ctx, actor, owner.WorkspaceID, 0, "Office", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE workspaces SET time_zone = 'UTC', locale = 'es' WHERE id = $1`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}

	counted.queries.Store(0)
	currencies, err := service.Currencies(ctx, actor, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	methods, err := service.ListMethods(ctx, actor, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	filterMethods, err := service.ListFilterMethods(ctx, actor, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	categories, err := service.Categories(ctx, actor, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	today, err := service.Today(ctx, actor, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	updatePlan, updateErr := auth.PlanResourceAccess(ctx, actor, owner.WorkspaceID, "transactions:update")
	if updateErr != nil && !errors.Is(updateErr, identity.ErrForbidden) {
		t.Fatal(updateErr)
	}
	voidPlan, voidErr := auth.PlanResourceAccess(ctx, actor, owner.WorkspaceID, "transactions:void")
	if voidErr != nil && !errors.Is(voidErr, identity.ErrForbidden) {
		t.Fatal(voidErr)
	}
	legacyQueries := counted.queries.Load()

	counted.queries.Store(0)
	setup, err := service.ListSetup(ctx, actor, owner.WorkspaceID, ListSetupRequest{
		Currencies: true, Methods: true, FilterMethods: true, Categories: true,
		UpdatePlan: true, VoidPlan: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	setupQueries := counted.queries.Load()

	if !reflect.DeepEqual(setup.Currencies, currencies) ||
		!reflect.DeepEqual(setup.Methods, methods) ||
		!reflect.DeepEqual(setup.FilterMethods, filterMethods) ||
		!reflect.DeepEqual(setup.Categories, categories) ||
		setup.Today != today || setup.Locale != "es" ||
		setup.HasUpdate != (updateErr == nil) || setup.HasVoid != (voidErr == nil) ||
		!reflect.DeepEqual(setup.UpdatePlan, updatePlan) || !reflect.DeepEqual(setup.VoidPlan, voidPlan) {
		t.Fatalf("setup = %+v", setup)
	}
	if len(setup.Categories) != 1 || setup.Categories[0].ID != category.ID {
		t.Fatalf("categories = %+v", setup.Categories)
	}
	if setupQueries >= legacyQueries {
		t.Fatalf("ListSetup queries = %d, legacy queries = %d; want fewer", setupQueries, legacyQueries)
	}
	t.Logf("ListSetup queries = %d, legacy queries = %d", setupQueries, legacyQueries)
}
