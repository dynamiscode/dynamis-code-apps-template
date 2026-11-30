package catalog

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestCatalogAuthorizationAndIsolation(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "A"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth, nil)
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'catalog-reader', 1, 'Catalog reader', '[]', '[{"Permission":"catalog_entries:read"},{"Permission":"prices:read"},{"Permission":"currencies:read"}]')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	for _, role := range []identity.Role{identity.Owner, identity.Admin, identity.Member, identity.Viewer} {
		t.Run(string(role), func(t *testing.T) {
			user := owner.UserID
			if role != identity.Owner {
				invitationRole := role
				var roleIDs []identity.WorkspaceRoleID
				if role == identity.Member || role == identity.Viewer {
					invitationRole = identity.Member
					roleIDs = []identity.WorkspaceRoleID{"catalog-reader"}
				}
				if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES (?, '2026-01-01T00:00:00Z') RETURNING id`, string(role)+"@example.com").Scan(&user); err != nil {
					t.Fatal(err)
				}
				if err := auth.AddMember(ctx, actor, user, invitationRole, identity.AuditContext{}, roleIDs...); err != nil {
					t.Fatal(err)
				}
			}
			principal, err := auth.Authorize(ctx, user, owner.WorkspaceID, "catalog_entries:read")
			if err != nil {
				t.Fatal(err)
			}
			entry, err := service.Create(ctx, actor, owner.WorkspaceID, "Seed", nil, testPrices())
			if err != nil {
				t.Fatal(err)
			}
			row, err := service.AddPrice(ctx, actor, owner.WorkspaceID, entry.ID.String(), PriceOption{Mode: "manual", Currency: "USD", Variant: "Visit"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := service.List(ctx, principal, owner.WorkspaceID, false); err != nil {
				t.Fatal(err)
			}
			if _, err := currency.NewService(db, auth).ListCurrencies(ctx, principal, owner.WorkspaceID); err != nil {
				t.Fatal(err)
			}
			before, err := service.List(ctx, actor, owner.WorkspaceID, true)
			if err != nil {
				t.Fatal(err)
			}
			currencies, err := currency.NewService(db, auth).ListCurrencies(ctx, actor, owner.WorkspaceID)
			if err != nil {
				t.Fatal(err)
			}
			writable := role == identity.Owner || role == identity.Admin
			check := func(name string, err error) {
				t.Helper()
				if writable && err != nil || !writable && !errors.Is(err, identity.ErrForbidden) {
					t.Fatalf("%s: %v", name, err)
				}
				if !writable {
					after, err := service.List(ctx, actor, owner.WorkspaceID, true)
					if err != nil || !reflect.DeepEqual(after, before) {
						t.Fatalf("%s changed catalog: %+v, %v", name, after, err)
					}
					afterCurrencies, err := currency.NewService(db, auth).ListCurrencies(ctx, actor, owner.WorkspaceID)
					if err != nil || !reflect.DeepEqual(afterCurrencies, currencies) {
						t.Fatalf("%s changed currencies: %+v, %v", name, afterCurrencies, err)
					}
				}
			}
			requestedCurrencies := []currency.Currency{{Code: "USD", Decimals: 2, Default: true}}
			if !writable {
				requestedCurrencies = append(requestedCurrencies, currency.Currency{Code: "EUR", Decimals: 2})
			}
			check("configure currencies", currency.NewService(db, auth).SetCurrencies(ctx, principal, owner.WorkspaceID, requestedCurrencies))
			_, err = service.Create(ctx, principal, owner.WorkspaceID, "New", nil, testPrices())
			check("create", err)
			check("edit", service.Update(ctx, principal, owner.WorkspaceID, entry.ID, "Edited", nil, entry.Revision))
			_, err = service.AddPrice(ctx, principal, owner.WorkspaceID, entry.ID.String(), PriceOption{Mode: "manual", Currency: "USD", Variant: "Other"})
			check("add price", err)
			check("edit price", service.UpdatePrice(ctx, principal, owner.WorkspaceID, entry.ID, row.ID, PriceOption{Mode: "manual", Currency: "USD", Variant: "Edited"}))
			check("delete price", service.DeletePrice(ctx, principal, owner.WorkspaceID, entry.ID, row.ID))
			check("archive", service.SetArchived(ctx, principal, owner.WorkspaceID, entry.ID, true))
			check("unarchive", service.SetArchived(ctx, principal, owner.WorkspaceID, entry.ID, false))
			check("delete", service.Delete(ctx, principal, owner.WorkspaceID, entry.ID))
		})
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "B"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := service.Create(ctx, actor, owner.WorkspaceID, "Private", nil, testPrices())
	if err != nil {
		t.Fatal(err)
	}
	row, err := service.AddPrice(ctx, actor, owner.WorkspaceID, entry.ID.String(), PriceOption{Mode: "manual", Currency: "USD", Variant: "Private"})
	if err != nil {
		t.Fatal(err)
	}
	local, err := service.Create(ctx, otherActor, other, "Local", nil, testPrices())
	if err != nil {
		t.Fatal(err)
	}
	list, err := service.List(ctx, otherActor, other, true)
	if err != nil || len(list) != 1 || list[0].Name != "Local" {
		t.Fatalf("foreign list: %v %v", list, err)
	}
	for name, call := range map[string]func() error{
		"entry edit":    func() error { return service.Update(ctx, otherActor, other, entry.ID, "stolen", nil, entry.Revision) },
		"entry archive": func() error { return service.SetArchived(ctx, otherActor, other, entry.ID, true) },
		"entry delete":  func() error { return service.Delete(ctx, otherActor, other, entry.ID) },
		"price add": func() error {
			_, err := service.AddPrice(ctx, otherActor, other, entry.ID.String(), PriceOption{Mode: "manual", Currency: "USD", Variant: "x"})
			return err
		},
		"price edit": func() error {
			return service.UpdatePrice(ctx, otherActor, other, entry.ID, row.ID, PriceOption{Mode: "manual", Currency: "USD", Variant: "x"})
		},
		"price delete":                 func() error { return service.DeletePrice(ctx, otherActor, other, entry.ID, row.ID) },
		"foreign price on local entry": func() error { return service.DeletePrice(ctx, otherActor, other, local.ID, row.ID) },
	} {
		if err := call(); !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
	list, err = service.List(ctx, actor, owner.WorkspaceID, true)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range list {
		if e.ID == entry.ID {
			found = e.Name == "Private" && !e.Archived && len(e.Prices) == 2 && e.Prices[1].ID == row.ID && e.Prices[1].Variant == "Private"
		}
	}
	if !found {
		t.Fatal("foreign mutations changed entry or row")
	}
}
