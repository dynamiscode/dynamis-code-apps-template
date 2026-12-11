// Command webmcpfixture seeds authorized browser smoke data in an isolated SQLite database.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func main() {
	if err := seed(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func seed() error {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: os.Getenv("SQLITE_PATH"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		return err
	}
	defer db.Close()
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		return err
	}
	var owner identity.UserID
	var workspace identity.WorkspaceID
	if err := db.QueryRowContext(ctx, `SELECT u.id, m.workspace_id FROM users u JOIN workspace_members m ON m.user_id = u.id WHERE u.email = ? AND m.role = ?`, "webmcp@example.com", identity.Owner).Scan(&owner, &workspace); err != nil {
		return err
	}
	actor, err := service.Authorize(ctx, owner, workspace, identity.MembersManage)
	if err != nil {
		return err
	}
	actor.AuthMethod = "local"
	if _, err := service.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "WebMCP second workspace"}, identity.AuditContext{}); err != nil {
		return err
	}
	var member identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, password_hash, created_at) SELECT ?, password_hash, ? FROM users WHERE id = ? RETURNING id`, "webmcp-member@example.com", time.Now().UTC().Format(time.RFC3339Nano), owner).Scan(&member); err != nil {
		return err
	}
	if err := service.AddMember(ctx, actor, member, identity.Admin, identity.AuditContext{}); err != nil {
		return err
	}
	if _, err := service.CreateInvitation(ctx, actor, "webmcp-invite@example.com", identity.Admin, time.Hour, identity.AuditContext{}); err != nil {
		return err
	}
	if _, err := service.CreateAPIToken(ctx, actor, "WebMCP smoke token", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{}); err != nil {
		return err
	}
	if _, err := service.CreateSession(ctx, owner, "local", "", time.Hour, identity.AuditContext{}); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]int64{"workspaceId": int64(workspace)})
}
