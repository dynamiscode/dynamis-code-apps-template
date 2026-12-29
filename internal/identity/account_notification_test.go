package identity

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/id"
)

// nonRecipientUserID is a user key that is not the notification recipient, so
// it must not read the recipient's notification.
const nonRecipientUserID UserID = 999999

func TestNotificationCursorAndReadRejectMalformedIDs(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	input := NotificationInput{RecipientUserID: owner.UserID, NotificationType: "system", Title: "One", Body: "First"}
	first, err := service.CreateNotification(ctx, Principal{AuthMethod: "system"}, input, AuditContext{})
	if err != nil || first.ID == 0 {
		t.Fatalf("CreateNotification(first) = %+v, %v", first, err)
	}
	input.Title = "Two"
	if _, err := service.CreateNotification(ctx, Principal{AuthMethod: "system"}, input, AuditContext{}); err != nil {
		t.Fatal(err)
	}

	after, err := service.NotificationsAfter(ctx, owner.UserID, first.ID.String(), 10)
	if err != nil || len(after) != 1 || after[0].Title != "Two" {
		t.Fatalf("NotificationsAfter(short ID) = %+v, %v", after, err)
	}
	for _, cursor := range []string{strconv.FormatInt(int64(first.ID), 10), "NOT-VALID", "0000"} {
		if _, err := service.NotificationsAfter(ctx, owner.UserID, cursor, 10); !errors.Is(err, ErrInvalidNotification) {
			t.Fatalf("NotificationsAfter(%q) error = %v, want ErrInvalidNotification", cursor, err)
		}
		if err := service.MarkNotificationRead(ctx, owner.UserID, cursor, AuditContext{}); !errors.Is(err, ErrForbidden) {
			t.Fatalf("MarkNotificationRead(%q) error = %v, want ErrForbidden", cursor, err)
		}
	}
}

func TestIntakeNotificationsRespectCurrentClientAccess(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	clientsEnabled := false
	for _, entry := range roleCatalog() {
		if entry.Permission == "clients:read" {
			clientsEnabled = true
			break
		}
	}
	var clientID int64 = 1
	if clientsEnabled {
		now := timestamp(service.now())
		if err := db.QueryRow(`INSERT INTO clients (workspace_id, created_by_user_id, display_name, version, created_at, updated_at)
			VALUES (?, ?, 'Client', 1, ?, ?) RETURNING id`, owner.WorkspaceID, owner.UserID, now, now).Scan(&clientID); err != nil {
			t.Fatal(err)
		}
	}
	create := func(kind, body string) Notification {
		t.Helper()
		n, err := service.CreateNotification(ctx, Principal{AuthMethod: "system"}, NotificationInput{
			RecipientUserID: owner.UserID, WorkspaceID: owner.WorkspaceID, NotificationType: kind, Title: kind, Body: body,
		}, AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	system := create("system", "Notice")
	path := "/workspaces/" + owner.WorkspaceID.String() + "/clients/" + id.EncodeKey(id.TypeClient, clientID)
	intake := create("public_intake", path)
	create("public_intake", "invalid path")
	if !clientsEnabled {
		listed, err := service.ListNotifications(ctx, owner.UserID, 0, false, 1)
		if err != nil || len(listed) != 1 || listed[0].ID != system.ID {
			t.Fatalf("disabled client notification visible: %+v, %v", listed, err)
		}
		after, err := service.NotificationsAfter(ctx, owner.UserID, system.ID.String(), 1)
		if err != nil || len(after) != 0 {
			t.Fatalf("disabled client events visible: %+v, %v", after, err)
		}
		if count, err := service.UnreadNotificationCount(ctx, owner.UserID); err != nil || count != 1 {
			t.Fatalf("disabled client count = %d, %v", count, err)
		}
		return
	}
	listed, err := service.ListNotifications(ctx, owner.UserID, 0, false, 1)
	if err != nil || len(listed) != 1 || listed[0].ID != intake.ID {
		t.Fatalf("visible page = %+v, %v", listed, err)
	}
	after, err := service.NotificationsAfter(ctx, owner.UserID, system.ID.String(), 1)
	if err != nil || len(after) != 1 || after[0].ID != intake.ID {
		t.Fatalf("visible events = %+v, %v", after, err)
	}
	if count, err := service.UnreadNotificationCount(ctx, owner.UserID); err != nil || count != 2 {
		t.Fatalf("visible count = %d, %v", count, err)
	}
	if _, err := db.Exec(`DELETE FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	listed, err = service.ListNotifications(ctx, owner.UserID, 0, false, 1)
	if err != nil || len(listed) != 1 || listed[0].ID != system.ID {
		t.Fatalf("page after removal = %+v, %v", listed, err)
	}
	after, err = service.NotificationsAfter(ctx, owner.UserID, system.ID.String(), 1)
	if err != nil || len(after) != 0 {
		t.Fatalf("events after removal = %+v, %v", after, err)
	}
	if count, err := service.UnreadNotificationCount(ctx, owner.UserID); err != nil || count != 1 {
		t.Fatalf("count after removal = %d, %v", count, err)
	}
}

func TestAccountLifecycleAndDeletionBoundaries(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)

	profile, err := service.GetUserProfile(ctx, owner.UserID)
	if err != nil || profile.Email != "owner@example.com" || profile.Timezone != "UTC" || profile.Theme != "system" || profile.EmailVerifiedAt == nil {
		t.Fatalf("initial profile = %+v, %v", profile, err)
	}
	if err := service.UpdateUserProfile(ctx, owner.UserID, ProfileUpdateInput{
		DisplayName: "Owner", Locale: "es", Timezone: "America/Bogota", Theme: "dark",
	}, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	profile, err = service.GetUserProfile(ctx, owner.UserID)
	if err != nil || profile.DisplayName != "Owner" || profile.Locale != "es" || profile.Timezone != "America/Bogota" || profile.Theme != "dark" {
		t.Fatalf("updated profile = %+v, %v", profile, err)
	}
	if err := service.UpdateUserProfile(ctx, owner.UserID, ProfileUpdateInput{Timezone: "not/a-zone", Theme: "system"}, AuditContext{}); !errors.Is(err, ErrInvalidProfile) || !errors.Is(err, ErrInvalidTimezone) {
		t.Fatalf("invalid profile error = %v", err)
	}

	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ChangePassword(ctx, owner.UserID, "owner-long-password", "changed-owner-password", AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AuthenticateLocal(ctx, "owner@example.com", "owner-long-password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password error = %v", err)
	}
	if _, err := service.AuthenticateLocal(ctx, "owner@example.com", "changed-owner-password"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AuthenticateSession(ctx, session.Secret); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("changed-password session error = %v", err)
	}
	if err := service.DeleteAccount(ctx, owner.UserID, "changed-owner-password", AuditContext{}); !errors.Is(err, ErrOwnedWorkspace) {
		t.Fatalf("owner deletion error = %v", err)
	}

	deletedUser := insertUser(t, service, db, "delete@example.com")
	if err := service.DeleteAccount(ctx, deletedUser, "user-long-password", AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.GetUserProfile(ctx, deletedUser); !errors.Is(err, ErrForbidden) {
		t.Fatalf("deleted profile error = %v", err)
	}
	assertAuditEvent(t, db, "user.account_deleted")
}

func TestAccountDeletionRetainsOwnedFiles(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	userID := insertUser(t, service, db, "file-owner@example.com")
	workspaceID := owner.WorkspaceID
	insertMembership(t, service, db, workspaceID, userID, Member)
	now := timestamp(service.now())
	if _, err := db.Exec(`
		INSERT INTO files (
			id, workspace_id, owner_user_id, object_key, original_name,
			size, status, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, 1, workspaceID, userID, "retained-file", "Keep this file", 0, "pending", now, now); err != nil {
		t.Fatal(err)
	}

	if err := service.DeleteAccount(ctx, userID, "user-long-password", AuditContext{}); err != nil {
		t.Fatal(err)
	}

	var creator sql.NullString
	var name, status string
	if err := db.QueryRow(
		"SELECT owner_user_id, original_name, status FROM files WHERE id = ?",
		1,
	).Scan(&creator, &name, &status); err != nil {
		t.Fatal(err)
	}
	if creator.Valid || name != "Keep this file" || status != "pending" {
		t.Fatalf("retained file = owner %q valid=%v, name %q, status %q", creator.String, creator.Valid, name, status)
	}
}

func TestEmailVerificationAndPasswordResetAreSingleUse(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	userID := insertUser(t, service, db, "unverified@example.com")

	verification, err := service.BeginEmailVerification(ctx, userID, AuditContext{})
	if err != nil || verification.Secret == "" || verification.Email != "unverified@example.com" {
		t.Fatalf("BeginEmailVerification() = %+v, %v", verification, err)
	}
	if err := service.VerifyEmail(ctx, verification.Secret, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.VerifyEmail(ctx, verification.Secret, AuditContext{}); !errors.Is(err, ErrInvalidVerification) {
		t.Fatalf("verification replay error = %v", err)
	}
	if _, err := service.BeginEmailVerification(ctx, userID, AuditContext{}); !errors.Is(err, ErrEmailAlreadyVerified) {
		t.Fatalf("verified resend error = %v", err)
	}

	session, err := service.CreateSession(ctx, userID, "local", "", time.Hour, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	reset, err := service.BeginPasswordReset(ctx, "unverified@example.com", AuditContext{})
	if err != nil || reset.Secret == "" {
		t.Fatalf("BeginPasswordReset() = %+v, %v", reset, err)
	}
	if unknown, err := service.BeginPasswordReset(ctx, "missing@example.com", AuditContext{}); err != nil || unknown.Secret != "" {
		t.Fatalf("unknown reset = %+v, %v", unknown, err)
	}
	if err := service.CompletePasswordReset(ctx, reset.Secret, "reset-user-password", AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AuthenticateLocal(ctx, "unverified@example.com", "reset-user-password"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AuthenticateSession(ctx, session.Secret); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("reset session error = %v", err)
	}
	if err := service.CompletePasswordReset(ctx, reset.Secret, "another-password", AuditContext{}); !errors.Is(err, ErrInvalidReset) {
		t.Fatalf("reset replay error = %v", err)
	}
	assertDatabaseDoesNotContain(t, db, verification.Secret)
	assertDatabaseDoesNotContain(t, db, reset.Secret)
}

func TestNotificationPreferencesReturnIteratorError(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	for _, key := range []string{"a", "z"} {
		if err := service.SetNotificationPreference(ctx, owner.UserID, key, true, AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	// The first row is valid; evaluating the second row fails during iteration.
	if _, err := db.Exec(`ALTER TABLE user_notification_preferences RENAME TO actual_preferences;
		CREATE VIEW user_notification_preferences AS SELECT user_id, notification_type,
			CASE WHEN notification_type = 'z' THEN abs(-9223372036854775808) ELSE enabled END AS enabled
		FROM actual_preferences`); err != nil {
		t.Fatal(err)
	}
	if got, err := service.GetNotificationPreferences(ctx, owner.UserID, 0); err == nil || got != nil {
		t.Fatalf("preferences = %v, %v; want iterator error without partial results", got, err)
	}
}

func TestNotificationsHonorUserAndWorkspacePreferences(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	ownerPrincipal := mustAuthorize(t, service, owner.UserID, owner.WorkspaceID, WorkspaceRead)

	created, err := service.CreateNotification(ctx, Principal{AuthMethod: "system"}, NotificationInput{
		RecipientUserID: owner.UserID, WorkspaceID: owner.WorkspaceID, NotificationType: "system",
		Title: "Welcome", Body: "A private notification",
	}, AuditContext{})
	if err != nil || created.ID == 0 {
		t.Fatalf("CreateNotification() = %+v, %v", created, err)
	}
	if err := service.SetNotificationPreference(ctx, owner.UserID, " system\t", false, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	suppressed, err := service.CreateNotification(ctx, Principal{AuthMethod: "system"}, NotificationInput{
		RecipientUserID: owner.UserID, NotificationType: "system", Title: "Hidden", Body: "Not stored",
	}, AuditContext{})
	if err != nil || suppressed.ID != 0 {
		t.Fatalf("suppressed notification = %+v, %v", suppressed, err)
	}
	if err := service.SetNotificationPreference(ctx, owner.UserID, "system", true, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := service.SetWorkspaceNotificationPreference(ctx, ownerPrincipal, " system\t", false, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	suppressed, err = service.CreateNotification(ctx, Principal{AuthMethod: "system"}, NotificationInput{
		RecipientUserID: owner.UserID, WorkspaceID: owner.WorkspaceID, NotificationType: "system", Title: "Hidden workspace", Body: "Not stored",
	}, AuditContext{})
	if err != nil || suppressed.ID != 0 {
		t.Fatalf("workspace-suppressed notification = %+v, %v", suppressed, err)
	}
	if err := service.SetWorkspaceNotificationPreference(ctx, ownerPrincipal, "system", true, AuditContext{}); err != nil {
		t.Fatal(err)
	}

	list, err := service.ListNotifications(ctx, owner.UserID, owner.WorkspaceID, false, 10)
	if err != nil || len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("ListNotifications() = %+v, %v", list, err)
	}
	if err := service.MarkNotificationRead(ctx, owner.UserID, created.ID.String(), AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if unread, err := service.UnreadNotificationCount(ctx, owner.UserID); err != nil || unread != 0 {
		t.Fatalf("unread count = %d, %v", unread, err)
	}
	if err := service.MarkNotificationRead(ctx, nonRecipientUserID, created.ID.String(), AuditContext{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-user read error = %v", err)
	}
	if after, err := service.NotificationsAfter(ctx, owner.UserID, "", 10); err != nil || len(after) != 1 {
		t.Fatalf("NotificationsAfter() = %+v, %v", after, err)
	}
}
