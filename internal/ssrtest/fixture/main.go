// Command fixture seeds browser regression data in an isolated SQLite database.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: fixture DATABASE OPERATION [ARGS...]")
		os.Exit(2)
	}
	// The fixture may seed while the app connection is active. Acquire write locks up front so busy_timeout waits instead of failing a read-to-write upgrade.
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: os.Args[1] + "?_txlock=immediate", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		fail(err)
	}
	defer db.Close()
	var workspace int64
	if err := db.QueryRow(`SELECT wm.workspace_id FROM workspace_members wm JOIN users u ON u.id=wm.user_id WHERE u.email=?`, "playwright@example.com").Scan(&workspace); err != nil {
		fail(err)
	}
	now := time.Now().UTC()
	if os.Args[2] == "workspace" && len(os.Args) == 3 {
		fmt.Println(workspace)
		return
	}
	if os.Args[2] == "remaining" && len(os.Args) == 3 {
		ctx := context.Background()
		stamp := now.Format(time.RFC3339Nano)
		var client, manager, owner, member, disposable int64
		if err := db.QueryRow(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Ada Seed', 1, ?, ?) RETURNING id`, workspace, stamp, stamp).Scan(&client); err != nil {
			fail(err)
		}
		if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Deletion Manager', ?) RETURNING id`, stamp).Scan(&manager); err != nil {
			fail(err)
		}
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, workspace, manager, stamp); err != nil {
			fail(err)
		}
		if err := db.QueryRow(`SELECT id FROM users WHERE email = ?`, "playwright@example.com").Scan(&owner); err != nil {
			fail(err)
		}
		if err := db.QueryRow(`SELECT id FROM users WHERE email = ?`, "playwright-member@example.com").Scan(&member); err != nil {
			fail(err)
		}
		service, err := identity.NewService(db, config.SQLite)
		if err != nil {
			fail(err)
		}
		actor, err := service.Authorize(ctx, identity.UserID(owner), identity.WorkspaceID(workspace), identity.WorkspaceUpdate)
		if err != nil {
			fail(err)
		}
		actor.AuthMethod = "local"
		if _, err := db.Exec(`INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'First', 'open', 1)`, workspace); err != nil {
			fail(err)
		}
		if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Disposable Delete', ?) RETURNING id`, stamp).Scan(&disposable); err != nil {
			fail(err)
		}
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, disposable, manager, stamp); err != nil {
			fail(err)
		}
		if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, disposable, owner, stamp); err != nil {
			fail(err)
		}
		intakeService := intake.NewService(db, config.SQLite, service)
		intakeService.ConfigureEncryption(secretbox.New(map[int][]byte{1: make([]byte, 32)}, 1))
		token, err := intakeService.Create(ctx, actor, identity.WorkspaceID(workspace), "We use your details to reply.", identity.AuditContext{})
		if err != nil {
			fail(err)
		}
		if _, err := db.Exec(`DELETE FROM workspace_role_assignments WHERE member_id = (SELECT id FROM users WHERE email = ?)`, "playwright-member@example.com"); err != nil {
			fail(err)
		}
		if _, err := db.Exec(`DELETE FROM workspace_members WHERE user_id = (SELECT id FROM users WHERE email = ?)`, "playwright-member@example.com"); err != nil {
			fail(err)
		}
		if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"client": client, "manager": manager, "owner": owner, "member": member, "disposable": disposable, "intake": token}); err != nil {
			fail(err)
		}
		return
	}
	if os.Args[2] == "offering" && len(os.Args) == 3 {
		ctx := context.Background()
		auth, err := identity.NewService(db, config.SQLite)
		if err != nil {
			fail(err)
		}
		var owner identity.UserID
		if err := db.QueryRow(`SELECT id FROM users WHERE email = ?`, "playwright@example.com").Scan(&owner); err != nil {
			fail(err)
		}
		actor, err := auth.Authorize(ctx, owner, identity.WorkspaceID(workspace), identity.WorkspaceUpdate)
		if err != nil {
			fail(err)
		}
		actor.AuthMethod = "local"
		if _, err := db.Exec(`INSERT INTO engagement_stages (workspace_id, name, kind, position) VALUES (?, 'Open', 'open', 1)`, workspace); err != nil {
			fail(err)
		}
		intakeService := intake.NewService(db, config.SQLite, auth)
		intakeService.ConfigureEncryption(secretbox.New(map[int][]byte{config.GeneralKeyVersion: make([]byte, 32)}, config.GeneralKeyVersion))
		intakeService.ConfigureCatalog()
		const consent = "We use your details to reply to this request."
		token, err := intakeService.Create(ctx, actor, identity.WorkspaceID(workspace), consent, identity.AuditContext{})
		if err != nil {
			fail(err)
		}
		catalogService := catalog.NewService(db, auth, nil)
		fixedAmount := "125.00"
		fixed, err := catalogService.Create(ctx, actor, identity.WorkspaceID(workspace), "Initial Consultation", nil, []catalog.PriceOption{{Mode: "fixed", Amount: &fixedAmount, Currency: "USD", Variant: "Standard", Eligibility: "New clients"}})
		if err != nil {
			fail(err)
		}
		if err := intakeService.SetOfferingPublished(ctx, actor, identity.WorkspaceID(workspace), int64(fixed.ID), int64(fixed.Prices[0].ID), true, identity.AuditContext{}); err != nil {
			fail(err)
		}
		manual, err := catalogService.Create(ctx, actor, identity.WorkspaceID(workspace), "Custom Program", nil, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Flexible", Eligibility: "Assessment required"}})
		if err != nil {
			fail(err)
		}
		if err := intakeService.SetOfferingPublished(ctx, actor, identity.WorkspaceID(workspace), int64(manual.ID), int64(manual.Prices[0].ID), true, identity.AuditContext{}); err != nil {
			fail(err)
		}
		archivedAmount := "40.00"
		archived, err := catalogService.Create(ctx, actor, identity.WorkspaceID(workspace), "Archived Session", nil, []catalog.PriceOption{{Mode: "fixed", Amount: &archivedAmount, Currency: "USD", Variant: "Standard"}})
		if err != nil {
			fail(err)
		}
		if err := catalogService.SetArchived(ctx, actor, identity.WorkspaceID(workspace), archived.ID, true); err != nil {
			fail(err)
		}
		draft, err := catalogService.Create(ctx, actor, identity.WorkspaceID(workspace), "Draft Offering", nil, []catalog.PriceOption{{Mode: "manual", Currency: "USD", Variant: "Standard"}})
		if err != nil {
			fail(err)
		}
		if err := json.NewEncoder(os.Stdout).Encode(map[string]any{
			"workspace": workspace, "intake": token, "consent": consent,
			"fixedEntry": int64(fixed.ID), "fixedPrice": int64(fixed.Prices[0].ID),
			"manualEntry": int64(manual.ID), "manualPrice": int64(manual.Prices[0].ID),
			"archivedEntry": int64(archived.ID), "archivedPrice": int64(archived.Prices[0].ID),
			"draftEntry": int64(draft.ID), "draftPrice": int64(draft.Prices[0].ID),
		}); err != nil {
			fail(err)
		}
		return
	}
	if os.Args[2] == "mfa" && len(os.Args) == 3 {
		if _, err := db.Exec(`UPDATE sessions SET auth_level = 2 WHERE user_id = (SELECT id FROM users WHERE email = ?)`, "playwright@example.com"); err != nil {
			fail(err)
		}
		return
	}
	if os.Args[2] == "member" && len(os.Args) == 3 {
		stamp := now.Format(time.RFC3339Nano)
		var user int64
		if err := db.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at) SELECT ?, password_hash, email_verified_at, ? FROM users WHERE email = ? RETURNING id`, "playwright-member@example.com", stamp, "playwright@example.com").Scan(&user); err != nil {
			fail(err)
		}
		if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'member', ?)`, workspace, user, stamp); err != nil {
			fail(err)
		}
		if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'browser-member', 1, 'Browser member', '[]', '[{"Permission":"workspace:read"}]')`, workspace); err != nil {
			fail(err)
		}
		if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, 'browser-member' FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspace, user); err != nil {
			fail(err)
		}
		return
	}
	if (os.Args[2] == "proof" && len(os.Args) == 5) || (os.Args[2] == "draft" && len(os.Args) == 3) {
		ctx := context.Background()
		auth, err := identity.NewService(db, config.SQLite)
		if err != nil {
			fail(err)
		}
		var owner identity.UserID
		if err := db.QueryRow(`SELECT id FROM users WHERE email = ?`, "playwright@example.com").Scan(&owner); err != nil {
			fail(err)
		}
		actor, err := auth.Authorize(ctx, owner, identity.WorkspaceID(workspace), identity.InvitationsManage)
		if err != nil {
			fail(err)
		}
		if os.Args[2] == "draft" {
			if _, err := db.Exec(`UPDATE workspace_members SET role = 'admin' WHERE workspace_id = ? AND user_id = (SELECT id FROM users WHERE email = ?)`, workspace, "playwright-member@example.com"); err != nil {
				fail(err)
			}
			if _, err := db.Exec(`INSERT INTO workspace_creation_allowances (user_id, workspace_limit) VALUES (?, 2) ON CONFLICT(user_id) DO UPDATE SET workspace_limit = 2`, owner); err != nil {
				fail(err)
			}
			actor.AuthMethod = "session"
			second, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Draft isolation", Locale: "en"}, identity.AuditContext{})
			if err != nil {
				fail(err)
			}
			fmt.Println(int64(second))
			return
		}
		if os.Args[3] == "managed" {
			invite, err := auth.CreateManagedWorkspaceInvitation(ctx, actor, os.Args[4], identity.ManagementGrants{}, identity.AuditContext{})
			if err != nil {
				fail(err)
			}
			handoff, err := auth.BeginManagedWorkspaceInvitationReturn(ctx, invite.Secret)
			if err != nil {
				fail(err)
			}
			proof, err := auth.BeginManagedWorkspaceEmailVerification(ctx, handoff.Token, handoff.Binding)
			if err != nil {
				fail(err)
			}
			fmt.Println(proof.Secret)
			return
		}
		invite, err := auth.CreateInvitation(ctx, actor, os.Args[4], identity.Admin, time.Hour, identity.AuditContext{})
		if err != nil {
			fail(err)
		}
		proof, err := auth.BeginInvitationEmailVerification(ctx, invite.Secret)
		if err != nil {
			fail(err)
		}
		fmt.Println(proof.Secret)
		return
	}
	if os.Args[2] == "role" && len(os.Args) == 4 {
		if _, err := db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = (SELECT id FROM users WHERE email = ?)`, os.Args[3], workspace, "playwright-member@example.com"); err != nil {
			fail(err)
		}
		return
	}
	if os.Args[2] == "client-select" && len(os.Args) == 3 {
		var owner int64
		if err := db.QueryRow(`SELECT id FROM users WHERE email = ?`, "playwright@example.com").Scan(&owner); err != nil {
			fail(err)
		}
		stamp := now.Format(time.RFC3339Nano)
		if _, err := db.Exec(`INSERT INTO client_fields (workspace_id, created_by_user_id, label, field_type, slot, created_at, updated_at) VALUES (?, ?, 'Approved', 'yes_no', 1, ?, ?)`, workspace, owner, stamp, stamp); err != nil {
			fail(err)
		}
		if _, err := db.Exec(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, custom_values, version, created_at, updated_at) VALUES (?, ?, 'Select fixture', '{"f01":"true"}', 1, ?, ?)`, workspace, owner, stamp, stamp); err != nil {
			fail(err)
		}
		return
	}
	if os.Args[2] == "client-hidden" && len(os.Args) == 3 {
		stamp := now.Format(time.RFC3339Nano)
		if _, err := db.Exec(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Recognizable client', 1, ?, ?)`, workspace, stamp, stamp); err != nil {
			fail(err)
		}
		return
	}
	if os.Args[2] == "clients" && len(os.Args) == 3 {
		for _, name := range []string{"Page one", "Other"} {
			if _, err := db.Exec(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, ?, 1, ?, ?)`, workspace, name, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano)); err != nil {
				fail(err)
			}
		}
		return
	}
	if os.Args[2] != "reset" || len(os.Args) != 5 {
		fail(fmt.Errorf("unknown operation or arguments"))
	}
	hash := sha256.Sum256([]byte(os.Args[4]))
	result, err := db.Exec(`INSERT INTO password_resets (id, user_id, token_hash, created_at, expires_at) SELECT ?, id, ?, ?, ? FROM users WHERE email = ?`, os.Args[3], fmt.Sprintf("%x", hash), now.Format(time.RFC3339Nano), now.Add(time.Hour).Format(time.RFC3339Nano), "playwright@example.com")
	if err != nil {
		fail(err)
	}
	if rows, err := result.RowsAffected(); err != nil || rows != 1 {
		fail(fmt.Errorf("seed reset: rows=%d error=%v", rows, err))
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
