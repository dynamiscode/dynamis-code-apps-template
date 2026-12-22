package testsupport

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	appmodulesfiles "example.com/dynamis-code/apps-template/internal/appmodules/files"
	appcatalog "example.com/dynamis-code/apps-template/internal/catalog"
	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/httpapi"
	httpcatalog "example.com/dynamis-code/apps-template/internal/httpapi/catalog"
	httpcatalogclients "example.com/dynamis-code/apps-template/internal/httpapi/catalog/clients"
	httpclients "example.com/dynamis-code/apps-template/internal/httpapi/clients"
	httpcore "example.com/dynamis-code/apps-template/internal/httpapi/core"
	httpfiles "example.com/dynamis-code/apps-template/internal/httpapi/files"
	httptransactions "example.com/dynamis-code/apps-template/internal/httpapi/transactions"
	"example.com/dynamis-code/apps-template/internal/identity"
	identityusecases "example.com/dynamis-code/apps-template/internal/identity/usecases"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/managementinput"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	schedulingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	schedulingcatalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
	"example.com/dynamis-code/apps-template/internal/transactions"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/webhooks"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

type Fixture struct {
	Handler   http.Handler
	DB        *sql.DB
	Workspace identity.WorkspaceID
	Token     string
}

func New(t *testing.T, bodyLimit string, storage func(*config.Storage)) Fixture {
	return newFixture(t, bodyLimit, storage, true)
}

func NewCatalogOnly(t *testing.T, bodyLimit string, storage func(*config.Storage)) Fixture {
	return newFixture(t, bodyLimit, storage, false)
}

var (
	preparedFixtureToken     identity.NewAPIToken
	preparedFixtureWorkspace identity.WorkspaceID
)

func prepareFixture(ctx context.Context, db *sql.DB) error {
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		return err
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example",
	}, identity.AuditContext{})
	if err != nil {
		return err
	}
	principal, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		return err
	}
	permissions := []identity.Permission{
		identity.WorkspaceRead, identity.WorkspaceUpdate, identity.WorkspaceExport, "exports:create",
		identity.OwnershipTransfer, identity.MembersRead, identity.MembersManage,
		identity.RolesRead, identity.RolesCreate, identity.RolesUpdate, identity.RolesDelete, identity.RolesAssign,
		"invitations:read", "invitations:create", "invitations:resend", "invitations:delete", "members:delete",
		identity.WebhooksRead, identity.WebhooksManage, "webhooks:create", "webhooks:delete", "webhooks:rotate",
		identity.ResourcesRead, identity.ResourcesWrite, identity.SCIMManage,
		"files:read", "files:create", "scheduling_resources:read", "scheduling_resources:create", "scheduling_resources:update",
		"working_hours:read", "working_hours:update", "bookings:read", "bookings:create", "bookings:update",
		"catalog_entries:read", "catalog_entries:create", "catalog_entries:update", "catalog_entries:archive", "catalog_entries:restore", "catalog_entries:delete",
		"prices:read", "prices:create", "prices:update", "prices:delete", "currencies:read", "currencies:update",
		"engagements:read", "engagements:create", "engagements:update", "engagements:delete",
		"engagement_stages:read", "engagement_stages:create", "engagement_stages:update", "engagement_stages:archive",
		"clients:read", "clients:create", "clients:update", "clients:archive", "clients:restore", "clients:delete",
		"client_fields:read", "client_fields:create", "client_fields:archive", "client_fields:restore", "client_fields:delete",
		"transactions:read", "transactions:create", "transactions:update", "transactions:void", "transaction_totals:read",
		"payment_methods:read", "payment_methods:create", "payment_methods:update",
		"expense_categories:read", "expense_categories:create", "expense_categories:update", "expense_categories:archive",
	}
	// Non-grantable scopes (export, ownership, members/webhooks manage) can no
	// longer be minted; seed them directly so REST fixtures keep full coverage.
	token, err := auth.CreateAPIToken(ctx, principal, "test", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		return err
	}
	scopeValues := make([]string, len(permissions))
	for i, p := range permissions {
		scopeValues[i] = string(p)
	}
	if _, err := db.Exec(`UPDATE api_tokens SET scopes = ? WHERE id = ?`, strings.Join(scopeValues, " "), token.ID); err != nil {
		return err
	}
	preparedFixtureToken = token
	preparedFixtureWorkspace = owner.WorkspaceID
	return nil
}

func newFixture(t *testing.T, bodyLimit string, storage func(*config.Storage), includeClients bool) Fixture {
	t.Helper()
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(key string) (string, bool) {
		if key == "HTTP_MAX_BODY_BYTES" {
			return bodyLimit, true
		}
		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Storage.LocalPath = t.TempDir()
	if storage != nil {
		storage(&cfg.Storage)
	}
	db := testdb.SQLitePrepared(t, "httpapi.fixture", prepareFixture)
	auth, err := identity.NewService(db, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	oidc, err := identity.NewOIDCRegistry(ctx, cfg.OIDC)
	if err != nil {
		t.Fatal(err)
	}
	queue := jobs.NewQueue(db, cfg.Database.Driver, nil)
	webhookService := webhooks.NewService(db, cfg.Database.Driver, auth,
		secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion), queue)
	if err := queue.Register(webhooks.JobKind, webhookService.HandleJob); err != nil {
		t.Fatal(err)
	}
	if err := queue.RegisterExhausted(webhooks.JobKind, webhookService.HandleExhaustedJob); err != nil {
		t.Fatal(err)
	}
	objectStore, err := appfiles.NewStore(ctx, cfg.Storage, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	fileService := appfiles.NewService(db, cfg.Database.Driver, auth, objectStore,
		cfg.Storage.MaxObjectBytes, cfg.Storage.MaxWorkspaceBytes, cfg.Storage.SignedURLTTL, cfg.Storage.S3Prefix)
	clientService := appclients.NewService(db, cfg.Database.Driver, auth, cfg.ClientFieldsMaxPerWorkspace, webhookService)
	engagementService := engagement.NewService(db, cfg.Database.Driver, auth)
	appmodulesfiles.AttachEngagement(engagementService, fileService)
	intakeService := intake.NewService(db, cfg.Database.Driver, auth, clientService)
	schedulingService := scheduling.NewService(db, auth)
	bookingService := schedulingcatalog.NewService(db, auth)
	catalogService := appcatalog.NewService(db, auth, func(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry appcatalog.EntryID) (bool, error) {
		return schedulingcatalog.EntryInUse(ctx, tx, workspace, int64(entry))
	})
	catalogClientsService := schedulingcatalogclients.NewService(db, auth, bookingService)
	transactionService := transactions.NewService(db, auth)
	portabilityService := portability.NewService(db, cfg.Database.Driver, auth, cfg.Data.ExportMaxRecords, cfg.Data.ExportMaxBytes, nil)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	managedEmail := workspaceemail.NewService(db, cfg.Database.Driver, auth,
		secretbox.New(map[int][]byte{config.GeneralKeyVersion: []byte("01234567890123456789012345678901")}, config.GeneralKeyVersion),
		nil, logger)
	router := httpapi.NewRouter(httpapi.Core{DB: db, Identity: auth, OIDC: oidc, Config: cfg.HTTP, Logger: logger})
	register := []func() error{
		func() error {
			return httpcore.Register(router, auth, webhookService, schedulingService, portabilityService, managedEmail)
		},
		func() error { return httpfiles.Register(router, fileService) },
	}
	scheduleList := httpcatalog.ScheduleListFunc(func(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource schedulingcatalog.ResourceID) ([]httpcatalog.ScheduleBooking, string, error) {
		bookings, zone, err := bookingService.Schedule(ctx, actor, workspace, resource)
		result := make([]httpcatalog.ScheduleBooking, len(bookings))
		for i, booking := range bookings {
			result[i] = httpcatalog.ScheduleBooking{Booking: booking}
		}
		return result, zone, err
	})
	if includeClients {
		register = append(register, func() error {
			return httpclients.Register(router, httpclients.Services{Clients: clientService, Engagement: engagementService, Intake: intakeService})
		})
		scheduleList = httpcatalog.ScheduleListFunc(func(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, resource schedulingcatalog.ResourceID) ([]httpcatalog.ScheduleBooking, string, error) {
			bookings, zone, err := catalogClientsService.Schedule(ctx, actor, workspace, resource)
			result := make([]httpcatalog.ScheduleBooking, len(bookings))
			for i, booking := range bookings {
				var engagementID *string
				if booking.EngagementID != nil {
					value := booking.EngagementID.String()
					engagementID = &value
				}
				result[i] = httpcatalog.ScheduleBooking{Booking: booking.Booking, EngagementID: engagementID}
			}
			return result, zone, err
		})
	}
	catalogRegistration := &httpcatalog.Services{
		Catalog: catalogService, Scheduling: bookingService, ScheduleList: scheduleList,
	}
	register = append(register, func() error { return httpcatalog.Register(router, catalogRegistration) })
	if includeClients {
		register = append(register, func() error { return httpcatalogclients.Register(router, catalogClientsService) })
	}
	register = append(register, func() error { return httptransactions.Register(router, transactionService) })
	for _, registerModule := range register {
		if err := registerModule(); err != nil {
			t.Fatal(err)
		}
	}
	useCaseRegistry := usecases.NewRegistry()
	useCaseGroups := []func() ([]*usecases.Descriptor, error){
		func() ([]*usecases.Descriptor, error) { return identityusecases.UseCases(auth) },
		webhookService.UseCases,
		clientService.UseCases,
		engagementService.UseCases,
		engagementService.AdditionalUseCases,
		engagementService.ActionUseCases,
		fileService.UseCases,
		catalogService.UseCases,
		schedulingService.UseCases,
		catalogClientsService.UseCases,
		transactionService.AssistantUseCases,
		func() ([]*usecases.Descriptor, error) { return managementinput.WorkspaceLifecycleUseCases(auth) },
		func() ([]*usecases.Descriptor, error) { return managementinput.ManagedWorkspaceUseCases(auth) },
		func() ([]*usecases.Descriptor, error) { return managementinput.ManagedConnectionUseCases(managedEmail) },
		portabilityService.UseCases,
	}
	for _, load := range useCaseGroups {
		descriptors, err := load()
		if err != nil {
			t.Fatal(err)
		}
		for _, descriptor := range descriptors {
			if err := useCaseRegistry.Register(descriptor); err != nil {
				t.Fatal(err)
			}
		}
	}
	auth.SetPermissionCatalog(useCaseRegistry.RoleCatalog())
	useCaseKernel, err := usecases.NewKernel(useCaseRegistry, auth,
		usecases.WithIdempotencyStore(usecases.NewMemoryIdempotencyStore(nil), time.Hour),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := httpapi.MountUseCaseAPIRoutes(router, useCaseRegistry, useCaseKernel, usecases.Exposure{}); err != nil {
		t.Fatal(err)
	}
	return Fixture{Handler: router.Handler(), DB: db, Workspace: preparedFixtureWorkspace, Token: preparedFixtureToken.Secret}
}
